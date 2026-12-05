package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"apvs/internal/domain"
)

type fakeLister struct {
	tasks   []domain.Task
	err     error
	batchID string
}

func (f *fakeLister) List(_ context.Context, batchID string) ([]domain.Task, error) {
	f.batchID = batchID
	return f.tasks, f.err
}

func TestListTasks_Success(t *testing.T) {
	t.Parallel()

	workerID := "cpp-worker-1"
	duration := int64(38)
	errorText := "decode failed"

	lister := &fakeLister{tasks: []domain.Task{
		{
			ID:       "0123456789abcdef",
			BatchID:  "b-1",
			Filename: "cat.jpg",
			Filter:   domain.FilterGrayscale,
			Status:   domain.StatusPending,
		},
		{
			ID:         "fedcba9876543210",
			BatchID:    "b-1",
			Filename:   "dog.png",
			Filter:     domain.FilterInvert,
			Status:     domain.StatusFailed,
			WorkerID:   &workerID,
			DurationMS: &duration,
			Error:      &errorText,
		},
	}}

	router := NewRouter(Dependencies{Logger: discardLogger(), Tasks: lister})

	req := httptest.NewRequest(http.MethodGet, "/api/tasks?batch_id=b-1", nil)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
	}
	if lister.batchID != "b-1" {
		t.Fatalf("batchID = %q, want %q", lister.batchID, "b-1")
	}

	var body []taskResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if len(body) != 2 {
		t.Fatalf("len(body) = %d, want 2", len(body))
	}
	if body[0].WorkerID != nil || body[0].DurationMS != nil || body[0].Error != nil {
		t.Fatalf("pending task has non-nil fields: %+v", body[0])
	}
	if body[1].WorkerID == nil || *body[1].WorkerID != workerID {
		t.Fatalf("worker_id = %v, want %q", body[1].WorkerID, workerID)
	}
	if body[1].DurationMS == nil || *body[1].DurationMS != duration {
		t.Fatalf("duration_ms = %v, want %d", body[1].DurationMS, duration)
	}
	if body[1].Error == nil || *body[1].Error != errorText {
		t.Fatalf("error = %v, want %q", body[1].Error, errorText)
	}
}

func TestListTasks_EmptyReturnsArray(t *testing.T) {
	t.Parallel()

	router := NewRouter(Dependencies{Logger: discardLogger(), Tasks: &fakeLister{}})

	req := httptest.NewRequest(http.MethodGet, "/api/tasks", nil)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
	}
	if got := strings.TrimSpace(rec.Body.String()); got != "[]" {
		t.Fatalf("body = %q, want %q", got, "[]")
	}
}

func TestListTasks_Error(t *testing.T) {
	t.Parallel()

	router := NewRouter(Dependencies{
		Logger: discardLogger(),
		Tasks:  &fakeLister{err: errors.New("database is locked")},
	})

	req := httptest.NewRequest(http.MethodGet, "/api/tasks", nil)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusInternalServerError)
	}
}

func TestListTasks_MissingService(t *testing.T) {
	t.Parallel()

	router := NewRouter(Dependencies{Logger: discardLogger()})

	req := httptest.NewRequest(http.MethodGet, "/api/tasks", nil)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusInternalServerError)
	}
}
