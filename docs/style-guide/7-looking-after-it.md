# Looking after it

This is what runs by itself, who is told when something breaks, and what somebody has to do by hand.

## What runs by itself

| what | when | where it speaks |
|---|---|---|
| Checks of the code and of this guide | on every push | GitHub Actions, `ci.yaml` |
| Security checks: secrets, packages, code | on a pull request, when it is merged, and on Mondays | GitHub Actions, `security.yml` |
| A new version is built | when a git tag is pushed | GitHub Actions, `build.yaml` |
| Renovate offers new versions of the packages | by itself | a pull request. It uses shared rules that let it merge some alone. That puts nothing live |
| The home counts the days, closes the vote and shows the winners | from the dates in the code | the home |
| Search engines hear that rankings changed (IndexNow) | once a day, if its key is set | the records of the server |
| Old visits are erased | when the site starts and once a day | nowhere |
| A copy of the database, encrypted, outside the server | every night, kept 30 days | an alert if it fails |
| A trial that the copy can be used | on Sundays | an alert if it fails |

The last two, the server and its alerts are in the repository torrons-infra.

## Who is told

Alerts go to dídac by mail and in a chat. These are the ones about the site.

| alert | what it means |
|---|---|
| `TorronsApiDown` | the program does not answer |
| `TorronsHigh5xxRatio` | too many pages fail |
| `TorronsVoteLatencyHigh` | votes take too long |
| `TorronsHandlerPanics` | a page broke in a way the code did not expect |
| `TorronsDbPoolWaiting` | pages wait for the database |
| `TorronsVotesStalled` | nobody has voted for three hours in season |
| `BlackboxEndpointDown` | torro.cat does not answer from outside |

## When something breaks

| sign | where to look |
|---|---|
| The program does not start | the last lines it writes. Nearly always the database: is it on, and is `.env` right? |
| A change does not show | stop it and run `make run` again. The pages are inside the program |
| Readers see the old look after a release | the word after `?v=` in `partials.html` was not changed |
| A check fails with «the style guide and the code disagree» | change the file that the message names, in `docs/style-guide/` |
| `TestEditionOGImagesExist` fails | a year has no picture to share. Run `tools/og/render.js` |
| A duel says «no s'ha pogut desar» | the vote did not reach the server, or the server failed. Look at its records |
| A ranking says «provisional» everywhere | few votes. On your own computer that is normal |
| A GitHub run fails in seconds, with no step | the GitHub account is out of minutes or money, not the code |

## What somebody does by hand

- Release a version. See «Start here».
- Bring prices and torrons up to date each autumn. Prices have a date, and the page of a torró shows it.
- Start the knockout and each of its rounds.
- Run the two larger sets of tests after a change in votes, addresses or the database. GitHub does not run them.
- Make the pictures to share again when the look or the year changes.
- Keep the pictures of this guide up to date when the look changes.

## Dates to watch

| date | what happens | what to do |
|---|---|---|
| End of 6 January 2027 | the vote of 2026 closes by itself | nothing. Do not release anything before |
| From 7 January 2027 | this design can go live, when dídac says so | merge, tag, release. Then vote once, open a ranking, and look at the winners on the home |
| 31 January 2027 | the winners leave the home and the duel comes back | nothing |
| 1 July 2027 | titles start to say 2027 | nothing; have the new year ready |
| Between February and October 2027 | the vote of 2027 needs its year, prices and pictures | «Starting a new year's vote», in the checklists |
