package httpapi

import (
	"net/http"
	"strconv"
	"strings"
)

const (
	// defaultTaskListLimit bounds GET /api/tasks when the client does not pass
	// an explicit limit, so polling cannot grow without bound.
	defaultTaskListLimit = 1000
	maxTaskListLimit     = 5000
)

func (a *API) listTasks(w http.ResponseWriter, r *http.Request) {
	if a.tasks == nil {
		writeError(w, a.logger, http.StatusInternalServerError, "internal server error")
		return
	}

	query := r.URL.Query()
	limit, ok := parseNonNegative(query.Get("limit"), defaultTaskListLimit)
	if !ok || limit == 0 || limit > maxTaskListLimit {
		writeError(w, a.logger, http.StatusBadRequest, "invalid limit")
		return
	}
	offset, ok := parseNonNegative(query.Get("offset"), 0)
	if !ok {
		writeError(w, a.logger, http.StatusBadRequest, "invalid offset")
		return
	}

	tasks, err := a.tasks.List(r.Context(), strings.TrimSpace(query.Get("batch_id")), limit, offset)
	if err != nil {
		a.logger.Error("list tasks failed",
			"error", err,
			"request_id", requestIDFromContext(r.Context()),
		)
		writeError(w, a.logger, http.StatusInternalServerError, "internal server error")
		return
	}

	response := make([]taskResponse, 0, len(tasks))
	for _, task := range tasks {
		response = append(response, newTaskResponse(task))
	}

	writeJSON(w, a.logger, http.StatusOK, response)
}

// parseNonNegative parses an optional pagination parameter. An empty value
// falls back to def.
func parseNonNegative(raw string, def int) (int, bool) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return def, true
	}
	value, err := strconv.Atoi(raw)
	if err != nil || value < 0 {
		return 0, false
	}
	return value, true
}
