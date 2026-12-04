package http

import (
	"errors"
	"net/http"
	"runtime/debug"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"

	"github.com/krtffl/torro/internal/logger"
	"github.com/krtffl/torro/internal/metrics"
)

// observe records one Prometheus sample and one structured access-log line
// per request. It replaces chi's text middleware.Logger: every line carries
// request_id, route pattern, status and latency as fields Loki can filter on.
// Client IPs are deliberately not logged.
func observe(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		ww := middleware.NewWrapResponseWriter(w, r.ProtoMajor)

		next.ServeHTTP(ww, r)

		status := ww.Status()
		if status == 0 {
			status = http.StatusOK
		}
		route := routePattern(r)
		elapsed := time.Since(start)

		method := metricMethod(r.Method)
		metrics.HTTPRequests.WithLabelValues(route, method, strconv.Itoa(status)).Inc()
		metrics.HTTPDuration.WithLabelValues(route, method).Observe(elapsed.Seconds())

		fields := map[string]interface{}{
			"request_id":  middleware.GetReqID(r.Context()),
			"method":      r.Method,
			"route":       route,
			"path":        r.URL.Path,
			"status":      status,
			"bytes":       ww.BytesWritten(),
			"duration_ms": float64(elapsed.Microseconds()) / 1000,
			"htmx":        r.Header.Get("HX-Request") == "true",
		}
		switch {
		case status >= 500:
			logger.ErrorFields("http request", fields)
		case status >= 400:
			logger.WarnFields("http request", fields)
		case route == "/healthcheck" || strings.HasPrefix(route, "/public/"):
			// High-volume, low-value lines: not logged at info.
		default:
			logger.InfoFields("http request", fields)
		}
	})
}

// routePattern returns the matched chi route ("/torro/{id}"), which keeps
// metric label cardinality bounded; unmatched paths collapse to one value.
func routePattern(r *http.Request) string {
	if rc := chi.RouteContext(r.Context()); rc != nil {
		if p := rc.RoutePattern(); p != "" {
			return p
		}
	}
	return "unmatched"
}

// recoverer turns a handler panic into a logged, counted 500 instead of a
// dropped connection. Unlike chi's Recoverer it logs through the structured
// logger with the request id, so the stack lands in Loki next to the request.
func recoverer(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			rec := recover()
			if rec == nil {
				return
			}
			if err, ok := rec.(error); ok && errors.Is(err, http.ErrAbortHandler) {
				panic(rec) // net/http's intentional abort: don't swallow it
			}
			metrics.Panics.Inc()
			logger.ErrorFields("panic in handler", map[string]interface{}{
				"request_id": middleware.GetReqID(r.Context()),
				"method":     r.Method,
				"path":       r.URL.Path,
				"panic":      rec,
				"stack":      string(debug.Stack()),
			})
			if r.Header.Get("Connection") != "Upgrade" {
				w.WriteHeader(http.StatusInternalServerError)
			}
		}()
		next.ServeHTTP(w, r)
	})
}

// metricMethod bounds the method label: net/http accepts any token as a
// method, so raw values would let any client mint new series.
func metricMethod(m string) string {
	switch m {
	case http.MethodGet, http.MethodHead, http.MethodPost, http.MethodPut,
		http.MethodPatch, http.MethodDelete, http.MethodOptions:
		return m
	}
	return "other"
}
