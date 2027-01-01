//go:build integration

package http

// Integration tests for the transactional, real-Postgres-only handlers:
// the open-voting vote-casting handler (result, in handler.go) and the
// bracket lifecycle (bracketCreate/seedAndCreateBracket, bracketMatchVote,
// bracketAdvance, in bracket_handler.go). All of these call h.db.Begin()
// directly and pass the *sql.Tx into several repos' Tx methods, so unlike
// friends_handler_test.go's hand-rolled fakes, there's no reasonable way to
// exercise them without a real database -- introducing a transaction
// abstraction purely to make these mockable would be a bigger change than
// "add tests" warrants.
//
// These are gated behind the "integration" build tag so a plain
// `go test ./...` never touches a database: only
// `go test -tags=integration ./...` compiles and runs this file.
//
// # Running these tests
//
// 1. Start a throwaway Postgres in podman:
//
//	podman run -d --rm --name torrons-test-db \
//	  -e POSTGRES_USER=myUser \
//	  -e POSTGRES_PASSWORD=myPassword \
//	  -e POSTGRES_DB=databaseName \
//	  -p 5433:5432 \
//	  postgres:16
//
// 2. Apply migrations (golang-migrate CLI, matching MIGRATIONS.md):
//
//	migrate -path migrations \
//	  -database "postgres://myUser:myPassword@localhost:5433/databaseName?sslmode=disable" \
//	  up
//
// 3. Run the integration suite, pointing it at that database via the same
//    DB_* environment variables internal/config and internal/api already
//    read elsewhere in this codebase:
//
//	DB_HOST=localhost DB_PORT=5433 DB_USER=myUser DB_PASSWORD=myPassword \
//	  DB_NAME=databaseName DB_SSL_MODE=disable \
//	  go test -tags=integration ./internal/http/... ./internal/game/...
//
// Note: internal/api.NewDatabaseConnection also runs these same migrations
// automatically on connect, so step 2 is technically redundant if you only
// ever go through that path -- it's spelled out here anyway because it's
// the documented, explicit way to prep a database for this suite, and this
// test file intentionally does NOT import internal/api (it already imports
// internal/http, so this package importing it back would be a cycle) or
// run migrations itself; it assumes the schema already exists.
//
// If DB_* variables are left unset, they default to this project's usual
// local-dev values (see config/config.default.yaml): localhost:5432,
// myUser/myPassword, database "databaseName", sslmode disable.

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"html/template"
	"net/http"
	"net/http/httptest"
	"os"
	"reflect"
	"strconv"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	_ "github.com/lib/pq"
	"github.com/oxtoacart/bpool"

	torrons "github.com/krtffl/torro"
	"github.com/krtffl/torro/internal/domain"
	"github.com/krtffl/torro/internal/repository"
)

// getEnvOrDefault reads an environment variable, falling back to a default
// if unset -- mirroring internal/config's DB_* override behavior without
// pulling in viper/godotenv just for a handful of connection settings.
func getEnvOrDefault(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

// setupIntegrationDB opens a connection to the Postgres instance described
// by DB_* environment variables (see the package doc above), verifying it's
// reachable and already migrated. It does not run migrations itself.
func setupIntegrationDB(t *testing.T) *sql.DB {
	t.Helper()

	port, err := strconv.Atoi(getEnvOrDefault("DB_PORT", "5432"))
	if err != nil {
		t.Fatalf("invalid DB_PORT: %v", err)
	}

	dsn := fmt.Sprintf(
		"host=%s user=%s password=%s dbname=%s port=%d sslmode=%s",
		getEnvOrDefault("DB_HOST", "localhost"),
		getEnvOrDefault("DB_USER", "myUser"),
		getEnvOrDefault("DB_PASSWORD", "myPassword"),
		getEnvOrDefault("DB_NAME", "databaseName"),
		port,
		getEnvOrDefault("DB_SSL_MODE", "disable"),
	)

	db, err := sql.Open("postgres", dsn)
	if err != nil {
		t.Fatalf("failed to open Postgres connection: %v", err)
	}

	if err := db.Ping(); err != nil {
		db.Close()
		t.Fatalf("failed to reach Postgres (is it running and migrated? see this file's package doc for the podman + migrate recipe): %v", err)
	}

	if _, err := db.Exec(`SELECT 1 FROM "Classes" LIMIT 1`); err != nil {
		db.Close()
		t.Fatalf("database doesn't look migrated (querying \"Classes\" failed: %v) -- run the migrate step described in this file's package doc first", err)
	}

	t.Cleanup(func() { db.Close() })

	return db
}

// newIntegrationTemplate parses the real embedded templates, exactly as
// NewHandler does, so handlers that render HTML on success (result's
// pairing.html, bracketMatchVote's bracket-vote-page) don't nil-panic.
func newIntegrationTemplate(t *testing.T) *template.Template {
	t.Helper()

	tmpls, err := template.New("").Funcs(templateFuncs).ParseFS(torrons.Public, "public/templates/*.html")
	if err != nil {
		t.Fatalf("failed to parse templates: %v", err)
	}
	return tmpls
}

// insertTestClass inserts a minimal Classes row directly via SQL --
// domain.ClassRepo exposes no Create method (classes are seed data, not
// created at runtime by any handler), so this is the only way to get one
// into a fresh database for a test.
func insertTestClass(t *testing.T, db *sql.DB, name string) string {
	t.Helper()

	id := uuid.NewString()
	if _, err := db.Exec(
		`INSERT INTO "Classes" ("Id", "Name", "Description") VALUES ($1, $2, $3)`,
		id, name, "integration test class",
	); err != nil {
		t.Fatalf("failed to insert test class: %v", err)
	}
	return id
}

// insertTestTorro inserts a minimal Torrons row directly via SQL --
// domain.TorroRepo, like ClassRepo, exposes no Create method.
func insertTestTorro(t *testing.T, db *sql.DB, classId string, name string, rating float64) string {
	t.Helper()

	id := uuid.NewString()
	if _, err := db.Exec(
		`INSERT INTO "Torrons" ("Id", "Name", "Rating", "Image", "Class") VALUES ($1, $2, $3, $4, $5)`,
		id, name, rating, "test-image.png", classId,
	); err != nil {
		t.Fatalf("failed to insert test torro: %v", err)
	}
	return id
}

// newIntegrationRequest builds a request carrying the given chi URL params
// and an optional user ID in context, matching how UserMiddleware and chi's
// router would have set them up. HX-Request is always set so handlers that
// branch on isHX render just the fragment (skipping header/topbar, which
// aren't relevant to what these tests assert on).
func newIntegrationRequest(method, target string, urlParams map[string]string, userId string) *http.Request {
	req := httptest.NewRequest(method, target, nil)
	req.Header.Set("HX-Request", "true")

	rctx := chi.NewRouteContext()
	for k, v := range urlParams {
		rctx.URLParams.Add(k, v)
	}
	ctx := context.WithValue(req.Context(), chi.RouteCtxKey, rctx)

	if userId != "" {
		ctx = context.WithValue(ctx, userIDKey, userId)
	}

	return req.WithContext(ctx)
}

const floatTolerance = 0.01

func floatsClose(a, b float64) bool {
	diff := a - b
	if diff < 0 {
		diff = -diff
	}
	return diff < floatTolerance
}

// -- Vote casting (handler.go's result) --

func TestIntegration_VoteCasting(t *testing.T) {
	db := setupIntegrationDB(t)
	ctx := context.Background()

	pairingRepo := repository.NewPairingRepo(db)
	torroRepo := repository.NewTorroRepo(db)
	classRepo := repository.NewClassRepo(db)
	resultRepo := repository.NewResultRepo(db)
	userRepo := repository.NewUserRepo(db)
	userEloRepo := repository.NewUserEloSnapshotRepo(db)
	campaignRepo := repository.NewCampaignRepo(db)

	classId := insertTestClass(t, db, "Vote Casting Test Class")
	torro1Id := insertTestTorro(t, db, classId, "Torró Guanyador", 1500)
	torro2Id := insertTestTorro(t, db, classId, "Torró Perdedor", 1500)

	pairing, err := pairingRepo.Create(ctx, &domain.Pairing{
		Torro1: torro1Id,
		Torro2: torro2Id,
		Class:  classId,
	})
	if err != nil {
		t.Fatalf("failed to create test pairing: %v", err)
	}

	user, err := userRepo.Create(ctx, &domain.User{Id: uuid.NewString()})
	if err != nil {
		t.Fatalf("failed to create test user: %v", err)
	}

	now := time.Now().UTC()
	campaign, err := campaignRepo.Create(ctx, &domain.Campaign{
		Name:      "Vote Casting Test Campaign",
		StartDate: now.Add(-1 * time.Hour).Format(time.RFC3339),
		EndDate:   now.Add(1 * time.Hour).Format(time.RFC3339),
		Year:      now.Year(),
		Status:    domain.CampaignStatusActive,
	})
	if err != nil {
		t.Fatalf("failed to create test campaign: %v", err)
	}

	h := &Handler{
		db:           db,
		template:     newIntegrationTemplate(t),
		bpool:        bpool.NewBufferPool(8),
		pairingRepo:  pairingRepo,
		torroRepo:    torroRepo,
		classRepo:    classRepo,
		resultRepo:   resultRepo,
		userRepo:     userRepo,
		userEloRepo:  userEloRepo,
		campaignRepo: campaignRepo,
	}

	// torro1 wins: winnerId is passed as the *query string* "id" param,
	// while the pairing ID is the *path* "id" param -- both literally named
	// "id" in the real route (`/pairings/{id}/vote?id={winnerId}`), so this
	// mirrors that exactly rather than being a copy-paste mistake.
	target := fmt.Sprintf("/pairings/%s/vote?id=%s", pairing.Id, torro1Id)
	req := newIntegrationRequest(http.MethodPost, target, map[string]string{"id": pairing.Id}, user.Id)
	rec := httptest.NewRecorder()

	h.result(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d; body: %s", rec.Code, http.StatusOK, rec.Body.String())
	}

	wantNew1, wantNew2 := UpdateRatings(1500, 1500, true, K)

	// Assert the Results row: winner, before/after ratings, and -- this is
	// the regression this test specifically guards -- that UserId actually
	// got persisted (see repository/postgres_result.go's CreateTx / the
	// "fix(results): persist UserId and CampaignId on vote result creation"
	// history this project already has for this exact bug).
	var (
		winner           string
		rat1Bef, rat2Bef float64
		rat1Aft, rat2Aft float64
		gotUserId        sql.NullString
		gotCampaignId    sql.NullString
	)
	err = db.QueryRowContext(ctx,
		`SELECT "Winner", "Torro1RatingBefore", "Torro2RatingBefore",
		        "Torro1RatingAfter", "Torro2RatingAfter", "UserId", "CampaignId"
		 FROM "Results" WHERE "Pairing" = $1`,
		pairing.Id,
	).Scan(&winner, &rat1Bef, &rat2Bef, &rat1Aft, &rat2Aft, &gotUserId, &gotCampaignId)
	if err != nil {
		t.Fatalf("failed to read back the Results row: %v", err)
	}

	if winner != torro1Id {
		t.Errorf("Results.Winner = %q, want %q", winner, torro1Id)
	}
	if !floatsClose(rat1Bef, 1500) || !floatsClose(rat2Bef, 1500) {
		t.Errorf("before ratings = (%v, %v), want (1500, 1500)", rat1Bef, rat2Bef)
	}
	if !floatsClose(rat1Aft, wantNew1) || !floatsClose(rat2Aft, wantNew2) {
		t.Errorf("after ratings = (%v, %v), want (%v, %v)", rat1Aft, rat2Aft, wantNew1, wantNew2)
	}
	if rat1Aft <= rat1Bef {
		t.Errorf("winner's rating didn't increase: before=%v after=%v", rat1Bef, rat1Aft)
	}
	if rat2Aft >= rat2Bef {
		t.Errorf("loser's rating didn't decrease: before=%v after=%v", rat2Bef, rat2Aft)
	}

	if !gotUserId.Valid || gotUserId.String != user.Id {
		t.Errorf("Results.UserId = %+v, want a valid value equal to %q", gotUserId, user.Id)
	}

	// Regression guard: result() looks up the active campaign and tags the
	// vote with it (soft-attach - see TestIntegration_VoteCasting_NoActiveCampaign
	// for the off-season/no-campaign case, which must still succeed with a
	// nil CampaignId rather than failing the vote).
	if !gotCampaignId.Valid || gotCampaignId.String != campaign.Id {
		t.Errorf("Results.CampaignId = %+v, want a valid value equal to %q", gotCampaignId, campaign.Id)
	}

	// Also assert the Torrons.Rating columns themselves actually moved,
	// not just the historical snapshot in Results.
	var torro1Rating, torro2Rating float64
	if err := db.QueryRowContext(ctx, `SELECT "Rating" FROM "Torrons" WHERE "Id" = $1`, torro1Id).Scan(&torro1Rating); err != nil {
		t.Fatalf("failed to read back torro1's rating: %v", err)
	}
	if err := db.QueryRowContext(ctx, `SELECT "Rating" FROM "Torrons" WHERE "Id" = $1`, torro2Id).Scan(&torro2Rating); err != nil {
		t.Fatalf("failed to read back torro2's rating: %v", err)
	}
	if !floatsClose(torro1Rating, wantNew1) {
		t.Errorf("Torrons.Rating for the winner = %v, want %v", torro1Rating, wantNew1)
	}
	if !floatsClose(torro2Rating, wantNew2) {
		t.Errorf("Torrons.Rating for the loser = %v, want %v", torro2Rating, wantNew2)
	}
}

// TestIntegration_VoteCasting_NoActiveCampaign guards the fail-open half of
// result()'s campaign tagging: voting isn't restricted to the campaign
// window, so with no active campaign (the common case most of the year,
// outside Phase 1) the vote must still succeed, just with a nil
// Results.CampaignId instead of failing.
func TestIntegration_VoteCasting_NoActiveCampaign(t *testing.T) {
	db := setupIntegrationDB(t)
	ctx := context.Background()

	// setupIntegrationDB connects to one shared database for every test in
	// this file (no per-test schema isolation), so another test's active
	// campaign (e.g. TestIntegration_VoteCasting's) can still be sitting in
	// the Campaigns table depending on run order. Defensively neutralize
	// any pre-existing active campaign so this test's premise ("no active
	// campaign") holds regardless of what ran before it.
	if _, err := db.ExecContext(ctx,
		`UPDATE "Campaigns" SET "Status" = $1 WHERE "Status" = $2`,
		domain.CampaignStatusEnded, domain.CampaignStatusActive,
	); err != nil {
		t.Fatalf("failed to clear pre-existing active campaigns: %v", err)
	}

	pairingRepo := repository.NewPairingRepo(db)
	torroRepo := repository.NewTorroRepo(db)
	classRepo := repository.NewClassRepo(db)
	resultRepo := repository.NewResultRepo(db)
	userRepo := repository.NewUserRepo(db)
	userEloRepo := repository.NewUserEloSnapshotRepo(db)
	campaignRepo := repository.NewCampaignRepo(db)

	classId := insertTestClass(t, db, "No Active Campaign Test Class")
	torro1Id := insertTestTorro(t, db, classId, "Torró A", 1500)
	torro2Id := insertTestTorro(t, db, classId, "Torró B", 1500)

	pairing, err := pairingRepo.Create(ctx, &domain.Pairing{
		Torro1: torro1Id,
		Torro2: torro2Id,
		Class:  classId,
	})
	if err != nil {
		t.Fatalf("failed to create test pairing: %v", err)
	}

	user, err := userRepo.Create(ctx, &domain.User{Id: uuid.NewString()})
	if err != nil {
		t.Fatalf("failed to create test user: %v", err)
	}

	h := &Handler{
		db:           db,
		template:     newIntegrationTemplate(t),
		bpool:        bpool.NewBufferPool(8),
		pairingRepo:  pairingRepo,
		torroRepo:    torroRepo,
		classRepo:    classRepo,
		resultRepo:   resultRepo,
		userRepo:     userRepo,
		userEloRepo:  userEloRepo,
		campaignRepo: campaignRepo, // no Campaigns rows exist - GetActive will error
	}

	target := fmt.Sprintf("/pairings/%s/vote?id=%s", pairing.Id, torro1Id)
	req := newIntegrationRequest(http.MethodPost, target, map[string]string{"id": pairing.Id}, user.Id)
	rec := httptest.NewRecorder()

	h.result(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d; body: %s", rec.Code, http.StatusOK, rec.Body.String())
	}

	var gotCampaignId sql.NullString
	if err := db.QueryRowContext(ctx,
		`SELECT "CampaignId" FROM "Results" WHERE "Pairing" = $1`, pairing.Id,
	).Scan(&gotCampaignId); err != nil {
		t.Fatalf("failed to read back the Results row: %v", err)
	}

	if gotCampaignId.Valid {
		t.Errorf("Results.CampaignId = %q, want NULL with no active campaign", gotCampaignId.String)
	}
}

// -- Full bracket lifecycle (bracket_handler.go) --

func TestIntegration_BracketLifecycle(t *testing.T) {
	db := setupIntegrationDB(t)
	ctx := context.Background()

	torroRepo := repository.NewTorroRepo(db)
	classRepo := repository.NewClassRepo(db)
	campaignRepo := repository.NewCampaignRepo(db)
	bracketRepo := repository.NewBracketRepo(db)
	userRepo := repository.NewUserRepo(db)

	// Torrons.Class is never literally "5" (the real "Global" pseudo-class
	// convention) in production; a plain, non-Global class ID like this one
	// is exactly what the rest of the app uses for every real category, so
	// there's nothing special to work around here.
	classId := insertTestClass(t, db, "Bracket Lifecycle Test Class")

	// Seed 4 torrons with distinct ratings so TopNByClass's seed order is
	// deterministic: seed 1 (highest) .. seed 4 (lowest).
	seed1Id := insertTestTorro(t, db, classId, "Seed 1", 1600)
	seed2Id := insertTestTorro(t, db, classId, "Seed 2", 1550)
	seed3Id := insertTestTorro(t, db, classId, "Seed 3", 1500)
	seed4Id := insertTestTorro(t, db, classId, "Seed 4", 1450)

	now := time.Now().UTC()
	campaign, err := campaignRepo.Create(ctx, &domain.Campaign{
		Name:      "Bracket Lifecycle Test Campaign",
		StartDate: now.Add(-1 * time.Hour).Format(time.RFC3339),
		EndDate:   now.Add(1 * time.Hour).Format(time.RFC3339),
		Year:      now.Year(),
		Status:    domain.CampaignStatusActive,
	})
	if err != nil {
		t.Fatalf("failed to create test campaign: %v", err)
	}

	voterA, err := userRepo.Create(ctx, &domain.User{Id: uuid.NewString()})
	if err != nil {
		t.Fatalf("failed to create voter A: %v", err)
	}
	voterB, err := userRepo.Create(ctx, &domain.User{Id: uuid.NewString()})
	if err != nil {
		t.Fatalf("failed to create voter B: %v", err)
	}

	h := &Handler{
		db:           db,
		template:     newIntegrationTemplate(t),
		bpool:        bpool.NewBufferPool(8),
		torroRepo:    torroRepo,
		classRepo:    classRepo,
		campaignRepo: campaignRepo,
		bracketRepo:  bracketRepo,
	}

	// -- 1. bracketCreate: seed a size-4 bracket --

	createTarget := fmt.Sprintf("/bracket/%s/create?size=4", classId)
	createReq := newIntegrationRequest(http.MethodPost, createTarget, map[string]string{"classId": classId}, "")
	createRec := httptest.NewRecorder()

	h.bracketCreate(createRec, createReq)

	if createRec.Code != http.StatusCreated {
		t.Fatalf("bracketCreate status = %d, want %d; body: %s", createRec.Code, http.StatusCreated, createRec.Body.String())
	}

	var bracket domain.Bracket
	if err := json.Unmarshal(createRec.Body.Bytes(), &bracket); err != nil {
		t.Fatalf("failed to decode bracketCreate response: %v", err)
	}

	if bracket.ClassId != classId {
		t.Errorf("bracket.ClassId = %q, want %q", bracket.ClassId, classId)
	}
	if bracket.CampaignId != campaign.Id {
		t.Errorf("bracket.CampaignId = %q, want %q", bracket.CampaignId, campaign.Id)
	}
	if bracket.Size != 4 {
		t.Errorf("bracket.Size = %d, want 4", bracket.Size)
	}
	if bracket.CurrentRound != 1 {
		t.Errorf("bracket.CurrentRound = %d, want 1", bracket.CurrentRound)
	}
	if bracket.Status != domain.BracketStatusInProgress {
		t.Errorf("bracket.Status = %q, want %q", bracket.Status, domain.BracketStatusInProgress)
	}

	entries, err := bracketRepo.ListEntries(ctx, bracket.Id)
	if err != nil {
		t.Fatalf("failed to list bracket entries: %v", err)
	}
	if len(entries) != 4 {
		t.Fatalf("len(entries) = %d, want 4", len(entries))
	}
	seedByTorro := make(map[string]int, len(entries))
	for _, e := range entries {
		seedByTorro[e.TorronId] = e.Seed
	}
	if seedByTorro[seed1Id] != 1 || seedByTorro[seed2Id] != 2 || seedByTorro[seed3Id] != 3 || seedByTorro[seed4Id] != 4 {
		t.Fatalf("unexpected seeding: %+v", seedByTorro)
	}

	round1Matches, err := bracketRepo.ListMatchesByRound(ctx, bracket.Id, 1)
	if err != nil {
		t.Fatalf("failed to list round 1 matches: %v", err)
	}
	if len(round1Matches) != 2 {
		t.Fatalf("len(round1Matches) = %d, want 2", len(round1Matches))
	}

	// Standard seeding for a field of 4 is 1v4, 2v3.
	matchOf := func(matches []*domain.BracketMatch, a, b string) *domain.BracketMatch {
		for _, m := range matches {
			t2 := ""
			if m.Torro2Id != nil {
				t2 = *m.Torro2Id
			}
			if (m.Torro1Id == a && t2 == b) || (m.Torro1Id == b && t2 == a) {
				return m
			}
		}
		return nil
	}

	match1v4 := matchOf(round1Matches, seed1Id, seed4Id)
	match2v3 := matchOf(round1Matches, seed2Id, seed3Id)
	if match1v4 == nil {
		t.Fatalf("expected a seed1-vs-seed4 match in round 1, got %+v", round1Matches)
	}
	if match2v3 == nil {
		t.Fatalf("expected a seed2-vs-seed3 match in round 1, got %+v", round1Matches)
	}
	if match1v4.Status != domain.BracketMatchStatusPending || match2v3.Status != domain.BracketMatchStatusPending {
		t.Fatalf("expected both round 1 matches to be pending, got %q and %q", match1v4.Status, match2v3.Status)
	}

	// -- 2. bracketMatchVote: cast a single vote on only ONE of the two
	// round-1 matches, leaving the other untouched --

	voteTarget := fmt.Sprintf("/bracket/match/%s/vote?winner=%s", match1v4.Id, seed1Id)
	voteReq := newIntegrationRequest(http.MethodPost, voteTarget, map[string]string{"matchId": match1v4.Id}, voterA.Id)
	voteRec := httptest.NewRecorder()

	h.bracketMatchVote(voteRec, voteReq)

	if voteRec.Code != http.StatusOK {
		t.Fatalf("bracketMatchVote status = %d, want %d; body: %s", voteRec.Code, http.StatusOK, voteRec.Body.String())
	}

	// Only one of the two round-1 matches has a vote, so the round isn't
	// "fully voted" yet -- the bracket must still be sitting at round 1.
	afterOneVote, err := bracketRepo.Get(ctx, bracket.Id)
	if err != nil {
		t.Fatalf("failed to reload bracket: %v", err)
	}
	if afterOneVote.CurrentRound != 1 || afterOneVote.Status != domain.BracketStatusInProgress {
		t.Fatalf("bracket after one partial vote = round %d / %q, want round 1 / %q",
			afterOneVote.CurrentRound, afterOneVote.Status, domain.BracketStatusInProgress)
	}

	// -- 3. bracketAdvance: force the round through regardless of the
	// still-untouched match2v3 (0-0, decided by the lower-seed tie-break) --

	advanceReq := newIntegrationRequest(http.MethodPost, "/bracket/"+bracket.Id+"/advance",
		map[string]string{"bracketId": bracket.Id}, "")
	advanceRec := httptest.NewRecorder()

	h.bracketAdvance(advanceRec, advanceReq)

	if advanceRec.Code != http.StatusOK {
		t.Fatalf("bracketAdvance status = %d, want %d; body: %s", advanceRec.Code, http.StatusOK, advanceRec.Body.String())
	}

	var advancedBracket domain.Bracket
	if err := json.Unmarshal(advanceRec.Body.Bytes(), &advancedBracket); err != nil {
		t.Fatalf("failed to decode bracketAdvance response: %v", err)
	}
	if advancedBracket.CurrentRound != 2 {
		t.Fatalf("bracket.CurrentRound after advance = %d, want 2", advancedBracket.CurrentRound)
	}
	if advancedBracket.Status != domain.BracketStatusInProgress {
		t.Fatalf("bracket.Status after advance = %q, want %q", advancedBracket.Status, domain.BracketStatusInProgress)
	}

	// match2v3 was 0-0: the tie-break favours the lower (better) seed, i.e.
	// seed2 over seed3.
	round2Matches, err := bracketRepo.ListMatchesByRound(ctx, bracket.Id, 2)
	if err != nil {
		t.Fatalf("failed to list round 2 matches: %v", err)
	}
	if len(round2Matches) != 1 {
		t.Fatalf("len(round2Matches) = %d, want 1", len(round2Matches))
	}
	final := round2Matches[0]
	finalTorro2 := ""
	if final.Torro2Id != nil {
		finalTorro2 = *final.Torro2Id
	}
	gotFinalists := map[string]bool{final.Torro1Id: true, finalTorro2: true}
	if !gotFinalists[seed1Id] || !gotFinalists[seed2Id] {
		t.Fatalf("expected the final to be seed1 vs seed2 (seed2 winning its 0-0 tie-break over seed3), got %s vs %s",
			final.Torro1Id, finalTorro2)
	}
	if final.Status != domain.BracketMatchStatusPending {
		t.Fatalf("final match status = %q, want %q", final.Status, domain.BracketMatchStatusPending)
	}

	// -- 4. bracketMatchVote on the final: this is the bracket's only
	// round-2 match, so a single vote fully-votes the round and should
	// cascade the bracket straight to completed --

	finalVoteTarget := fmt.Sprintf("/bracket/match/%s/vote?winner=%s", final.Id, seed1Id)
	finalVoteReq := newIntegrationRequest(http.MethodPost, finalVoteTarget, map[string]string{"matchId": final.Id}, voterB.Id)
	finalVoteRec := httptest.NewRecorder()

	h.bracketMatchVote(finalVoteRec, finalVoteReq)

	if finalVoteRec.Code != http.StatusOK {
		t.Fatalf("final bracketMatchVote status = %d, want %d; body: %s", finalVoteRec.Code, http.StatusOK, finalVoteRec.Body.String())
	}

	completed, err := bracketRepo.Get(ctx, bracket.Id)
	if err != nil {
		t.Fatalf("failed to reload bracket after final vote: %v", err)
	}
	if completed.Status != domain.BracketStatusCompleted {
		t.Fatalf("bracket.Status after final vote = %q, want %q", completed.Status, domain.BracketStatusCompleted)
	}
	if completed.ChampionId == nil || *completed.ChampionId != seed1Id {
		t.Fatalf("bracket.ChampionId = %v, want %q", completed.ChampionId, seed1Id)
	}
	if completed.CompletedAt == nil {
		t.Error("expected bracket.CompletedAt to be set once completed")
	}
}

// TestIntegration_DuelAroundOneTorro covers the product page's vote link: a duel around one torró avoids opponents the voter hasn't tried,
// unless there is no other.
func TestIntegration_DuelAroundOneTorro(t *testing.T) {
	db := setupIntegrationDB(t)
	ctx := context.Background()
	pairings := repository.NewPairingRepo(db)
	tastings := repository.NewTastingRepo(db)

	classId := insertTestClass(t, db, "Untried Test Class")
	star := insertTestTorro(t, db, classId, "Protagonista", 1500)
	known := insertTestTorro(t, db, classId, "Conegut", 1500)
	unknown := insertTestTorro(t, db, classId, "Desconegut", 1500)
	byOpponent := map[string]string{}
	for _, opponent := range []string{known, unknown} {
		p, err := pairings.Create(ctx, &domain.Pairing{Torro1: star, Torro2: opponent, Class: classId})
		if err != nil {
			t.Fatalf("failed to create pairing: %v", err)
		}
		byOpponent[opponent] = p.Id
	}
	user, err := repository.NewUserRepo(db).Create(ctx, &domain.User{Id: uuid.NewString()})
	if err != nil {
		t.Fatalf("failed to create test user: %v", err)
	}

	if err := tastings.Set(ctx, user.Id, unknown, false); err != nil {
		t.Fatal(err)
	}
	for range 10 {
		p, err := pairings.GetRandomWith(ctx, classId, star, user.Id)
		if err != nil {
			t.Fatal(err)
		}
		if p.Id != byOpponent[known] {
			t.Fatal("drew an opponent the voter hasn't tried while there was another")
		}
	}
	if err := tastings.Set(ctx, user.Id, known, false); err != nil {
		t.Fatal(err)
	}
	if _, err := pairings.GetRandomWith(ctx, classId, star, user.Id); err != nil {
		t.Errorf("with nothing else left, any opponent will do: %v", err)
	}
	if _, err := pairings.GetRandomWith(ctx, classId, uuid.NewString(), user.Id); err == nil {
		t.Error("a torró outside the class has no duel")
	}
}

// TestIntegration_ShortListFirst covers which duels a class serves: a brand
// arena, those between short-listed products while the voter has enough left;
// any other class, all of them, even if it holds listed products.
func TestIntegration_ShortListFirst(t *testing.T) {
	db := setupIntegrationDB(t)
	ctx := context.Background()
	pairings := repository.NewPairingRepo(db)
	exec := func(query string, args ...any) {
		t.Helper()
		if _, err := db.ExecContext(ctx, query, args...); err != nil {
			t.Fatal(err)
		}
	}

	arena := insertTestClass(t, db, "Short List Arena")
	plain := insertTestClass(t, db, "Short List Plain Class")
	typeId := "test-" + uuid.NewString()[:8]
	exec(`INSERT INTO "ProductTypes" ("Id", "NameCa", "NameEs", "Family") VALUES ($1, $1, $1, 'crema')`, typeId)
	exec(`UPDATE "Classes" SET "ProductType" = $1 WHERE "Id" = $2`, typeId, arena)
	// Leave no arena behind: the server would serve it.
	t.Cleanup(func() {
		exec(`UPDATE "Classes" SET "ProductType" = NULL WHERE "Id" = $1`, arena)
		exec(`DELETE FROM "ProductTypes" WHERE "Id" = $1`, typeId)
	})

	// Six listed products make 15 duels among themselves; two are unlisted.
	// Test products share a brand and have no type of their own, so the
	// one-seat-per-brand-and-type index doesn't apply to them.
	listed := map[string]bool{}
	var ids []string
	for i := range 8 {
		id := insertTestTorro(t, db, plain, fmt.Sprintf("Llista %d", i), 1500)
		ids = append(ids, id)
		if i < 6 {
			listed[id] = true
			exec(`UPDATE "Torrons" SET "ShortList" = true WHERE "Id" = $1`, id)
		}
	}
	for _, class := range []string{arena, plain} {
		for i, a := range ids {
			for _, b := range ids[i+1:] {
				if _, err := pairings.Create(ctx, &domain.Pairing{Torro1: a, Torro2: b, Class: class}); err != nil {
					t.Fatalf("failed to create pairing: %v", err)
				}
			}
		}
	}
	user, err := repository.NewUserRepo(db).Create(ctx, &domain.User{Id: uuid.NewString()})
	if err != nil {
		t.Fatalf("failed to create test user: %v", err)
	}
	// unlisted counts the draws with a product outside the list.
	unlisted := func(class, userId string) int {
		t.Helper()
		n, last := 0, ""
		for range 60 {
			p, err := pairings.GetRandomForUser(ctx, class, last, userId)
			if err != nil {
				t.Fatal(err)
			}
			if p.Id == last {
				t.Fatal("the same duel twice in a row")
			}
			last = p.Id
			if !listed[p.Torro1] || !listed[p.Torro2] {
				n++
			}
		}
		return n
	}

	for _, userId := range []string{user.Id, ""} {
		if n := unlisted(arena, userId); n != 0 {
			t.Errorf("user %q: %d of 60 arena duels left the short list", userId, n)
		}
	}
	// 13 of its 28 duels have an unlisted product.
	if n := unlisted(plain, user.Id); n == 0 {
		t.Error("a class that isn't an arena must ignore the short list")
	}

	// Two untried leave 6 short-list duels: too few to stay on it.
	tastings := repository.NewTastingRepo(db)
	for _, id := range ids[:2] {
		if err := tastings.Set(ctx, user.Id, id, false); err != nil {
			t.Fatal(err)
		}
	}
	if n := unlisted(arena, user.Id); n == 0 {
		t.Error("a voter with few short-list duels left must get the whole arena")
	}
}

// TestIntegration_ClosedEditionSurvivesCatalogueChanges saves a closed
// edition through the real table and reloads it as a restarted server would.
func TestIntegration_ClosedEditionSurvivesCatalogueChanges(t *testing.T) {
	db := setupIntegrationDB(t)
	ctx := context.Background()
	h := &Handler{
		leagueRepo:      repository.NewLeagueRepo(db),
		brandRepo:       repository.NewBrandRepo(db),
		productTypeRepo: repository.NewProductTypeRepo(db),
	}
	// A year no real edition uses, so this never touches a real snapshot.
	ed := edition{Year: 1999, Cutoff: time.Now().Add(-time.Hour)}
	clean := func() {
		frozenEditions.snaps, frozenEditions.provisional = nil, nil
		if _, err := db.Exec(`DELETE FROM "EditionSnapshots" WHERE "Year" = 1999`); err != nil {
			t.Fatal(err)
		}
	}
	clean()
	t.Cleanup(clean)

	first, _, err := h.editionData(ctx, ed, time.Now())
	if err != nil || len(first.Products) == 0 || !editionSaved(ed.Year) {
		t.Fatalf("first load: err=%v saved=%v", err, editionSaved(ed.Year))
	}
	id := first.Products[0].Id
	if _, err := db.Exec(`UPDATE "Torrons" SET "Discontinued" = true WHERE "Id" = $1`, id); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Exec(`UPDATE "Torrons" SET "Discontinued" = false WHERE "Id" = $1`, id) })

	frozenEditions.snaps = nil
	again, _, err := h.editionData(ctx, ed, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(again.Products, first.Products) || again.Duels != first.Duels {
		t.Fatal("the closed edition changed after a product was discontinued")
	}
}
