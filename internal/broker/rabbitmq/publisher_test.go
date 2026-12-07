package rabbitmq

import (
	"context"
	"errors"
	"testing"

	"apvs/internal/domain"
)

func TestConnector_NewChannelAfterClose(t *testing.T) {
	t.Parallel()

	connector := NewConnector("amqp://guest:guest@127.0.0.1:1/")
	if err := connector.Close(); err != nil {
		t.Fatalf("Close() error = %v", err)
	}
	if err := connector.Close(); err != nil {
		t.Fatalf("second Close() error = %v", err)
	}

	if _, err := connector.NewChannel(context.Background()); !errors.Is(err, ErrClosed) {
		t.Fatalf("NewChannel() error = %v, want ErrClosed", err)
	}
}

func TestConnector_DropConnectionIgnoresStalePointer(t *testing.T) {
	t.Parallel()

	connector := NewConnector("amqp://guest:guest@127.0.0.1:1/")
	// dropConnection(nil) must not panic or mark anything closed.
	connector.dropConnection(nil)
	if _, err := connector.NewChannel(context.Background()); errors.Is(err, ErrClosed) {
		t.Fatalf("connector reported closed after dropConnection(nil)")
	}
}

func TestPublisher_PublishTaskRejectsInvalidMessage(t *testing.T) {
	t.Parallel()

	publisher := NewPublisher(nil)
	err := publisher.PublishTask(context.Background(), TaskMessage{
		TaskID:     "0123456789abcdef",
		Filter:     domain.Filter("sepia"),
		InputPath:  "/data/input/a.jpg",
		OutputPath: "/data/output/a.jpg",
	})
	if !errors.Is(err, domain.ErrInvalidFilter) {
		t.Fatalf("PublishTask() error = %v, want ErrInvalidFilter", err)
	}
}

func TestPublisher_CloseIsIdempotent(t *testing.T) {
	t.Parallel()

	publisher := NewPublisher(nil)
	if err := publisher.Close(); err != nil {
		t.Fatalf("Close() error = %v", err)
	}
	if err := publisher.Close(); err != nil {
		t.Fatalf("second Close() error = %v", err)
	}
}

func TestPublisher_InvalidateIgnoresUnknownChannel(t *testing.T) {
	t.Parallel()

	publisher := NewPublisher(nil)
	// p.ch is nil, so the stale-channel branch must be a no-op.
	publisher.invalidate(nil)
	if publisher.ch != nil {
		t.Fatal("invalidate() created a channel")
	}
}
