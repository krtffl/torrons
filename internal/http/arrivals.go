package http

import (
	"context"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"

	"github.com/go-chi/chi/v5/middleware"

	"github.com/krtffl/torro/internal/domain"
	"github.com/krtffl/torro/internal/logger"
	"github.com/krtffl/torro/internal/metrics"
)

// Arrivals record which site, search engine or shared link brought a
// visitor, so votes can be traced back to a source. docs/TRAFFIC.md says
// what is stored and how to read it.

// arrivalRetention keeps one Christmas comparable with the next.
const arrivalRetention = 14 * 30 * 24 * time.Hour

// viaParam tags the links behind the site's own share buttons: WhatsApp and
// Telegram send no referrer, so those visits would look direct.
const viaParam = "via"

// withVia adds the share tag to an absolute URL.
func withVia(rawURL, via string) string {
	sep := "?"
	if strings.Contains(rawURL, "?") {
		sep = "&"
	}
	return rawURL + sep + viaParam + "=" + via
}

type trafficSource struct {
	channel, name string
	domains       []string
}

// trafficSources is matched in order, so a subdomain with its own meaning
// (mail.google.com) comes before the general entry.
var trafficSources = []trafficSource{
	{"email", "gmail", []string{"mail.google.com", "com.google.android.gm"}},
	{"email", "outlook", []string{"outlook.live.com", "outlook.office.com", "outlook.office365.com"}},
	{"email", "yahoo mail", []string{"mail.yahoo.com"}},
	{"ai", "gemini", []string{"gemini.google.com"}},
	{"ai", "chatgpt", []string{"chatgpt.com", "chat.openai.com"}},
	{"ai", "perplexity", []string{"perplexity.ai"}},
	{"ai", "claude", []string{"claude.ai"}},
	{"ai", "copilot", []string{"copilot.microsoft.com"}},
	{"search", "bing", []string{"bing.com"}},
	{"search", "duckduckgo", []string{"duckduckgo.com"}},
	{"search", "ecosia", []string{"ecosia.org"}},
	{"search", "yahoo", []string{"search.yahoo.com"}},
	{"search", "brave", []string{"search.brave.com"}},
	{"search", "qwant", []string{"qwant.com"}},
	{"search", "startpage", []string{"startpage.com"}},
	{"search", "yandex", []string{"yandex.com", "yandex.ru"}},
	{"social", "whatsapp", []string{"whatsapp.com", "wa.me", "com.whatsapp"}},
	{"social", "telegram", []string{"t.me", "telegram.org", "org.telegram.messenger"}},
	{"social", "facebook", []string{"facebook.com", "fb.com", "com.facebook.katana"}},
	{"social", "instagram", []string{"instagram.com", "com.instagram.android"}},
	{"social", "threads", []string{"threads.net", "threads.com"}},
	{"social", "x", []string{"x.com", "twitter.com", "t.co", "com.twitter.android"}},
	{"social", "tiktok", []string{"tiktok.com"}},
	{"social", "reddit", []string{"reddit.com", "com.reddit.frontpage"}},
	{"social", "youtube", []string{"youtube.com", "youtu.be"}},
	{"social", "linkedin", []string{"linkedin.com", "lnkd.in", "com.linkedin.android"}},
	{"social", "pinterest", []string{"pinterest.com", "pinterest.es", "pin.it"}},
	{"social", "bluesky", []string{"bsky.app"}},
	{"social", "mastodon", []string{"mastodon.social", "mastodon.cat"}},
}

// googleSearch matches Google's search hosts in every country, plus the
// Android search app, but not its other products.
var googleSearch = regexp.MustCompile(`^((www|m)\.)?google\.(com|[a-z]{2}|com?\.[a-z]{2})$|^com\.google\.android\.googlequicksearchbox$`)

var hostName = regexp.MustCompile(`^[a-z0-9._-]{1,100}$`)

// sourceOfHost names the site behind a referring host.
func sourceOfHost(host string) (channel, source string) {
	if googleSearch.MatchString(host) {
		return "search", "google"
	}
	for _, s := range trafficSources {
		for _, d := range s.domains {
			if host == d || strings.HasSuffix(host, "."+d) {
				return s.channel, s.name
			}
		}
	}
	return "link", strings.TrimPrefix(host, "www.")
}

// sourceAliases are short names apps put in utm_source.
var sourceAliases = map[string]string{"ig": "instagram", "fb": "facebook", "twitter": "x", "openai": "chatgpt"}

// sourceOfName finds a source by its own name ("perplexity").
func sourceOfName(name string) (channel, source string, ok bool) {
	if alias := sourceAliases[name]; alias != "" {
		name = alias
	}
	if name == "google" {
		return "search", name, true
	}
	for _, s := range trafficSources {
		if s.name == name {
			return s.channel, s.name, true
		}
	}
	return "", "", false
}

// arrivalSource says where a page request came from. ok is false when the
// visitor was already on the site.
func arrivalSource(r *http.Request) (channel, source, host string, ok bool) {
	ref, err := url.Parse(r.Referer())
	if err == nil {
		host = strings.ToLower(ref.Hostname())
	}
	if !hostName.MatchString(host) {
		host = ""
	}

	if isOwnHost(host, r) {
		// The widget runs in an iframe on other sites, so its links carry
		// our own address as the referrer.
		if strings.HasPrefix(ref.Path, "/embed/") {
			return "link", "widget", "", true
		}
		return "", "", "", false
	}
	if host == "" && r.Header.Get("Sec-Fetch-Site") == "same-origin" {
		return "", "", "", false
	}

	q := r.URL.Query()
	if via := strings.ToLower(q.Get(viaParam)); hostName.MatchString(via) {
		return "shared", via, host, true
	}
	if strings.HasPrefix(r.URL.Path, "/friends/join/") {
		return "shared", "friends invite", host, true
	}
	if utm := strings.ToLower(q.Get("utm_source")); hostName.MatchString(utm) {
		// ChatGPT tags its links with utm_source=chatgpt.com.
		if c, s := sourceOfHost(utm); c != "link" {
			return c, s, host, true
		}
		if c, s, known := sourceOfName(utm); known {
			return c, s, host, true
		}
		return "campaign", utm, host, true
	}
	if host != "" {
		channel, source = sourceOfHost(host)
		return channel, source, host, true
	}

	// In-app browsers often drop the referrer but name their app.
	ua := r.UserAgent()
	switch {
	case strings.Contains(ua, "Instagram"):
		return "social", "instagram", "", true
	case strings.Contains(ua, "FBAN/"), strings.Contains(ua, "FBAV/"):
		return "social", "facebook", "", true
	}
	if r.Header.Get("Sec-Fetch-Site") == "cross-site" {
		return "link", "hidden", "", true // a link on a site that hides itself
	}
	return "direct", "direct", "", true
}

func isOwnHost(host string, r *http.Request) bool {
	if host == "" {
		return false
	}
	own := strings.TrimPrefix(siteBaseURL, "https://")
	reqHost, _, _ := strings.Cut(strings.ToLower(r.Host), ":")
	return host == own || strings.HasSuffix(host, "."+own) || host == reqHost
}

// crawlerUserAgent matches crawlers, AI fetchers and link-preview bots. By
// convention they put a contact address in the user agent; browsers don't.
var crawlerUserAgent = regexp.MustCompile(`https?://|compatible;|bot\b|crawl|spider|slurp|headless|lighthouse|` +
	`externalhit|externalagent|^whatsapp/|google-inspectiontool|googleother|chatgpt-user|perplexity-user|claude-user`)

func isCrawler(ua string) bool {
	ua = strings.ToLower(ua)
	if ua == "" || probeUserAgent.MatchString(ua) {
		return true
	}
	// Cubot is a phone brand.
	return crawlerUserAgent.MatchString(strings.ReplaceAll(ua, "cubot", ""))
}

// arrivalLanding is the page a visitor landed on. Friend circle addresses
// are private, so only their route is kept.
func arrivalLanding(r *http.Request) string {
	p := r.URL.Path
	if strings.HasPrefix(p, "/friends/") {
		p = routePattern(r)
	}
	p = strings.ToValidUTF8(p, "")
	if chars := []rune(p); len(chars) > 200 {
		p = string(chars[:200])
	}
	return p
}

// EnableArrivals starts recording where visitors come from.
func (h *Handler) EnableArrivals(repo domain.ArrivalRepo) { h.arrivalRepo = repo }

// ArrivalMiddleware records page loads that come from outside the site. It
// runs after UserMiddleware, which identifies the visitor, and never fails
// a request.
func (h *Handler) ArrivalMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// A dot means a file, or a scanner asking for one ("/.env").
		if h.arrivalRepo == nil || r.Method != http.MethodGet || isHX(r) ||
			isAssetPath(r.URL.Path) || strings.HasPrefix(r.URL.Path, "/embed/") ||
			strings.Contains(r.URL.Path, ".") {
			next.ServeHTTP(w, r)
			return
		}
		channel, source, host, ok := arrivalSource(r)
		if !ok {
			next.ServeHTTP(w, r)
			return
		}

		ww := middleware.NewWrapResponseWriter(w, r.ProtoMajor)
		next.ServeHTTP(ww, r)
		if ww.Status() >= 400 || !strings.HasPrefix(ww.Header().Get("Content-Type"), "text/html") {
			return
		}

		userId := GetUserIDFromContext(r.Context())
		if userId == "" || isCrawler(r.UserAgent()) {
			metrics.Arrivals.WithLabelValues(channel, "bot").Inc()
			return
		}

		// Browsers since 2023 say they are opening a page; scripts posing
		// as one usually don't. A search engine may also load a result before
		// anyone clicks it, and the click then sends nothing.
		confirmed := !strings.Contains(r.Header.Get("Sec-Purpose"), "prefetch") &&
			r.Header.Get("Sec-Fetch-Mode") == "navigate" &&
			r.Header.Get("Sec-Fetch-Dest") == "document"

		// The visitor may already have closed the page. The short limit keeps
		// a busy database from holding the page back.
		ctx, cancel := context.WithTimeout(context.WithoutCancel(r.Context()), 250*time.Millisecond)
		defer cancel()
		isNew, err := h.arrivalRepo.Record(ctx, &domain.Arrival{
			UserId:    userId,
			Channel:   channel,
			Source:    source,
			Host:      host,
			Landing:   arrivalLanding(r),
			Confirmed: confirmed,
		})
		if err != nil {
			logger.Warn("[Arrivals] Couldn't record an arrival. %v", err)
			return
		}
		if isNew {
			visitor := "unconfirmed"
			if confirmed {
				visitor = "person"
			}
			metrics.Arrivals.WithLabelValues(channel, visitor).Inc()
		}
	})
}

// runArrivalCleanup deletes arrivals past their retention, at start-up and
// then daily.
func (h *Handler) runArrivalCleanup(ctx context.Context) {
	ticker := time.NewTicker(24 * time.Hour)
	defer ticker.Stop()
	for {
		qctx, cancel := context.WithTimeout(ctx, 30*time.Second)
		n, err := h.arrivalRepo.DeleteBefore(qctx, time.Now().Add(-arrivalRetention))
		cancel()
		if err != nil {
			logger.Warn("[Arrivals] Couldn't delete old arrivals. %v", err)
		} else if n > 0 {
			logger.Info("[Arrivals] Deleted %d old arrivals", n)
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}
