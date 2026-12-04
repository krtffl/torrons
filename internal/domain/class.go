package domain

import "context"

type Class struct {
	Id          string `db:"Id"          json:"id"`
	Name        string `db:"Name"        json:"name"`
	Description string `db:"Description" json:"description"`
	// ProductType is set for a brand arena: a class whose duels are
	// cross-brand matchups of one product type (migration 000022). Its
	// members are every product of that type, whatever their own Class.
	ProductType *string `db:"ProductType" json:"product_type,omitempty"`
}

// IsArena reports whether the class is a cross-brand product-type arena.
func (c *Class) IsArena() bool { return c.ProductType != nil }

type ClassRepo interface {
	List(ctx context.Context) ([]*Class, error)
}
