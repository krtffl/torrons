package game

import (
	"fmt"
	"math/rand/v2"
	"testing"

	"github.com/krtffl/torro/internal/domain"
)

func testRand() *rand.Rand { return rand.New(rand.NewPCG(1, 2)) }

// testPool makes brands*perBrand torrons, all equally rated and uncertain.
func testPool(brands, perBrand int) []candidate {
	var out []candidate
	for b := range brands {
		for i := range perBrand {
			out = append(out, candidate{
				id: fmt.Sprintf("b%d-%d", b, i), brand: fmt.Sprintf("b%d", b),
				flavour: fmt.Sprintf("f%d", i), rating: 1500, se: 200,
			})
		}
	}
	return out
}

func roundOf(cards []candidate) *domain.Round {
	r := &domain.Round{Status: domain.RoundPicked}
	for i, c := range cards {
		r.Cards = append(r.Cards, domain.RoundCard{Slot: i + 1, Subject: c.id})
	}
	return r
}

func TestDrawKeepsBrandLimit(t *testing.T) {
	for _, tc := range []struct {
		mode          domain.GameMode
		brands, per   int
		want, atMost  int
		describedCase string
	}{
		{domain.ModeFlavour, 10, 5, 4, 1, "four brands"},
		{domain.ModeFlavour, 3, 5, 3, 1, "three brands make three cards"},
		{domain.ModeFlavour, 2, 2, 2, 1, "two brands make a duel"},
		{domain.ModeFlavour, 1, 5, 1, 1, "one brand is no contest"},
		{domain.ModeAll, 10, 5, 4, 2, "two per brand at most"},
		{domain.ModeRange, 1, 5, 4, 4, "one brand's range"},
	} {
		t.Run(tc.describedCase, func(t *testing.T) {
			rng := testRand()
			for range 200 {
				cards := draw(rng, testPool(tc.brands, tc.per), rulesFor(tc.mode), nil, nil)
				if len(cards) != tc.want {
					t.Fatalf("got %d cards, want %d", len(cards), tc.want)
				}
				perBrand, ids := map[string]int{}, map[string]bool{}
				for _, c := range cards {
					perBrand[c.brand]++
					ids[c.id] = true
					if perBrand[c.brand] > tc.atMost {
						t.Fatalf("%d cards of %s", perBrand[c.brand], c.brand)
					}
				}
				if len(ids) != len(cards) {
					t.Fatalf("repeated card in %v", cards)
				}
			}
		})
	}
}

func TestDrawAvoidsWhatWasJustShown(t *testing.T) {
	rng := testRand()
	pool := testPool(12, 1)
	var recent []*domain.Round
	for range 300 {
		cards := draw(rng, pool, rulesFor(domain.ModeFlavour), recent, nil)
		tired := inBoth(recent)
		for _, c := range cards {
			if tired[c.id] {
				t.Fatalf("%s shown three rounds running", c.id)
			}
		}
		if seen(cards, recent) {
			t.Fatal("card set repeated within the recent rounds")
		}
		recent = append([]*domain.Round{roundOf(cards)}, recent...)
		recent = recent[:min(len(recent), 20)]
	}
}

// A small flavour must stay playable even though every set has been seen.
func TestDrawSmallPoolStillFills(t *testing.T) {
	pool := testPool(2, 1)
	last := roundOf(pool)
	if cards := draw(testRand(), pool, rulesFor(domain.ModeFlavour), []*domain.Round{last, last}, nil); len(cards) != 2 {
		t.Fatalf("got %d cards, want the same duel again", len(cards))
	}
}

func TestDrawFavoursUncertainAndClose(t *testing.T) {
	rng := testRand()
	pool := testPool(40, 1)
	pool[0].se = 20 // settled
	for i := 20; i < 40; i++ {
		pool[i].rating = 2300 // another league
	}
	settled, mixed := 0, 0
	const n = 2000
	for range n {
		low, high := 0, 0
		for _, c := range draw(rng, pool, rules{}, nil, nil) {
			if c.id == pool[0].id {
				settled++
			}
			if c.rating > 2000 {
				high++
			} else {
				low++
			}
		}
		if low > 0 && high > 0 {
			mixed++
		}
	}
	// Drawn evenly, one of 40 would be in 10% of rounds, and 88% would mix.
	if settled > n/50 {
		t.Errorf("settled torró drawn in %d of %d rounds", settled, n)
	}
	if mixed > n/5 {
		t.Errorf("%d of %d rounds mix ratings 800 points apart", mixed, n)
	}
}

func TestDrawIncludesKnownTorrons(t *testing.T) {
	rng := testRand()
	pool := testPool(200, 4)
	for i := range 10 {
		pool[i*7].known = true
	}
	for range 100 {
		known := 0
		for _, c := range draw(rng, pool, rulesFor(domain.ModeAll), nil, nil) {
			if c.known {
				known++
			}
		}
		if known < 2 {
			t.Fatalf("only %d known torrons in the round", known)
		}
	}
}

func TestDrawPutsFirstTorroIn(t *testing.T) {
	rng := testRand()
	pool := testPool(10, 3)
	for range 50 {
		found := false
		for _, c := range draw(rng, pool, rulesFor(domain.ModeAll), nil, &pool[7]) {
			found = found || c.id == pool[7].id
		}
		if !found {
			t.Fatal("the torró put to the test is not in the round")
		}
	}
}
