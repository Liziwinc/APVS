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
)

// DeclareTopology idempotently declares the durable queues used by the system.
func DeclareTopology(ch *amqp.Channel) error {
	for _, queue := range []string{QueueImageTasks, QueueImageResults} {
		if _, err := ch.QueueDeclare(queue, true, false, false, false, nil); err != nil {
			return fmt.Errorf("declare queue %s: %w", queue, err)
		}
	}
	return nil
}
