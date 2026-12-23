package http

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strings"

	"github.com/krtffl/torro/internal/domain"
	"github.com/krtffl/torro/internal/logger"
	"github.com/krtffl/torro/internal/rating"
)

// LeaderboardEntry represents a single entry in the leaderboard display
type LeaderboardEntry struct {
	Rank        int     `json:"rank"`
	TorronId    string  `json:"torron_id"`
	TorronName  string  `json:"torron_name"`
	TorronImage string  `json:"torron_image"`
	Rating      float64 `json:"rating"`
	VoteCount   int     `json:"vote_count"`
	RankChange  int     // places gained (positive) or lost since the last visit
}

// WinsInTen is how many duels out of ten this torró would win against an
// average one.
func (e LeaderboardEntry) WinsInTen() float64 { return rating.WinsInTen(e.Rating, rating.Average) }

// Percent is the length of the bar.
func (e LeaderboardEntry) Percent() int { return RankRow{Wins: e.WinsInTen()}.Percent() }

// movement says how the place changed since the visitor's last visit, or
// nothing when it didn't.
func (e LeaderboardEntry) movement() string {
	switch {
	case e.RankChange == 1:
		return "Puja 1 lloc"
	case e.RankChange > 1:
		return fmt.Sprintf("Puja %d llocs", e.RankChange)
	case e.RankChange == -1:
		return "Baixa 1 lloc"
	case e.RankChange < -1:
		return fmt.Sprintf("Baixa %d llocs", -e.RankChange)
	}
	return ""
}

// entriesTable draws entries with the "rank-table" partial. These standings
// carry no price, and their duels only when they belong to a voter.
func entriesTable(entries []LeaderboardEntry, lang string) RankTable {
	name := "Torró"
	if lang == "es" {
		name = "Turrón"
	}
	t := RankTable{Head: rankHead(lang, name)}
	t.Head.Price, t.Head.Duels = "", ""
	for _, e := range entries {
		t.Rows = append(t.Rows, RankRow{
			Rank: e.Rank, Title: e.TorronName, Sub: e.movement(), Path: "/torro/" + e.TorronId, Wins: e.WinsInTen(),
		})
	}
	return t
}

// LeaderboardContent holds data for template rendering
type LeaderboardContent struct {
	HX                 bool
	Title              string
	ViewType           string // "personal" or "global"
	SelectedCategory   string
	ShowCategoryFilter bool
	Categories         []*domain.Class
	Entries            []LeaderboardEntry
	Error              string
	MinVotes           int
	Table              RankTable
	Share              ShareBar

	// Dietary/allergen filter chips state
	FilterVegan       bool
	FilterGlutenFree  bool
	FilterLactoseFree bool
	FilterOrganic     bool
}

// parseTorroFilter reads dietary filter flags from the request's query
// parameters, e.g. ?vegan=true&gluten_free=true&lactose_free=true&organic=true
func parseTorroFilter(r *http.Request) domain.TorroFilter {
	q := r.URL.Query()
	return domain.TorroFilter{
		IsVegan:       q.Get("vegan") == "true",
		IsGlutenFree:  q.Get("gluten_free") == "true",
		IsLactoseFree: q.Get("lactose_free") == "true",
		IsOrganic:     q.Get("organic") == "true",
	}
}

// leaderboard handles the main leaderboard page with view and category selection
func (h *Handler) leaderboard(w http.ResponseWriter, r *http.Request) {
	logger.Info("[Handler - Leaderboard] Incoming request")

	// Get query parameters
	viewType := r.URL.Query().Get("view")
	if viewType == "" {
		viewType = "personal" // Default to personal view
	}

	category := r.URL.Query().Get("category")
	if category == "" {
		category = "global" // Default to global category
	}

	userId := GetUserIDFromContext(r.Context())
	if userId == "" {
		logger.Error("[Handler - Leaderboard] No user ID in context")
		http.Error(w, "User not found", http.StatusUnauthorized)
		return
	}

	// Get all classes for category selector
	classes, err := h.classRepo.List(r.Context())
	if err != nil {
		logger.Error("[Handler - Leaderboard] Couldn't list classes. %v", err)
		http.Error(w, "Internal Server Error", http.StatusInternalServerError)
		return
	}

	// A specific but non-existent category must 404 rather than silently
	// rendering an empty leaderboard. The empty/default case resolves to the
	// "global" pseudo-category above and is always valid.
	if category != "global" && !classExists(classes, category) {
		logger.Warn("[Handler - Leaderboard] Unknown category: %s", category)
		http.Error(w, "Categoria no trobada", http.StatusNotFound)
		return
	}

	filter := parseTorroFilter(r)

	var entries []LeaderboardEntry
	var errorMsg string
	var minVotes int
	var title string

	// Fetch data based on view type
	if viewType == "personal" {
		entries, errorMsg, minVotes = h.fetchPersonalLeaderboard(r, userId, category, filter)
		if category == "global" {
			title = "Els meus resultats"
		} else {
			className := h.getClassName(classes, category)
			title = fmt.Sprintf("Els meus resultats: %s", className)
		}
	} else {
		entries, errorMsg = h.fetchGlobalLeaderboard(r, category, filter)
		if category == "global" {
			title = "Els resultats de tothom"
		} else {
			className := h.getClassName(classes, category)
			title = fmt.Sprintf("Els resultats de tothom: %s", className)
		}
	}

	// Track rank changes (only for personal view with entries)
	if viewType == "personal" && len(entries) > 0 {
		entries = h.calculateRankChanges(r, w, entries, category)
	}

	// The link goes to the public ranking: a personal one shows each visitor
	// their own.
	var share ShareBar
	if viewType == "personal" && len(entries) > 0 {
		share = ShareBar{Text: shareText(entries), URL: siteBaseURL + "/ranquing-de-torrons", Lang: "ca"}
	}

	content := LeaderboardContent{
		HX:                 isHX(r),
		Title:              title,
		ViewType:           viewType,
		SelectedCategory:   category,
		ShowCategoryFilter: true,
		Categories:         classes,
		Entries:            entries,
		Error:              errorMsg,
		MinVotes:           minVotes,
		Table:              entriesTable(entries, "ca"),
		Share:              share,
		FilterVegan:        filter.IsVegan,
		FilterGlutenFree:   filter.IsGlutenFree,
		FilterLactoseFree:  filter.IsLactoseFree,
		FilterOrganic:      filter.IsOrganic,
	}

	buf := h.bpool.Get()
	defer h.bpool.Put(buf)

	if err := h.template.ExecuteTemplate(buf, "leaderboard.html", content); err != nil {
		logger.Error("[Handler - Leaderboard] Couldn't execute template. %v", err)
		http.Error(w, "Internal Server Error", http.StatusInternalServerError)
		return
	}

	buf.WriteTo(w)
}

// fetchPersonalLeaderboard gets personalized rankings for a user, optionally
// narrowed down by dietary filter flags
func (h *Handler) fetchPersonalLeaderboard(r *http.Request, userId, category string, filter domain.TorroFilter) ([]LeaderboardEntry, string, int) {
	minVotes := getMinVotesForClass(category)
	if category == "global" {
		// getMinVotesForClass only knows the concrete class ids "1".."5"; the
		// "global" pseudo-category falls through to its default (25). Gate the
		// global/absolute leaderboard on the shared threshold instead so it
		// stays consistent with the JSON API and /wrapped, /reveal.
		minVotes = globalLeaderboardMinVotes
	}

	// The "Global" competition is class id "5" AND the "global" pseudo-category;
	// both mean "the whole thing", gated on total votes. The stats page unlocks
	// class "5" against user.VoteCount (see stats_handler.go) and its "Veure
	// resultats" link passes category=5, so this leaderboard MUST count total
	// votes for "5" too — otherwise it re-checks the tiny per-arena count and
	// contradicts the stats page ("51/50 unlocked" -> "no tens prou vots").
	isGlobal := category == "global" || category == "5"

	// Check if user has enough votes
	var voteCount int
	var err error
	if isGlobal {
		// For global, check total vote count
		user, err := h.userRepo.Get(r.Context(), userId)
		if err != nil {
			logger.Error("[Handler - Leaderboard] Couldn't get user. %v", err)
			return nil, "Error al carregar els resultats", 0
		}
		voteCount = user.VoteCount
	} else {
		// For specific class, check class vote count
		voteCount, err = h.userRepo.GetVoteCountForClass(r.Context(), userId, category)
		if err != nil {
			logger.Error("[Handler - Leaderboard] Couldn't get vote count. %v", err)
			return nil, "Error al carregar els resultats", 0
		}
	}

	if voteCount < minVotes {
		return nil, "Encara no tens prou vots per veure els teus resultats", minVotes
	}

	// Fetch personalized leaderboard
	var apiEntries []*domain.UserLeaderboardEntry
	if category == "global" {
		apiEntries, err = h.userEloRepo.GetUserGlobalLeaderboard(r.Context(), userId, filter)
	} else {
		apiEntries, err = h.userEloRepo.GetUserLeaderboard(r.Context(), userId, category, filter)
	}

	if err != nil {
		logger.Error("[Handler - Leaderboard] Couldn't fetch personal leaderboard. %v", err)
		return nil, "Error al carregar els resultats", 0
	}

	// Convert to display format
	entries := make([]LeaderboardEntry, len(apiEntries))
	for i, entry := range apiEntries {
		entries[i] = LeaderboardEntry{
			Rank:        entry.Rank,
			TorronId:    entry.TorronId,
			TorronName:  entry.TorronName,
			TorronImage: entry.TorronImage,
			Rating:      entry.Rating,
			VoteCount:   entry.VoteCount,
		}
	}

	return entries, "", 0
}

// fetchGlobalLeaderboard gets community-wide rankings, optionally narrowed
// down by dietary filter flags
func (h *Handler) fetchGlobalLeaderboard(r *http.Request, category string, filter domain.TorroFilter) ([]LeaderboardEntry, string) {
	// Fetch global leaderboard via torron repository. An empty classId
	// means "all classes" (used for the "global" pseudo-category).
	classId := category
	if category == "global" {
		classId = ""
	}

	torrons, err := h.torroRepo.ListFiltered(r.Context(), classId, filter)
	if err != nil {
		logger.Error("[Handler - Leaderboard] Couldn't fetch torrons. %v", err)
		return nil, "Error al carregar els resultats"
	}

	// Convert to display format
	entries := make([]LeaderboardEntry, 0, len(torrons))
	rank := 1
	for _, torron := range torrons {
		// Skip discontinued products
		if torron.Discontinued {
			continue
		}

		entries = append(entries, LeaderboardEntry{
			Rank:        rank,
			TorronId:    torron.Id,
			TorronName:  torron.Name,
			TorronImage: torron.Image,
			Rating:      torron.Rating,
			VoteCount:   0, // Global view doesn't show per-user vote counts
		})
		rank++

		// Limit to top 100
		if rank > 100 {
			break
		}
	}

	return entries, ""
}

// classExists reports whether classId matches a real class row, so callers can
// reject a specific-but-unknown class with a 404 instead of an empty 200.
func classExists(classes []*domain.Class, classId string) bool {
	for _, class := range classes {
		if class.Id == classId {
			return true
		}
	}
	return false
}

// getClassName is a helper to get class name by ID
func (h *Handler) getClassName(classes []*domain.Class, classId string) string {
	for _, class := range classes {
		if class.Id == classId {
			return class.Name
		}
	}
	return "Desconegut"
}

// shareText names the visitor's first three torrons.
func shareText(entries []LeaderboardEntry) string {
	names := make([]string, 0, 3)
	for _, e := range entries[:min(3, len(entries))] {
		names = append(names, e.TorronName)
	}
	return fmt.Sprintf("Els meus torrons preferits al Torrorèndum %d: %s. I els teus?", lastSeasonYear(), strings.Join(names, ", "))
}

// calculateRankChanges compares current ranks with previous visit and updates entries
func (h *Handler) calculateRankChanges(r *http.Request, w http.ResponseWriter, entries []LeaderboardEntry, category string) []LeaderboardEntry {
	cookieName := fmt.Sprintf("ranks_%s", category)

	// Read previous ranks from cookie
	previousRanks := make(map[string]int)
	if cookie, err := r.Cookie(cookieName); err == nil && cookie.Value != "" {
		decodedValue, _ := url.QueryUnescape(cookie.Value)
		json.Unmarshal([]byte(decodedValue), &previousRanks)
	}

	// Create new ranks map for storing
	currentRanks := make(map[string]int)

	// Calculate changes and update entries
	for i := range entries {
		currentRanks[entries[i].TorronId] = entries[i].Rank

		if prevRank, exists := previousRanks[entries[i].TorronId]; exists {
			entries[i].RankChange = prevRank - entries[i].Rank
		}
	}

	// Store current ranks in cookie for next visit
	ranksJSON, _ := json.Marshal(currentRanks)
	http.SetCookie(w, &http.Cookie{
		Name:     cookieName,
		Value:    url.QueryEscape(string(ranksJSON)),
		Path:     "/",
		MaxAge:   30 * 24 * 60 * 60, // 30 days
		HttpOnly: true,
		Secure:   r.TLS != nil,
		SameSite: http.SameSiteLaxMode,
	})

	return entries
}
