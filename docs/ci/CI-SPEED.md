# CI speed (December 2026)

Goal: cut the wall-clock of Unravis CI without lowering any gate. No test is skipped or quarantined, and the required check names `build` and `fast-build` do not change.

## Before (GitHub, last 10 develop and master CI runs, 2 Dec 2026)

| Job | Time |
|---|---|
| `ci.yml` wall-clock | 11 to 16 min |
| `go-race` (one Linux job, no race build cache) | avg 12.6 min, max 15.8 (critical path of `build`) |
| `go-tests` shards (Windows, 3 shards) | avg 5.7 / 8.1 / 7.4 min (unbalanced) |
| `package` | 5.0 min |
| `web` | 3.8 min |
| `linux-gates` (not in the gate) | 9.4 min (one job; now split into `linux-lint` and 4 `linux-tests` shards, new numbers in "After" once measured) |
| fast-gate `go` job (pull request) | 215 to 393 s (serial) |
| fast-gate `web` | 140 to 160 s |
| fast-gate `lint` (advisory) | 130 to 160 s (golangci-lint built from source, 40 to 54 s each run) |

## Changes

1. **`go-race` in 4 shards.** `ci.yml` job `go-race` is a matrix of 4. Each shard takes its packages from `tools/ci/shard-go-packages.mjs` with `tools/ci/go-race-shard-weights.json` (seconds per package under `-race` on a 4-core runner; packages not listed count as 2). Kept as before: the `--check` guard (every package in exactly one shard, an empty shard fails), the same `-skip`, `-timeout`, the data-race grep and the baseline comparison (`baseline-go-tests.txt` + `baseline-go-race.txt`) per shard, and the JSON artifact on failure (`go-race-json-shardN`). New: a race build cache (restore always, save on develop and master pushes only, key = OS, shard, `go.sum`, week and Go version). `build` still needs `go-race`, and a matrix job is only `success` when all four shards are, so any failed, cancelled or skipped shard fails `build`.
2. **`go-tests` in 4 shards**, weights refreshed from the green develop run 46881523578 (the old file was missing `internal/localci` at 178 s). The step names in `.github/local-ci.yml` follow the rename ("of 4").
3. The self-test `node tools/ci/test-shard.mjs` now also checks that both weights files are well formed and balanced, that every `--of N` in `ci.yml` equals the size of its matrix, and that `local-ci.yml` names the shard step the workflow has.

### Fast gate (pull requests)

`fast-gate.yml` is a set of parallel jobs, like build steps that wait only on what they need. `fast-build` (the required check) needs all of them and still has `if: always()`, so a failed, cancelled or unexpectedly skipped job fails it.

4. **Jobs.** `go` = checks that always run (gofmt, vet and cross-vet, tauri sidecar build and test, mod tidy). `go-tests` = affected-package tests in 2 shards, compared with the baseline (skipped on push events only). `go-cover` = joins the shard profiles and prints the diff-cover report (report only, as before). `ci-tools` = the node self-tests and the action-pin check. `web` and `lint` as before. `tools/ci/shard-go-packages.mjs --solo-up-to 12` keeps up to 12 affected packages in one shard (the second shard stays empty and passes), so small changes pay no second runner. `tools/ci/test-fast-gate-jobs.mjs` guards the wiring (fast-build needs every non-advisory job, reads every result, the matrix size equals `--of`, jobs that read `HEAD^1` run the merge script).
5. **golangci-lint binary cached** in the `lint` job (same cache steps as `ci.yml` `linux-gates`). Saves the 40 to 54 s source build on a warm cache.
6. `tools/ci/fast-gate-merge-develop.sh` holds the manual-run merge logic, shared by every job that reads `HEAD^1`. `.github/local-ci.yml` step-exclusive and step-watch keys moved from job `go` to job `go-tests`.

### Not done, on purpose

- **`linux-gates` split (item 5, done 2026-12-02 in a follow-up).** The one 9 to 10 minute job set the length of the whole run. It is now three jobs side by side: `linux-lint` (vet, lint with the cached tool, the comparer self-test), `linux-tests` (the Linux Go tests with the baseline compare, in 4 shards that use the go-race weights) and `linux-gates`, a thin `always()` gate over both with the same result rule as `build`. The required check name `linux-gates` is unchanged. The web install, type check, tests and build are no longer repeated on Linux: the `web` job runs the same four commands. Nothing else was dropped; the Linux test compare against `docs/desktop/baseline-go-tests.txt` stays, per shard. The coverage profile artifact is now `go-linux-cover-1` to `-4`.
- **Local pipeline (unravis-ci):** measured over the last 20 local runs: the `go-tests` shards serialize on the `desktop-first-instance` step-exclusive lock (about 450 s per shard), so more shards do not help locally. `go test -p` already defaults to the core count. A real local win needs the lock narrowed to the desktop-app packages. That is a Go/workflow change and is only recommended here.

Weights only balance the load. Refresh them from a green run when a shard drifts (the per-package time is the last column of `go test` output, or the `Elapsed` of the package line in `go test -json`).

## After

(filled in after the changes ran on develop)
