package repository

import (
	"context"
	"database/sql"
	"fmt"
	"strings"

	"github.com/krtffl/torro/internal/domain"
	"github.com/lib/pq"
)

// torroSummaryColumns is the projection used by list queries: enough to
// render a card or a ranking row.
const torroSummaryColumns = `"Id", "Name", "Rating", "Image", "Class", "Brand",
        (SELECT b."Name" FROM "Brands" b WHERE b."Id" = "Torrons"."Brand") AS "BrandName",
        "Type"`

// torroFullColumns is the projection used for a single product page.
const torroFullColumns = torroSummaryColumns + `,
        "Description", "Weight", "Price", "ProductUrl",
        "Allergens", "MainIngredients",
        "IsVegan", "IsGlutenFree", "IsLactoseFree", "IsOrganic",
        "IntensityLevel", "IsNew2025", "Discontinued", "YearAdded",
        "WeightGrams", "Ean", "Igp", "SourceUrl", "ImageCredit"`

type scanner interface{ Scan(...any) error }

func scanTorroSummary(row scanner) (*domain.Torro, error) {
	t := &domain.Torro{}
	if err := row.Scan(&t.Id, &t.Name, &t.Rating, &t.Image, &t.Class, &t.Brand, &t.BrandName, &t.Type); err != nil {
		return nil, handleErrors(err)
	}
	return t, nil
}

func scanTorroFull(row scanner) (*domain.Torro, error) {
	t := &domain.Torro{}
	if err := row.Scan(
		&t.Id, &t.Name, &t.Rating, &t.Image, &t.Class, &t.Brand, &t.BrandName, &t.Type,
		&t.Description, &t.Weight, &t.Price, &t.ProductUrl,
		pq.Array(&t.Allergens), pq.Array(&t.MainIngredients),
		&t.IsVegan, &t.IsGlutenFree, &t.IsLactoseFree, &t.IsOrganic,
		&t.IntensityLevel, &t.IsNew2025, &t.Discontinued, &t.YearAdded,
		&t.WeightGrams, &t.Ean, &t.Igp, &t.SourceUrl, &t.ImageCredit,
	); err != nil {
		return nil, handleErrors(err)
	}
	return t, nil
}

// inClassSQL matches the products that belong to class $N: its own products,
// plus, for a brand arena, every product of the arena's type. Legacy classes
// have no ProductType, so for them this reduces to "Class" = $N.
func inClassSQL(n int) string {
	return fmt.Sprintf(`("Class" = $%[1]d OR "Type" = (SELECT "ProductType" FROM "Classes" WHERE "Id" = $%[1]d))`, n)
}

type postgresTorroRepo struct {
	db *sql.DB
}

func NewTorroRepo(db *sql.DB) domain.TorroRepo {
	return &postgresTorroRepo{
		db: db,
	}
}

// listSummaries runs a summary-projection query and scans every row.
func (r *postgresTorroRepo) listSummaries(ctx context.Context, query string, args ...any) ([]*domain.Torro, error) {
	rows, err := r.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, handleErrors(err)
	}
	defer rows.Close()

	var torrons []*domain.Torro
	for rows.Next() {
		t, err := scanTorroSummary(rows)
		if err != nil {
			return nil, err
		}
		torrons = append(torrons, t)
	}
	return torrons, handleErrors(rows.Err())
}

func (r *postgresTorroRepo) List(ctx context.Context) ([]*domain.Torro, error) {
	return r.listSummaries(ctx, `SELECT `+torroSummaryColumns+` FROM "Torrons"`)
}

func (r *postgresTorroRepo) ListByClass(ctx context.Context, classId string) ([]*domain.Torro, error) {
	return r.listSummaries(ctx,
		`SELECT `+torroSummaryColumns+` FROM "Torrons" WHERE `+inClassSQL(1), classId)
}

func (r *postgresTorroRepo) ListByBrand(ctx context.Context, brandId string) ([]*domain.Torro, error) {
	return r.listSummaries(ctx,
		`SELECT `+torroSummaryColumns+` FROM "Torrons" WHERE "Brand" = $1 ORDER BY "Rating" DESC`, brandId)
}

func (r *postgresTorroRepo) ListByType(ctx context.Context, typeId string) ([]*domain.Torro, error) {
	return r.listSummaries(ctx,
		`SELECT `+torroSummaryColumns+` FROM "Torrons" WHERE "Type" = $1 ORDER BY "Rating" DESC`, typeId)
}

func (r *postgresTorroRepo) Get(ctx context.Context, id string) (*domain.Torro, error) {
	return scanTorroFull(r.db.QueryRowContext(ctx,
		`SELECT `+torroFullColumns+` FROM "Torrons" WHERE "Id" = $1`, id))
}

// ListFiltered lists torrons optionally scoped to a class and filtered by
// dietary attributes. An empty classId returns torrons across all classes.
// Results are ordered by rating (descending) so callers can rely on
// positional ranking.
func (r *postgresTorroRepo) ListFiltered(ctx context.Context, classId string, filter domain.TorroFilter) ([]*domain.Torro, error) {
	query := `
        SELECT ` + torroSummaryColumns + `
        FROM "Torrons"
        WHERE 1 = 1`
	var args []any

	if classId != "" {
		args = append(args, classId)
		query += ` AND ` + inClassSQL(len(args))
	}

	if filter.Brand != "" {
		args = append(args, filter.Brand)
		query += fmt.Sprintf(` AND "Brand" = $%d`, len(args))
	}

	query += dietaryFilterSQL(filter, "")
	query += `
        ORDER BY "Rating" DESC`

	return r.listSummaries(ctx, query, args...)
}

// dietaryFilterSQL builds SQL "AND" conditions for the given dietary filter
// flags. alias, if non-empty, is used to qualify the column names (e.g.
// "t." when the "Torrons" table is joined under an alias).
func dietaryFilterSQL(filter domain.TorroFilter, alias string) string {
	var b strings.Builder
	if filter.IsVegan {
		fmt.Fprintf(&b, ` AND %s"IsVegan" = true`, alias)
	}
	if filter.IsGlutenFree {
		fmt.Fprintf(&b, ` AND %s"IsGlutenFree" = true`, alias)
	}
	if filter.IsLactoseFree {
		fmt.Fprintf(&b, ` AND %s"IsLactoseFree" = true`, alias)
	}
	if filter.IsOrganic {
		fmt.Fprintf(&b, ` AND %s"IsOrganic" = true`, alias)
	}
	return b.String()
}

// TopNByClass returns the top N active torrons in a class ordered by
// Rating descending, for seeding a Phase 2 bracket.
func (r *postgresTorroRepo) TopNByClass(ctx context.Context, classId string, n int) ([]*domain.Torro, error) {
	return r.listSummaries(ctx, `
        SELECT `+torroSummaryColumns+`
        FROM "Torrons"
        WHERE `+inClassSQL(1)+`
          AND "Discontinued" = false
        ORDER BY "Rating" DESC
        LIMIT $2`,
		classId, n,
	)
}

func (r *postgresTorroRepo) Update(ctx context.Context, id string, rating float64) (*domain.Torro, error) {
	return scanTorroFull(r.db.QueryRowContext(ctx,
		`UPDATE "Torrons" SET "Rating" = $2 WHERE "Id" = $1 RETURNING `+torroFullColumns,
		id, rating,
	))
}

// Transaction methods

// GetTx reads a torró row inside a transaction and takes a FOR UPDATE row
// lock. It is used exclusively by the vote path (Handler.result), which does a
// read-modify-write of "Rating"; the lock serializes concurrent votes on the
// same torró so they can no longer read the same pre-image and clobber each
// other's rating update (lost update). Callers must acquire these locks in a
// deterministic order (sorted by id) to avoid deadlocks.
func (r *postgresTorroRepo) GetTx(tx *sql.Tx, ctx context.Context, id string) (*domain.Torro, error) {
	return scanTorroSummary(tx.QueryRowContext(ctx,
		`SELECT `+torroSummaryColumns+` FROM "Torrons" WHERE "Id" = $1 FOR UPDATE`, id))
}

func (r *postgresTorroRepo) UpdateTx(tx *sql.Tx, ctx context.Context, id string, rating float64) (*domain.Torro, error) {
	return scanTorroFull(tx.QueryRowContext(ctx,
		`UPDATE "Torrons" SET "Rating" = $2 WHERE "Id" = $1 RETURNING `+torroFullColumns,
		id, rating,
	))
}
