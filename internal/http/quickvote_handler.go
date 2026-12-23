package http

import (
	"math/rand/v2"
	"net/http"
	"net/url"
)

// quickVoteArenas are the brand arenas a first-time visitor is dropped
// into, weighted toward the types most people have actually tasted (tou
// and dur are on every Christmas table; guirlatxe is niche).
var quickVoteArenas = []struct {
	class  string
	weight int
}{
	{"arena-tou", 4},
	{"arena-dur", 3},
	{"arena-xocolata-crocant", 2},
	{"arena-rovell-cremat", 1},
}

// quickVote handles GET /vota: straight into a duel, no category picker.
// It is the short link for sharing ("torro.cat/vota") and the target of the
// "vote now" calls to action. ?tipus=<type> picks that type's arena,
// and ?torro=<id> asks for a duel with that product in it.
func (h *Handler) quickVote(w http.ResponseWriter, r *http.Request) {
	class := pickQuickVoteArena(r.URL.Query().Get("tipus"), rand.IntN)
	target := "/classes/" + class + "/vote"
	if id := r.URL.Query().Get("torro"); id != "" {
		target += "?torro=" + url.QueryEscape(id)
	}
	// Redirects are not cached: every visit should draw a fresh arena.
	w.Header().Set("Cache-Control", "no-store")
	if isHX(r) {
		// htmx follows the 302 itself, but then pushes /vota into history;
		// HX-Location makes it load and push the real vote URL instead.
		w.Header().Set("HX-Location", `{"path":"`+target+`","target":"#main-content"}`)
		w.WriteHeader(http.StatusOK)
		return
	}
	http.Redirect(w, r, target, http.StatusFound)
}

func pickQuickVoteArena(tipus string, intn func(int) int) string {
	// Any type with a brand arena (guirlatxe too, though it is not in the
	// random draw). tipus is only compared, never echoed into a URL.
	if isArenaType(tipus) {
		return "arena-" + tipus
	}
	total := 0
	for _, a := range quickVoteArenas {
		total += a.weight
	}
	n := intn(total)
	for _, a := range quickVoteArenas {
		if n < a.weight {
			return a.class
		}
		n -= a.weight
	}
	return quickVoteArenas[0].class
}
