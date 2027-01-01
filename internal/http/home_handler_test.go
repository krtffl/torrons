package http

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/krtffl/torro/internal/rating"
)

func TestSeasonBand(t *testing.T) {
	ed := editions[len(editions)-1]
	for name, tc := range map[string]struct {
		now  time.Time
		want string
	}{
		"weeks before":            {time.Date(ed.Year, time.December, 23, 12, 0, 0, 0, madrid), "Falten 14 dies per saber qui guanya"},
		"the day before":          {time.Date(ed.Year+1, time.January, 5, 23, 59, 0, 0, madrid), "Falta 1 dia per saber qui guanya"},
		"the last minute":         {time.Date(ed.Year+1, time.January, 6, 23, 59, 0, 0, madrid), "Avui és l'últim dia per votar"},
		"closed":                  {ed.Cutoff, "Mira qui va guanyar el Nadal 2026"},
		"midnight is Madrid time": {time.Date(ed.Year+1, time.January, 4, 23, 30, 0, 0, time.UTC), "Falta 1 dia per saber qui guanya"},
	} {
		if got := seasonBand(ed, tc.now).Title; got != tc.want {
			t.Errorf("%s: %q, want %q", name, got, tc.want)
		}
	}
}

func TestHomeOpensWithADuelWhileVotingIsOpen(t *testing.T) {
	h := pageHandler(t)
	ed := editions[len(editions)-1]
	c := h.homeContent(t.Context(), ed.Cutoff.Add(-time.Minute))
	if c.Duel == nil || c.Results != nil {
		t.Fatalf("want a duel and no results, got %v, %v", c.Duel, c.Results)
	}
	if c.Torrons != 4 || c.Brands != 3 {
		t.Errorf("counts: %d torrons, %d brands", c.Torrons, c.Brands)
	}
}

func TestHomeAnnouncesTheWinnersOnceClosed(t *testing.T) {
	h := pageHandler(t)
	ed := editions[len(editions)-1]
	c := h.homeContent(t.Context(), ed.Cutoff)
	if c.Results == nil || c.Duel != nil {
		t.Fatalf("want results and no duel, got %v, %v", c.Results, c.Duel)
	}
	if got := c.Results.First; got.Title != "Millor torró tou" || got.Names[0].Title != "Torrons Vicens, Tou ametlla" || got.Path != "/torro/v-tou" {
		t.Errorf("first winner: %+v", got)
	}
	if len(c.Results.Others) != 1 || c.Results.Others[0].Title != "Millor supermercat" {
		t.Errorf("only supermarkets have enough duels besides, got %+v", c.Results.Others)
	}
	if c = h.homeContent(t.Context(), time.Date(ed.Year+1, time.February, 1, 0, 0, 0, 0, madrid)); c.Results != nil {
		t.Error("from February the duel comes back")
	}
}

func TestSeasonWinnerTie(t *testing.T) {
	names := []TopRow{{Title: "A", Path: "/torro/a"}, {Title: "B", Path: "/torro/b"}}
	if w := newSeasonWinner("Millor torró tou", "tou", "/tipus/tou", names); w.Title != "Millor torró tou (empat tècnic)" || w.Path != "/tipus/tou" || len(w.Names) != 2 {
		t.Errorf("tie: %+v", w)
	}
}

// A front page that can't reach the standings still answers.
func TestHomeSurvivesALeagueFailure(t *testing.T) {
	h := pageHandler(t)
	h.leagueRepo = &failingLeagueRepo{}
	rec := httptest.NewRecorder()
	h.index(rec, httptest.NewRequest(http.MethodGet, "/", nil))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `id="duel"`) {
		t.Errorf("code %d, body without the duel", rec.Code)
	}
	if got := rec.Header().Get("Cache-Control"); got != "private, no-cache" {
		t.Errorf("each visitor gets their own duel, Cache-Control %q", got)
	}
}

func TestMyRanking(t *testing.T) {
	h := pageHandler(t)
	s, err := h.leagueData(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	// This visitor prefers the one everybody else puts last.
	groups := myGroups(s, []rating.Outcome{{Winner: "e-tou", Loser: "v-tou", N: 2}, {Winner: "e-tou", Loser: "h-tou", N: 1}})
	if len(groups) != 1 || groups[0].Rows[0].Title != "El Corte Inglés" || groups[0].Rows[0].Won != 3 || groups[0].Rows[0].Of != 3 {
		t.Fatalf("own order: %+v", groups)
	}
	got := disagreements(s, groups)
	want := "Per a tu, el millor torró tou és Turrón blando, d'El Corte Inglés. Per a la resta, va 3r."
	if len(got) != 1 || got[0] != want {
		t.Errorf("disagreements = %q, want %q", got, want)
	}
	// One win is not an opinion yet.
	if got := disagreements(s, myGroups(s, []rating.Outcome{{Winner: "e-tou", Loser: "v-tou", N: 1}})); got != nil {
		t.Errorf("one duel must not start an argument: %q", got)
	}
}

func TestSearchCatalogue(t *testing.T) {
	h := pageHandler(t)
	s, err := h.leagueData(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	for query, want := range map[string]int{
		"INGLES":           2, // brand and product, accents ignored
		"mercadona":        2, // found by the shop's name
		"tou hacendado":    1, // every word, in any order
		"dur":              1,
		"no-existeix":      0,
		"   ":              0,
		"hacendado vicens": 0,
	} {
		if rows, total := searchCatalogue(s, query); total != want || len(rows) != want {
			t.Errorf("%q: %d rows, total %d, want %d", query, len(rows), total, want)
		}
	}
}

func TestSearchPageEscapesTheQuery(t *testing.T) {
	h := pageHandler(t)
	rec := httptest.NewRecorder()
	h.search(rec, httptest.NewRequest(http.MethodGet, "/cerca?q=%3Cscript%3Ealert(1)%3C/script%3E", nil))
	if rec.Code != http.StatusOK || strings.Contains(rec.Body.String(), "<script>alert(1)") {
		t.Errorf("code %d, query not escaped", rec.Code)
	}
}
