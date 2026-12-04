package domain

import "context"

// TastingRepo records whether a user has tried a product. Duels skip
// products a user says they haven't tried, so votes come from people who
// know both sides.
type TastingRepo interface {
	// Set upserts the user's answer for one product.
	Set(ctx context.Context, userId, torroId string, tried bool) error
}
