package httpapi

import (
	"errors"
	"fmt"
	"net/http"
	"time"

	"apvs/internal/domain"
	"apvs/internal/service"
)

const (
	defaultMaxUploadBody = int64(64 << 20)
	multipartOverhead    = int64(1 << 20)
)

func (a *API) upload(w http.ResponseWriter, r *http.Request) {
	if a.uploader == nil {
		writeError(w, a.logger, http.StatusInternalServerError, "internal server error")
		return
	}

	if a.uploadSem != nil {
		select {
		case a.uploadSem <- struct{}{}:
			defer func() { <-a.uploadSem }()
		default:
			writeError(w, a.logger, http.StatusServiceUnavailable, "upload capacity reached")
			return
		}
	}

	// The global ReadTimeout/WriteTimeout are short enough for JSON endpoints
	// but too short for a large multipart upload. Clear them for this request
	// so a slow client can finish the batch.
	if err := clearUploadDeadlines(w); err != nil {
		a.logger.Warn("clear upload deadlines",
			"error", err,
			"request_id", requestIDFromContext(r.Context()),
		)
	}

	r.Body = http.MaxBytesReader(w, r.Body, a.maxUploadBody())

	reader, err := r.MultipartReader()
	if err != nil {
		writeError(w, a.logger, http.StatusBadRequest, "invalid multipart body")
		return
	}

	result, err := a.uploader.Upload(r.Context(), reader)
	if err != nil {
		a.writeUploadError(w, r, result, err)
		return
	}

	writeJSON(w, a.logger, http.StatusOK, uploadResponse{
		BatchID: result.BatchID,
		Count:   result.Count,
	})
}

func clearUploadDeadlines(w http.ResponseWriter) error {
	controller := http.NewResponseController(w)
	if err := controller.SetReadDeadline(time.Time{}); err != nil && !errors.Is(err, http.ErrNotSupported) {
		return fmt.Errorf("set read deadline: %w", err)
	}
	if err := controller.SetWriteDeadline(time.Time{}); err != nil && !errors.Is(err, http.ErrNotSupported) {
		return fmt.Errorf("set write deadline: %w", err)
	}
	return nil
}

func (a *API) maxUploadBody() int64 {
	if a.maxBatchBytes > 0 {
		return a.maxBatchBytes + multipartOverhead
	}
	if a.maxUploadBytes <= 0 || a.maxFilesPerBatch <= 0 {
		return defaultMaxUploadBody
	}

	perFile := a.maxUploadBytes + multipartOverhead
	if perFile < a.maxUploadBytes {
		// Overflow guard: fall back to the conservative default.
		return defaultMaxUploadBody
	}
	limit := perFile * int64(a.maxFilesPerBatch)
	if limit < perFile {
		return defaultMaxUploadBody
	}
	return limit + multipartOverhead
}

func (a *API) writeUploadError(w http.ResponseWriter, r *http.Request, result service.BatchResult, err error) {
	var maxBytesErr *http.MaxBytesError
	switch {
	case errors.As(err, &maxBytesErr):
		writeError(w, a.logger, http.StatusRequestEntityTooLarge, "upload too large")
	case errors.Is(err, service.ErrNoFiles):
		writeError(w, a.logger, http.StatusBadRequest, "no files")
	case errors.Is(err, domain.ErrInvalidFilter):
		writeError(w, a.logger, http.StatusBadRequest, "unknown filter")
	case errors.Is(err, service.ErrUnsupportedImage):
		writeError(w, a.logger, http.StatusBadRequest, "unsupported image format")
	case errors.Is(err, service.ErrTooManyFiles):
		writeError(w, a.logger, http.StatusRequestEntityTooLarge, "too many files")
	case errors.Is(err, service.ErrFileTooLarge):
		writeError(w, a.logger, http.StatusRequestEntityTooLarge, "file too large")
	case errors.Is(err, service.ErrBatchTooLarge):
		writeError(w, a.logger, http.StatusRequestEntityTooLarge, "batch too large")
	case errors.Is(err, service.ErrFilterOrder):
		writeError(w, a.logger, http.StatusBadRequest, "filter must be sent before files")
	case errors.Is(err, service.ErrInvalidUpload):
		writeError(w, a.logger, http.StatusBadRequest, "invalid upload")
	case errors.Is(err, service.ErrPublishFailed):
		a.logger.Error("publish batch failed",
			"error", err,
			"request_id", requestIDFromContext(r.Context()),
		)
		payload := errorResponse{Error: "queue unavailable", BatchID: result.BatchID}
		writeJSON(w, a.logger, http.StatusServiceUnavailable, payload)
	default:
		a.logger.Error("upload failed",
			"error", err,
			"request_id", requestIDFromContext(r.Context()),
		)
		writeError(w, a.logger, http.StatusInternalServerError, "internal server error")
	}
}
