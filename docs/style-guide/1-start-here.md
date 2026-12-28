# Start here

For a designer or an engineer who has never seen this project. After this page you can run the site, change it and know who has to say yes.

## What you need

| what | where | who gives it |
|---|---|---|
| The code, the texts and the list of torrons | [github.com/krtffl/torrons](https://github.com/krtffl/torrons) | dídac |
| The rules every site shares | [Shared site rules](https://claude.ai/artifact/9NaxVSYJJ3Xr5zEiYyuXjH) | dídac |
| Catalan | the site is in Catalan, with three pages in Spanish; the code is in English | |
| The server and its settings | [github.com/krtffl/torrons-infra](https://github.com/krtffl/torrons-infra), only to release | dídac |

You need no account or key to run the site and change a page.

## Run it

You need Go, PostgreSQL 16 and Node 22 or later. `go.mod` says which Go. Node is only for the check of this guide.

```bash
createdb torrons                # or an empty database made your own way
cp .env.example .env            # then write your database name, user and password in it
make run                        # http://localhost:3000
```

- The first start builds the tables, adds 956 torrons and prepares the duels. It takes a few seconds.
- A new database has no votes, so every ranking says «provisional». Vote a few times to see one move.
- The pages and styles are built into the program. After any change, stop it and run `make run` again.
- `.env` stays on your computer. Git ignores it.

## Change a word

| what you read | where it is |
|---|---|
| Titles, buttons, texts | `public/templates/`, one file for each page |
| Menu, footer, the words of a duel and of a ranking | `public/templates/partials.html` |
| Messages when a vote fails | the top of the duel part in `public/js/site.js` |
| The line after a vote | `internal/http/duel.go` |
| How a type is called: «torró tou», «torrons tous» | `internal/http/torro_type.go` |
| Titles of the rankings | `internal/http/league_handler.go`, `ranking_handler.go`, `edition_handler.go` |
| The name of a torró | the database. It changes with a migration; see «Adding a torró» |

Write names and sentences with their normal capitals. The styles turn them into lowercase. Titles for the browser tab are written in lowercase in each file.

Some texts are written twice in the same file: once for readers and once for search engines. Search for the old words and change both.

## Before you hand over a change

```bash
gofmt -l .                      # must print nothing
go build ./...
go vet ./...
go test ./...
make check-guide                # this guide still matches the code
```

GitHub runs the same five on every push. The tests need no database. Two larger sets are run by hand: one against a real database and one that uses the whole site like a browser. `.claude/skills/verify/SKILL.md` says when they are needed and how to run them.

No check tells you if a page looks right. Open it at 390 and 1440px wide.

## How a change goes live

1. Make a branch. Commit in small steps, with a message like `fix(web): …`.
2. Open a pull request.
3. Someone who did not write it reviews it, and the checks pass.
4. dídac merges it, or says who may. Merging does not put it live.
5. A git tag makes the new version: GitHub builds it and keeps it as an image, which is a packed copy of the program.
6. dídac puts that tag in the settings of the server and releases it. The steps are in `docs/DEPLOYMENT_GUIDE.md` of torrons-infra.
7. The site changes its own database when it starts.

To undo a release, the server goes back to the tag before. A change of the database is not undone by that. Read the `.down.sql` file of each new migration first: undoing number 25 erases every round of the new game.

## What is live today

The design in this guide is not live yet. It waits for the vote of 2026 to close, at the end of 6 January 2027. It goes live from 7 January, never before, so that nobody sees the site change while they vote. It is in pull requests 28 and 33 of the repository.

## Who says yes

There is one owner, dídac. There is no other team.

| change | who decides |
|---|---|
| A fault: something does not do what this guide says | you fix it, someone else reviews it |
| A new colour, type size, piece or page, or a change to one | dídac, before building it |
| Something new that the site does | dídac, before building it. See «Checklists» |
| Any text the site says in its own name | dídac. A spelling mistake is a fault: fix it |
| How votes turn into places | dídac. It changes who wins |
| A new torró, brand or price, with its source | you, following the checklist |
| Photos of products, and anything about a brand's rights | dídac |
| Opening or closing a vote, a release or undoing one, anything that costs money | dídac |

## Where to read more

| question | file |
|---|---|
| The rules of the design | `docs/DESIGN.md` |
| Where visitors come from, and how to read it | `docs/TRAFFIC.md` |
| The new game, which is switched off | `docs/GAME.md` |
| The plan for search engines and the open questions | `docs/seo/STRATEGY.md` |
| Every setting of the program | `docs/ENVIRONMENT_VARIABLES.md` |

Most of `README.md` and the rest of `docs/` was written for the 2025 site and is out of date. When a file and the code disagree, the code is right.
