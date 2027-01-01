package http

import (
	"context"
	"fmt"
	"io/fs"
	"mime"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/go-chi/httprate"
	"github.com/go-chi/render"

	torrons "github.com/krtffl/torro"
	"github.com/krtffl/torro/internal/logger"
)

type Server struct {
	ctx        context.Context
	shutdownFn context.CancelFunc
	// done is closed once the HTTP server has finished draining in-flight
	// requests, so Shutdown can block on it before the caller closes the DB.
	done chan struct{}

	port           uint
	handler        *Handler
	trustedProxies []string
	indexNowKey    string
}

func New(
	port uint,
	handler *Handler,
	trustedProxies []string,
	indexNowKey string,
) *Server {
	ctx, shutdownFn := context.WithCancel(context.Background())

	return &Server{
		ctx:            ctx,
		shutdownFn:     shutdownFn,
		done:           make(chan struct{}),
		port:           port,
		handler:        handler,
		trustedProxies: trustedProxies,
		indexNowKey:    indexNowKey,
	}
}

func (srv *Server) Run() error {
	logger.Info("[HTTP] - Starting to listen on port %d", srv.port)
	r := chi.NewMux()

	// Resolve the real client IP from forwarding headers, but only when they
	// come from a trusted proxy — replaces chi's middleware.RealIP, which
	// trusted X-Forwarded-For from any client and made the per-IP rate limiter
	// bypassable. Must run before the rate-limit middleware below so it keys off
	// the resolved RemoteAddr.
	realIP := newTrustedProxyResolver(srv.trustedProxies)

	// Request id first so the access log and any panic log carry it; observe
	// wraps recoverer so a recovered panic is still logged and counted as 500.
	r.Use(middleware.RequestID)
	r.Use(observe)
	r.Use(recoverer)
	r.Use(realIP.middleware)
	r.Use(middleware.URLFormat)
	// HEAD falls through to the GET handler when no HEAD route exists, so
	// uptime checkers and crawlers that probe with HEAD get 200 instead of
	// 405 (net/http drops the body). After URLFormat so it matches the same
	// dotless routing path the GET routes are registered under.
	r.Use(middleware.GetHead)
	// 301 "/sobre/" -> "/sobre" instead of 404: trailing-slash typos and
	// externally-mangled links keep their link equity. Registered after
	// URLFormat so "/sobre.html/" also resolves. Must NOT cover /public/*:
	// http.FileServer canonicalizes directory URLs by ADDING a trailing
	// slash, so the two middlewares would 301 each other forever on
	// /public/<dir> URLs (go-chi/chi#343).
	r.Use(func(next http.Handler) http.Handler {
		redirecting := middleware.RedirectSlashes(next)
		return http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
			if strings.HasPrefix(req.URL.Path, "/public/") {
				next.ServeHTTP(w, req)
				return
			}
			redirecting.ServeHTTP(w, req)
		})
	})
	r.Use(render.SetContentType(render.ContentTypeJSON))

	// Compress text responses (HTML/CSS/JS/JSON/XML/SVG). Everything was served
	// uncompressed before — e.g. main.css went out at ~172 KB. Binary types not
	// in this list (image/png, image/jpeg — the generated cards and photos) are
	// left untouched since they're already compressed.
	r.Use(middleware.Compress(5,
		"text/html", "text/css", "application/javascript", "text/javascript",
		"application/json", "application/xml", "text/xml", "image/svg+xml",
		"text/plain",
	))

	// Per-IP rate limit on pages and API calls. Static assets under
	// /public/ have a separate, higher limit: one page view pulls ~15 of them (CSS, JS, fonts,
	// images), so counting them let a single visitor burn the budget in a
	// few clicks, and carrier-grade NAT puts many mobile users behind one
	// IP. Assets are embedded and cached. 300/min still
	// stops scrapers and floods; votes have their own per-user limit below.
	pageLimiter := httprate.Limit(
		300,                                     // requests
		1*time.Minute,                           // per duration
		httprate.WithKeyFuncs(httprate.KeyByIP), // per IP address
		httprate.WithLimitHandler(func(w http.ResponseWriter, r *http.Request) {
			logger.Warn("[HTTP Server] Rate limit exceeded for IP: %s", r.RemoteAddr)
			http.Error(w, "Rate limit exceeded. Please try again later.", http.StatusTooManyRequests)
		}),
	)
	// Assets get their own, much higher ceiling so one IP still can't pull
	// the image set or force CSS re-compression in a tight loop.
	assetLimiter := httprate.Limit(
		3000,
		1*time.Minute,
		httprate.WithKeyFuncs(httprate.KeyByIP),
		httprate.WithLimitHandler(func(w http.ResponseWriter, r *http.Request) {
			logger.Warn("[HTTP Server] Asset rate limit exceeded for IP: %s", r.RemoteAddr)
			http.Error(w, "Rate limit exceeded. Please try again later.", http.StatusTooManyRequests)
		}),
	)
	r.Use(func(next http.Handler) http.Handler {
		pages := pageLimiter(next)
		assets := assetLimiter(next)
		return http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
			if strings.HasPrefix(req.URL.Path, "/public/") {
				assets.ServeHTTP(w, req)
				return
			}
			pages.ServeHTTP(w, req)
		})
	})

	// Per-user rate limiting for vote-casting routes, layered on top of the
	// blanket per-IP limit above. Keyed by the anonymous user cookie (set
	// by UserMiddleware, registered below - by the time a request reaches
	// this route-scoped middleware every global middleware has already
	// run) rather than IP, so it throttles one identity hammering the vote
	// endpoint rather than one network address. 20/minute comfortably
	// covers fast human clicking while meaningfully slowing scripted ELO
	// manipulation - see docs/design-prompts or project notes for why a
	// permanent per-pairing block isn't used instead: GetRandom draws
	// repeatedly from the same small fixed pairing pool per class, so
	// blocking a re-vote outright would eventually lock a user out of
	// voting entirely once they'd seen every pairing once.
	voteRateLimiter := httprate.Limit(
		20,
		1*time.Minute,
		httprate.WithKeyFuncs(func(r *http.Request) (string, error) {
			// Anonymous voters (no user) are limited per client IP rather
			// than sharing one "" bucket. RemoteAddr is already the real
			// client IP (trusted-proxy resolver above).
			if id := GetUserIDFromContext(r.Context()); id != "" {
				return id, nil
			}
			return "ip:" + r.RemoteAddr, nil
		}),
		httprate.WithLimitHandler(func(w http.ResponseWriter, r *http.Request) {
			logger.Warn("[HTTP Server] Vote rate limit exceeded for user %s", GetUserIDFromContext(r.Context()))
			http.Error(w, "You're voting too quickly. Please slow down.", http.StatusTooManyRequests)
		}),
	)

	// Security headers middleware
	r.Use(func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			// HSTS: force HTTPS for a year (incl. subdomains). Only emitted for
			// requests that actually arrived over HTTPS, detected via the
			// proxy-set X-Forwarded-Proto (TLS is terminated at the reverse
			// proxy, so r.TLS is nil here) or a direct TLS connection. This
			// avoids pinning HSTS on plain-HTTP health checks. No `preload` — that
			// is a hard-to-reverse commitment best opted into separately.
			if r.TLS != nil || strings.EqualFold(r.Header.Get("X-Forwarded-Proto"), "https") {
				w.Header().Set("Strict-Transport-Security", "max-age=31536000; includeSubDomains")
			}

			// Prevent MIME sniffing
			w.Header().Set("X-Content-Type-Options", "nosniff")

			// Enable XSS filter
			w.Header().Set("X-XSS-Protection", "1; mode=block")

			// Control referrer information
			w.Header().Set("Referrer-Policy", "strict-origin-when-cross-origin")

			// Permissions Policy: Restrict browser features
			w.Header().Set("Permissions-Policy", "geolocation=(), microphone=(), camera=()")

			// X-Permitted-Cross-Domain-Policies
			w.Header().Set("X-Permitted-Cross-Domain-Policies", "none")

			// The embeddable leaderboard widget (/embed/*) is meant to be
			// loaded cross-origin inside a third party's <iframe> - that's
			// the entire point of shipping it (backlink/SEO value).
			// X-Frame-Options: DENY blocks all framing regardless of CSP,
			// so that path gets its own, deliberately permissive framing
			// policy instead. Every other route keeps the exact previous
			// behavior unchanged.
			if strings.HasPrefix(r.URL.Path, "/embed/") {
				w.Header().Set("Content-Security-Policy",
					"default-src 'self'; "+
						"style-src 'self' 'unsafe-inline'; "+
						"img-src 'self' data:; "+
						"frame-ancestors *")
			} else {
				// Prevent clickjacking
				w.Header().Set("X-Frame-Options", "DENY")

				// Content Security Policy (configured for HTMX app; htmx is
				// self-hosted under /public/js/, so no script CDN origin)
				w.Header().Set("Content-Security-Policy",
					"default-src 'self'; "+
						"script-src 'self' 'unsafe-inline'; "+
						"style-src 'self' 'unsafe-inline'; "+
						"font-src 'self'; "+
						"img-src 'self' data:")
			}

			next.ServeHTTP(w, r)
		})
	})

	// User tracking middleware - identifies users via cookies
	r.Use(srv.handler.UserMiddleware)
	r.Use(srv.handler.ArrivalMiddleware)

	assets, err := fs.Sub(torrons.Public, "public")
	if err != nil {
		logger.Fatal("[HTTP Server] - Failed to run templates. %v", err)
	}

	fileServer := http.FileServer(http.FS(assets))

	// Embedded assets were served with no Cache-Control at all, so browsers
	// re-fetched them (~19 MB of images) on every visit. Cache them: images,
	// icons and other assets are content-stable -> long TTL; CSS/JS can change
	// on a deploy without a new filename -> short TTL so a deploy propagates
	// quickly. (Fingerprinted filenames + immutable would allow a max TTL on
	// everything; that's a follow-up.)
	// The alpine runtime image has no /etc/mime.types, and Go's built-in
	// table lacks these two, so they would go out untyped.
	_ = mime.AddExtensionType(".woff2", "font/woff2")
	_ = mime.AddExtensionType(".webmanifest", "application/manifest+json")
	publicAssets := http.StripPrefix("/public/", fileServer)
	r.Handle("/public/*", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasPrefix(r.URL.Path, "/public/images/"),
			strings.HasPrefix(r.URL.Path, "/public/icons/"),
			strings.HasPrefix(r.URL.Path, "/public/assets/"),
			strings.HasSuffix(r.URL.Path, ".woff2"):
			w.Header().Set("Cache-Control", "public, max-age=2592000") // 30 days
		default:
			w.Header().Set("Cache-Control", "public, max-age=3600") // 1 hour
		}
		publicAssets.ServeHTTP(w, r)
	}))

	// Branded 404 with recovery links instead of chi's plain-text default.
	// Registered on the root router so it covers every unmatched path.
	r.NotFound(srv.handler.notFound)

	// ********** W E B  U I **********
	r.Route("/", func(r chi.Router) {
		// Default these routes to text/html so their template responses are
		// compressible (see defaultHTMLContentType). Scoped to this group so the
		// /public/* file server (registered above) keeps its per-file types.
		r.Use(defaultHTMLContentType)

		r.Get("/healthcheck", srv.handler.handleHealthcheck)
		r.Get("/version", handleVersion)
		// Registered WITHOUT the file extension. The global middleware.URLFormat
		// strips a trailing ".ext" from the routing path before chi matches, so a
		// route registered as "/robots.txt" never matches GET /robots.txt (it 404s
		// - the handlers were unreachable dead code). Registering the dotless path
		// makes BOTH "/robots" and the real "/robots.txt" resolve, the same trick
		// already used for "/share/card.png". The handlers set Content-Type
		// themselves, so the served bytes are unaffected.
		r.Get("/robots", robotsTxt)
		r.Get("/sitemap", srv.handler.sitemapXML)
		r.Get("/llms", llmsTxt)

		// IndexNow key-verification file ({key}.txt at the root, containing
		// the key). Dotless registration for the same URLFormat reason as
		// /robots above. The daily pinger itself starts in Run below. The
		// key is validated first: chi panics on route patterns containing
		// '{', '}' or '*', so a malformed key must disable IndexNow, not
		// crash the whole server at startup.
		if srv.indexNowKey != "" {
			if !validIndexNowKey(srv.indexNowKey) {
				logger.Warn("[HTTP Server] INDEXNOW_KEY is not a valid IndexNow key (a-z A-Z 0-9 and dashes only); IndexNow disabled")
				srv.indexNowKey = ""
			} else {
				key := srv.indexNowKey
				r.Get("/"+key, func(w http.ResponseWriter, r *http.Request) {
					w.Header().Set("Content-Type", "text/plain; charset=utf-8")
					fmt.Fprint(w, key)
				})
			}
		}

		r.Get("/", srv.handler.index)

		r.Get("/classes", srv.handler.classes)
		r.Get("/classes/{id}/vote", srv.handler.vote)
		r.Get("/vota", srv.handler.quickVote)

		r.With(voteRateLimiter).Post("/pairings/{id}/vote", srv.handler.result)
		r.With(voteRateLimiter).Post("/pairings/{id}/skip", srv.handler.skip)

		// Product detail page
		r.Get("/torro/{id}", srv.handler.torroDetail)

		r.Post("/torro/{id}/provat", srv.handler.markTried)

		// Search across brands and torrons
		r.Get("/cerca", srv.handler.search)

		// The visitor's own ranking, and what they have left out of it
		r.Get("/el-meu-ranquing", srv.handler.myRanking)
		r.Get("/no-provats", srv.handler.untried)

		// Leaderboard visualization
		r.Get("/leaderboard", srv.handler.leaderboard)

		// Public, indexable community ranking (the SEO/AEO counterpart of
		// /leaderboard, which defaults to a personalized, noindexed view).
		r.Get("/ranquing-de-torrons", srv.handler.publicRanking)

		// Multi-brand league: brands, supermarket own-brands, per-type rankings.
		r.Get("/marques", srv.handler.brandLeague)
		r.Get("/marques/{id}", srv.handler.brandPage)
		r.Get("/supermercats", srv.handler.supermarketLeague)
		r.Get("/tipus", typeRedirect)
		r.Get("/tipus/{id}", srv.handler.typePage)
		r.Get("/sabors/{slug}", srv.handler.flavourPage)

		// Seasonal editions ("Rànquing torrons Nadal 2026"), live until the
		// night of Reis, then frozen.
		for _, ed := range editions {
			r.Get(ed.PathCa, srv.handler.editionHandler(ed, "ca"))
			r.Get(ed.PathEs, srv.handler.editionHandler(ed, "es"))
		}

		// User statistics page
		r.Get("/stats", srv.handler.stats)

		// Voting history page
		r.Get("/history", srv.handler.history)

		// Shareable result card (PNG). Registered without the ".png"
		// suffix: the global middleware.URLFormat (registered above)
		// strips any trailing ".ext" from the routing path before chi
		// matches it, so a route registered as "/share/card.png" would
		// 404 on that exact request. The public URL clients hit is still
		// GET /share/card.png.
		r.Get("/share/card", srv.handler.shareCard)

		// Phase 2 - The knockout bracket (separate mechanic from the
		// open-voting/ELO pairings above; see internal/domain/bracket.go).
		r.Get("/bracket/{classId}", srv.handler.bracketOverview)
		r.Get("/bracket/{classId}/vote", srv.handler.bracketVote)
		r.With(voteRateLimiter).Post("/bracket/match/{matchId}/vote", srv.handler.bracketMatchVote)

		// Admin-only bracket management, gated by a shared-secret bearer
		// token. See Handler.RequireAdminToken (middleware.go) and the
		// AdminToken config value (internal/config/config.go).
		r.With(srv.handler.RequireAdminToken).Post("/bracket/{classId}/create", srv.handler.bracketCreate)
		r.With(srv.handler.RequireAdminToken).Post("/bracket/{bracketId}/advance", srv.handler.bracketAdvance)

		// Advent daily duel: one featured pairing per calendar day
		r.Get("/advent", srv.handler.advent)

		// Friend circles: shareable, invite-based leaderboards
		r.Get("/friends", srv.handler.friendsIndex)
		r.Post("/friends/create", srv.handler.friendsCreate)
		r.Get("/friends/join/{inviteCode}", srv.handler.friendsJoin)
		// Joining happens on GET, so HEAD must not fall through to it via
		// GetHead: link-preview bots and uptime checkers would join circles.
		r.Head("/friends/join/{inviteCode}", func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusOK)
		})
		r.Get("/friends/{circleId}", srv.handler.friendsLeaderboard)

		// Embeddable leaderboard widget, designed to be loaded cross-origin
		// inside a third party's <iframe> (see the security-headers and
		// UserMiddleware /embed/ special-casing above/in middleware.go).
		r.Get("/embed/leaderboard", srv.handler.embedLeaderboard)

		// Press/stats data page: a permanent, screenshot-friendly page of
		// public aggregate stats, plus the embed snippet generator for the
		// widget above.
		r.Get("/premsa", srv.handler.press)

		// Personal "Torrorèndum Wrapped" campaign recap: page + PNG story
		// card, gated behind the same minimum-vote threshold as the Global
		// leaderboard. Registered without the ".png" suffix for the same
		// reason as /share/card above.
		r.Get("/wrapped", srv.handler.wrapped)
		r.Get("/wrapped/card", srv.handler.wrappedCard)

		// Press-kit aggregate one-pager PNG (the Gran Final's champion),
		// same ".png"-suffix-stripping caveat as above.
		r.Get("/press-kit/card", srv.handler.pressKitCard)

		// Personal "torró personality reveal" (design prompt 14): page +
		// PNG story card, gated behind the same minimum-vote threshold as
		// Wrapped/the Global leaderboard. Registered without the ".png"
		// suffix for the same reason as /share/card above. No
		// admin/rate-limit middleware needed - it's a read-only per-user
		// GET, same as /wrapped.
		r.Get("/reveal", srv.handler.reveal)
		r.Get("/reveal/card", srv.handler.revealCard)

		// Evergreen static content pages (SEO/AEO cluster): About/FAQ, an
		// IGP explainer, a regional-varieties comparison, and a torró
		// glossary. The glossary opens with every type's ranking.
		r.Get("/sobre", srv.handler.about)
		r.Get("/torro-agramunt-igp", srv.handler.igpExplainer)
		r.Get("/torro-agramunt-vs-xixona", srv.handler.agramuntVsXixona)
		r.Get("/tipus-de-torrons", srv.handler.torroGlossary)

		// Buying-guide framing of the public ranking ("quin torró de Vicens
		// triar") - same cached data as /ranquing-de-torrons.
		r.Get("/millors-torrons-vicens", srv.handler.millorsVicens)

		// Keyword-targeted per-category standings pages (see categoryPages
		// in category_page_handler.go).
		for _, page := range categoryPages {
			r.Get("/"+page.Slug, srv.handler.categoryPageHandler(page))
		}

		// Spanish subtree (/es/...): hreflang-paired twins of the Catalan
		// pages.
		r.Get("/es/turron-de-agramunt", srv.handler.turronAgramuntES)
		r.Get("/es/ranking-de-turrones", srv.handler.rankingES)
	})
	// **********        **********

	// ********** U S E R  A P I **********
	r.Route("/api/user", func(r chi.Router) {
		// Get current user's statistics
		r.Get("/stats", srv.handler.handleUserStats)

		// Get personalized leaderboard for a class
		r.Get("/leaderboard/class/{classId}", srv.handler.handleUserLeaderboard)

		// Get personalized global leaderboard
		r.Get("/leaderboard/global", srv.handler.handleUserGlobalLeaderboard)
	})
	// **********           **********

	// ********** C A M P A I G N  A P I **********
	r.Route("/api/campaign", func(r chi.Router) {
		// Get countdown to campaign end (JSON)
		r.Get("/countdown", srv.handler.handleCountdown)

		// Get countdown widget (HTML)
		r.Get("/countdown/widget", srv.handler.handleCountdownWidget)

		// Get active campaign information
		r.Get("/info", srv.handler.handleCampaignInfo)
	})

	r.Route("/api/leaderboard", func(r chi.Router) {
		// Get global leaderboard across all categories
		r.Get("/global", srv.handler.handleGlobalLeaderboard)

		// Get class-specific global leaderboard
		r.Get("/class/{classId}", srv.handler.handleClassLeaderboard)
	})
	// **********                **********

	if srv.handler.game != nil {
		srv.handler.gameRoutes(r)
	}

	httpServer := &http.Server{
		Addr:        fmt.Sprintf(":%d", srv.port),
		Handler:     r,
		ReadTimeout: 15 * time.Second,
		// WriteTimeout's main exposure is the four PNG card render endpoints
		// (the only handlers with meaningfully variable response time).
		// Verified with the render-concurrency semaphore in place
		// (sharecard.TryAcquireRenderSlot): fully saturating it (8 concurrent
		// renders on an 8-core box) completed in <700ms, and even 2x
		// oversaturation (16 concurrent - half correctly shed with 503 via the
		// semaphore's 250ms acquire-wait) completed the rest in ~1.3s. Both are
		// far under this budget, so 15s is not a real ceiling in practice.
		WriteTimeout:   15 * time.Second,
		IdleTimeout:    60 * time.Second,
		MaxHeaderBytes: 1 << 20, // 1 MB
	}

	if srv.handler.arrivalRepo != nil {
		go srv.handler.runArrivalCleanup(srv.ctx)
	}
	go srv.handler.runEditionFreezer(srv.ctx)
	if srv.indexNowKey != "" {
		go srv.handler.runIndexNowPinger(srv.ctx, srv.indexNowKey)
	}

	go func() {
		<-srv.ctx.Done()
		// Drain in-flight requests with a FRESH, bounded deadline. Reusing
		// srv.ctx here would hand Shutdown an already-cancelled context (it is
		// exactly what just unblocked this goroutine), so Shutdown would return
		// instantly WITHOUT draining and kill in-flight requests mid-response.
		drainCtx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		if err := httpServer.Shutdown(drainCtx); err != nil {
			logger.Error("[HTTP Server] - Failed to shutdown on port %d. %v", srv.port, err)
		}
		logger.Info("[HTTP Server] - Server on port %d has shutdown", srv.port)
		close(srv.done)
	}()

	if err := httpServer.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		logger.Fatal("[HTTP Server] - %v", err)
	}

	return nil
}

func (srv *Server) Shutdown() {
	logger.Info("[HTTP Server] - Server on port %d shutting down", srv.port)
	srv.shutdownFn()
	// Block until the drain goroutine has finished shutting the HTTP server
	// down, so the caller (api.Shutdown) doesn't close the DB pool out from
	// under still-draining requests. Bounded so a stuck drain can't hang exit.
	select {
	case <-srv.done:
	case <-time.After(25 * time.Second):
		logger.Warn("[HTTP Server] - Server on port %d drain wait timed out", srv.port)
	}
	logger.Info("[HTTP Server] - Server on port %d shutted down", srv.port)
}
