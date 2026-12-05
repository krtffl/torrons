package http

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
)

// Mirrors the middleware order and nested Route("/") group in Server.Run:
// HEAD must reach GET handlers (200, no body), including dotless routes that
// URLFormat rewrites, and must not turn unknown paths into 200.
func TestHeadFallsBackToGet(t *testing.T) {
	joined := 0
	r := chi.NewMux()
	r.Use(middleware.URLFormat)
	r.Use(middleware.GetHead)
	r.Route("/", func(r chi.Router) {
		r.Get("/", func(w http.ResponseWriter, _ *http.Request) { w.Write([]byte("home")) })
		r.Get("/robots", func(w http.ResponseWriter, _ *http.Request) { w.Write([]byte("robots")) })
		r.Get("/join/{code}", func(w http.ResponseWriter, _ *http.Request) { joined++ })
		r.Head("/join/{code}", func(w http.ResponseWriter, _ *http.Request) {})
	})
	srv := httptest.NewServer(r)
	defer srv.Close()

	for path, want := range map[string]int{"/": 200, "/robots.txt": 200, "/nope": 404, "/join/abc": 200} {
		req, _ := http.NewRequest(http.MethodHead, srv.URL+path, nil)
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		res.Body.Close()
		if res.StatusCode != want {
			t.Errorf("HEAD %s = %d, want %d", path, res.StatusCode, want)
		}
	}
	if joined != 0 {
		t.Errorf("HEAD ran the GET handler of a route with its own HEAD handler")
	}
}
