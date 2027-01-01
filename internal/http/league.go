package http

import (
	"context"
	"math"
	"sort"
	"sync"
	"time"

	"github.com/krtffl/torro/internal/domain"
	"github.com/krtffl/torro/internal/rating"
)

// lowDataDuels is the duel count under which a standing is shown with a
// "poques dades" caveat: below it a rating mostly reflects the 1500 start.
const lowDataDuels = 20

// BrandRow is one brand in the league table.
type BrandRow struct {
	Rank  int
	Brand *domain.Brand
	Score float64 // mean rating of the brand's comparable products
	// Margin is the half-width of the score's 95% interval.
	Margin   float64
	Compared int // products in like-for-like types (the score's basis)
	Duels    int
	Best     *domain.ProductStanding
	// CheapestEurPerKg is the lowest known €/kg among comparable products.
	CheapestEurPerKg float64
}

// LowData reports whether the brand's score rests on too few duels.
func (b BrandRow) LowData() bool { return b.Duels < lowDataDuels }

// WinsInTen reads the brand's score as duels won out of ten against an
// average torró.
func (b BrandRow) WinsInTen() float64 { return rating.WinsInTen(b.Score, rating.Average) }

// ProductRow is one product in a type ranking or a brand's product list.
type ProductRow struct {
	Rank int
	*domain.ProductStanding
}

// LowData reports whether the product's rating rests on too few duels.
func (p ProductRow) LowData() bool { return p.Duels < lowDataDuels }

// buildBrandLeague ranks brands by the mean rating of their products in
// like-for-like types. Creative one-offs ("especialitat") are left out of the
// score so a brand isn't rewarded or punished for flavours nobody else makes.
// kind filters the league ("" = every brand). Brands with no comparable
// product are left out.
func buildBrandLeague(products []*domain.ProductStanding, brands []*domain.Brand, kind domain.BrandKind) []BrandRow {
	byId := make(map[string]*BrandRow, len(brands))
	var rows []*BrandRow
	for _, b := range brands {
		if kind != "" && b.Kind != kind {
			continue
		}
		row := &BrandRow{Brand: b}
		byId[b.Id] = row
		rows = append(rows, row)
	}

	best := bestByBrand(products)
	sums := map[string]float64{}
	vars := map[string]float64{}
	for _, p := range products {
		row, ok := byId[p.Brand]
		// Like-for-like only: a type counts toward a brand's score only if
		// it has a cross-brand arena, so every counted product has met rivals.
		if !ok || !isArenaType(p.Type) {
			continue
		}
		row.Compared++
		row.Duels += p.Duels
		sums[p.Brand] += p.Rating
		vars[p.Brand] += p.RatingSE * p.RatingSE
		if e := p.EurPerKg(); e > 0 && (row.CheapestEurPerKg == 0 || e < row.CheapestEurPerKg) {
			row.CheapestEurPerKg = e
		}
	}

	out := make([]BrandRow, 0, len(rows))
	for _, r := range rows {
		if r.Compared == 0 {
			continue
		}
		r.Best = best[r.Brand.Id]
		r.Score = sums[r.Brand.Id] / float64(r.Compared)
		// Standard error of a mean of independent estimates.
		r.Margin = 1.96 * math.Sqrt(vars[r.Brand.Id]) / float64(r.Compared)
		out = append(out, *r)
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Score != out[j].Score {
			return out[i].Score > out[j].Score
		}
		return out[i].Brand.Name < out[j].Brand.Name
	})
	for i := range out {
		out[i].Rank = i + 1
	}
	return out
}

// bestByBrand finds each brand's best product: the first of the brand's own
// page, which lists every type.
func bestByBrand(products []*domain.ProductStanding) map[string]*domain.ProductStanding {
	best := map[string]*domain.ProductStanding{}
	for _, p := range products {
		if b := best[p.Brand]; b == nil || p.WinsInTen() > b.WinsInTen() {
			best[p.Brand] = p
		}
	}
	return best
}

// filterProducts returns the products matching keep, ranked in their
// existing (rating) order.
func filterProducts(products []*domain.ProductStanding, keep func(*domain.ProductStanding) bool) []ProductRow {
	var out []ProductRow
	for _, p := range products {
		if keep(p) {
			out = append(out, ProductRow{Rank: len(out) + 1, ProductStanding: p})
		}
	}
	return out
}

// leagueSnapshot is everything the brand pages render from, cached briefly:
// ProductStandings scans Results, and these pages are public and crawlable.
type leagueSnapshot struct {
	Products []*domain.ProductStanding
	Brands   []*domain.Brand
	Types    []*domain.ProductType
	At       time.Time
	// Duels is the number of results the fit used.
	Duels int
	// Tables is set on a closed edition only: its brand tables as they
	// were, saved so that later changes to brand scoring don't move them.
	Tables *editionTables
}

const leagueCacheTTL = 60 * time.Second

var leagueCache struct {
	mu   sync.Mutex
	snap *leagueSnapshot
}

// leagueData returns a snapshot no older than leagueCacheTTL. On a refresh
// error it serves the previous snapshot if there is one.
func (h *Handler) leagueData(ctx context.Context) (*leagueSnapshot, error) {
	leagueCache.mu.Lock()
	defer leagueCache.mu.Unlock()

	if s := leagueCache.snap; s != nil && time.Since(s.At) < leagueCacheTTL {
		return s, nil
	}

	// Detached from the request (a cancelled client must not fail the shared
	// refresh) but bounded, since the lock is held while it runs.
	loadCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()
	snap, err := h.loadLeague(loadCtx)
	if err != nil {
		if s := leagueCache.snap; s != nil {
			// Back off: serve the stale copy and retry in ~10s instead of
			// re-running the full scan on every queued request.
			// Copy, don't mutate: other requests read the old pointer
			// without the lock.
			stale := *s
			stale.At = time.Now().Add(-leagueCacheTTL + 10*time.Second)
			leagueCache.snap = &stale
			return &stale, nil
		}
		return nil, err
	}
	leagueCache.snap = snap
	return snap, nil
}

func (h *Handler) loadLeague(ctx context.Context) (*leagueSnapshot, error) {
	return h.loadLeagueUntil(ctx, nil)
}

// loadLeagueUntil loads the league fitted on results before until (nil =
// all results, the live league).
func (h *Handler) loadLeagueUntil(ctx context.Context, until *time.Time) (*leagueSnapshot, error) {
	products, err := h.leagueRepo.ProductStandings(ctx)
	if err != nil {
		return nil, err
	}
	outcomes, err := h.leagueRepo.Outcomes(ctx, until)
	if err != nil {
		return nil, err
	}
	applyFit(products, outcomes)
	setTypeMeans(products)
	brands, err := h.brandRepo.List(ctx)
	if err != nil {
		return nil, err
	}
	types, err := h.productTypeRepo.List(ctx)
	if err != nil {
		return nil, err
	}
	duels := 0
	for _, o := range outcomes {
		duels += o.N
	}
	return &leagueSnapshot{Products: products, Brands: brands, Types: types, At: time.Now(), Duels: duels}, nil
}

// setTypeMeans records on each product the average rating of its type.
func setTypeMeans(products []*domain.ProductStanding) {
	sum, n := map[string]float64{}, map[string]float64{}
	for _, p := range products {
		sum[p.Type] += p.Rating
		n[p.Type]++
	}
	for _, p := range products {
		p.TypeMean = sum[p.Type] / n[p.Type]
	}
}

// position is a product's place among those of its own type.
type position struct {
	Row  ProductRow
	Of   int
	rows []ProductRow
}

// position finds a product's place in its type's ranking. ok is false for
// types without one (the author's specials) and unknown products.
func (s *leagueSnapshot) position(id string) (position, bool) {
	for _, p := range s.Products {
		if p.Id != id {
			continue
		}
		if !isArenaType(p.Type) {
			return position{}, false
		}
		rows := s.ofType(p.Type)
		for _, r := range rows {
			if r.Id == id {
				return position{Row: r, Of: len(rows), rows: rows}, true
			}
		}
	}
	return position{}, false
}

// neighbours returns the row itself with the ones just above and below it.
func (p position) neighbours() []ProductRow {
	from, to := max(p.Row.Rank-2, 0), min(p.Row.Rank+1, len(p.rows))
	return p.rows[from:to]
}

// ofType ranks the products of one type.
func (s *leagueSnapshot) ofType(id string) []ProductRow {
	return filterProducts(s.Products, func(p *domain.ProductStanding) bool { return p.Type == id })
}

func (s *leagueSnapshot) brand(id string) *domain.Brand {
	for _, b := range s.Brands {
		if b.Id == id {
			return b
		}
	}
	return nil
}

func (s *leagueSnapshot) productType(id string) *domain.ProductType {
	for _, t := range s.Types {
		if t.Id == id {
			return t
		}
	}
	return nil
}

// applyFit replaces each product's ELO with its Bradley-Terry estimate and
// re-sorts best first. ELO depends on vote order and drifts with streaks;
// the fit uses every result at once and comes with an interval.
func applyFit(products []*domain.ProductStanding, outcomes []rating.Outcome) {
	ids := make([]string, len(products))
	for i, p := range products {
		ids[i] = p.Id
	}
	est := rating.Fit(ids, outcomes)
	for _, p := range products {
		e := est[p.Id]
		p.Rating, p.RatingLow, p.RatingHigh, p.RatingSE = e.Rating, e.Low, e.High, e.SE
		p.Duels = e.Games
	}
	sort.SliceStable(products, func(i, j int) bool {
		if products[i].Rating != products[j].Rating {
			return products[i].Rating > products[j].Rating
		}
		return products[i].Name < products[j].Name
	})
}

// brandsTooClose reports whether two brand scores are within the combined
// 95% margin, i.e. the league can't honestly separate them yet.
func brandsTooClose(a, b BrandRow) bool {
	return math.Abs(a.Score-b.Score) < math.Hypot(a.Margin, b.Margin)
}

// tooClose reports whether a and b are within each other's noise.
func tooClose(a, b *domain.ProductStanding) bool {
	return rating.TooCloseToCall(
		rating.Estimate{Rating: a.Rating, SE: a.RatingSE},
		rating.Estimate{Rating: b.Rating, SE: b.RatingSE},
	)
}
