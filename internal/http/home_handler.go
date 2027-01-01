package http

import (
	"context"
	"fmt"
	"math/rand/v2"
	"net/http"
	"time"

	"github.com/krtffl/torro/internal/domain"
	"github.com/krtffl/torro/internal/logger"
)

// homeTopN is how many places each "who is winning" card shows.
const homeTopN = 3

// homeTopTypes are the two types everybody knows, shown next to the
// supermarkets.
var homeTopTypes = []string{"tou", "dur"}

// HomeContent is the payload of index.html.
type HomeContent struct {
	HX bool
	// Duel is nil when none could be drawn; the page then links to /vota.
	Duel *Duel

	Torrons int
	Brands  int

	Season  Season
	Results *SeasonResults
	Tops    []TopCard
	Types   []TypeTile
}

// Season is the band that says when the ranking closes, or where the last
// one can be read.
type Season struct {
	Title string
	Text  string
	// Path links to a closed edition; empty while voting is open.
	Path string
}

// TopCard is one podium on the home page.
type TopCard struct {
	Title string
	// Tie labels a technical tie at the top, "" when there is none.
	Tie    string
	TypeId string
	Rows   []TopRow
	Path   string
	More   string
}

// TopRow is one place in a TopCard.
type TopRow struct {
	Title       string
	Sub         string
	Path        string
	Wins        float64
	Provisional bool
}

// TypeTile links to one type of torró.
type TypeTile struct {
	Id    string
	Name  string
	Count int
	Path  string
}

// SeasonResults replaces the opening of the home page from the day after
// Reis until the end of January.
type SeasonResults struct {
	Year    int
	Path    string
	Duels   int
	First   SeasonWinner
	Others  []SeasonWinner
	AllPath string
	AllText string
	Share   ShareBar
}

// SeasonWinner is one closed podium's first place: two names when it is a
// technical tie.
type SeasonWinner struct {
	Title  string
	TypeId string
	Path   string
	Names  []TopRow
}

// index handles GET /: a duel to vote on, then what the votes say so far.
func (h *Handler) index(w http.ResponseWriter, r *http.Request) {
	logger.Info("[Handler - Index] Incoming request")

	content := h.homeContent(r.Context(), time.Now())
	content.HX = isHX(r)

	buf := h.bpool.Get()
	defer h.bpool.Put(buf)
	if err := h.template.ExecuteTemplate(buf, "index.html", content); err != nil {
		logger.Error("[Handler - Index] Couldn't execute template. %v", err)
		h.renderErrorPage(w)
		return
	}
	// The duel is drawn for this visitor, so no shared cache may keep it.
	w.Header().Set("Cache-Control", "private, no-cache")
	w.Header().Set("Vary", "HX-Request")
	buf.WriteTo(w)
}

// homeContent gathers the home page. Each part is optional: a failed query
// leaves its section out instead of taking the front page down.
func (h *Handler) homeContent(ctx context.Context, now time.Time) HomeContent {
	var c HomeContent
	s, err := h.leagueData(ctx)
	if err != nil {
		logger.Error("[Handler - Index] Couldn't load standings. %v", err)
		s = &leagueSnapshot{}
	}
	c.Torrons, c.Brands = len(s.Products), len(s.Brands)
	c.Tops = homeTops(s)
	c.Types = typeTiles(s)

	ed := editions[len(editions)-1]
	c.Season = seasonBand(ed, now)
	resultsEnd := time.Date(ed.Year+1, time.February, 1, 0, 0, 0, 0, madrid)
	if !now.Before(ed.Cutoff) && now.Before(resultsEnd) {
		if frozen, _, err := h.editionData(ctx, ed, now); err != nil {
			logger.Error("[Handler - Index] Couldn't load the closed edition. %v", err)
		} else {
			c.Results = seasonResults(ed, frozen)
		}
	}
	if c.Results == nil {
		c.Duel = h.homeDuel(ctx)
	}
	return c
}

func (h *Handler) homeDuel(ctx context.Context) *Duel {
	class := pickQuickVoteArena("", rand.IntN)
	p, err := h.pairingRepo.GetRandomForUser(ctx, class, "", GetUserIDFromContext(ctx))
	if err != nil {
		logger.Error("[Handler - Index] Couldn't draw a duel from %s. %v", class, err)
		return nil
	}
	d, err := h.loadDuel(ctx, p)
	if err != nil {
		logger.Error("[Handler - Index] Couldn't load the duel. %v", err)
		return nil
	}
	return d
}

// seasonBand counts down to the edition's last day, in Madrid's calendar.
func seasonBand(ed edition, now time.Time) Season {
	if !now.Before(ed.Cutoff) {
		return Season{
			Title: fmt.Sprintf("Mira qui va guanyar el Nadal %d", ed.Year),
			Text:  fmt.Sprintf("El rànquing de Nadal %d ja està tancat.", ed.Year),
			Path:  ed.PathCa,
		}
	}
	last := ed.Cutoff.In(madrid).AddDate(0, 0, -1)
	title := "Avui és l'últim dia per votar"
	switch days := calendarDays(now.In(madrid), last); {
	case days == 1:
		title = "Falta 1 dia per saber qui guanya"
	case days > 1:
		title = fmt.Sprintf("Falten %d dies per saber qui guanya", days)
	}
	return Season{
		Title: title,
		Text:  fmt.Sprintf("El rànquing de Nadal %d es tanca el 6 de gener a les 23.59.", ed.Year),
	}
}

// calendarDays counts midnights between two dates, whatever the clock says.
func calendarDays(from, to time.Time) int {
	day := func(t time.Time) time.Time {
		return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC)
	}
	return int(day(to).Sub(day(from)).Hours() / 24)
}

func homeTops(s *leagueSnapshot) []TopCard {
	var cards []TopCard
	if supers := buildBrandLeague(s.Products, s.Brands, domain.BrandKindOwnBrand); len(supers) > 0 && supers[0].Duels > 0 {
		card := TopCard{Title: "El millor supermercat", Path: "/supermercats", More: "Tots els supermercats"}
		for _, b := range supers[:min(homeTopN, len(supers))] {
			card.Rows = append(card.Rows, TopRow{
				Title: superName(b.Brand), Path: "/marques/" + b.Brand.Id,
				Wins: b.WinsInTen(), Provisional: b.LowData(),
			})
		}
		cards = append(cards, card)
	}
	for _, id := range homeTopTypes {
		rows := s.ofType(id)
		if len(rows) == 0 || rows[0].Duels == 0 {
			continue
		}
		t := typeOf(id, "")
		card := TopCard{
			Title: "El millor " + lowerFirst(t.Singular), TypeId: id, Path: "/tipus/" + id,
			More: fmt.Sprintf("Els %d %s", len(rows), lowerFirst(t.Plural)),
		}
		for _, p := range rows[:min(homeTopN, len(rows))] {
			card.Rows = append(card.Rows, TopRow{
				Title: p.BrandName, Sub: p.Name, Path: "/torro/" + p.Id,
				Wins: p.WinsInTen(), Provisional: p.LowData(),
			})
		}
		cards = append(cards, card)
	}
	return cards
}

// typeTiles lists every type in catalogue order. The author's specials have
// no ranking, so their tile goes straight to a duel.
func typeTiles(s *leagueSnapshot) []TypeTile {
	count := map[string]int{}
	for _, p := range s.Products {
		count[p.Type]++
	}
	var tiles []TypeTile
	for _, t := range s.Types {
		if count[t.Id] == 0 {
			continue
		}
		tile := TypeTile{Id: t.Id, Name: typeOf(t.Id, t.NameCa).Label, Count: count[t.Id], Path: "/tipus/" + t.Id}
		if t.Id == domain.ProductTypeSpecialty {
			tile.Path = "/classes/" + duelClass(t.Id) + "/vote"
		}
		tiles = append(tiles, tile)
	}
	return tiles
}

// seasonResults reads the winners off a closed edition. Podiums with too few
// duels to name one are left out; nil means there is nothing to announce.
func seasonResults(ed edition, s *leagueSnapshot) *SeasonResults {
	c := buildEdition(ed, "ca", false, s)
	var winners []SeasonWinner
	for _, t := range c.Types {
		if t.Rows[0].LowData() {
			continue
		}
		var names []TopRow
		for _, p := range t.Rows[:tied(t.Tie)] {
			names = append(names, TopRow{Title: p.BrandName + ", " + p.Name, Path: "/torro/" + p.Id})
		}
		title := "Millor " + lowerFirst(typeOf(t.Id, t.Name).Singular)
		winners = append(winners, newSeasonWinner(title, t.Id, "/tipus/"+t.Id, names))
	}
	if len(winners) == 0 {
		return nil
	}
	r := &SeasonResults{Year: ed.Year, Path: ed.PathCa, Duels: c.Duels, First: winners[0], Others: winners[1:], Share: c.Share}
	if len(c.Supers) > 0 && !c.Supers[0].LowData() {
		var names []TopRow
		for _, b := range c.Supers[:tied(c.SuperTie)] {
			names = append(names, TopRow{Title: superName(b.Brand), Path: "/marques/" + b.Brand.Id})
		}
		win := newSeasonWinner("Millor supermercat", "", "/supermercats", names)
		r.Others = append([]SeasonWinner{win}, r.Others...)
	}
	first := r.First.TypeId
	r.AllPath = "/tipus/" + first
	r.AllText = fmt.Sprintf("Mira els %d %s", len(s.ofType(first)), lowerFirst(typeOf(first, "").Plural))
	return r
}

func tied(tie bool) int {
	if tie {
		return 2
	}
	return 1
}

// newSeasonWinner links to the winner, or to the whole ranking on a tie.
func newSeasonWinner(title, typeId, rankingPath string, names []TopRow) SeasonWinner {
	w := SeasonWinner{Title: title, TypeId: typeId, Path: names[0].Path, Names: names}
	if len(names) > 1 {
		w.Title += " (empat tècnic)"
		w.Path = rankingPath
	}
	return w
}
