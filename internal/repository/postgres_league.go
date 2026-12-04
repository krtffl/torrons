package repository

import (
	"context"
	"database/sql"

	"github.com/krtffl/torro/internal/domain"
)

type postgresLeagueRepo struct {
	db *sql.DB
}

func NewLeagueRepo(db *sql.DB) domain.LeagueRepo {
	return &postgresLeagueRepo{db: db}
}

// ProductStandings scans Results once (via idx_results_pairing) to count each
// product's duels, so callers should cache it; see Handler.leagueData.
func (r *postgresLeagueRepo) ProductStandings(ctx context.Context) ([]*domain.ProductStanding, error) {
	rows, err := r.db.QueryContext(ctx, `
        WITH duels AS (
            SELECT x.torro, COUNT(*) AS n
            FROM (
                SELECT p."Torro1" AS torro FROM "Results" r JOIN "Pairings" p ON p."Id" = r."Pairing"
                UNION ALL
                SELECT p."Torro2" AS torro FROM "Results" r JOIN "Pairings" p ON p."Id" = r."Pairing"
            ) x
            GROUP BY x.torro
        ),
        latest_price AS (
            SELECT DISTINCT ON ("Torro") "Torro", "PriceCents", "WeightGrams", "Retailer"
            FROM "ProductPrices"
            ORDER BY "Torro", "ObservedAt" DESC
        )
        SELECT t."Id", t."Name", t."Image", t."Brand", b."Name", b."Kind", b."Retailer",
               COALESCE(t."Type", ''), t."Rating", COALESCE(d.n, 0),
               lp."PriceCents", lp."WeightGrams", lp."Retailer"
        FROM "Torrons" t
        JOIN "Brands" b ON b."Id" = t."Brand"
        LEFT JOIN duels d ON d.torro = t."Id"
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
			&p.Type, &p.Rating, &p.Duels,
			&p.PriceCents, &p.PriceWeightGrams, &p.PriceRetailer,
		); err != nil {
			return nil, handleErrors(err)
		}
		out = append(out, p)
	}
	return out, handleErrors(rows.Err())
}
