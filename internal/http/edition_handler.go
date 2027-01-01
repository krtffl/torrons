package http

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"sync"
	"time"
	// Embedded zone database: the runtime image may have no /usr/share/zoneinfo.
	_ "time/tzdata"

	"github.com/krtffl/torro/internal/domain"
	"github.com/krtffl/torro/internal/logger"
)

// edition is one season's frozen ranking ("Rànquing torrons Nadal 2026").
// Year-labelled URLs are how incumbents win December searches; after the
// cutoff (the morning after Reis) the page keeps the standings as they were
// at that moment, so it stays a citable, dated reference.
type edition struct {
	Year   int
	Cutoff time.Time
	PathCa string
	PathEs string
}

var madrid = mustLoadLocation("Europe/Madrid")

func mustLoadLocation(name string) *time.Location {
	loc, err := time.LoadLocation(name)
	if err != nil {
		// Unreachable with time/tzdata embedded; a fixed CET fallback
		// keeps startup safe regardless.
		return time.FixedZone("CET", 3600)
	}
	return loc
}

var editions = []edition{
	{
		Year:   2026,
		Cutoff: time.Date(2027, time.January, 7, 0, 0, 0, 0, madrid),
		PathCa: "/ranquing-torrons-nadal-2026",
		PathEs: "/es/ranking-turrones-navidad-2026",
	},
}

// editionTopBrands caps the brand table: the edition is a summary, the full
// league lives at /marques.
const editionTopBrands = 10

// editionTopPerType is how many products each type section lists.
const editionTopPerType = 3

// EditionType is one product type's podium in an edition.
type EditionType struct {
	Id   string
	Name string
	Rows []ProductRow
	// Tie is true when the top two are within the margin of error.
	Tie bool
	// Podium is Rows as drawn.
	Podium TopCard
}

// EditionContent is the payload for edition.html.
type EditionContent struct {
	HX     bool
	Lang   string // "ca" or "es"
	Path   string
	PathCa string
	PathEs string
	Year   int
	Live   bool

	Title     string
	PageTitle string
	MetaDesc  string
	Lead      string
	AsOf      string
	AsOfISO   string
	Cutoff    string
	Duels     int

	Brands []BrandRow
	Supers []BrandRow
	Types  []EditionType
	// BrandTable and SuperTable are the same leagues as drawn.
	BrandTable RankTable
	SuperTable RankTable
	// BrandTie / SuperTie flag a technical tie at the top of each league.
	BrandTie bool
	SuperTie bool

	Share   ShareBar
	OGImage string
}

// frozenEditions caches each edition's saved standings once its cutoff has
// passed: they never change, so one load is enough.
var frozenEditions struct {
	mu    sync.Mutex
	snaps map[int]*leagueSnapshot
	// failed remembers a failed load so queued requests fail fast for a
	// few seconds instead of each retrying a slow query under the lock.
	failed map[int]time.Time
	// provisional holds standings that are right to show but not saved yet,
	// reused for a few seconds so visits don't each refit.
	provisional map[int]provisionalStandings
}

type provisionalStandings struct {
	snap *leagueSnapshot
	at   time.Time
}

const frozenRetryAfter = 10 * time.Second

// editionSaveGrace is how long after the cutoff the standings are saved. A
// vote counts by when its transaction started, so one started before the
// cutoff may commit a little after it; the first save is final and must not
// miss it. Longer than the database's 30s statement timeout.
const editionSaveGrace = time.Minute

func (h *Handler) editionData(ctx context.Context, ed edition, now time.Time) (*leagueSnapshot, bool, error) {
	if now.Before(ed.Cutoff) {
		s, err := h.leagueData(ctx)
		return s, true, err
	}
	frozenEditions.mu.Lock()
	defer frozenEditions.mu.Unlock()
	if s, ok := frozenEditions.snaps[ed.Year]; ok {
		return s, false, nil
	}
	if t, ok := frozenEditions.failed[ed.Year]; ok && now.Sub(t) < frozenRetryAfter {
		return nil, false, fmt.Errorf("edition %d: recent load failed, retrying after %s", ed.Year, frozenRetryAfter)
	}
	if p, ok := frozenEditions.provisional[ed.Year]; ok && now.Sub(p.at) < frozenRetryAfter {
		return p.snap, false, nil
	}
	loadCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
	defer cancel()
	s, saved, err := h.closedStandings(loadCtx, ed, now)
	if err != nil {
		if frozenEditions.failed == nil {
			frozenEditions.failed = map[int]time.Time{}
		}
		frozenEditions.failed[ed.Year] = now
		return nil, false, err
	}
	delete(frozenEditions.failed, ed.Year)
	if !saved {
		if frozenEditions.provisional == nil {
			frozenEditions.provisional = map[int]provisionalStandings{}
		}
		frozenEditions.provisional[ed.Year] = provisionalStandings{s, now}
		return s, false, nil
	}
	delete(frozenEditions.provisional, ed.Year)
	if frozenEditions.snaps == nil {
		frozenEditions.snaps = map[int]*leagueSnapshot{}
	}
	frozenEditions.snaps[ed.Year] = s
	return s, false, nil
}

// closedStandings returns the edition's standings at its cutoff and whether
// they are the saved, final ones. It saves them if nothing has yet, once the
// grace period is over; a failed save is retried and doesn't stop the page
// from showing them. They include every product on sale at that moment, voted
// or not, exactly like the live page: leaving some out would change brand
// averages, and so the order, at the very moment of closing.
func (h *Handler) closedStandings(ctx context.Context, ed edition, now time.Time) (*leagueSnapshot, bool, error) {
	saved, err := h.leagueRepo.EditionSnapshot(ctx, ed.Year)
	if err != nil {
		return nil, false, err
	}
	if saved == nil {
		cutoff := ed.Cutoff.UTC()
		s, err := h.loadLeagueUntil(ctx, &cutoff)
		if err != nil {
			return nil, false, err
		}
		// The last moment that counts (6 Jan, 23:59:59), so the page's data
		// date matches "fixed as it stood on 6 January".
		s.At = ed.Cutoff.Add(-time.Second)
		s.Tables = buildEditionTables(s)
		if now.Before(ed.Cutoff.Add(editionSaveGrace)) {
			return s, false, nil
		}
		data, err := json.Marshal(s)
		if err != nil {
			return nil, false, err
		}
		if err := h.leagueRepo.SaveEditionSnapshot(ctx, ed.Year, data); err != nil {
			logger.Error("[Edition %d] Couldn't save the closing standings. %v", ed.Year, err)
			return s, false, nil
		}
		// Read back: if another process saved first, its copy is the one.
		if saved, err = h.leagueRepo.EditionSnapshot(ctx, ed.Year); err != nil {
			return nil, false, err
		}
	}
	s := &leagueSnapshot{}
	if err := json.Unmarshal(saved, s); err != nil {
		return nil, false, fmt.Errorf("edition %d: reading saved standings: %w", ed.Year, err)
	}
	s.completeOlder()
	return s, true, nil
}

// completeOlder fills in what standings saved by a release without "duels won
// out of ten" lack: the type means, and each brand's best product and the
// technical ties as today's rules read them. Scores and order stay as saved.
func (s *leagueSnapshot) completeOlder() {
	if len(s.Products) == 0 || s.Products[0].TypeMean != 0 {
		return
	}
	setTypeMeans(s.Products)
	if s.Tables == nil {
		return
	}
	best := bestByBrand(s.Products)
	for _, rows := range [][]BrandRow{s.Tables.Brands, s.Tables.Supers} {
		for i := range rows {
			rows[i].Best = best[rows[i].Brand.Id]
		}
	}
	s.Tables.BrandTie, s.Tables.SuperTie = topTie(s.Tables.Brands), topTie(s.Tables.Supers)
}

// editionSaved reports whether the final standings are saved and loaded.
func editionSaved(year int) bool {
	frozenEditions.mu.Lock()
	defer frozenEditions.mu.Unlock()
	return frozenEditions.snaps[year] != nil
}

// runEditionFreezer saves each edition's standings soon after it closes,
// without waiting for a visit, so nothing deployed later can change them.
func (h *Handler) runEditionFreezer(ctx context.Context) {
	for _, ed := range editions {
		for {
			now := time.Now()
			wait := ed.Cutoff.Add(editionSaveGrace).Sub(now)
			if wait <= 0 {
				_, _, err := h.editionData(ctx, ed, now)
				if editionSaved(ed.Year) {
					break
				}
				if err != nil {
					logger.Error("[Edition %d] Couldn't load the closing standings, retrying. %v", ed.Year, err)
				}
				wait = 2 * frozenRetryAfter
			}
			select {
			case <-ctx.Done():
				return
			// Capped, so a corrected system clock is noticed.
			case <-time.After(min(wait, time.Hour)):
			}
		}
	}
}

// editionHandler serves one edition in one language.
func (h *Handler) editionHandler(ed edition, lang string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		s, live, err := h.editionData(r.Context(), ed, time.Now())
		if err != nil {
			logger.Error("[Handler - Edition %d] Couldn't load standings. %v", ed.Year, err)
			h.renderErrorPage(w)
			return
		}
		c := buildEdition(ed, lang, live, s)
		c.HX = isHX(r)

		buf := h.bpool.Get()
		defer h.bpool.Put(buf)
		if err := h.template.ExecuteTemplate(buf, "edition.html", c); err != nil {
			logger.Error("[Handler - Edition %d] Couldn't execute template. %v", ed.Year, err)
			h.renderErrorPage(w)
			return
		}
		setStaticPageCacheHeaders(w)
		buf.WriteTo(w)
	}
}

// editionTables is an edition's brand tables, ranked, and the product types
// it has sections for, in order.
type editionTables struct {
	Brands   []BrandRow
	Supers   []BrandRow
	BrandTie bool
	SuperTie bool
	Types    []string
}

func buildEditionTables(s *leagueSnapshot) *editionTables {
	t := &editionTables{
		Brands: buildBrandLeague(s.Products, s.Brands, ""),
		Supers: buildBrandLeague(s.Products, s.Brands, domain.BrandKindOwnBrand),
		Types:  slices.Clone(arenaTypes),
	}
	t.BrandTie, t.SuperTie = topTie(t.Brands), topTie(t.Supers)
	return t
}

// topTie reports whether the top two brands are too close to call.
func topTie(rows []BrandRow) bool {
	return len(rows) > 1 && !rows[0].LowData() && !rows[1].LowData() && brandsTooClose(rows[0], rows[1])
}

func buildEdition(ed edition, lang string, live bool, s *leagueSnapshot) EditionContent {
	c := EditionContent{
		Lang:   lang,
		PathCa: ed.PathCa,
		PathEs: ed.PathEs,
		Year:   ed.Year,
		Live:   live,
		Duels:  s.Duels,
	}
	es := lang == "es"
	if es {
		c.Path = ed.PathEs
		c.AsOf = formatSpanishDate(s.At.In(madrid))
		c.Cutoff = formatSpanishDate(ed.Cutoff.Add(-time.Hour).In(madrid))
	} else {
		c.Path = ed.PathCa
		c.AsOf = formatCatalanDate(s.At.In(madrid))
		c.Cutoff = formatCatalanDate(ed.Cutoff.Add(-time.Hour).In(madrid))
	}
	c.AsOfISO = s.At.In(madrid).Format("2006-01-02")

	tables := s.Tables
	if tables == nil {
		tables = buildEditionTables(s)
	}
	c.Brands, c.BrandTie = tables.Brands, tables.BrandTie
	if len(c.Brands) > editionTopBrands {
		c.Brands = c.Brands[:editionTopBrands]
	}
	c.Supers, c.SuperTie = tables.Supers, tables.SuperTie
	c.BrandTable = brandTable(c.Brands, lang)
	c.SuperTable = brandTable(c.Supers, lang)

	for _, id := range tables.Types {
		t := s.productType(id)
		if t == nil {
			continue
		}
		rows := s.ofType(id)
		if len(rows) == 0 {
			continue
		}
		et := EditionType{Id: id, Name: typeOf(id, t.NameCa).Singular}
		if es {
			et.Name = shortName(t.NameEs)
		}
		et.Tie = len(rows) > 1 && !rows[0].LowData() && !rows[1].LowData() && tooClose(rows[0].ProductStanding, rows[1].ProductStanding)
		if len(rows) > editionTopPerType {
			rows = rows[:editionTopPerType]
		}
		et.Rows = rows
		et.Podium = editionPodium(et, es)
		c.Types = append(c.Types, et)
	}

	if es {
		c.Title = fmt.Sprintf("Ranking de turrones Navidad %d", ed.Year)
		c.PageTitle = fmt.Sprintf("Mejor turrón %d: ranking de marcas y supermercados por votos", ed.Year)
		c.MetaDesc = fmt.Sprintf("El mejor turrón de la Navidad %d según los duelos de la comunidad entre marcas: Hacendado (Mercadona), Lidl, Carrefour, Vicens, El Almendro, 1880 y más, con el precio por kilo.", ed.Year)
	} else {
		c.Title = fmt.Sprintf("Rànquing de torrons Nadal %d", ed.Year)
		c.PageTitle = fmt.Sprintf("Millor torró %d: rànquing de marques i supermercats per vots", ed.Year)
		c.MetaDesc = fmt.Sprintf("El millor torró del Nadal %d segons els duels de la comunitat: marques de fabricant i de supermercat (Hacendado, Lidl, Carrefour, Vicens, El Almendro, 1880...) cara a cara, amb el preu per quilo.", ed.Year)
	}
	c.Lead = editionLead(c, es)
	c.Share = ShareBar{URL: siteBaseURL + c.Path, Lang: lang}
	c.OGImage = fmt.Sprintf("/public/assets/og/nadal-%d-%s.png?v=3", ed.Year, lang)
	if !live {
		// The live card says when voting closes.
		c.OGImage = fmt.Sprintf("/public/assets/og/nadal-%d-%s-tancada.png", ed.Year, lang)
	}
	switch {
	case es && live:
		c.Share.Text = fmt.Sprintf("Ranking de turrones Navidad %d: Mercadona, Lidl, Vicens, El Almendro... Vota antes de Reyes", ed.Year)
	case es:
		c.Share.Text = fmt.Sprintf("Los mejores turrones de Navidad %d, según %s duelos", ed.Year, thousands(s.Duels))
	case live:
		c.Share.Text = fmt.Sprintf("Rànquing de torrons Nadal %d: totes les marques, cara a cara. Vota abans de Reis", ed.Year)
	default:
		c.Share.Text = fmt.Sprintf("Els millors torrons de Nadal %d, segons %s duels", ed.Year, thousands(s.Duels))
	}
	return c
}

func editionPodium(t EditionType, es bool) TopCard {
	card := TopCard{Title: "Millor " + lowerFirst(t.Name), TypeId: t.Id, Path: "/tipus/" + t.Id, More: "Rànquing complet"}
	if es {
		card.Title, card.More = "Mejor "+lowerFirst(t.Name), "Ranking completo"
	}
	switch {
	case t.Tie && es:
		card.Tie = "Empate técnico"
	case t.Tie:
		card.Tie = "Empat tècnic"
	}
	for _, p := range t.Rows {
		card.Rows = append(card.Rows, TopRow{
			Title: p.BrandName, Sub: p.Name, Path: "/torro/" + p.Id,
			Wins: p.WinsInTen(), Provisional: p.LowData(),
		})
	}
	return card
}

// editionLead is the direct answer the page opens with: the best brand and
// the best supermarket torró, or an honest "too close to call".
// superName names an own-brand by its retailer, adding the label only
// when it differs ("Mercadona (Hacendado)", but just "El Corte Inglés").
func superName(b *domain.Brand) string {
	r := deref(b.Retailer)
	if r == "" || r == b.Name {
		return b.Name
	}
	return fmt.Sprintf("%s (%s)", r, b.Name)
}

func editionLead(c EditionContent, es bool) string {
	if len(c.Brands) == 0 || c.Brands[0].LowData() {
		switch {
		case es && !c.Live:
			return "La edición se cerró sin suficientes duelos para declarar un ganador."
		case !c.Live:
			return "L'edició es va tancar sense prou duels per declarar cap guanyador."
		case es:
			return "Todavía no hay suficientes duelos para declarar un ganador: cada voto cuenta."
		}
		return notEnoughVotes
	}
	top := c.Brands[0]
	var lead string
	switch {
	case c.BrandTie && es:
		lead = fmt.Sprintf("%s y %s están en empate técnico como mejor marca de turrón.", top.Brand.Name, c.Brands[1].Brand.Name)
	case c.BrandTie:
		lead = fmt.Sprintf("%s i %s estan en empat tècnic com a millor marca de torró.", top.Brand.Name, c.Brands[1].Brand.Name)
	case es:
		lead = fmt.Sprintf("La marca de turrón mejor valorada es %s.", top.Brand.Name)
	default:
		lead = fmt.Sprintf("La marca de torró més ben valorada és %s.", top.Brand.Name)
	}
	if len(c.Supers) > 0 && !c.Supers[0].LowData() {
		sup := c.Supers[0]
		switch {
		case c.SuperTie && es:
			lead += fmt.Sprintf(" Entre los supermercados hay empate técnico entre %s y %s.",
				superName(sup.Brand), superName(c.Supers[1].Brand))
		case c.SuperTie:
			lead += fmt.Sprintf(" Entre els supermercats hi ha empat tècnic entre %s i %s.",
				superName(sup.Brand), superName(c.Supers[1].Brand))
		case es:
			lead += fmt.Sprintf(" El mejor turrón de supermercado es el de %s.", superName(sup.Brand))
		default:
			lead += fmt.Sprintf(" El millor torró de supermercat és el de %s.", superName(sup.Brand))
		}
	}
	return lead
}
