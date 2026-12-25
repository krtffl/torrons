package http

import (
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/krtffl/torro/internal/domain"
	"github.com/krtffl/torro/internal/logger"
)

// flavour is one taste people look for across brands and product types
// ("torró de tiramisú"). Product types don't cover these: nearly all of them
// sit together under "especialitat". Members are found by name, in Catalan
// and Spanish, so new products join without a code change. Keep slugs stable
// once indexed.
type flavour struct {
	Slug   string
	Name   string // follows "Torrons "
	NameEs string // follows "turrón ", what Spanish searches say
	match  *regexp.Regexp
	Note   string // what the page has to make clear, if anything
}

// Only flavours with at least five products from three brands: fewer would
// be a page with nothing to compare.
var flavours = []flavour{
	{Slug: "dubai", Name: "estil Dubai", NameEs: "Dubái", match: regexp.MustCompile(`(?i)dub[aá]i|kataifi`)},
	{Slug: "tiramisu", Name: "de tiramisú", NameEs: "de tiramisú", match: regexp.MustCompile(`(?i)tiramis[uú]`)},
	{Slug: "formatge", Name: "de formatge", NameEs: "de queso o cheesecake", match: regexp.MustCompile(`(?i)cheesecake|formatge|queso`)},
	{Slug: "cafe", Name: "de cafè", NameEs: "de café", match: regexp.MustCompile(`(?i)caf[eèé]|cap+uc+ino`)},
	{Slug: "taronja", Name: "de taronja", NameEs: "de naranja", match: regexp.MustCompile(`(?i)taronja|naranja`)},
	{Slug: "crema-catalana", Name: "de crema catalana", NameEs: "de crema catalana", match: regexp.MustCompile(`(?i)crema catalana`)},
	{
		Slug: "sense-sucre", Name: "sense sucre o sense sucres afegits", NameEs: "sin azúcar",
		// "-30% azúcares" is not sugar-free: the 0 must stand alone.
		match: regexp.MustCompile(`(?i)sense sucre|sin az[uú]car|s/ ?az[uú]car|(?:^|[^0-9])0 ?% (?:de )?(?:az[uú]car|sucre)|edulcorant`),
		Note:  "Hi surten els torrons que al nom diuen «sense sucre», «sense sucres afegits» o «amb edulcorants». No vol dir que no portin gens de sucre: mira sempre l'etiqueta.",
	},
}

func (f flavour) Path() string { return "/sabors/" + f.Slug }

// flavoursOf lists the flavours a product name belongs to.
func flavoursOf(name string) []flavour {
	var out []flavour
	for _, f := range flavours {
		if f.match.MatchString(name) {
			out = append(out, f)
		}
	}
	return out
}

// flavourPage handles GET /sabors/{slug}: one flavour across every brand.
func (h *Handler) flavourPage(w http.ResponseWriter, r *http.Request) {
	var f *flavour
	for i := range flavours {
		if flavours[i].Slug == chi.URLParam(r, "slug") {
			f = &flavours[i]
		}
	}
	if f == nil {
		h.notFound(w, r)
		return
	}
	s, err := h.leagueData(r.Context())
	if err != nil {
		logger.Error("[Handler - FlavourPage] Couldn't load league. %v", err)
		h.renderErrorPage(w)
		return
	}
	products := filterProducts(s.Products, func(p *domain.ProductStanding) bool { return f.match.MatchString(p.Name) })
	if len(products) == 0 {
		h.notFound(w, r)
		return
	}

	// Cheapest per kilo first: scores of different types don't compare, so
	// this list is not a ranking. Unknown prices go last.
	sort.SliceStable(products, func(i, j int) bool {
		a, b := products[i].EurPerKg(), products[j].EurPerKg()
		return a > 0 && (b == 0 || a < b)
	})

	for i := range products {
		products[i].Rank = i + 1
	}

	// A different product each day, so the votes spread over the list.
	voteURL := duelURL(products[time.Now().YearDay()%len(products)].ProductStanding)
	h.renderLeague(w, r, LeagueContent{
		Kind:      "flavour",
		VoteURL:   voteURL,
		Share:     ShareBar{Text: fmt.Sprintf("Torrons %s: totes les marques, cara a cara", f.Name)},
		Path:      f.Path(),
		Eyebrow:   "Per sabor",
		Title:     fmt.Sprintf("Torrons %s: totes les marques", f.Name),
		PageTitle: fmt.Sprintf("Torrons %s %d: marques i preus", f.Name, seasonYear()),
		MetaDesc: fmt.Sprintf("Has tastat un torró %s (turrón %s)? %d torrons de %d marques, amb el preu per quilo. Vota el que has provat.",
			f.Name, f.NameEs, len(products), countBrands(products)),
		Note:     f.Note,
		Lead:     flavourLead(*f, products),
		Products: products,
		Table:    unrankedTable(products),
		Types:    h.typeLinks(s),
	}, s)
}

// flavourLead answers what there is and what it costs. It names no winner:
// a flavour mixes product types, which don't meet in duels.
func flavourLead(f flavour, products []ProductRow) string {
	lead := fmt.Sprintf("Hi ha %d torrons %s de %d marques.", len(products), f.Name, countBrands(products))
	var low, high *domain.ProductStanding
	for _, p := range products {
		if !p.HasPrice() {
			continue
		}
		if low == nil || p.EurPerKg() < low.EurPerKg() {
			low = p.ProductStanding
		}
		if high == nil || p.EurPerKg() > high.EurPerKg() {
			high = p.ProductStanding
		}
	}
	if low != nil && low.Id != high.Id {
		lead += fmt.Sprintf(" Dels que en sabem el preu, el més barat per quilo és %s, %s (%s €/kg), i el més car, %s, %s (%s €/kg).",
			low.Name, brandLabel(low.BrandName, deref(low.Retailer)), eur(low.EurPerKg()),
			high.Name, brandLabel(high.BrandName, deref(high.Retailer)), eur(high.EurPerKg()))
	}
	return lead
}

// brandLabel names a brand with its supermarket when the name doesn't
// already say it: "Hacendado (Mercadona)", but just "Carrefour Sensation".
func brandLabel(brand, retailer string) string {
	if retailer == "" || strings.Contains(strings.ToLower(brand), strings.ToLower(retailer)) {
		return brand
	}
	return fmt.Sprintf("%s (%s)", brand, retailer)
}

// duelURL is a duel that includes p, or any duel if it has no type.
func duelURL(p *domain.ProductStanding) string {
	class := duelClass(p.Type)
	if class == "" {
		return "/vota"
	}
	return "/classes/" + class + "/vote?torro=" + url.QueryEscape(p.Id)
}
