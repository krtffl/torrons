package http

import (
	"context"
	"fmt"
	"net/http"
	"sort"

	"github.com/go-chi/chi/v5"

	"github.com/krtffl/torro/internal/domain"
	"github.com/krtffl/torro/internal/logger"
	"github.com/krtffl/torro/internal/rating"
)

// MyRankingContent is the payload of el_meu.html: the visitor's own ranking,
// one list per type, from their first duel on.
type MyRankingContent struct {
	HX       bool
	Duels    int
	Groups   []MyGroup
	Disagree []string
	Untried  int
}

// MyGroup is the visitor's order for one type.
type MyGroup struct {
	Title  string
	TypeId string
	Duels  int
	Rows   []MyRow
}

// MyRow is one torró in a MyGroup.
type MyRow struct {
	Rank  int
	Title string
	Sub   string
	Path  string
	Won   int
	Of    int
}

// maxDisagreements keeps the "where you differ" block to a glance.
const maxDisagreements = 3

// myRanking handles GET /el-meu-ranquing.
func (h *Handler) myRanking(w http.ResponseWriter, r *http.Request) {
	content := MyRankingContent{HX: isHX(r)}
	if userId := GetUserIDFromContext(r.Context()); userId != "" {
		if err := h.fillMyRanking(r.Context(), userId, &content); err != nil {
			logger.Error("[Handler - MyRanking] Couldn't build the ranking. %v", err)
			h.renderErrorPage(w)
			return
		}
	}
	h.renderPersonal(w, "el_meu.html", content)
}

func (h *Handler) fillMyRanking(ctx context.Context, userId string, c *MyRankingContent) error {
	s, err := h.leagueData(ctx)
	if err != nil {
		return err
	}
	outcomes, err := h.leagueRepo.UserOutcomes(ctx, userId)
	if err != nil {
		return err
	}
	untried, err := h.tastingRepo.Untried(ctx, userId)
	if err != nil {
		return err
	}
	c.Untried = len(untriedRows(s, untried))
	for _, o := range outcomes {
		c.Duels += o.N
	}
	c.Groups = myGroups(s, outcomes)
	c.Disagree = disagreements(s, c.Groups)
	return nil
}

// myGroups orders the products a visitor has voted on with the same model as
// the public ranking, fitted on their duels alone: winning three out of three
// counts for more than one out of one. The type with most duels comes first.
func myGroups(s *leagueSnapshot, outcomes []rating.Outcome) []MyGroup {
	estimates := rating.Fit(nil, outcomes)
	byType := map[string][]*domain.ProductStanding{}
	for _, p := range s.Products {
		if _, ok := estimates[p.Id]; ok {
			byType[p.Type] = append(byType[p.Type], p)
		}
	}

	var groups []MyGroup
	for id, products := range byType {
		sort.SliceStable(products, func(i, j int) bool {
			a, b := estimates[products[i].Id], estimates[products[j].Id]
			if a.Rating != b.Rating {
				return a.Rating > b.Rating
			}
			return products[i].Name < products[j].Name
		})
		g := MyGroup{Title: typeOf(id, "").Singular, TypeId: id}
		for i, p := range products {
			e := estimates[p.Id]
			g.Duels += e.Games
			g.Rows = append(g.Rows, MyRow{
				Rank: i + 1, Title: p.BrandName, Sub: p.Name, Path: "/torro/" + p.Id, Won: e.Wins, Of: e.Games,
			})
		}
		groups = append(groups, g)
	}
	sort.Slice(groups, func(i, j int) bool {
		if groups[i].Duels != groups[j].Duels {
			return groups[i].Duels > groups[j].Duels
		}
		return groups[i].Title < groups[j].Title
	})
	return groups
}

// disagreements compares the visitor's favourite of each type with everyone
// else's. It only speaks when both sides have something to say: a favourite
// that has won twice, and a public place that isn't provisional.
func disagreements(s *leagueSnapshot, groups []MyGroup) []string {
	var out []string
	for _, g := range groups {
		if len(out) == maxDisagreements {
			break
		}
		if len(g.Rows) == 0 || g.Rows[0].Won < 2 {
			continue
		}
		top := g.Rows[0]
		pos, ok := s.position(top.Path[len("/torro/"):])
		if !ok || pos.Row.Rank == 1 || pos.Row.LowData() {
			continue
		}
		out = append(out, fmt.Sprintf("Per a tu, el millor %s és %s, %s. Per a la resta, va %s.",
			lowerFirst(g.Title), top.Sub, de(top.Title), ordinal(pos.Row.Rank)))
	}
	return out
}

// UntriedContent is the payload of no_provats.html.
type UntriedContent struct {
	HX   bool
	Rows []UntriedRow
}

// UntriedRow is one torró the visitor has said they haven't tried.
type UntriedRow struct {
	Id    string
	Title string
	Sub   string
	Path  string
}

// untriedRows leaves out what is no longer sold: it can't come up in a duel.
func untriedRows(s *leagueSnapshot, ids []string) []UntriedRow {
	byId := make(map[string]*domain.ProductStanding, len(s.Products))
	for _, p := range s.Products {
		byId[p.Id] = p
	}
	var rows []UntriedRow
	for _, id := range ids {
		if p, ok := byId[id]; ok {
			rows = append(rows, UntriedRow{Id: id, Title: p.BrandName, Sub: p.Name, Path: "/torro/" + id})
		}
	}
	return rows
}

// untried handles GET /no-provats: what the visitor has left out of their
// duels, with a way to bring each one back.
func (h *Handler) untried(w http.ResponseWriter, r *http.Request) {
	content := UntriedContent{HX: isHX(r)}
	if userId := GetUserIDFromContext(r.Context()); userId != "" {
		ids, err := h.tastingRepo.Untried(r.Context(), userId)
		if err != nil {
			logger.Error("[Handler - Untried] Couldn't list. %v", err)
			h.renderErrorPage(w)
			return
		}
		s, err := h.leagueData(r.Context())
		if err != nil {
			logger.Error("[Handler - Untried] Couldn't load the catalogue. %v", err)
			h.renderErrorPage(w)
			return
		}
		content.Rows = untriedRows(s, ids)
	}
	h.renderPersonal(w, "no_provats.html", content)
}

// markTried handles POST /torro/{id}/provat, a plain form: the product goes
// back into the visitor's duels.
func (h *Handler) markTried(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	userId := GetUserIDFromContext(r.Context())
	if userId == "" {
		http.Redirect(w, r, "/no-provats", http.StatusSeeOther)
		return
	}
	if _, err := h.torroRepo.Get(r.Context(), id); err != nil {
		h.notFound(w, r)
		return
	}
	if err := h.tastingRepo.Set(r.Context(), userId, id, true); err != nil {
		logger.Error("[Handler - MarkTried] Couldn't record tasting. %v", err)
		h.renderErrorPage(w)
		return
	}
	http.Redirect(w, r, "/no-provats", http.StatusSeeOther)
}

// renderPersonal renders a page that belongs to one visitor.
func (h *Handler) renderPersonal(w http.ResponseWriter, name string, content any) {
	buf := h.bpool.Get()
	defer h.bpool.Put(buf)
	if err := h.template.ExecuteTemplate(buf, name, content); err != nil {
		logger.Error("[Handler - Personal] Couldn't execute %s. %v", name, err)
		h.renderErrorPage(w)
		return
	}
	w.Header().Set("Cache-Control", "private, no-cache")
	buf.WriteTo(w)
}
