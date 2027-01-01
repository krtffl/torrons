package domain

import (
	"context"
	"time"

	"github.com/krtffl/torro/internal/rating"
)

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
	// Rating is the published strength: the Bradley-Terry fit once the
	// league is loaded, ELO straight from the database before that.
	Rating float64
	// RatingLow and RatingHigh bound the 95% interval around Rating.
	RatingLow  float64
	RatingHigh float64
	RatingSE   float64
	Duels      int
	// TypeMean is the average Rating of the product's type: the opponent
	// WinsInTen measures it against.
	TypeMean float64

	PriceCents       *int
	PriceWeightGrams *int
	PriceRetailer    *string
	// PriceDate and PriceSource say when and where the price was seen.
	PriceDate   *time.Time
	PriceSource *string
}

// WinsInTen is how many of ten duels the product would win against an
// average torró of its own type. It is the same rating read as a
// probability, so it never changes the order.
func (p *ProductStanding) WinsInTen() float64 {
	return rating.WinsInTen(p.Rating, p.TypeMean)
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

// Margin is the half-width of the 95% interval, for "± N" labels.
func (p *ProductStanding) Margin() float64 { return (p.RatingHigh - p.RatingLow) / 2 }

type LeagueRepo interface {
	// ProductStandings returns every active product, best rated first.
	ProductStandings(ctx context.Context) ([]*ProductStanding, error)
	// Outcomes aggregates results before until (nil = all) into
	// winner/loser counts for the Bradley-Terry fit.
	Outcomes(ctx context.Context, until *time.Time) ([]rating.Outcome, error)
	// UserOutcomes is Outcomes for one voter's own duels.
	UserOutcomes(ctx context.Context, userId string) ([]rating.Outcome, error)
	// EditionSnapshot returns a closed edition's saved standings, nil when
	// none are saved yet.
	EditionSnapshot(ctx context.Context, year int) ([]byte, error)
	// SaveEditionSnapshot saves a closed edition's standings. The first
	// save wins; later ones change nothing.
	SaveEditionSnapshot(ctx context.Context, year int, data []byte) error
}
