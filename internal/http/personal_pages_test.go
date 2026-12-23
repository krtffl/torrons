package http

import (
	"context"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/krtffl/torro/internal/domain"
)

func TestUntriedAndBack(t *testing.T) {
	h := pageHandler(t)
	tastings := &fakeTastingRepo{untried: []string{"h-tou", "discontinued"}}
	h.tastingRepo = tastings

	rec := httptest.NewRecorder()
	h.untried(rec, asVisitor(httptest.NewRequest(http.MethodGet, "/no-provats", nil), "u", nil))
	body := rec.Body.String()
	if !strings.Contains(body, `action="/torro/h-tou/provat"`) || strings.Contains(body, "discontinued") {
		t.Error("the list must hold the untried torrons still in the catalogue, and only those")
	}
	if got := rec.Header().Get("Cache-Control"); got != "private, no-cache" {
		t.Errorf("personal page, Cache-Control %q", got)
	}

	for name, tc := range map[string]struct {
		user, torro string
		code        int
	}{
		"nobody":  {"", "h-tou", http.StatusSeeOther},
		"unknown": {"u", "nope", http.StatusNotFound},
		"tried":   {"u", "h-tou", http.StatusSeeOther},
	} {
		t.Run(name, func(t *testing.T) {
			before := slices.Clone(tastings.untried)
			rec := httptest.NewRecorder()
			req := httptest.NewRequest(http.MethodPost, "/torro/"+tc.torro+"/provat", nil)
			h.markTried(rec, asVisitor(req, tc.user, map[string]string{"id": tc.torro}))
			if rec.Code != tc.code {
				t.Errorf("code %d, want %d", rec.Code, tc.code)
			}
			if changed := !slices.Equal(before, tastings.untried); changed != (name == "tried") {
				t.Errorf("tastings changed: %v", changed)
			}
			tastings.untried = before
		})
	}
}

func TestPickedStatus(t *testing.T) {
	h := pageHandler(t)
	get := func(id string) *domain.Torro {
		p, err := h.torroRepo.Get(t.Context(), id)
		if err != nil {
			t.Fatal(err)
		}
		return p
	}
	vicens, hacendado, dur := get("v-tou"), get("h-tou"), get("v-dur")

	if got, want := h.pickedStatus(t.Context(), "h-tou", vicens, hacendado), "Has triat Hacendado. Va 2n de 3 torrons tous."; got != want {
		t.Errorf("%q, want %q", got, want)
	}
	// One brand on both sides: the product tells them apart. A type of one has no places.
	if got, want := h.pickedStatus(t.Context(), "v-dur", vicens, dur), "Has triat Dur ametlla."; got != want {
		t.Errorf("%q, want %q", got, want)
	}
	h.leagueRepo = &failingLeagueRepo{}
	resetLeagueCache(t)
	if got, want := h.pickedStatus(t.Context(), "v-tou", vicens, hacendado), "Has triat Torrons Vicens."; got != want {
		t.Errorf("without standings: %q, want %q", got, want)
	}
}

// When the answer is saved and only the next duel fails, the browser must know
// not to offer a retry.
func TestNextDuelFailureSaysTheAnswerWasSaved(t *testing.T) {
	h := pageHandler(t)
	h.torroRepo = productRepo{}
	rec := httptest.NewRecorder()
	h.renderNextDuel(rec, httptest.NewRequest(http.MethodPost, "/", nil), "arena-tou", "p0", "")
	if rec.Code != http.StatusInternalServerError || rec.Header().Get(answerSavedHeader) == "" {
		t.Errorf("code %d, header %q", rec.Code, rec.Header().Get(answerSavedHeader))
	}
}

func TestDuelWithARequestedTorro(t *testing.T) {
	h := pageHandler(t)
	for torro, want := range map[string]string{
		"e-tou": "/pairings/p2/vote?id=e-tou", // the requested one
		"nope":  "/pairings/p1/vote?id=v-tou", // can't be paired: any duel
	} {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, "/classes/arena-tou/vote?torro="+torro, nil)
		h.vote(rec, asVisitor(req, "", map[string]string{"id": "arena-tou"}))
		if !strings.Contains(rec.Body.String(), want) {
			t.Errorf("%s: no %q", torro, want)
		}
	}
}

func TestTypeRedirect(t *testing.T) {
	for query, want := range map[string]string{
		"?id=tou": "/tipus/tou", "": "/tipus-de-torrons", "?id=//evil.example": "/tipus-de-torrons",
	} {
		rec := httptest.NewRecorder()
		typeRedirect(rec, httptest.NewRequest(http.MethodGet, "/tipus"+query, nil))
		if got := rec.Header().Get("Location"); got != want {
			t.Errorf("%q goes to %q, want %q", query, got, want)
		}
	}
}

// Every public ranking shows the figure of the product page, whatever the
// rating stored on the product says.
func TestCommunityRankingAgreesWithTheTypeRanking(t *testing.T) {
	h := pageHandler(t)
	s, err := h.leagueData(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	entries, err := h.communityRanking(t.Context(), "", domain.TorroFilter{}, 3)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 3 || entries[0].TorronId != "v-tou" {
		t.Fatalf("entries: %+v", entries)
	}
	for i, e := range entries {
		if i > 0 && e.WinsInTen > entries[i-1].WinsInTen {
			t.Errorf("place %d wins more than the one above", e.Rank)
		}
		for _, p := range s.Products {
			if p.Id == e.TorronId && (p.WinsInTen() != e.WinsInTen || p.Duels != e.Duels || e.Provisional != (p.Duels < lowDataDuels)) {
				t.Errorf("%s: %+v disagrees with its own page", e.TorronId, e)
			}
		}
	}
}

// The podium of a type says so when its first two are too close to call.
func TestEditionPodiumTie(t *testing.T) {
	rows := []ProductRow{{Rank: 1, ProductStanding: &domain.ProductStanding{Id: "a"}}}
	for _, tc := range []struct {
		tie, es bool
		want    string
	}{{true, false, "Empat tècnic"}, {true, true, "Empate técnico"}, {false, false, ""}} {
		card := editionPodium(EditionType{Id: "tou", Name: "Torró tou", Rows: rows, Tie: tc.tie}, tc.es)
		if card.Tie != tc.want {
			t.Errorf("tie %v es %v: %q", tc.tie, tc.es, card.Tie)
		}
		var sb strings.Builder
		if err := pageHandler(t).template.ExecuteTemplate(&sb, "top-card", card); err != nil {
			t.Fatal(err)
		}
		if got := strings.Contains(sb.String(), `class="pill">Empat`); got != tc.tie {
			t.Errorf("tie %v es %v: drawn %v", tc.tie, tc.es, got)
		}
	}
}

// A leader with a few duels is never announced as the best.
func TestProvisionalLeader(t *testing.T) {
	h := pageHandler(t)
	for page, says := range map[string]string{
		"ranquing.html": "millor torró segons", "ranking_es.html": "mejor turrón según",
		"millors_vicens.html": "de la comunitat és", "category_ranking.html": "el número 1 és",
	} {
		for _, provisional := range []bool{true, false} {
			c := rankingTestContent()
			c.Entries[0].Provisional = provisional
			var data any = c
			if page == "category_ranking.html" {
				data = CategoryPageContent{Entries: c.Entries}
			}
			var sb strings.Builder
			if err := h.template.ExecuteTemplate(&sb, page, data); err != nil {
				t.Fatal(err)
			}
			body := strings.Join(strings.Fields(sb.String()), " ")
			if got := strings.Contains(body, says); got == provisional {
				t.Errorf("%s, provisional %v: names a winner %v", page, provisional, got)
			}
		}
	}
}

// The untried count and its list agree: neither holds what is no longer sold.
func TestUntriedRowsSkipDiscontinued(t *testing.T) {
	s := &leagueSnapshot{Products: []*domain.ProductStanding{{Id: "a", Name: "A"}}}
	if rows := untriedRows(s, []string{"gone", "a"}); len(rows) != 1 || rows[0].Id != "a" {
		t.Errorf("rows %+v", rows)
	}
}

// A leader still marked provisional can't share a technical tie either.
func TestNoTieWithAProvisionalLeader(t *testing.T) {
	for duels, want := range map[int]bool{lowDataDuels - 1: false, lowDataDuels: true} {
		s := &leagueSnapshot{
			Types:  []*domain.ProductType{{Id: "tou", NameCa: "Torró tou", NameEs: "Turrón blando"}},
			Brands: []*domain.Brand{{Id: "a", Name: "A", Kind: domain.BrandKindOwnBrand}, {Id: "b", Name: "B", Kind: domain.BrandKindOwnBrand}},
			Products: []*domain.ProductStanding{
				{Id: "1", Brand: "a", Type: "tou", Rating: 1510, RatingSE: 80, Duels: duels},
				{Id: "2", Brand: "b", Type: "tou", Rating: 1500, RatingSE: 80, Duels: 90},
			},
		}
		c := buildEdition(editions[0], "ca", true, s)
		if c.Types[0].Tie != want || c.BrandTie != want || c.SuperTie != want {
			t.Errorf("leader with %d duels: type %v, brands %v, supermarkets %v", duels, c.Types[0].Tie, c.BrandTie, c.SuperTie)
		}
	}
}

// countingVotes counts how often the ranking payload is rebuilt.
type countingVotes struct {
	domain.PressStatsRepo
	calls int
}

func (c *countingVotes) TotalVotes(context.Context) (int, error) { c.calls++; return c.calls, nil }

// The ranking pages are rebuilt when the standings are, and only then.
func TestRankingFollowsTheStandings(t *testing.T) {
	h := pageHandler(t)
	votes := &countingVotes{}
	h.pressStatsRepo, h.classRepo = votes, &fakeClassRepo{}
	reset := func() {
		rankingCache.mu.Lock()
		rankingCache.content, rankingCache.at, rankingCache.hasData = RankingContent{}, time.Time{}, false
		rankingCache.mu.Unlock()
	}
	reset()
	t.Cleanup(reset)

	get := func(step string, want int) {
		t.Helper()
		c, err := h.rankingContent(httptest.NewRequest(http.MethodGet, "/ranquing-de-torrons", nil))
		if err != nil || votes.calls != want || c.TotalVotes != want {
			t.Errorf("%s: err %v, built %d times, got build %d, want %d", step, err, votes.calls, c.TotalVotes, want)
		}
	}
	get("first request", 1)
	get("same standings", 1)
	resetLeagueCache(t)
	get("new standings", 2)
	h.leagueRepo = &failingLeagueRepo{}
	resetLeagueCache(t)
	get("standings unavailable", 2)

	reset()
	if _, err := h.rankingContent(httptest.NewRequest(http.MethodGet, "/", nil)); err == nil {
		t.Error("with nothing stored, a failure must surface")
	}
}
