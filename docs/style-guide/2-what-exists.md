# What already exists

Read this before proposing something new. It may be here already, or have been turned down.

## What the site does today

| feature | where a reader meets it | how it works | what it keeps |
|---|---|---|---|
| Vote | the home, «vota» | two torrons of one type; one tap picks one and brings the next two | the vote, with the visitor's number |
| «No he provat» | under a duel | sets a torró aside. It does not count, and duels avoid it | which ones you have not tried |
| Rankings by type | `/tipus/tou` | every vote gives a figure: how many duels of 10 a torró would win against an average one of its type | nothing |
| Rankings by brand | `/marques`, `/supermercats` | the average of a brand's torrons | nothing |
| Flavours | `/sabors/dubai` | torrons with one flavour, from cheap to dear, without places | nothing |
| One torró | `/torro/…` | its place, price, where the price comes from, similar ones | nothing |
| Search | `/cerca` | brand, name or type | nothing |
| Your ranking | `/el-meu-ranquing` | only your own votes, and where you disagree with everyone | nothing new |
| Your figures and badges | `/stats`, `/history` | your votes, counted | days in a row |
| Your season and your revelation | `/wrapped`, `/reveal` | open after enough votes. Each makes a picture to share | nothing |
| Circles of friends | `/friends` | a link to invite; a ranking from the votes of the circle | who is in each circle |
| The year's ranking | `/ranquing-torrons-nadal-2026` | moves until the vote closes, then stays as it was | nothing |
| Winners on the home | from 7 January to the end of the month | appears and goes away by itself | nothing |
| The knockout | `/bracket/5` | a cup between the best of a group. dídac starts each round. None has started | the votes of each round |
| Today's duel | `/advent` | one duel a day in December. It needs a campaign in the database, and there is none | one vote a day |
| A ranking for other websites | `/premsa` | a piece of code to copy | nothing |
| Share | rankings and your pages | WhatsApp, Telegram, X, copy the link | that a visit came from it |

There are no accounts, comments, payments or ads. No other company counts the visits.

## What it keeps in the reader's browser

| name | what for |
|---|---|
| `torrons_user_id` | a cookie with a random number for 90 days. It says which votes are yours. Without it, your ranking starts again |

Nothing else is written there. `/sobre` tells readers what the site keeps. A new entry means changing that answer, which is written twice in `about.html`.

## What the server keeps

- Votes, torrons not tried, circles, badges and days in a row, all with the random number and no name.
- Each visit that starts on another site: the time, the page and where it came from. It keeps no address and no words searched. After 14 months it is erased.

## What the server does

These save something or answer other programs. The pages are in «Every page».

| address | what it does |
|---|---|
| `/vota` | sends to a duel of any type. This is the short link to share |
| `/pairings/{id}/vote`, `/pairings/{id}/skip` | saves a vote or a «no he provat» |
| `/torro/{id}/provat` | «ja l'he provat» |
| `/friends/create`, `/friends/join/{inviteCode}` | makes a circle, or joins one |
| `/share/card`, `/wrapped/card`, `/reveal/card`, `/press-kit/card` | pictures to share |
| `/bracket/…/create`, `/bracket/…/advance` | starts a knockout or its next round. Needs a secret key |
| `/api/user/…`, `/api/leaderboard/…`, `/api/campaign/…` | votes, rankings and dates, as data |
| `/api/game/…` | the new game. Switched off |
| `/healthcheck`, `/version` | is it alive, and which version |
| `/robots.txt`, `/sitemap.xml`, `/llms.txt` | for search engines and AI |

One person can answer 20 duels a minute, votes and «no he provat» together. After that it says «vas molt de pressa». One connection can open 300 pages a minute. The numbers are in `internal/http/server.go`.

## Settled. Do not reopen

- The cream, the burgundy and the serif letters stay. dídac approved this design on 23 December 2026.
- The mark is the almond branch.
- A duel shows drawings, never photos, even when both torrons have one.
- The brand is always in sight. Never say the vote is blind.
- One figure in public rankings: duels won of 10. Never points or stars.
- Under 20 duels a torró is «provisional». Two too close to call are «empat tècnic».
- Only torrons of the same type meet. The groups with only Torrons Vicens are older and are the one exception.
- No sign up to vote.
- «Projecte de fans independent, sense relació amb cap marca» on every page.
- The design never changes while a vote is open.

## Open, waiting for dídac

| question | what happens until then |
|---|---|
| May we use the product photos? Nobody has checked the rights of the older ones (G8 in `docs/seo/STRATEGY.md`) | they stay, only on the page of each torró |
| «Sinergia», the Vicens line made with guest chefs: may we use their names? | `/classes` says «molt aviat» and its torrons are held back |
| Product and flavour pages in Spanish? (P1-h in the same file) | Catalan only; the Search Console figures decide |
| Does the vote of 2027 start from zero? | the code counts every vote since the beginning, so 2026 would weigh on 2027 |

## Known faults

- 550 of 956 torrons have no photo and show the drawing. 21 of the 956 are no longer sold, so the home says 935.
- «Àrbitres» is a group with only Torrons Vicens when you vote. In `/leaderboard` and in the code for other websites its ranking has every brand and every type together.
- `/api/campaign/countdown/widget` answers with an old piece that no page uses, with no styles of ours.
- The footer has a link to the knockout and to today's duel all year, and neither has anything to vote on now.

Fixed in pull request 33, which goes live in January: the old icon, a wrong price label in the Spanish ranking, a menu wider than small phones, broken brand names, the «vs» over long names, a date written as a computer writes it, four kinds of link under 44px, and an older burgundy in the browser bar.
