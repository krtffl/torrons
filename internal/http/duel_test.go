package http

import (
	"testing"

	"github.com/krtffl/torro/internal/domain"
)

func TestNewDuel(t *testing.T) {
	tou, dur := "tou", "dur"
	grams := 250
	vicens := &domain.Torro{Id: "a", Name: "Xixona", Brand: "vicens", BrandName: "Torrons Vicens", Type: &tou, WeightGrams: &grams}
	hacendado := &domain.Torro{Id: "b", Name: "Turrón blando 200 g", Brand: "hacendado", BrandName: "Hacendado", Type: &tou, WeightGrams: &grams}
	vicensDur := &domain.Torro{Id: "c", Name: "Alacant", Brand: "vicens", BrandName: "Torrons Vicens", Type: &dur}
	pairing := &domain.Pairing{Id: "p"}

	d := newDuel(pairing, vicens, hacendado)
	if d.Sides[0].Title != "Torrons Vicens" || d.Sides[0].Sub != "Xixona" {
		t.Errorf("two brands: the brand leads, got %+v", d.Sides[0])
	}
	if d.Type == nil || d.Type.Label != "Tou" {
		t.Errorf("same type on both sides must name the duel, got %+v", d.Type)
	}
	if d.Sides[0].Weight != "250 g" || d.Sides[1].Weight != "" {
		t.Errorf("weight shows once: %q, %q", d.Sides[0].Weight, d.Sides[1].Weight)
	}
	if got := d.Sides[1].VoteURL; got != "/pairings/p/vote?id=b" {
		t.Errorf("vote URL: %q", got)
	}

	d = newDuel(pairing, vicens, vicensDur)
	if d.Sides[0].Title != "Xixona" || d.Sides[0].Sub != "Torrons Vicens" {
		t.Errorf("one brand against itself: the product leads, got %+v", d.Sides[0])
	}
	if d.Type != nil {
		t.Errorf("two types have no common name, got %+v", d.Type)
	}
}
