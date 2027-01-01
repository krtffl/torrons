package repository

import (
	"context"
	"database/sql"

	"github.com/krtffl/torro/internal/domain"
)

type postgresTastingRepo struct {
	db *sql.DB
}

func NewTastingRepo(db *sql.DB) domain.TastingRepo {
	return &postgresTastingRepo{db: db}
}

func (r *postgresTastingRepo) Set(ctx context.Context, userId, torroId string, tried bool) error {
	_, err := r.db.ExecContext(ctx, `
        INSERT INTO "Tastings" ("UserId", "Torro", "Tried", "UpdatedAt")
        VALUES ($1, $2, $3, NOW())
        ON CONFLICT ("UserId", "Torro")
        DO UPDATE SET "Tried" = EXCLUDED."Tried", "UpdatedAt" = NOW()`,
		userId, torroId, tried,
	)
	return handleErrors(err)
}

func (r *postgresTastingRepo) Untried(ctx context.Context, userId string) ([]string, error) {
	rows, err := r.db.QueryContext(ctx, `
        SELECT "Torro" FROM "Tastings"
        WHERE "UserId" = $1 AND NOT "Tried"
        ORDER BY "UpdatedAt" DESC, "Torro"`, userId)
	if err != nil {
		return nil, handleErrors(err)
	}
	defer rows.Close()

	var out []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, handleErrors(err)
		}
		out = append(out, id)
	}
	return out, handleErrors(rows.Err())
}
