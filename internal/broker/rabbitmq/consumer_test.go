package rabbitmq

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"sync"
	"testing"
	"time"

	amqp "github.com/rabbitmq/amqp091-go"

	"apvs/internal/domain"
)

type nackRecord struct {
	tag     uint64
	requeue bool
}

type fakeAcknowledger struct {
	mu      sync.Mutex
	acks    []uint64
	nacks   []nackRecord
	ackErr  error
	nackErr error
}

func (f *fakeAcknowledger) Ack(tag uint64, _ bool) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.ackErr != nil {
		return f.ackErr
	}
	f.acks = append(f.acks, tag)
	return nil
}

func (f *fakeAcknowledger) Nack(tag uint64, _ bool, requeue bool) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.nackErr != nil {
		return f.nackErr
	}
	f.nacks = append(f.nacks, nackRecord{tag: tag, requeue: requeue})
	return nil
}

func (f *fakeAcknowledger) Reject(uint64, bool) error {
	return nil
}

func (f *fakeAcknowledger) ackCount() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.acks)
}

func (f *fakeAcknowledger) nackRecords() []nackRecord {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]nackRecord(nil), f.nacks...)
}

func newTestConsumer(handler ResultHandlerFunc) *Consumer {
	return NewConsumer(nil, handler, slog.New(slog.NewTextHandler(io.Discard, nil)), ConsumerOptions{
		Prefetch: 1,
	})
}

const validResultJSON = `{"task_id":"0123456789abcdef","status":"done","worker_id":"cpp-worker-1","duration_ms":38,"error":null}`

func TestConsumer_HandleDelivery_AcksAppliedResult(t *testing.T) {
	t.Parallel()

	ack := &fakeAcknowledger{}
	var got domain.Result
	consumer := newTestConsumer(func(_ context.Context, result domain.Result) error {
		got = result
		return nil
	})

	delivery := amqp.Delivery{Acknowledger: ack, DeliveryTag: 7, Body: []byte(validResultJSON)}
	acked, err := consumer.handleDelivery(context.Background(), delivery)
	if !acked || err != nil {
		t.Fatalf("handleDelivery() = %v, %v; want true, nil", acked, err)
	}
	if ack.ackCount() != 1 {
		t.Fatalf("ack count = %d, want 1", ack.ackCount())
	}
	if len(ack.nackRecords()) != 0 {
		t.Fatalf("nack count = %d, want 0", len(ack.nackRecords()))
	}
	if got.TaskID != "0123456789abcdef" || got.Status != domain.StatusDone {
		t.Fatalf("handler got %+v", got)
	}
}

func TestConsumer_HandleDelivery_RejectsPoisonWithoutRequeue(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		body string
	}{
		{name: "broken json", body: `{"task_id":`},
		{name: "unknown status", body: `{"task_id":"0123456789abcdef","status":"running","worker_id":"w","duration_ms":1}`},
		{name: "pending status", body: `{"task_id":"0123456789abcdef","status":"pending","worker_id":"w","duration_ms":1}`},
	}

	for _, tt := range tests {
		tt := tt
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			ack := &fakeAcknowledger{}
			consumer := newTestConsumer(func(context.Context, domain.Result) error {
				t.Fatal("handler must not be called for poison messages")
				return nil
			})

			delivery := amqp.Delivery{Acknowledger: ack, DeliveryTag: 3, Body: []byte(tt.body)}
			if acked, err := consumer.handleDelivery(context.Background(), delivery); acked || err != nil {
				t.Fatalf("handleDelivery() = %v, %v; want false, nil", acked, err)
			}
			if ack.ackCount() != 0 {
				t.Fatalf("ack count = %d, want 0", ack.ackCount())
			}
			nacks := ack.nackRecords()
			if len(nacks) != 1 {
				t.Fatalf("nack count = %d, want 1", len(nacks))
			}
			if nacks[0].requeue {
				t.Fatal("requeue = true, want false")
			}
		})
	}
}

func TestConsumer_HandleDelivery_RequeuesTransientError(t *testing.T) {
	t.Parallel()

	ack := &fakeAcknowledger{}
	consumer := newTestConsumer(func(context.Context, domain.Result) error {
		return errors.New("database is locked")
	})

	delivery := amqp.Delivery{Acknowledger: ack, DeliveryTag: 5, Body: []byte(validResultJSON)}
	acked, err := consumer.handleDelivery(context.Background(), delivery)
	if acked {
		t.Fatal("handleDelivery() acked = true, want false")
	}
	if err == nil {
		t.Fatal("handleDelivery() error = nil, want transient error")
	}
	if ack.ackCount() != 0 {
		t.Fatalf("ack count = %d, want 0", ack.ackCount())
	}
	nacks := ack.nackRecords()
	if len(nacks) != 1 || !nacks[0].requeue {
		t.Fatalf("nacks = %+v, want one requeue", nacks)
	}
}

func TestConsumer_HandleDelivery_DoesNotSettleAfterCancel(t *testing.T) {
	t.Parallel()

	ack := &fakeAcknowledger{}
	consumer := newTestConsumer(func(context.Context, domain.Result) error {
		return errors.New("database is locked")
	})

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	delivery := amqp.Delivery{Acknowledger: ack, DeliveryTag: 9, Body: []byte(validResultJSON)}
	if acked, err := consumer.handleDelivery(ctx, delivery); acked || err != nil {
		t.Fatalf("handleDelivery() = %v, %v; want false, nil", acked, err)
	}
	if ack.ackCount() != 0 || len(ack.nackRecords()) != 0 {
		t.Fatalf("settled after cancel: acks=%d nacks=%d", ack.ackCount(), len(ack.nackRecords()))
	}
}

func TestConsumer_HandleDelivery_AckFailureIsNotFatal(t *testing.T) {
	t.Parallel()

	ack := &fakeAcknowledger{ackErr: errors.New("channel closed")}
	consumer := newTestConsumer(func(context.Context, domain.Result) error { return nil })

	delivery := amqp.Delivery{Acknowledger: ack, DeliveryTag: 11, Body: []byte(validResultJSON)}
	if acked, err := consumer.handleDelivery(context.Background(), delivery); acked || err != nil {
		t.Fatalf("handleDelivery() = %v, %v; want false, nil", acked, err)
	}
	if len(ack.nackRecords()) != 0 {
		t.Fatalf("nack count = %d, want 0", len(ack.nackRecords()))
	}
}

func TestConsumer_HandleDelivery_DropsAfterTransientLimit(t *testing.T) {
	t.Parallel()

	ack := &fakeAcknowledger{}
	consumer := newTestConsumer(func(context.Context, domain.Result) error {
		return errors.New("database is locked")
	})
	consumer.maxTransientAttempts = 2

	deadLettered := 0
	consumer.deadLetter = func(context.Context, amqp.Delivery) error {
		deadLettered++
		return nil
	}

	for attempt := 1; attempt <= 2; attempt++ {
		delivery := amqp.Delivery{Acknowledger: ack, DeliveryTag: uint64(attempt), Body: []byte(validResultJSON)}
		acked, err := consumer.handleDelivery(context.Background(), delivery)
		if acked {
			t.Fatalf("attempt %d: acked = true, want false", attempt)
		}
		if attempt == 1 && err == nil {
			t.Fatal("first failure must be returned as transient")
		}
		if attempt == 2 && err != nil {
			t.Fatalf("second failure error = %v, want nil (result dropped)", err)
		}
	}

	nacks := ack.nackRecords()
	if len(nacks) != 2 {
		t.Fatalf("nack count = %d, want 2", len(nacks))
	}
	if !nacks[0].requeue {
		t.Fatal("first nack requeue = false, want true")
	}
	if nacks[1].requeue {
		t.Fatal("second nack requeue = true, want false")
	}
	if deadLettered != 1 {
		t.Fatalf("dead-lettered = %d, want 1", deadLettered)
	}
}

func TestConsumer_HandleDelivery_DeadLettersPoison(t *testing.T) {
	t.Parallel()

	ack := &fakeAcknowledger{}
	consumer := newTestConsumer(func(context.Context, domain.Result) error {
		t.Fatal("handler must not be called for poison messages")
		return nil
	})

	var got amqp.Delivery
	consumer.deadLetter = func(_ context.Context, delivery amqp.Delivery) error {
		got = delivery
		return nil
	}

	delivery := amqp.Delivery{Acknowledger: ack, DeliveryTag: 4, MessageId: "t-1", Body: []byte(`{"task_id":`)}
	if acked, err := consumer.handleDelivery(context.Background(), delivery); acked || err != nil {
		t.Fatalf("handleDelivery() = %v, %v; want false, nil", acked, err)
	}
	if got.MessageId != "t-1" {
		t.Fatalf("dead-lettered message id = %q, want %q", got.MessageId, "t-1")
	}
	nacks := ack.nackRecords()
	if len(nacks) != 1 || nacks[0].requeue {
		t.Fatalf("nacks = %+v, want one non-requeue nack", nacks)
	}
}

func TestNextBackoff(t *testing.T) {
	t.Parallel()

	tests := []struct {
		current time.Duration
		want    time.Duration
	}{
		{current: minBackoff, want: 2 * minBackoff},
		{current: maxBackoff / 2, want: maxBackoff},
		{current: maxBackoff, want: maxBackoff},
		{current: 2 * maxBackoff, want: maxBackoff},
	}

	for _, tt := range tests {
		if got := nextBackoff(tt.current); got != tt.want {
			t.Fatalf("nextBackoff(%s) = %s, want %s", tt.current, got, tt.want)
		}
	}
}
