# Which duels people see

Few people vote, and there are many torrons. This page says how a duel is
chosen, why, and what that choice does to the rankings.

## The rule

`/vota` drops a visitor into one of four arenas: tou (40%), dur (30%),
xocolata cruixent (20%) or crema cremada (10%). Inside those arenas the duels
are drawn at random **between short-listed products**: one per brand and type,
104 of the 332 in the four arenas. `Torrons.ShortList` marks them.

- The pick is the brand's plain, standard version of the type: no sugar-free,
  special shape, premium line or added flavour, unless that is all it sells.
- An index allows one seat per brand and type, so a long range buys no
  extra exposure.
- A voter who marks products as untried, until no short-list duel is left,
  gets the rest of the arena.
- Arenas and categories with no short list are unchanged. A "vote for this
  torró" link opens with a duel for that product, listed or not; the duels
  after it come from the short list.

To swap a brand's pick, in a new migration: set `ShortList` to false on the old
product, then to true on the new one. A listed product that is discontinued
leaves the duels, so its brand needs a new pick.

## The evidence

**Question.** With hundreds of votes, not thousands, does another way of
choosing duels recover the true order better than any pair at random?

**Method.** `tools/pairingsim` gives every product an invented true strength
(brand effect plus product effect), simulates visits of 20 votes by people with
their own tastes, 10% of clicks at random, and fits the site's real model
(`internal/rating`) on the answers. Every policy meets the same 1,000 simulated
seasons (150 for "least seen", 40 for the two that refit after each visit).
Votes start from zero. No real vote is used or changed.

| Votes | Order of the 104, today → short list | Products with 20+ duels | Tou's number 1 is truly top 3 (of 28) | Order of all 332 |
|---|---|---|---|---|
| 150 | 0.15 → 0.25 | 0 → 0 | 23% → 29% | 0.15 → 0.13 |
| 300 | 0.22 → 0.36 | 0 → 0 | 25% → 36% | 0.22 → 0.18 |
| 1,000 | 0.39 → 0.58 | 0 → 51 | 40% → 61% | 0.39 → 0.30 |
| 3,000 | 0.59 → 0.77 | 133 → 95 | 63% → 82% | 0.60 → 0.40 |

"Order" is Spearman's rank correlation with the truth, within each type: 0 is
chance, 1 is perfect. The gains on the 104 are +0.10, +0.14, +0.20 and +0.18,
each ±0.01 (95%). They hold with true differences half or twice as large and
with 5 or 60 votes per visit.

What else was tried:

- **Cleverer draws over every product** (least seen first, most informative
  pair, chase the leaders): no better than random. The votes are spread too
  thin for the choice of pair to matter.
- **Cleverer draws within the short list**: no better than random within it, so
  the simple version ships.
- **3 in 4 duels from the short list**: slightly smaller gains, and by 3,000
  votes lucky, barely voted products take more first places.
- **Tou only**: 18 usable products by 300 votes, but nothing about other types.

## What it costs, and the bias it would add

- **The other 228 products in those arenas get few votes.** They stay near
  1500 with a "poques dades" note. Past roughly 3,000 votes the short list is
  the wrong tool: widen it or drop it.
- **Brand league.** A brand's score used to average in its products without
  duels, which sit at 1500. With a short list that holds back long ranges:
  brands with 15+ products took 0.1 of the top 5 places at 1,000 votes, against
  0.9 in the truth. The score now averages only products with a duel (0.9
  again). Under the old draw that change made no measurable difference.
- **A brand is judged by its standard torró**, not by its best one.
- **Exposure changes hands.** Today Vicens is in 16% of `/vota` duels and
  Artesania in 2%. With the list, a brand with a seat in all four arenas is in
  7.6%, and one in fewer arenas in less.

## What the simulation can't show

- Whether people vote more on torrons they know. Today 10% of `/vota` duels are
  between two short-listed products; it becomes all of them. That should help,
  but only real votes per visit can tell.
- Whether the short list holds the best known products. It was picked by hand
  from the names, with no sales data.
- Photos: both products have one in 14% of short-list duels, against 17% before.
- How different torrons really are, and how honest the clicks are.

## Running it again

```bash
psql -At -F, -c "SELECT \"Id\", \"Brand\", \"Type\" FROM \"Torrons\"
  WHERE NOT \"Discontinued\"
    AND \"Type\" IN ('tou', 'dur', 'xocolata-crocant', 'rovell-cremat')
  ORDER BY 2, 3, 1" > products.csv
go run ./tools/pairingsim -reps 1000 -only "short list, any" < products.csv
```
