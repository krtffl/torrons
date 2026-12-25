package api

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	stdhttp "net/http"
	"time"

	"github.com/golang-migrate/migrate/v4"
	"github.com/golang-migrate/migrate/v4/database/postgres"
	_ "github.com/golang-migrate/migrate/v4/source/file"
	"github.com/golang-migrate/migrate/v4/source/iofs"
	"github.com/google/uuid"
	_ "github.com/lib/pq"
	"github.com/oxtoacart/bpool"

	torrons "github.com/krtffl/torro"
	"github.com/krtffl/torro/internal/config"
	"github.com/krtffl/torro/internal/domain"
	"github.com/krtffl/torro/internal/game"
	"github.com/krtffl/torro/internal/http"
	"github.com/krtffl/torro/internal/logger"
	"github.com/krtffl/torro/internal/metrics"
	"github.com/krtffl/torro/internal/repository"
)

type Torrons struct {
	cfg *config.Config
	srv *http.Server
	db  *sql.DB

	eCh chan error
}

func New(c *config.Config, runMigrations bool) *Torrons {
	db, err := NewDatabaseConnection(c.Database, runMigrations)
	if err != nil {
		logger.Fatal("[API - New] - "+
			"Failed to connect to database. %v", err)
	}

	// A buffer pool is created to safely check template
	// execution and properly handle the errors
	// Pool size of 64 balances memory usage with concurrency:
	// - Allows up to 64 concurrent template renderings
	// - Reduces GC pressure by reusing buffers
	// - Typical size for applications with moderate concurrent requests
	bpool := bpool.NewBufferPool(64)

	metrics.RegisterDB(db)

	paringRepo := repository.NewPairingRepo(db)
	torroRepo := repository.NewTorroRepo(db)
	classRepo := repository.NewClassRepo(db)
	resultRepo := repository.NewResultRepo(db)
	userRepo := repository.NewUserRepo(db)
	userEloRepo := repository.NewUserEloSnapshotRepo(db)
	campaignRepo := repository.NewCampaignRepo(db)
	bracketRepo := repository.NewBracketRepo(db)
	adventVoteRepo := repository.NewAdventVoteRepo(db)
	friendCircleRepo := repository.NewFriendCircleRepo(db)
	pressStatsRepo := repository.NewPressStatsRepo(db)
	wrappedStatsRepo := repository.NewWrappedStatsRepo(db)
	personaRepo := repository.NewPersonaRepo(db)
	brandRepo := repository.NewBrandRepo(db)
	productTypeRepo := repository.NewProductTypeRepo(db)
	tastingRepo := repository.NewTastingRepo(db)
	leagueRepo := repository.NewLeagueRepo(db)

	if err := CheckPairingsCreated(db, paringRepo, torroRepo, classRepo); err != nil {
		logger.Fatal("[API - New] - "+
			"Failed to check pairings. %v", err)
	}

	if types, err := loadArenaTypes(db); err != nil {
		logger.Warn("[API - New] - Couldn't load arena types, using defaults. %v", err)
	} else {
		http.SetArenaTypes(types)
	}

	handler := http.NewHandler(
		db,
		bpool,
		paringRepo,
		torroRepo,
		classRepo,
		resultRepo,
		userRepo,
		userEloRepo,
		campaignRepo,
		bracketRepo,
		adventVoteRepo,
		friendCircleRepo,
		pressStatsRepo,
		wrappedStatsRepo,
		personaRepo,
		brandRepo,
		productTypeRepo,
		tastingRepo,
		leagueRepo,
		c.AdminToken,
	)

	handler.EnableArrivals(repository.NewArrivalRepo(db))

	if c.GameEnabled {
		handler.EnableGame(game.NewService(repository.NewGameRepo(db), brandRepo, productTypeRepo))
		logger.Info("[API - New] - 2.0 game enabled under /api/game")
	}

	if c.AdminToken == "" {
		logger.Warn("[API - New] ADMIN_TOKEN is not set - bracket admin endpoints (create/advance) will reject all requests")
	}

	srv := http.New(c.Port, handler, c.TrustedProxies, c.IndexNowKey)

	return &Torrons{
		cfg: c,
		srv: srv,
		db:  db,
		eCh: make(chan error, 1),
	}
}

func (t *Torrons) Run() {
	go func() { t.eCh <- t.srv.Run() }()
	if t.cfg.MetricsPort > 0 {
		go t.serveMetrics()
	}
	func() {
		for err := range t.eCh {
			if err != nil {
				logger.Fatal("[API - Run] - Couldn't run API. %v", err)
			}
		}
	}()
}

// serveMetrics runs the private Prometheus listener. A failure here is
// logged, not fatal: losing metrics must never take the site down.
func (t *Torrons) serveMetrics() {
	mux := stdhttp.NewServeMux()
	mux.Handle("/metrics", metrics.Handler())
	srv := &stdhttp.Server{
		Addr:              fmt.Sprintf(":%d", t.cfg.MetricsPort),
		Handler:           mux,
		ReadHeaderTimeout: 5 * time.Second,
	}
	logger.Info("[API - Metrics] Serving /metrics on port %d", t.cfg.MetricsPort)
	if err := srv.ListenAndServe(); err != nil && !errors.Is(err, stdhttp.ErrServerClosed) {
		logger.Error("[API - Metrics] Metrics listener stopped. %v", err)
	}
}

func (t *Torrons) Shutdown() {
	logger.Info("[API - Shutdown] Shutting down gracefully")

	// Shutdown HTTP server first (stop accepting new requests)
	t.srv.Shutdown()

	// Close database connection
	if err := t.db.Close(); err != nil {
		logger.Error("[API - Shutdown] Failed to close database connection. %v", err)
	} else {
		logger.Info("[API - Shutdown] Database connection closed")
	}

	logger.Info("[API - Shutdown] Shutdown complete")
}

// createGlobalPairings creates strategic pairings for the global category
// Instead of all O(n²) combinations, this creates O(n*k) pairings where:
// - Each torron is compared with top torrons from other categories
// - This allows ELO to converge to a global ranking efficiently
func createGlobalPairings(
	ctx context.Context,
	tx *sql.Tx,
	torroRep domain.TorroRepo,
	globalClassId string,
) (int, error) {
	// Get torrons from each category (1-4), sorted by rating (best first)
	categories := []string{"1", "2", "3", "4"}
	torronsByCategory := make(map[string][]*domain.Torro)

	for _, categoryId := range categories {
		torrons, err := torroRep.ListByClass(ctx, categoryId)
		if err != nil {
			return 0, err
		}
		// Filter out discontinued torrons
		var activeTorrons []*domain.Torro
		for _, t := range torrons {
			if !t.Discontinued {
				activeTorrons = append(activeTorrons, t)
			}
		}
		torronsByCategory[categoryId] = activeTorrons
	}

	pairingsCreated := 0
	pairingsMap := make(map[string]bool) // Prevent duplicates

	// Strategy: Each torron competes with representatives from other categories
	// For thorough comparison, pair each torron with:
	// - Top 5 from each other category (if available)
	// - This ensures cross-category comparisons while keeping count manageable
	const pairingsPerCategory = 5

	for categoryId, torrons := range torronsByCategory {
		for _, torron := range torrons {
			// Pair this torron with top torrons from OTHER categories
			for otherCategoryId, otherTorrons := range torronsByCategory {
				if otherCategoryId == categoryId {
					continue // Skip same category
				}

				// Pair with top N torrons from this other category
				limit := pairingsPerCategory
				if len(otherTorrons) < limit {
					limit = len(otherTorrons)
				}

				for i := 0; i < limit; i++ {
					otherTorron := otherTorrons[i]

					// Create pairing key to prevent duplicates (order-independent)
					var pairingKey string
					if torron.Id < otherTorron.Id {
						pairingKey = torron.Id + ":" + otherTorron.Id
					} else {
						pairingKey = otherTorron.Id + ":" + torron.Id
					}

					// Skip if already created
					if pairingsMap[pairingKey] {
						continue
					}

					pairing := domain.Pairing{
						Torro1: torron.Id,
						Torro2: otherTorron.Id,
						Class:  globalClassId,
					}

					inserted, err := insertPairingTx(ctx, tx, &pairing)
					if err != nil {
						return 0, fmt.Errorf("create global pairing (%s vs %s): %w",
							torron.Id, otherTorron.Id, err)
					}

					pairingsMap[pairingKey] = true
					if inserted {
						pairingsCreated++
					}
				}
			}
		}
	}

	return pairingsCreated, nil
}

// insertPairingTx inserts a single pairing within a transaction, silently
// skipping it if the same matchup (order-independent) already exists for this
// class - see migration idx_pairings_unique_matchup. This makes concurrent
// seeding across two instances that both raced to seed the same class safe:
// whichever loses the row-level conflict just no-ops instead of erroring or
// double-inserting. Returns whether a row was actually inserted, so callers
// can report an accurate created-count even when some inserts are skipped.
func insertPairingTx(ctx context.Context, tx *sql.Tx, p *domain.Pairing) (bool, error) {
	var id string
	err := tx.QueryRowContext(ctx,
		`INSERT INTO "Pairings" ("Id", "Torro1", "Torro2", "Class")
		 VALUES ($1, $2, $3, $4)
		 ON CONFLICT (LEAST("Torro1", "Torro2"), GREATEST("Torro1", "Torro2"), "Class") DO NOTHING
		 RETURNING "Id"`,
		uuid.NewString(), p.Torro1, p.Torro2, p.Class,
	).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil // matchup already exists - not an error
	}
	if err != nil {
		return false, err
	}
	return true, nil
}

// createAllPairs seeds every unordered pair of a regular class's torrons within
// the given transaction.
func createAllPairs(ctx context.Context, tx *sql.Tx, torroRep domain.TorroRepo, classId string) (int, error) {
	t, err := torroRep.ListByClass(ctx, classId)
	if err != nil {
		return 0, err
	}

	created := 0
	for i := 0; i < len(t); i++ {
		for j := i + 1; j < len(t); j++ {
			pairing := domain.Pairing{Torro1: t[i].Id, Torro2: t[j].Id, Class: classId}
			inserted, err := insertPairingTx(ctx, tx, &pairing)
			if err != nil {
				return 0, fmt.Errorf("create pairing (%s vs %s): %w", t[i].Id, t[j].Id, err)
			}
			if inserted {
				created++
			}
		}
	}
	return created, nil
}

// seedArenaPairings inserts every missing cross-brand matchup between active
// products of productType into the arena class, in one statement. Same-brand
// matchups are left out on purpose: the arena is a brand-vs-brand contest,
// and a brand's own products already meet in its line classes.
func seedArenaPairings(ctx context.Context, db *sql.DB, classId, productType string) (int64, error) {
	res, err := db.ExecContext(ctx, `
		INSERT INTO "Pairings" ("Id", "Torro1", "Torro2", "Class")
		SELECT gen_random_uuid()::text, a."Id", b."Id", $1
		FROM "Torrons" a
		JOIN "Torrons" b
		  ON b."Type" = a."Type" AND a."Id" < b."Id" AND a."Brand" <> b."Brand"
		WHERE a."Type" = $2
		  AND a."Discontinued" = false
		  AND b."Discontinued" = false
		ON CONFLICT (LEAST("Torro1", "Torro2"), GREATEST("Torro1", "Torro2"), "Class") DO NOTHING`,
		classId, productType,
	)
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}

// loadArenaTypes lists the product types that have an arena class, in the
// types' display order.
func loadArenaTypes(db *sql.DB) ([]string, error) {
	rows, err := db.Query(`
		SELECT c."ProductType"
		FROM "Classes" c
		JOIN "ProductTypes" pt ON pt."Id" = c."ProductType"
		ORDER BY pt."SortOrder", pt."Id"`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var t string
		if err := rows.Scan(&t); err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

// topUpClassPairings adds the missing all-pairs matchups of a regular
// (non-arena, non-global) class, so a product added to the class later
// still meets every other active product in it. Idempotent.
func topUpClassPairings(ctx context.Context, db *sql.DB, classId string) (int64, error) {
	res, err := db.ExecContext(ctx, `
		INSERT INTO "Pairings" ("Id", "Torro1", "Torro2", "Class")
		SELECT gen_random_uuid()::text, a."Id", b."Id", a."Class"
		FROM "Torrons" a
		JOIN "Torrons" b ON b."Class" = a."Class" AND a."Id" < b."Id"
		WHERE a."Class" = $1
		  AND a."Discontinued" = false
		  AND b."Discontinued" = false
		ON CONFLICT (LEAST("Torro1", "Torro2"), GREATEST("Torro1", "Torro2"), "Class") DO NOTHING`,
		classId,
	)
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}

// globalClassId is the cross-category class, whose pairings come from the
// smart global strategy rather than all-pairs.
const globalClassId = "5"

func CheckPairingsCreated(
	db *sql.DB,
	pairingRep domain.PairingRepo,
	torroRep domain.TorroRepo,
	classRep domain.ClassRepo,
) error {
	ctx := context.Background()
	classes, err := classRep.List(ctx)
	if err != nil {
		return err
	}

	for _, c := range classes {
		if c.IsArena() {
			// Arena pairings are derived from product types, so they are
			// topped up on every boot: a newly added product of the type
			// gets its matchups without any manual step. Idempotent.
			created, err := seedArenaPairings(ctx, db, c.Id, *c.ProductType)
			if err != nil {
				return fmt.Errorf("seed arena %s: %w", c.Id, err)
			}
			logger.Info("[API - New] - %s - %d new arena pairings", c.Name, created)
			continue
		}

		count, err := pairingRep.CountClass(ctx, c.Id)
		if err != nil {
			return err
		}

		if count >= 1 {
			logger.Info("[API - New] - %s - %d pairings already created", c.Name, count)
			if c.Id != globalClassId {
				added, err := topUpClassPairings(ctx, db, c.Id)
				if err != nil {
					return fmt.Errorf("top up class %s: %w", c.Id, err)
				}
				if added > 0 {
					logger.Info("[API - New] - %s - %d new pairings for new products", c.Name, added)
				}
			}
			continue
		}

		logger.Info("[API - New] - %s - Creating pairings", c.Name)

		// Seed a class's pairings inside a single transaction: if any insert
		// fails the whole class rolls back, instead of leaving a permanently
		// partial set that the count<1 guard above would then treat as "done".
		// One commit per class is also far faster than the previous per-row
		// autocommit (thousands of round-trips).
		tx, err := db.Begin()
		if err != nil {
			return err
		}

		var created int
		if c.Id == globalClassId {
			// Global (cross-category) uses the smart pairing strategy.
			created, err = createGlobalPairings(ctx, tx, torroRep, c.Id)
		} else {
			created, err = createAllPairs(ctx, tx, torroRep, c.Id)
		}
		if err != nil {
			_ = tx.Rollback()
			return err
		}
		if err := tx.Commit(); err != nil {
			return err
		}

		logger.Info("[API - New] - %s - Created %d pairings", c.Name, created)
	}

	return nil
}

func NewDatabaseConnection(c config.Database, runMigrations bool) (*sql.DB, error) {
	dsn := fmt.Sprintf(
		"host=%s user=%s password=%s dbname=%s port=%d sslmode=%s",
		c.Host,
		c.User,
		c.Password,
		c.Name,
		c.Port,
		c.SSLMode,
	)

	// creates the connection but does not validate it
	dbConnection, err := sql.Open("postgres", dsn)
	if err != nil {
		return nil, err
	}

	// validates the connection is ok
	if err := dbConnection.Ping(); err != nil {
		return nil, err
	}

	// Configure connection pool to prevent resource exhaustion
	dbConnection.SetMaxOpenConns(25)                 // Maximum total connections (in-use + idle)
	dbConnection.SetMaxIdleConns(5)                  // Maximum idle connections in pool
	dbConnection.SetConnMaxLifetime(5 * time.Minute) // Maximum connection age
	dbConnection.SetConnMaxIdleTime(1 * time.Minute) // Maximum idle time before close

	// This embedded run is the single migration mechanism. Honor the
	// skip-migrations flag here (previously it ran unconditionally, so the flag
	// was a no-op).
	if !runMigrations {
		logger.Info("[API - NewDatabaseConnection] - Skipping migrations (--skip-migrations)")
		return dbConnection, nil
	}

	driver, err := postgres.WithInstance(dbConnection, &postgres.Config{})
	if err != nil {
		return nil, err
	}

	// migration files are embedded
	d, err := iofs.New(torrons.Migrations, "migrations")
	if err != nil {
		return nil, err
	}

	m, err := migrate.NewWithInstance(
		"iofs",
		d,
		"postgres",
		driver)
	if err != nil {
		return nil, err
	}

	err = m.Up()
	if err != nil && err == migrate.ErrNoChange {
		v, _, err := m.Version()
		if err != nil {
			return nil, err
		}

		logger.Info(
			"[API - NewDatabaseConnection] "+
				" - Database already at latest version: %d",
			v,
		)

		return dbConnection, nil
	}
	if err != nil {
		return nil, err
	}

	newV, _, err := m.Version()
	if err != nil {
		return nil, err
	}

	logger.Info("[API - NewDatabaseConnection] "+
		"- Migrated database to version %d", newV)

	return dbConnection, nil
}
