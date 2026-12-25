package http

import (
	"fmt"
	"html/template"
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"

	"github.com/krtffl/torro/internal/domain"
	"github.com/krtffl/torro/internal/logger"
)

// arenaTypes are the like-for-like product types that have a brand arena
// and therefore an indexable /tipus/{id} ranking. The default is the first
// catalogue wave; at boot SetArenaTypes replaces it with the arena classes in
// the database, so a migration that adds an arena needs no code change.
var arenaTypes = []string{"tou", "dur", "rovell-cremat", "xocolata-crocant", "guirlatxe"}

// SetArenaTypes sets the like-for-like arena types, in display order. Call it
// once at start-up, before the server accepts requests. The creative
// "especialitat" arena is a duel, not a like-for-like comparison, so it never
// counts toward brand scores or gets a type ranking.
func SetArenaTypes(types []string) {
	out := make([]string, 0, len(types))
	for _, t := range types {
		if t != "" && t != domain.ProductTypeSpecialty {
			out = append(out, t)
		}
	}
	if len(out) > 0 {
		arenaTypes = out
	}
}

func isArenaType(t string) bool {
	for _, a := range arenaTypes {
		if a == t {
			return true
		}
	}
	return false
}

// TypeLink is a cross-link to one type ranking.
type TypeLink struct {
	Id     string
	Name   string
	Leader *domain.ProductStanding
	Count  int
}

// LeagueContent is the payload for marques.html. Kind selects the block:
// "league" (/marques), "supermarkets" (/supermercats), "brand"
// (/marques/{id}) or "type" (/tipus/{id}).
type LeagueContent struct {
	HX        bool
	Kind      string
	Path      string
	Eyebrow   string
	Title     string
	PageTitle string
	MetaDesc  string
	Lead      string
	Note      string // caveat under the table of a flavour page

	Brands   []BrandRow
	Products []ProductRow
	Brand    *domain.Brand
	BrandRow *BrandRow
	Type     *domain.ProductType
	Types    []TypeLink

	UpdatedAt    string
	UpdatedAtISO string

	// VoteURL is the page's call to action: straight into a duel.
	VoteURL string
	Share   ShareBar
	// OGImage is the link-preview card path (public/assets/og/).
	OGImage string
}

// ShareBar feeds the "share-bar" partial (share.html).
type ShareBar struct {
	Text string
	URL  string // absolute
	Lang string
}

// Share intents, built here rather than in the template: html/template
// would escape the percent signs of an already-escaped query again.
// template.URL is safe because every dynamic part goes through
// queryComponent and the hosts are fixed.

// LowerText is the share message in the site's all-lowercase voice
// (brand trait, style guide v2). Every share surface goes through it.
func (s ShareBar) LowerText() string { return strings.ToLower(s.Text) }

func (s ShareBar) WhatsApp() template.URL {
	return template.URL("https://wa.me/?text=" + queryComponent(s.LowerText()+" "+withVia(s.URL, "whatsapp")))
}

func (s ShareBar) Telegram() template.URL {
	return template.URL("https://t.me/share/url?url=" + queryComponent(withVia(s.URL, "telegram")) + "&text=" + queryComponent(s.LowerText()))
}

func (s ShareBar) X() template.URL {
	return template.URL("https://x.com/intent/post?text=" + queryComponent(s.LowerText()) + "&url=" + queryComponent(withVia(s.URL, "x")))
}

// CopyURL and NativeURL are the links behind the copy button and the phone's
// own share menu.
func (s ShareBar) CopyURL() string   { return withVia(s.URL, "copy") }
func (s ShareBar) NativeURL() string { return withVia(s.URL, "share-menu") }

func (h *Handler) typeLinks(s *leagueSnapshot) []TypeLink {
	var links []TypeLink
	for _, id := range arenaTypes {
		t := s.productType(id)
		if t == nil {
			continue
		}
		rows := filterProducts(s.Products, func(p *domain.ProductStanding) bool { return p.Type == id })
		link := TypeLink{Id: id, Name: shortName(t.NameCa), Count: len(rows)}
		if len(rows) > 0 {
			link.Leader = rows[0].ProductStanding
		}
		links = append(links, link)
	}
	return links
}

func (h *Handler) renderLeague(w http.ResponseWriter, r *http.Request, c LeagueContent, s *leagueSnapshot) {
	c.HX = isHX(r)
	if c.OGImage == "" {
		c.OGImage = "/public/assets/og/marques.png?v=2"
	}
	if c.VoteURL == "" {
		c.VoteURL = "/vota"
	}
	c.Share.URL = siteBaseURL + c.Path
	c.Share.Lang = "ca"
	c.UpdatedAt = formatCatalanDate(s.At)
	c.UpdatedAtISO = s.At.Format("2006-01-02")

	buf := h.bpool.Get()
	defer h.bpool.Put(buf)
	if err := h.template.ExecuteTemplate(buf, "marques.html", c); err != nil {
		logger.Error("[Handler - League] Couldn't execute template for %s. %v", c.Path, err)
		h.renderErrorPage(w)
		return
	}
	setStaticPageCacheHeaders(w)
	buf.WriteTo(w)
}

// brandLeague handles GET /marques: every brand, ranked.
func (h *Handler) brandLeague(w http.ResponseWriter, r *http.Request) {
	s, err := h.leagueData(r.Context())
	if err != nil {
		logger.Error("[Handler - BrandLeague] Couldn't load league. %v", err)
		h.renderErrorPage(w)
		return
	}
	league := buildBrandLeague(s.Products, s.Brands, "")
	lead := "La lliga de marques arrencarà amb els primers vots."
	if len(league) > 0 && league[0].LowData() {
		lead = notEnoughVotes
	} else if len(league) > 1 && !league[1].LowData() && brandsTooClose(league[0], league[1]) {
		lead = fmt.Sprintf("Ara mateix %s i %s estan en empat tècnic al capdamunt de la lliga de marques: la diferència (%.0f contra %.0f) és dins del marge d'error.",
			league[0].Brand.Name, league[1].Brand.Name, league[0].Score, league[1].Score)
	} else if len(league) > 0 {
		top := league[0]
		lead = fmt.Sprintf("Ara mateix la marca de torró més ben valorada és %s, amb una puntuació mitjana de %.0f en %d duels entre torrons del mateix tipus.",
			top.Brand.Name, top.Score, top.Duels)
	}
	h.renderLeague(w, r, LeagueContent{
		Kind:      "league",
		Share:     ShareBar{Text: "Quina és la millor marca de torró? Totes les marques, a cegues i cara a cara"},
		Path:      "/marques",
		Eyebrow:   "Lliga de marques",
		Title:     fmt.Sprintf("Rànquing de marques de torró %d", seasonYear()),
		PageTitle: fmt.Sprintf("Millors marques de torró %d: rànquing per vots", seasonYear()),
		MetaDesc:  "Quina marca de torró és millor? Fabricants i marques de supermercat (Hacendado, Lidl, Carrefour, Vicens, El Almendro, 1880...) comparats en duels cara a cara entre torrons del mateix tipus.",
		Lead:      lead,
		Brands:    league,
		Types:     h.typeLinks(s),
	}, s)
}

// supermarketLeague handles GET /supermercats: own-brands only.
func (h *Handler) supermarketLeague(w http.ResponseWriter, r *http.Request) {
	s, err := h.leagueData(r.Context())
	if err != nil {
		logger.Error("[Handler - SupermarketLeague] Couldn't load league. %v", err)
		h.renderErrorPage(w)
		return
	}
	league := buildBrandLeague(s.Products, s.Brands, domain.BrandKindOwnBrand)
	lead := "La lliga dels supermercats arrencarà amb els primers vots."
	if len(league) > 0 && league[0].LowData() {
		lead = notEnoughVotes
	} else if len(league) > 1 && !league[1].LowData() && brandsTooClose(league[0], league[1]) {
		lead = fmt.Sprintf("Ara mateix és un empat tècnic entre %s i %s: la diferència és dins del marge d'error.",
			superName(league[0].Brand), superName(league[1].Brand))
	} else if len(league) > 0 {
		top := league[0]
		lead = fmt.Sprintf("Ara mateix el millor torró de supermercat és el de %s, amb una puntuació mitjana de %.0f en %d duels.",
			superName(top.Brand), top.Score, top.Duels)
	}
	h.renderLeague(w, r, LeagueContent{
		Kind:      "supermarkets",
		OGImage:   "/public/assets/og/supermercats.png?v=2",
		Share:     ShareBar{Text: "Quin és el millor torró de supermercat? Mercadona, Lidl, Carrefour, Dia... a cegues"},
		Path:      "/supermercats",
		Eyebrow:   "Lliga dels supers",
		Title:     fmt.Sprintf("El millor torró de supermercat %d", seasonYear()),
		PageTitle: fmt.Sprintf("Millor torró de supermercat %d: Mercadona, Lidl, Carrefour...", seasonYear()),
		MetaDesc:  "Quin és el millor torró de supermercat? Hacendado (Mercadona), Favorina (Lidl), Carrefour, Dia, Aldi, Alcampo i El Corte Inglés, comparats per vots, amb el preu per quilo i qui els fabrica.",
		Lead:      lead,
		Brands:    league,
		Types:     h.typeLinks(s),
	}, s)
}

// brandPage handles GET /marques/{id}.
func (h *Handler) brandPage(w http.ResponseWriter, r *http.Request) {
	s, err := h.leagueData(r.Context())
	if err != nil {
		logger.Error("[Handler - BrandPage] Couldn't load league. %v", err)
		h.renderErrorPage(w)
		return
	}
	b := s.brand(chi.URLParam(r, "id"))
	if b == nil {
		h.notFound(w, r)
		return
	}

	var row *BrandRow
	for _, br := range buildBrandLeague(s.Products, s.Brands, "") {
		if br.Brand.Id == b.Id {
			br := br
			row = &br
			break
		}
	}
	products := filterProducts(s.Products, func(p *domain.ProductStanding) bool { return p.Brand == b.Id })

	lead := fmt.Sprintf("%s té %d torrons al Torrorèndum.", b.Name, len(products))
	if row != nil && !row.LowData() {
		lead = fmt.Sprintf("%s és la marca número %d de %d a la lliga de marques, amb una puntuació mitjana de %.0f. El seu torró més ben valorat és %s.",
			b.Name, row.Rank, len(buildBrandLeague(s.Products, s.Brands, "")), row.Score, row.Best.Name)
	}
	what := "Torrons"
	if b.IsOwnBrand() {
		what = "Torrons de " + deref(b.Retailer)
	}
	h.renderLeague(w, r, LeagueContent{
		Kind:      "brand",
		Share:     ShareBar{Text: fmt.Sprintf("Com queda %s contra les altres marques de torró?", b.Name)},
		Path:      "/marques/" + b.Id,
		Eyebrow:   "Marca",
		Title:     fmt.Sprintf("%s: %s, per vots", b.Name, lowerFirst(what)),
		PageTitle: fmt.Sprintf("%s %s: quin és el millor? Rànquing %d", what, b.Name, seasonYear()),
		MetaDesc:  fmt.Sprintf("Tots els torrons de %s ordenats per vots de la comunitat, amb preu per quilo i com queden contra les altres marques.", b.Name),
		Lead:      lead,
		Brand:     b,
		BrandRow:  row,
		Products:  products,
		Types:     h.typeLinks(s),
	}, s)
}

// typePage handles GET /tipus/{id}: one product type across every brand.
func (h *Handler) typePage(w http.ResponseWriter, r *http.Request) {
	s, err := h.leagueData(r.Context())
	if err != nil {
		logger.Error("[Handler - TypePage] Couldn't load league. %v", err)
		h.renderErrorPage(w)
		return
	}
	t := s.productType(chi.URLParam(r, "id"))
	if t == nil || t.Id == domain.ProductTypeSpecialty {
		h.notFound(w, r)
		return
	}
	products := filterProducts(s.Products, func(p *domain.ProductStanding) bool { return p.Type == t.Id })

	name := lowerFirst(shortName(t.NameCa))
	lead := fmt.Sprintf("Encara no hi ha cap %s al catàleg.", name)
	switch {
	case len(products) > 0 && products[0].LowData():
		lead = fmt.Sprintf("Comparem %d productes de %d marques. %s", len(products), countBrands(products), notEnoughVotes)
	case len(products) > 1 && !products[1].LowData() && tooClose(products[0].ProductStanding, products[1].ProductStanding):
		lead = fmt.Sprintf("Empat tècnic: el %s de %s i el %s de %s estan dins del marge d'error, d'entre %d productes de %d marques.",
			products[0].Name, products[0].BrandName, products[1].Name, products[1].BrandName, len(products), countBrands(products))
	case len(products) > 0:
		top := products[0]
		lead = fmt.Sprintf("Segons els vots, el millor %s és el %s de %s, d'entre %d productes de %d marques.",
			name, top.Name, top.BrandName, len(products), countBrands(products))
	}
	h.renderLeague(w, r, LeagueContent{
		Kind:      "type",
		VoteURL:   voteURLForType(t.Id),
		Share:     ShareBar{Text: fmt.Sprintf("Quin és el millor %s? Vota a cegues", name)},
		Path:      "/tipus/" + t.Id,
		Eyebrow:   shortName(t.NameCa),
		Title:     fmt.Sprintf("El millor %s %d", name, seasonYear()),
		PageTitle: fmt.Sprintf("Millor %s %d: rànquing de marques", name, seasonYear()),
		MetaDesc:  fmt.Sprintf("Quin és el millor %s (%s)? Totes les marques, de supermercat i de fabricant, ordenades per vots de la comunitat, amb el preu per quilo.", name, lowerFirst(t.NameEs)),
		Lead:      lead,
		Type:      t,
		Products:  products,
		Types:     h.typeLinks(s),
	}, s)
}

// notEnoughVotes is the lead while the leader has too few duels to name a
// winner honestly.
const notEnoughVotes = "Encara no hi ha prou duels per declarar cap guanyador: cada vot compta, i el rànquing es mou amb cada duel."

// shortName drops a trailing parenthetical ("Torró tou (de Xixona)" ->
// "Torró tou") for titles, where the full name reads as clutter.
func shortName(s string) string {
	if i := strings.Index(s, " ("); i > 0 {
		return s[:i]
	}
	return s
}

func countBrands(rows []ProductRow) int {
	seen := map[string]bool{}
	for _, r := range rows {
		seen[r.Brand] = true
	}
	return len(seen)
}

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

// lowerFirst lowercases an initial capital so a type name reads naturally
// mid-sentence ("el millor torró tou").
func lowerFirst(s string) string {
	for i, r := range s {
		if r >= 'A' && r <= 'Z' {
			return string(r+('a'-'A')) + s[i+1:]
		}
		return s
	}
	return s
}

// voteURLForType sends a type page's call to action to that type's arena
// when it has one.
func voteURLForType(id string) string {
	if isArenaType(id) {
		return "/vota?tipus=" + id
	}
	return "/vota"
}
