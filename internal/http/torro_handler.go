package http

import (
	"fmt"
	"net/http"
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

	Id     string
	Name   string
	Image  string
	Class  string
	Rating float64

	HasRank bool
	Rank    int

	HasDescription bool
	Description    string

	HasWeight bool
	Weight    string

	// Price is the latest shelf price seen, at PriceAt when known.
	HasPrice bool
	Price    float64
	EurPerKg float64
	PriceAt  string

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

	// TypeId, TypeName ("torró tou") and TypePath are empty for a product
	// without a like-for-like type.
	TypeId   string
	TypeName string
	TypePath string

	// Seller is the brand, with its supermarket for an own-brand:
	// "Hacendado (Mercadona)". People search for the shop as often as for
	// the label.
	Seller string
	// Duels is how many duels the published rating rests on; LowData hides
	// the rank and score until there are enough to mean something.
	Duels   int
	LowData bool
	// VoteURL is a duel that includes this product, "" when it has none.
	VoteURL      string
	Discontinued bool
	Flavours     []flavour

	RelatedTorros []RelatedTorro
}

// SearchTitle is the <title>: product, brand and shop, which is what people
// type, then what the page answers.
func (d TorroDetail) SearchTitle() string {
	what := "vots"
	switch {
	case d.Discontinued:
		what = "ja no es ven"
	case d.HasPrice:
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
	if d.Discontinued {
		b.WriteString(" ja no es ven: mira quins torrons s'hi assemblen.")
	} else {
		b.WriteString(" l'has tastat? vota'l en un duel i mira on queda al rànquing.")
	}
	if d.HasPrice {
		fmt.Fprintf(&b, " preu: %s € (%s €/kg).", eur(d.Price), eur(d.EurPerKg))
	}
	return strings.ToLower(b.String())
}

// RelatedTorro is a minimal cross-link entry for other torrons of the same
// type, shown on the product detail page so it's not an internal-link
// dead-end.
type RelatedTorro struct {
	Id        string
	Name      string
	BrandName string
	Image     string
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
			http.Error(w, "Torró no trobat", http.StatusNotFound)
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

// relatedTorros is how many other products a page links to.
const relatedTorros = 4

// place fills in what the league knows about the product: brand and shop,
// price, position among its type, and its neighbours there.
func (d *TorroDetail) place(s *leagueSnapshot) {
	if b := s.brand(d.Brand); b != nil {
		d.Seller = brandLabel(b.Name, deref(b.Retailer))
	}
	if t := s.productType(d.TypeId); t != nil {
		d.TypeName = lowerFirst(shortName(t.NameCa))
		if isArenaType(t.Id) {
			d.TypePath = "/tipus/" + t.Id
		}
	}
	sameType := filterProducts(s.Products, func(p *domain.ProductStanding) bool { return p.Type == d.TypeId })
	at := -1
	for i, p := range sameType {
		if p.Id == d.Id {
			at = i
		}
	}
	// The products right after this one, wrapping round: every page links
	// to different ones, so crawlers and visitors reach the whole list, not
	// the same leaders each time. A product no longer sold starts at the top.
	for i := 1; i <= len(sameType) && len(d.RelatedTorros) < relatedTorros; i++ {
		p := sameType[(at+i)%len(sameType)]
		if p.Id == d.Id {
			continue
		}
		d.RelatedTorros = append(d.RelatedTorros, RelatedTorro{Id: p.Id, Name: p.Name, BrandName: p.BrandName, Image: p.Image})
	}
	if at < 0 {
		return
	}
	own := sameType[at]
	d.Rating, d.Duels, d.LowData = own.Rating, own.Duels, own.LowData()
	if d.TypePath != "" && !d.LowData {
		d.HasRank, d.Rank = true, own.Rank
	}
	if own.HasPrice() {
		d.HasPrice, d.Price, d.EurPerKg, d.PriceAt = true, own.Price(), own.EurPerKg(), deref(own.PriceRetailer)
	}
	d.VoteURL = duelURL(own.ProductStanding)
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
		TypeId:          deref(t.Type),
		Seller:          t.BrandName,
		Discontinued:    t.Discontinued,
		Flavours:        flavoursOf(t.Name),
	}

	if t.Description != nil && *t.Description != "" {
		detail.HasDescription = true
		detail.Description = *t.Description
	}

	if t.Weight != nil && *t.Weight != "" {
		detail.HasWeight = true
		detail.Weight = *t.Weight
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
