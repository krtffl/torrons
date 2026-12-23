package http

import (
	"context"
	"database/sql"
	"errors"
	"html/template"
	"net/http"
	"slices"
	"testing"

	"github.com/go-chi/chi/v5"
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

func (fakePairingRepo) GetRandomWith(_ context.Context, class, torroId, _ string) (*domain.Pairing, error) {
	if torroId != "e-tou" {
		return nil, sql.ErrNoRows
	}
	return &domain.Pairing{Id: "p2", Torro1: "e-tou", Torro2: "v-tou", Class: class}, nil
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
	return nil, errors.New(string(domain.NotFoundError))
}

func (f productRepo) ListFiltered(context.Context, string, domain.TorroFilter) ([]*domain.Torro, error) {
	var out []*domain.Torro
	for _, p := range f.products {
		out = append(out, &domain.Torro{Id: p.Id, Rating: 1500})
	}
	return out, nil
}

// asVisitor adds what the router and the user middleware would.
func asVisitor(r *http.Request, userId string, params map[string]string) *http.Request {
	rctx := chi.NewRouteContext()
	for k, v := range params {
		rctx.URLParams.Add(k, v)
	}
	ctx := context.WithValue(r.Context(), chi.RouteCtxKey, rctx)
	if userId != "" {
		ctx = context.WithValue(ctx, userIDKey, userId)
	}
	return r.WithContext(ctx)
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
