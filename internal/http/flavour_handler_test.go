package http

import (
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/krtffl/torro/internal/domain"
)

func TestFlavoursOf(t *testing.T) {
	for name, want := range map[string]string{
		"Turrón de Chocolate Estilo Dubái":                  "dubai",
		"Torró Dubai de Xocolata amb Festuc":                "dubai",
		"Turrón de tarta de queso":                          "formatge",
		"Turrón praliné de tiramisú sin gluten":             "tiramisu",
		"Turrón Capuccino":                                  "cafe",
		"Turrón de café sin azúcar":                         "cafe sense-sucre",
		"Torró de crema catalana sense sucre afegit":        "crema-catalana sense-sucre",
		"Turrón de yema sin gluten":                         "",
		"Turrón blando de almendras 0% azúcares añadidos":   "sense-sucre",
		"Turrón de choco crujiente s/ azúcar":               "sense-sucre",
		"Turrón de Coco con Edulcorantes":                   "sense-sucre",
		"Turrón de Jijona Fuente de Proteína -30% azúcares": "",
		"Turrón imperial sin sal":                           "",
	} {
		var got []string
		for _, f := range flavoursOf(name) {
			got = append(got, f.Slug)
		}
		if s := strings.Join(got, " "); s != want {
			t.Errorf("flavoursOf(%q) = %q, want %q", name, s, want)
		}
	}
}

func TestBrandLabel(t *testing.T) {
	for _, c := range [][3]string{
		{"Hacendado", "Mercadona", "Hacendado (Mercadona)"},
		{"Carrefour Sensation", "Carrefour", "Carrefour Sensation"},
		{"Torrons Vicens", "", "Torrons Vicens"},
	} {
		if got := brandLabel(c[0], c[1]); got != c[2] {
			t.Errorf("brandLabel(%q, %q) = %q, want %q", c[0], c[1], got, c[2])
		}
	}
}

func intp(n int) *int { return &n }

func TestFlavourLeadPrices(t *testing.T) {
	shop := "Mercadona"
	f := flavours[0]
	rows := []ProductRow{
		{ProductStanding: &domain.ProductStanding{Id: "a", Name: "A", Brand: "x", BrandName: "Equis", PriceCents: intp(300), PriceWeightGrams: intp(150)}},
		{ProductStanding: &domain.ProductStanding{Id: "b", Name: "B", Brand: "hacendado", BrandName: "Hacendado", Retailer: &shop, PriceCents: intp(200), PriceWeightGrams: intp(200)}},
		{ProductStanding: &domain.ProductStanding{Id: "c", Name: "C", Brand: "x", BrandName: "Equis"}},
	}
	lead := flavourLead(f, rows)
	for _, want := range []string{"3 torrons", "2 marques", "barat per quilo és B, Hacendado (Mercadona) (10,00 €/kg)", "car, A, Equis (20,00 €/kg)"} {
		if !strings.Contains(lead, want) {
			t.Errorf("lead lacks %q: %s", want, lead)
		}
	}
	if lead := flavourLead(f, rows[:1]); strings.Contains(lead, "barat") {
		t.Errorf("one price is no comparison: %s", lead)
	}
}

func TestTorroPlace(t *testing.T) {
	shop := "Mercadona"
	s := &leagueSnapshot{
		Brands: []*domain.Brand{{Id: "hacendado", Name: "Hacendado", Kind: domain.BrandKindOwnBrand, Retailer: &shop}},
		Types:  []*domain.ProductType{{Id: "tou", NameCa: "Torró tou (de Xixona)"}},
	}
	for _, id := range []string{"a", "b", "c", "d", "e", "f"} {
		s.Products = append(s.Products, &domain.ProductStanding{Id: id, Name: id, Brand: "hacendado", BrandName: "Hacendado", Type: "tou", Duels: 25})
	}
	s.Products[4].PriceCents, s.Products[4].PriceWeightGrams = intp(200), intp(200)
	tou := "tou"
	near := func(d TorroDetail) string {
		var ids string
		for _, r := range d.Neighbours {
			ids += r.Id
		}
		return ids
	}

	d := newTorroDetail(&domain.Torro{Id: "e", Name: "Turrón blando", Brand: "hacendado", BrandName: "Hacendado", Type: &tou})
	d.place(s)
	if got := near(d); got != "def" {
		t.Errorf("neighbours = %q, want the places just above and below", got)
	}
	if d.VoteURL != "/classes/arena-tou/vote?torro=e" || d.Standing == nil || d.Standing.Rank != 5 || d.Of != 6 || d.TypePath != "/tipus/tou" {
		t.Errorf("place = %+v", d)
	}
	if got, want := d.SearchTitle(), "turrón blando · hacendado (mercadona): preu i vots"; got != want {
		t.Errorf("SearchTitle = %q, want %q", got, want)
	}
	if desc := d.SearchDesc(); !strings.Contains(desc, "2,00 € (10,00 €/kg)") || !strings.Contains(desc, "l'has tastat?") {
		t.Errorf("SearchDesc = %q", desc)
	}

	// Too few duels: the page marks its place as provisional.
	s.Products[0].Duels = 3
	d = newTorroDetail(&domain.Torro{Id: "a", Type: &tou})
	d.place(s)
	if d.Standing == nil || !d.Standing.LowData() || d.Standing.Duels != 3 {
		t.Errorf("low data not marked: %+v", d)
	}

	// No longer sold: nothing to vote on, but still a way onward.
	d = newTorroDetail(&domain.Torro{Id: "gone", Type: &tou, Discontinued: true})
	d.place(s)
	var similar string
	for _, r := range d.Similar {
		similar += r.Id
	}
	if similar != "abcd" {
		t.Errorf("similar = %q, want the first four of its type", similar)
	}
	if d.VoteURL != "" || d.Standing != nil || d.TypePath != "/tipus/tou" || !strings.Contains(d.SearchDesc(), "ja no es ven: mira'n d'altres del mateix tipus") || !strings.HasSuffix(d.SearchTitle(), "ja no es ven") {
		t.Errorf("discontinued = %+v", d)
	}
}

// A type without a ranking still leads somewhere, to different products from
// each page.
func TestSimilarTorros(t *testing.T) {
	s := &leagueSnapshot{}
	for _, id := range []string{"a", "b", "c", "d", "e", "f"} {
		s.Products = append(s.Products, &domain.ProductStanding{Id: id, Type: domain.ProductTypeSpecialty, Duels: 25})
	}
	kind := string(domain.ProductTypeSpecialty)
	d := newTorroDetail(&domain.Torro{Id: "e", Type: &kind})
	d.place(s)
	var got string
	for _, r := range d.Similar {
		got += r.Id
	}
	if got != "fabc" || len(d.Neighbours) != 0 || strings.Contains(d.SearchDesc(), "rànquing") {
		t.Errorf("similar = %q, want the next four wrapping round and no ranking claim: %s", got, d.SearchDesc())
	}

	d = newTorroDetail(&domain.Torro{Id: "x", Discontinued: true})
	d.place(s)
	if len(d.Similar) != 0 || strings.Contains(d.SearchDesc(), "mateix tipus") {
		t.Errorf("a product without a type promises others: %s", d.SearchDesc())
	}
}

// The season keeps its label until the summer, while people still look for
// what they tasted that Christmas.
func TestSeasonYear(t *testing.T) {
	for _, c := range []struct {
		month  time.Month
		year   int
		season int
	}{
		{time.December, 2026, 2026},
		{time.January, 2027, 2026},
		{time.June, 2027, 2026},
		{time.July, 2027, 2027},
		{time.December, 2027, 2027},
	} {
		if got := seasonYearAt(time.Date(c.year, c.month, 1, 12, 0, 0, 0, madrid)); got != c.season {
			t.Errorf("%s %d: season %d, want %d", c.month, c.year, got, c.season)
		}
	}
}

// Products of different types don't compete, so the page lists them by price
// and gives none a place.
func TestFlavourPageHasNoPlaces(t *testing.T) {
	h := pageHandler(t)
	s, err := h.leagueData(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	for i, p := range s.Products {
		p.Name = "Tiramisú " + p.Id
		p.PriceCents, p.PriceWeightGrams = intp(100*(len(s.Products)-i)), intp(100)
	}
	w := httptest.NewRecorder()
	h.flavourPage(w, asVisitor(httptest.NewRequest("GET", "/sabors/tiramisu", nil), "", map[string]string{"slug": "tiramisu"}))
	body := w.Body.String()
	if w.Code != 200 || strings.Contains(body, "rank-table__place") || !strings.Contains(body, "ItemListUnordered") {
		t.Fatalf("%d, want an unordered list without places", w.Code)
	}
	cheapest, dearest := s.Products[len(s.Products)-1].Id, s.Products[0].Id
	table := body[strings.Index(body, "<tbody"):]
	if a, b := strings.Index(table, "/torro/"+cheapest), strings.Index(table, "/torro/"+dearest); a < 0 || a > b {
		t.Errorf("want %s (cheapest) before %s", cheapest, dearest)
	}

	w = httptest.NewRecorder()
	h.flavourPage(w, asVisitor(httptest.NewRequest("GET", "/sabors/dubai", nil), "", map[string]string{"slug": "dubai"}))
	if w.Code != 404 {
		t.Errorf("a flavour without products = %d, want 404", w.Code)
	}
}
