package repository

import (
	"context"
	"crypto/rand"
	"database/sql"
	"math/big"

	"github.com/google/uuid"

	"github.com/krtffl/torro/internal/domain"
)

type postgresPairingRepo struct {
	db *sql.DB
}

func NewPairingRepo(db *sql.DB) domain.PairingRepo {
	return &postgresPairingRepo{
		db: db,
	}
}

func (r *postgresPairingRepo) Get(ctx context.Context, id string) (*domain.Pairing, error) {
	row := r.db.QueryRowContext(ctx,
		`
        SELECT "Id", "Torro1", "Torro2", "Class"
        FROM "Pairings"
        WHERE "Id" = $1`,
		id,
	)
	pairing := &domain.Pairing{}
	err := row.Scan(
		&pairing.Id,
		&pairing.Torro1,
		&pairing.Torro2,
		&pairing.Class,
	)
	if err != nil {
		return nil, handleErrors(err)
	}

	return pairing, nil
}

func (r *postgresPairingRepo) Create(ctx context.Context, pairing *domain.Pairing) (
	*domain.Pairing, error,
) {
	err := r.db.QueryRowContext(ctx,
		`
        INSERT INTO "Pairings"
        ("Id", "Torro1", "Torro2", "Class")

        VALUES
        ($1, $2, $3, $4)
        RETURNING "Id"`,
		uuid.NewString(),
		pairing.Torro1,
		pairing.Torro2,
		pairing.Class,
	).Scan(&pairing.Id)
	if err != nil {
		return nil, handleErrors(err)
	}

	return pairing, nil
}

func (r *postgresPairingRepo) List(ctx context.Context) ([]*domain.Pairing, error) {
	rows, err := r.db.QueryContext(ctx,
		`
        SELECT "Id", "Torro1", "Torro2", "Class"
        FROM "Pairings"`,
	)
	if err != nil {
		return nil, handleErrors(err)
	}

	defer rows.Close()
	var pairings []*domain.Pairing

	for rows.Next() {
		pairing := &domain.Pairing{}
		if err := rows.Scan(
			&pairing.Id,
			&pairing.Torro1,
			&pairing.Torro2,
			&pairing.Class,
		); err != nil {
			return nil, handleErrors(err)
		}
		pairings = append(pairings, pairing)
	}

	return pairings, nil
}

func (r *postgresPairingRepo) ListByClass(ctx context.Context, classId string) ([]*domain.Pairing, error) {
	rows, err := r.db.QueryContext(ctx,
		`
        SELECT "Id", "Torro1", "Torro2", "Class"
        FROM "Pairings"
        WHERE "Class" = $1`,
		classId,
	)
	if err != nil {
		return nil, handleErrors(err)
	}

	defer rows.Close()
	var pairings []*domain.Pairing

	for rows.Next() {
		pairing := &domain.Pairing{}
		if err := rows.Scan(
			&pairing.Id,
			&pairing.Torro1,
			&pairing.Torro2,
			&pairing.Class,
		); err != nil {
			return nil, handleErrors(err)
		}
		pairings = append(pairings, pairing)
	}

	return pairings, nil
}

func (r *postgresPairingRepo) GetRandom(ctx context.Context, classId string) (*domain.Pairing, error) {
	// Count the class's active pairings
	var count int
	if err := r.db.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM "Pairings" WHERE "Class" = $1`+activeSQL(""), classId,
	).Scan(&count); err != nil {
		return nil, handleErrors(err)
	}

	// Handle edge case: no pairings available
	if count == 0 {
		return nil, handleErrors(sql.ErrNoRows)
	}

	// Generate cryptographically secure random offset
	// Using crypto/rand instead of math/rand for better security
	offsetBig, err := rand.Int(rand.Reader, big.NewInt(int64(count)))
	if err != nil {
		return nil, handleErrors(err)
	}
	offset := int(offsetBig.Int64())

	row := r.db.QueryRowContext(ctx,
		`
        SELECT "Id", "Torro1", "Torro2", "Class"
        FROM "Pairings"
        WHERE "Class" = $1`+activeSQL("")+`
        LIMIT 1 OFFSET $2`,
		classId,
		offset,
	)
	pairing := &domain.Pairing{}
	err = row.Scan(
		&pairing.Id,
		&pairing.Torro1,
		&pairing.Torro2,
		&pairing.Class,
	)
	if err != nil {
		return nil, handleErrors(err)
	}

	return pairing, nil
}

// GetRandomExcluding mirrors GetRandom but skips excludeId, so the duel served
// right after a vote is never a verbatim repeat of the one just voted on. If
// the class has no other pairing, it falls back to GetRandom.
func (r *postgresPairingRepo) GetRandomExcluding(ctx context.Context, classId, excludeId string) (*domain.Pairing, error) {
	var count int
	if err := r.db.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM "Pairings" WHERE "Class" = $1 AND "Id" <> $2`+activeSQL(""),
		classId, excludeId,
	).Scan(&count); err != nil {
		return nil, handleErrors(err)
	}

	// Only the just-voted pairing exists (or none) — fall back rather than
	// erroring, so a single-pairing class still returns something.
	if count == 0 {
		return r.GetRandom(ctx, classId)
	}

	offsetBig, err := rand.Int(rand.Reader, big.NewInt(int64(count)))
	if err != nil {
		return nil, handleErrors(err)
	}
	offset := int(offsetBig.Int64())

	row := r.db.QueryRowContext(ctx,
		`
        SELECT "Id", "Torro1", "Torro2", "Class"
        FROM "Pairings"
        WHERE "Class" = $1 AND "Id" <> $2`+activeSQL("")+`
        LIMIT 1 OFFSET $3`,
		classId,
		excludeId,
		offset,
	)
	pairing := &domain.Pairing{}
	if err := row.Scan(
		&pairing.Id,
		&pairing.Torro1,
		&pairing.Torro2,
		&pairing.Class,
	); err != nil {
		return nil, handleErrors(err)
	}

	return pairing, nil
}

// activeSQL keeps only pairings whose two products are still sold; a
// discontinued product keeps its history but leaves the duels. alias is the
// "Pairings" table alias ("p.") or "" for the bare table.
func activeSQL(alias string) string {
	// Two equality anti-joins, not IN (Torro1, Torro2): the planner turns
	// the IN form into a nested loop (~6x slower on a 35k-pairing arena).
	return ` AND NOT EXISTS (SELECT 1 FROM "Torrons" dt WHERE dt."Id" = ` + alias + `"Torro1" AND dt."Discontinued")
          AND NOT EXISTS (SELECT 1 FROM "Torrons" dt WHERE dt."Id" = ` + alias + `"Torro2" AND dt."Discontinued")`
}

// untriedFilterSQL drops pairings with a product that user $3 marked as
// untried.
const untriedFilterSQL = `
          AND NOT EXISTS (
              SELECT 1 FROM "Tastings" t
              WHERE t."UserId" = $3 AND NOT t."Tried"
                AND t."Torro" IN (p."Torro1", p."Torro2"))`

// shortListSQL keeps only pairings of a brand arena between two short-listed
// products. Other classes hold some of the same products but have no list.
const shortListSQL = `
          AND EXISTS (SELECT 1 FROM "Classes" c WHERE c."Id" = p."Class" AND c."ProductType" IS NOT NULL)
          AND EXISTS (SELECT 1 FROM "Torrons" sl WHERE sl."Id" = p."Torro1" AND sl."ShortList")
          AND EXISTS (SELECT 1 FROM "Torrons" sl WHERE sl."Id" = p."Torro2" AND sl."ShortList")`

// minShortDuels is how many short-list duels a voter must have left to stay on
// it. With fewer, the same handful would come up again and again.
const minShortDuels = 10

func (r *postgresPairingRepo) GetRandomForUser(ctx context.Context, classId, excludeId, userId string) (*domain.Pairing, error) {
	// The short list first; classes without one, and voters who have ruled
	// most of it out product by product, draw from the whole class.
	pairing, err := r.drawForUser(ctx, classId, excludeId, userId, shortListSQL, minShortDuels)
	if err != nil || pairing != nil {
		return pairing, err
	}
	pairing, err = r.drawForUser(ctx, classId, excludeId, userId, "", 1)
	if err != nil || pairing != nil {
		return pairing, err
	}
	if excludeId == "" {
		return r.GetRandom(ctx, classId)
	}
	return r.GetRandomExcluding(ctx, classId, excludeId)
}

// drawForUser draws one of the class's pairings that scope (extra SQL
// conditions on p) lets through, or nil if there are fewer than atLeast.
func (r *postgresPairingRepo) drawForUser(ctx context.Context, classId, excludeId, userId, scope string, atLeast int) (*domain.Pairing, error) {
	where := `
        FROM "Pairings" p
        WHERE p."Class" = $1 AND p."Id" <> $2` + activeSQL("p.") + untriedFilterSQL + scope

	var count int
	if err := r.db.QueryRowContext(ctx, `SELECT COUNT(*)`+where, classId, excludeId, userId).Scan(&count); err != nil {
		return nil, handleErrors(err)
	}
	if count < atLeast {
		return nil, nil
	}

	offsetBig, err := rand.Int(rand.Reader, big.NewInt(int64(count)))
	if err != nil {
		return nil, handleErrors(err)
	}

	pairing := &domain.Pairing{}
	if err := r.db.QueryRowContext(ctx,
		`SELECT p."Id", p."Torro1", p."Torro2", p."Class"`+where+`
        ORDER BY p."Id"
        LIMIT 1 OFFSET $4`,
		classId, excludeId, userId, offsetBig.Int64(),
	).Scan(&pairing.Id, &pairing.Torro1, &pairing.Torro2, &pairing.Class); err != nil {
		return nil, handleErrors(err)
	}
	return pairing, nil
}

// GetRandomWith draws a random active pairing of the class that includes
// torroId, against an opponent userId hasn't marked as untried if there is one.
func (r *postgresPairingRepo) GetRandomWith(ctx context.Context, classId, torroId, userId string) (*domain.Pairing, error) {
	pairing := &domain.Pairing{}
	// At most a few hundred rows match, so sorting them is cheap.
	if err := r.db.QueryRowContext(ctx, `
        SELECT p."Id", p."Torro1", p."Torro2", p."Class"
        FROM "Pairings" p
        WHERE p."Class" = $1 AND $2 IN (p."Torro1", p."Torro2")`+activeSQL("p.")+`
        ORDER BY EXISTS (
            SELECT 1 FROM "Tastings" t
            WHERE t."UserId" = $3 AND NOT t."Tried"
              AND t."Torro" IN (p."Torro1", p."Torro2") AND t."Torro" <> $2
        ), random()
        LIMIT 1`, classId, torroId, userId,
	).Scan(&pairing.Id, &pairing.Torro1, &pairing.Torro2, &pairing.Class); err != nil {
		return nil, handleErrors(err)
	}
	return pairing, nil
}

// GetDeterministic returns the same pairing for a given (classId, seed) pair
// every time, mirroring GetRandom's offset-based query but using a caller
// supplied seed instead of crypto/rand. An explicit ORDER BY is required
// here (unlike GetRandom) so the OFFSET resolves to the same row on every
// call, request, and replica -- Postgres does not otherwise guarantee row
// order for LIMIT/OFFSET without one.
func (r *postgresPairingRepo) GetDeterministic(ctx context.Context, classId string, seed int64) (*domain.Pairing, error) {
	var count int
	if err := r.db.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM "Pairings" WHERE "Class" = $1`+activeSQL(""), classId,
	).Scan(&count); err != nil {
		return nil, handleErrors(err)
	}

	// Handle edge case: no pairings available
	if count == 0 {
		return nil, handleErrors(sql.ErrNoRows)
	}

	// Normalize the seed into a valid, non-negative offset within range
	offset := seed % int64(count)
	if offset < 0 {
		offset += int64(count)
	}

	row := r.db.QueryRowContext(ctx,
		`
        SELECT "Id", "Torro1", "Torro2", "Class"
        FROM "Pairings"
        WHERE "Class" = $1`+activeSQL("")+`
        ORDER BY "Id"
        LIMIT 1 OFFSET $2`,
		classId,
		offset,
	)
	pairing := &domain.Pairing{}
	err := row.Scan(
		&pairing.Id,
		&pairing.Torro1,
		&pairing.Torro2,
		&pairing.Class,
	)
	if err != nil {
		return nil, handleErrors(err)
	}

	return pairing, nil
}

func (r *postgresPairingRepo) Count(ctx context.Context) (int, error) {
	var count int
	err := r.db.QueryRowContext(ctx,
		`
        SELECT COUNT(*)
        FROM "Pairings"`,
	).Scan(
		&count,
	)
	if err != nil {
		return 0, handleErrors(err)
	}

	return count, nil
}

func (r *postgresPairingRepo) CountClass(ctx context.Context, classId string) (int, error) {
	var count int
	err := r.db.QueryRowContext(ctx,
		`
        SELECT COUNT(*)
        FROM "Pairings"
        WHERE "Class" = $1`,
		classId,
	).Scan(
		&count,
	)
	if err != nil {
		return 0, handleErrors(err)
	}

	return count, nil
}
