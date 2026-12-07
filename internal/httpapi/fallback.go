package httpapi

import (
	"log/slog"
	"net/http"
	"strings"
)

// jsonNotFoundFallback rewrites ServeMux's text/plain 404 and 405 responses to
// the JSON error shape required by the API contract. Handler-produced errors
// already use application/json, so only text/plain responses are intercepted.
func jsonNotFoundFallback(next http.Handler, logger *slog.Logger) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		writer := &fallbackWriter{ResponseWriter: w}
		next.ServeHTTP(writer, r)

		if !writer.intercepted {
			return
		}
		message := "not found"
		if writer.status == http.StatusMethodNotAllowed {
			message = "method not allowed"
		}
		writeError(w, logger, writer.status, message)
	})
}

type fallbackWriter struct {
	http.ResponseWriter
	status      int
	intercepted bool
}

func (w *fallbackWriter) WriteHeader(status int) {
	if (status == http.StatusNotFound || status == http.StatusMethodNotAllowed) &&
		strings.HasPrefix(w.Header().Get("Content-Type"), "text/plain") {
		w.status = status
		w.intercepted = true
		return
	}
	w.ResponseWriter.WriteHeader(status)
}

func (w *fallbackWriter) Write(body []byte) (int, error) {
	if w.intercepted {
		// Drop the default body; the wrapper writes JSON after the handler.
		return len(body), nil
	}
	return w.ResponseWriter.Write(body)
}

// Unwrap keeps http.ResponseController working through the wrapper.
func (w *fallbackWriter) Unwrap() http.ResponseWriter {
	return w.ResponseWriter
}
