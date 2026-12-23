package game

import (
	"cmp"
	"math"
	"slices"

	"github.com/krtffl/torro/internal/domain"
	"github.com/krtffl/torro/internal/rating"
)

const (
	// lowDataComparisons is the count under which a standing is tagged "poques
	// dades".
	lowDataComparisons = 20
	// fameGap is how many places apart a brand's two tables must put it to be
	// worth pointing out.
	fameGap = 5
	// minRange is how many torrons a brand needs for a mode of its own.
	minRange = 3
	// sameRating is the difference below which two ratings are one place: the
	// fit is only solved to about this precision.
	sameRating = 0.01
)

// racePoints are the points per place in a flavour race.
var racePoints = []int{25, 18, 15, 12, 10, 8, 6, 4, 2, 1}

// Score is a rating with how sure it is.
type Score struct {
	// Position is the place in the table it is listed in; equal ratings share
	// one. 0 means no comparisons yet, so no place.
	Position int     `json:"position"`
	Rating   float64 `json:"rating"`
	// Margin is the half-width of the 95% band around Rating.
	Margin      float64 `json:"margin"`
	Comparisons int     `json:"comparisons"`
	LowData     bool    `json:"low_data"`
	// Tied marks a technical tie with the row above: the difference is within
	// the margin of error.
	Tied bool `json:"tied"`

	se float64
}

func newScore(e rating.Estimate) Score {
	return Score{
		Rating:      e.Rating,
		Margin:      (e.High - e.Low) / 2,
		Comparisons: e.Games,
		LowData:     e.Games < lowDataComparisons,
		se:          e.SE,
	}
}

// TorroStanding is one torró in the torró championship or a slice of it.
type TorroStanding struct {
	Score
	*domain.GameTorro
}

// BrandStanding is one brand by direct votes ("preferides").
type BrandStanding struct {
	Score
	Brand *domain.Brand `json:"brand"`
	// RacePosition is the brand's place by race points, 0 if it has none.
	RacePosition int `json:"race_position"`
	// FameGap marks brands whose two places are far apart: better liked than
	// their torrons do, or the other way round.
	FameGap bool `json:"fame_gap"`
}

// RaceEntry is one brand's result in a flavour race: its best torró.
type RaceEntry struct {
	Score
	Points int               `json:"points"`
	Torro  *domain.GameTorro `json:"torro"`
}

// Race is one flavour's table by brand.
type Race struct {
	Flavour *domain.ProductType `json:"flavour"`
	Entries []RaceEntry         `json:"entries"`
	// Provisional is true until the leader has enough comparisons.
	Provisional bool `json:"provisional"`
}

// RaceResult is a race as it counts for one brand.
type RaceResult struct {
	Flavour  string `json:"flavour"`
	Position int    `json:"position"`
	Points   int    `json:"points"`
	Torro    string `json:"torro"`
}

// BrandPoints is one brand by race points ("als sabors").
type BrandPoints struct {
	Position int           `json:"position"`
	Brand    *domain.Brand `json:"brand"`
	Points   int           `json:"points"`
	Races    []RaceResult  `json:"races"`
	// Comparisons adds up those of the scoring torrons.
	Comparisons int  `json:"comparisons"`
	LowData     bool `json:"low_data"`
}

// rank orders rows best first, unplaced ones last, and numbers them.
func rank[T any](rows []T, score func(*T) *Score, name func(*T) string) {
	slices.SortStableFunc(rows, func(a, b T) int {
		sa, sb := score(&a), score(&b)
		return cmp.Or(
			compareBool(sb.Comparisons > 0, sa.Comparisons > 0),
			cmp.Compare(sb.Rating, sa.Rating),
			cmp.Compare(name(&a), name(&b)),
		)
	})
	for i := range rows {
		s := score(&rows[i])
		s.Position, s.Tied = 0, false
		if s.Comparisons == 0 {
			continue
		}
		s.Position = i + 1
		if i == 0 {
			continue
		}
		above := score(&rows[i-1])
		if math.Abs(above.Rating-s.Rating) < sameRating {
			s.Position = above.Position
		}
		s.Tied = rating.TooCloseToCall(
			rating.Estimate{Rating: above.Rating, SE: above.se},
			rating.Estimate{Rating: s.Rating, SE: s.se})
	}
}

func compareBool(a, b bool) int {
	switch {
	case a == b:
		return 0
	case a:
		return 1
	default:
		return -1
	}
}

func rankTorrons(rows []TorroStanding) {
	rank(rows, func(t *TorroStanding) *Score { return &t.Score }, func(t *TorroStanding) string { return t.Name + t.Id })
}

// races builds the table of every flavour made by two brands or more. A brand
// runs with its best rated torró that has been compared at least once; an
// unvoted one sits at the average, which would beat torrons that have lost.
// Creative flavours have no like-for-like rivals, so they are not a race.
func races(torrons []TorroStanding, flavours []*domain.ProductType) []Race {
	var out []Race
	for _, f := range flavours {
		if f.Id == domain.ProductTypeSpecialty {
			continue
		}
		brands := map[string]bool{}
		entered := map[string]bool{}
		entries := []RaceEntry{}
		for _, t := range torrons { // best first
			if t.Flavour != f.Id {
				continue
			}
			brands[t.Brand] = true
			if t.Comparisons > 0 && !entered[t.Brand] {
				entered[t.Brand] = true
				entries = append(entries, RaceEntry{Score: t.Score, Torro: t.GameTorro})
			}
		}
		if len(brands) < 2 {
			continue
		}
		rank(entries, func(e *RaceEntry) *Score { return &e.Score }, func(e *RaceEntry) string { return e.Torro.BrandName })
		for i := range entries {
			if p := entries[i].Position; p <= len(racePoints) {
				entries[i].Points = racePoints[p-1]
			}
		}
		out = append(out, Race{
			Flavour:     f,
			Entries:     entries,
			Provisional: len(entries) == 0 || entries[0].LowData,
		})
	}
	return out
}

// racePointsTable adds up every race per brand. Brands with no result in any
// race are left out.
func racePointsTable(races []Race, brands []*domain.Brand) []BrandPoints {
	byBrand := map[string]*BrandPoints{}
	for _, r := range races {
		for _, e := range r.Entries {
			b := byBrand[e.Torro.Brand]
			if b == nil {
				b = &BrandPoints{}
				byBrand[e.Torro.Brand] = b
			}
			b.Points += e.Points
			b.Comparisons += e.Comparisons
			b.Races = append(b.Races, RaceResult{Flavour: r.Flavour.Id, Position: e.Position, Points: e.Points, Torro: e.Torro.Id})
		}
	}
	var out []BrandPoints
	for _, b := range brands {
		if row := byBrand[b.Id]; row != nil {
			row.Brand = b
			row.LowData = row.Comparisons < lowDataComparisons
			out = append(out, *row)
		}
	}
	rankPoints(out)
	return out
}

func rankPoints(rows []BrandPoints) {
	slices.SortStableFunc(rows, func(a, b BrandPoints) int {
		return cmp.Or(cmp.Compare(b.Points, a.Points), cmp.Compare(a.Brand.Name, b.Brand.Name))
	})
	for i := range rows {
		rows[i].Position = i + 1
		if i > 0 && rows[i].Points == rows[i-1].Points {
			rows[i].Position = rows[i-1].Position
		}
	}
}

func rankBrands(rows []BrandStanding) {
	rank(rows, func(b *BrandStanding) *Score { return &b.Score }, func(b *BrandStanding) string { return b.Brand.Name })
}

// markFameGaps compares each brand's place in both tables.
func markFameGaps(brands []BrandStanding, points []BrandPoints) {
	place := map[string]int{}
	for _, p := range points {
		place[p.Brand.Id] = p.Position
	}
	for i := range brands {
		b := &brands[i]
		b.RacePosition = place[b.Brand.Id]
		gap := b.Position - b.RacePosition
		b.FameGap = b.Position > 0 && b.RacePosition > 0 && (gap >= fameGap || gap <= -fameGap)
	}
}
