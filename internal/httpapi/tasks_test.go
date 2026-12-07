package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"apvs/internal/domain"
)

type fakeLister struct {
	tasks   []domain.Task
	err     error
	batchID string
	limit   int
	offset  int
}

func (f *fakeLister) List(_ context.Context, batchID string, limit, offset int) ([]domain.Task, error) {
	f.batchID = batchID
	f.limit = limit
	f.offset = offset
	return f.tasks, f.err
}

func TestListTasks_Success(t *testing.T) {
	t.Parallel()

	workerID := "cpp-worker-1"
	duration := int64(38)
	errorText := "decode failed"
	createdAt := time.Date(2026, 12, 4, 9, 15, 2, 123456789, time.UTC)
	updatedAt := createdAt.Add(38 * time.Millisecond)

	lister := &fakeLister{tasks: []domain.Task{
		{
			ID:        "0123456789abcdef",
			BatchID:   "b-1",
			Filename:  "cat.jpg",
			Filter:    domain.FilterGrayscale,
			Status:    domain.StatusPending,
			CreatedAt: createdAt,
			UpdatedAt: createdAt,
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
			CreatedAt:  createdAt,
			UpdatedAt:  updatedAt,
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
	if lister.limit != defaultTaskListLimit || lister.offset != 0 {
		t.Fatalf("pagination = %d/%d, want %d/0", lister.limit, lister.offset, defaultTaskListLimit)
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
	if body[0].CreatedAt != "2026-12-04T09:15:02.123456789Z" {
		t.Fatalf("created_at = %q", body[0].CreatedAt)
	}
	if body[1].UpdatedAt != "2026-12-04T09:15:02.161456789Z" {
		t.Fatalf("updated_at = %q", body[1].UpdatedAt)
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

func TestListTasks_Pagination(t *testing.T) {
	t.Parallel()

	lister := &fakeLister{}
	router := NewRouter(Dependencies{Logger: discardLogger(), Tasks: lister})

	req := httptest.NewRequest(http.MethodGet, "/api/tasks?limit=25&offset=50", nil)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
	}
	if lister.limit != 25 || lister.offset != 50 {
		t.Fatalf("pagination = %d/%d, want 25/50", lister.limit, lister.offset)
	}
}

func TestListTasks_RejectsInvalidPagination(t *testing.T) {
	t.Parallel()

	tests := []string{
		"?limit=0",
		"?limit=-1",
		"?limit=abc",
		"?limit=999999",
		"?offset=-1",
		"?offset=abc",
	}

	for _, query := range tests {
		t.Run(query, func(t *testing.T) {
			t.Parallel()

			router := NewRouter(Dependencies{Logger: discardLogger(), Tasks: &fakeLister{}})
			req := httptest.NewRequest(http.MethodGet, "/api/tasks"+query, nil)
			rec := httptest.NewRecorder()
			router.ServeHTTP(rec, req)

			if rec.Code != http.StatusBadRequest {
				t.Fatalf("status = %d, want %d", rec.Code, http.StatusBadRequest)
			}
			if ct := rec.Header().Get("Content-Type"); !strings.HasPrefix(ct, "application/json") {
				t.Fatalf("Content-Type = %q, want application/json", ct)
			}
		})
	}
}
