package http

import (
	"bytes"
	"context"
	"fmt"
	"html/template"
	"io/fs"
	"strings"
	"testing"
	"time"

	torrons "github.com/krtffl/torro"
	"github.com/krtffl/torro/internal/domain"
	"github.com/krtffl/torro/internal/rating"
)

type fakeLeagueRepo struct {
	products func() []*domain.ProductStanding
	outcomes []rating.Outcome
	until    []*time.Time
}

func (f *fakeLeagueRepo) ProductStandings(context.Context) ([]*domain.ProductStanding, error) {
	return f.products(), nil
}

func (f *fakeLeagueRepo) Outcomes(_ context.Context, until *time.Time) ([]rating.Outcome, error) {
	f.until = append(f.until, until)
	return f.outcomes, nil
}

type fakeBrandRepo struct{ brands []*domain.Brand }

func (f fakeBrandRepo) List(context.Context) ([]*domain.Brand, error) { return f.brands, nil }
func (f fakeBrandRepo) Get(context.Context, string) (*domain.Brand, error) {
	return nil, nil
}

type fakeTypeRepo struct{ types []*domain.ProductType }

func (f fakeTypeRepo) List(context.Context) ([]*domain.ProductType, error) { return f.types, nil }
func (f fakeTypeRepo) Get(context.Context, string) (*domain.ProductType, error) {
	return nil, nil
}

func editionFixture() (*fakeLeagueRepo, fakeBrandRepo, fakeTypeRepo) {
	hac := "Mercadona"
	eci := "El Corte Inglés"
	brands := []*domain.Brand{
		{Id: "vicens", Name: "Torrons Vicens", Kind: domain.BrandKindMaker},
		{Id: "hacendado", Name: "Hacendado", Kind: domain.BrandKindOwnBrand, Retailer: &hac},
		{Id: "eci", Name: "El Corte Inglés", Kind: domain.BrandKindOwnBrand, Retailer: &eci},
	}
	types := []*domain.ProductType{
		{Id: "tou", NameCa: "Torró tou (de Xixona)", NameEs: "Turrón blando (de Jijona)"},
		{Id: "dur", NameCa: "Torró dur (d'Alacant)", NameEs: "Turrón duro (de Alicante)"},
	}
	repo := &fakeLeagueRepo{
		products: func() []*domain.ProductStanding {
			return []*domain.ProductStanding{
				{Id: "v-tou", Name: "Tou ametlla", Brand: "vicens", BrandName: "Torrons Vicens", Type: "tou"},
				{Id: "h-tou", Name: "Turrón blando", Brand: "hacendado", BrandName: "Hacendado", BrandKind: domain.BrandKindOwnBrand, Retailer: &hac, Type: "tou"},
				{Id: "e-tou", Name: "Turrón blando", Brand: "eci", BrandName: "El Corte Inglés", BrandKind: domain.BrandKindOwnBrand, Retailer: &eci, Type: "tou"},
				// Added after the cutoff: no duels yet.
				{Id: "v-dur", Name: "Dur ametlla", Brand: "vicens", BrandName: "Torrons Vicens", Type: "dur"},
			}
		},
		outcomes: []rating.Outcome{
			{Winner: "v-tou", Loser: "h-tou", N: 300},
			{Winner: "h-tou", Loser: "v-tou", N: 60},
			{Winner: "h-tou", Loser: "e-tou", N: 250},
			{Winner: "e-tou", Loser: "h-tou", N: 50},
		},
	}
	return repo, fakeBrandRepo{brands}, fakeTypeRepo{types}
}

func TestEditionLiveThenFrozen(t *testing.T) {
	repo, brands, types := editionFixture()
	h := &Handler{leagueRepo: repo, brandRepo: brands, productTypeRepo: types}
	ed := editions[0]
	leagueCache.snap = nil
	frozenEditions.snaps = nil

	_, live, err := h.editionData(context.Background(), ed, ed.Cutoff.Add(-time.Hour))
	if err != nil || !live {
		t.Fatalf("before cutoff: want live, got live=%v err=%v", live, err)
	}
	if repo.until[len(repo.until)-1] != nil {
		t.Fatalf("live edition must use every result")
	}

	s, live, err := h.editionData(context.Background(), ed, ed.Cutoff.Add(time.Hour))
	if err != nil || live {
		t.Fatalf("after cutoff: want frozen, got live=%v err=%v", live, err)
	}
	got := repo.until[len(repo.until)-1]
	if got == nil || !got.Equal(ed.Cutoff) {
		t.Fatalf("frozen edition must cut results at %v, got %v", ed.Cutoff, got)
	}
	if !s.At.Equal(ed.Cutoff.Add(-time.Second)) || s.Duels != 660 {
		t.Fatalf("frozen snapshot: at=%v duels=%d", s.At, s.Duels)
	}
	for _, p := range s.Products {
		if p.Id == "v-dur" {
			t.Fatalf("frozen edition must drop products with no duels before the cutoff")
		}
	}
	calls := len(repo.until)
	h.editionData(context.Background(), ed, ed.Cutoff.Add(48*time.Hour))
	if len(repo.until) != calls {
		t.Fatalf("frozen edition must be loaded once")
	}
	leagueCache.snap = nil
	frozenEditions.snaps = nil
}

func TestBuildEditionLeads(t *testing.T) {
	repo, brands, types := editionFixture()
	h := &Handler{leagueRepo: repo, brandRepo: brands, productTypeRepo: types}
	s, err := h.loadLeague(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	ca := buildEdition(editions[0], "ca", true, s)
	if !strings.Contains(ca.Lead, "Torrons Vicens") || !strings.Contains(ca.Lead, "Mercadona (Hacendado)") {
		t.Errorf("ca lead should name Vicens and Mercadona (Hacendado): %q", ca.Lead)
	}
	if ca.Path != "/ranquing-torrons-nadal-2026" || ca.Cutoff != "6 de gener de 2027" {
		t.Errorf("ca path/cutoff wrong: %q %q", ca.Path, ca.Cutoff)
	}
	es := buildEdition(editions[0], "es", true, s)
	if !strings.Contains(es.Lead, "mejor turrón de supermercado es el de Mercadona (Hacendado)") {
		t.Errorf("es lead: %q", es.Lead)
	}
	if len(es.Types) != 2 || es.Types[0].Id != "tou" || es.Types[0].Name != "Turrón blando" || len(es.Types[0].Rows) != 3 {
		t.Errorf("es types: %+v", es.Types)
	}
}

func TestThousandsAndSuperName(t *testing.T) {
	for in, want := range map[int]string{0: "0", 999: "999", 1000: "1.000", 27984: "27.984", 1234567: "1.234.567", -1500: "-1.500"} {
		if got := thousands(in); got != want {
			t.Errorf("thousands(%d) = %q, want %q", in, got, want)
		}
	}
	eci := "El Corte Inglés"
	if got := superName(&domain.Brand{Name: "El Corte Inglés", Retailer: &eci}); got != "El Corte Inglés" {
		t.Errorf("superName duplicate: %q", got)
	}
}

type failingLeagueRepo struct{ calls int }

func (f *failingLeagueRepo) ProductStandings(context.Context) ([]*domain.ProductStanding, error) {
	f.calls++
	return nil, context.DeadlineExceeded
}

func (f *failingLeagueRepo) Outcomes(context.Context, *time.Time) ([]rating.Outcome, error) {
	return nil, nil
}

func TestFrozenEditionBacksOffAfterFailure(t *testing.T) {
	repo := &failingLeagueRepo{}
	h := &Handler{leagueRepo: repo}
	ed := editions[0]
	frozenEditions.snaps, frozenEditions.failed = nil, nil
	defer func() { frozenEditions.snaps, frozenEditions.failed = nil, nil }()

	now := ed.Cutoff.Add(time.Hour)
	if _, _, err := h.editionData(context.Background(), ed, now); err == nil {
		t.Fatal("want error")
	}
	if _, _, err := h.editionData(context.Background(), ed, now.Add(time.Second)); err == nil || repo.calls != 1 {
		t.Fatalf("want a fast failure without a second load, calls=%d", repo.calls)
	}
	h.editionData(context.Background(), ed, now.Add(frozenRetryAfter+time.Second))
	if repo.calls != 2 {
		t.Fatalf("want a retry after the back-off, calls=%d", repo.calls)
	}
}

func TestIndexNowPagesIncludeLeagueAndLiveEditions(t *testing.T) {
	got := map[string]bool{}
	for _, u := range indexNowPages() {
		got[u] = true
	}
	for _, want := range []string{"/marques", "/supermercats", "/tipus/tou"} {
		if !got[siteBaseURL+want] {
			t.Errorf("missing %s", want)
		}
	}
	ed := editions[0]
	if live := time.Now().Before(ed.Cutoff); got[siteBaseURL+ed.PathCa] != live || got[siteBaseURL+ed.PathEs] != live {
		t.Errorf("edition URLs should be pinged only while live (live=%v)", live)
	}
}

func TestPickQuickVoteArena(t *testing.T) {
	if got := pickQuickVoteArena("dur", func(int) int { return 0 }); got != "arena-dur" {
		t.Errorf("tipus=dur: got %s", got)
	}
	if got := pickQuickVoteArena("guirlatxe", func(int) int { return 0 }); got != "arena-guirlatxe" {
		t.Errorf("tipus=guirlatxe: got %s", got)
	}
	if got := pickQuickVoteArena("nope", func(int) int { return 0 }); got != "arena-tou" {
		t.Errorf("unknown tipus falls back to weighted pick: got %s", got)
	}
	counts := map[string]int{}
	total := 0
	for _, a := range quickVoteArenas {
		total += a.weight
	}
	for n := 0; n < total; n++ {
		n := n
		counts[pickQuickVoteArena("", func(int) int { return n })]++
	}
	for _, a := range quickVoteArenas {
		if counts[a.class] != a.weight {
			t.Errorf("%s: drawn %d of %d, want %d", a.class, counts[a.class], total, a.weight)
		}
	}
}

func TestQueryComponent(t *testing.T) {
	if got := queryComponent("Quin és? a&b 👉"); got != "Quin%20%C3%A9s%3F%20a%26b%20%F0%9F%91%89" {
		t.Errorf("got %q", got)
	}
}

func TestShareBarIntents(t *testing.T) {
	s := ShareBar{Text: "Quin és? a&b", URL: "https://torro.cat/x"}
	if got := string(s.WhatsApp()); got != "https://wa.me/?text=quin%20%C3%A9s%3F%20a%26b%20https%3A%2F%2Ftorro.cat%2Fx%3Fvia%3Dwhatsapp" { // share text is lowercased (brand voice)
		t.Errorf("whatsapp: %s", got)
	}
	if got := string(s.Telegram()); !strings.HasPrefix(got, "https://t.me/share/url?url=https%3A%2F%2Ftorro.cat%2Fx%3Fvia%3Dtelegram&text=") {
		t.Errorf("telegram: %s", got)
	}
}

func TestEditionOGImagesExist(t *testing.T) {
	for _, ed := range editions {
		for _, lang := range []string{"ca", "es"} {
			name := fmt.Sprintf("public/assets/og/nadal-%d-%s.png", ed.Year, lang)
			if _, err := fs.Stat(torrons.Public, name); err != nil {
				t.Errorf("edition %d (%s) has no preview card %s: run tools/og/render.js", ed.Year, lang, name)
			}
		}
	}
}

// The Nadal 2026 edition closed with a plain mean per brand; only live tables
// weigh products by their duels, so only live pages may say so.
func TestEditionMethodMatchesItsScoring(t *testing.T) {
	tmpl, err := template.New("").Funcs(templateFuncs).ParseFS(torrons.Public, "public/templates/*.html")
	if err != nil {
		t.Fatal(err)
	}
	for lang, weighted := range map[string]string{"ca": "segons els duels de cadascun", "es": "según los duelos de cada uno"} {
		for _, live := range []bool{true, false} {
			var buf bytes.Buffer
			if err := tmpl.ExecuteTemplate(&buf, "edition.html", buildEdition(editions[0], lang, live, &leagueSnapshot{})); err != nil {
				t.Fatal(err)
			}
			if got := strings.Contains(buf.String(), weighted); got != live {
				t.Errorf("%s live=%v: says scores are weighted by duels = %v", lang, live, got)
			}
		}
	}
}
