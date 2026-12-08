# P-09 The keep-current choice: stored settings and routes

Wave: W1.3. Risk: high (a write on this PC, a new route, an audit line; Opus review P-20). Release: rc.85. Covers REQ-030, REQ-031, REQ-074, REQ-022.

## Outcome

A small store holds, per saved server, machine, kind and folder, whether keep-current is on and its interval, window, byte cap and rate. `GET` and `PUT /api/servers/{id}/keep-current` read and change it. Turning it on or off writes one audit line with the actor. `pullState` then shows `behind` for machines with the choice on.

## Write scope

- `internal/remote/keep/store.go` (new)
- `internal/remote/keep/store_test.go` (new)
- `internal/remote/service/origin.go` (new: `ValidateOrigin`)
- `internal/remote/service/origin_test.go` (new)
- `internal/server/servers_keep.go` (new: routes, handlers, `WithServersKeep`-style wiring through `ServersDeps.Keep`)
- `internal/server/servers_keep_test.go` (new)
- `internal/server/testdata/parity-routes.txt` (two rows)

## Must not change

- Any file outside `## Write scope`.
- The sealed secret path: no secret, key or password may enter a new answer, log line, audit line or error (REQ-070).
- Any remote write: this packet only reads servers (REQ-072).
- `registry.Entry` and `servers.dat` (the settings are NOT in the sealed registry; they hold no secret).
- The scheduler (P-12): this packet stores and serves the choice and starts nothing.
- `internal/server/servers.go`: the `Keep` field of `ServersDeps` is added in P-07's edit of that file; if absent, write it here and say so in the PR.

## Changes

1. `keep.Store` over a JSON file `servers-keep.json` beside `servers-audit.jsonl`; atomic write (temp + rename); version 1; at most 200 rows; validated on read and write; a damaged file is left as it is and the app says so (never silently reset).
2. `Setting` fields and bounds exactly as REQ-030: `on` (default false), `intervalMinutes` 15..1440 (default 60), `windowDays` 1..365 (default 30), `capBytes` 0.1..64 GiB (default 2 GiB), `rateBytesPerSec` 0.05..25 MiB (default 1 MiB). Anything else is refused with `invalid`.
3. `service.ValidateOrigin(e, machine, kind, dir)`: the machine must be one of the saved server's minion ids (`service.pick`, `salt.go:96-108`), the kind one of the five, the folder exactly a saved folder of that kind (`service.request`, `service.go:342-361`); the server's host key must be pinned.
4. `PUT` writes the audit line first (`keep-current-on` or `keep-current-off`, actor from `audit.ActorFrom`) and only then the file; a failed audit write stops the change (REQ-031).
5. `pullState.behind` uses `keep.Setting` (P-01's `Behind` function).
6. Add the two parity rows: `GET /api/servers/{id}/keep-current` `cli` (via `servers.list`), `PUT /api/servers/{id}/keep-current` `cli` (via `servers.keepCurrent`, P-13).

## Proof

- Real data path: tests use a real temp-dir store and the real handler (as `TestPutHostsMinionIdSavedAsAnAliasOfAnotherHost` did for BL-979). Live: P-21 step 5.

## Depends on

P-01 (pull state), P-06 (actor and audit), P-07 (`ServersDeps.Keep`, folder id).

## Eval

1. `go test ./internal/remote/keep -count=1` passes with `TestStoreAtomicWrite`, `TestStoreDamagedFileLeftAsIs`, `TestSettingBounds` (each bound at, below and above).
2. `go test ./internal/remote/service -run 'TestValidateOrigin' -count=1` passes: unlisted machine, unlisted folder, unpinned key and a path with `..` are refused.
3. `go test ./internal/server -run 'TestServersKeep' -count=1` passes: `TestKeepOnWritesAuditThenFile`, `TestKeepFailedAuditChangesNothing`, `TestKeepDefaultsOff`, `TestKeepNoSecretInAnswer` (greps the sealed test secret).
4. `go test ./internal/server -run 'TestParityRoutes' -count=1` passes with the two new rows.
5. `grep -c 'keep-current' internal/server/testdata/parity-routes.txt` is 2.
6. `go test ./internal/server -run 'TestServersListPullState' -count=1` passes and includes a `behind` case.
7. `node tools/completeness/check.mjs --mode pr --base origin/develop --head HEAD` exits 0
8. `bash tools/ci/prepush.sh` ends with the line `ready to push` (exit 0)

## Parity

- CLI: `unravis servers list` shows `keepCurrent` (P-02 field, filled here); the write is `unravis servers keep-current` (P-14).
- MCP: `servers_list` shows `keepCurrent`; the write is `later: BL-955`.
- Code mode: `unravis.servers_list`; the write is `later: BL-955`.
- Eval: eval 3 `TestKeepNoSecretInAnswer` and P-14 eval 5 prove the CLI answer equals the route answer.
