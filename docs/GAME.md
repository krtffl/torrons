# The 2.0 game

Rounds of up to four cards in four modes, feeding a brand championship and a
torró championship. This file is the contract for the screens; the product
definition is https://claude.ai/artifact/VAjVT1jJ8tiDxFruc2y7ke.

**Off by default.** `GAME_ENABLED=true` serves `/api/game/*`. While it is off
those routes answer 404 and nothing is written to the new tables. The current
site (duels, `/marques`, `/tipus/*`, the Nadal 2026 edition) never reads game
rounds, on or off. Two things are shared once it is on: "no l'he tastat"
answers (`Tastings`) apply to both, and a pick keeps the voter's daily streak.

| Where | What |
|---|---|
| `migrations/000025_game_rounds` | `Seasons`, `Rounds`, `RoundCards`, `UnknownBrands`; the four flavour families |
| `internal/game` | drawing cards (`draw.go`), tables (`standings.go`), the service (`service.go`) |
| `internal/repository/postgres_game.go` | storage, and which votes count |
| `internal/http/game_handler.go` | the JSON API |

Rolling back past migration 25 deletes every round. A binary older than the
migration doesn't start on a migrated database: run the down file and set the
version to 24 first.

## Modes

| `mode` | Question | Cards |
|---|---|---|
| `marques` | which brand do you like most? | brands, minus those marked "no la conec" |
| `sabor` + `flavour` | who makes this flavour best? | that flavour, one card per brand |
| `marca` + `brand` | which of this brand's torrons? | that brand (3 torrons or more), mixed flavours |
| `tots` | which do you like most? | any torró, two per brand at most |

A round has four cards, fewer when a voter has fewer left, and never less than
two. Torrons marked "no l'he tastat" are never drawn. Uncertain ratings and
torrons rated close together come up more often. In every torró mode, up to two
seats go to torrons the voter has picked before, once there are enough of them.
No card appears three rounds running and no set repeats within 20 rounds,
unless there aren't enough cards to avoid it.

## API

Arguments go in the query string or a form body. Voters are identified by the
site's cookie. Errors are `{"code", "message"}`: 400 bad argument, 401 no
voter, 404 not found or not yours, 409 code `2601` (round already closed) or
`2602` (fewer than two cards left), 429 over 60 actions a minute.

| Request | Answer |
|---|---|
| `GET /modes` | playable flavours and brands, the voter's picks in each, and `suggested`: what the main play button should start |
| `POST /rounds` `mode` `flavour` `brand` `torro` | the voter's open round for that question, or a new one. `torro` (only in `tots`) puts that torró in it |
| `POST /rounds/{id}/pick` `card` | `round`, `shares` (how the crowd splits between these cards, adding up to 100; empty if nobody compared them yet), `comparisons`, `next` |
| `POST /rounds/{id}/untried` `card` | the round with that card replaced. `status: passed` if fewer than two were left |
| `POST /rounds/{id}/pass` | `round` and `next`, with no vote |
| `POST /rounds/{id}/undo` | the voter's latest pick, open again; up to 15 s after it, so a 5 s button is safe |
| `GET /memory` | `known`, `untried`, `unknown_brands` |
| `POST /memory` `torro` or `brand`, `known` | 204 |
| `GET /championships/brands` `kind` | `preferides` and `sabors`, the two tables |
| `GET /championships/torrons` `flavour` `family` `brand` `kind` `igp` `sugar_free` `min_eur_kg` `max_eur_kg` `limit` `offset` | places among the torrons that match |
| `GET /championships/flavours`, `/championships/flavours/{id}` | the races |

`card` is the id of a torró, or of a brand in `marques`. `next` is null when
the voter has run out of cards they know.

Every table takes `scope`: `season` (default; the current season, or the last
one played), `all`, or `me`. Public tables are up to a minute old.

## How a place is decided

- **One rating per torró**, a Bradley-Terry fit over every comparison: picking
  one of four cards beats the other three, and each old 1 vs 1 duel counts as
  one. A flavour's or a brand's table is that rating, filtered.
- **`preferides`** is the same fit over `marques` picks.
- **`sabors`** adds up 25, 18, 15, 12, 10, 8, 6, 4, 2, 1 points over the flavour
  races. A brand runs with its best rated torró that has been compared at least
  once. Creative flavours (`especialitat`) are not a race.
- `fame_gap` marks brands placed 5 or more apart in the two tables.
- `position` is 0 until the first comparison. `low_data` means fewer than 20,
  `tied` a technical tie with the row above, and `provisional` a race whose
  leader has low data.

**One voter, limited weight.** A voter has one say on each pair, their latest.
In the public tables they add at most 9 wins and 9 losses to any torró or
brand, which is under the 20 comparisons that clear `low_data`.

## Seasons

A season is a row in `Seasons`; its votes are found by date, so changing the
dates changes the table. `nadal-2026` runs from 1 November 2026 to 6 January
2027, Madrid time. Add the next one with a migration before 1 November 2027.

## Not built yet

Weekly spotlight race, duel del dia, movement arrows, circle tables, finals.
