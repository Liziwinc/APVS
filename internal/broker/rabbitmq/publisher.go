package rabbitmq

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sync"
	"time"

	amqp "github.com/rabbitmq/amqp091-go"
)

// Publisher publishes tasks to the image_tasks queue with publisher confirms.
//
// The publisher owns one channel guarded by a mutex: amqp.Channel is not safe
// for concurrent use, and uploads publish from HTTP handlers.
type Publisher struct {
	connector *Connector

	mu sync.Mutex
	ch *amqp.Channel
}

// NewPublisher returns a publisher backed by connector.
func NewPublisher(connector *Connector) *Publisher {
	return &Publisher{connector: connector}
}

// PublishTask publishes one task and waits for the broker to confirm it.
func (p *Publisher) PublishTask(ctx context.Context, msg TaskMessage) error {
	if err := msg.Validate(); err != nil {
		return fmt.Errorf("invalid task message: %w", err)
	}

	body, err := json.Marshal(msg)
	if err != nil {
		return fmt.Errorf("marshal task %s: %w", msg.TaskID, err)
	}

	ch, confirmation, err := p.publish(ctx, msg.TaskID, body)
	if err != nil {
		return err
	}

	// Wait for the broker outside the mutex: a slow broker must not serialize
	// unrelated uploads. Multiple confirmations may be outstanding on one
	// channel, which is exactly what publisher confirms are designed for.
	select {
	case <-confirmation.Done():
		if !confirmation.Acked() {
			// Recreate the channel and topology on the next publish.
			p.invalidate(ch)
			return fmt.Errorf("publish task %s: nacked by broker", msg.TaskID)
		}
		return nil
	case <-ctx.Done():
		// The broker may still confirm this message after the caller gave up.
		// Keep the channel so that its confirmation resolves normally instead
		// of discarding the outcome by reconnecting.
		return fmt.Errorf("publish task %s: %w", msg.TaskID, ctx.Err())
	}
}

// publish sends the message while holding the channel mutex and returns the
// deferred confirmation for the caller to await outside the lock.
func (p *Publisher) publish(ctx context.Context, taskID string, body []byte) (*amqp.Channel, *amqp.DeferredConfirmation, error) {
	p.mu.Lock()
	defer p.mu.Unlock()

	ch, err := p.channelLocked(ctx)
	if err != nil {
		return nil, nil, err
	}

	confirmation, err := ch.PublishWithDeferredConfirmWithContext(
		ctx,
		"",              // default exchange
		QueueImageTasks, // routing key = queue name
		false,           // mandatory
		false,           // immediate
		amqp.Publishing{
			ContentType:  "application/json",
			DeliveryMode: amqp.Persistent,
			MessageId:    taskID,
			Timestamp:    time.Now().UTC(),
			Body:         body,
		},
	)
	if err != nil {
		// The channel state after a failed publish is unknown.
		p.resetLocked()
		return nil, nil, fmt.Errorf("publish task %s: %w", taskID, err)
	}
	return ch, confirmation, nil
}

// Close closes the publisher channel. It is safe to call more than once.
func (p *Publisher) Close() error {
	p.mu.Lock()
	defer p.mu.Unlock()

	if p.ch == nil {
		return nil
	}
	err := p.ch.Close()
	p.ch = nil
	if err != nil && !errors.Is(err, amqp.ErrClosed) {
		return fmt.Errorf("close publisher channel: %w", err)
	}
	return nil
}

func (p *Publisher) channelLocked(ctx context.Context) (*amqp.Channel, error) {
	if p.ch != nil {
		return p.ch, nil
	}

	ch, err := p.connector.NewChannel(ctx)
	if err != nil {
		return nil, err
	}
	if err := ch.Confirm(false); err != nil {
		closeChannel(ch)
		return nil, fmt.Errorf("enable publisher confirms: %w", err)
	}
	// Re-declaring durable queues on each new channel costs one RTT but keeps
	// the publisher working if the broker lost its definitions (for example,
	// an operator wiped rabbitmq_data). The calls are idempotent.
	if err := DeclareTopology(ch); err != nil {
		closeChannel(ch)
		return nil, err
	}

	p.ch = ch
	return ch, nil
}

func (p *Publisher) resetLocked() {
	if p.ch == nil {
		return
	}
	closeChannel(p.ch)
	p.ch = nil
}

// invalidate closes ch only if it is still the current channel. A confirmation
// waiter must not replace a channel that another goroutine already recreated.
func (p *Publisher) invalidate(ch *amqp.Channel) {
	p.mu.Lock()
	defer p.mu.Unlock()

	if p.ch != ch {
		return
	}
	p.resetLocked()
}
