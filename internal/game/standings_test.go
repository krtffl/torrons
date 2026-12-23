package game

import (
	"slices"
	"testing"

	"github.com/krtffl/torro/internal/domain"
	"github.com/krtffl/torro/internal/rating"
)

func torro(id, brand, flavour string, points float64, comparisons int) TorroStanding {
	return TorroStanding{
		Score:     newScore(rating.Estimate{Rating: points, SE: 50, Games: comparisons}),
		GameTorro: &domain.GameTorro{Id: id, Name: id, Brand: brand, BrandName: brand, Flavour: flavour},
	}
}

func TestRankPlacesOnlyWhatHasBeenCompared(t *testing.T) {
	rows := []TorroStanding{
		torro("loser", "a", "tou", 1400, 30),
		torro("new", "b", "tou", 1500, 0),
		torro("tie-b", "c", "tou", 1600, 30),
		torro("tie-a", "d", "tou", 1600, 30),
		torro("best", "e", "tou", 1900, 5),
	}
	rankTorrons(rows)
	var got []string
	var places []int
	for _, r := range rows {
		got, places = append(got, r.Id), append(places, r.Position)
	}
	if want := []string{"best", "tie-a", "tie-b", "loser", "new"}; !slices.Equal(got, want) {
		t.Errorf("order %v, want %v", got, want)
	}
	if want := []int{1, 2, 2, 4, 0}; !slices.Equal(places, want) {
		t.Errorf("places %v, want %v", places, want)
	}
	if !rows[0].LowData || rows[1].LowData {
		t.Error("low data should flag 5 comparisons and not 30")
	}
	if rows[1].Tied || !rows[2].Tied || rows[3].Tied {
		t.Error("only the two equal torrons are a technical tie")
	}
}

func TestRacesScoreBestTorroPerBrand(t *testing.T) {
	flavours := []*domain.ProductType{{Id: "tou"}, {Id: "solo"}, {Id: domain.ProductTypeSpecialty}}
	brands := []*domain.Brand{{Id: "a", Name: "a"}, {Id: "b", Name: "b"}, {Id: "c", Name: "c"}}
	rows := []TorroStanding{
		torro("a1", "a", "tou", 1700, 20),
		torro("a2", "a", "tou", 1650, 20),
		torro("b1", "b", "tou", 1600, 20),
		torro("c-lost", "c", "tou", 1450, 3),
		torro("c-new", "c", "tou", 1500, 0), // unvoted: must not stand in for c-lost
		torro("s1", "a", "solo", 1700, 20),
		torro("x1", "a", domain.ProductTypeSpecialty, 1800, 20),
		torro("x2", "b", domain.ProductTypeSpecialty, 1700, 20),
	}
	rankTorrons(rows)
	got := races(rows, flavours)
	if len(got) != 1 || got[0].Flavour.Id != "tou" {
		t.Fatalf("want only the tou race, got %d", len(got))
	}
	var winners []string
	var points []int
	for _, e := range got[0].Entries {
		winners, points = append(winners, e.Torro.Id), append(points, e.Points)
	}
	if want := []string{"a1", "b1", "c-lost"}; !slices.Equal(winners, want) {
		t.Errorf("entries %v, want %v", winners, want)
	}
	if want := []int{25, 18, 15}; !slices.Equal(points, want) {
		t.Errorf("points %v, want %v", points, want)
	}

	table := racePointsTable(got, brands)
	if len(table) != 3 || table[0].Brand.Id != "a" || table[0].Points != 25 || table[0].Races[0].Torro != "a1" {
		t.Errorf("unexpected points table %+v", table)
	}
	if table[0].LowData || !table[2].LowData {
		t.Error("low data should follow the scoring torrons' comparisons")
	}
}

func TestMarkFameGaps(t *testing.T) {
	brand := func(id string, position int) BrandStanding {
		return BrandStanding{Score: Score{Position: position}, Brand: &domain.Brand{Id: id}}
	}
	brands := []BrandStanding{brand("famous", 1), brand("fair", 2), brand("unraced", 9), brand("unliked", 0)}
	markFameGaps(brands, []BrandPoints{
		{Position: 6, Brand: &domain.Brand{Id: "famous"}},
		{Position: 6, Brand: &domain.Brand{Id: "fair"}},
		{Position: 1, Brand: &domain.Brand{Id: "unliked"}},
	})
	for i, want := range []bool{true, false, false, false} {
		if brands[i].FameGap != want {
			t.Errorf("%s: fame gap %v, want %v", brands[i].Brand.Id, brands[i].FameGap, want)
		}
	}
}

func TestPercentagesAddUpTo100(t *testing.T) {
	for _, tc := range []struct{ parts, want []int }{
		{[]int{1, 1, 1}, []int{34, 33, 33}},
		{[]int{2, 1, 0, 0}, []int{67, 33, 0, 0}},
		{[]int{1, 0}, []int{100, 0}},
		{[]int{5, 5, 5, 5}, []int{25, 25, 25, 25}},
	} {
		total := 0
		for _, n := range tc.parts {
			total += n
		}
		if got := percentages(tc.parts, total); !slices.Equal(got, tc.want) {
			t.Errorf("percentages(%v) = %v, want %v", tc.parts, got, tc.want)
		}
	}
}

func TestSuggest(t *testing.T) {
	menu := func(brands, flavour, all int) *Menu {
		return &Menu{
			Picks: map[domain.GameMode]int{domain.ModeBrands: brands, domain.ModeFlavour: flavour, domain.ModeAll: all},
			Flavours: []FlavourOption{
				{ProductType: &domain.ProductType{Id: "coco"}, Torrons: 10},
				{ProductType: &domain.ProductType{Id: "tou"}, Torrons: 100},
				{ProductType: &domain.ProductType{Id: "dur"}, Torrons: 130, Picks: 2},
			},
		}
	}
	for _, tc := range []struct {
		name string
		menu *Menu
		want domain.RoundContext
	}{
		{"first visit", menu(0, 0, 0), domain.RoundContext{Mode: domain.ModeBrands}},
		{"least played flavour, biggest first", menu(3, 2, 2), domain.RoundContext{Mode: domain.ModeFlavour, Flavour: "tou"}},
		{"least played mode", menu(3, 2, 1), domain.RoundContext{Mode: domain.ModeAll}},
		{"level", menu(3, 3, 3), domain.RoundContext{Mode: domain.ModeBrands}},
	} {
		if got := suggest(tc.menu); got != tc.want {
			t.Errorf("%s: got %+v, want %+v", tc.name, got, tc.want)
		}
	}
}
