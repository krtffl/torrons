package http

import (
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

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

	rec := httptest.NewRecorder()
	h.quickVote(rec, httptest.NewRequest(http.MethodGet, "/vota?tipus=tou&torro=a%26b", nil))
	if got := rec.Header().Get("Location"); got != "/classes/arena-tou/vote?torro=a%26b" {
		t.Errorf("Location %q", got)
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
