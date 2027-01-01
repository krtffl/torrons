package repository

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/krtffl/torro/internal/domain"
	"github.com/krtffl/torro/internal/rating"
)

type postgresLeagueRepo struct {
	db *sql.DB
}

func NewLeagueRepo(db *sql.DB) domain.LeagueRepo {
	return &postgresLeagueRepo{db: db}
}

// ProductStandings returns the catalogue with ELO ratings and latest prices.
// Duels is left at 0: the published standings fill Rating and Duels from
// the Bradley-Terry fit over Outcomes; see Handler.leagueData.
func (r *postgresLeagueRepo) ProductStandings(ctx context.Context) ([]*domain.ProductStanding, error) {
	rows, err := r.db.QueryContext(ctx, `
        WITH latest_price AS (
            SELECT DISTINCT ON ("Torro") "Torro", "PriceCents", "WeightGrams", "Retailer", "ObservedAt", "SourceUrl"
            FROM "ProductPrices"
            ORDER BY "Torro", "ObservedAt" DESC
        )
        SELECT t."Id", t."Name", t."Image", t."Brand", b."Name", b."Kind", b."Retailer",
               COALESCE(t."Type", ''), t."Rating",
               lp."PriceCents", lp."WeightGrams", lp."Retailer", lp."ObservedAt", lp."SourceUrl"
        FROM "Torrons" t
        JOIN "Brands" b ON b."Id" = t."Brand"
        LEFT JOIN latest_price lp ON lp."Torro" = t."Id"
        WHERE t."Discontinued" = false
        ORDER BY t."Rating" DESC, t."Name" ASC`)
	if err != nil {
		return nil, handleErrors(err)
	}
	defer rows.Close()

	var out []*domain.ProductStanding
	for rows.Next() {
		p := &domain.ProductStanding{}
		if err := rows.Scan(
			&p.Id, &p.Name, &p.Image, &p.Brand, &p.BrandName, &p.BrandKind, &p.Retailer,
			&p.Type, &p.Rating,
			&p.PriceCents, &p.PriceWeightGrams, &p.PriceRetailer, &p.PriceDate, &p.PriceSource,
		); err != nil {
			return nil, handleErrors(err)
		}
		out = append(out, p)
	}
	return out, handleErrors(rows.Err())
}

// Outcomes aggregates every result into (winner, loser, count) rows, one scan
// of Results (via idx_results_pairing). With until set, only results before
// it count, which is how a seasonal edition is frozen.
func (r *postgresLeagueRepo) Outcomes(ctx context.Context, until *time.Time) ([]rating.Outcome, error) {
	rows, err := r.db.QueryContext(ctx, `
        SELECT r."Winner",
               CASE WHEN r."Winner" = p."Torro1" THEN p."Torro2" ELSE p."Torro1" END,
               COUNT(*)
        FROM "Results" r
        JOIN "Pairings" p ON p."Id" = r."Pairing"
        WHERE r."Winner" IN (p."Torro1", p."Torro2")
          -- Timestamp is a naive column filled by NOW() in the session time
          -- zone; going through timestamptz converts the cutoff the same way.
          AND ($1::timestamptz IS NULL OR r."Timestamp" < $1::timestamptz::timestamp)
        GROUP BY 1, 2`, until)
	if err != nil {
		return nil, handleErrors(err)
	}
	return scanOutcomes(rows)
}

// UserOutcomes aggregates one voter's results (via idx_results_user).
func (r *postgresLeagueRepo) UserOutcomes(ctx context.Context, userId string) ([]rating.Outcome, error) {
	rows, err := r.db.QueryContext(ctx, `
        SELECT r."Winner",
               CASE WHEN r."Winner" = p."Torro1" THEN p."Torro2" ELSE p."Torro1" END,
               COUNT(*)
        FROM "Results" r
        JOIN "Pairings" p ON p."Id" = r."Pairing"
        WHERE r."UserId" = $1 AND r."Winner" IN (p."Torro1", p."Torro2")
        GROUP BY 1, 2`, userId)
	if err != nil {
		return nil, handleErrors(err)
	}
	return scanOutcomes(rows)
}

// scanOutcomes reads and closes a (winner, loser, count) result set.
func scanOutcomes(rows *sql.Rows) ([]rating.Outcome, error) {
	defer rows.Close()

	var out []rating.Outcome
	for rows.Next() {
		var o rating.Outcome
		if err := rows.Scan(&o.Winner, &o.Loser, &o.N); err != nil {
			return nil, handleErrors(err)
		}
		out = append(out, o)
	}
	return out, handleErrors(rows.Err())
}

func (r *postgresLeagueRepo) EditionSnapshot(ctx context.Context, year int) ([]byte, error) {
	var data []byte
	err := r.db.QueryRowContext(ctx,
		`SELECT "Data" FROM "EditionSnapshots" WHERE "Year" = $1`, year).Scan(&data)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	return data, handleErrors(err)
}

func (r *postgresLeagueRepo) SaveEditionSnapshot(ctx context.Context, year int, data []byte) error {
	// As text: lib/pq sends []byte as bytea, which jsonb rejects.
	_, err := r.db.ExecContext(ctx, `
        INSERT INTO "EditionSnapshots" ("Year", "Data") VALUES ($1, $2)
        ON CONFLICT ("Year") DO NOTHING`, year, string(data))
	return handleErrors(err)
}
