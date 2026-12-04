package domain

import "context"

// BrandKind classifies who is behind a brand. It drives the "brand league"
// views: makers compete with makers, and supermarket own-brands get their
// own league.
type BrandKind string

const (
	BrandKindMaker    BrandKind = "maker"
	BrandKindOwnBrand BrandKind = "own_brand"
	BrandKindArtisan  BrandKind = "artisan"
)

// Brand is a torró maker, artisan or retailer own-brand label. Its Id is a
// stable slug (e.g. "vicens", "hacendado") used in URLs.
type Brand struct {
	Id           string    `db:"Id"           json:"id"`
	Name         string    `db:"Name"         json:"name"`
	Kind         BrandKind `db:"Kind"         json:"kind"`
	Retailer     *string   `db:"Retailer"     json:"retailer,omitempty"`
	Manufacturer *string   `db:"Manufacturer" json:"manufacturer,omitempty"`
	Origin       *string   `db:"Origin"       json:"origin,omitempty"`
	Website      *string   `db:"Website"      json:"website,omitempty"`
	Description  *string   `db:"Description"  json:"description,omitempty"`
}

// IsOwnBrand reports whether the brand is a retailer's private label.
func (b *Brand) IsOwnBrand() bool { return b.Kind == BrandKindOwnBrand }

type BrandRepo interface {
	// List returns every brand ordered by name.
	List(ctx context.Context) ([]*Brand, error)
	// Get returns one brand by slug; a missing slug maps to a 404 error.
	Get(ctx context.Context, id string) (*Brand, error)
}

// ProductType is the like-for-like axis: two products of the same type
// (e.g. two "tou" from different brands) are comparable in a duel.
type ProductType struct {
	Id          string  `db:"Id"          json:"id"`
	NameCa      string  `db:"NameCa"      json:"name_ca"`
	NameEs      string  `db:"NameEs"      json:"name_es"`
	Family      string  `db:"Family"      json:"family"`
	SortOrder   int     `db:"SortOrder"   json:"sort_order"`
	Description *string `db:"Description" json:"description,omitempty"`
}

// ProductTypeSpecialty is the catch-all for creative flavours with no
// like-for-like equivalent at other brands.
const ProductTypeSpecialty = "especialitat"

type ProductTypeRepo interface {
	// List returns every product type in display order.
	List(ctx context.Context) ([]*ProductType, error)
	// Get returns one product type by slug; a missing slug maps to a 404 error.
	Get(ctx context.Context, id string) (*ProductType, error)
}
