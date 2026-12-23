package http

import (
	"context"
	"fmt"
	"net/http"
	"regexp"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/render"

	"github.com/krtffl/torro/internal/domain"
	"github.com/krtffl/torro/internal/logger"
)

// DuelSide is one of the two cards. Title is the big line and Sub the one
// under it: brand over product when the brands differ, the other way round
// when one brand meets itself.
type DuelSide struct {
	Id     string
	Title  string
	Sub    string
	Weight string
	TypeId string
	// VoteURL takes the vote and Target is what its answer replaces.
	VoteURL string
	Target  string
}

// Duel is everything the "duel" partial draws. The home page, the vote page
// and the answer to a vote all render the same one.
type Duel struct {
	PairingId string
	Sides     [2]DuelSide
	// Type names the duel when both sides are the same type of torró.
	Type   *torroType
	TypeId string
	// Votes and Ranked describe the voter: duels done, and how many torrons
	// their own ranking holds.
	Votes  int
	Ranked int
}

// DuelPage is the payload of vote.html.
type DuelPage struct {
	HX   bool
	Duel *Duel
}

// DuelAnswer is the payload of pairing.html: the next duel plus the line that
// says what the last answer did.
type DuelAnswer struct {
	Duel   *Duel
	Status string
}

func newDuel(p *domain.Pairing, a, b *domain.Torro) *Duel {
	d := &Duel{PairingId: p.Id, Sides: newSides(a, b)}
	for i := range d.Sides {
		d.Sides[i].VoteURL = fmt.Sprintf("/pairings/%s/vote?id=%s", p.Id, d.Sides[i].Id)
		d.Sides[i].Target = "#duel"
	}
	if id := d.Sides[0].TypeId; id != "" && id == d.Sides[1].TypeId {
		t := typeOf(id, "")
		d.Type, d.TypeId = &t, id
	}
	return d
}

// newSides describes two products facing each other. The caller says where
// each vote goes.
func newSides(a, b *domain.Torro) [2]DuelSide {
	var sides [2]DuelSide
	sameBrand := a.Brand == b.Brand
	for i, t := range []*domain.Torro{a, b} {
		sides[i] = DuelSide{Id: t.Id, Title: t.BrandName, Sub: t.Name, TypeId: deref(t.Type), Weight: weightLabel(t)}
		if sameBrand {
			sides[i].Title, sides[i].Sub = t.Name, t.BrandName
		}
	}
	return sides
}

func weightLabel(t *domain.Torro) string {
	switch {
	case weightInName.MatchString(t.Name):
		return "" // the name already says it
	case t.WeightGrams != nil && *t.WeightGrams > 0:
		return fmt.Sprintf("%d g", *t.WeightGrams)
	case t.Weight != nil:
		return *t.Weight
	}
	return ""
}

var weightInName = regexp.MustCompile(`(?i)\d\s*(g|gr|kg)\b`)

// loadDuel turns a pairing into the duel to draw for the current visitor.
func (h *Handler) loadDuel(ctx context.Context, p *domain.Pairing) (*Duel, error) {
	a, err := h.torroRepo.Get(ctx, p.Torro1)
	if err != nil {
		return nil, err
	}
	b, err := h.torroRepo.Get(ctx, p.Torro2)
	if err != nil {
		return nil, err
	}
	d := newDuel(p, a, b)

	// The voter's tally is a courtesy line: without it the duel still works.
	if userId := GetUserIDFromContext(ctx); userId != "" {
		if user, err := h.userRepo.Get(ctx, userId); err != nil {
			logger.Warn("[Handler - Duel] Couldn't get the voter's tally. %v", err)
		} else if d.Votes = user.VoteCount; d.Votes > 0 {
			if ranked, err := h.userEloRepo.ListByUser(ctx, userId); err != nil {
				logger.Warn("[Handler - Duel] Couldn't count the voter's torrons. %v", err)
			} else {
				d.Ranked = len(ranked)
			}
		}
	}
	return d, nil
}

// vote handles GET /classes/{id}/vote: one duel of that class. With
// ?torro=<id> the duel includes that product.
func (h *Handler) vote(w http.ResponseWriter, r *http.Request) {
	logger.Info("[Handler - Vote] Incoming request")

	ctx := r.Context()
	classId := chi.URLParam(r, "id")

	var p *domain.Pairing
	var err error
	if torroId := r.URL.Query().Get("torro"); torroId != "" {
		if p, err = h.pairingRepo.GetRandomWith(ctx, classId, torroId, GetUserIDFromContext(ctx)); err != nil {
			logger.Warn("[Handler - Vote] No pairing in %s for the requested torró. %v", classId, err)
			p = nil
		}
	}
	if p == nil {
		if p, err = h.pairingRepo.GetRandomForUser(ctx, classId, "", GetUserIDFromContext(ctx)); err != nil {
			logger.Error("[Handler - Vote] Couldn't get random pairing. %v", err)
			// A nonexistent class (or one with no pairings) surfaces as a
			// not-found repo error -> 404, not a 500.
			render.Render(w, r, domain.ErrFromRepo(err))
			return
		}
	}

	duel, err := h.loadDuel(ctx, p)
	if err != nil {
		logger.Error("[Handler - Vote] Couldn't load the duel. %v", err)
		render.Render(w, r, domain.ErrInternal(err))
		return
	}

	buf := h.bpool.Get()
	defer h.bpool.Put(buf)
	if err := h.template.ExecuteTemplate(buf, "vote.html", DuelPage{HX: isHX(r), Duel: duel}); err != nil {
		logger.Error("[Handler - Vote] Couldn't execute template. %v", err)
		h.renderErrorPage(w)
		return
	}
	buf.WriteTo(w)
}

// answerSavedHeader tells site.js that a failed response lost only the next
// duel, not the answer.
const answerSavedHeader = "X-Answer-Saved"

// renderNextDuel serves the next duel of a class as the pairing.html partial,
// never repeating excludePairingId and skipping products the voter said they
// haven't tried. Shared by the vote and "haven't tried it" paths, both already
// saved by then: a failure here says so, or the voter would answer again.
func (h *Handler) renderNextDuel(w http.ResponseWriter, r *http.Request, classId, excludePairingId, status string) {
	w.Header().Set(answerSavedHeader, "true")
	ctx := r.Context()
	p, err := h.pairingRepo.GetRandomForUser(ctx, classId, excludePairingId, GetUserIDFromContext(ctx))
	if err != nil {
		logger.Error("[Handler - NextDuel] Couldn't get random pairing. %v", err)
		render.Render(w, r, domain.ErrInternal(err))
		return
	}
	duel, err := h.loadDuel(ctx, p)
	if err != nil {
		logger.Error("[Handler - NextDuel] Couldn't load the duel. %v", err)
		render.Render(w, r, domain.ErrInternal(err))
		return
	}

	buf := h.bpool.Get()
	defer h.bpool.Put(buf)
	if err := h.template.ExecuteTemplate(buf, "pairing.html", DuelAnswer{Duel: duel, Status: status}); err != nil {
		logger.Error("[Handler - NextDuel] Couldn't execute template. %v", err)
		h.renderErrorPage(w)
		return
	}
	buf.WriteTo(w)
}

// pickedStatus says where the torró just picked stands in the ranking of its
// type. The standings may be up to a minute old; without them the line only
// confirms the pick.
func (h *Handler) pickedStatus(ctx context.Context, winnerId string, a, b *domain.Torro) string {
	winner := a
	if b.Id == winnerId {
		winner = b
	}
	name := winner.BrandName
	if a.Brand == b.Brand {
		name = winner.Name
	}
	status := fmt.Sprintf("Has triat %s.", name)

	s, err := h.leagueData(ctx)
	if err != nil {
		logger.Warn("[Handler - Result] Couldn't place the picked torró. %v", err)
		return status
	}
	pos, ok := s.position(winnerId)
	if !ok || pos.Of == 1 {
		return status
	}
	if pos.Row.LowData() {
		return status + " Encara té pocs duels per saber quin lloc ocupa."
	}
	return status + fmt.Sprintf(" Va %s de %d %s.", ordinal(pos.Row.Rank), pos.Of, lowerFirst(typeOf(pos.Row.Type, "").Plural))
}

// duelClass is the arena where a product meets others of its type.
func duelClass(typeId string) string {
	if strings.TrimSpace(typeId) == "" {
		return ""
	}
	return "arena-" + typeId
}
