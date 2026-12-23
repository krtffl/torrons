package http

import (
	"fmt"
	"net/http"
	"net/url"
	"strings"

	"github.com/go-chi/chi/v5"

	"github.com/krtffl/torro/internal/domain"
	"github.com/krtffl/torro/internal/logger"
)

// TorroDetail is the presentation model for the product detail page.
// Extended product fields were added to the "Torrons" table in migration
// 000011 and are still being backfilled, so every nullable/optional domain
// field is resolved here into a plain field plus a "Has*" flag - the
// template never has to deal with nil pointers or empty slices directly.
type TorroDetail struct {
	Brand     string
	BrandName string

	Id     string
	Name   string
	Image  string
	Class  string
	Rating float64

	// Kind names the product's type and TypeId draws it; both are empty for a
	// product without one.
	Kind       string
	KindPlural string
	TypeId     string
	TypeText   string // what this type of torró is
	TypePath   string

	// Standing is the product's row in the league: rating, duels and the
	// latest price. nil when it is discontinued.
	Standing *ProductRow
	// Of is how many torrons its type ranking holds, 0 if it has none.
	Of         int
	Neighbours []ProductRow
	PriceSite  string // "mercadona.es"
	PriceDate  string // "desembre del 2026"
	VoteURL    string

	HasDescription bool
	Description    string

	HasWeight bool
	Weight    string

	HasPrice bool
	Price    float64

	HasProductUrl bool
	ProductUrl    string

	Allergens       []string
	MainIngredients []string

	IsVegan       bool
	IsGlutenFree  bool
	IsLactoseFree bool
	IsOrganic     bool
	HasDietInfo   bool

	HasIntensity   bool
	IntensityLevel int
	IntensityDots  []bool // len 5, true = filled dot

	HasPhoto bool
}

// TorroDetailContent holds data for the product detail page template.
type TorroDetailContent struct {
	HX    bool
	Torro TorroDetail
}

// torroDetail renders the product detail page for a single torró.
func (h *Handler) torroDetail(w http.ResponseWriter, r *http.Request) {
	logger.Info("[Handler - TorroDetail] Incoming request")

	id := chi.URLParam(r, "id")

	t, err := h.torroRepo.Get(r.Context(), id)
	if err != nil {
		if strings.Contains(err.Error(), string(domain.NotFoundError)) {
			logger.Warn("[Handler - TorroDetail] Torró not found: %s", id)
			h.notFound(w, r)
			return
		}
		logger.Error("[Handler - TorroDetail] Couldn't get torro %s. %v", id, err)
		http.Error(w, "Internal Server Error", http.StatusInternalServerError)
		return
	}

	detail := newTorroDetail(t)
	if s, err := h.leagueData(r.Context()); err != nil {
		// The product's own facts still make a page without its place.
		logger.Warn("[Handler - TorroDetail] Couldn't load standings. %v", err)
	} else {
		detail.place(s)
	}

	buf := h.bpool.Get()
	defer h.bpool.Put(buf)

	if err := h.template.ExecuteTemplate(buf, "torro.html", TorroDetailContent{
		HX:    isHX(r),
		Torro: detail,
	}); err != nil {
		logger.Error("[Handler - TorroDetail] Couldn't execute template. %v", err)
		http.Error(w, "Internal Server Error", http.StatusInternalServerError)
		return
	}

	buf.WriteTo(w)
}

// place fills in what the league knows about the product.
func (d *TorroDetail) place(s *leagueSnapshot) {
	if t := s.productType(d.TypeId); t != nil {
		d.TypeText = deref(t.Description)
	}
	if pos, ok := s.position(d.Id); ok {
		row := pos.Row
		d.Standing, d.Of, d.Neighbours = &row, pos.Of, pos.neighbours()
	} else if rows := filterProducts(s.Products, func(p *domain.ProductStanding) bool { return p.Id == d.Id }); len(rows) > 0 {
		d.Standing = &rows[0]
	} else {
		return
	}
	if class := duelClass(d.TypeId); class != "" {
		d.VoteURL = "/classes/" + class + "/vote?torro=" + url.QueryEscape(d.Id)
	}
	if src, err := url.Parse(deref(d.Standing.PriceSource)); err == nil {
		d.PriceSite = strings.TrimPrefix(src.Hostname(), "www.")
	}
	if at := d.Standing.PriceDate; at != nil {
		d.PriceDate = catalanMonths[at.Month()] + fmt.Sprintf(" del %d", at.Year())
	}
}

// newTorroDetail builds the presentation model for the detail page from the
// domain torró, resolving nullable/optional fields defensively so nothing
// ever renders as a bare pointer or "undefined".
func newTorroDetail(t *domain.Torro) TorroDetail {
	detail := TorroDetail{
		Id:              t.Id,
		Brand:           t.Brand,
		BrandName:       t.BrandName,
		Name:            t.Name,
		Image:           t.Image,
		Class:           t.Class,
		Rating:          t.Rating,
		Allergens:       t.Allergens,
		MainIngredients: t.MainIngredients,
		IsVegan:         t.IsVegan,
		IsGlutenFree:    t.IsGlutenFree,
		IsLactoseFree:   t.IsLactoseFree,
		IsOrganic:       t.IsOrganic,
		HasDietInfo:     t.IsVegan || t.IsGlutenFree || t.IsLactoseFree || t.IsOrganic,
		IntensityDots:   make([]bool, 5),
		HasPhoto:        !strings.HasSuffix(t.Image, ".svg"),
	}

	if id := deref(t.Type); id != "" {
		kind := typeOf(id, "")
		detail.TypeId, detail.Kind, detail.KindPlural = id, kind.Singular, kind.Plural
		if isArenaType(id) {
			detail.TypePath = "/tipus/" + id
		}
	}

	if t.Description != nil && *t.Description != "" {
		detail.HasDescription = true
		detail.Description = *t.Description
	}

	if w := weightLabel(t); w != "" {
		detail.HasWeight = true
		detail.Weight = w
	}

	if t.Price != nil {
		detail.HasPrice = true
		detail.Price = *t.Price
	}

	if t.ProductUrl != nil && *t.ProductUrl != "" {
		detail.HasProductUrl = true
		detail.ProductUrl = *t.ProductUrl
	}

	if t.IntensityLevel != nil && *t.IntensityLevel > 0 {
		level := *t.IntensityLevel
		if level > 5 {
			level = 5
		}
		detail.HasIntensity = true
		detail.IntensityLevel = level
		for i := 0; i < level; i++ {
			detail.IntensityDots[i] = true
		}
	}

	return detail
}
