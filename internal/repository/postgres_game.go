package repository

import (
	"context"
	"database/sql"
	"errors"
	"regexp"
	"time"

	"github.com/google/uuid"

	"github.com/krtffl/torro/internal/domain"
	"github.com/krtffl/torro/internal/rating"
)

// maxVoterWins caps how many wins, and separately how many losses, one voter
// can add to a single torró or brand in the public tables: three full rounds'
// worth. At most 18 comparisons in all, it stays under the 20 a standing needs
// to lose its low-data tag, so no single voter can settle a place.
const maxVoterWins = 9

// recentRounds is how far back a card set must not repeat.
const recentRounds = 20

type postgresGameRepo struct {
	db    *sql.DB
	users domain.UserRepo
}

func NewGameRepo(db *sql.DB) domain.GameRepo {
	return &postgresGameRepo{db: db, users: NewUserRepo(db)}
}

// sugarFree recognises the "no added sugar" claim in a product name. The
// catalogue has no field for it, and every brand puts it on the pack name.
// "-30% azúcares" is a reduction, not sugar-free.
var sugarFree = regexp.MustCompile(`(?i)(sin|sense|s/) *(az[uú]car|sucre)|\b0% *(az[uú]car|sucre)`)

func (r *postgresGameRepo) Catalogue(ctx context.Context) ([]*domain.GameTorro, error) {
	rows, err := r.db.QueryContext(ctx, `
        WITH latest_price AS (
            SELECT DISTINCT ON ("Torro") "Torro", "PriceCents", "WeightGrams"
            FROM "ProductPrices"
            ORDER BY "Torro", "ObservedAt" DESC
        )
        SELECT t."Id", t."Name", t."Image", t."Brand", b."Name", b."Kind",
               pt."Id", pt."Family", COALESCE(t."Igp", ''),
               COALESCE(lp."PriceCents" * 10.0 / lp."WeightGrams", 0)
        FROM "Torrons" t
        JOIN "Brands" b ON b."Id" = t."Brand"
        JOIN "ProductTypes" pt ON pt."Id" = COALESCE(t."Type", $1)
        LEFT JOIN latest_price lp ON lp."Torro" = t."Id"
        WHERE t."Discontinued" = false
        ORDER BY t."Id"`, domain.ProductTypeSpecialty)
	if err != nil {
		return nil, handleErrors(err)
	}
	defer rows.Close()

	var out []*domain.GameTorro
	for rows.Next() {
		t := &domain.GameTorro{}
		if err := rows.Scan(&t.Id, &t.Name, &t.Image, &t.Brand, &t.BrandName, &t.BrandKind,
			&t.Flavour, &t.Family, &t.Igp, &t.EurPerKg); err != nil {
			return nil, handleErrors(err)
		}
		t.SugarFree = sugarFree.MatchString(t.Name)
		out = append(out, t)
	}
	return out, handleErrors(rows.Err())
}

func (r *postgresGameRepo) Season(ctx context.Context, now time.Time) (*domain.Season, error) {
	s := &domain.Season{}
	err := r.db.QueryRowContext(ctx, `
        SELECT "Id", "Name", "StartsAt", "EndsAt" FROM "Seasons"
        WHERE "StartsAt" <= $1
        ORDER BY "StartsAt" DESC LIMIT 1`, now,
	).Scan(&s.Id, &s.Name, &s.StartsAt, &s.EndsAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, handleErrors(err)
	}
	return s, nil
}

// roundComparisonsSQL turns each answered round into one row per beaten card.
// column is the card column that holds the subject.
func roundComparisonsSQL(column string) string {
	return `
            SELECT r."UserId" AS voter, r."Id" AS vote, w.` + column + ` AS winner,
                   l.` + column + ` AS loser, r."ClosedAt" AS at
            FROM "Rounds" r
            JOIN "RoundCards" w ON w."Round" = r."Id" AND w."Slot" = r."PickedSlot" AND NOT w."Untried"
            JOIN "RoundCards" l ON l."Round" = r."Id" AND l."Slot" <> r."PickedSlot" AND NOT l."Untried"
            WHERE r."Status" = 'picked' AND w.` + column + ` IS NOT NULL AND l.` + column + ` IS NOT NULL`
}

// duelComparisonsSQL is the same shape for the 1 vs 1 votes in "Results".
// "Timestamp" is a naive column filled by NOW() in the session time zone, and
// the cast reads it back in that zone.
const duelComparisonsSQL = `
            SELECT r."UserId", r."Id", r."Winner",
                   CASE WHEN r."Winner" = p."Torro1" THEN p."Torro2" ELSE p."Torro1" END,
                   r."Timestamp"::timestamptz
            FROM "Results" r
            JOIN "Pairings" p ON p."Id" = r."Pairing"
            WHERE r."Winner" IN (p."Torro1", p."Torro2")`

func (r *postgresGameRepo) TorroOutcomes(ctx context.Context, scope domain.ComparisonScope) ([]rating.Outcome, error) {
	return r.outcomes(ctx, duelComparisonsSQL+` UNION ALL `+roundComparisonsSQL(`"Torro"`), scope)
}

func (r *postgresGameRepo) BrandOutcomes(ctx context.Context, scope domain.ComparisonScope) ([]rating.Outcome, error) {
	return r.outcomes(ctx, roundComparisonsSQL(`"Brand"`), scope)
}

// outcomes counts comparisons as opinions, not taps: a voter has one say on
// each pair (their latest), and weighs at most maxVoterWins on any subject. A
// voter's own table skips that cap. Votes with no known voter each stand alone.
func (r *postgresGameRepo) outcomes(ctx context.Context, comparisons string, scope domain.ComparisonScope) ([]rating.Outcome, error) {
	rows, err := r.db.QueryContext(ctx, `
        WITH comparisons (voter, vote, winner, loser, at) AS (`+comparisons+`
        ), latest AS (
            SELECT DISTINCT ON (COALESCE(voter, vote), LEAST(winner, loser), GREATEST(winner, loser))
                   COALESCE(voter, vote) AS voter, winner, loser, at
            FROM comparisons
            WHERE ($1::timestamptz IS NULL OR at >= $1)
              AND ($2::timestamptz IS NULL OR at < $2)
              AND ($3 = '' OR voter = $3)
            ORDER BY COALESCE(voter, vote), LEAST(winner, loser), GREATEST(winner, loser), at DESC, vote
        ), counted AS (
            SELECT winner, loser,
                   ROW_NUMBER() OVER (PARTITION BY voter, winner ORDER BY at DESC, loser) AS nth_win,
                   ROW_NUMBER() OVER (PARTITION BY voter, loser ORDER BY at DESC, winner) AS nth_loss
            FROM latest
        )
        SELECT winner, loser, COUNT(*)
        FROM counted
        WHERE $3 <> '' OR (nth_win <= $4 AND nth_loss <= $4)
        GROUP BY 1, 2
        ORDER BY 1, 2`, scope.Since, scope.Until, scope.UserId, maxVoterWins)
	if err != nil {
		return nil, handleErrors(err)
	}
	defer rows.Close()

	var out []rating.Outcome
	for rows.Next() {
		var o rating.Outcome
		if err := rows.Scan(&o.Winner, &o.Loser, &o.N); err != nil {
			return nil, handleErrors(err)
		}
		out = append(out, o)
	}
	return out, handleErrors(rows.Err())
}

func (r *postgresGameRepo) Memory(ctx context.Context, userId string) (*domain.VoterMemory, error) {
	m := &domain.VoterMemory{
		Untried:       map[string]bool{},
		Known:         map[string]bool{},
		UnknownBrands: map[string]bool{},
	}
	rows, err := r.db.QueryContext(ctx, `
        SELECT 'tasting', "Torro", "Tried" FROM "Tastings" WHERE "UserId" = $1
        UNION ALL
        SELECT 'brand', "Brand", false FROM "UnknownBrands" WHERE "UserId" = $1
        UNION ALL
        SELECT 'pick', c."Torro", true
        FROM "Rounds" r
        JOIN "RoundCards" c ON c."Round" = r."Id" AND c."Slot" = r."PickedSlot" AND NOT c."Untried"
        WHERE r."UserId" = $1 AND r."Status" = 'picked' AND c."Torro" IS NOT NULL
        UNION ALL
        SELECT 'pick', "Winner", true FROM "Results" WHERE "UserId" = $1`, userId)
	if err != nil {
		return nil, handleErrors(err)
	}
	defer rows.Close()
	for rows.Next() {
		var source, id string
		var tried bool
		if err := rows.Scan(&source, &id, &tried); err != nil {
			return nil, handleErrors(err)
		}
		switch {
		case source == "brand":
			m.UnknownBrands[id] = true
		case tried:
			m.Known[id] = true
		default:
			m.Untried[id] = true
		}
	}
	if err := rows.Err(); err != nil {
		return nil, handleErrors(err)
	}
	// An explicit "no l'he tastat" wins over an earlier pick.
	for id := range m.Untried {
		delete(m.Known, id)
	}

	m.Recent, err = queryRounds(ctx, r.db, `
        r."Id" IN (
            SELECT "Id" FROM "Rounds" WHERE "UserId" = $1 AND "Status" <> 'open'
            ORDER BY "ClosedAt" DESC LIMIT $2)
        ORDER BY r."ClosedAt" DESC, r."Id", c."Slot"`, userId, recentRounds)
	return m, err
}

func (r *postgresGameRepo) SetTried(ctx context.Context, userId, torroId string, tried bool) error {
	return setTried(ctx, r.db, userId, torroId, tried)
}

func (r *postgresGameRepo) SetBrandKnown(ctx context.Context, userId, brandId string, known bool) error {
	return setBrandKnown(ctx, r.db, userId, brandId, known)
}

// querier is what *sql.DB and *sql.Tx share.
type querier interface {
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
}

func setTried(ctx context.Context, q querier, userId, torroId string, tried bool) error {
	_, err := q.ExecContext(ctx, `
        INSERT INTO "Tastings" ("UserId", "Torro", "Tried", "UpdatedAt")
        VALUES ($1, $2, $3, NOW())
        ON CONFLICT ("UserId", "Torro")
        DO UPDATE SET "Tried" = EXCLUDED."Tried", "UpdatedAt" = NOW()`, userId, torroId, tried)
	return handleErrors(err)
}

func setBrandKnown(ctx context.Context, q querier, userId, brandId string, known bool) error {
	query := `INSERT INTO "UnknownBrands" ("UserId", "Brand") VALUES ($1, $2) ON CONFLICT DO NOTHING`
	if known {
		query = `DELETE FROM "UnknownBrands" WHERE "UserId" = $1 AND "Brand" = $2`
	}
	_, err := q.ExecContext(ctx, query, userId, brandId)
	return handleErrors(err)
}

func (r *postgresGameRepo) PickCounts(ctx context.Context, userId string) (map[domain.RoundContext]int, error) {
	rows, err := r.db.QueryContext(ctx, `
        SELECT "Mode", COALESCE("Flavour", ''), COALESCE("Brand", ''), COUNT(*)
        FROM "Rounds"
        WHERE "UserId" = $1 AND "Status" = 'picked'
        GROUP BY 1, 2, 3`, userId)
	if err != nil {
		return nil, handleErrors(err)
	}
	defer rows.Close()
	out := map[domain.RoundContext]int{}
	for rows.Next() {
		var rc domain.RoundContext
		var n int
		if err := rows.Scan(&rc.Mode, &rc.Flavour, &rc.Brand, &n); err != nil {
			return nil, handleErrors(err)
		}
		out[rc] = n
	}
	return out, handleErrors(rows.Err())
}

// queryRounds loads rounds with their cards. where is trusted SQL over r
// ("Rounds") and c ("RoundCards"), and must keep a round's rows together.
func queryRounds(ctx context.Context, q querier, where string, args ...any) ([]*domain.Round, error) {
	rows, err := q.QueryContext(ctx, `
        SELECT r."Id", COALESCE(r."UserId", ''), r."Mode", COALESCE(r."Flavour", ''), COALESCE(r."Brand", ''),
               r."Status", COALESCE(r."PickedSlot", 0),
               c."Slot", COALESCE(c."Torro", c."Brand"), c."Untried"
        FROM "Rounds" r
        JOIN "RoundCards" c ON c."Round" = r."Id"
        WHERE `+where, args...)
	if err != nil {
		return nil, handleErrors(err)
	}
	defer rows.Close()
	var out []*domain.Round
	for rows.Next() {
		rd := &domain.Round{}
		var c domain.RoundCard
		if err := rows.Scan(&rd.Id, &rd.UserId, &rd.Mode, &rd.Flavour, &rd.Brand,
			&rd.Status, &rd.PickedSlot, &c.Slot, &c.Subject, &c.Untried); err != nil {
			return nil, handleErrors(err)
		}
		if len(out) == 0 || out[len(out)-1].Id != rd.Id {
			out = append(out, rd)
		}
		last := out[len(out)-1]
		last.Cards = append(last.Cards, c)
	}
	return out, handleErrors(rows.Err())
}

func roundById(ctx context.Context, q querier, userId, id string) (*domain.Round, error) {
	rounds, err := queryRounds(ctx, q, `r."Id" = $1 AND r."UserId" = $2 ORDER BY c."Slot", c."Id"`, id, userId)
	if err != nil {
		return nil, err
	}
	if len(rounds) == 0 {
		return nil, errNotFound()
	}
	return rounds[0], nil
}

func (r *postgresGameRepo) Round(ctx context.Context, userId, id string) (*domain.Round, error) {
	return roundById(ctx, r.db, userId, id)
}

func (r *postgresGameRepo) OpenRound(ctx context.Context, userId string, rc domain.RoundContext) (*domain.Round, error) {
	rounds, err := queryRounds(ctx, r.db, `
        r."UserId" = $1 AND r."Status" = 'open' AND r."Mode" = $2
        AND COALESCE(r."Flavour", '') = $3 AND COALESCE(r."Brand", '') = $4
        ORDER BY c."Slot", c."Id"`, userId, rc.Mode, rc.Flavour, rc.Brand)
	if err != nil || len(rounds) == 0 {
		return nil, err
	}
	return rounds[0], nil
}

// inTx runs fn in a transaction, committing if it returns nil.
func (r *postgresGameRepo) inTx(ctx context.Context, fn func(tx *sql.Tx) error) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return handleErrors(err)
	}
	defer tx.Rollback()
	if err := fn(tx); err != nil {
		return err
	}
	return handleErrors(tx.Commit())
}

func insertCard(ctx context.Context, tx *sql.Tx, roundId string, mode domain.GameMode, c domain.RoundCard) error {
	column := `"Torro"`
	if mode == domain.ModeBrands {
		column = `"Brand"`
	}
	_, err := tx.ExecContext(ctx,
		`INSERT INTO "RoundCards" ("Round", "Slot", `+column+`) VALUES ($1, $2, $3)`,
		roundId, c.Slot, c.Subject)
	return handleErrors(err)
}

func (r *postgresGameRepo) CreateRound(ctx context.Context, rd *domain.Round) error {
	rd.Id = uuid.NewString()
	rd.Status = domain.RoundOpen
	return r.inTx(ctx, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, `
            INSERT INTO "Rounds" ("Id", "UserId", "Mode", "Flavour", "Brand")
            VALUES ($1, $2, $3, NULLIF($4, ''), NULLIF($5, ''))`,
			rd.Id, rd.UserId, rd.Mode, rd.Flavour, rd.Brand); err != nil {
			return handleErrors(err)
		}
		for _, c := range rd.Cards {
			if err := insertCard(ctx, tx, rd.Id, rd.Mode, c); err != nil {
				return err
			}
		}
		return nil
	})
}

// lockRound locks a voter's round, then reads it, so everything decided from
// the result holds until the transaction ends.
func lockRound(ctx context.Context, tx *sql.Tx, userId, id string) (*domain.Round, error) {
	if _, err := tx.ExecContext(ctx, `SELECT 1 FROM "Rounds" WHERE "Id" = $1 FOR UPDATE`, id); err != nil {
		return nil, handleErrors(err)
	}
	return roundById(ctx, tx, userId, id)
}

func closeRound(ctx context.Context, tx *sql.Tx, rd *domain.Round, status domain.RoundStatus, slot int) error {
	rd.Status, rd.PickedSlot = status, slot
	// clock_timestamp, not NOW(): closing order must match the order the
	// row locks were taken in.
	_, err := tx.ExecContext(ctx, `
        UPDATE "Rounds" SET "Status" = $2, "PickedSlot" = NULLIF($3, 0), "ClosedAt" = clock_timestamp()
        WHERE "Id" = $1`, rd.Id, status, slot)
	return handleErrors(err)
}

// updateOpen runs fn on a voter's round while it is locked and still open.
func (r *postgresGameRepo) updateOpen(ctx context.Context, userId, id string, fn func(tx *sql.Tx, rd *domain.Round) error) (*domain.Round, error) {
	var rd *domain.Round
	err := r.inTx(ctx, func(tx *sql.Tx) error {
		var err error
		if rd, err = lockRound(ctx, tx, userId, id); err != nil {
			return err
		}
		if rd.Status != domain.RoundOpen {
			return domain.ErrRoundClosed
		}
		return fn(tx, rd)
	})
	if err != nil {
		return nil, err
	}
	return rd, nil
}

func (r *postgresGameRepo) Pick(ctx context.Context, userId, id, subject string) (*domain.Round, error) {
	return r.updateOpen(ctx, userId, id, func(tx *sql.Tx, rd *domain.Round) error {
		card, ok := rd.Card(subject)
		if !ok {
			return errValidation("that card is not in the round")
		}
		if err := closeRound(ctx, tx, rd, domain.RoundPicked, card.Slot); err != nil {
			return err
		}
		return r.users.UpdateStreakTx(tx, ctx, userId)
	})
}

func (r *postgresGameRepo) Pass(ctx context.Context, userId, id string) error {
	_, err := r.updateOpen(ctx, userId, id, func(tx *sql.Tx, rd *domain.Round) error {
		return closeRound(ctx, tx, rd, domain.RoundPassed, 0)
	})
	return err
}

func (r *postgresGameRepo) Swap(ctx context.Context, userId, id string, card domain.RoundCard, replacement *domain.RoundCard) (*domain.Round, error) {
	return r.updateOpen(ctx, userId, id, func(tx *sql.Tx, rd *domain.Round) error {
		if _, ok := rd.Card(card.Subject); !ok {
			// Already swapped out since the caller read the round.
			return domain.ErrRoundClosed
		}
		var err error
		if rd.Mode == domain.ModeBrands {
			err = setBrandKnown(ctx, tx, userId, card.Subject, false)
		} else {
			err = setTried(ctx, tx, userId, card.Subject, false)
		}
		if err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `
            UPDATE "RoundCards" SET "Untried" = true
            WHERE "Round" = $1 AND "Slot" = $2 AND NOT "Untried"`, rd.Id, card.Slot); err != nil {
			return handleErrors(err)
		}
		if replacement != nil {
			if err := insertCard(ctx, tx, rd.Id, rd.Mode, *replacement); err != nil {
				return err
			}
		}
		updated, err := roundById(ctx, tx, userId, rd.Id)
		if err != nil {
			return err
		}
		*rd = *updated
		if len(rd.Live()) < 2 {
			return closeRound(ctx, tx, rd, domain.RoundPassed, 0)
		}
		return nil
	})
}

func (r *postgresGameRepo) Undo(ctx context.Context, userId, id string, since time.Time) (*domain.Round, error) {
	var rd *domain.Round
	err := r.inTx(ctx, func(tx *sql.Tx) error {
		var err error
		if rd, err = lockRound(ctx, tx, userId, id); err != nil {
			return err
		}
		// The round drawn after the pick would clash with the reopened one.
		if _, err := tx.ExecContext(ctx, `
            DELETE FROM "Rounds"
            WHERE "UserId" = $1 AND "Status" = 'open' AND "Mode" = $2
              AND COALESCE("Flavour", '') = $3 AND COALESCE("Brand", '') = $4`,
			userId, rd.Mode, rd.Flavour, rd.Brand); err != nil {
			return handleErrors(err)
		}
		res, err := tx.ExecContext(ctx, `
            UPDATE "Rounds" r SET "Status" = 'open', "PickedSlot" = NULL, "ClosedAt" = NULL
            WHERE r."Id" = $1 AND r."Status" = 'picked' AND r."ClosedAt" > $3
              AND NOT EXISTS (
                  SELECT 1 FROM "Rounds" later
                  WHERE later."UserId" = $2 AND later."Status" = 'picked' AND later."ClosedAt" > r."ClosedAt")`,
			id, userId, since)
		if err != nil {
			return handleErrors(err)
		}
		if n, err := res.RowsAffected(); err != nil {
			return handleErrors(err)
		} else if n == 0 {
			return domain.ErrRoundClosed
		}
		rd.Status, rd.PickedSlot = domain.RoundOpen, 0
		return nil
	})
	if err != nil {
		return nil, err
	}
	return rd, nil
}
