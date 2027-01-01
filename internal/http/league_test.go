package http

import (
	"math"
	"testing"

	"github.com/krtffl/torro/internal/domain"
	"github.com/krtffl/torro/internal/rating"
)

func ptr[T any](v T) *T { return &v }

func TestBuildBrandLeague(t *testing.T) {
	brands := []*domain.Brand{
		{Id: "a", Name: "Alfa", Kind: domain.BrandKindMaker},
		{Id: "b", Name: "Beta", Kind: domain.BrandKindOwnBrand},
		{Id: "c", Name: "Gamma", Kind: domain.BrandKindMaker},
	}
	products := []*domain.ProductStanding{
		{Id: "a1", Brand: "a", Type: "tou", Rating: 1600, Duels: 30, PriceCents: ptr(500), PriceWeightGrams: ptr(250)},
		{Id: "a2", Brand: "a", Type: domain.ProductTypeSpecialty, Rating: 2000, Duels: 50},
		{Id: "a3", Brand: "a", Type: "dur", Rating: 1500, Duels: 5, PriceCents: ptr(300), PriceWeightGrams: ptr(250)},
		{Id: "b1", Brand: "b", Type: "tou", Rating: 1540, Duels: 10},
		{Id: "c1", Brand: "c", Type: domain.ProductTypeSpecialty, Rating: 1900, Duels: 40},
	}

	league := buildBrandLeague(products, brands, "")
	if len(league) != 2 {
		t.Fatalf("want 2 ranked brands (Gamma has only specialties), got %d", len(league))
	}
	top := league[0]
	if top.Brand.Id != "a" || top.Rank != 1 {
		t.Fatalf("want Alfa first, got %s rank %d", top.Brand.Id, top.Rank)
	}
	// (1600*10 + 1500*5) / 15: a1's 30 duels weigh as 10.
	if math.Abs(top.Score-23500.0/15) > 1e-9 {
		t.Errorf("specialty must not count and duels must weigh: want score 1566.7, got %v", top.Score)
	}
	if top.Compared != 2 || top.Duels != 35 {
		t.Errorf("want 2 compared / 35 duels, got %d / %d", top.Compared, top.Duels)
	}
	if top.Best.Id != "a1" {
		t.Errorf("want best a1, got %s", top.Best.Id)
	}
	if top.CheapestEurPerKg != 12 {
		t.Errorf("want cheapest 12 €/kg, got %v", top.CheapestEurPerKg)
	}
	if !league[1].LowData() {
		t.Errorf("Beta with 10 duels should be low data")
	}

	own := buildBrandLeague(products, brands, domain.BrandKindOwnBrand)
	if len(own) != 1 || own[0].Brand.Id != "b" || own[0].Rank != 1 {
		t.Fatalf("own-brand league wrong: %+v", own)
	}
}

func TestProductStandingEurPerKg(t *testing.T) {
	p := &domain.ProductStanding{PriceCents: ptr(295), PriceWeightGrams: ptr(250)}
	if got := p.EurPerKg(); got < 11.79 || got > 11.81 {
		t.Errorf("want 11.80 €/kg, got %v", got)
	}
	if (&domain.ProductStanding{}).HasPrice() {
		t.Errorf("no price must report HasPrice false")
	}
}

func TestBrandLeagueCountsOnlyArenaTypes(t *testing.T) {
	brands := []*domain.Brand{{Id: "a", Name: "A", Kind: domain.BrandKindMaker}}
	products := []*domain.ProductStanding{
		{Id: "1", Brand: "a", Type: "tou", Rating: 1500, Duels: 30},
		{Id: "2", Brand: "a", Type: "trufa", Rating: 1900, Duels: 30},
	}
	rows := buildBrandLeague(products, brands, "")
	if len(rows) != 1 || rows[0].Compared != 1 {
		t.Fatalf("want 1 compared product (tou only), got %+v", rows)
	}
}

func TestBrandLeagueWeighsProductsByDuels(t *testing.T) {
	brands := []*domain.Brand{
		{Id: "long", Name: "Long range", Kind: domain.BrandKindMaker},
		{Id: "one", Name: "One product", Kind: domain.BrandKindMaker},
		{Id: "new", Name: "No duels", Kind: domain.BrandKindMaker},
	}
	products := []*domain.ProductStanding{
		{Id: "l1", Brand: "long", Type: "tou", Rating: 1700, RatingSE: 100, Duels: 30},
		{Id: "l2", Brand: "long", Type: "tou", Rating: 1500, RatingSE: 245},
		{Id: "l3", Brand: "long", Type: "dur", Rating: 1500, RatingSE: 245},
		{Id: "l4", Brand: "long", Type: "dur", Rating: 1480, RatingSE: 220, Duels: 1},
		{Id: "o1", Brand: "one", Type: "tou", Rating: 1600, RatingSE: 100, Duels: 30},
		{Id: "n1", Brand: "new", Type: "tou", Rating: 1500, RatingSE: 245},
	}
	rows := buildBrandLeague(products, brands, "")
	if len(rows) != 3 {
		t.Fatalf("want all 3 brands, got %d", len(rows))
	}
	if top := rows[0]; top.Brand.Id != "long" || top.Score != 1680 || top.Compared != 4 || math.Abs(top.Margin-182.44) > 0.01 {
		t.Errorf("products with few duels must barely move the score: got %s %v ±%v, %d compared", top.Brand.Id, top.Score, top.Margin, top.Compared)
	}
	if last := rows[2]; last.Brand.Id != "new" || last.Score != 1500 || last.Best == nil {
		t.Errorf("a brand with no duels scores 1500, got %+v", last)
	}
}

func TestApplyFitReplacesEloAndResorts(t *testing.T) {
	products := []*domain.ProductStanding{
		// ELO says x leads; the full record says y is stronger.
		{Id: "x", Name: "X", Type: "tou", Rating: 1700},
		{Id: "y", Name: "Y", Type: "tou", Rating: 1450},
		{Id: "z", Name: "Z", Type: "tou", Rating: 1500},
	}
	applyFit(products, []rating.Outcome{
		{Winner: "y", Loser: "x", N: 40},
		{Winner: "x", Loser: "y", N: 10},
		{Winner: "x", Loser: "z", N: 30},
		{Winner: "z", Loser: "x", N: 20},
	})
	if products[0].Id != "y" {
		t.Fatalf("want y first after the fit, got %s", products[0].Id)
	}
	for _, p := range products {
		if p.Duels == 0 || p.RatingLow >= p.Rating || p.RatingHigh <= p.Rating {
			t.Errorf("%s: bad fit fields %+v", p.Id, p)
		}
	}
	if products[0].Duels != 50 {
		t.Errorf("want y with 50 duels, got %d", products[0].Duels)
	}
}

func TestBrandMarginAndTies(t *testing.T) {
	brands := []*domain.Brand{
		{Id: "a", Name: "Alfa", Kind: domain.BrandKindMaker},
		{Id: "b", Name: "Beta", Kind: domain.BrandKindMaker},
	}
	products := []*domain.ProductStanding{
		{Id: "a1", Brand: "a", Type: "tou", Rating: 1600, RatingSE: 30, Duels: 100},
		{Id: "a2", Brand: "a", Type: "dur", Rating: 1580, RatingSE: 40, Duels: 100},
		{Id: "b1", Brand: "b", Type: "tou", Rating: 1585, RatingSE: 30, Duels: 100},
	}
	league := buildBrandLeague(products, brands, "")
	// Mean of two estimates with SE 30 and 40: SE 25, margin 49.
	if m := league[0].Margin; m < 48.9 || m > 49.1 {
		t.Errorf("want margin ~49, got %v", m)
	}
	if !brandsTooClose(league[0], league[1]) {
		t.Errorf("1590±49 vs 1585±59 should be a tie")
	}
	league[1].Score = 1300
	if brandsTooClose(league[0], league[1]) {
		t.Errorf("1590 vs 1300 should not be a tie")
	}
}
