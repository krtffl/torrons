---
name: review-pr
description: Reviews a krtffl/torrons pull request, branch or the current branch (the Torrorèndum Go voting app) for correctness, security, SQL/migration safety, ELO and vote integrity, tests and stale docs, runs the verify gate, and returns severity-ordered findings. Use when asked to review a PR, a branch or a diff in torrons.
context: fork
argument-hint: "[PR number | branch | empty = current branch vs default branch]"
---

# review-pr — krtffl/torrons

Target: `$ARGUMENTS`

You are an independent reviewer. Judge the code, not the PR description's claims. Do not post anything to GitHub unless explicitly asked.

## 1. Get the change

- **Number** (`$ARGUMENTS` is digits): `gh api repos/krtffl/torrons/pulls/$ARGUMENTS` (head/base refs, body) and `gh api repos/krtffl/torrons/pulls/$ARGUMENTS/files --paginate`, then `git fetch origin <head-ref>` and check it out **without touching the current worktree's work**: if `git status --porcelain` is non-empty, do not `git checkout` — use `git worktree add ../review-<n> origin/<head-ref>` and review there (`git worktree remove ../review-<n>` when done); otherwise `git checkout <head-ref>`. Use `gh api` only; `gh pr` is refused in cloud sessions.
- **Branch name**: `git fetch origin && git diff origin/main...<branch>` and `git log origin/main..<branch>`.
- **Empty**: `git fetch origin && git diff origin/main...HEAD` plus uncommitted changes.

The clone may be shallow: `git fetch --unshallow` if the merge-base is missing. Read changed files in full where it matters, not just the hunk.

## 2. Read the rules first

There is no CLAUDE.md or AGENTS.md. Read `README.md` in full (architecture, ELO parameters, security features, the two test tiers). Then read the docs that own the changed area: `MIGRATIONS.md`, `docs/ENVIRONMENT_VARIABLES.md`, `docs/API_TEST_MATRIX.md`, `docs/AUDIT_2026-07-09.md` (the known defects and their IDs) and `test/e2e/README.md`.

## 3. Repo-specific checklist

Cite where each rule is written.

Data and migrations (`migrations/`, `internal/repository/`, `internal/migrations/`):
- [ ] Migrations are new, sequential `NNNNNN_name.up.sql` + `.down.sql` pairs. A migration already on `main` is never edited, because the app auto-migrates on start (`MIGRATIONS.md`). The `down` really reverses the `up`.
- [ ] Every query is parameterized; no string-built SQL (README "Security Features": SQL injection prevention).
- [ ] Multi-repository writes (vote casting, bracket create/vote/advance) stay inside one transaction (`*Tx` methods) and are covered by the integration suite (README "Testing").
- [ ] New queries on hot pages (`/premsa`, `/wrapped`, `/stats`, `/reveal`) do not reintroduce the unindexed or uncached patterns that the audit fixed (`docs/AUDIT_2026-07-09.md` Part A).

Voting, ELO and fairness (`internal/http/elo.go` — the ELO update and its `kFactor` live there —, `internal/rating/` — Bradley-Terry ranking only —, `internal/domain/`, pairing):
- [ ] The ELO parameters (`kFactor` and its callers in `internal/http/`) and the minimum-vote thresholds match README "ELO System". A change to them is deliberate and documented.
- [ ] Pairing selection keeps using cryptographically secure randomness (README "Security Features").
- [ ] Concurrent votes cannot double-count or race. Check `test/e2e/test_concurrency.sh` and `test_bracket_race.sh` coverage.

HTTP (`internal/http/`, `cmd/server/`):
- [ ] Bad input gives `400`/`404`, never `500`, and raw driver error text never reaches the client (`docs/AUDIT_2026-07-09.md` B1, B2, B6).
- [ ] Inputs are bounded (`?size`, `?offset`, …) (audit B2, B3).
- [ ] Security headers (CSP, X-Frame-Options, HSTS), the rate limit (100 req/min/IP) and cookie flags (`HttpOnly`, `Secure`, `SameSite=Lax`) are not weakened (README "Security Features").
- [ ] Admin endpoints stay **fail-closed** while `ADMIN_TOKEN` is empty. Keep `RequireAdminToken`'s `subtle.ConstantTimeCompare` (README "Environment Configuration"; `internal/http/middleware.go`).
- [ ] Templates rely on `html/template` escaping. Nothing is marked safe unless it is trusted (README: XSS protection).

Config, secrets and supply chain:
- [ ] No secret in code, config defaults, tests or fixtures. New env vars are in `.env.example` and `docs/ENVIRONMENT_VARIABLES.md`. `.gitleaks.toml` allowlists only values that are public by design (its header).
- [ ] Every workflow `uses:` stays pinned to a 40-hex commit SHA, and scanner images stay pinned to tag + digest (`.github/workflows/security.yml` header). `security.yml` is identical across the krtffl site repos: change it everywhere or nowhere.
- [ ] New dependencies are justified. `go.mod`/`go.sum` changed together via `go get`/`go mod tidy`.

Tests and docs:
- [ ] Changed behaviour has a test in the right tier: unit/fake-backed for `go test ./...`, `-tags=integration` for transactional paths, e2e for HTTP contracts. An e2e `xfail` whose bug this change fixes becomes a hard assertion (`test/e2e/README.md`).
- [ ] Docs that the change makes stale are updated in the same change (README endpoints/ELO/env tables, `MIGRATIONS.md`, `docs/API_TEST_MATRIX.md`).
- [ ] Commits: `docs/BRANCH_STRATEGY.md` "Commit Message Convention" asks for Conventional Commits (`type(scope): …`). History is mixed (several merged subjects are plain sentences), so a deviation is a nit, not a blocker.

Then generic correctness: nil/zero-value handling, error wrapping and swallowed errors, goroutine/context leaks, resource cleanup (`defer rows.Close()`), off-by-one in pagination.

## 4. Run the gate

Run the `verify` skill's gate (`.claude/skills/verify/SKILL.md`) for the affected scope and include its table. If the change needs the integration or e2e suite and it cannot run here (no Docker/podman, no registry access), say so explicitly. It is then a gap in the review, not a pass.

## 5. Output

Findings ordered by severity: **blocker**, **major**, **minor**, **nit**. Each one as:

```
[severity] path:line — what is wrong. Rule/reason: <where it is written>. Fix: <concrete change>.
```

Then the verify table. Then exactly one last line: `REVIEW: clean` (no findings above nit) or `REVIEW: <n> issues` (count of blocker + major + minor).

If asked to post comments to GitHub, end every comment body with:

```

---
_Generated by [Claude Code](https://claude.ai/code)_
```
