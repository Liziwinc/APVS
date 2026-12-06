package rabbitmq

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"math/rand/v2"
	"time"

	amqp "github.com/rabbitmq/amqp091-go"

	"apvs/internal/domain"
)

const (
	defaultResultPrefetch = 10
	defaultConsumerTag    = "apvs-api-results"
	minBackoff            = time.Second
	maxBackoff            = 30 * time.Second
)

// ResultHandlerFunc applies a worker result. Returning an error marks the
// delivery as a transient failure and requeues it.
type ResultHandlerFunc func(ctx context.Context, result domain.Result) error

// ConsumerOptions configures the result consumer.
type ConsumerOptions struct {
	Prefetch    int
	ConsumerTag string
}

// Consumer consumes image_results and settles each delivery manually.
type Consumer struct {
	connector   *Connector
	handler     ResultHandlerFunc
	logger      *slog.Logger
	prefetch    int
	consumerTag string
}

// NewConsumer returns a result consumer. Nil logger falls back to slog.Default.
func NewConsumer(connector *Connector, handler ResultHandlerFunc, logger *slog.Logger, opts ConsumerOptions) *Consumer {
	if logger == nil {
		logger = slog.Default()
	}
	if opts.Prefetch <= 0 {
		opts.Prefetch = defaultResultPrefetch
	}
	if opts.ConsumerTag == "" {
		opts.ConsumerTag = defaultConsumerTag
	}

	return &Consumer{
		connector:   connector,
		handler:     handler,
		logger:      logger,
		prefetch:    opts.Prefetch,
		consumerTag: opts.ConsumerTag,
	}
}

// Run consumes results until ctx is cancelled, reconnecting with backoff on
// connection or channel failures.
func (c *Consumer) Run(ctx context.Context) error {
	backoff := minBackoff

	for {
		handled, err := c.runOnce(ctx)
		if ctx.Err() != nil {
			return nil
		}
		if handled > 0 {
			backoff = minBackoff
		}
		if err != nil {
			c.logger.Warn("result consumer disconnected",
				"queue", QueueImageResults,
				"error", err,
				"retry_in", backoff.String(),
			)
		}

		select {
		case <-ctx.Done():
			return nil
		case <-time.After(jitter(backoff)):
		}

		if backoff < maxBackoff {
			backoff *= 2
			if backoff > maxBackoff {
				backoff = maxBackoff
			}
		}
	}
}

// runOnce consumes until the delivery channel closes. It returns the number of
// successfully acked results so Run can reset its backoff after real progress.
func (c *Consumer) runOnce(ctx context.Context) (int, error) {
	ch, err := c.connector.NewChannel(ctx)
	if err != nil {
		return 0, err
	}
	defer closeChannel(ch)

	if err := DeclareTopology(ch); err != nil {
		return 0, err
	}
	if err := ch.Qos(c.prefetch, 0, false); err != nil {
		return 0, fmt.Errorf("set prefetch %d: %w", c.prefetch, err)
	}

	deliveries, err := ch.ConsumeWithContext(
		ctx,
		QueueImageResults,
		c.consumerTag,
		false, // autoAck
		false, // exclusive
		false, // noLocal
		false, // noWait
		nil,
	)
	if err != nil {
		return 0, fmt.Errorf("consume %s: %w", QueueImageResults, err)
	}

	c.logger.Info("result consumer started", "queue", QueueImageResults, "prefetch", c.prefetch)

	handled := 0
	for delivery := range deliveries {
		if ctx.Err() != nil {
			// Leave the delivery unacked: closing the channel requeues it.
			return handled, nil
		}
		acked, retryErr := c.handleDelivery(ctx, delivery)
		if acked {
			handled++
		}
		if retryErr != nil {
			// Close the channel and let Run apply its reconnect backoff. The
			// unacked delivery (and the rest of the prefetch window) is
			// requeued instead of blocking the whole loop on time.Sleep.
			return handled, retryErr
		}
	}

	if ctx.Err() != nil {
		return handled, nil
	}
	return handled, errors.New("deliveries channel closed")
}

// handleDelivery settles one delivery and reports whether it was acked. A
// non-nil error means the failure is transient: the delivery was requeued and
// the caller should stop consuming so Run can back off before reconnecting.
func (c *Consumer) handleDelivery(ctx context.Context, delivery amqp.Delivery) (bool, error) {
	result, err := DecodeResult(delivery.Body)
	if err != nil {
		c.logger.Warn("discarding invalid result",
			"delivery_tag", delivery.DeliveryTag,
			"error", err,
		)
		if nackErr := delivery.Nack(false, false); nackErr != nil {
			c.logger.Error("nack invalid result failed", "error", nackErr)
		}
		return false, nil
	}

	if err := c.handler(ctx, result); err != nil {
		if ctx.Err() != nil {
			return false, nil
		}
		c.logger.Error("apply result failed",
			"task_id", result.TaskID,
			"status", result.Status,
			"error", err,
		)
		if nackErr := delivery.Nack(false, true); nackErr != nil {
			c.logger.Error("requeue result failed", "task_id", result.TaskID, "error", nackErr)
		}
		return false, fmt.Errorf("apply result %s: %w", result.TaskID, err)
	}

	if err := delivery.Ack(false); err != nil {
		// The broker may redeliver; applying a result is idempotent.
		c.logger.Error("ack result failed", "task_id", result.TaskID, "error", err)
		return false, nil
	}
	return true, nil
}

func jitter(d time.Duration) time.Duration {
	factor := 0.8 + 0.4*rand.Float64()
	return time.Duration(float64(d) * factor)
}
