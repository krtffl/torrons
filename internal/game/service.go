// Package game is the 2.0 game: it draws rounds of up to four cards, records
// what the voter picks, and builds the brand and torró championships from it.
// See docs/GAME.md for the rules.
package game

import (
	"context"
	"errors"
	"fmt"
	"math/rand/v2"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/krtffl/torro/internal/domain"
	"github.com/krtffl/torro/internal/logger"
	"github.com/krtffl/torro/internal/rating"
)

const (
	tablesTTL = 60 * time.Second
	// tablesRetry is how soon a failed refresh is tried again while the
	// previous tables are served.
	tablesRetry = 10 * time.Second
	// undoWindow leaves slack over the 5 seconds the screen offers.
	undoWindow = 15 * time.Second
	// writeRetries covers two requests from one voter racing each other.
	writeRetries = 3
)

// Scope selects which votes a table counts.
type Scope string

const (
	ScopeSeason Scope = "season" // the current season, or the last one played
	ScopeAll    Scope = "all"    // every vote ever cast
	ScopeMine   Scope = "me"     // one voter's own votes
)

// Tables is both championships for one scope, ready to filter.
type Tables struct {
	Season *domain.Season // set for ScopeSeason only
	At     time.Time
	// Torrons and Brands list everything that competes, unvoted ones last.
	Torrons []TorroStanding
	Brands  []BrandStanding
	Points  []BrandPoints
	Races   []Race

	flavours []*domain.ProductType
	// beaten counts, for each pair, how many times the first beat the second.
	beaten map[[2]string]int
}

// Service runs the game.
type Service struct {
	repo   domain.GameRepo
	brands domain.BrandRepo
	types  domain.ProductTypeRepo
	now    func() time.Time

	mu     sync.Mutex
	tables map[Scope]*Tables
}

func NewService(repo domain.GameRepo, brands domain.BrandRepo, types domain.ProductTypeRepo) *Service {
	return &Service{repo: repo, brands: brands, types: types, now: time.Now, tables: map[Scope]*Tables{}}
}

func validation(format string, args ...any) error {
	return fmt.Errorf("%s: %s", domain.ValidationError, fmt.Sprintf(format, args...))
}

func notFound(format string, args ...any) error {
	return fmt.Errorf("%s: %s", domain.NotFoundError, fmt.Sprintf(format, args...))
}

func isDuplicate(err error) bool {
	return strings.HasPrefix(err.Error(), string(domain.DuplicateKeyError))
}

// Tables returns both championships. The public scopes are shared and up to a
// minute old; a voter's own is always fresh.
func (s *Service) Tables(ctx context.Context, scope Scope, userId string) (*Tables, error) {
	switch scope {
	case ScopeMine:
		return s.load(ctx, scope, userId)
	case ScopeSeason, ScopeAll:
	default:
		return nil, validation("unknown scope %q", scope)
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	old := s.tables[scope]
	if old != nil && s.now().Sub(old.At) < tablesTTL {
		return old, nil
	}
	// Detached from the request, so a client that hangs up doesn't fail the
	// refresh for everyone, but bounded because the lock is held.
	loadCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()
	fresh, err := s.load(loadCtx, scope, "")
	if err != nil {
		if old == nil {
			return nil, err
		}
		logger.Error("[Game - Tables] Couldn't refresh %s tables, serving the previous ones. %v", scope, err)
		// A copy: other requests are reading the old one without the lock.
		stale := *old
		stale.At = s.now().Add(tablesRetry - tablesTTL)
		s.tables[scope] = &stale
		return &stale, nil
	}
	s.tables[scope] = fresh
	return fresh, nil
}

func (s *Service) load(ctx context.Context, scope Scope, userId string) (*Tables, error) {
	t := &Tables{At: s.now(), beaten: map[[2]string]int{}}
	votes := domain.ComparisonScope{UserId: userId}
	if scope == ScopeSeason {
		season, err := s.repo.Season(ctx, s.now())
		if err != nil {
			return nil, err
		}
		if season == nil {
			return nil, notFound("no season has started")
		}
		t.Season = season
		votes.Since, votes.Until = &season.StartsAt, &season.EndsAt
	}

	torrons, err := s.repo.Catalogue(ctx)
	if err != nil {
		return nil, err
	}
	brands, err := s.brands.List(ctx)
	if err != nil {
		return nil, err
	}
	if t.flavours, err = s.types.List(ctx); err != nil {
		return nil, err
	}
	torroVotes, err := s.repo.TorroOutcomes(ctx, votes)
	if err != nil {
		return nil, err
	}
	brandVotes, err := s.repo.BrandOutcomes(ctx, votes)
	if err != nil {
		return nil, err
	}
	for _, o := range slices.Concat(torroVotes, brandVotes) {
		t.beaten[[2]string{o.Winner, o.Loser}] += o.N
	}

	ids := make([]string, len(torrons))
	selling := map[string]bool{}
	for i, p := range torrons {
		ids[i] = p.Id
		selling[p.Brand] = true
	}
	fit := rating.Fit(ids, torroVotes)
	for _, p := range torrons {
		t.Torrons = append(t.Torrons, TorroStanding{Score: newScore(fit[p.Id]), GameTorro: p})
	}
	rankTorrons(t.Torrons)

	// A brand with nothing on sale doesn't compete.
	brands = slices.DeleteFunc(slices.Clone(brands), func(b *domain.Brand) bool { return !selling[b.Id] })
	ids = ids[:0]
	for _, b := range brands {
		ids = append(ids, b.Id)
	}
	fit = rating.Fit(ids, brandVotes)
	for _, b := range brands {
		t.Brands = append(t.Brands, BrandStanding{Score: newScore(fit[b.Id]), Brand: b})
	}
	rankBrands(t.Brands)

	t.Races = races(t.Torrons, t.flavours)
	t.Points = racePointsTable(t.Races, brands)
	markFameGaps(t.Brands, t.Points)
	return t, nil
}

// TorroFilter narrows the torró championship. Zero fields don't filter.
type TorroFilter struct {
	Flavour   string
	Family    string
	Brand     string
	Kind      domain.BrandKind
	Igp       string
	SugarFree bool
	// MinEurPerKg and MaxEurPerKg leave out torrons with no known price.
	MinEurPerKg float64
	MaxEurPerKg float64
}

func (f TorroFilter) keep(t *domain.GameTorro) bool {
	priced := f.MinEurPerKg == 0 && f.MaxEurPerKg == 0 || t.EurPerKg > 0
	return (f.Flavour == "" || t.Flavour == f.Flavour) &&
		(f.Family == "" || t.Family == f.Family) &&
		(f.Brand == "" || t.Brand == f.Brand) &&
		(f.Kind == "" || t.BrandKind == f.Kind) &&
		(f.Igp == "" || t.Igp == f.Igp) &&
		(!f.SugarFree || t.SugarFree) &&
		priced && t.EurPerKg >= f.MinEurPerKg &&
		(f.MaxEurPerKg == 0 || t.EurPerKg <= f.MaxEurPerKg)
}

// FilterTorrons returns the torrons that match, with places among themselves.
// The ratings stay those of the whole championship.
func (t *Tables) FilterTorrons(f TorroFilter) []TorroStanding {
	out := []TorroStanding{}
	for _, row := range t.Torrons {
		if f.keep(row.GameTorro) {
			out = append(out, row)
		}
	}
	rankTorrons(out)
	return out
}

// FilterBrands returns both brand tables for one kind of brand ("" for all),
// with places among themselves. Points are still those of the full races.
func (t *Tables) FilterBrands(kind domain.BrandKind) ([]BrandStanding, []BrandPoints) {
	liked, points := []BrandStanding{}, []BrandPoints{}
	for _, b := range t.Brands {
		if kind == "" || b.Brand.Kind == kind {
			liked = append(liked, b)
		}
	}
	for _, p := range t.Points {
		if kind == "" || p.Brand.Kind == kind {
			points = append(points, p)
		}
	}
	rankBrands(liked)
	rankPoints(points)
	markFameGaps(liked, points)
	return liked, points
}

// Race returns one flavour's race.
func (t *Tables) Race(flavour string) (Race, error) {
	for _, r := range t.Races {
		if r.Flavour.Id == flavour {
			return r, nil
		}
	}
	return Race{}, notFound("no race for flavour %q", flavour)
}

func (t *Tables) torro(id string) *domain.GameTorro {
	for _, row := range t.Torrons {
		if row.Id == id {
			return row.GameTorro
		}
	}
	return nil
}

func (t *Tables) brand(id string) *domain.Brand {
	for _, row := range t.Brands {
		if row.Brand.Id == id {
			return row.Brand
		}
	}
	return nil
}

// FlavourOption is a flavour that can be played.
type FlavourOption struct {
	*domain.ProductType
	Torrons int `json:"torrons"`
	Brands  int `json:"brands"`
	Picks   int `json:"picks"`
}

// BrandOption is a brand whose range can be played.
type BrandOption struct {
	*domain.Brand
	Torrons int `json:"torrons"`
	Picks   int `json:"picks"`
}

// Menu is what a voter can play and how much they have played it.
type Menu struct {
	Picks     map[domain.GameMode]int `json:"picks"`
	Flavours  []FlavourOption         `json:"flavours"`
	Brands    []BrandOption           `json:"brands"`
	Suggested domain.RoundContext     `json:"suggested"`
}

// Menu lists the playable modes for a voter ("" for an anonymous one).
func (s *Service) Menu(ctx context.Context, userId string) (*Menu, error) {
	t, err := s.Tables(ctx, ScopeAll, "")
	if err != nil {
		return nil, err
	}
	counts := map[domain.RoundContext]int{}
	if userId != "" {
		if counts, err = s.repo.PickCounts(ctx, userId); err != nil {
			return nil, err
		}
	}

	m := &Menu{Picks: map[domain.GameMode]int{
		domain.ModeBrands: 0, domain.ModeFlavour: 0, domain.ModeRange: 0, domain.ModeAll: 0,
	}}
	for rc, n := range counts {
		m.Picks[rc.Mode] += n
	}
	perFlavour, perBrand := map[string]int{}, map[string]int{}
	flavourBrands := map[[2]string]bool{}
	for _, p := range t.Torrons {
		perFlavour[p.Flavour]++
		perBrand[p.Brand]++
		flavourBrands[[2]string{p.Flavour, p.Brand}] = true
	}
	for _, r := range t.Races {
		o := FlavourOption{
			ProductType: r.Flavour,
			Torrons:     perFlavour[r.Flavour.Id],
			Picks:       counts[domain.RoundContext{Mode: domain.ModeFlavour, Flavour: r.Flavour.Id}],
		}
		for k := range flavourBrands {
			if k[0] == r.Flavour.Id {
				o.Brands++
			}
		}
		m.Flavours = append(m.Flavours, o)
	}
	for _, b := range t.Brands {
		if perBrand[b.Brand.Id] >= minRange {
			m.Brands = append(m.Brands, BrandOption{
				Brand:   b.Brand,
				Torrons: perBrand[b.Brand.Id],
				Picks:   counts[domain.RoundContext{Mode: domain.ModeRange, Brand: b.Brand.Id}],
			})
		}
	}
	slices.SortFunc(m.Brands, func(a, b BrandOption) int { return strings.Compare(a.Name, b.Name) })
	m.Suggested = suggest(m)
	return m, nil
}

// suggest is what the main play button starts: brands first, because they
// need no tasting, then whichever mode the voter has played least. One
// brand's range is only for voters who ask for it.
func suggest(m *Menu) domain.RoundContext {
	best := domain.RoundContext{Mode: domain.ModeBrands}
	fewest := m.Picks[domain.ModeBrands]
	if fewest == 0 {
		return best
	}
	if n := m.Picks[domain.ModeFlavour]; n < fewest && len(m.Flavours) > 0 {
		fewest = n
		next := m.Flavours[0]
		for _, f := range m.Flavours[1:] {
			if f.Picks < next.Picks || f.Picks == next.Picks && f.Torrons > next.Torrons {
				next = f
			}
		}
		best = domain.RoundContext{Mode: domain.ModeFlavour, Flavour: next.Id}
	}
	if m.Picks[domain.ModeAll] < fewest {
		best = domain.RoundContext{Mode: domain.ModeAll}
	}
	return best
}

// Card is one option as shown: exactly one of Torro and Brand is set.
type Card struct {
	Slot  int               `json:"slot"`
	Torro *domain.GameTorro `json:"torro,omitempty"`
	Brand *domain.Brand     `json:"brand,omitempty"`
	// Known are a brand's three best placed torrons, to recognise it by.
	Known []*domain.GameTorro `json:"best_torrons,omitempty"`
}

// RoundView is a round as shown to its voter.
type RoundView struct {
	Id string `json:"id"`
	domain.RoundContext
	Status     domain.RoundStatus `json:"status"`
	PickedSlot int                `json:"picked_slot,omitempty"`
	Cards      []Card             `json:"cards"`
}

func (s *Service) view(ctx context.Context, r *domain.Round) (*RoundView, error) {
	t, err := s.Tables(ctx, ScopeAll, "")
	if err != nil {
		return nil, err
	}
	v := &RoundView{Id: r.Id, RoundContext: r.RoundContext, Status: r.Status, PickedSlot: r.PickedSlot, Cards: []Card{}}
	for _, c := range r.Live() {
		card := Card{Slot: c.Slot}
		if r.Mode == domain.ModeBrands {
			card.Brand = t.brand(c.Subject)
			for _, row := range t.Torrons { // best first
				if row.Brand == c.Subject && len(card.Known) < 3 {
					card.Known = append(card.Known, row.GameTorro)
				}
			}
		} else {
			card.Torro = t.torro(c.Subject)
		}
		if card.Brand == nil && card.Torro == nil {
			continue // left the catalogue since the round was drawn
		}
		v.Cards = append(v.Cards, card)
	}
	return v, nil
}

// pool lists what a voter can be shown for a question, leaving out what they
// said they don't know.
func (t *Tables) pool(rc domain.RoundContext, m *domain.VoterMemory) []candidate {
	var out []candidate
	if rc.Mode == domain.ModeBrands {
		for _, b := range t.Brands {
			if !m.UnknownBrands[b.Brand.Id] {
				out = append(out, candidate{id: b.Brand.Id, brand: b.Brand.Id, rating: b.Rating, se: b.se})
			}
		}
		return out
	}
	for _, p := range t.Torrons {
		if m.Untried[p.Id] ||
			rc.Mode == domain.ModeFlavour && p.Flavour != rc.Flavour ||
			rc.Mode == domain.ModeRange && p.Brand != rc.Brand {
			continue
		}
		out = append(out, t.candidate(p, m))
	}
	return out
}

func (t *Tables) candidate(p TorroStanding, m *domain.VoterMemory) candidate {
	return candidate{id: p.Id, brand: p.Brand, flavour: p.Flavour, rating: p.Rating, se: p.se, known: m.Known[p.Id]}
}

// check rejects questions that can't be asked.
func (t *Tables) check(rc domain.RoundContext) error {
	switch rc.Mode {
	case domain.ModeBrands, domain.ModeAll:
		if rc.Flavour != "" || rc.Brand != "" {
			return validation("mode %q takes no flavour or brand", rc.Mode)
		}
		return nil
	case domain.ModeFlavour:
		if rc.Brand != "" {
			return validation("mode %q takes no brand", rc.Mode)
		}
		_, err := t.Race(rc.Flavour)
		return err
	case domain.ModeRange:
		if rc.Flavour != "" {
			return validation("mode %q takes no flavour", rc.Mode)
		}
		if len(t.FilterTorrons(TorroFilter{Brand: rc.Brand})) < minRange || rc.Brand == "" {
			return notFound("brand %q has no range to play", rc.Brand)
		}
		return nil
	default:
		return validation("unknown mode %q", rc.Mode)
	}
}

// Start returns the voter's open round for a question, or draws one. torro,
// if set, is a torró to put to the test: only in ModeAll, and the round is
// drawn anew unless the open one already has it.
func (s *Service) Start(ctx context.Context, userId string, rc domain.RoundContext, torro string) (*RoundView, error) {
	t, err := s.Tables(ctx, ScopeAll, "")
	if err != nil {
		return nil, err
	}
	if err := t.check(rc); err != nil {
		return nil, err
	}
	if torro != "" {
		if rc.Mode != domain.ModeAll {
			return nil, validation("only mode %q can start with a torró", domain.ModeAll)
		}
		if t.torro(torro) == nil {
			return nil, notFound("no torró %q on sale", torro)
		}
	}

	for range writeRetries {
		var open *domain.Round
		if open, err = s.repo.OpenRound(ctx, userId, rc); err != nil {
			return nil, err
		}
		if open != nil {
			v, err := s.view(ctx, open)
			if err != nil {
				return nil, err
			}
			has := torro == "" || slices.ContainsFunc(v.Cards, func(c Card) bool { return c.Torro.Id == torro })
			// A card may have left the catalogue since; then it's a new round.
			if has && len(v.Cards) == len(open.Live()) {
				return v, nil
			}
			if err := s.repo.Pass(ctx, userId, open.Id); err != nil && !errors.Is(err, domain.ErrRoundClosed) {
				return nil, err
			}
		}
		var r *domain.Round
		if r, err = s.drawRound(ctx, t, userId, rc, torro); err != nil {
			return nil, err
		}
		if err = s.repo.CreateRound(ctx, r); err == nil {
			return s.view(ctx, r)
		}
		if !isDuplicate(err) {
			return nil, err
		}
		// Another request opened this question first: use that round.
	}
	return nil, err
}

func (s *Service) drawRound(ctx context.Context, t *Tables, userId string, rc domain.RoundContext, torro string) (*domain.Round, error) {
	m, err := s.repo.Memory(ctx, userId)
	if err != nil {
		return nil, err
	}
	var first *candidate
	for _, p := range t.Torrons {
		if torro != "" && p.Id == torro {
			c := t.candidate(p, m)
			first = &c
		}
	}
	cards := draw(newRand(), t.pool(rc, m), rulesFor(rc.Mode), m.Recent, first)
	if len(cards) < 2 {
		return nil, domain.ErrNotEnoughCards
	}
	r := &domain.Round{UserId: userId, RoundContext: rc}
	for i, c := range cards {
		r.Cards = append(r.Cards, domain.RoundCard{Slot: i + 1, Subject: c.id})
	}
	return r, nil
}

func newRand() *rand.Rand { return rand.New(rand.NewPCG(rand.Uint64(), rand.Uint64())) }

// Share is how one card did against the others of its round.
type Share struct {
	Slot int `json:"slot"`
	// Percent of the comparisons between this round's cards that it won.
	Percent int `json:"percent"`
}

// Outcome is what follows an answer.
type Outcome struct {
	Round *RoundView `json:"round"`
	// Shares is empty until someone else has compared these cards.
	Shares []Share `json:"shares"`
	// Comparisons is how many comparisons Shares comes from.
	Comparisons int `json:"comparisons"`
	// Next is the following round of the same question, or nil when the voter
	// has run out of cards they know.
	Next *RoundView `json:"next"`
}

// Pick records the voter's choice, a torró or brand id, and draws the next
// round.
func (s *Service) Pick(ctx context.Context, userId, id, subject string) (*Outcome, error) {
	r, err := s.repo.Pick(ctx, userId, id, subject)
	if err != nil {
		return nil, err
	}
	t, err := s.Tables(ctx, ScopeAll, "")
	if err != nil {
		return nil, err
	}
	out := &Outcome{}
	out.Shares, out.Comparisons = t.shares(r)
	return s.follow(ctx, out, r)
}

// Pass closes a round with no vote and draws the next one.
func (s *Service) Pass(ctx context.Context, userId, id string) (*Outcome, error) {
	r, err := s.repo.Round(ctx, userId, id)
	if err != nil {
		return nil, err
	}
	if err := s.repo.Pass(ctx, userId, id); err != nil {
		return nil, err
	}
	r.Status = domain.RoundPassed
	return s.follow(ctx, &Outcome{Shares: []Share{}}, r)
}

// follow fills in a closed round and the one after it. The answer is already
// stored, so failing to draw another is not an error of this request.
func (s *Service) follow(ctx context.Context, out *Outcome, r *domain.Round) (*Outcome, error) {
	var err error
	if out.Round, err = s.view(ctx, r); err != nil {
		return nil, err
	}
	next, err := s.Start(ctx, r.UserId, r.RoundContext, "")
	if err != nil && !errors.Is(err, domain.ErrNotEnoughCards) {
		logger.Error("[Game - Next] Couldn't draw the next round. %v", err)
	}
	out.Next = next
	return out, nil
}

// shares splits the comparisons between a round's cards by winner. It reads
// the public tables, so the pick just made is not in it yet.
func (t *Tables) shares(r *domain.Round) ([]Share, int) {
	live := r.Live()
	wins := make([]int, len(live))
	total := 0
	for i, a := range live {
		for _, b := range live {
			wins[i] += t.beaten[[2]string{a.Subject, b.Subject}]
		}
		total += wins[i]
	}
	out := []Share{}
	if total == 0 {
		return out, 0
	}
	for i, percent := range percentages(wins, total) {
		out = append(out, Share{Slot: live[i].Slot, Percent: percent})
	}
	return out, total
}

// percentages rounds shares of total so that they add up to exactly 100, by
// giving the points lost to rounding down to the largest remainders.
func percentages(parts []int, total int) []int {
	out := make([]int, len(parts))
	order := make([]int, len(parts))
	left := 100
	for i, n := range parts {
		out[i] = n * 100 / total
		left -= out[i]
		order[i] = i
	}
	slices.SortStableFunc(order, func(a, b int) int { return parts[b]*100%total - parts[a]*100%total })
	for _, i := range order[:left] {
		out[i]++
	}
	return out
}

// Swap replaces a card the voter doesn't know with another, remembering it.
// The returned round is closed if fewer than two cards are left.
func (s *Service) Swap(ctx context.Context, userId, id, subject string) (*RoundView, error) {
	t, err := s.Tables(ctx, ScopeAll, "")
	if err != nil {
		return nil, err
	}
	var updated *domain.Round
	for range writeRetries {
		var r *domain.Round
		if r, err = s.repo.Round(ctx, userId, id); err != nil {
			return nil, err
		}
		if r.Status != domain.RoundOpen {
			return nil, domain.ErrRoundClosed
		}
		card, ok := r.Card(subject)
		if !ok {
			return nil, validation("that card is not in the round")
		}
		m, err2 := s.repo.Memory(ctx, userId)
		if err2 != nil {
			return nil, err2
		}
		updated, err = s.repo.Swap(ctx, userId, id, card, t.replacement(r, card, m))
		if err == nil {
			return s.view(ctx, updated)
		}
		if !isDuplicate(err) {
			return nil, err
		}
		// A second swap in the same round took this replacement first.
	}
	return nil, err
}

// replacement draws a card for out's slot, or nil if none fits.
func (t *Tables) replacement(r *domain.Round, out domain.RoundCard, m *domain.VoterMemory) *domain.RoundCard {
	used := map[string]bool{}
	for _, c := range r.Cards {
		used[c.Subject] = true
	}
	var have, pool []candidate
	all := t.pool(r.RoundContext, &domain.VoterMemory{Known: m.Known})
	for _, c := range all {
		switch {
		case !used[c.id]:
			if !m.Untried[c.id] && !m.UnknownBrands[c.id] {
				pool = append(pool, c)
			}
		case c.id != out.Subject && slices.ContainsFunc(r.Live(), func(l domain.RoundCard) bool { return l.Subject == c.id }):
			have = append(have, c)
		}
	}
	cards := fill(newRand(), pool, rulesFor(r.Mode), have, len(have)+1)
	if len(cards) == len(have) {
		return nil
	}
	return &domain.RoundCard{Slot: out.Slot, Subject: cards[len(cards)-1].id}
}

// Undo reopens the voter's latest pick within a few seconds of making it.
func (s *Service) Undo(ctx context.Context, userId, id string) (*RoundView, error) {
	r, err := s.repo.Undo(ctx, userId, id, s.now().Add(-undoWindow))
	if err != nil {
		return nil, err
	}
	return s.view(ctx, r)
}

// Memory is what a voter has said they know and don't know.
type Memory struct {
	Known         []*domain.GameTorro `json:"known"`
	Untried       []*domain.GameTorro `json:"untried"`
	UnknownBrands []*domain.Brand     `json:"unknown_brands"`
}

func (s *Service) Memory(ctx context.Context, userId string) (*Memory, error) {
	t, err := s.Tables(ctx, ScopeAll, "")
	if err != nil {
		return nil, err
	}
	m, err := s.repo.Memory(ctx, userId)
	if err != nil {
		return nil, err
	}
	out := &Memory{Known: []*domain.GameTorro{}, Untried: []*domain.GameTorro{}, UnknownBrands: []*domain.Brand{}}
	for _, p := range t.Torrons {
		switch {
		case m.Known[p.Id]:
			out.Known = append(out.Known, p.GameTorro)
		case m.Untried[p.Id]:
			out.Untried = append(out.Untried, p.GameTorro)
		}
	}
	for _, b := range t.Brands {
		if m.UnknownBrands[b.Brand.Id] {
			out.UnknownBrands = append(out.UnknownBrands, b.Brand)
		}
	}
	return out, nil
}

// Remember changes what the voter knows: exactly one of torro and brand.
func (s *Service) Remember(ctx context.Context, userId, torro, brand string, known bool) error {
	t, err := s.Tables(ctx, ScopeAll, "")
	if err != nil {
		return err
	}
	switch {
	case (torro == "") == (brand == ""):
		return validation("give either a torró or a brand")
	case torro != "" && t.torro(torro) == nil:
		return notFound("no torró %q on sale", torro)
	case brand != "" && t.brand(brand) == nil:
		return notFound("no brand %q on sale", brand)
	case torro != "":
		return s.repo.SetTried(ctx, userId, torro, known)
	default:
		return s.repo.SetBrandKnown(ctx, userId, brand, known)
	}
}
