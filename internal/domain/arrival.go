package domain

import (
	"context"
	"time"
)

// Arrival is a visitor reaching the site from outside it.
type Arrival struct {
	UserId    string
	Channel   string
	Source    string
	Host      string
	Landing   string
	Confirmed bool
}

// ArrivalRepo stores arrivals.
type ArrivalRepo interface {
	// Record saves an arrival and reports whether it was new, or newly
	// confirmed. A visitor counts once per day and source, and one with no
	// known origin only counts on a day with no other confirmed arrival.
	Record(ctx context.Context, a *Arrival) (bool, error)

	// DeleteBefore removes the arrivals older than t.
	DeleteBefore(ctx context.Context, t time.Time) (int64, error)
}
