# Impact selection (December 2026)

A push to `develop` runs the Go tests only for the packages the change can affect. Everything else (pull requests, `master`, the promotion pull request, the nightly, a manual run) runs in full. No gate is lowered: the required checks `build`, `fast-build`, `linux-gates` and `powershell-syntax` keep their names and rules.

## Why it is sound

Selection starts from a base commit: the head of the newest successful `ci.yml` run on `develop` (`tools/ci/impact-base.mjs`, via `gh api`). The base is used only if it is an ancestor of the commit under test and younger than 24 hours. Otherwise everything runs. Green at the base plus green on every package the diff can reach means green everywhere, by induction. A package is reached when it changed, when it depends on a changed package (reverse dependencies from `go list`, Linux and Windows build tags), or when one of its tests reads a changed file outside its own folder (`reads` in the map).

## When selection applies

| Event | Selection |
|---|---|
| pull request into `develop` | none (fast gate has its own affected-package scope, `tools/ci/fast-scope.mjs`) |
| push to `develop` | yes, from the base above |
| promotion pull request, push to `master`, `schedule` (nightly 01:17 UTC), manual run | never: everything runs |

`ci.yml` job `changes` runs `tools/ci/impact.mjs` and exposes `run_go` and `packages`. The Go jobs (`go-tests`, `go-race`, `linux-tests`) skip when `run_go=false`, and split only the selected packages over the same 4 shards when it is true (`shard-go-packages.mjs --packages`). The matrix stays a fixed 4 (the local pipeline, `internal/localci`, cannot evaluate a matrix built from an expression); a shard that gets no impacted package runs the small package `internal/jcs` as a placeholder so the steps after it still have a result. A full run never pads: an empty shard there fails. `build` and `linux-gates` expect `skipped` for those jobs exactly when `run_go=false`; anything else (failed, cancelled, skipped by accident) fails the gate.

## The map (`tools/ci/impact-map.json`)

- `wide`: paths that can affect everything (go.mod, workflows, tools/ci, baselines). A change there selects everything.
- `reads`: Go tests that read files outside their own folder (paths -> the package folders to run).
- `e2e.areas`, `e2e.specs`, `uiaudit.areas`: which web paths feed which area, which spec exercises which areas, which UI-audit screens belong to an area. A path the map does not know widens to everything.
- To add a path: add it to the right `paths` list and run `node tools/ci/test-impact.mjs`. A new e2e spec without an entry fails that test.

## Safety nets

1. **Unmapped specs and paths** fail `test-impact.mjs` (fast gate, `ci-tools`).
2. **Static scan (read scan)**: `test-impact.mjs` scans every Go test for reads outside its own folder and fails if the map does not tie the read file to that package (exceptions in `tools/ci/impact-reads-allow.json`).
3. **Property test**: for a sample of real commits, the selection contains every package that depends on a changed one per `go list -deps`.
4. **Scope audit** (`tools/ci/scope-audit.mjs`, step in `build`, advisory until it has run clean on real failures): when a full run fails, it checks whether the selection of the commits since the last green develop run would have included each failing package or spec. If not, it prints `wrongly skipped: <test>, add path X to the map` and writes recall to the history.

5. **Nightly net**: the scheduled run fetches the full history and runs `node tools/ci/test-impact.mjs` (read scan, property test over real commits, packages that no OS can build).

A manual run (`workflow_dispatch`) is never used as the base of a later selection, since it may run only part of the jobs.

## Metrics

Every `changes` run on a push to `develop` writes the `impact-report` artifact (changed files, packages selected N of M, why, seconds saved estimate) and a table in the job summary.

## Not done

- A rolling history persisted across runs (the report is per run).
- Selection of e2e specs in the fast gate (the map already computes `e2e.specs`; making it required needs stable Linux e2e first).
- Selection for `web`, `package`, `desktop-sidecar` on a develop push (they still run on every code change).
