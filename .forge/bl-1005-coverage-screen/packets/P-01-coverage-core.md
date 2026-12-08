# P-01 coverage-core: one shared table for types, classes and the staleness judge

Item folder: `.forge/bl-1005-coverage-screen/` (spec.md, decisions.md, context.md). Run every Eval in Git Bash from the repository root (lines starting `pwsh` excepted). `$BASE` is the commit this packet branched from; the builder writes `Base: <sha>` in the first commit message (SHARED-RULES R3).

Wave W0, step 1. Release rc.84. Free to start (does not wait for D-1 or D-2). Risk: medium (new package, no behaviour change in any door yet). Builder: Sonnet, medium effort.

## Outcome
A new neutral Go package that holds, in one place: the seven data type ids, the group-name to type table, the class of each type (heartbeat, sparse, steady), the status words with their fixed `say` sentences, and one function that judges a row from (class, newest record, heartbeat, now, truncated, pulledThrough), and one pure function `Detail` that builds the per-type rows (first, last, gaps, recorded) from a neutral input (type times in milliseconds per type from the 24 hour read and from the 10 minute tail, the recorder's own first and last sample, bucket seconds, retained-from, truncated). It moves the logic that today sits inside `bbCoverageDetail` (`internal/mcp/blackbox_coverage.go:148-243`) so the MCP bridge and the app server share it. No door uses it yet. It imports no `internal/mcp`, no `internal/server`, so BOTH can import it (the in-package tests of `internal/mcp` import `internal/server`, so a server import of `internal/mcp` would be an import cycle).

## Write scope
- `internal/blackbox/coverage/types.go` (new)
- `internal/blackbox/coverage/judge.go` (new)
- `internal/blackbox/coverage/judge_test.go` (new)
- `internal/blackbox/coverage/detail.go` (new)
- `internal/blackbox/coverage/detail_test.go` (new)
- `internal/blackbox/coverage/groups_test.go` (new)
- `internal/blackbox/coverage/copy.go` (new)
- `internal/blackbox/coverage/copy_test.go` (new)

## Must not change
Any file outside the eight above. In particular not `internal/mcp/*`, `internal/clicore/*`, `internal/server/*`, the golden files, `docs/mcp/CHANGELOG.md` or `internal/mcp/contract.go` (those are P-02 and P-03, and the contract bump is BL-1009 P-17's, SHARED-RULES R2).

## Changes
1. Constants `TypeHost = "host_metrics"`, `TypeProcesses`, `TypeEvents`, `TypeSQL`, `TypeIISLog = "iis_log"`, `TypeQueue = "queue"`, `TypeServices = "services"`; `Order` slice in the fixed order of REQ-005 (all seven, always: SHARED-RULES R5).
2. `TypeOfGroup(group string) string`: `proc10`, `procIO`, `processes` to processes; `events`, `dumps` to events; `sqlHost`, `sqlDmv`, `sqlLog` to sql (decide `sqlLog` in the test; today it falls to host: record the decision in a comment); `iisLog` to iis_log; `http` to queue; `services` (the group name BL-1008 P-06 adds; this table has an explicit entry now so the map-completeness test stays green when that group appears) to services; everything else host_metrics. One map, not a switch spread over files.
3. `ClassOf(type) Class` returning heartbeat, sparse or steady.
4. `Status` words and `Say(status, type)` fixed sentences from `spec.md` (the "Not readable" sentence is in the copy rules; each `say` is at most 160 characters).
5. `Judge(in Input) Verdict`. Input: type, class, last (nil allowed), heartbeat (nil allowed), now, truncated, staleAfter (default 5 min), pulledThrough (nil allowed; when set it replaces `now` in rules 1, 5 and 6, REQ-016). Verdict: status, stale, behindHostSeconds (nil for host and when no last), say. Rules exactly as the precedence list in `spec.md` (rules 0 to 6) and REQ-002 to REQ-004, REQ-012. Boundary: exactly staleAfter is not stale.
6. `ClockAhead(heartbeat, now time.Time) bool`: true when the heartbeat is more than 5 minutes later than `now` (exactly 5 minutes is false), REQ-017. `Detail` returns it as `ClockAhead`, and in that case judges rows against the heartbeat, not the clock.
7. `SQLStatus(verdict string) Status` per REQ-007.
7b. `PulledThrough(dir string) (time.Time, bool)` in `copy.go` (REQ-016): reads at most 1 MiB of `<dir>/pull-record.json` (the name is a local constant equal to `pull.RecordName`, `internal/remote/pull/pull.go:33`; the package must not import `internal/remote/pull`), refuses a link (`Lstat`), a missing, damaged or oversized file, a missing or zero `finished`, and a `finished` more than 5 minutes in the future; returns the `finished` time in UTC. Nothing is guessed: any refusal returns `false`.
8. `Detail(in DetailInput) []Row`: the same rules as `bbCoverageDetail` today (bucket-end for non-host types, clamp first to retained-from, gaps counted from the start of the recording, `recorded` for events with only id counts), then `Judge` per row, always the seven rows in `Order`. A local pure `CountStretches(times, start, end, bucketSeconds)`; a test in P-02 proves it equals `len(bbStretches(...))` on the same data.

## Proof
Table tests. No Go compile is needed to write the packet; the builder runs the commands below.

## Depends on
- Nothing (P-01b follows it). Spec decisions D-1 A and D-2 A (if the owner picks B, `Judge` for steady types treats the heartbeat as the only rule: one `if`). If a decision is still `open`, build for the recommendation and say so in the PR.
- Lane C (SHARED-RULES R1): first packet of BL-1005 in the lane, then P-01b, P-02, P-03, P-05, P-06, then BL-1008 P-06. This packet creates new files only, so it needs no wait for another item.

## Eval
1. The seven tests exist and pass: `go test ./internal/blackbox/coverage -run '^(TestBL1005GroupMapIsComplete|TestBL1005DetailRules|TestBL1005JudgeTable|TestBL1005ClockAheadFlag|TestBL1005PulledCopyJudge|TestBL1005CountStretches|TestBL1005PulledThroughReadsRecord)$' -count=1 -v 2>&1 | grep -c '^--- PASS: '` prints 7, and `cat internal/blackbox/coverage/*_test.go | grep -c '^func TestBL1005'` prints 7 (all created here). `TestBL1005PulledThroughReadsRecord` has rows for a good record, a missing file, damaged JSON, a file over 1 MiB, a link, a zero `finished` and a `finished` 10 minutes ahead (the link row is skipped with a reason where the PC cannot make links, and the builder says so in the PR): `go test ./internal/blackbox/coverage -run '^TestBL1005PulledThroughReadsRecord$' -count=1 -v 2>&1 | grep -c '^    --- PASS: '` prints at least 6.
2. `TestBL1005GroupMapIsComplete` takes every name from a copy of `groupPresent` (`internal/clioffline/blackbox_window.go:82`) and `bbSeriesGroupNames` (`internal/mcp/blackbox.go:49`) listed in the test file and fails when a name has no explicit entry in the table (explicit "host_metrics" counts as an entry); its list also holds `services`. Proof it can fail: the same test with `services` removed from the table is run once by hand and the builder pastes the failing line in the PR.
3. `TestBL1005DetailRules` reproduces the cases of the existing `TestBBCoverageDetailPerDataType`, `TestBBCoverageNeverReachesBeforeRetainedFromAndCountsNoGapThere` and `TestBBCoverageStaleUsesTheBucketEndForBucketAccurateTypes` (names in `internal/mcp/blackbox_host_test.go:684`, `blackbox_review_test.go:67` and `:96`) as `t.Run` rows on the neutral input: `go test ./internal/blackbox/coverage -run '^TestBL1005DetailRules$' -count=1 -v 2>&1 | grep -c '^    --- PASS: TestBL1005DetailRules/'` prints at least 3.
3b. `TestBL1005JudgeTable` has one `t.Run` row per case, at least 22: heartbeat fresh, exactly 300 s, 301 s, 600 s; sparse with and without records; steady behind by 301 s and 300 s; no record; truncated with no record; clock ahead (lag 0); a saved copy 6 hours old with `pulledThrough` 2 minutes after the heartbeat (`recording`) and 20 minutes after (`stopped`); and the collisions: host stopped with SQL `too-many-rights` (expect `stopped`), host stopped with SQL `not-installed` (`stopped`), SQL verdict `ready` with SQL 400 s behind (`behind`), truncated with host stopped (`stopped`), no heartbeat with a `lastSample` fact (rule 0 uses it), no heartbeat and no fact (`not-recorded`), SQL `not-reported` with no record (`cannot-tell`). `go test ./internal/blackbox/coverage -run '^TestBL1005JudgeTable$' -count=1 -v 2>&1 | grep -c '^    --- PASS: TestBL1005JudgeTable/'` prints at least 22. `TestBL1005ClockAheadFlag` has rows at 300 s ahead (false) and 301 s ahead (true) and at 0.
4. `go list -deps ./internal/blackbox/coverage | grep -c "internal/mcp\|internal/server"` prints `0` (a leaf package: the in-package tests of `internal/mcp` import `internal/server`, so `internal/server` must not import `internal/mcp`).
5. `go vet ./internal/blackbox/coverage` exits 0.
6. Only the write scope changed: `git diff --name-only $BASE..HEAD | grep -vxF -e internal/blackbox/coverage/types.go -e internal/blackbox/coverage/judge.go -e internal/blackbox/coverage/judge_test.go -e internal/blackbox/coverage/detail.go -e internal/blackbox/coverage/detail_test.go -e internal/blackbox/coverage/groups_test.go -e internal/blackbox/coverage/copy.go -e internal/blackbox/coverage/copy_test.go | wc -l` prints 0.

## Parity
- CLI: later: BL-1005 P-02 wires `unravis blackbox coverage` to this package (no door changes in this packet, a pure library).
- MCP: later: BL-1005 P-02 `blackbox_get_coverage`.
- Code mode: later: BL-1005 P-02 `unravis.blackbox_get_coverage`.
Parity eval for the library: Evals 1 to 3b are the single source the doors reuse; P-02 and P-03 prove each door returns what this package decides.
