package http

import (
	"net/http"
	"strings"

	"github.com/krtffl/torro/internal/logger"
)

// SearchContent is the payload of cerca.html.
type SearchContent struct {
	HX    bool
	Query string
	Rows  []SearchRow
	// Total counts every match; Rows stops at searchMax.
	Total int
}

// SearchRow is one brand or torró that matches.
type SearchRow struct {
	Title  string
	Sub    string
	Path   string
	TypeId string // empty for brands
}

const (
	searchMax = 40
	// searchMaxQuery bounds the work a single request can ask for.
	searchMaxQuery = 80
)

// search handles GET /cerca?q=: brands and torrons whose names contain every
// word typed, ignoring case and accents.
func (h *Handler) search(w http.ResponseWriter, r *http.Request) {
	query := strings.TrimSpace(r.URL.Query().Get("q"))
	if runes := []rune(query); len(runes) > searchMaxQuery {
		query = string(runes[:searchMaxQuery])
	}
	content := SearchContent{HX: isHX(r), Query: query}
	if query != "" {
		s, err := h.leagueData(r.Context())
		if err != nil {
			logger.Error("[Handler - Search] Couldn't load the catalogue. %v", err)
			h.renderErrorPage(w)
			return
		}
		content.Rows, content.Total = searchCatalogue(s, query)
	}
	h.renderPersonal(w, "cerca.html", content)
}

func searchCatalogue(s *leagueSnapshot, query string) ([]SearchRow, int) {
	words := strings.Fields(fold(query))
	if len(words) == 0 {
		return nil, 0
	}
	matches := func(text string) bool {
		text = fold(text)
		for _, w := range words {
			if !strings.Contains(text, w) {
				return false
			}
		}
		return true
	}

	var rows []SearchRow
	total := 0
	add := func(row SearchRow) {
		total++
		if len(rows) < searchMax {
			rows = append(rows, row)
		}
	}
	for _, b := range s.Brands {
		if matches(b.Name + " " + deref(b.Retailer)) {
			add(SearchRow{Title: superName(b), Sub: "Marca", Path: "/marques/" + b.Id})
		}
	}
	for _, p := range s.Products {
		kind := typeOf(p.Type, "").Singular
		if matches(p.BrandName + " " + deref(p.Retailer) + " " + p.Name + " " + kind) {
			add(SearchRow{Title: p.BrandName, Sub: p.Name, Path: "/torro/" + p.Id, TypeId: p.Type})
		}
	}
	return rows, total
}

var foldAccents = strings.NewReplacer(
	"à", "a", "á", "a", "â", "a", "ä", "a", "è", "e", "é", "e", "ê", "e", "ë", "e",
	"ì", "i", "í", "i", "î", "i", "ï", "i", "ò", "o", "ó", "o", "ô", "o", "ö", "o",
	"ù", "u", "ú", "u", "û", "u", "ü", "u", "ç", "c", "ñ", "n", "l·l", "ll", "’", "'",
)

// fold makes names comparable: lowercase and without accents.
func fold(s string) string { return foldAccents.Replace(strings.ToLower(s)) }
