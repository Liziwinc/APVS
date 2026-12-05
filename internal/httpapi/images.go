package httpapi

import (
	"errors"
	"net/http"

	"apvs/internal/domain"
	"apvs/internal/service"
)

func (a *API) getImage(w http.ResponseWriter, r *http.Request) {
	if a.images == nil {
		writeError(w, a.logger, http.StatusInternalServerError, "internal server error")
		return
	}

	path, err := a.images.ResolveImage(r.Context(), r.PathValue("type"), r.PathValue("task_id"))
	if err != nil {
		switch {
		case errors.Is(err, domain.ErrTaskNotFound),
			errors.Is(err, service.ErrInvalidImageType),
			errors.Is(err, service.ErrImageNotFound):
			a.writeImageNotFound(w, r)
		default:
			a.logger.Error("resolve image failed",
				"error", err,
				"request_id", requestIDFromContext(r.Context()),
			)
			writeError(w, a.logger, http.StatusInternalServerError, "internal server error")
		}
		return
	}

	http.ServeFile(w, r, path)
}

func (a *API) writeImageNotFound(w http.ResponseWriter, r *http.Request) {
	a.logger.Debug("image not found",
		"type", r.PathValue("type"),
		"task_id", r.PathValue("task_id"),
		"request_id", requestIDFromContext(r.Context()),
	)
	writeError(w, a.logger, http.StatusNotFound, "image not found")
}
