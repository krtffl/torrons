package domain

import (
	"context"
	"fmt"
	"time"

	"github.com/krtffl/torro/internal/rating"
)

// GameMode is the question a round asks. The values are stored and appear in
// URLs, so they follow the site's Catalan slugs.
type GameMode string

const (
	ModeBrands  GameMode = "marques" // which brand do you like most?
	ModeFlavour GameMode = "sabor"   // who makes this flavour best?
	ModeRange   GameMode = "marca"   // which of this brand's torrons?
	ModeAll     GameMode = "tots"    // any torró against any other
)

// RoundContext identifies the question: the mode plus the flavour or brand it
// is about. Flavour is set only for ModeFlavour, Brand only for ModeRange.
type RoundContext struct {
	Mode    GameMode `json:"mode"`
	Flavour string   `json:"flavour,omitempty"`
	Brand   string   `json:"brand,omitempty"`
}

type RoundStatus string

const (
	RoundOpen   RoundStatus = "open"
	RoundPicked RoundStatus = "picked"
	RoundPassed RoundStatus = "passed"
)

// RoundCard is one option of a round: a brand in ModeBrands, a torró
// otherwise.
type RoundCard struct {
	Slot    int
	Subject string
	// Untried marks a card the voter swapped out. It never counts.
	Untried bool
}

// Round is one question put to one voter.
type Round struct {
	Id     string
	UserId string
	RoundContext
	Status     RoundStatus
	PickedSlot int // 0 until picked
	Cards      []RoundCard
}

// Live returns the cards still on the table, in slot order.
func (r *Round) Live() []RoundCard {
	var out []RoundCard
	for _, c := range r.Cards {
		if !c.Untried {
			out = append(out, c)
		}
	}
	return out
}

// Card returns the live card for a torró or brand id. Votes name the card, not
// its slot, so a double tap can't land on whatever replaced it.
func (r *Round) Card(subject string) (RoundCard, bool) {
	for _, c := range r.Live() {
		if c.Subject == subject {
			return c, true
		}
	}
	return RoundCard{}, false
}

// Season is a window of votes with its own tables. EndsAt is exclusive.
type Season struct {
	Id       string    `json:"id"`
	Name     string    `json:"name"`
	StartsAt time.Time `json:"starts_at"`
	EndsAt   time.Time `json:"ends_at"`
}

// GameTorro is one active product with what the game needs to draw, filter
// and list it.
type GameTorro struct {
	Id        string    `json:"id"`
	Name      string    `json:"name"`
	Image     string    `json:"image"`
	Brand     string    `json:"brand"`
	BrandName string    `json:"brand_name"`
	BrandKind BrandKind `json:"brand_kind"`
	Flavour   string    `json:"flavour"`
	Family    string    `json:"family"`
	Igp       string    `json:"igp,omitempty"`
	SugarFree bool      `json:"sugar_free"`
	// EurPerKg is the latest observed price per kilo, 0 when unknown.
	EurPerKg float64 `json:"eur_per_kg,omitempty"`
}

// ComparisonScope selects which votes a table is built from. The zero value
// is every vote ever cast.
type ComparisonScope struct {
	Since *time.Time
	Until *time.Time // exclusive
	// UserId restricts to one voter's own votes.
	UserId string
}

// VoterMemory is what the game knows about a voter when drawing cards.
type VoterMemory struct {
	Untried       map[string]bool // torrons marked "no l'he tastat"
	Known         map[string]bool // torrons picked before or marked as tasted
	UnknownBrands map[string]bool // brands marked "no la conec"
	// Recent holds the last closed rounds, newest first.
	Recent []*Round
}

var (
	// ErrRoundClosed is returned when acting on a round that was already
	// answered, passed or replaced, or undoing one that can't be undone.
	ErrRoundClosed = fmt.Errorf("%s: this round is closed", RoundClosedError)
	// ErrNotEnoughCards is returned when fewer than two cards are left for a
	// voter, once those they don't know are taken out.
	ErrNotEnoughCards = fmt.Errorf("%s: fewer than two cards left to compare", NotEnoughCardsError)
)

type GameRepo interface {
	// Catalogue lists every active product.
	Catalogue(ctx context.Context) ([]*GameTorro, error)
	// Season returns the latest season started by now, or nil before any.
	Season(ctx context.Context, now time.Time) (*Season, error)

	// TorroOutcomes aggregates duels ("Results") and torró rounds into
	// winner/loser counts; BrandOutcomes does so for brand rounds. Both limit
	// how much one voter can weigh; see the implementation.
	TorroOutcomes(ctx context.Context, scope ComparisonScope) ([]rating.Outcome, error)
	BrandOutcomes(ctx context.Context, scope ComparisonScope) ([]rating.Outcome, error)

	Memory(ctx context.Context, userId string) (*VoterMemory, error)
	SetTried(ctx context.Context, userId, torroId string, tried bool) error
	SetBrandKnown(ctx context.Context, userId, brandId string, known bool) error
	// PickCounts is how many rounds the voter has answered, per question.
	PickCounts(ctx context.Context, userId string) (map[RoundContext]int, error)

	// Round returns the voter's round; someone else's is a not-found error.
	Round(ctx context.Context, userId, id string) (*Round, error)
	// OpenRound returns the voter's open round for a question, or nil.
	OpenRound(ctx context.Context, userId string, rc RoundContext) (*Round, error)
	// CreateRound stores a new open round and sets its Id. It fails with a
	// duplicate-key error if the question already has an open one.
	CreateRound(ctx context.Context, r *Round) error
	Pick(ctx context.Context, userId, id, subject string) (*Round, error)
	Pass(ctx context.Context, userId, id string) error
	// Swap marks card as unknown to the voter and puts replacement in its
	// slot. With a nil replacement the slot stays empty, and the round is
	// closed as passed if that leaves fewer than two cards.
	Swap(ctx context.Context, userId, id string, card RoundCard, replacement *RoundCard) (*Round, error)
	// Undo reopens the voter's latest pick if it was made after since,
	// dropping the round drawn in its place.
	Undo(ctx context.Context, userId, id string, since time.Time) (*Round, error)
}
