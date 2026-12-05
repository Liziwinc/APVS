package httpapi

import (
	"context"
	"net/http"
	"time"
)

type healthResponse struct {
	Status string `json:"status"`
}

// Pinger checks that a dependency, such as the database, is reachable.
type Pinger interface {
	PingContext(context.Context) error
}

func (a *API) health(w http.ResponseWriter, r *http.Request) {
	if a.db != nil {
		ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
		defer cancel()

		if err := a.db.PingContext(ctx); err != nil {
			a.logger.Warn("health check failed", "error", err)
			writeJSON(w, a.logger, http.StatusServiceUnavailable, healthResponse{Status: "unavailable"})
			return
		}
	}

	writeJSON(w, a.logger, http.StatusOK, healthResponse{Status: "ok"})
}
