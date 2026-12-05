package httpapi

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"apvs/internal/domain"
	"apvs/internal/service"
)

const testTaskID = "0123456789abcdef"

type fakeResolver struct {
	path   string
	err    error
	kind   string
	taskID string
}

func (f *fakeResolver) ResolveImage(_ context.Context, kind, taskID string) (string, error) {
	f.kind = kind
	f.taskID = taskID
	return f.path, f.err
}

func writeTestImage(t *testing.T, content string) string {
	t.Helper()

	path := filepath.Join(t.TempDir(), "image.jpg")
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("WriteFile() error = %v", err)
	}
	return path
}

func TestGetImage_Success(t *testing.T) {
	t.Parallel()

	path := writeTestImage(t, "0123456789")
	resolver := &fakeResolver{path: path}
	router := NewRouter(Dependencies{Logger: discardLogger(), Images: resolver})

	req := httptest.NewRequest(http.MethodGet, "/api/images/input/"+testTaskID, nil)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
	}
	if rec.Body.String() != "0123456789" {
		t.Fatalf("body = %q, want %q", rec.Body.String(), "0123456789")
	}
	if got := rec.Header().Get("Content-Type"); got != "image/jpeg" {
		t.Fatalf("Content-Type = %q, want %q", got, "image/jpeg")
	}
	if resolver.kind != "input" || resolver.taskID != testTaskID {
		t.Fatalf("resolver got kind=%q task=%q", resolver.kind, resolver.taskID)
	}
}

func TestGetImage_RangeRequest(t *testing.T) {
	t.Parallel()

	path := writeTestImage(t, "0123456789")
	router := NewRouter(Dependencies{Logger: discardLogger(), Images: &fakeResolver{path: path}})

	req := httptest.NewRequest(http.MethodGet, "/api/images/output/"+testTaskID, nil)
	req.Header.Set("Range", "bytes=0-3")
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusPartialContent {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusPartialContent)
	}
	if rec.Body.String() != "0123" {
		t.Fatalf("body = %q, want %q", rec.Body.String(), "0123")
	}
	if got := rec.Header().Get("Content-Range"); got != "bytes 0-3/10" {
		t.Fatalf("Content-Range = %q, want %q", got, "bytes 0-3/10")
	}
}

func TestGetImage_NotFound(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		err  error
	}{
		{name: "unknown task", err: domain.ErrTaskNotFound},
		{name: "missing file", err: service.ErrImageNotFound},
		{name: "invalid type", err: service.ErrInvalidImageType},
	}

	for _, tt := range tests {
		tt := tt
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			router := NewRouter(Dependencies{
				Logger: discardLogger(),
				Images: &fakeResolver{err: tt.err},
			})

			req := httptest.NewRequest(http.MethodGet, "/api/images/input/"+testTaskID, nil)
			rec := httptest.NewRecorder()
			router.ServeHTTP(rec, req)

			if rec.Code != http.StatusNotFound {
				t.Fatalf("status = %d, want %d", rec.Code, http.StatusNotFound)
			}
		})
	}
}

func TestGetImage_InternalError(t *testing.T) {
	t.Parallel()

	router := NewRouter(Dependencies{
		Logger: discardLogger(),
		Images: &fakeResolver{err: errors.New("disk failure")},
	})

	req := httptest.NewRequest(http.MethodGet, "/api/images/input/"+testTaskID, nil)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusInternalServerError)
	}
}

func TestGetImage_MissingService(t *testing.T) {
	t.Parallel()

	router := NewRouter(Dependencies{Logger: discardLogger()})

	req := httptest.NewRequest(http.MethodGet, "/api/images/input/"+testTaskID, nil)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusInternalServerError)
	}
}
