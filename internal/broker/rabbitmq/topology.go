package rabbitmq

import (
	"fmt"

	amqp "github.com/rabbitmq/amqp091-go"
)

const (
	// QueueImageTasks carries tasks from the API to C++ workers.
	QueueImageTasks = "image_tasks"
	// QueueImageResults carries results from C++ workers to the API.
	QueueImageResults = "image_results"
	// QueueImageResultsDLQ keeps poison results (broken JSON, unknown status,
	// exhausted retries) for inspection instead of dropping them silently.
	QueueImageResultsDLQ = "image_results.dlq"
)

// DeclareTopology idempotently declares the durable queues used by the system.
func DeclareTopology(ch *amqp.Channel) error {
	for _, queue := range []string{QueueImageTasks, QueueImageResults, QueueImageResultsDLQ} {
		if _, err := ch.QueueDeclare(queue, true, false, false, false, nil); err != nil {
			return fmt.Errorf("declare queue %s: %w", queue, err)
		}
	}
	return nil
}
