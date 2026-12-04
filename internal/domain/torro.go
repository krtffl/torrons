package domain

import (
	"context"
	"database/sql"
)

type Torro struct {
	Id      string  `db:"Id"     json:"id"`
	Name    string  `db:"Name"   json:"name"`
	Rating  float64 `db:"Rating" json:"rating"`
	Image   string  `db:"Image"  json:"image"`
	Class   string  `db:"Class"  json:"class"`
	Pairing string  `db:"-"      json:"-"`

	// Multi-brand catalogue (added in migration 000021). Brand is a slug into
	// "Brands"; Type a slug into "ProductTypes" (nil only before backfill).
	Brand     string  `db:"Brand"     json:"brand"`
	BrandName string  `db:"BrandName" json:"brand_name"`
	Type      *string `db:"Type"  json:"type,omitempty"`

	// Extended product information (added in migration 000011)
	Description     *string  `db:"Description"     json:"description,omitempty"`
	Weight          *string  `db:"Weight"          json:"weight,omitempty"`
	Price           *float64 `db:"Price"           json:"price,omitempty"`
	ProductUrl      *string  `db:"ProductUrl"      json:"product_url,omitempty"`
	Allergens       []string `db:"Allergens"       json:"allergens,omitempty"`
	MainIngredients []string `db:"MainIngredients" json:"main_ingredients,omitempty"`
	IsVegan         bool     `db:"IsVegan"         json:"is_vegan"`
	IsGlutenFree    bool     `db:"IsGlutenFree"    json:"is_gluten_free"`
	IsLactoseFree   bool     `db:"IsLactoseFree"   json:"is_lactose_free"`
	IsOrganic       bool     `db:"IsOrganic"       json:"is_organic"`
	IntensityLevel  *int     `db:"IntensityLevel"  json:"intensity_level,omitempty"`
	IsNew2025       bool     `db:"IsNew2025"       json:"is_new_2025"`
	Discontinued    bool     `db:"Discontinued"    json:"discontinued"`
	YearAdded       int      `db:"YearAdded"       json:"year_added"`

	WeightGrams *int    `db:"WeightGrams" json:"weight_grams,omitempty"`
	Ean         *string `db:"Ean"         json:"ean,omitempty"`
	Igp         *string `db:"Igp"         json:"igp,omitempty"`
	SourceUrl   *string `db:"SourceUrl"   json:"source_url,omitempty"`
	ImageCredit *string `db:"ImageCredit" json:"image_credit,omitempty"`
}

// TorroFilter holds optional dietary attribute filters used when listing
// torrons. The zero value (all fields false) means "no filtering applied".
type TorroFilter struct {
	IsVegan       bool
	IsGlutenFree  bool
	IsLactoseFree bool
	IsOrganic     bool
	// Brand, when set, restricts to one brand id (e.g. "vicens"). Not a
	// dietary flag, so IsEmpty ignores it.
	Brand string
}

// IsEmpty reports whether no filter flags are set.
func (f TorroFilter) IsEmpty() bool {
	return !f.IsVegan && !f.IsGlutenFree && !f.IsLactoseFree && !f.IsOrganic
}

type TorroRepo interface {
	Get(ctx context.Context, id string) (*Torro, error)
	List(ctx context.Context) ([]*Torro, error)
	ListByClass(ctx context.Context, classId string) ([]*Torro, error)
	// ListFiltered lists torrons optionally scoped to a class and filtered by
	// dietary attributes. An empty classId returns torrons across all
	// classes. Results are ordered by rating (descending).
	ListFiltered(ctx context.Context, classId string, filter TorroFilter) ([]*Torro, error)
	Update(ctx context.Context, id string, rating float64) (*Torro, error)

	// ListByBrand and ListByType return a brand's or a product type's
	// products, ordered by rating (descending). Discontinued products are
	// included; callers filter if needed.
	ListByBrand(ctx context.Context, brandId string) ([]*Torro, error)
	ListByType(ctx context.Context, typeId string) ([]*Torro, error)

	// TopNByClass returns the top N active (non-discontinued) torrons in a
	// class ordered by Rating descending. Used to seed a Phase 2 bracket
	// from Phase 1 ELO ratings. If fewer than n active torrons exist in
	// the class, all of them are returned.
	TopNByClass(ctx context.Context, classId string, n int) ([]*Torro, error)

	// Transaction methods
	GetTx(tx *sql.Tx, ctx context.Context, id string) (*Torro, error)
	UpdateTx(tx *sql.Tx, ctx context.Context, id string, rating float64) (*Torro, error)
}
