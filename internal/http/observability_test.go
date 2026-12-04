package http

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/prometheus/client_golang/prometheus/testutil"

	"github.com/krtffl/torro/internal/metrics"
)

func TestObserveAndRecoverer(t *testing.T) {
	r := chi.NewRouter()
	r.Use(middleware.RequestID, observe, recoverer)
	r.Get("/boom/{id}", func(w http.ResponseWriter, r *http.Request) { panic("kaboom") })
	r.Get("/ok/{id}", func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusTeapot) })

	panicsBefore := testutil.ToFloat64(metrics.Panics)

	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/boom/1", nil))
	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("panic should become 500, got %d", rec.Code)
	}
	if got := testutil.ToFloat64(metrics.Panics) - panicsBefore; got != 1 {
		t.Errorf("want 1 panic counted, got %v", got)
	}
	if got := testutil.ToFloat64(metrics.HTTPRequests.WithLabelValues("/boom/{id}", "GET", "500")); got != 1 {
		t.Errorf("recovered panic should be counted as a 500 on the route pattern, got %v", got)
	}

	r.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/ok/abc", nil))
	r.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/ok/def", nil))
	if got := testutil.ToFloat64(metrics.HTTPRequests.WithLabelValues("/ok/{id}", "GET", "418")); got != 2 {
		t.Errorf("distinct ids must share one route label, got %v", got)
	}
}

func TestMetricMethodBoundsCardinality(t *testing.T) {
	for in, want := range map[string]string{"GET": "GET", "POST": "POST", "FOO1": "other", "get": "other", "": "other"} {
		if got := metricMethod(in); got != want {
			t.Errorf("metricMethod(%q) = %q, want %q", in, got, want)
		}
	}
}
