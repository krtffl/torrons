package http

import (
	"context"
	"html/template"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	torrons "github.com/krtffl/torro"
	"github.com/krtffl/torro/internal/domain"
)

type fakeArrivalRepo struct{ got []domain.Arrival }

func (f *fakeArrivalRepo) Record(_ context.Context, a *domain.Arrival) (bool, error) {
	f.got = append(f.got, *a)
	return true, nil
}

func (f *fakeArrivalRepo) DeleteBefore(context.Context, time.Time) (int64, error) { return 0, nil }

func TestArrivalSource(t *testing.T) {
	const instagram = "Mozilla/5.0 (iPhone; CPU iPhone OS 18_1 like Mac OS X) AppleWebKit/605.1.15 Mobile/22B83 Instagram 360.0"
	for _, tc := range []struct {
		name, path, referer, ua, site string
		channel, source, host         string // channel "" = not an arrival
	}{
		{name: "google", path: "/", referer: "https://www.google.es/", channel: "search", source: "google", host: "www.google.es"},
		{name: "google uk", path: "/", referer: "https://google.co.uk/", channel: "search", source: "google", host: "google.co.uk"},
		{name: "google app", path: "/", referer: "android-app://com.google.android.googlequicksearchbox/", channel: "search", source: "google", host: "com.google.android.googlequicksearchbox"},
		{name: "gmail is not search", path: "/", referer: "https://mail.google.com/", channel: "email", source: "gmail", host: "mail.google.com"},
		{name: "gemini is not search", path: "/", referer: "https://gemini.google.com/", channel: "ai", source: "gemini", host: "gemini.google.com"},
		{name: "lookalike host", path: "/", referer: "https://notgoogle.com/", channel: "link", source: "notgoogle.com", host: "notgoogle.com"},
		{name: "lookalike suffix", path: "/", referer: "https://netflix.com/", channel: "link", source: "netflix.com", host: "netflix.com"},
		{name: "facebook link shim", path: "/", referer: "https://l.facebook.com/", channel: "social", source: "facebook", host: "l.facebook.com"},
		{name: "another site", path: "/", referer: "https://www.forocoches.com/foro/x?id=1", channel: "link", source: "forocoches.com", host: "www.forocoches.com"},
		{name: "chatgpt tag", path: "/?utm_source=chatgpt.com", channel: "ai", source: "chatgpt"},
		{name: "instagram's own tag", path: "/?utm_source=ig", referer: "https://l.instagram.com/", channel: "social", source: "instagram", host: "l.instagram.com"},
		{name: "bare name tag", path: "/?utm_source=perplexity", channel: "ai", source: "perplexity"},
		{name: "campaign tag", path: "/?utm_source=Newsletter", channel: "campaign", source: "newsletter"},
		{name: "junk tag is ignored", path: "/?utm_source=%3Cscript%3E", channel: "direct", source: "direct"},
		{name: "share button", path: "/marques?via=whatsapp", channel: "shared", source: "whatsapp"},
		{name: "copied link posted elsewhere", path: "/marques?via=copy", referer: "https://www.reddit.com/", channel: "shared", source: "copy", host: "www.reddit.com"},
		{name: "friend invite", path: "/friends/join/abc", channel: "shared", source: "friends invite"},
		{name: "instagram app", path: "/", ua: instagram, channel: "social", source: "instagram"},
		{name: "site hiding itself", path: "/", site: "cross-site", channel: "link", source: "hidden"},
		{name: "typed address", path: "/", site: "none", channel: "direct", source: "direct"},
		{name: "widget", path: "/", referer: "https://torro.cat/embed/leaderboard", channel: "link", source: "widget"},
		{name: "own page", path: "/vota", referer: "https://torro.cat/"},
		{name: "own page, tagged", path: "/marques?via=whatsapp", referer: "https://www.torro.cat/"},
		{name: "own page, no referrer", path: "/vota", site: "same-origin"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := httptest.NewRequest("GET", tc.path, nil)
			r.Header.Set("Referer", tc.referer)
			r.Header.Set("User-Agent", tc.ua)
			r.Header.Set("Sec-Fetch-Site", tc.site)
			channel, source, host, ok := arrivalSource(r)
			if ok != (tc.channel != "") || channel != tc.channel || source != tc.source || host != tc.host {
				t.Errorf("got %q %q %q ok=%v", channel, source, host, ok)
			}
		})
	}
}

func TestIsCrawler(t *testing.T) {
	for ua, want := range map[string]bool{
		"":        true,
		browserUA: false,
		"Mozilla/5.0 (compatible; Googlebot/2.1; +http://www.google.com/bot.html)":                                     true,
		"Mozilla/5.0 (Macintosh) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/17.4 Safari/605.1.15 (Applebot/0.1)": true,
		"facebookexternalhit/1.1":       true,
		"WhatsApp/2.23.20.0":            true,
		"TelegramBot (like TwitterBot)": true,
		"Blackbox Exporter/0.28.0":      true,
		"Mozilla/5.0 (X11; Linux x86_64) AppleWebKit/537.36 (KHTML, like Gecko) HeadlessChrome/131.0 Safari/537.36":               true,
		"Mozilla/5.0 (Linux; Android 14; CUBOT P50) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0 Mobile Safari/537.36":     false,
		"Mozilla/5.0 (iPhone; CPU iPhone OS 18_1 like Mac OS X) AppleWebKit/605.1.15 Mobile/22B83 [FBAN/FBIOS;FBAV/490.0;FBDV/x]": false,
	} {
		if got := isCrawler(ua); got != want {
			t.Errorf("isCrawler(%q) = %v, want %v", ua, got, want)
		}
	}
}

func TestArrivalMiddleware(t *testing.T) {
	navigation := map[string]string{"Sec-Fetch-Mode": "navigate", "Sec-Fetch-Dest": "document", "Sec-Fetch-Site": "cross-site"}
	with := func(extra map[string]string) map[string]string {
		m := map[string]string{}
		for k, v := range navigation {
			m[k] = v
		}
		for k, v := range extra {
			m[k] = v
		}
		return m
	}

	for _, tc := range []struct {
		name, method, path string
		headers            map[string]string
		status             int
		contentType        string
		wantRecorded       bool
		wantConfirmed      bool
		wantLanding        string
	}{
		{name: "browser", path: "/torro/12", headers: navigation, wantRecorded: true, wantConfirmed: true, wantLanding: "/torro/12"},
		{name: "browser-like script", path: "/", wantRecorded: true, wantLanding: "/"},
		{name: "redirect", path: "/vota", headers: navigation, status: 302, wantRecorded: true, wantConfirmed: true, wantLanding: "/vota"},
		{name: "invite code is not kept", path: "/friends/join/secret", headers: navigation, wantRecorded: true, wantConfirmed: true, wantLanding: "unmatched"},
		{name: "crawler", path: "/", headers: with(map[string]string{"User-Agent": "Googlebot/2.1"})},
		{name: "not found", path: "/nope", headers: navigation, status: 404},
		{name: "scanner", path: "/.env", headers: navigation},
		{name: "json", path: "/api/campaign/info", headers: navigation, contentType: "application/json"},
		{name: "htmx fragment", path: "/", headers: with(map[string]string{"HX-Request": "true"})},
		{name: "prefetch", path: "/", headers: with(map[string]string{"Sec-Purpose": "prefetch;anonymous-client-ip"}), wantRecorded: true, wantLanding: "/"},
		{name: "vote", method: "POST", path: "/pairings/1/vote", headers: navigation},
		{name: "widget itself", path: "/embed/leaderboard", headers: navigation},
	} {
		t.Run(tc.name, func(t *testing.T) {
			repo := &fakeArrivalRepo{}
			h := &Handler{}
			h.EnableArrivals(repo)
			next := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				if tc.contentType == "" {
					tc.contentType = "text/html; charset=utf-8"
				}
				w.Header().Set("Content-Type", tc.contentType)
				if tc.status != 0 {
					w.WriteHeader(tc.status)
				}
				w.Write([]byte("ok"))
			})

			method := tc.method
			if method == "" {
				method = "GET"
			}
			r := httptest.NewRequest(method, tc.path, nil)
			r.Header.Set("User-Agent", browserUA)
			for k, v := range tc.headers {
				r.Header.Set(k, v)
			}
			r = r.WithContext(context.WithValue(r.Context(), userIDKey, "u1"))
			rec := httptest.NewRecorder()
			h.ArrivalMiddleware(next).ServeHTTP(rec, r)

			if rec.Body.String() != "ok" {
				t.Errorf("body = %q", rec.Body.String())
			}
			if (len(repo.got) == 1) != tc.wantRecorded {
				t.Fatalf("recorded %+v, want recorded=%v", repo.got, tc.wantRecorded)
			}
			if !tc.wantRecorded {
				return
			}
			if a := repo.got[0]; a.UserId != "u1" || a.Confirmed != tc.wantConfirmed || a.Landing != tc.wantLanding {
				t.Errorf("got %+v", a)
			}
		})
	}
}

// Every way of sharing carries its own tag, and the address is escaped once:
// the copy button used to copy "https%3A%2F%2F..." instead of a link.
func TestLeaderboardShareLinks(t *testing.T) {
	tmpl := template.Must(template.New("").Funcs(templateFuncs).ParseFS(torrons.Public, "public/templates/*.html"))
	var out strings.Builder
	err := tmpl.ExecuteTemplate(&out, "leaderboard.html", LeaderboardContent{
		ViewType: "personal",
		Entries:  []LeaderboardEntry{{Rank: 1, TorronName: "x"}},
		Share:    ShareBar{Text: "a & b", URL: "https://torro.cat/ranquing-de-torrons", Lang: "ca"},
	})
	if err != nil {
		t.Fatal(err)
	}
	const page = "https://torro.cat/ranquing-de-torrons?via="
	const escaped = "https%3a%2f%2ftorro.cat%2franquing-de-torrons%3fvia%3d"
	html := strings.ToLower(out.String())
	for _, want := range []string{
		"text=a%20%26%20b%20" + escaped + "whatsapp",
		"share/url?url=" + escaped + "telegram",
		"&amp;url=" + escaped + "x",
		`data-share-url="` + page + `share-menu"`,
		`data-share-copy="` + page + `copy"`,
	} {
		if !strings.Contains(html, want) {
			t.Errorf("missing %q", want)
		}
	}
	if strings.Contains(html, "%253a") {
		t.Error("share address is escaped twice")
	}
}
