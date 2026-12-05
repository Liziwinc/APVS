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

	p.mu.Lock()
	defer p.mu.Unlock()

	ch, err := p.channelLocked(ctx)
	if err != nil {
		return err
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
			MessageId:    msg.TaskID,
			Timestamp:    time.Now().UTC(),
			Body:         body,
		},
	)
	if err != nil {
		p.resetLocked()
		return fmt.Errorf("publish task %s: %w", msg.TaskID, err)
	}

	select {
	case <-confirmation.Done():
		if !confirmation.Acked() {
			// Recreate the channel and topology on the next publish.
			p.resetLocked()
			return fmt.Errorf("publish task %s: nacked by broker", msg.TaskID)
		}
		return nil
	case <-ctx.Done():
		// The broker may still deliver the message; do not reuse this channel
		// because its pending confirmation state is unknown.
		p.resetLocked()
		return fmt.Errorf("publish task %s: %w", msg.TaskID, ctx.Err())
	}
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
	if err := DeclareTopology(ch); err != nil {
		closeChannel(ch)
		return nil, err
	}

	p.ch = ch
	return ch, nil
}

func (p *Publisher) resetLocked() {
	closeChannel(p.ch)
	p.ch = nil
}
