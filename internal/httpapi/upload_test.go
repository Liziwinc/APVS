package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"math"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"apvs/internal/domain"
	"apvs/internal/service"
)

func discardLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}

type fakeUploader struct {
	result service.BatchResult
	err    error
}

func (f *fakeUploader) Upload(context.Context, *multipart.Reader) (service.BatchResult, error) {
	return f.result, f.err
}

func TestUpload_PublishFailureIncludesBatchID(t *testing.T) {
	t.Parallel()

	router := NewRouter(Dependencies{
		Logger: discardLogger(),
		Uploader: &fakeUploader{
			result: service.BatchResult{BatchID: "b-partial", Count: 3},
			err:    service.ErrPublishFailed,
		},
	})

	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, newUploadRequest(t))

	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusServiceUnavailable)
	}

	var body errorResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if body.BatchID != "b-partial" {
		t.Fatalf("batch_id = %q, want %q", body.BatchID, "b-partial")
	}
}

func TestUpload_RejectsWhenCapacityExhausted(t *testing.T) {
	t.Parallel()

	api := &API{
		logger:    discardLogger(),
		uploader:  &fakeUploader{},
		uploadSem: make(chan struct{}, 1),
	}
	api.uploadSem <- struct{}{}

	rec := httptest.NewRecorder()
	api.upload(rec, newUploadRequest(t))

	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusServiceUnavailable)
	}
}

func newUploadRequest(t *testing.T) *http.Request {
	t.Helper()

	var body bytes.Buffer
	writer := multipart.NewWriter(&body)

	if err := writer.WriteField("filter", "grayscale"); err != nil {
		t.Fatalf("WriteField() error = %v", err)
	}
	part, err := writer.CreateFormFile("files", "cat.jpg")
	if err != nil {
		t.Fatalf("CreateFormFile() error = %v", err)
	}
	if _, err := part.Write([]byte("image")); err != nil {
		t.Fatalf("write file part: %v", err)
	}
	if err := writer.Close(); err != nil {
		t.Fatalf("Close() error = %v", err)
	}

	req := httptest.NewRequest(http.MethodPost, "/api/upload", &body)
	req.Header.Set("Content-Type", writer.FormDataContentType())
	return req
}

// readingUploader drains the multipart body like the real service does, so a
// MaxBytesReader violation surfaces as a read error.
type readingUploader struct{}

func (readingUploader) Upload(_ context.Context, reader *multipart.Reader) (service.BatchResult, error) {
	for {
		part, err := reader.NextPart()
		if errors.Is(err, io.EOF) {
			return service.BatchResult{}, nil
		}
		if err != nil {
			return service.BatchResult{}, err
		}
		if _, err := io.Copy(io.Discard, part); err != nil {
			return service.BatchResult{}, err
		}
	}
}

func TestUpload_RealBodyOverLimitReturns413(t *testing.T) {
	t.Parallel()

	router := NewRouter(Dependencies{
		Logger:        discardLogger(),
		Uploader:      readingUploader{},
		MaxBatchBytes: 64,
	})

	// maxUploadBody adds a fixed multipart overhead, so the body must be
	// comfortably larger than one mebibyte to trip MaxBytesReader.
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	if err := writer.WriteField("filter", "grayscale"); err != nil {
		t.Fatalf("WriteField() error = %v", err)
	}
	part, err := writer.CreateFormFile("files", "big.jpg")
	if err != nil {
		t.Fatalf("CreateFormFile() error = %v", err)
	}
	if _, err := part.Write(bytes.Repeat([]byte("x"), 2<<20)); err != nil {
		t.Fatalf("write file part: %v", err)
	}
	if err := writer.Close(); err != nil {
		t.Fatalf("Close() error = %v", err)
	}

	req := httptest.NewRequest(http.MethodPost, "/api/upload", &body)
	req.Header.Set("Content-Type", writer.FormDataContentType())

	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("status = %d, want %d; body = %s", rec.Code, http.StatusRequestEntityTooLarge, rec.Body.String())
	}
}

func TestUpload_Success(t *testing.T) {
	t.Parallel()

	router := NewRouter(Dependencies{
		Logger:   discardLogger(),
		Uploader: &fakeUploader{result: service.BatchResult{BatchID: "b-1", Count: 2}},
	})

	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, newUploadRequest(t))

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
	}

	var body uploadResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if body.BatchID != "b-1" || body.Count != 2 {
		t.Fatalf("body = %+v, want {b-1 2}", body)
	}
}

func TestUpload_ErrorMapping(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name       string
		err        error
		wantStatus int
	}{
		{name: "no files", err: service.ErrNoFiles, wantStatus: http.StatusBadRequest},
		{name: "invalid filter", err: domain.ErrInvalidFilter, wantStatus: http.StatusBadRequest},
		{name: "unsupported image", err: service.ErrUnsupportedImage, wantStatus: http.StatusBadRequest},
		{name: "invalid upload", err: service.ErrInvalidUpload, wantStatus: http.StatusBadRequest},
		{name: "too many files", err: service.ErrTooManyFiles, wantStatus: http.StatusRequestEntityTooLarge},
		{name: "file too large", err: service.ErrFileTooLarge, wantStatus: http.StatusRequestEntityTooLarge},
		{name: "batch too large", err: service.ErrBatchTooLarge, wantStatus: http.StatusRequestEntityTooLarge},
		{name: "filter after files", err: service.ErrFilterOrder, wantStatus: http.StatusBadRequest},
		{name: "body too large", err: &http.MaxBytesError{Limit: 1}, wantStatus: http.StatusRequestEntityTooLarge},
		{name: "publish failed", err: service.ErrPublishFailed, wantStatus: http.StatusServiceUnavailable},
		{name: "internal", err: errors.New("boom"), wantStatus: http.StatusInternalServerError},
	}

	for _, tt := range tests {
		tt := tt
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			router := NewRouter(Dependencies{
				Logger:   discardLogger(),
				Uploader: &fakeUploader{err: tt.err},
			})

			rec := httptest.NewRecorder()
			router.ServeHTTP(rec, newUploadRequest(t))

			if rec.Code != tt.wantStatus {
				t.Fatalf("status = %d, want %d", rec.Code, tt.wantStatus)
			}

			var body errorResponse
			if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
				t.Fatalf("decode response: %v", err)
			}
			if body.Error == "" {
				t.Fatal("error message is empty")
			}
		})
	}
}

func TestUpload_WrappedErrors(t *testing.T) {
	t.Parallel()

	router := NewRouter(Dependencies{
		Logger:   discardLogger(),
		Uploader: &fakeUploader{err: errors.Join(service.ErrInvalidUpload, &http.MaxBytesError{Limit: 10})},
	})

	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, newUploadRequest(t))

	if rec.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusRequestEntityTooLarge)
	}
}

func TestUpload_InvalidMultipart(t *testing.T) {
	t.Parallel()

	router := NewRouter(Dependencies{
		Logger:   discardLogger(),
		Uploader: &fakeUploader{},
	})

	req := httptest.NewRequest(http.MethodPost, "/api/upload", strings.NewReader("garbage"))
	req.Header.Set("Content-Type", "multipart/form-data")

	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusBadRequest)
	}
}

func TestUpload_MissingService(t *testing.T) {
	t.Parallel()

	router := NewRouter(Dependencies{Logger: discardLogger()})

	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, newUploadRequest(t))

	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusInternalServerError)
	}
}

func TestUpload_MaxUploadBody(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name      string
		api       *API
		wantLimit int64
	}{
		{
			name:      "configured",
			api:       &API{maxUploadBytes: 100, maxFilesPerBatch: 2},
			wantLimit: (100+multipartOverhead)*2 + multipartOverhead,
		},
		{
			name:      "batch limit wins",
			api:       &API{maxUploadBytes: 100, maxFilesPerBatch: 2, maxBatchBytes: 500},
			wantLimit: 500 + multipartOverhead,
		},
		{
			name:      "overflow falls back to default",
			api:       &API{maxUploadBytes: math.MaxInt64, maxFilesPerBatch: 2},
			wantLimit: defaultMaxUploadBody,
		},
		{
			name:      "defaults when unset",
			api:       &API{},
			wantLimit: defaultMaxUploadBody,
		},
	}

	for _, tt := range tests {
		tt := tt
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			if got := tt.api.maxUploadBody(); got != tt.wantLimit {
				t.Fatalf("maxUploadBody() = %d, want %d", got, tt.wantLimit)
			}
		})
	}
}
