package httpapi

import (
	"errors"
	"net/http"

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

	r.Body = http.MaxBytesReader(w, r.Body, a.maxUploadBody())

	reader, err := r.MultipartReader()
	if err != nil {
		writeError(w, a.logger, http.StatusBadRequest, "invalid multipart body")
		return
	}

	result, err := a.uploader.Upload(r.Context(), reader)
	if err != nil {
		a.writeUploadError(w, r, err)
		return
	}

	writeJSON(w, a.logger, http.StatusOK, uploadResponse{
		BatchID: result.BatchID,
		Count:   result.Count,
	})
}

func (a *API) maxUploadBody() int64 {
	if a.maxUploadBytes <= 0 || a.maxFilesPerBatch <= 0 {
		return defaultMaxUploadBody
	}
	return (a.maxUploadBytes+multipartOverhead)*int64(a.maxFilesPerBatch) + multipartOverhead
}

func (a *API) writeUploadError(w http.ResponseWriter, r *http.Request, err error) {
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
	case errors.Is(err, service.ErrInvalidUpload):
		writeError(w, a.logger, http.StatusBadRequest, "invalid upload")
	case errors.Is(err, service.ErrPublishFailed):
		a.logger.Error("publish batch failed",
			"error", err,
			"request_id", requestIDFromContext(r.Context()),
		)
		writeError(w, a.logger, http.StatusServiceUnavailable, "queue unavailable")
	default:
		a.logger.Error("upload failed",
			"error", err,
			"request_id", requestIDFromContext(r.Context()),
		)
		writeError(w, a.logger, http.StatusInternalServerError, "internal server error")
	}
}
