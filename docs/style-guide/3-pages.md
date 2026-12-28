# Every page

One row for each file in `public/templates`. Pictures of the main ones are in the cards called Page and Full. When you add a page, add its row here; a check fails if you forget.

## Pages a reader visits

One file can serve several addresses.

| file | address | what it is for | main action | what it shows |
|---|---|---|---|---|
| `index` | `/` | vote at once, then see who is winning | «trio aquest» | one duel, the first three of some rankings, the types, how it is worked out |
| `vote` | `/classes/arena-tou/vote` | one duel after another, of one type | «trio aquest» | a duel of a type or a group |
| `classes` | `/classes` | choose what to vote | choose a type | the fifteen types, the groups with only Torrons Vicens |
| `marques` | `/tipus/tou` | the best of a type | «vota torrons tous» | every torró of the type, with filters |
| `marques` | `/marques` | the best brand | «vota» | the average of each brand |
| `marques` | `/supermercats` | the best supermarket brand | «vota» | the same, only shops' own brands |
| `marques` | `/marques/delaviuda` | one brand | «vota» | its facts and its torrons |
| `marques` | `/sabors/dubai` | one flavour in every brand, to compare prices | «vota» | from cheap to dear, without places |
| `torro` | `/torro/…` | one torró | «posa'l a prova en un duel» | photo or drawing, place, price and its source, similar ones |
| `cerca` | `/cerca` | find a torró | «busca» | brand, name or type |
| `edition` | `/ranquing-torrons-nadal-2026` | the year in one page to share | «vota ara» | supermarkets, brands and the first three of each type, fixed when the vote closes |
| `edition` | `/es/ranking-turrones-navidad-2026` | the same in Spanish | «vota ahora» | the same |
| `ranquing` | `/ranquing-de-torrons` | the ranking that started the site | «vota ara» | only Torrons Vicens |
| `ranking_es` | `/es/ranking-de-turrones` | the same in Spanish | «vota ahora» | only Torrons Vicens |
| `category_ranking` | `/millor-torro-de-xocolata` | one group, for people who search for it. Also `/torrons-albert-adria` | «vota ara» | only Torrons Vicens |
| `millors_vicens` | `/millors-torrons-vicens` | which one to buy | «vota ara» | only Torrons Vicens |

## Pages about the reader

Each person sees their own. Search engines stay out.

| file | address | what it is for | main action | what it shows |
|---|---|---|---|---|
| `el_meu` | `/el-meu-ranquing` | what you like | «comparteix el teu rànquing» | your ranking by type, where you disagree with everyone |
| `no_provats` | `/no-provats` | what you set aside | «ja l'he provat» | the torrons you have not tried |
| `history` | `/history` | your duels | filter by type | every duel you voted |
| `stats` | `/stats` | your figures | «vota» | how many duels, badges |
| `leaderboard` | `/leaderboard` | the full table of a group, yours or everyone's | change the group | the older groups. «Àrbitres» puts every brand and type together |
| `friends` | `/friends` | a ranking among friends | «crea un cercle nou» | your circles, or one circle |
| `wrapped` | `/wrapped` | your season | «vota», until it opens | a summary, after enough duels |
| `reveal` | `/reveal` | what your votes say about you | «vota», until it opens | a type of person, after enough duels |

## Pages to read

| file | address | what it is for | main action |
|---|---|---|---|
| `glossari` | `/tipus-de-torrons` | what each type is | open a type |
| `igp` | `/torro-agramunt-igp` | what the seal of Agramunt means | «vota ara», at the side |
| `turron_agramunt_es` | `/es/turron-de-agramunt` | the same in Spanish | «vota ahora», at the side |
| `comparativa` | `/torro-agramunt-vs-xixona` | the two best-known origins, side by side | «vota ara», at the side |
| `about` | `/sobre` | how it is worked out, what is kept, that no brand is behind it | «vota ara», at the side |
| `press` | `/premsa` | figures anyone can quote | copy the code of the ranking |

## Pages for one moment

| file | address | when a reader sees it |
|---|---|---|
| `advent` | `/advent` | in December, with a campaign. Without one it says so and offers other duels |
| `bracket` | `/bracket/5` | when dídac starts a knockout. Until then it says that it has not begun |
| `error` | any wrong address | the page does not exist, or the server failed |
| `pairing` | the answer to a vote | never alone: it is the next duel, put in place of the last |
| `embed_leaderboard` | `/embed/leaderboard` | inside another website. It has its own small styles |

## Where a page gets its content

The function of each page is in `internal/http`, in a file with a similar name: `marques` in `league_handler.go`, `index` in `home_handler.go`, `cerca` in `search_handler.go`. The addresses are together in `server.go`. The check of this guide reads the files, not the addresses: look at those yourself.

## The frame of a page

Every page has the same order. Copy it from `no_provats.html`, which is short.

- `head-assets`, inside `<head>`: icons, letters, styles and scripts.
- `header`: the name, the menu, the search and «vota».
- `main` with `id="main-content"`, so that a keyboard can jump to it.
- `footer`: the independent project line, more links, and the phone menu.

A page also needs its title, a description, `canonical` (its one true address) and a picture for sharing. A page to read uses `content` and `content-rail`, which puts «vota» at its side on a computer.

The menu has four places: rànquings, marques, tipus, el meu. On a phone, the foot has vota, rànquings, marques, el meu. When you add an address, add its beginning to `data-nav` in `partials.html`, or the menu does not say «you are here». The menu changes only with dídac's yes.
