package service

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"apvs/internal/domain"
	"apvs/internal/storage"
)

// TaskQueries reads tasks for the HTTP API.
type TaskQueries interface {
	Get(ctx context.Context, taskID string) (*domain.Task, error)
	List(ctx context.Context, batchID string, limit, offset int) ([]domain.Task, error)
}

// ImageStorage resolves paths of stored input and output images.
type ImageStorage interface {
	ResolveInput(taskID string) (string, error)
	ResolveOutput(taskID string) (string, error)
}

// TaskService exposes tasks and images to the HTTP layer.
type TaskService struct {
	store  TaskQueries
	images ImageStorage
}

// NewTaskService returns a task service with the given dependencies.
func NewTaskService(store TaskQueries, images ImageStorage) *TaskService {
	return &TaskService{store: store, images: images}
}

// List returns tasks of one batch (or all tasks) with optional pagination.
// limit <= 0 means no limit.
func (s *TaskService) List(ctx context.Context, batchID string, limit, offset int) ([]domain.Task, error) {
	tasks, err := s.store.List(ctx, strings.TrimSpace(batchID), limit, offset)
	if err != nil {
		return nil, fmt.Errorf("list tasks: %w", err)
	}
	return tasks, nil
}

// ResolveImage returns the path of an input or output image for a known task.
func (s *TaskService) ResolveImage(ctx context.Context, kind, taskID string) (string, error) {
	switch kind {
	case "input", "output":
	default:
		return "", fmt.Errorf("%w: %q", ErrInvalidImageType, kind)
	}

	if _, err := s.store.Get(ctx, taskID); err != nil {
		if errors.Is(err, domain.ErrTaskNotFound) {
			return "", domain.ErrTaskNotFound
		}
		return "", fmt.Errorf("lookup task %s: %w", taskID, err)
	}

	var (
		path string
		err  error
	)
	switch kind {
	case "input":
		path, err = s.images.ResolveInput(taskID)
	case "output":
		path, err = s.images.ResolveOutput(taskID)
	}

	if errors.Is(err, storage.ErrFileNotFound) || errors.Is(err, storage.ErrInvalidTaskID) {
		return "", fmt.Errorf("%w: %s", ErrImageNotFound, taskID)
	}
	if err != nil {
		return "", fmt.Errorf("resolve %s image %s: %w", kind, taskID, err)
	}
	return path, nil
}
