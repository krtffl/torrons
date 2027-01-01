package http

import (
	"fmt"
	"net/http"
	"sync"
	"time"

	"github.com/krtffl/torro/internal/domain"
	"github.com/krtffl/torro/internal/logger"
)

// rankingTopN is how many torróns the public ranking page lists for the
// overall standings. Long enough to be a substantive, linkable resource,
// short enough to stay scannable (per-category blocks cover the tail).
const rankingTopN = 20

// rankingCategoryStoredN is how many leaders per category the cached
// payload keeps. Templates showing fewer (the ranking page's per-category
// blocks show 3) truncate at render time; the per-category pages
// (/millor-torro-de-xocolata, /torrons-albert-adria) list all of them.
const rankingCategoryStoredN = 10

// RankingCategory is one category block on the public ranking page: the
// class plus its current top entries.
type RankingCategory struct {
	Class   *domain.Class
	Entries []LeaderboardEntry
}

// RankingContent is the template payload for ranquing.html, the public,
// crawlable community ranking (unlike /leaderboard, which defaults to a
// per-visitor personalized view and is noindexed for that reason).
type RankingContent struct {
	HX         bool
	Entries    []LeaderboardEntry
	Categories []RankingCategory
	TotalVotes int
	// UpdatedAt is the human-readable (Catalan) date the cached standings
	// were computed, surfaced on-page as a freshness signal; UpdatedAtES is
	// the same date for the Spanish pages; UpdatedAtISO is the instant for
	// the <time datetime> attribute.
	UpdatedAt    string
	UpdatedAtES  string
	UpdatedAtISO string
}

// Table draws the overall ranking on the Catalan page.
func (c RankingContent) Table() RankTable { return entriesTable(c.Entries, "ca") }

// TableES draws it on the Spanish one.
func (c RankingContent) TableES() RankTable { return entriesTable(c.Entries, "es") }

// TopTen draws the ten best, for the buying guide.
func (c RankingContent) TopTen() RankTable {
	return entriesTable(c.Entries[:min(10, len(c.Entries))], "ca")
}

// Card draws the three leaders of a category.
func (c RankingCategory) Card() TopCard {
	card := TopCard{Title: c.Class.Name, Path: "/classes/" + c.Class.Id + "/vote", More: "Vota aquesta categoria"}
	for _, e := range c.Entries[:min(3, len(c.Entries))] {
		card.Rows = append(card.Rows, TopRow{Title: e.TorronName, Path: "/torro/" + e.TorronId, Wins: e.WinsInTen, Provisional: e.Provisional})
	}
	return card
}

// rankingCache memoizes the public ranking payload for as long as the league
// snapshot it was built from, so these pages always show the figures of the
// type, brand and product pages. Same serve-stale-on-error pattern as
// pressCache: a transient DB failure serves the last good value, not a 500.
var rankingCache struct {
	mu      sync.RWMutex
	content RankingContent
	at      time.Time // the snapshot's own At
	hasData bool
}

// publicRanking handles GET /ranquing-de-torrons: the stable, indexable
// community ranking page. This page exists first for search engines and AI
// assistants ("rànquing de torrons", "quin és el millor torró") - it needs
// no cookie, shows the same content to every visitor, and links every torró
// detail page, unlike the personalized /leaderboard.
func (h *Handler) publicRanking(w http.ResponseWriter, r *http.Request) {
	h.renderRankingPage(w, r, "ranquing.html", "PublicRanking")
}

// renderRankingPage renders one of the standings-backed public pages from
// the shared rankingContent cache — the ranking-page counterpart of
// renderStaticPage. Cache headers are set only after a successful render,
// so an error response can never go out with a public max-age and get
// pinned by a shared cache.
func (h *Handler) renderRankingPage(w http.ResponseWriter, r *http.Request, templateName, logTag string) {
	logger.Info("[Handler - %s] Incoming request", logTag)

	content, err := h.rankingContent(r)
	if err != nil {
		logger.Error("[Handler - %s] Couldn't build ranking. %v", logTag, err)
		h.renderErrorPage(w)
		return
	}

	content.HX = isHX(r)

	buf := h.bpool.Get()
	defer h.bpool.Put(buf)

	if err := h.template.ExecuteTemplate(buf, templateName, content); err != nil {
		logger.Error("[Handler - %s] Couldn't execute template. %v", logTag, err)
		h.renderErrorPage(w)
		return
	}

	setStaticPageCacheHeaders(w)
	buf.WriteTo(w)
}

// millorsVicens handles GET /millors-torrons-vicens: a buying-guide framing
// of the same cached standings, targeting the "millors torrons Vicens" /
// "quin torró de Vicens comprar" query family (no answer page existed
// anywhere for it at the 2026-08-17 baseline). Shares rankingContent's
// cache, so it adds no query load.
func (h *Handler) millorsVicens(w http.ResponseWriter, r *http.Request) {
	h.renderRankingPage(w, r, "millors_vicens.html", "MillorsVicens")
}

// rankingES handles GET /es/ranking-de-turrones: the Spanish twin of the
// public ranking page, hreflang-paired with /ranquing-de-torrons.
func (h *Handler) rankingES(w http.ResponseWriter, r *http.Request) {
	h.renderRankingPage(w, r, "ranking_es.html", "RankingES")
}

// rankingContent returns the cached ranking payload, recomputing it when the
// standings have been refreshed. On failure it serves the last good value if
// one exists, only surfacing the error when there is nothing cached at all.
func (h *Handler) rankingContent(r *http.Request) (RankingContent, error) {
	standings, err := h.leagueData(r.Context())

	rankingCache.mu.RLock()
	cached, at, hasData := rankingCache.content, rankingCache.at, rankingCache.hasData
	rankingCache.mu.RUnlock()

	if err == nil {
		if hasData && at.Equal(standings.At) {
			return cached, nil
		}
		var content RankingContent
		if content, err = h.computeRankingContent(r); err == nil {
			rankingCache.mu.Lock()
			defer rankingCache.mu.Unlock()
			rankingCache.content, rankingCache.at, rankingCache.hasData = content, standings.At, true
			return content, nil
		}
	}
	if hasData {
		logger.Warn("[Handler - PublicRanking] Serving stale ranking after refresh failure. %v", err)
		return cached, nil
	}
	return RankingContent{}, err
}

// computeRankingContent assembles the overall top-N, the per-category
// leaders, and the total vote count from the repositories.
func (h *Handler) computeRankingContent(r *http.Request) (RankingContent, error) {
	ctx := r.Context()

	// These pages are the Torrons Vicens ranking (title, meta, JSON-LD say
	// so): keep other brands and the cross-brand arenas out. The brand
	// league lives at /marques.
	vicensOnly := domain.TorroFilter{Brand: "vicens"}
	global, errMsg := h.fetchGlobalLeaderboard(r, "global", vicensOnly)
	if errMsg != "" {
		return RankingContent{}, fmt.Errorf("fetching global standings: %s", errMsg)
	}
	if len(global) > rankingTopN {
		global = global[:rankingTopN]
	}

	classes, err := h.classRepo.List(ctx)
	if err != nil {
		return RankingContent{}, fmt.Errorf("listing classes: %w", err)
	}

	categories := make([]RankingCategory, 0, len(classes))
	for _, class := range classes {
		if class.IsArena() {
			continue
		}
		entries, errMsg := h.fetchGlobalLeaderboard(r, class.Id, vicensOnly)
		if errMsg != "" {
			return RankingContent{}, fmt.Errorf("fetching standings for class %s: %s", class.Id, errMsg)
		}
		if len(entries) == 0 {
			continue
		}
		if len(entries) > rankingCategoryStoredN {
			entries = entries[:rankingCategoryStoredN]
		}
		categories = append(categories, RankingCategory{Class: class, Entries: entries})
	}

	totalVotes, err := h.pressStatsRepo.TotalVotes(ctx)
	if err != nil {
		return RankingContent{}, fmt.Errorf("counting votes: %w", err)
	}

	now := time.Now()
	return RankingContent{
		Entries:      global,
		Categories:   categories,
		TotalVotes:   totalVotes,
		UpdatedAt:    formatCatalanDate(now),
		UpdatedAtES:  formatSpanishDate(now),
		UpdatedAtISO: now.Format("2006-01-02"),
	}, nil
}

// catalanMonths maps time.Month to lowercase Catalan month names for
// visible on-page dates.
var catalanMonths = [...]string{
	time.January:   "gener",
	time.February:  "febrer",
	time.March:     "març",
	time.April:     "abril",
	time.May:       "maig",
	time.June:      "juny",
	time.July:      "juliol",
	time.August:    "agost",
	time.September: "setembre",
	time.October:   "octubre",
	time.November:  "novembre",
	time.December:  "desembre",
}

// formatCatalanDate renders t as a Catalan long date ("17 d'agost de 2026"),
// applying the vowel elision (d'abril, d'agost, d'octubre).
func formatCatalanDate(t time.Time) string {
	month := catalanMonths[t.Month()]
	particle := "de "
	switch t.Month() {
	case time.April, time.August, time.October:
		particle = "d'"
	}
	return fmt.Sprintf("%d %s%s de %d", t.Day(), particle, month, t.Year())
}

// catalanDay renders a stored RFC 3339 timestamp as the Catalan date it was in
// Madrid ("25 de desembre de 2026"). An unreadable value is returned as it is.
func catalanDay(timestamp string) string {
	t, err := time.Parse(time.RFC3339, timestamp)
	if err != nil {
		return timestamp
	}
	return formatCatalanDate(t.In(madrid))
}

// spanishMonths maps time.Month to lowercase Spanish month names for the
// /es/ pages' visible dates.
var spanishMonths = [...]string{
	time.January:   "enero",
	time.February:  "febrero",
	time.March:     "marzo",
	time.April:     "abril",
	time.May:       "mayo",
	time.June:      "junio",
	time.July:      "julio",
	time.August:    "agosto",
	time.September: "septiembre",
	time.October:   "octubre",
	time.November:  "noviembre",
	time.December:  "diciembre",
}

// formatSpanishDate renders t as a Spanish long date ("17 de agosto de 2026").
func formatSpanishDate(t time.Time) string {
	return fmt.Sprintf("%d de %s de %d", t.Day(), spanishMonths[t.Month()], t.Year())
}
