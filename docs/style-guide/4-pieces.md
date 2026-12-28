# Every piece

Look here before you build something. When you add a piece, add its row; a check fails if you forget.

There are two kinds. Some are bits of page with a name, in `public/templates`. The others are looks: a class in `public/css/site.css` that you put on your own HTML.

## Small pieces

In `partials.html`, except the first, which is in `share.html`. You call one with `{{ template "name" data }}`.

| piece | use it for | do not use it for | what you give it |
|---|---|---|---|
| `share-bar` | sharing a public ranking | your own pages, which have their own buttons | a `ShareBar`: the message, the address, the language |
| `filters` | chips that change what a ranking shows | an action: that is a button | a list of `Filter`, with the one that is on |
| `bar` | a figure of 10 as a bar, always with its number beside it | progress without a number | how full, from 0 to 100 |
| `duel-type` | the type of a duel, with its drawing | a title | the duel |
| `type-tiles` | all the types, to choose one | a ranking | a list of `TypeTile` |
| `bag` | the drawing of a shopping bag, for a winner that is a supermarket and not a type | a type: use `slab` | nothing |

`slab` is not in a file of its own. Write `{{ slab "tou" }}` and you get the drawing of that type. It lives in `internal/http/torro_type.go`.

## Larger pieces

In `partials.html` too, except where it says.

| piece | what it is | what it shows |
|---|---|---|
| `duel-area` | everything a duel needs, with the line that says what your vote did. Start here | the line, the duel, a note if scripts are off |
| `duel` | the two torrons. The server sends it again after each vote | two cards, «no he provat», links to both, how many votes you have |
| `duel-card` | one side of a duel. The whole card is the button | brand, name, weight, drawing |
| `rank-table` | every ranking of the site. Built with `RankTable` in `internal/http/rank_table.go` | place, name, bar, price, duels. After ten rows, a button for the rest |
| `top-card` | the first three of something, with a link to the rest | a title, a drawing, three rows, «empat tècnic» if it is one |
| `content-rail` | what stands beside a page to read, from 1024px | «vota», the main rankings |

## The frame

| piece | what it is |
|---|---|
| `head-assets` | icons, letters, styles, scripts |
| `header` | the name, the menu, the search, «vota» |
| `footer` | the independent project line, links, the phone menu |

## Pieces of one page

| piece | its file |
|---|---|
| `home-results` | `index.html`: the winners, in January |
| `bracket-side` | `bracket.html`: one torró in a match |
| `bracket-vote` | `bracket.html`: the open match |
| `friends-index` | `friends.html`: your circles |
| `friends-created` | `friends.html`: the link to invite |
| `friends-leaderboard` | `friends.html`: the ranking of a circle |
| `friends-not-member` | `friends.html`: you are not in this circle |
| `friends-invalid-invite` | `friends.html`: the link does not work |
| `countdown-widget` | `countdown.html`: an old countdown that no page uses |

## Shared looks

| look | use it for | do not use it for |
|---|---|---|
| `wrap` | the width and side margins of everything | a box inside another |
| `page` | the space between the parts of a page | a page to read: that is `content` |
| `display` | every title. Add `--xl`, `--l`, `--s` or `--xs` for its size | text |
| `lead` | the line under a title | a second paragraph |
| `prose` | a few paragraphs | a long page: use `content` |
| `note` | sources and small print | something the reader must do |
| `muted` | the second line of a row | a whole paragraph |
| `button` | the main action, one for each step. `--line` for the second one, `--light` on burgundy | a filter |
| `link` | a link that stands alone | a link inside a sentence |
| `chips` | a group of filters. `--row` lets them scroll on a phone | buttons |
| `chip` | one filter or a small answer | the main action |
| `pill` | «provisional» and «empat tècnic» | something you press |
| `crumb` | the way back, over the title | the menu |
| `card` | what sits on the page: a ranking, a type | every paragraph |
| `panel` | a quiet block: a notice, an empty list | a card you press |
| `grid` | cards side by side. Add `--2` or `--3` | a list |
| `tiles` | a group of `tile`. `--text` when they have no drawing | a ranking |
| `tile` | one type to choose. `--soon` for one that is not ready | plain text |
| `rows` | a list where each row has a name and something at its right | numbers to compare |
| `stats-grid` | large figures with their meaning under them. `--row` for three across | one figure |
| `slab` | the drawing of a type | a photo |
| `content` | a page to read, with its side column. Everything that begins with `content-` goes inside it | other pages |
| `sr-only` | words only for screen readers | hiding a mistake |
| `only-wide` | something that a phone does not need | an action |
| `only-narrow` | a word that only a phone needs | an action |

## Looks of one piece or page

Do not take these for something else. A piece from the tables above has a look with its own name, and it is not repeated here.

| look | where it is |
|---|---|
| `skip-link` | header |
| `site-header` | header |
| `wordmark` | header and footer |
| `site-nav` | header |
| `site-search` | header |
| `site-vote` | header |
| `site-footer` | footer |
| `tab-bar` | footer, the phone menu |
| `duel-status` | duel, the line that answers |
| `vote` | the page of a duel |
| `wins` | rankings, the bar and its number |
| `rank` | rankings |
| `rank-more` | rankings, the button for the rest |
| `top-list` | the first three |
| `type-select` | rankings of a type |
| `share-bar-label` | sharing |
| `home-open` | home |
| `season` | home, the band of the vote |
| `method` | home |
| `section` | home |
| `results` | home in January |
| `result-winner` | home in January |
| `winners` | home in January |
| `edition-block` | the year's ranking |
| `heading-row` | the year's ranking |
| `product` | one torró |
| `neighbours` | one torró |
| `tags` | one torró |
| `facts` | one brand |
| `figures` | Agramunt or Xixona |
| `search` | search |
| `mine` | my ranking |
| `mine-card` | my ranking |
| `badge` | my figures |
| `progress` | my figures |
| `history-more` | my duels |
| `invite` | circles |
| `bracket-tree` | knockout |
| `bracket-round` | knockout |
| `bracket-match` | knockout |
| `embed` | press |

## Pieces nobody sees

| piece | what it does |
|---|---|
| `site.js` | «you are here» in the menu, the vote and its errors, folding long rankings, the list of types, sharing, the code to copy |
| `htmx.min.js` | changes part of a page without loading it all. Not ours: do not edit it |

## If the piece you need is not here

1. Look at the building block cards.
2. Add an option to the piece that is nearly right, such as `button--line`.
3. Only then, a new one: a row here, and dídac's yes.
