package repository

import (
	"context"
	"database/sql"

	"github.com/krtffl/torro/internal/domain"
)

const brandColumns = `"Id", "Name", "Kind", "Retailer", "Manufacturer", "Origin", "Website", "Description"`

type postgresBrandRepo struct {
	db *sql.DB
}

func NewBrandRepo(db *sql.DB) domain.BrandRepo {
	return &postgresBrandRepo{db: db}
}

func scanBrand(row interface{ Scan(...any) error }) (*domain.Brand, error) {
	b := &domain.Brand{}
	if err := row.Scan(
		&b.Id, &b.Name, &b.Kind, &b.Retailer, &b.Manufacturer,
		&b.Origin, &b.Website, &b.Description,
	); err != nil {
		return nil, handleErrors(err)
	}
	return b, nil
}

func (r *postgresBrandRepo) List(ctx context.Context) ([]*domain.Brand, error) {
	rows, err := r.db.QueryContext(ctx,
		`SELECT `+brandColumns+` FROM "Brands" ORDER BY "Name" ASC`)
	if err != nil {
		return nil, handleErrors(err)
	}
	defer rows.Close()

	var brands []*domain.Brand
	for rows.Next() {
		b, err := scanBrand(rows)
		if err != nil {
			return nil, err
		}
		brands = append(brands, b)
	}
	return brands, handleErrors(rows.Err())
}

func (r *postgresBrandRepo) Get(ctx context.Context, id string) (*domain.Brand, error) {
	return scanBrand(r.db.QueryRowContext(ctx,
		`SELECT `+brandColumns+` FROM "Brands" WHERE "Id" = $1`, id))
}

const productTypeColumns = `"Id", "NameCa", "NameEs", "Family", "SortOrder", "Description"`

type postgresProductTypeRepo struct {
	db *sql.DB
}

func NewProductTypeRepo(db *sql.DB) domain.ProductTypeRepo {
	return &postgresProductTypeRepo{db: db}
}

func scanProductType(row interface{ Scan(...any) error }) (*domain.ProductType, error) {
	t := &domain.ProductType{}
	if err := row.Scan(
		&t.Id, &t.NameCa, &t.NameEs, &t.Family, &t.SortOrder, &t.Description,
	); err != nil {
		return nil, handleErrors(err)
	}
	return t, nil
}

func (r *postgresProductTypeRepo) List(ctx context.Context) ([]*domain.ProductType, error) {
	rows, err := r.db.QueryContext(ctx,
		`SELECT `+productTypeColumns+` FROM "ProductTypes" ORDER BY "SortOrder" ASC, "Id" ASC`)
	if err != nil {
		return nil, handleErrors(err)
	}
	defer rows.Close()

	var types []*domain.ProductType
	for rows.Next() {
		t, err := scanProductType(rows)
		if err != nil {
			return nil, err
		}
		types = append(types, t)
	}
	return types, handleErrors(rows.Err())
}

func (r *postgresProductTypeRepo) Get(ctx context.Context, id string) (*domain.ProductType, error) {
	return scanProductType(r.db.QueryRowContext(ctx,
		`SELECT `+productTypeColumns+` FROM "ProductTypes" WHERE "Id" = $1`, id))
}
