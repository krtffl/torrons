package repository

import (
	"context"
	"database/sql"
	"time"

	"github.com/krtffl/torro/internal/domain"
)

type postgresArrivalRepo struct {
	db *sql.DB
}

func NewArrivalRepo(db *sql.DB) domain.ArrivalRepo {
	return &postgresArrivalRepo{db: db}
}

func (r *postgresArrivalRepo) Record(ctx context.Context, a *domain.Arrival) (bool, error) {
	res, err := r.db.ExecContext(ctx, `
		INSERT INTO "Arrivals" ("UserId", "Channel", "Source", "Host", "Landing", "Confirmed")
		SELECT $1::varchar, $2::varchar, $3::varchar, $4, $5, $6::boolean
		WHERE ($2::varchar <> 'direct' AND $3::varchar <> 'hidden') OR NOT EXISTS (
			SELECT 1 FROM "Arrivals"
			WHERE "UserId" = $1::varchar AND "Day" = (NOW() AT TIME ZONE 'Europe/Madrid')::date
			  AND ("Confirmed" OR NOT $6::boolean))
		ON CONFLICT ("UserId", "Day", "Source") DO UPDATE SET "Confirmed" = TRUE
		WHERE EXCLUDED."Confirmed" AND NOT "Arrivals"."Confirmed"`,
		a.UserId, a.Channel, a.Source, a.Host, a.Landing, a.Confirmed,
	)
	if err != nil {
		return false, handleErrors(err)
	}
	n, err := res.RowsAffected()
	return n > 0, err
}

func (r *postgresArrivalRepo) DeleteBefore(ctx context.Context, t time.Time) (int64, error) {
	res, err := r.db.ExecContext(ctx, `DELETE FROM "Arrivals" WHERE "ArrivedAt" < $1`, t)
	if err != nil {
		return 0, handleErrors(err)
	}
	return res.RowsAffected()
}
