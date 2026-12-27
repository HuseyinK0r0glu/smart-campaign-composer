package httpapi

import (
	"log/slog"
	"net/http"
	"strings"
	"time"
)

// logRequests writes one line per finished request. Health checks, metrics and
// other calls that only read are debug: open tabs and probes repeat them endlessly.
func logRequests(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		rec := &recorder{ResponseWriter: w, code: http.StatusOK}
		next.ServeHTTP(rec, r)
		level := slog.LevelInfo
		if rec.code >= 500 {
			level = slog.LevelError
		} else if r.Method == http.MethodGet && (rec.code < 400 || !strings.HasPrefix(r.URL.Path, "/api/")) {
			level = slog.LevelDebug
		}
		slog.Log(r.Context(), level, "request", "method", r.Method, "path", r.URL.Path, "code", rec.code, "took", time.Since(start).Round(time.Millisecond))
	})
}

type recorder struct {
	http.ResponseWriter
	code int
}

func (r *recorder) WriteHeader(code int) {
	r.code = code
	r.ResponseWriter.WriteHeader(code)
}

// Unwrap lets http.ResponseController reach Flush, which the event streams need.
func (r *recorder) Unwrap() http.ResponseWriter { return r.ResponseWriter }
