//go:build integration

package game

// Real-Postgres tests of the game, against a migrated database. See
// internal/http/integration_test.go for how to start one and the DB_*
// variables; run with:
//
//	go test -tags=integration ./internal/game/...

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	_ "github.com/lib/pq"

	"github.com/krtffl/torro/internal/domain"
	"github.com/krtffl/torro/internal/repository"
)

func env(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func setup(t *testing.T) (*sql.DB, *Service, domain.GameRepo) {
	t.Helper()
	db, err := sql.Open("postgres", fmt.Sprintf("host=%s port=%s user=%s password=%s dbname=%s sslmode=%s",
		env("DB_HOST", "localhost"), env("DB_PORT", "5432"), env("DB_USER", "myUser"),
		env("DB_PASSWORD", "myPassword"), env("DB_NAME", "databaseName"), env("DB_SSL_MODE", "disable")))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	if _, err := db.Exec(`SELECT 1 FROM "Rounds" LIMIT 1`); err != nil {
		t.Fatalf("no migrated database: %v", err)
	}
	repo := repository.NewGameRepo(db)
	return db, NewService(repo, repository.NewBrandRepo(db), repository.NewProductTypeRepo(db)), repo
}

func newVoter(t *testing.T, db *sql.DB) string {
	t.Helper()
	id := uuid.NewString()
	if _, err := db.Exec(`INSERT INTO "Users" ("Id") VALUES ($1)`, id); err != nil {
		t.Fatal(err)
	}
	return id
}

func (c Card) subject() string {
	if c.Brand != nil {
		return c.Brand.Id
	}
	return c.Torro.Id
}

func start(t *testing.T, s *Service, voter string, rc domain.RoundContext) *RoundView {
	t.Helper()
	r, err := s.Start(context.Background(), voter, rc, "")
	if err != nil {
		t.Fatalf("start %+v: %v", rc, err)
	}
	return r
}

func TestIntegration_EveryModeCanBePlayed(t *testing.T) {
	db, s, _ := setup(t)
	ctx := context.Background()
	voter := newVoter(t, db)
	menu, err := s.Menu(ctx, voter)
	if err != nil {
		t.Fatal(err)
	}
	contexts := []domain.RoundContext{{Mode: domain.ModeBrands}, {Mode: domain.ModeAll}}
	for _, f := range menu.Flavours {
		contexts = append(contexts, domain.RoundContext{Mode: domain.ModeFlavour, Flavour: f.Id})
	}
	for _, b := range menu.Brands {
		contexts = append(contexts, domain.RoundContext{Mode: domain.ModeRange, Brand: b.Id})
	}
	if len(contexts) < 30 {
		t.Fatalf("only %d questions to play", len(contexts))
	}
	for _, rc := range contexts {
		r := start(t, s, voter, rc)
		brands := map[string]bool{}
		for _, c := range r.Cards {
			switch {
			case (rc.Mode == domain.ModeBrands) != (c.Brand != nil):
				t.Fatalf("%+v: wrong kind of card", rc)
			case c.Brand != nil:
				continue
			case rc.Flavour != "" && c.Torro.Flavour != rc.Flavour, rc.Brand != "" && c.Torro.Brand != rc.Brand:
				t.Fatalf("%+v drew %s (%s, %s)", rc, c.Torro.Id, c.Torro.Flavour, c.Torro.Brand)
			case rc.Mode == domain.ModeFlavour && brands[c.Torro.Brand]:
				t.Fatalf("%+v repeats brand %s", rc, c.Torro.Brand)
			}
			brands[c.Torro.Brand] = true
		}
		out, err := s.Pick(ctx, voter, r.Id, r.Cards[0].subject())
		if err != nil {
			t.Fatalf("pick %+v: %v", rc, err)
		}
		if out.Next == nil || out.Next.Id == r.Id || out.Next.RoundContext != rc {
			t.Fatalf("%+v: no next round of the same question", rc)
		}
	}
	after, err := s.Menu(ctx, voter)
	if err != nil {
		t.Fatal(err)
	}
	if after.Picks[domain.ModeFlavour] != len(menu.Flavours) || after.Picks[domain.ModeBrands] != 1 {
		t.Errorf("picks not counted: %v", after.Picks)
	}
}

func TestIntegration_PickFeedsOwnTable(t *testing.T) {
	db, s, _ := setup(t)
	ctx := context.Background()
	voter := newVoter(t, db)
	r := start(t, s, voter, domain.RoundContext{Mode: domain.ModeFlavour, Flavour: "tou"})
	if len(r.Cards) != 4 {
		t.Fatalf("got %d cards", len(r.Cards))
	}
	if _, err := s.Pick(ctx, voter, r.Id, r.Cards[2].subject()); err != nil {
		t.Fatal(err)
	}
	mine, err := s.Tables(ctx, ScopeMine, voter)
	if err != nil {
		t.Fatal(err)
	}
	rows := mine.FilterTorrons(TorroFilter{Flavour: "tou"})
	if rows[0].Id != r.Cards[2].subject() || rows[0].Comparisons != 3 || rows[0].Position != 1 {
		t.Errorf("winner not on top with 3 comparisons: %+v", rows[0].Score)
	}
	for _, row := range rows[1:4] {
		if row.Comparisons != 1 || row.Position != 2 {
			t.Errorf("the other three should share second place: %+v", row.Score)
		}
	}
	if rows[4].Position != 0 {
		t.Error("a torró outside the round got a place")
	}
	race, err := mine.Race("tou")
	if err != nil {
		t.Fatal(err)
	}
	if race.Entries[0].Points != 25 || race.Entries[0].Torro.Id != rows[0].Id || !race.Provisional {
		t.Errorf("unexpected race leader %+v", race.Entries[0])
	}
}

func TestIntegration_RoundIsStableAndPrivate(t *testing.T) {
	db, s, _ := setup(t)
	ctx := context.Background()
	voter, other := newVoter(t, db), newVoter(t, db)
	rc := domain.RoundContext{Mode: domain.ModeAll}
	r := start(t, s, voter, rc)
	if again := start(t, s, voter, rc); again.Id != r.Id {
		t.Error("reloading drew different cards")
	}
	card := r.Cards[0].subject()
	if _, err := s.Pick(ctx, other, r.Id, card); err == nil || !strings.HasPrefix(err.Error(), string(domain.NotFoundError)) {
		t.Errorf("someone else's round: got %v, want not found", err)
	}
	if _, err := s.Pick(ctx, voter, r.Id, "not-a-card"); err == nil || !strings.HasPrefix(err.Error(), string(domain.ValidationError)) {
		t.Errorf("card outside the round: got %v, want a validation error", err)
	}
	if _, err := s.Pick(ctx, voter, r.Id, card); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Pick(ctx, voter, r.Id, card); !errors.Is(err, domain.ErrRoundClosed) {
		t.Errorf("second pick: got %v, want ErrRoundClosed", err)
	}
}

func TestIntegration_SwapRemembersAndNeverCounts(t *testing.T) {
	db, s, repo := setup(t)
	ctx := context.Background()
	voter := newVoter(t, db)
	r := start(t, s, voter, domain.RoundContext{Mode: domain.ModeFlavour, Flavour: "dur"})
	untried := r.Cards[1]
	swapped, err := s.Swap(ctx, voter, r.Id, untried.subject())
	if err != nil {
		t.Fatal(err)
	}
	if len(swapped.Cards) != 4 || swapped.Cards[1].Slot != 2 || swapped.Cards[1].subject() == untried.subject() {
		t.Fatalf("card not replaced in its slot: %+v", swapped.Cards)
	}
	// A double tap names a card that is gone, so it must not hit the new one.
	if _, err := s.Swap(ctx, voter, r.Id, untried.subject()); err == nil {
		t.Error("swapped the same card twice")
	}
	if _, err := s.Pick(ctx, voter, r.Id, swapped.Cards[0].subject()); err != nil {
		t.Fatal(err)
	}
	outcomes, err := repo.TorroOutcomes(ctx, domain.ComparisonScope{UserId: voter})
	if err != nil {
		t.Fatal(err)
	}
	if len(outcomes) != 3 {
		t.Errorf("got %d comparisons, want 3", len(outcomes))
	}
	for _, o := range outcomes {
		if o.Loser == untried.subject() {
			t.Error("an untried torró was counted as a loss")
		}
	}
	for range 25 {
		next := start(t, s, voter, domain.RoundContext{Mode: domain.ModeFlavour, Flavour: "dur"})
		for _, c := range next.Cards {
			if c.subject() == untried.subject() {
				t.Fatal("untried torró came back")
			}
		}
		if _, err := s.Pass(ctx, voter, next.Id); err != nil {
			t.Fatal(err)
		}
	}
}

func TestIntegration_SwapUntilNothingIsLeft(t *testing.T) {
	db, s, _ := setup(t)
	ctx := context.Background()
	voter := newVoter(t, db)
	rc := domain.RoundContext{Mode: domain.ModeFlavour, Flavour: "agramunt"}
	r := start(t, s, voter, rc)
	for i := 0; r.Status == domain.RoundOpen; i++ {
		if i > 50 {
			t.Fatal("never ran out of cards")
		}
		var err error
		if r, err = s.Swap(ctx, voter, r.Id, r.Cards[0].subject()); err != nil {
			t.Fatal(err)
		}
	}
	if r.Status != domain.RoundPassed {
		t.Errorf("round ended as %s", r.Status)
	}
	if _, err := s.Start(ctx, voter, rc, ""); !errors.Is(err, domain.ErrNotEnoughCards) {
		t.Errorf("got %v, want ErrNotEnoughCards", err)
	}
	// Changing their mind about all of them makes the flavour playable again.
	m, err := s.Memory(ctx, voter)
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range m.Untried {
		if err := s.Remember(ctx, voter, p.Id, "", true); err != nil {
			t.Fatal(err)
		}
	}
	start(t, s, voter, rc)
}

func TestIntegration_UnknownBrandStaysOut(t *testing.T) {
	db, s, _ := setup(t)
	ctx := context.Background()
	voter := newVoter(t, db)
	rc := domain.RoundContext{Mode: domain.ModeBrands}
	r := start(t, s, voter, rc)
	gone := r.Cards[0].Brand.Id
	if _, err := s.Swap(ctx, voter, r.Id, gone); err != nil {
		t.Fatal(err)
	}
	for range 25 {
		next := start(t, s, voter, rc)
		for _, c := range next.Cards {
			if c.Brand.Id == gone {
				t.Fatal("unknown brand came back")
			}
		}
		if _, err := s.Pass(ctx, voter, next.Id); err != nil {
			t.Fatal(err)
		}
	}
	if err := s.Remember(ctx, voter, "", gone, true); err != nil {
		t.Fatal(err)
	}
	m, err := s.Memory(ctx, voter)
	if err != nil {
		t.Fatal(err)
	}
	if len(m.UnknownBrands) != 0 {
		t.Error("brand still marked as unknown")
	}
}

func TestIntegration_Undo(t *testing.T) {
	db, s, repo := setup(t)
	ctx := context.Background()
	voter := newVoter(t, db)
	rc := domain.RoundContext{Mode: domain.ModeBrands}
	first := start(t, s, voter, rc)
	if _, err := s.Pick(ctx, voter, first.Id, first.Cards[0].subject()); err != nil {
		t.Fatal(err)
	}
	reopened, err := s.Undo(ctx, voter, first.Id)
	if err != nil {
		t.Fatal(err)
	}
	if reopened.Id != first.Id || reopened.Status != domain.RoundOpen || reopened.PickedSlot != 0 {
		t.Fatalf("round not reopened: %+v", reopened)
	}
	if outcomes, _ := repo.BrandOutcomes(ctx, domain.ComparisonScope{UserId: voter}); len(outcomes) != 0 {
		t.Error("undone pick still counts")
	}
	if start(t, s, voter, rc).Id != first.Id {
		t.Error("the round drawn after the pick is still open")
	}

	// Only the latest pick, and only for a while.
	out, err := s.Pick(ctx, voter, first.Id, first.Cards[1].subject())
	if err != nil {
		t.Fatal(err)
	}
	if _, err = s.Pick(ctx, voter, out.Next.Id, out.Next.Cards[0].subject()); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Undo(ctx, voter, first.Id); !errors.Is(err, domain.ErrRoundClosed) {
		t.Errorf("undo of an older pick: got %v", err)
	}
	open := start(t, s, voter, rc)
	s.now = func() time.Time { return time.Now().Add(time.Minute) }
	if _, err := s.Undo(ctx, voter, out.Next.Id); !errors.Is(err, domain.ErrRoundClosed) {
		t.Errorf("late undo: got %v", err)
	}
	if start(t, s, voter, rc).Id != open.Id {
		t.Error("a refused undo dropped the open round")
	}
}

func TestIntegration_ConcurrentRequests(t *testing.T) {
	db, s, _ := setup(t)
	ctx := context.Background()
	voter := newVoter(t, db)
	rc := domain.RoundContext{Mode: domain.ModeAll}
	var wg sync.WaitGroup
	ids := make([]string, 8)
	for i := range ids {
		wg.Go(func() {
			r, err := s.Start(ctx, voter, rc, "")
			if err != nil {
				t.Errorf("start: %v", err)
				return
			}
			ids[i] = r.Id
		})
	}
	wg.Wait()
	for _, id := range ids {
		if id != ids[0] {
			t.Fatal("one voter got two open rounds of one question")
		}
	}

	r := start(t, s, voter, rc)
	var mu sync.Mutex
	picked := 0
	for i := range 8 {
		wg.Go(func() {
			_, err := s.Pick(ctx, voter, r.Id, r.Cards[i%4].subject())
			mu.Lock()
			defer mu.Unlock()
			if err == nil {
				picked++
			} else if !errors.Is(err, domain.ErrRoundClosed) {
				t.Errorf("pick: %v", err)
			}
		})
	}
	wg.Wait()
	if picked != 1 {
		t.Errorf("%d picks counted for one round", picked)
	}
}

// One voter answering all day must stay under the low-data limit.
func TestIntegration_OneVoterCannotSettleAPlace(t *testing.T) {
	db, s, repo := setup(t)
	ctx := context.Background()
	voter := newVoter(t, db)
	all, err := s.Tables(ctx, ScopeAll, "")
	if err != nil {
		t.Fatal(err)
	}
	var hero string
	comparisons := func() int {
		outcomes, err := repo.TorroOutcomes(ctx, domain.ComparisonScope{})
		if err != nil {
			t.Fatal(err)
		}
		n := 0
		for _, o := range outcomes {
			if o.Winner == hero || o.Loser == hero {
				n += o.N
			}
		}
		return n
	}
	hero = all.FilterTorrons(TorroFilter{Flavour: domain.ProductTypeSpecialty})[0].Id
	before := comparisons()
	for range 12 {
		r, err := s.Start(ctx, voter, domain.RoundContext{Mode: domain.ModeAll}, hero)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := s.Pick(ctx, voter, r.Id, hero); err != nil {
			t.Fatal(err)
		}
	}
	if added := comparisons() - before; added < 1 || added > 9 {
		t.Errorf("12 rounds added %d comparisons, want at most 9", added)
	}
	mine, err := s.Tables(ctx, ScopeMine, voter)
	if err != nil {
		t.Fatal(err)
	}
	if top := mine.Torrons[0]; top.Id != hero || top.Comparisons <= 9 {
		t.Errorf("the voter's own table should not be capped: %+v", top.Score)
	}
}

// The duels voted before the game count towards the torró championship, in
// the season they were cast.
func TestIntegration_OldDuelsCount(t *testing.T) {
	db, _, repo := setup(t)
	ctx := context.Background()
	voter := newVoter(t, db)
	var pairing, winner, loser string
	// The server creates the pairings when it starts, so a database that was
	// only migrated has none: make one, or reuse it if it exists.
	if err := db.QueryRow(`
		INSERT INTO "Pairings" ("Id", "Torro1", "Torro2", "Class")
		SELECT $1, min(t."Id"), max(t."Id"), 'arena-tou'
		FROM (SELECT "Id" FROM "Torrons" WHERE "Type" = 'tou' ORDER BY random() LIMIT 2) t
		ON CONFLICT (LEAST("Torro1", "Torro2"), GREATEST("Torro1", "Torro2"), "Class")
			DO UPDATE SET "Class" = EXCLUDED."Class"
		RETURNING "Id", "Torro1", "Torro2"`, uuid.NewString()).
		Scan(&pairing, &winner, &loser); err != nil {
		t.Fatal(err)
	}
	vote := func(winner string, at string) {
		if _, err := db.Exec(`
			INSERT INTO "Results" ("Id", "Pairing", "Torro1RatingBefore", "Torro2RatingBefore", "Winner",
			                       "Torro1RatingAfter", "Torro2RatingAfter", "UserId", "Timestamp")
			VALUES ($1, $2, 1500, 1500, $3, 1500, 1500, $4, $5::timestamptz)`,
			uuid.NewString(), pairing, winner, voter, at); err != nil {
			t.Fatal(err)
		}
	}
	vote(loser, "2026-10-31 23:59 Europe/Madrid") // before the season
	vote(winner, "2026-11-01 00:00 Europe/Madrid")

	season, err := repo.Season(ctx, time.Date(2026, 12, 23, 0, 0, 0, 0, time.UTC))
	if err != nil || season == nil || season.Id != "nadal-2026" {
		t.Fatalf("season: %+v, %v", season, err)
	}
	for name, scope := range map[string]domain.ComparisonScope{
		"season":                 {UserId: voter, Since: &season.StartsAt, Until: &season.EndsAt},
		"all, latest say counts": {UserId: voter},
	} {
		got, err := repo.TorroOutcomes(ctx, scope)
		if err != nil {
			t.Fatal(err)
		}
		if len(got) != 1 || got[0].Winner != winner || got[0].N != 1 {
			t.Errorf("%s: got %+v", name, got)
		}
	}
	before := domain.ComparisonScope{UserId: voter, Until: &season.StartsAt}
	if got, _ := repo.TorroOutcomes(ctx, before); len(got) != 1 || got[0].Winner != loser {
		t.Errorf("before the season: got %+v", got)
	}
}
