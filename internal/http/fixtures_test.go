package http

import (
	"context"
	"database/sql"
	"html/template"
	"slices"
	"testing"

	"github.com/oxtoacart/bpool"

	torrons "github.com/krtffl/torro"
	"github.com/krtffl/torro/internal/domain"
)

// resetLeagueCache drops the package-wide snapshots, so a test reads its own
// fakes and leaves nothing behind for the next one.
func resetLeagueCache(t *testing.T) {
	t.Helper()
	reset := func() {
		leagueCache.mu.Lock()
		leagueCache.snap = nil
		leagueCache.mu.Unlock()
	}
	reset()
	t.Cleanup(reset)
}

// pageHandler serves the real templates over the edition fixture: three
// brands, three soft torrons with votes and a hard one without.
func pageHandler(t *testing.T) *Handler {
	t.Helper()
	resetLeagueCache(t)
	tmpls, err := template.New("").Funcs(templateFuncs).ParseFS(torrons.Public, "public/templates/*.html")
	if err != nil {
		t.Fatalf("failed to parse templates: %v", err)
	}
	league, brands, types := editionFixture()
	return &Handler{
		template: tmpls, bpool: bpool.NewBufferPool(8),
		leagueRepo: league, brandRepo: brands, productTypeRepo: types,
		pairingRepo: fakePairingRepo{}, torroRepo: productRepo{products: league.products()},
		tastingRepo: &fakeTastingRepo{},
	}
}

// fakePairingRepo always draws the same duel. The embedded interface makes
// any other method a test failure instead of a silent zero value.
type fakePairingRepo struct{ domain.PairingRepo }

func (fakePairingRepo) GetRandomForUser(context.Context, string, string, string) (*domain.Pairing, error) {
	return &domain.Pairing{Id: "p1", Torro1: "v-tou", Torro2: "h-tou", Class: "arena-tou"}, nil
}

// productRepo reads single products out of the league fixture.
type productRepo struct {
	domain.TorroRepo
	products []*domain.ProductStanding
}

func (f productRepo) Get(_ context.Context, id string) (*domain.Torro, error) {
	for _, p := range f.products {
		if p.Id == id {
			return &domain.Torro{Id: p.Id, Name: p.Name, Brand: p.Brand, BrandName: p.BrandName, Type: &p.Type}, nil
		}
	}
	return nil, sql.ErrNoRows
}

type fakeTastingRepo struct{ untried []string }

func (f *fakeTastingRepo) Set(_ context.Context, _, torroId string, tried bool) error {
	f.untried = slices.DeleteFunc(f.untried, func(id string) bool { return id == torroId })
	if !tried {
		f.untried = append(f.untried, torroId)
	}
	return nil
}

func (f *fakeTastingRepo) Untried(context.Context, string) ([]string, error) { return f.untried, nil }
