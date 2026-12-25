package http

import (
	"context"
	"errors"
	"math"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/httprate"
	"github.com/go-chi/render"

	"github.com/krtffl/torro/internal/domain"
	"github.com/krtffl/torro/internal/game"
	"github.com/krtffl/torro/internal/logger"
	"github.com/krtffl/torro/internal/metrics"
)

// JSON API of the 2.0 game (docs/GAME.md). Arguments come from the query
// string or a form body, whichever htmx or a fetch finds easier.

const (
	gameDefaultLimit = 50
	gameMaxLimit     = 200
)

// EnableGame switches the 2.0 game on. Call it before the server runs.
func (h *Handler) EnableGame(s *game.Service) { h.game = s }

func (h *Handler) gameRoutes(r chi.Router) {
	// Per voter, like the duels' limit, but higher: a round can take several
	// taps (swaps, undo) and is quicker to answer. Votes can't be stuffed by
	// tapping fast, since each voter's weight in the tables is capped.
	limit := httprate.Limit(60, time.Minute,
		httprate.WithKeyFuncs(func(r *http.Request) (string, error) {
			return GetUserIDFromContext(r.Context()), nil
		}),
		httprate.WithLimitHandler(func(w http.ResponseWriter, r *http.Request) {
			logger.Warn("[Handler - Game] Rate limit exceeded for user %s", GetUserIDFromContext(r.Context()))
			http.Error(w, "You're voting too quickly. Please slow down.", http.StatusTooManyRequests)
		}))

	r.Route("/api/game", func(r chi.Router) {
		r.Get("/modes", h.gameModes)
		r.Get("/championships/brands", h.gameBrands)
		r.Get("/championships/torrons", h.gameTorrons)
		r.Get("/championships/flavours", h.gameRaces)
		r.Get("/championships/flavours/{id}", h.gameRace)

		r.Group(func(r chi.Router) {
			r.Use(requireVoter)
			r.Get("/memory", h.gameMemory)
			r.Group(func(r chi.Router) {
				r.Use(limit)
				r.Post("/memory", h.gameRemember)
				r.Post("/rounds", h.gameStart)
				r.Post("/rounds/{id}/pick", h.gamePick)
				r.Post("/rounds/{id}/pass", h.gamePass)
				r.Post("/rounds/{id}/untried", h.gameUntried)
				r.Post("/rounds/{id}/undo", h.gameUndo)
			})
		})
	})
}

// requireVoter answers 401 to requests with no voter identity.
func requireVoter(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if GetUserIDFromContext(r.Context()) == "" {
			gameError(w, r, errNoVoter)
			return
		}
		next.ServeHTTP(w, r)
	})
}

var errNoVoter = errors.New(string(domain.UnauthorizedError) + ": No user session found")

func gameError(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, errNoVoter):
		render.Render(w, r, domain.ErrUnauthorized(err))
	case errors.Is(err, domain.ErrRoundClosed), errors.Is(err, domain.ErrNotEnoughCards):
		render.Render(w, r, domain.ErrConflict(err))
	default:
		if !strings.HasPrefix(err.Error(), string(domain.ValidationError)) &&
			!strings.HasPrefix(err.Error(), string(domain.NotFoundError)) {
			logger.Error("[Handler - Game] %s %s failed. %v", r.Method, r.URL.Path, err)
		}
		render.Render(w, r, domain.ErrFromRepo(err))
	}
}

// gameJSON answers with v, or with err if there is one.
func gameJSON(w http.ResponseWriter, r *http.Request, v any, err error) {
	if err != nil {
		gameError(w, r, err)
		return
	}
	// Everything here depends on the voter or changes by the minute.
	w.Header().Set("Cache-Control", "no-store")
	render.JSON(w, r, v)
}

func (h *Handler) gameModes(w http.ResponseWriter, r *http.Request) {
	menu, err := h.game.Menu(r.Context(), GetUserIDFromContext(r.Context()))
	gameJSON(w, r, menu, err)
}

func (h *Handler) gameStart(w http.ResponseWriter, r *http.Request) {
	rc := domain.RoundContext{
		Mode:    domain.GameMode(r.FormValue("mode")),
		Flavour: r.FormValue("flavour"),
		Brand:   r.FormValue("brand"),
	}
	round, err := h.game.Start(r.Context(), GetUserIDFromContext(r.Context()), rc, r.FormValue("torro"))
	gameJSON(w, r, round, err)
}

func (h *Handler) gamePick(w http.ResponseWriter, r *http.Request) {
	out, err := h.game.Pick(r.Context(), GetUserIDFromContext(r.Context()), chi.URLParam(r, "id"), r.FormValue("card"))
	if err == nil {
		metrics.GameRounds.WithLabelValues(string(out.Round.Mode), "picked").Inc()
	}
	gameJSON(w, r, out, err)
}

func (h *Handler) gamePass(w http.ResponseWriter, r *http.Request) {
	out, err := h.game.Pass(r.Context(), GetUserIDFromContext(r.Context()), chi.URLParam(r, "id"))
	if err == nil {
		metrics.GameRounds.WithLabelValues(string(out.Round.Mode), "passed").Inc()
	}
	gameJSON(w, r, out, err)
}

func (h *Handler) gameUntried(w http.ResponseWriter, r *http.Request) {
	round, err := h.game.Swap(r.Context(), GetUserIDFromContext(r.Context()), chi.URLParam(r, "id"), r.FormValue("card"))
	if err == nil {
		metrics.Skips.Inc()
	}
	gameJSON(w, r, round, err)
}

func (h *Handler) gameUndo(w http.ResponseWriter, r *http.Request) {
	round, err := h.game.Undo(r.Context(), GetUserIDFromContext(r.Context()), chi.URLParam(r, "id"))
	if err == nil {
		metrics.GameRounds.WithLabelValues(string(round.Mode), "undone").Inc()
	}
	gameJSON(w, r, round, err)
}

func (h *Handler) gameMemory(w http.ResponseWriter, r *http.Request) {
	m, err := h.game.Memory(r.Context(), GetUserIDFromContext(r.Context()))
	gameJSON(w, r, m, err)
}

func (h *Handler) gameRemember(w http.ResponseWriter, r *http.Request) {
	known, err := strconv.ParseBool(r.FormValue("known"))
	if err != nil {
		gameError(w, r, errBadParam("known"))
		return
	}
	if err := h.game.Remember(r.Context(), GetUserIDFromContext(r.Context()),
		r.FormValue("torro"), r.FormValue("brand"), known); err != nil {
		gameError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func errBadParam(name string) error {
	return errors.New(string(domain.ValidationError) + ": Invalid or missing " + name)
}

// gameTable is what every championship answer opens with.
type gameTable struct {
	Scope  game.Scope     `json:"scope"`
	Season *domain.Season `json:"season,omitempty"`
	AsOf   time.Time      `json:"as_of"`
}

// tables loads the scope asked for: season (default), all or me.
func (h *Handler) tables(ctx context.Context, r *http.Request) (*game.Tables, gameTable, error) {
	scope := game.Scope(r.FormValue("scope"))
	if scope == "" {
		scope = game.ScopeSeason
	}
	userId := GetUserIDFromContext(ctx)
	if scope == game.ScopeMine && userId == "" {
		return nil, gameTable{}, errNoVoter
	}
	t, err := h.game.Tables(ctx, scope, userId)
	if err != nil {
		return nil, gameTable{}, err
	}
	return t, gameTable{Scope: scope, Season: t.Season, AsOf: t.At}, nil
}

func (h *Handler) gameBrands(w http.ResponseWriter, r *http.Request) {
	t, head, err := h.tables(r.Context(), r)
	if err != nil {
		gameError(w, r, err)
		return
	}
	liked, points := t.FilterBrands(domain.BrandKind(r.FormValue("kind")))
	gameJSON(w, r, struct {
		gameTable
		Liked  []game.BrandStanding `json:"preferides"`
		Points []game.BrandPoints   `json:"sabors"`
	}{head, liked, points}, nil)
}

func (h *Handler) gameTorrons(w http.ResponseWriter, r *http.Request) {
	filter := game.TorroFilter{
		Flavour: r.FormValue("flavour"),
		Family:  r.FormValue("family"),
		Brand:   r.FormValue("brand"),
		Kind:    domain.BrandKind(r.FormValue("kind")),
		Igp:     r.FormValue("igp"),
	}
	var err error
	if v := r.FormValue("sugar_free"); v != "" {
		if filter.SugarFree, err = strconv.ParseBool(v); err != nil {
			gameError(w, r, errBadParam("sugar_free"))
			return
		}
	}
	for name, dst := range map[string]*float64{"min_eur_kg": &filter.MinEurPerKg, "max_eur_kg": &filter.MaxEurPerKg} {
		if v := r.FormValue(name); v != "" {
			if *dst, err = strconv.ParseFloat(v, 64); err != nil || !(*dst >= 0) || math.IsInf(*dst, 0) {
				gameError(w, r, errBadParam(name))
				return
			}
		}
	}
	limit, offset := gameDefaultLimit, 0
	for name, dst := range map[string]*int{"limit": &limit, "offset": &offset} {
		if v := r.FormValue(name); v != "" {
			if *dst, err = strconv.Atoi(v); err != nil || *dst < 0 {
				gameError(w, r, errBadParam(name))
				return
			}
		}
	}

	t, head, err := h.tables(r.Context(), r)
	if err != nil {
		gameError(w, r, err)
		return
	}
	rows := t.FilterTorrons(filter)
	from := min(offset, len(rows))
	to := from + min(limit, gameMaxLimit, len(rows)-from)
	gameJSON(w, r, struct {
		gameTable
		Total   int                  `json:"total"`
		Torrons []game.TorroStanding `json:"torrons"`
	}{head, len(rows), rows[from:to]}, nil)
}

func (h *Handler) gameRaces(w http.ResponseWriter, r *http.Request) {
	t, head, err := h.tables(r.Context(), r)
	if err != nil {
		gameError(w, r, err)
		return
	}
	gameJSON(w, r, struct {
		gameTable
		Races []game.Race `json:"races"`
	}{head, t.Races}, nil)
}

func (h *Handler) gameRace(w http.ResponseWriter, r *http.Request) {
	t, head, err := h.tables(r.Context(), r)
	if err != nil {
		gameError(w, r, err)
		return
	}
	race, err := t.Race(chi.URLParam(r, "id"))
	if err != nil {
		gameError(w, r, err)
		return
	}
	gameJSON(w, r, struct {
		gameTable
		game.Race
		Torrons []game.TorroStanding `json:"torrons"`
	}{head, race, t.FilterTorrons(game.TorroFilter{Flavour: race.Flavour.Id})}, nil)
}
