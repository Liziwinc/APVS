package service

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"testing"

	"apvs/internal/domain"
)

const testTaskID = "0123456789abcdef"

type fakeStore struct {
	updated  bool
	applyErr error
	task     *domain.Task
	getErr   error
}

func (f fakeStore) ApplyResult(context.Context, domain.Result) (bool, error) {
	return f.updated, f.applyErr
}

func (f fakeStore) Get(context.Context, string) (*domain.Task, error) {
	if f.getErr != nil {
		return nil, f.getErr
	}
	return f.task, nil
}

func newTestApplier(store TaskStore) *ResultApplier {
	return NewResultApplier(store, slog.New(slog.NewTextHandler(io.Discard, nil)))
}

func testResult() domain.Result {
	return domain.Result{
		TaskID:     testTaskID,
		Status:     domain.StatusDone,
		WorkerID:   "cpp-worker-1",
		DurationMS: 38,
	}
}

func TestResultApplier_Applied(t *testing.T) {
	t.Parallel()

	applier := newTestApplier(fakeStore{updated: true})

	if err := applier.HandleResult(context.Background(), testResult()); err != nil {
		t.Fatalf("HandleResult() error = %v", err)
	}
}

func TestResultApplier_Duplicate(t *testing.T) {
	t.Parallel()

	status := domain.StatusDone
	applier := newTestApplier(fakeStore{
		updated: false,
		task:    &domain.Task{ID: testTaskID, Status: status},
	})

	if err := applier.HandleResult(context.Background(), testResult()); err != nil {
		t.Fatalf("HandleResult() error = %v", err)
	}
}

func TestResultApplier_UnknownTask(t *testing.T) {
	t.Parallel()

	applier := newTestApplier(fakeStore{
		updated: false,
		getErr:  domain.ErrTaskNotFound,
	})

	if err := applier.HandleResult(context.Background(), testResult()); err != nil {
		t.Fatalf("HandleResult() error = %v", err)
	}
}

func TestResultApplier_ApplyError(t *testing.T) {
	t.Parallel()

	applyErr := errors.New("database is locked")
	applier := newTestApplier(fakeStore{applyErr: applyErr})

	err := applier.HandleResult(context.Background(), testResult())
	if !errors.Is(err, applyErr) {
		t.Fatalf("HandleResult() error = %v, want %v", err, applyErr)
	}
}

func TestResultApplier_GetError(t *testing.T) {
	t.Parallel()

	getErr := errors.New("disk i/o error")
	applier := newTestApplier(fakeStore{
		updated: false,
		getErr:  getErr,
	})

	err := applier.HandleResult(context.Background(), testResult())
	if !errors.Is(err, getErr) {
		t.Fatalf("HandleResult() error = %v, want %v", err, getErr)
	}
}
