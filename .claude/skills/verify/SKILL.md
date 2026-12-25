---
name: verify
description: Runs the krtffl/torrons Go gate exactly as .github/workflows/ci.yaml does (gofmt, go build, go vet, golangci-lint, go test, the Postgres-backed integration suite), adds the e2e suite when the change needs it, and reports each step as pass/fail/skipped. Use when a change in the torrons (Torrorèndum) Go app is about to be committed, pushed or marked ready, or when asked "is this ready?", "run the tests" or "does CI pass?".
allowed-tools: Bash, Read, Grep, Glob
---

# verify — the krtffl/torrons gate

"Done" here means the steps of `.github/workflows/ci.yaml` (job `test`) are green locally, plus the deeper suites whenever the change touches what only they cover.

## The gate, in order

Run from the repo root. `ci.yaml` runs on every push and PR with no path filter, so **steps 1-4 and 6 always run**, even for a docs-only change.

| # | Step | Command | Source |
|---|---|---|---|
| 1 | gofmt | `"$(go env GOROOT)/bin/gofmt" -l .` → must print nothing | ci.yaml `gofmt` |
| 2 | build | `go build ./...` | ci.yaml `build` |
| 3 | vet | `go vet ./...` | ci.yaml `vet` |
| 3b | lint | `golangci-lint run ./...` (v2.14.0, config `.golangci.yaml`) | ci.yaml `lint` |
| 4 | test | `go test ./...` | ci.yaml `test`; README "Testing" (fast tier) |
| 5 | release build (if `Makefile`, `Dockerfile`, `version/`, `config/` or `cmd/` changed) | `make dist && make clean` | Dockerfile runs `make dist` / `make dist-arm64` |
| 6 | integration | the three README steps: throwaway `postgres:16`, `migrate … up`, then `DB_HOST=localhost DB_PORT=5433 … go test -p 1 -tags=integration ./internal/http/... ./internal/game/...` | ci.yaml `integration test`; README "Testing" (integration tier); `internal/http/integration_test.go` |
| 7 | e2e (if routing, middleware, headers, caching, rate limiting or any HTTP contract changed) | `test/e2e/run.sh` (or `ONLY=<module> test/e2e/run.sh`) | `test/e2e/README.md`. **Not in CI** |

CI also runs `.github/workflows/security.yml` — on every PR, on push to `main`, and weekly: gitleaks on the PR's commits, OSV-Scanner over `go.sum`, and Semgrep `p/default`, where ERROR blocks. Locally, run the same pinned images from that file when Docker can pull them. Otherwise mark them "CI only".

## Prerequisites

- Go as declared in `go.mod` (`go 1.27.0`). With `GOTOOLCHAIN=auto`, an older local `go` downloads it. Use that toolchain's `gofmt` (step 1), not an older one on `PATH`.
- Steps 1-5 need no database. Step 6 needs Docker/podman and the `migrate` CLI. Step 7 needs podman (or `TORRO_E2E_REUSE_DB_URL`), `curl`, `python3`.
- No `.env` is needed for 1-5. The Makefile includes `.env` only if it exists.

## Known false results

- `gofmt -l` listing files only under an older local Go is a version skew, not a formatting bug: re-run with the toolchain `gofmt` from step 1.
- e2e `xfail` lines are **known, documented defects** that keep the run green (`test/e2e/README.md` "How the known-bug guards work"). A cyan "now correct" line means a bug got fixed: convert that guard to a hard assertion in the same change.
- A Docker Hub `429` on `postgres:16` or a scanner image is an environment limit, not a test failure: report the step as skipped with that reason.

## Hard rules

- Never `--no-verify`. Never `t.Skip`, delete, or build-tag away a test to get green, and never move a failing test behind `-tags=integration` to hide it from CI.
- Never add an e2e `xfail` guard for a defect your change introduced. `xfail` is only for pre-existing, recorded bugs.
- Never edit `go.sum` by hand or allowlist a real secret in `.gitleaks.toml`. Its header says to rotate the secret instead.
- A step that could not run is reported as **skipped, with the reason**, never as pass.

## Report

```
| step | command | result |
|---|---|---|
| gofmt | gofmt -l . | pass |
| build | go build ./... | pass |
| vet | go vet ./... | pass |
| lint | golangci-lint run ./... | pass (0 issues) |
| test | go test ./... | pass (6 packages with tests) |
| release build | make dist | skipped: no build inputs changed |
| integration | go test -p 1 -tags=integration ./internal/http/... ./internal/game/... | skipped: Docker Hub 429 on postgres:16 |
| e2e | test/e2e/run.sh | skipped: no HTTP contract changed |
| security | gitleaks / osv / semgrep | CI only (images not pullable here) |
```

Then exactly one line: `VERIFY: pass` or `VERIFY: fail (<step>)`. Steps 1-4 (3b included) and 6 must pass. If 6 could not run, or 7 applies to the change and could not run, say so in the verdict: `VERIFY: pass (integration not run: <reason>)`.
