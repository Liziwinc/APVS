//go:build integration

package rabbitmq

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"os"
	"testing"
	"time"

	amqp "github.com/rabbitmq/amqp091-go"

	"apvs/internal/domain"
)

func integrationURL() string {
	if raw := os.Getenv("RABBITMQ_URL"); raw != "" {
		return raw
	}
	return "amqp://guest:guest@localhost:5672/"
}

func newIntegrationConnector(t *testing.T) *Connector {
	t.Helper()

	connector := NewConnector(integrationURL())
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := connector.Connect(ctx); err != nil {
		t.Fatalf("Connect() error = %v (is RabbitMQ running on %s?)", err, integrationURL())
	}
	t.Cleanup(func() {
		if err := connector.Close(); err != nil {
			t.Errorf("Close() error = %v", err)
		}
	})
	return connector
}

func newIntegrationTaskID(t *testing.T) string {
	t.Helper()

	buf := make([]byte, 8)
	if _, err := rand.Read(buf); err != nil {
		t.Fatalf("rand.Read() error = %v", err)
	}
	return hex.EncodeToString(buf)
}

func publishRaw(t *testing.T, connector *Connector, queue, messageID string, body []byte) {
	t.Helper()

	ch, err := connector.NewChannel(context.Background())
	if err != nil {
		t.Fatalf("NewChannel() error = %v", err)
	}
	defer closeChannel(ch)

	if err := ch.Confirm(false); err != nil {
		t.Fatalf("Confirm() error = %v", err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	confirmation, err := ch.PublishWithDeferredConfirmWithContext(
		ctx, "", queue, false, false,
		amqp.Publishing{
			ContentType:  "application/json",
			DeliveryMode: amqp.Persistent,
			MessageId:    messageID,
			Timestamp:    time.Now().UTC(),
			Body:         body,
		},
	)
	if err != nil {
		t.Fatalf("publish to %s: %v", queue, err)
	}

	select {
	case <-confirmation.Done():
		if !confirmation.Acked() {
			t.Fatalf("publish to %s was nacked", queue)
		}
	case <-ctx.Done():
		t.Fatalf("publish to %s: confirm timeout: %v", queue, ctx.Err())
	}
}

func TestIntegration_TaskAndResultRoundTrip(t *testing.T) {
	connector := newIntegrationConnector(t)

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	if err := connector.EnsureTopology(ctx); err != nil {
		t.Fatalf("EnsureTopology() error = %v", err)
	}

	taskID := newIntegrationTaskID(t)
	inputPath := "/data/input/" + taskID + ".jpg"
	outputPath := "/data/output/" + taskID + ".jpg"

	publisher := NewPublisher(connector)
	defer func() {
		if err := publisher.Close(); err != nil {
			t.Errorf("publisher.Close() error = %v", err)
		}
	}()

	task := NewTaskMessage(taskID, domain.FilterGrayscale, inputPath, outputPath)
	if err := publisher.PublishTask(ctx, task); err != nil {
		t.Fatalf("PublishTask() error = %v", err)
	}

	ch, err := connector.NewChannel(ctx)
	if err != nil {
		t.Fatalf("NewChannel() error = %v", err)
	}
	defer closeChannel(ch)

	var consumed TaskMessage
	deadline := time.Now().Add(5 * time.Second)
	for {
		delivery, ok, err := ch.Get(QueueImageTasks, true)
		if err != nil {
			t.Fatalf("get %s: %v", QueueImageTasks, err)
		}
		if ok {
			var candidate TaskMessage
			if err := json.Unmarshal(delivery.Body, &candidate); err != nil {
				t.Fatalf("decode task message: %v", err)
			}
			if candidate.TaskID == taskID {
				consumed = candidate
				break
			}
		}
		if time.Now().After(deadline) {
			t.Fatalf("task %s was not delivered to %s", taskID, QueueImageTasks)
		}
		time.Sleep(50 * time.Millisecond)
	}

	if consumed != task {
		t.Fatalf("consumed task = %+v, want %+v", consumed, task)
	}

	received := make(chan domain.Result, 1)
	consumerCtx, stopConsumer := context.WithCancel(context.Background())
	defer stopConsumer()

	consumer := NewConsumer(connector, func(_ context.Context, result domain.Result) error {
		if result.TaskID == taskID {
			select {
			case received <- result:
			default:
			}
		}
		return nil
	}, slog.New(slog.NewTextHandler(io.Discard, nil)), ConsumerOptions{
		Prefetch:    5,
		RetryDelay:  100 * time.Millisecond,
		ConsumerTag: "integration-" + taskID,
	})

	consumerDone := make(chan error, 1)
	go func() {
		consumerDone <- consumer.Run(consumerCtx)
	}()

	resultBody := []byte(fmt.Sprintf(
		`{"task_id":%q,"status":"done","worker_id":"cpp-worker-it","duration_ms":38,"error":null}`,
		taskID,
	))
	publishRaw(t, connector, QueueImageResults, taskID, resultBody)

	select {
	case result := <-received:
		if result.Status != domain.StatusDone || result.WorkerID != "cpp-worker-it" || result.DurationMS != 38 {
			t.Fatalf("received result = %+v", result)
		}
	case <-time.After(5 * time.Second):
		t.Fatalf("result %s was not consumed", taskID)
	}

	stopConsumer()
	select {
	case err := <-consumerDone:
		if err != nil {
			t.Fatalf("consumer.Run() error = %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("consumer did not stop after cancellation")
	}
}
