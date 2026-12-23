package game

import (
	"math"
	"math/rand/v2"
	"slices"

	"github.com/krtffl/torro/internal/domain"
)

const (
	// roundSize is how many cards a round shows when enough are available.
	roundSize = 4
	// closeness is the rating gap, in points, over which two cards become
	// clearly less likely to share a round: a pick between equals says more.
	closeness = 200.0
	// sameFlavourWeight favours mixed flavours within one brand's range.
	sameFlavourWeight = 0.3
	// knownPerSeat is how many torrons a voter must know for each card (up to
	// maxKnownSeats) that is reserved for a known one. Fewer, and the same
	// handful would fill every round.
	knownPerSeat  = 4
	maxKnownSeats = 2
	// redraws bounds the search for a card set the voter hasn't just seen.
	redraws = 10
)

// candidate is a torró or brand that may be drawn.
type candidate struct {
	id      string
	brand   string // empty for brands themselves
	flavour string
	rating  float64
	se      float64
	known   bool
}

// rules are the constraints a mode puts on a set of cards.
type rules struct {
	maxPerBrand int // 0 = no limit
	mixFlavours bool
}

func rulesFor(mode domain.GameMode) rules {
	switch mode {
	case domain.ModeFlavour:
		return rules{maxPerBrand: 1}
	case domain.ModeAll:
		return rules{maxPerBrand: 2}
	case domain.ModeRange:
		return rules{mixFlavours: true}
	default:
		return rules{}
	}
}

// fill adds cards from pool to have until there are size, or no candidate
// fits. Candidates with an uncertain rating, close to the cards already in,
// come up more often: those are the comparisons that move the table most.
func fill(rng *rand.Rand, pool []candidate, ru rules, have []candidate, size int) []candidate {
	out := slices.Clone(have)
	known := 0
	for _, c := range pool {
		if c.known {
			known++
		}
	}
	knownSeats := min(maxKnownSeats, known/knownPerSeat)
	for _, c := range have {
		if c.known {
			knownSeats--
		}
	}

	weights := make([]float64, len(pool))
	for len(out) < size {
		weigh := func(knownOnly bool) float64 {
			total := 0.0
			for i, c := range pool {
				weights[i] = 0
				if knownOnly && !c.known || !fits(c, ru, out) {
					continue
				}
				weights[i] = weight(c, ru, out)
				total += weights[i]
			}
			return total
		}
		total := 0.0
		if knownSeats > 0 {
			total = weigh(true)
			knownSeats--
		}
		if total == 0 {
			total = weigh(false)
		}
		if total == 0 {
			break
		}
		at := rng.Float64() * total
		next := -1
		for i, w := range weights {
			if w == 0 {
				continue
			}
			next = i // the last non-zero one absorbs rounding
			if at -= w; at < 0 {
				break
			}
		}
		out = append(out, pool[next])
	}
	return out
}

func fits(c candidate, ru rules, in []candidate) bool {
	sameBrand := 0
	for _, o := range in {
		if o.id == c.id {
			return false
		}
		if o.brand == c.brand {
			sameBrand++
		}
	}
	return ru.maxPerBrand == 0 || sameBrand < ru.maxPerBrand
}

func weight(c candidate, ru rules, in []candidate) float64 {
	w := c.se * c.se
	if len(in) == 0 {
		return w
	}
	mean := 0.0
	repeat := false
	for _, o := range in {
		mean += o.rating / float64(len(in))
		repeat = repeat || o.flavour == c.flavour
	}
	gap := (c.rating - mean) / closeness
	// The floor keeps every candidate reachable, however far its rating.
	w *= math.Max(math.Exp(-gap*gap), 0.01)
	if ru.mixFlavours && repeat {
		w *= sameFlavourWeight
	}
	return w
}

// draw picks a new round's cards in random order. first, if set, is a card
// that must be in. It avoids subjects shown in both of the voter's last two
// rounds and card sets they saw recently, unless the pool is too small to.
func draw(rng *rand.Rand, pool []candidate, ru rules, recent []*domain.Round, first *candidate) []candidate {
	var have []candidate
	if first != nil {
		have = []candidate{*first}
	}
	tired := inBoth(recent)
	rested := slices.DeleteFunc(slices.Clone(pool), func(c candidate) bool { return tired[c.id] })

	var cards []candidate
	for range redraws {
		cards = fill(rng, rested, ru, have, roundSize)
		if len(cards) < roundSize {
			// Leaving the tired ones out must not shrink the round.
			if all := fill(rng, pool, ru, have, roundSize); len(all) > len(cards) {
				cards = all
			}
		}
		if !seen(cards, recent) {
			break
		}
	}
	// Order says nothing about how a card was drawn.
	rng.Shuffle(len(cards), func(i, j int) { cards[i], cards[j] = cards[j], cards[i] })
	return cards
}

// inBoth returns the subjects shown in each of the two latest rounds.
func inBoth(recent []*domain.Round) map[string]bool {
	out := map[string]bool{}
	if len(recent) < 2 {
		return out
	}
	for _, a := range recent[0].Live() {
		for _, b := range recent[1].Live() {
			if a.Subject == b.Subject {
				out[a.Subject] = true
			}
		}
	}
	return out
}

func seen(cards []candidate, recent []*domain.Round) bool {
	for _, r := range recent {
		live := r.Live()
		if len(live) != len(cards) {
			continue
		}
		if !slices.ContainsFunc(cards, func(c candidate) bool {
			return !slices.ContainsFunc(live, func(l domain.RoundCard) bool { return l.Subject == c.id })
		}) {
			return true
		}
	}
	return false
}
