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
  El Almendro has no plain xocolata cruixent, so its Cacaolat one holds the seat.
- An index allows one seat per brand and type, so a long range buys no
  extra exposure.
- A voter who has marked so many products as untried that fewer than 10
  short-list duels are left gets the whole arena.
- Only brand arenas use the list. The other arenas and the categories
  (Clàssics, Novetats...) are unchanged, even where they hold listed products. A "vote for this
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
seasons. The first 200 votes always use the old draw, because the site already
has about that many. No real vote is used or changed.

| Votes in total | Order of the 104, old draw → short list | Products with 20+ duels | Tou's listed number 1 is truly top 3 of 28 | Order of all 332 |
|---|---|---|---|---|
| 300 | 0.22 → 0.27 | 0 → 0 | 25% → 29% | 0.22 → 0.21 |
| 1,000 | 0.38 → 0.56 | 0 → 39 | 39% → 57% | 0.39 → 0.31 |
| 3,000 | 0.59 → 0.77 | 134 → 94 | 63% → 82% | 0.60 → 0.38 |

"Order" is Spearman's rank correlation with the truth, within each type: 0 is
chance, 1 is perfect. The gains on the 104 are +0.06, +0.17 and +0.18, each
±0.01 (95%). Their size depends on what we assume, their sign doesn't: with
true differences half or twice as large, and with 5 or 60 votes per visit, they
run from +0.03 to +0.08 at 300 votes and from +0.13 to +0.19 at 1,000.

What else was tried:

- **Cleverer draws over every product** (least seen first, most informative
  pair, chase the leaders): no better than random.
- **Cleverer draws within the short list**: no better than random within it, so
  the simple version ships.
- **3 in 4 duels from the short list**: slightly smaller gains on the 104, a
  little less lost on the rest.
- **Tou only**: 28 usable products by 1,000 votes, but nothing about other
  types.

## What it costs, and the bias it would add

- **The other 228 products in those arenas get few votes.** Most stay near 1500
  with a "poques dades" note. Past roughly 3,000 votes the short list is the
  wrong tool: widen it or drop it.
- **A type's number 1 can be an unlisted product with one lucky early vote**,
  because it hardly gets another duel. Up to 1,000 votes the published number 1
  is as good as with the old draw (it beats about 75% of its type). At 3,000 it
  is worse: 75% against 86%.
- **Brand league.** It gets no more accurate. A plain mean over a brand's
  products would get worse, and would hold back long ranges, since most of their
  products sit near 1500. So each product now weighs as much as its duels,
  up to 10:

  | Votes | Brand order: old draw, plain mean | Short list, plain mean | Short list, weighted (what ships) |
  |---|---|---|---|
  | 300 | 0.35 | 0.37 | 0.37 |
  | 1,000 | 0.55 | 0.55 | 0.59 |
  | 3,000 | 0.74 | 0.65 | 0.73 |

  Brands with 15+ products take 0.89 of the top 5 places in the truth. At 1,000
  votes the plain mean gives them 0.34 and the weighted one 0.70; at 3,000, 0.40
  and 0.77.
- **Targeted votes move a big brand more.** A fan club voting for one torró
  raises its rating and its weight. Average place of the brand with the longest
  range, before and after 50 extra wins for its listed tou, spread over its
  rivals (300 seasons, short-list draw, run outside the committed tool):

  | Votes before | Before | Plain mean | No cap | Cap of 10 (what ships) |
  |---|---|---|---|---|
  | 300 | 16 | 12 | 1 | 4 |
  | 1,000 | 17 | 15 | 2 | 10 |
  | 3,000 | 17 | 16 | 8 | 14 |

  The cap costs no accuracy, but with few votes the brand table is easy to push.
  Brands with a single product always were.
- **A brand is judged mostly by its standard torró**, not by its best one.
- **Exposure changes hands.** With the old draw Vicens is in 16% of `/vota`
  duels and Artesania in 2%. With the list, a brand with a seat in all four
  arenas is in 7.6%, and one in fewer arenas in less.

## What the simulation can't show

- Whether people vote more on torrons they know. With the old draw 10% of `/vota` duels are
  between two short-listed products; with the list, all of them. That should help,
  but only real votes per visit can tell.
- Whether the short list holds the best known products. It was picked by hand
  from the names, with no sales data.
- Photos: both products have one in 14% of short-list duels, against 17% before.
- Voters who skip: simulated ones answer every duel, and the draw then repeats
  itself more for someone who knows few brands.
- Whether standard versions are better or worse than the rest. It assumes neither.
- Brand scores over all 14 like-for-like types: it covers only the four arenas
  with a short list.
- Where the 200 votes already cast went. It assumes the usual `/vota` split.
- How different torrons really are, and how honest the clicks are.

## Running it again

```bash
psql -At -F, -c "SELECT \"Id\", \"Brand\", \"Type\" FROM \"Torrons\"
  WHERE NOT \"Discontinued\"
    AND \"Type\" IN ('tou', 'dur', 'xocolata-crocant', 'rovell-cremat')
  ORDER BY 2, 3, 1" > products.csv
go run ./tools/pairingsim -reps 1000 -old 200 -only "short list, any" < products.csv
```
