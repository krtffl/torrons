package http

import (
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"unicode/utf8"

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
	// Seller is the brand, with its supermarket for an own-brand:
	// "Hacendado (Mercadona)". People search for the shop as often as for
	// the label.
	Seller string

	Id    string
	Name  string
	Image string

	// Kind names the product's type and TypeId draws it; both are empty for a
	// product without one.
	Kind       string
	KindPlural string
	TypeId     string
	TypeText   string // what this type of torró is
	TypePath   string

	// Standing is the product's row in the league: figure, duels and the
	// latest price. nil when it is discontinued.
	Standing *ProductRow
	// Of is how many torrons its type ranking holds, 0 if it has none.
	Of         int
	Neighbours []ProductRow
	// Similar links to others of its type when it has no neighbours, because
	// its type has no ranking or it is no longer sold.
	Similar   []ProductRow
	PriceSite string // "mercadona.es"
	PriceDate string // "desembre del 2026"
	VoteURL   string

	HasDescription bool
	Description    string

	HasWeight bool
	Weight    string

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

	HasPhoto     bool
	Discontinued bool
	Flavours     []flavour
}

// SearchTitle is the <title>: product, brand and shop, which is what people
// type, then what the page answers.
func (d TorroDetail) SearchTitle() string {
	what := "vots"
	switch {
	case d.Discontinued:
		what = "ja no es ven"
	case d.hasPrice():
		what = "preu i vots"
	}
	title := fmt.Sprintf("%s · %s", d.Name, d.Seller)
	// Search results cut titles at about 60 characters: a long name keeps
	// the room for itself.
	if full := title + ": " + what; d.Discontinued || utf8.RuneCountInString(full) <= 65 {
		title = full
	}
	return strings.ToLower(title)
}

// SearchDesc is the meta description.
func (d TorroDetail) SearchDesc() string {
	var b strings.Builder
	fmt.Fprintf(&b, "%s, %s.", d.Name, d.Seller)
	switch {
	case d.Discontinued && len(d.Similar) > 0:
		b.WriteString(" ja no es ven: mira'n d'altres del mateix tipus.")
	case d.Discontinued:
		b.WriteString(" ja no es ven.")
	case d.TypePath != "":
		b.WriteString(" l'has tastat? vota'l en un duel i mira on queda al rànquing.")
	default:
		b.WriteString(" l'has tastat? vota'l en un duel.")
	}
	if d.hasPrice() {
		fmt.Fprintf(&b, " preu: %s € (%s €/kg).", eur(d.Standing.Price()), eur(d.Standing.EurPerKg()))
	}
	return strings.ToLower(b.String())
}

func (d TorroDetail) hasPrice() bool { return d.Standing != nil && d.Standing.HasPrice() }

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
	if b := s.brand(d.Brand); b != nil {
		d.Seller = brandLabel(b.Name, deref(b.Retailer))
	}
	if t := s.productType(d.TypeId); t != nil {
		d.TypeText = deref(t.Description)
	}
	if pos, ok := s.position(d.Id); ok {
		row := pos.Row
		d.Standing, d.Of, d.Neighbours = &row, pos.Of, pos.neighbours()
	} else if rows := filterProducts(s.Products, func(p *domain.ProductStanding) bool { return p.Id == d.Id }); len(rows) > 0 {
		d.Standing = &rows[0]
	}
	if len(d.Neighbours) == 0 && d.TypeId != "" {
		d.Similar = nextOf(s.ofType(d.TypeId), d.Id, similarTorros)
	}
	if d.Standing == nil {
		return
	}
	if duelClass(d.TypeId) != "" {
		d.VoteURL = duelURL(d.Standing.ProductStanding)
	}
	if src, err := url.Parse(deref(d.Standing.PriceSource)); err == nil {
		d.PriceSite = strings.TrimPrefix(src.Hostname(), "www.")
	}
	if at := d.Standing.PriceDate; at != nil {
		d.PriceDate = catalanMonths[at.Month()] + fmt.Sprintf(" del %d", at.Year())
	}
}

// similarTorros is how many others a page without neighbours links to.
const similarTorros = 4

// nextOf returns the n rows after id, wrapping round, so that the pages of a
// list link to different products and all of it can be reached. An id that isn't
// in the list, such as a product no longer sold, gets the first n.
func nextOf(rows []ProductRow, id string, n int) []ProductRow {
	at := slices.IndexFunc(rows, func(p ProductRow) bool { return p.Id == id })
	var out []ProductRow
	for i := 1; i <= len(rows) && len(out) < n; i++ {
		if p := rows[(at+i)%len(rows)]; p.Id != id {
			out = append(out, p)
		}
	}
	return out
}

// newTorroDetail builds the presentation model for the detail page from the
// domain torró, resolving nullable/optional fields defensively so nothing
// ever renders as a bare pointer or "undefined".
func newTorroDetail(t *domain.Torro) TorroDetail {
	detail := TorroDetail{
		Id:              t.Id,
		Brand:           t.Brand,
		BrandName:       t.BrandName,
		Seller:          t.BrandName,
		Discontinued:    t.Discontinued,
		Flavours:        flavoursOf(t.Name),
		Name:            t.Name,
		Image:           t.Image,
		Allergens:       t.Allergens,
		MainIngredients: t.MainIngredients,
		IsVegan:         t.IsVegan,
		IsGlutenFree:    t.IsGlutenFree,
		IsLactoseFree:   t.IsLactoseFree,
		IsOrganic:       t.IsOrganic,
		HasDietInfo:     t.IsVegan || t.IsGlutenFree || t.IsLactoseFree || t.IsOrganic,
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
	}

	return detail
}
