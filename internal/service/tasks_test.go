package service

import (
	"context"
	"errors"
	"testing"

	"apvs/internal/domain"
	"apvs/internal/storage"
)

type fakeTaskQueries struct {
	task     *domain.Task
	getErr   error
	getCalls int
	tasks    []domain.Task
	listErr  error
	batchID  string
	limit    int
	offset   int
}

func (f *fakeTaskQueries) Get(context.Context, string) (*domain.Task, error) {
	f.getCalls++
	if f.getErr != nil {
		return nil, f.getErr
	}
	return f.task, nil
}

func (f *fakeTaskQueries) List(_ context.Context, batchID string, limit, offset int) ([]domain.Task, error) {
	f.batchID = batchID
	f.limit = limit
	f.offset = offset
	if f.listErr != nil {
		return nil, f.listErr
	}
	return f.tasks, nil
}

type fakeImageStore struct {
	inputPath  string
	inputErr   error
	outputPath string
	outputErr  error
}

func (f *fakeImageStore) ResolveInput(string) (string, error) {
	return f.inputPath, f.inputErr
}

func (f *fakeImageStore) ResolveOutput(string) (string, error) {
	return f.outputPath, f.outputErr
}

func TestTaskService_List_TrimsBatchID(t *testing.T) {
	t.Parallel()

	store := &fakeTaskQueries{tasks: []domain.Task{{ID: testTaskID}}}
	svc := NewTaskService(store, &fakeImageStore{})

	tasks, err := svc.List(context.Background(), "  b-1  ", 25, 50)
	if err != nil {
		t.Fatalf("List() error = %v", err)
	}
	if len(tasks) != 1 {
		t.Fatalf("len(tasks) = %d, want 1", len(tasks))
	}
	if store.batchID != "b-1" {
		t.Fatalf("batchID = %q, want %q", store.batchID, "b-1")
	}
	if store.limit != 25 || store.offset != 50 {
		t.Fatalf("pagination = %d/%d, want 25/50", store.limit, store.offset)
	}
}

func TestTaskService_List_Error(t *testing.T) {
	t.Parallel()

	listErr := errors.New("database is locked")
	svc := NewTaskService(&fakeTaskQueries{listErr: listErr}, &fakeImageStore{})

	_, err := svc.List(context.Background(), "", 0, 0)
	if !errors.Is(err, listErr) {
		t.Fatalf("List() error = %v, want %v", err, listErr)
	}
}

func TestTaskService_ResolveImage(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		kind     string
		images   *fakeImageStore
		wantPath string
		wantErr  error
		wantGet  bool
	}{
		{
			name:     "input",
			kind:     "input",
			images:   &fakeImageStore{inputPath: "/data/input/a.png"},
			wantPath: "/data/input/a.png",
			wantGet:  true,
		},
		{
			name:     "output",
			kind:     "output",
			images:   &fakeImageStore{outputPath: "/data/output/a.jpg"},
			wantPath: "/data/output/a.jpg",
			wantGet:  true,
		},
		{
			name:    "missing input",
			kind:    "input",
			images:  &fakeImageStore{inputErr: storage.ErrFileNotFound},
			wantErr: ErrImageNotFound,
			wantGet: true,
		},
		{
			name:    "missing output",
			kind:    "output",
			images:  &fakeImageStore{outputErr: storage.ErrFileNotFound},
			wantErr: ErrImageNotFound,
			wantGet: true,
		},
		{
			name:    "invalid type",
			kind:    "thumbnail",
			images:  &fakeImageStore{},
			wantErr: ErrInvalidImageType,
			wantGet: false,
		},
	}

	for _, tt := range tests {
		tt := tt
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			store := &fakeTaskQueries{task: &domain.Task{ID: testTaskID, Status: domain.StatusDone}}
			svc := NewTaskService(store, tt.images)

			path, err := svc.ResolveImage(context.Background(), tt.kind, testTaskID)
			if tt.wantErr != nil {
				if !errors.Is(err, tt.wantErr) {
					t.Fatalf("ResolveImage() error = %v, want %v", err, tt.wantErr)
				}
			} else if err != nil {
				t.Fatalf("ResolveImage() error = %v", err)
			}
			if err == nil && path != tt.wantPath {
				t.Fatalf("path = %q, want %q", path, tt.wantPath)
			}
			if (store.getCalls > 0) != tt.wantGet {
				t.Fatalf("Get calls = %d, wantGet = %v", store.getCalls, tt.wantGet)
			}
		})
	}
}

func TestTaskService_ResolveImage_UnknownTask(t *testing.T) {
	t.Parallel()

	store := &fakeTaskQueries{getErr: domain.ErrTaskNotFound}
	svc := NewTaskService(store, &fakeImageStore{inputPath: "/data/input/a.jpg"})

	_, err := svc.ResolveImage(context.Background(), "input", testTaskID)
	if !errors.Is(err, domain.ErrTaskNotFound) {
		t.Fatalf("ResolveImage() error = %v, want domain.ErrTaskNotFound", err)
	}
}

func TestTaskService_ResolveImage_GetError(t *testing.T) {
	t.Parallel()

	getErr := errors.New("database is locked")
	store := &fakeTaskQueries{getErr: getErr}
	svc := NewTaskService(store, &fakeImageStore{})

	_, err := svc.ResolveImage(context.Background(), "input", testTaskID)
	if !errors.Is(err, getErr) {
		t.Fatalf("ResolveImage() error = %v, want %v", err, getErr)
	}
}

func TestTaskService_ResolveImage_StorageError(t *testing.T) {
	t.Parallel()

	storageErr := errors.New("permission denied")
	store := &fakeTaskQueries{task: &domain.Task{ID: testTaskID}}
	svc := NewTaskService(store, &fakeImageStore{inputErr: storageErr})

	_, err := svc.ResolveImage(context.Background(), "input", testTaskID)
	if !errors.Is(err, storageErr) {
		t.Fatalf("ResolveImage() error = %v, want %v", err, storageErr)
	}
}
