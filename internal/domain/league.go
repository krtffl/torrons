package domain

import "context"

// ProductStanding is one active product with everything the brand league,
// brand pages and type rankings need: its rating, how many duels it has
// played, and its latest known price.
type ProductStanding struct {
	Id        string
	Name      string
	Image     string
	Brand     string
	BrandName string
	BrandKind BrandKind
	Retailer  *string // own-brand's retailer
	Type      string
	Rating    float64
	Duels     int

	PriceCents       *int
	PriceWeightGrams *int
	PriceRetailer    *string
}

// EurPerKg is the latest observed price normalised to one kilo, or 0 when
// no price is known.
func (p *ProductStanding) EurPerKg() float64 {
	if p.PriceCents == nil || p.PriceWeightGrams == nil || *p.PriceWeightGrams == 0 {
		return 0
	}
	return float64(*p.PriceCents) / 100 / (float64(*p.PriceWeightGrams) / 1000)
}

// HasPrice reports whether a price observation exists.
func (p *ProductStanding) HasPrice() bool { return p.EurPerKg() > 0 }

// Price returns the latest observed shelf price in euros.
func (p *ProductStanding) Price() float64 {
	if p.PriceCents == nil {
		return 0
	}
	return float64(*p.PriceCents) / 100
}

type LeagueRepo interface {
	// ProductStandings returns every active product, best rated first.
	ProductStandings(ctx context.Context) ([]*ProductStanding, error)
}
