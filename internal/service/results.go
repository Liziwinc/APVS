package service

import (
	"context"
	"errors"
	"fmt"
	"log/slog"

	"apvs/internal/domain"
)

// TaskStore is the repository subset used by the result applier.
type TaskStore interface {
	ApplyResult(ctx context.Context, result domain.Result) (bool, error)
	Get(ctx context.Context, taskID string) (*domain.Task, error)
}

// ResultApplier applies worker results to stored tasks.
type ResultApplier struct {
	store  TaskStore
	logger *slog.Logger
}

// NewResultApplier returns an applier backed by store.
func NewResultApplier(store TaskStore, logger *slog.Logger) *ResultApplier {
	if logger == nil {
		logger = slog.Default()
	}
	return &ResultApplier{store: store, logger: logger}
}

// HandleResult applies a result idempotently.
//
// A duplicate result (the task is already terminal) and a result for an
// unknown task are logged and treated as handled, so the consumer can ack the
// delivery instead of requeueing it forever.
func (a *ResultApplier) HandleResult(ctx context.Context, result domain.Result) error {
	updated, err := a.store.ApplyResult(ctx, result)
	if err != nil {
		return fmt.Errorf("apply result %s: %w", result.TaskID, err)
	}
	if updated {
		a.logger.Info("task result applied",
			"task_id", result.TaskID,
			"status", result.Status,
			"worker_id", result.WorkerID,
			"duration_ms", result.DurationMS,
		)
		return nil
	}

	task, err := a.store.Get(ctx, result.TaskID)
	if errors.Is(err, domain.ErrTaskNotFound) {
		a.logger.Warn("result for unknown task",
			"task_id", result.TaskID,
			"status", result.Status,
			"worker_id", result.WorkerID,
		)
		return nil
	}
	if err != nil {
		return fmt.Errorf("lookup task %s: %w", result.TaskID, err)
	}

	a.logger.Info("duplicate result ignored",
		"task_id", result.TaskID,
		"incoming_status", result.Status,
		"current_status", task.Status,
	)
	return nil
}
