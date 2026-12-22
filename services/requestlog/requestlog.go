// Package requestlog writes one structured access log entry per dynamic
// request. It uses route patterns rather than raw paths so tokens in URLs are
// never logged, and it leaves request/response bodies, headers, and query
// strings out of the record.
package requestlog

import (
	"log/slog"
	"net/http"
	"strings"
	"time"

	"go.laravel.com/web"
)

type Middleware struct{}

func (Middleware) Handle(r *web.Request, next web.Next) *web.Response {
	if skip(r.URL.Path) {
		return next(r)
	}

	started := time.Now()
	res := next(r)
	if r.Route().Standard {
		// Normal standard handlers write directly to the response writer after
		// middleware returns; Wrap records their real status and duration. If
		// middleware short-circuits or fails before that wrapper runs, next
		// returns a rendered response here, so log it to keep throttling and
		// dependency failures observable.
		if res != nil && (res.Status != http.StatusOK || len(res.Body) > 0) {
			route := r.Route().URI
			if route == "" {
				route = "unmatched"
			}
			elapsed := time.Since(started)
			status := res.Status
			if status == 0 {
				status = http.StatusOK
			}
			slog.InfoContext(r, "http_request", "method", r.Method, "route", route, "status", status, "duration_ms", float64(elapsed.Microseconds())/1000, "outcome", outcomeFor(status))
		}
		return res
	}
	status := http.StatusInternalServerError
	if res != nil && res.Status != 0 {
		status = res.Status
	} else if res != nil {
		status = http.StatusOK
	}
	route := r.Route().URI
	if route == "" {
		route = "unmatched"
	}
	elapsed := time.Since(started)
	slog.InfoContext(r, "http_request", "method", r.Method, "route", route, "status", status, "duration_ms", float64(elapsed.Microseconds())/1000, "outcome", outcomeFor(status))
	return res
}

// Wrap adapts a standard http.Handler to record the real status and duration
// written directly to the connection, including streamed responses. The route
// pattern must be the sanitized route pattern, never the raw request path.
func Wrap(route string, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		started := time.Now()
		recorder := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
		next.ServeHTTP(recorder, r)
		elapsed := time.Since(started)
		slog.InfoContext(r.Context(), "http_request", "method", r.Method, "route", route, "status", recorder.status, "duration_ms", float64(elapsed.Microseconds())/1000, "outcome", outcomeFor(recorder.status))
	})
}

type statusRecorder struct {
	http.ResponseWriter
	status int
	wrote  bool
}

func (w *statusRecorder) WriteHeader(status int) {
	if !w.wrote && status >= 200 {
		w.status = status
		w.wrote = true
	}
	w.ResponseWriter.WriteHeader(status)
}

func (w *statusRecorder) Write(p []byte) (int, error) {
	if !w.wrote {
		w.status = http.StatusOK
		w.wrote = true
	}
	return w.ResponseWriter.Write(p)
}

func (w *statusRecorder) Flush() {
	if flusher, ok := w.ResponseWriter.(http.Flusher); ok {
		flusher.Flush()
	}
}

func (w *statusRecorder) Unwrap() http.ResponseWriter {
	return w.ResponseWriter
}

func outcomeFor(status int) string {
	switch {
	case status >= 500:
		return "server_error"
	case status >= 400:
		return "client_error"
	case status >= 300:
		return "redirect"
	default:
		return "success"
	}
}

func skip(path string) bool {
	if path == "/up" || path == "/api/health/ready" || path == "/api/health/live" {
		return true
	}
	for _, prefix := range []string{"/build/", "/brand/", "/favicon", "/robots.txt", "/widget/"} {
		if strings.HasPrefix(path, prefix) {
			return true
		}
	}
	return false
}
