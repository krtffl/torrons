package http

import (
	"testing"

	"github.com/krtffl/torro/internal/domain"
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
	if top.Score != 1550 {
		t.Errorf("specialty must not count: want score 1550, got %v", top.Score)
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
