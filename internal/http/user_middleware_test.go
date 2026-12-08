package http

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/krtffl/torro/internal/domain"
)

// mwUserRepo implements only what UserMiddleware calls; any other method
// panics through the nil embedded interface.
type mwUserRepo struct {
	domain.UserRepo
	mu      sync.Mutex
	users   map[string]*domain.User
	created int
}

func (f *mwUserRepo) Get(_ context.Context, id string) (*domain.User, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if u, ok := f.users[id]; ok {
		return u, nil
	}
	return nil, errors.New("not found")
}

func (f *mwUserRepo) Create(_ context.Context, u *domain.User) (*domain.User, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.created++
	f.users[u.Id] = u
	return u, nil
}

func (f *mwUserRepo) UpdateLastSeen(context.Context, string) error { return nil }

const browserUA = "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0 Safari/537.36"

func TestUserMiddleware(t *testing.T) {
	fresh := time.Now().UTC().Format(time.RFC3339)
	stale := time.Now().Add(-time.Hour).UTC().Format(time.RFC3339)

	cases := []struct {
		name, method, path, ua, cookie string
		wantCreated                    int
		wantSetCookie, wantUser        bool
		wantCacheControl               string
	}{
		{name: "browser first visit", method: "GET", path: "/", ua: browserUA,
			wantCreated: 1, wantSetCookie: true, wantUser: true, wantCacheControl: "private, max-age=3600"},
		{name: "first vote POST", method: "POST", path: "/pairings/1/vote", ua: browserUA,
			wantCreated: 1, wantSetCookie: true, wantUser: true, wantCacheControl: "private, max-age=3600"},
		{name: "returning visitor, fresh", method: "GET", path: "/", ua: browserUA, cookie: "fresh",
			wantUser: true, wantCacheControl: "public, max-age=3600"},
		{name: "returning visitor, refresh due", method: "GET", path: "/", ua: browserUA, cookie: "stale",
			wantSetCookie: true, wantUser: true, wantCacheControl: "private, max-age=3600"},
		{name: "unknown cookie gets a new user", method: "GET", path: "/", ua: browserUA, cookie: "gone",
			wantCreated: 1, wantSetCookie: true, wantUser: true, wantCacheControl: "private, max-age=3600"},
		// Crawlers keep a throwaway user so pages like /leaderboard stay 200.
		{name: "googlebot", method: "GET", path: "/", ua: "Mozilla/5.0 (compatible; Googlebot/2.1; +http://www.google.com/bot.html)",
			wantCreated: 1, wantSetCookie: true, wantUser: true, wantCacheControl: "private, max-age=3600"},
		{name: "telegram in-app browser", method: "GET", path: "/friends/join/abc",
			ua:          "Mozilla/5.0 (Linux; Android 14; CUBOT P50) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0 Mobile Safari/537.36 Telegram-Android/11.5.0",
			wantCreated: 1, wantSetCookie: true, wantUser: true, wantCacheControl: "private, max-age=3600"},
		{name: "POST without user agent still gets a user", method: "POST", path: "/pairings/1/vote", ua: "",
			wantCreated: 1, wantSetCookie: true, wantUser: true, wantCacheControl: "private, max-age=3600"},
		{name: "go http client", method: "GET", path: "/", ua: "Go-http-client/2.0", wantCacheControl: "public, max-age=3600"},
		{name: "blackbox probe", method: "GET", path: "/", ua: "Blackbox Exporter/0.28.0",
			wantCacheControl: "public, max-age=3600"},
		{name: "curl", method: "GET", path: "/", ua: "curl/8.5.0", wantCacheControl: "public, max-age=3600"},
		{name: "empty user agent", method: "GET", path: "/", ua: "", wantCacheControl: "public, max-age=3600"},
		{name: "HEAD from a browser", method: "HEAD", path: "/", ua: browserUA, wantCacheControl: "public, max-age=3600"},
		{name: "healthcheck", method: "GET", path: "/healthcheck", ua: browserUA, wantCacheControl: "public, max-age=3600"},
		{name: "asset", method: "GET", path: "/public/css/main.css", ua: browserUA, cookie: "fresh", wantCacheControl: "public, max-age=3600"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			repo := &mwUserRepo{users: map[string]*domain.User{
				"fresh": {Id: "fresh", LastSeen: fresh},
				"stale": {Id: "stale", LastSeen: stale},
			}}
			h := &Handler{userRepo: repo}
			var gotUser string
			next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				gotUser = GetUserIDFromContext(r.Context())
				setStaticPageCacheHeaders(w)
				w.Write([]byte("ok"))
			})

			req := httptest.NewRequest(tc.method, tc.path, nil)
			req.Header.Set("User-Agent", tc.ua)
			if tc.cookie != "" {
				req.AddCookie(&http.Cookie{Name: "torrons_user_id", Value: tc.cookie})
			}
			rec := httptest.NewRecorder()
			h.UserMiddleware(next).ServeHTTP(rec, req)

			if repo.created != tc.wantCreated {
				t.Errorf("users created = %d, want %d", repo.created, tc.wantCreated)
			}
			if got := rec.Header().Get("Set-Cookie") != ""; got != tc.wantSetCookie {
				t.Errorf("Set-Cookie sent = %v, want %v", got, tc.wantSetCookie)
			}
			if (gotUser != "") != tc.wantUser {
				t.Errorf("user in context = %q, want present=%v", gotUser, tc.wantUser)
			}
			if got := rec.Header().Get("Cache-Control"); got != tc.wantCacheControl {
				t.Errorf("Cache-Control = %q, want %q", got, tc.wantCacheControl)
			}
		})
	}
}

func TestUserCookieSecureBehindProxy(t *testing.T) {
	h := &Handler{userRepo: &mwUserRepo{users: map[string]*domain.User{}}}
	req := httptest.NewRequest("GET", "/", nil)
	req.Header.Set("User-Agent", browserUA)
	req.Header.Set("X-Forwarded-Proto", "https")
	rec := httptest.NewRecorder()
	h.UserMiddleware(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {})).ServeHTTP(rec, req)
	c := rec.Result().Cookies()
	if len(c) != 1 || !c[0].Secure {
		t.Fatalf("cookie behind TLS-terminating proxy must be Secure; got %+v", c)
	}
}
