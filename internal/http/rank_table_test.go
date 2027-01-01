package http

import (
	"bytes"
	"strings"
	"testing"

	"github.com/krtffl/torro/internal/domain"
)

func priced(id string, kind domain.BrandKind, cents, grams int) ProductRow {
	return ProductRow{ProductStanding: &domain.ProductStanding{Id: id, BrandKind: kind, PriceCents: &cents, PriceWeightGrams: &grams}}
}

func TestTypeFilters(t *testing.T) {
	rows := []ProductRow{
		priced("super", domain.BrandKindOwnBrand, 300, 200),     // 15 €/kg
		priced("obrador", domain.BrandKindArtisan, 1500, 300),   // 50 €/kg
		{ProductStanding: &domain.ProductStanding{Id: "nu"}},    // no price
		priced("just", domain.BrandKindMaker, 20*100/5, 1000/5), // 20 €/kg
	}
	for i := range rows {
		rows[i].Rank = i + 1
	}

	filters, shown := typeFilters("/tipus/tou", rows, "")
	if len(filters) != 4 || !filters[0].Active || len(shown) != len(rows) {
		t.Fatalf("no filter: %+v, %d rows", filters, len(shown))
	}

	for active, want := range map[string]string{"super": "super", "obrador": "obrador", "barat": "super"} {
		filters, shown = typeFilters("/tipus/tou", rows, active)
		if len(shown) != 1 || shown[0].Id != want {
			t.Errorf("%s keeps %+v, want only %s", active, shown, want)
		}
		if filters[0].Active {
			t.Errorf("%s: the all chip must not look active", active)
		}
	}
	if _, shown = typeFilters("/tipus/tou", rows, "obrador"); shown[0].Rank != 2 {
		t.Errorf("a filtered row keeps its place, got %d", shown[0].Rank)
	}
	if filters, shown = typeFilters("/tipus/tou", rows, "inventat"); !filters[0].Active || len(shown) != len(rows) {
		t.Error("an unknown filter shows everything")
	}
	// A chip that would keep every row says nothing.
	if filters, _ = typeFilters("/tipus/tou", rows[:1], ""); filters != nil {
		t.Errorf("useless filters are left out, got %+v", filters)
	}
}

func TestEntriesTableMovement(t *testing.T) {
	table := entriesTable([]LeaderboardEntry{
		{Rank: 1, WinsInTen: 5, RankChange: 2},
		{Rank: 2, WinsInTen: 5, RankChange: -1},
		{Rank: 3, WinsInTen: 5},
	}, "ca")
	for i, want := range []string{"Puja 2 llocs", "Baixa 1 lloc", ""} {
		if got := table.Rows[i].Sub; got != want {
			t.Errorf("row %d: %q, want %q", i, got, want)
		}
	}
	if got := table.Rows[0].Percent(); got != 50 {
		t.Errorf("the bar is the figure, got %d%%", got)
	}
}

// The label before the lowest price of several was fixed in Catalan, also on
// the Spanish page.
func TestRankTablePriceInTheLanguageOfThePage(t *testing.T) {
	row := RankRow{Rank: 1, Title: "Carrefour", EurPerKg: 7.5, PriceFrom: true}
	for lang, want := range map[string]string{"ca": "Des de 7,50 €/kg", "es": "Desde 7,50 €/kg"} {
		var out bytes.Buffer
		table := RankTable{Rows: []RankRow{row}, Head: rankHead(lang, "Marca")}
		if err := pageHandler(t).template.ExecuteTemplate(&out, "rank-table", table); err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(out.String(), want) {
			t.Errorf("%s: the table does not say %q", lang, want)
		}
	}
}
