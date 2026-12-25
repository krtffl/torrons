package http

import (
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
	related := func(d TorroDetail) string {
		var ids string
		for _, r := range d.RelatedTorros {
			ids += r.Id
		}
		return ids
	}

	d := newTorroDetail(&domain.Torro{Id: "e", Name: "Turrón blando", Brand: "hacendado", BrandName: "Hacendado", Type: &tou})
	d.place(s)
	if got := related(d); got != "fabc" {
		t.Errorf("related = %q, want the next four, wrapping round", got)
	}
	if d.VoteURL != "/classes/arena-tou/vote?torro=e" || !d.HasRank || d.Rank != 5 || d.TypePath != "/tipus/tou" {
		t.Errorf("place = %+v", d)
	}
	if got, want := d.SearchTitle(), "turrón blando · hacendado (mercadona): preu i vots"; got != want {
		t.Errorf("SearchTitle = %q, want %q", got, want)
	}
	if desc := d.SearchDesc(); !strings.Contains(desc, "2,00 € (10,00 €/kg)") || !strings.Contains(desc, "l'has tastat?") {
		t.Errorf("SearchDesc = %q", desc)
	}

	// Too few duels: no rank to show off.
	s.Products[0].Duels = 3
	d = newTorroDetail(&domain.Torro{Id: "a", Type: &tou})
	d.place(s)
	if d.HasRank || !d.LowData || d.Duels != 3 {
		t.Errorf("low data shown as a rank: %+v", d)
	}

	// No longer sold: nothing to vote on, but still a way onward.
	d = newTorroDetail(&domain.Torro{Id: "gone", Type: &tou, Discontinued: true})
	d.place(s)
	if d.VoteURL != "" || related(d) != "abcd" || !strings.Contains(d.SearchDesc(), "ja no es ven") || !strings.HasSuffix(d.SearchTitle(), "ja no es ven") {
		t.Errorf("discontinued = %+v", d)
	}
}

func TestSeasonAndClosedEdition(t *testing.T) {
	at := func(y int, m time.Month, d int) time.Time { return time.Date(y, m, d, 12, 0, 0, 0, madrid) }
	for _, c := range []struct {
		now    time.Time
		season int
		closed bool
	}{
		{at(2026, time.December, 25), 2026, false},
		{at(2027, time.January, 6), 2026, false},
		{at(2027, time.January, 7), 2026, true},
		{at(2027, time.February, 20), 2026, true},
		{at(2027, time.June, 30), 2026, true},
		{at(2027, time.July, 1), 2027, true},
		{at(2027, time.October, 31), 2027, true},
		{at(2027, time.November, 1), 2027, false},
		{at(2027, time.December, 1), 2027, false},
	} {
		if got := seasonYearAt(c.now); got != c.season {
			t.Errorf("%s: season %d, want %d", c.now.Format(time.DateOnly), got, c.season)
		}
		if got := closedEditionAt(c.now) != nil; got != c.closed {
			t.Errorf("%s: closed %v, want %v", c.now.Format(time.DateOnly), got, c.closed)
		}
	}
}
