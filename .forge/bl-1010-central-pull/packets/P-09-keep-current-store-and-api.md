# P-09 The keep-up-to-date choice: stored settings and routes

> **DEFERRED LAST (owner order, 8 Dec 2026). Release label: later. This note overrides the Release and Wave fields below.** The owner's main flow is: the RC agent reaches the Salt master, the master reaches the minion, and the minion reaches that server's own Unravis. There is no common (central) Unravis for now. This packet belongs to the central flow (one PC Unravis copying Blackbox files from many servers, its saved-computer screens, the pull scheduler or keep-up-to-date), so it is NOT built in rc.84 or rc.85 and nothing in rc.84 or rc.85 waits for it. The rest of this packet is unchanged and is built only when the owner re-opens the central flow. Owner answers already given: D-2 (any server can be selected, no restriction; still no remote write without his typed message) and D-8 A (low priority and a short pause for scheduled copies only, after the security review approves the command).

Item folder: `.forge/bl-1010-central-pull/` (spec.md, decisions.md, context.md). Wave: W1 step 3. Risk: high (a write on this PC, a new route, an audit line; Opus review P-20). Release: rc.85. Covers REQ-030, REQ-031, REQ-074, REQ-022, REQ-081, REQ-083, REQ-089, REQ-092, REQ-093 and D-10.

## Outcome

A small store holds, per saved server, computer, kind and folder, whether keep-up-to-date is on and its interval, window, byte cap and rate, plus the marker of its last run and whether it is paused. `GET` and `PUT /api/servers/{id}/keep-current` read and change it. Turning it on or off writes one audit line with the actor. A change that would delete local files (smaller window) or queue behind many computers answers "needs a confirm" with the numbers first. `pullState` then shows `behind` for computers with the choice on.

## Write scope

- `internal/remote/keep/store.go` (new)
- `internal/remote/keep/store_test.go` (new)
- `internal/remote/service/origin.go` (new: `ValidateOrigin`)
- `internal/remote/service/origin_test.go` (new)
- `internal/server/servers_keep.go` (new: routes, handlers, wiring through `ServersDeps.Keep`)
- `internal/server/servers_keep_test.go` (new)
- `internal/server/servers.go` (only the new `Keep` field of `ServersDeps` and its use in `newServersHub`)
- `internal/server/testdata/parity-routes.txt` (two rows)
- `docs/ui/entrypoints.json` (two entries, one per new route)
- `docs/ui/BACKEND-ONLY.md` (two lines, one per `backendOnly` entry)

## Must not change

- Any file outside `## Write scope`.
- The sealed secret path: no secret, key or password may enter a new answer, log line, audit line or error (REQ-070).
- Any remote write: this packet only reads servers (REQ-072).
- `registry.Entry` and `servers.dat` (the settings are NOT in the sealed registry; they hold no secret).
- The scheduler (P-12): this packet stores and serves the choice and starts nothing.
- `internal/remote/pull/*` (P-08 owns the trim): call `pull.WouldRemove`, do not edit it.

## Changes

1. `keep.Store` over a JSON file `servers-keep.json` beside `servers-audit.jsonl`; atomic write (temp + rename); version 1; at most 200 rows; validated on read and write; a damaged file is left as it is and the app says so (never silently reset). `Store.LedgerPath(server, jobID)` gives the trim ledger file of P-08 beside it.
2. `Setting` fields and bounds exactly as REQ-030: `on` (default false), `intervalMinutes` 15..1440 (default 60), `windowDays` 1..365 (default 30), `capBytes` 0.1..64 GiB (default 2 GiB), `rateBytesPerSec` 0.05..25 MiB (default 1 MiB), plus `lastRun{at, skipped, trimNote}` (written by P-12), `paused` and `pausedReason` (written by P-12, cleared when the owner saves the choice again). A refused value gets the sentence of REQ-089: the field name, the allowed range in plain units ("every 15 minutes to 24 hours") and "The saved value is unchanged."; the route answers `invalid` with that sentence.
3. `service.ValidateOrigin(e, machine, kind, dir)`: the computer must be one of the saved server's minion ids (`service.pick`, `internal/remote/service/salt.go:96-108`), the kind one of the five, the folder exactly a saved folder of that kind (`service.request`, `service.go:342-361`); the server's host key must be pinned. The list answer sets `keepCurrent.notCopying` to `machine-not-listed` or `host-key` for a stored row that no longer passes (REQ-093).
4. `PUT` takes `apply` (false answers with the change it would make and writes nothing; true makes it). It writes the audit line first (`keep-current-on` or `keep-current-off`, actor from `audit.ActorFrom`) and only then the file; a failed audit write stops the change (REQ-031). With `apply` true the answer is HTTP 409 `needs-confirm` with the numbers unless the body has `confirm` true, in two cases: (a) `windowDays` is lowered and `pull.WouldRemove` (P-08) counts files and bytes under the new window: `{wouldRemove: {files, bytes}}` (REQ-081); (b) the choice is switched on while 5 or more other computers are already on: `{computersAhead: N}` (REQ-083). The answer always carries `estimate {hours, computersAhead}`: hours = `capBytes` divided by the lower of the setting's rate and the last measured rate (25 KiB per second before any run).
5. `pullState.behind` uses `keep.Setting` (P-01's `Behind` function, including the future-time case, REQ-092).
6. Add the two parity rows: `GET /api/servers/{id}/keep-current` as `cli servers.list`, and `PUT /api/servers/{id}/keep-current` as `ui-only the command-line twin servers keep-current is added by P-22` (a `cli` row for an op the matrix does not hold yet is rejected by `internal/server/parity_routes_test.go:64`); P-22 flips the second row.

7. Add the two entries to `docs/ui/entrypoints.json` (`internal/server/entrypoints_test.go` fails for a route with no entry): both as `backendOnly` with `id` `BL-1010`, `missing` "the Keep this computer up to date switch is not built yet" and `clickPath` `Home > More > Servers > (a saved server) > (a computer) > Keep this computer up to date`, and the two matching lines in `docs/ui/BACKEND-ONLY.md`. P-15 turns both into `ui` entries and removes the lines.

## Proof

- Real data path: tests use a real temp-dir store and the real handler (as `TestPutHostsMinionIdSavedAsAnAliasOfAnotherHost` did for BL-979). Live: P-21 step 5.

## Depends on

P-01 (pull state), P-06 (actor and audit), P-07 (`internal/server/servers.go` order), P-08 (`pull.WouldRemove`). No lane place: the files this packet adds lines to (`internal/server/testdata/parity-routes.txt`, `docs/ui/entrypoints.json`, `docs/ui/BACKEND-ONLY.md`) are append-only (SHARED-RULES R1b), so it waits for no screen packet and for no other item; on a merge conflict in them it keeps both sides and re-runs the checks. P-22 flips the second parity row later (P-22 depends on this packet). Needs `decisions.md` D-5 and D-10 Status answered; if they are still open, build for the recommendations (A) and say so in the PR.

## Eval

1. Scope check: `git diff --name-only $BASE..HEAD | grep -vxF -f <(sed -n '/^## Write scope/,/^## Must not/s/^- `\([^`]*\)`.*/\1/p' .forge/bl-1010-central-pull/packets/P-09-*.md) | wc -l` prints 0 (`$BASE` = the `Base: <sha>` of the first commit, SHARED-RULES R3).
2. `go test ./internal/remote/keep -run 'TestStoreAtomicWrite|TestStoreDamagedFileLeftAsIs|TestSettingBounds|TestEstimateHours' -count=1 -v 2>&1 | grep -c '^--- PASS: '` prints 4 (created here; `TestSettingBounds` tries each bound at, below and above).
3. `go test ./internal/remote/service -run 'TestValidateOrigin' -count=1 -v 2>&1 | grep -c '^--- PASS: '` prints 1 (created here: unlisted computer, unlisted folder, unpinned key and a path with `..` are refused).
4. `go test ./internal/server -run '^(TestKeepOnWritesAuditThenFile|TestKeepFailedAuditChangesNothing|TestKeepDefaultsOff|TestKeepNoSecretInAnswer|TestKeepBadValuesGiveRangeSentence|TestKeepLowerWindowDryRunCounts|TestKeepQueueConfirm|TestKeepSavePausedClearsPause|TestKeepRowForRemovedMachine|TestKeepAuditActorFromContext|TestServersListPullStateBehind)$' -count=1 -v 2>&1 | grep -c '^--- PASS: '` prints 11 (the names are anchored because four existing keeper tests in `internal/server/keeper_test.go` also start with `TestKeep`; created here: `TestKeepOnWritesAuditThenFile`, `TestKeepFailedAuditChangesNothing`, `TestKeepDefaultsOff`, `TestKeepNoSecretInAnswer` (greps the sealed test secret), `TestKeepBadValuesGiveRangeSentence` (0, -1, 14, 1441, "abc", empty, 1e9), `TestKeepLowerWindowDryRunCounts`, `TestKeepQueueConfirm`, `TestKeepSavePausedClearsPause`, `TestKeepRowForRemovedMachine`, `TestKeepAuditActorFromContext` (a context carrying actor `cli` writes a `cli` line), `TestServersListPullStateBehind`).
5. `go test ./internal/server -run 'TestBBRS3RoutesHaveParityEntry|TestCheckParityMutants' -count=1 -v 2>&1 | grep -c '^--- PASS: '` prints 2 (both exist, `internal/server/parity_routes_test.go`; the two new rows are accepted).
6. `grep -c 'keep-current' internal/server/testdata/parity-routes.txt` prints 2, and `go test ./internal/server -run 'TestEntrypointsCoverEverything|TestBackendOnlyDocListsEveryGap' -count=1 -v 2>&1 | grep -c '^--- PASS: '` prints 2 (both exist in `internal/server/entrypoints_test.go`).
7. `node tools/completeness/check.mjs --mode pr --base $BASE --head HEAD` exits 0.
8. `bash tools/ci/prepush.sh` ends with the line `ready to push` (exit 0).

## Parity

- CLI: `unravis servers list` shows `keepCurrent` (P-02 field, filled here); the write is `unravis servers keep-current` (P-22).
- MCP: `servers_list` shows `keepCurrent`; the write is `later: BL-955`.
- Code mode: `unravis.servers_list`; the write is `later: BL-955`.
- Eval: eval 4 `TestKeepNoSecretInAnswer` and `TestKeepAuditActorFromContext` here, and P-22 eval 3 prove the CLI answer equals the route answer.
