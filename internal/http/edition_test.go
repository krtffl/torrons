package http

import (
	"context"
	"encoding/json"
	"io/fs"
	"reflect"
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
	saved    []byte
	saveErr  error
}

func (f *fakeLeagueRepo) ProductStandings(context.Context) ([]*domain.ProductStanding, error) {
	return f.products(), nil
}

func (f *fakeLeagueRepo) Outcomes(_ context.Context, until *time.Time) ([]rating.Outcome, error) {
	f.until = append(f.until, until)
	return f.outcomes, nil
}

func (f *fakeLeagueRepo) UserOutcomes(context.Context, string) ([]rating.Outcome, error) {
	return f.outcomes, nil
}

func (f *fakeLeagueRepo) EditionSnapshot(context.Context, int) ([]byte, error) {
	return f.saved, nil
}

func (f *fakeLeagueRepo) SaveEditionSnapshot(_ context.Context, _ int, data []byte) error {
	if f.saveErr != nil {
		return f.saveErr
	}
	if f.saved == nil {
		f.saved = data
	}
	return nil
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
				// On sale, but no duels yet.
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
	// Closing alone must not move the table: same products, scores and order.
	before, err := h.leagueData(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	lb, fb := buildEdition(ed, "ca", true, before).Brands, buildEdition(ed, "ca", false, s).Brands
	if len(lb) != len(fb) {
		t.Fatalf("closing changed the number of brands: %d -> %d", len(lb), len(fb))
	}
	for i := range lb {
		if lb[i].Brand.Id != fb[i].Brand.Id || lb[i].Score != fb[i].Score || lb[i].Margin != fb[i].Margin {
			t.Errorf("closing moved rank %d: %s %.1f -> %s %.1f", i+1, lb[i].Brand.Id, lb[i].Score, fb[i].Brand.Id, fb[i].Score)
		}
	}
	calls := len(repo.until)
	h.editionData(context.Background(), ed, ed.Cutoff.Add(48*time.Hour))
	if len(repo.until) != calls {
		t.Fatalf("frozen edition must be loaded once")
	}

	// A restart after the catalogue changed still shows the saved table.
	frozenEditions.snaps = nil
	all := repo.products
	repo.products = func() []*domain.ProductStanding { return all()[1:] }
	again, _, err := h.editionData(context.Background(), ed, ed.Cutoff.Add(72*time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(again, s) {
		t.Fatalf("restart changed the closed edition")
	}

	// Brand tables come from the saved rows, not from scoring the saved
	// products again: a later change to brand scoring must not move them.
	want := buildEdition(ed, "ca", false, again)
	rescored := *again
	rescored.Products = nil
	got2 := buildEdition(ed, "ca", false, &rescored)
	if !reflect.DeepEqual(got2.Brands, want.Brands) || !reflect.DeepEqual(got2.Supers, want.Supers) || got2.Lead != want.Lead || len(want.Brands) == 0 {
		t.Fatalf("closed brand tables must not be recomputed")
	}

	// Standings saved by a release without type means still read as duels
	// won against an average torró of the type.
	old := &leagueSnapshot{}
	if err := json.Unmarshal(repo.saved, old); err != nil {
		t.Fatal(err)
	}
	for _, p := range old.Products {
		p.TypeMean = 0
	}
	for _, rows := range [][]BrandRow{old.Tables.Brands, old.Tables.Supers} {
		for i := range rows {
			rows[i].Best = nil
		}
	}
	old.Tables.BrandTie, old.Tables.SuperTie = !old.Tables.BrandTie, !old.Tables.SuperTie
	savedNow := repo.saved
	if repo.saved, err = json.Marshal(old); err != nil {
		t.Fatal(err)
	}
	frozenEditions.snaps = nil
	older, _, err := h.editionData(context.Background(), ed, ed.Cutoff.Add(96*time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(buildEdition(ed, "ca", false, older), want) {
		t.Fatalf("standings saved by an older release read differently")
	}
	repo.saved = savedNow

	// Nor do its sections follow later changes to the list of types.
	defer func(ids []string) { arenaTypes = ids }(arenaTypes)
	arenaTypes = []string{"dur"}
	if got := buildEdition(ed, "ca", false, again); len(want.Types) < 2 || !reflect.DeepEqual(got.Types, want.Types) {
		t.Fatalf("closed sections changed with the type list: %+v", got.Types)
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

// A visit right after the cutoff must not save the standings before votes
// still being written have landed, and a failed save must not hide the page.
func TestClosedEditionSavesOnlyAfterGrace(t *testing.T) {
	repo, brands, types := editionFixture()
	h := &Handler{leagueRepo: repo, brandRepo: brands, productTypeRepo: types}
	ed := editions[0]
	reset := func() { frozenEditions.snaps, frozenEditions.provisional = nil, nil }
	reset()
	defer reset()
	visit := func(after time.Duration) *leagueSnapshot {
		t.Helper()
		s, live, err := h.editionData(context.Background(), ed, ed.Cutoff.Add(after))
		if err != nil || live {
			t.Fatalf("%s after the cutoff: live=%v err=%v", after, live, err)
		}
		return s
	}

	if s := visit(time.Millisecond); s.Duels != 660 || repo.saved != nil {
		t.Fatalf("in the grace period: duels=%d saved=%v", s.Duels, repo.saved != nil)
	}
	loads := len(repo.until)
	if visit(2 * time.Second); len(repo.until) != loads {
		t.Fatal("visits seconds apart should share one fit")
	}

	// A vote cast before the cutoff commits after that visit.
	repo.outcomes = append(repo.outcomes, rating.Outcome{Winner: "v-tou", Loser: "e-tou", N: 1})
	repo.saveErr = context.DeadlineExceeded
	if s := visit(editionSaveGrace); s.Duels != 661 || editionSaved(ed.Year) {
		t.Fatalf("failed save: duels=%d saved=%v", s.Duels, editionSaved(ed.Year))
	}
	repo.saveErr = nil
	if s := visit(editionSaveGrace + frozenRetryAfter); s.Duels != 661 || !editionSaved(ed.Year) {
		t.Fatalf("after the grace period: duels=%d saved=%v", s.Duels, editionSaved(ed.Year))
	}
}

func TestClosedEditionWithFewVotes(t *testing.T) {
	repo, brands, types := editionFixture()
	repo.outcomes = []rating.Outcome{{Winner: "v-tou", Loser: "h-tou", N: 3}}
	h := &Handler{leagueRepo: repo, brandRepo: brands, productTypeRepo: types}
	s, err := h.loadLeague(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	for lang, moving := range map[string]string{"ca": "es mou", "es": "cada voto cuenta"} {
		if c := buildEdition(editions[0], lang, false, s); strings.Contains(c.Lead, moving) || !strings.Contains(c.Lead, "tanc") && !strings.Contains(c.Lead, "cerró") {
			t.Errorf("%s: a closed edition can't say votes still move it: %q", lang, c.Lead)
		}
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

func (f *failingLeagueRepo) EditionSnapshot(context.Context, int) ([]byte, error) { return nil, nil }

func (f *failingLeagueRepo) SaveEditionSnapshot(context.Context, int, []byte) error { return nil }

func (f *failingLeagueRepo) ProductStandings(context.Context) ([]*domain.ProductStanding, error) {
	f.calls++
	return nil, context.DeadlineExceeded
}

func (f *failingLeagueRepo) UserOutcomes(context.Context, string) ([]rating.Outcome, error) {
	return nil, nil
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
			for _, live := range []bool{true, false} {
				c := buildEdition(ed, lang, live, &leagueSnapshot{})
				name, _, _ := strings.Cut(strings.TrimPrefix(c.OGImage, "/"), "?")
				if _, err := fs.Stat(torrons.Public, name); err != nil {
					t.Errorf("edition %d (%s) has no preview card %s: run tools/og/render.js", ed.Year, lang, name)
				}
			}
		}
	}
}
