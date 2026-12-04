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
