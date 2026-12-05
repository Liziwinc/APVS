package httpapi

import (
	"net/http"
)

func (a *API) listTasks(w http.ResponseWriter, r *http.Request) {
	if a.tasks == nil {
		writeError(w, a.logger, http.StatusInternalServerError, "internal server error")
		return
	}

	tasks, err := a.tasks.List(r.Context(), r.URL.Query().Get("batch_id"))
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
