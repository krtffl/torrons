# Design

How torro.cat looks and why. The approved design (dídac, 2026-12-23) keeps the
cream, burgundy and serif of the 2026 site and makes the duel, the rankings and
the menu clearer. It launches after the Nadal 2026 vote closes on 6 January 2027.

The style guide, for anyone who picks the site up, is in
[style-guide/](style-guide/README.md): look, features, pages, pieces, checklists.
It must match the code; `make check-guide` compares them, and CI runs it.

## Rules

- **Everything visible is lowercase**, by CSS (`html { text-transform: lowercase }`).
  The HTML keeps natural case, so screen readers, search engines and copied text
  read normally.
- **One sentence, one style.** Never emphasise part of a sentence with another
  weight, size or colour.
- **No text under 12px and no control under 44px**, at any width. Links inside a
  paragraph follow the text.
- **Figures say what they mean.** A rating is shown as "duels que guanyaria, de
  cada 10" (`internal/rating.WinsInTen`), never as points. It is the same figure, from
  the same fit, on every public ranking, always against an average torró of the
  same type. Under 20 duels it is marked "provisional". A personal or circle
  ranking rests on its own duels: it says so and shows how many.
- **A list whose products don't compete has no places.** A flavour page
  (`/sabors/{slug}`) mixes types, so it goes from cheapest to dearest per kilo and
  leaves the place column out (`unrankedTable`).
- **The brand is always visible**, so nothing may claim the vote is blind.
- **A duel does not mix a photo with a drawing.** Most products have no photo, so
  both cards show the slab of their type, drawn by `slab` in
  `internal/http/torro_type.go`.

## Where things live

| What | Where |
|---|---|
| Colours, type scale, spacing | `public/css/main.css` (tokens and base only) |
| Components | `public/css/site.css` |
| Header, bottom bar, footer, duel, ranking table, top card | `public/templates/partials.html` |
| Voting, keyboard, share, search and filters in the browser | `public/js/site.js` |
| Type names and drawings | `internal/http/torro_type.go` |
| Link-preview cards | `tools/og/render.js` writes `public/assets/og/` |

Templates and assets are embedded in the binary: rebuild after changing them,
and bump the `?v=` in `head-assets` when a stylesheet or script changes.

## The mark

A t that grows like an almond branch: two leaves make its crossbar and the stem
carries an almond (owner's choice, December 2026). It replaces a real nougat
company's logo, which the site had used as its icon and sent to Google as its own.

- `public/icons/mark.svg`: the full drawing on light ground, in the header and footer.
- `public/icons/favicon.svg`: without the vein and grooves, which blur under 48px.
  `favicon.ico` and the 16 and 32px PNGs come from it.
- `apple-touch-icon.png` (drawing at 86%), `android-chrome-*.png` (80%, so Android
  can cut them to a circle) and `public/assets/logo-torro-cat.png`, the one in the
  structured data, come from the full drawing.

Change them together, and raise the `?v=` in `partials.html` and `site.webmanifest`.

## Seasons

The home page opens with a duel while a vote is open. From an edition's `Cutoff`
(`internal/http/edition_handler.go`) until the end of January it opens with the
winners instead. A podium with too few duels is left out, and a technical tie
names both. Nothing has to be switched by hand.
