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
| `linux-gates` (not in the gate) | 9.4 min |
| fast-gate `go` job (pull request) | 215 to 393 s (serial) |
| fast-gate `web` | 140 to 160 s |
| fast-gate `lint` (advisory) | 130 to 160 s (golangci-lint built from source, 40 to 54 s each run) |

## Changes

1. **`go-race` in 4 shards.** `ci.yml` job `go-race` is a matrix of 4. Each shard takes its packages from `tools/ci/shard-go-packages.mjs` with `tools/ci/go-race-shard-weights.json` (seconds per package under `-race` on a 4-core runner; packages not listed count as 2). Kept as before: the `--check` guard (every package in exactly one shard, an empty shard fails), the same `-skip`, `-timeout`, the data-race grep and the baseline comparison (`baseline-go-tests.txt` + `baseline-go-race.txt`) per shard, and the JSON artifact on failure (`go-race-json-shardN`). New: a race build cache (restore always, save on develop and master pushes only, key = OS, shard, `go.sum`, week and Go version). `build` still needs `go-race`, and a matrix job is only `success` when all four shards are, so any failed, cancelled or skipped shard fails `build`.
2. **`go-tests` in 4 shards**, weights refreshed from the green develop run 46881523578 (the old file was missing `internal/localci` at 178 s). The step names in `.github/local-ci.yml` follow the rename ("of 4").
3. The self-test `node tools/ci/test-shard.mjs` now also checks that both weights files are well formed and balanced, that every `--of N` in `ci.yml` equals the size of its matrix, and that `local-ci.yml` names the shard step the workflow has.

Weights only balance the load. Refresh them from a green run when a shard drifts (the per-package time is the last column of `go test` output, or the `Elapsed` of the package line in `go test -json`).

## After

(filled in after the changes ran on develop)
