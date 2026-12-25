package http

import (
	"fmt"
	"math"
	"sort"

	"github.com/krtffl/torro/internal/domain"
)

// RankTable is a ranking as the "rank-table" partial draws it: place, name, a
// bar with the duels won out of ten, price and duels. Products and brands,
// in Catalan or Spanish, all go through it.
type RankTable struct {
	Rows []RankRow
	Head RankHead
}

// RankHead holds the column titles, and the strings of the "show more"
// button. A column with an empty title is left out.
type RankHead struct {
	Place, Name, Wins, Price, Duels string
	Provisional, NoPrice, More      string
	PriceFrom                       string // "from", before the lowest price of several
	// Unit and Units follow the duels on phones, where the title is gone.
	Unit, Units string
}

// RankRow is one line of a RankTable.
type RankRow struct {
	Rank        int
	Title       string
	Sub         string
	Path        string
	Wins        float64
	Provisional bool
	EurPerKg    float64
	// PriceFrom marks EurPerKg as the lowest of several ("des de").
	PriceFrom bool
	Duels     int
}

// Percent is the length of the bar.
func (r RankRow) Percent() int { return int(math.Round(r.Wins * 10)) }

// Percent is the length of the bar.
func (r TopRow) Percent() int { return int(math.Round(r.Wins * 10)) }

func rankHead(lang, name string) RankHead {
	if lang == "es" {
		return RankHead{
			Place: "Puesto", Name: name, Wins: "Duelos que ganaría, de cada 10", Price: "Precio", Duels: "Duelos hechos",
			Provisional: "Provisional", NoPrice: "Sin precio", PriceFrom: "Desde", More: "Muestra los %d que faltan",
			Unit: "duelo", Units: "duelos",
		}
	}
	return RankHead{
		Place: "Lloc", Name: name, Wins: "Duels que guanyaria, de cada 10", Price: "Preu", Duels: "Duels fets",
		Provisional: "Provisional", NoPrice: "Sense preu", PriceFrom: "Des de", More: "Mostra els %d que falten",
		Unit: "duel", Units: "duels",
	}
}

func productRow(p ProductRow) RankRow {
	return RankRow{
		Rank: p.Rank, Title: p.BrandName, Sub: p.Name, Path: "/torro/" + p.Id,
		Wins: p.WinsInTen(), Provisional: p.LowData(), EurPerKg: p.EurPerKg(), Duels: p.Duels,
	}
}

func productTable(rows []ProductRow) RankTable {
	t := RankTable{Head: rankHead("ca", "Torró")}
	for _, p := range rows {
		t.Rows = append(t.Rows, productRow(p))
	}
	return t
}

// unrankedTable lists products in the order given, without places: for lists
// whose products don't compete with each other.
func unrankedTable(rows []ProductRow) RankTable {
	t := productTable(rows)
	t.Head.Place = ""
	return t
}

func brandTable(rows []BrandRow, lang string) RankTable {
	t := RankTable{Head: rankHead(lang, "Marca")}
	best := "El millor: %s"
	if lang == "es" {
		best = "El mejor: %s"
	}
	for _, b := range rows {
		row := RankRow{
			Rank: b.Rank, Title: superName(b.Brand), Path: "/marques/" + b.Brand.Id,
			Wins: b.WinsInTen(), Provisional: b.LowData(), EurPerKg: b.CheapestEurPerKg, PriceFrom: true, Duels: b.Duels,
		}
		// A few duels are not enough to name a brand's best.
		if b.Best != nil && b.Best.Duels >= lowDataDuels {
			row.Sub = fmt.Sprintf(best, b.Best.Name)
		}
		t.Rows = append(t.Rows, row)
	}
	return t
}

// brandProducts ranks one brand's products by how they do within their own
// type, so a chocolate bar and a turrón de Jijona can share a list.
func brandProducts(s *leagueSnapshot, brand string) []ProductRow {
	return byWins(filterProducts(s.Products, func(p *domain.ProductStanding) bool { return p.Brand == brand }))
}

// byWins ranks products of several types by how they do within their own.
func byWins(rows []ProductRow) []ProductRow {
	sort.SliceStable(rows, func(i, j int) bool { return rows[i].WinsInTen() > rows[j].WinsInTen() })
	for i := range rows {
		rows[i].Rank = i + 1
	}
	return rows
}

// brandProductTable titles each row with the product and says its type and
// place in that type.
func brandProductTable(s *leagueSnapshot, rows []ProductRow) RankTable {
	t := RankTable{Head: rankHead("ca", "Torró")}
	place, of := map[string]int{}, map[string]int{}
	for _, p := range s.Products {
		of[p.Type]++
		place[p.Id] = of[p.Type]
	}
	for _, p := range rows {
		row := productRow(p)
		row.Title, row.Sub = p.Name, typeOf(p.Type, "").Singular
		if isArenaType(p.Type) && !p.LowData() {
			row.Sub += fmt.Sprintf(", %s de %d", ordinal(place[p.Id]), of[p.Type])
		}
		t.Rows = append(t.Rows, row)
	}
	return t
}

// Filter is one chip over a ranking.
type Filter struct {
	Name   string
	Path   string
	Active bool
}

// cheapEurPerKg is the ceiling of the "less than" filter.
const cheapEurPerKg = 20

// typeFilters builds the chips of a type ranking and the rows the active one
// keeps. A chip that would show nothing, or everything, is left out. Rows
// keep their place in the full ranking.
func typeFilters(path string, rows []ProductRow, active string) ([]Filter, []ProductRow) {
	options := []struct {
		id, name string
		keep     func(ProductRow) bool
	}{
		{"super", "De supermercat", func(p ProductRow) bool { return p.BrandKind == domain.BrandKindOwnBrand }},
		{"obrador", "D'obrador", func(p ProductRow) bool { return p.BrandKind == domain.BrandKindArtisan }},
		{"barat", fmt.Sprintf("Menys de %d €/kg", cheapEurPerKg), func(p ProductRow) bool {
			return p.HasPrice() && p.EurPerKg() < cheapEurPerKg
		}},
	}

	all := Filter{Name: fmt.Sprintf("Els %d", len(rows)), Path: path, Active: true}
	filters, shown := []Filter{all}, rows
	for _, o := range options {
		var kept []ProductRow
		for _, p := range rows {
			if o.keep(p) {
				kept = append(kept, p)
			}
		}
		if len(kept) == 0 || len(kept) == len(rows) {
			continue
		}
		f := Filter{Name: o.name, Path: path + "?nomes=" + o.id, Active: o.id == active}
		if f.Active {
			filters[0].Active = false
			shown = kept
		}
		filters = append(filters, f)
	}
	if len(filters) == 1 {
		return nil, rows
	}
	return filters, shown
}

// leagueFilters links the brand leagues to each other.
func leagueFilters(current string) []Filter {
	filters := []Filter{
		{Name: "Totes les marques", Path: "/marques"},
		{Name: "De supermercat", Path: "/supermercats"},
	}
	for i := range filters {
		filters[i].Active = filters[i].Path == current
	}
	ed := editions[len(editions)-1]
	return append(filters, Filter{Name: fmt.Sprintf("Nadal %d", ed.Year), Path: ed.PathCa})
}

// feminineOrdinal writes a Catalan feminine ordinal, for brands: 1a, 2a, 3a...
func feminineOrdinal(n int) string { return fmt.Sprintf("%da", n) }
