# BL-791 / BL-792 spec

## Behaviour

BL-791 (install, grant, verify):
- Salt read verb `blackbox.sqlstatus` runs `unravis-blackbox sql-status --json` on the minion (same builder as `blackbox.status`, `RemoteSalt.Lib.ps1:843-853`). Output: state, next step, and which grant is needed.
- Salt write verbs `blackbox.installsql` and `blackbox.enablesql` (no arguments) and `blackbox.sqlprofile` (one of three words) go through WriteRequest / WriteApprove like `update.*`. Test-BlackboxWrite refuses anything else. They run `install-sql` and `enable-sql`. No verb runs a grant and none can: the owner runs it in SSMS (rule C14).
- Hard order: install, then the operator grant, then enable. The tool cannot see whether the grant was run, so the runbook (P10) makes the operator confirm it, and the `enablesql` request note must say so; a start before the grant latches a denial (W8-03). Whether `sql-status` can tell "granted" before enable is UNVERIFIED (read `sqlwords.go:42-81`).
- `install-sql` and `sql-status` print two labelled grant texts (SQL 2022 and newer; SQL 2019 and older), no version detection.
- Turning extras on: new `config set sql.profile standard|everything|deep` in `internal/blackbox/configchange.go` (a new ChangeOp verb, same validation, 60 s health wait and rollback as the counter and collector changes), and Salt write verb `blackbox.sqlprofile <value>` with a fixed three-value check. No free text. This touches the admin-only config gate, so its review is a security review. If the service only rereads at start, the runbook adds a service restart (UNVERIFIED).
- Per-sampler verify (no UI), app-side only: a read-only check in `internal/blackbox/sqlsamples.go` over the sample files the app already reads (`ReadSQLSamples` via `HTTPSource` and `/sql/files`). The expected kinds come from the host's profile and `sql.extras` (`ExtrasForProfile`, `ExtrasWithText`), the profile name read from the settings the app already holds; if the app cannot see the profile (UNVERIFIED), the check lists every kind seen and marks none as missing. For each kind: lines seen in the last N hours, last time, corrupt count, truncated count; a kind with no line after its cadence plus grace is "silent". It is a Go function with a test, shown in the existing SQL read report (`SQLReadReport`, `sqlsamples.go:~100`), no new status field and no new host binary. The Salt `sqlstatus` read tells only the service state and next step; it does not read sample files. No separate doctor command exists in `cmd/unravis-blackbox` (searched; none), so none is built.

BL-792 (read-back):
- For each of the 17 kinds, add a `SampleKinds` entry (cap from the writer's exported constant), a strict decoder case in `decodeSQLLine`, and a `SQLSample` field. Single-row kinds (conns, grants, pendingio, trans, workers, mem, facts) decode an object into a pointer; the rest decode an array into a slice and check `len <= cap`. Same rejection rules as health: unknown field, trailing value, over cap, bad enum, bad wait type means a corrupt line.
- Chart lanes (`blackbox_sqlseries.go`), in value order: waiting, locks, trans, qhash, pendingio, latches, grants, workers, mem and memclerks, conns, perfctr, agdetail, rg. Same style as the existing lanes, top-N keys by the existing helper (`blackbox_sqlseries.go:71`). `facts`, `factsdb`, `factscfg` are decode-only: no lane, no UI; the app keeps them as context for names and settings.
- A registry test: every kind registered through `RegisterExtraFactory` or `registerExtraStatement` has a `SampleKinds` entry and a decoder case. This closes the gap that made this item.
- String fields (all engine-defined, no user-named object): reuse the writer's own pattern for each: mem `clerkType`, locks type/mode/status, latches class, qhash hash, waiting `waitType` (RESEARCH lists the regexes). Export each regex or validator from `internal/bbsql` next to `ValidWaitType` (`readback.go:44`) so the reader and writer cannot drift. perfctr `k` is checked against the writer's fixed key table. rg, agdetail, factsdb carry only numeric ids.
- Names: `databaseId`, `poolId` and `cfgId` stay numbers on disk. The reader maps database ids to names from the app side (see open question 2). No `physical_name`, no writer change.
- qtext and `bb-sqlq-*` serving: not built here (open question 1). qhash (numbers only) is in scope.

## Footprint

Recorder budget (1% of one core) is untouched: no new statement, no new cadence. New work is app-side decoding and new Salt verbs. Reader decoders run on files that exist; per-line caps already bound memory.

## Safety

- Numbers and wait types only. No SQL text, no plans in any new reader or lane.
- No Salt verb accepts a free-text argument; commands are fixed strings (REMOTE-SALT rules). The grant is never run by the tool.
- A newer line version (`v>1`) is "newer", not corrupt, as today (`sqlsamples.go:316-319`).
- Install, grant and enable on UK-01 (BG-SRV-UK-01) are HELD until the owner's Servers thread lands.

## Done means (real data path)

- Built and tested now: verbs and their fixture tests, the app-side verify check, `sql.profile` change, both grant texts, the 17 decoders, the registry test, chart lanes on recorded lines.
- NOT verified live until UK-01 is installed and granted: any real line of any extra kind, the verify on a live host, the lanes on real data. Do not tick BL-791 or BL-792 in `docs/BACKLOG.md` before that.
- HELD sequence on UK-01 (after the Servers thread): (1) `update.*` to the build that has the verbs; (2) `blackbox.installsql` (request, approve); (3) the operator runs the printed grant in SSMS; (4) the operator confirms the grant ran; (5) `blackbox.enablesql` (request, approve); (6) `blackbox.sqlstatus` shows running; (7) `blackbox.sqlprofile everything` (request, approve; plus a service restart if needed); (8) after one cadence the app-side per-kind verify must show each extra kind with lines. BL-792 is proved live only at step 8.

## Open questions (owner only)

1. Serve `bb-sqlq-*` (scrubbed query text, BL-575) to the app at all? It conflicts with "no SQL text". Default: not built.
2. Database names: map id to name in the app from where (a once-a-day name list the writer would add, or the owner's own list)? Default: show ids only until answered.
