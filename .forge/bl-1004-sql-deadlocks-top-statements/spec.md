# BL-1004 spec: SQL deadlocks, plan changes and top statements in the charts

Assumes the recommended options of `decisions.md` (D-1 A, D-2 A, D-3 A, D-4 A, D-5 A, D-6 A). Each requirement says which decision it depends on. Evidence locators are in `context.md`. UI placement, columns and visuals wait for the prototype (BL-1011).

## Terms (used the same way in every packet)

- **Deadlock time**: one UTC time from `bb:deadlocks` (Deep, hourly). Exact to the event.
- **Deadlock seen**: a reading in which the counter `deadlocksPerSec` was above 0. Exact only to the reading.
- **Statement**: one query hash (`qHash`). **Plan fingerprint**: one `qPlanHash` of that statement. A statement can have several.
- **Delta**: the change between two readings, as stored in the qhash rows (`qExecs`, `qCpuUs`, `qElapsedUs`, `qReads`). **In range**: the sum of deltas of the samples inside the answer's window.
- **New plan seen**: in one answer's window, a statement has a plan fingerprint whose first sample is later than an earlier sample of the same statement that carried a different, non-empty fingerprint (D-6 A).

## Requirements

### Process and safety

**REQ-001** (Goal 4; BL-810 and BL-822 text "needs the Opus security review"). `docs/blackbox/BL-810-822-security-review-record.md` exists, written by an Opus reviewer from the files named in packet P-00. It lists every finding with an id, a severity (`critical`, `high`, `medium`, `low`, `info`) and a status (`fixed`, `accepted by owner`, `open`), and ends with one line `VERDICT: <pass|pass with conditions|fail>`. It answers the seven questions of `docs/blackbox/BL-810-822-security-review-brief.md` by number, and reconciles the 2026-11-13 rejection of query-stats deltas (BL-102).

**REQ-002** (R1 "Query text optional and off by default"; D-4 A). No new field, line key, marker or panel row carries statement text, a plan, a handle, a login, a host or a database name. Keys and fields hold only hashes (`0x` plus 16 hex digits), numbers and fixed words. A test fails if a new answer field contains a string that is not one of those shapes.

**REQ-003** (`CLAUDE.md`, LOAD-NOT-DURATION). No new SQL statement and no new recorder collector is added by BL-1004 in the recommended path. All new work is read-time, over samples already recorded. If the owner picks D-1 B or C or D-5 B, that is a separate packet with its own footprint record (budget, measurement command, evidence) and its own security addendum.

### Shared series code (one place, every door)

**REQ-010** (R1b; D-2). For every distinct deadlock time inside the window found in `deadlocks` samples, the series answer's `markers[]` holds one entry `{t, kind: "deadlock"}`. The same time read in two samples counts once (the rule `addHealthSeries` already uses). At most 50 such markers are returned, newest kept; the answer's SQL part says how many older ones were dropped (`deadlocksCut`) and how many distinct deadlock times the window held in all (`deadlocksTotal`, the markers returned plus `deadlocksCut`), so the recorder's own notes keep room under the MCP cap of 100. `deadlocksTotal` counts markers of both kinds, not deadlocks: a `deadlock-seen` marker is one counter reading above 0 and can stand for several deadlocks in its interval (amended 2026-12-22). MCP `blackbox_get_events` keeps the deadlock markers first (newest first, `deadlock` then `deadlock-seen`) when the markers pass its cap of 100, and says `markersTruncated`.

**REQ-011** (R1b; D-2). For a reading where `sqlHost.<instance>.deadlocksPerSec` is above 0 and no `deadlock` marker lies inside that reading's interval, the answer holds `{t: reading time, kind: "deadlock-seen"}`. Where file times of the same instance exist for the interval, the counter marker is not added (no double count). The file times come from the instance the SQL service reads (`probe.instance`, the default instance when neither instance nor port is set); for a port alone the instance is not known and a file time covers every instance (amended 2026-12-22). UNVERIFIED: the exact key of the counter on a default instance; the packet reads `internal/blackbox/sqlhost.go` and the series key builder to name it.

**REQ-012** (parity; Goal 1). `unravis blackbox events`, MCP `blackbox_get_events` and Code mode list the `deadlock` and `deadlock-seen` markers in `markers[]` with the same times as `blackbox series` returns and the panel draws. The tool texts and CLI help say these kinds exist.

**REQ-020** (R1c; D-5 A, D-6 A). The series answer's SQL part carries `topStatements`: at most 20 rows, ranked by CPU in range, each `{rank, qHash, cpuUs, elapsedUs, reads, execs, plans: [{qPlanHash, firstSeen}], planSeen, planSeenAt}`. Sums use only deltas of samples inside the window, never cumulative totals. Ties break by `qHash` ascending. A pair whose counters went down (plan left the cache) was already skipped by the recorder and adds nothing. Samples without `qPlanHash` (older recordings, SQL NULL) add to the statement and contribute no plan. `planSeen` is set by a `qPlanChange` row, or by a plan first seen after another plan of the statement whose `qPlanCreated` lies inside the BL-1172 freshness window of the previous sample (`bbsql.FreshPlan`): the recorder drops a pair's row in an interval where it did not run, so an old cached plan that runs again is not a new plan. A statement whose only rows are `qPlanChange` rows (no interval figures) is left out of the ranking (amended 2026-12-22).

**REQ-021** (R1c "delta per interval"). The panel and every door print `topStatements` as returned. Nothing recomputes the rank or the sums on the client. A test proves that the server's own golden answer, read by the MCP, CLI and web parsers, gives identical `rank`, `qHash`, `cpuUs`, `planSeen` values.

**REQ-022**. `topStatements` is outside `lines[]`, so the 40-line cap and the five-pair line limit (`bbSQLMaxQueryPairs`) are unchanged. The old `sqlDmv.qhash.*` lines are unchanged.

**REQ-023** (four "no data" reasons, hub note section 5, `docs/research/rc-agent-grooming/research/B-sql-deadlocks-and-plans-primary.md`). The SQL part carries `topStatementsState`, one of `rows`, `none` (qhash samples were read, nothing was heavy in range: a real zero), `not-recorded` (no qhash sample in range: not Deep, service off, or range before it started), `cut` (rows exist but at least one sample was cut at the service's row cap, or the SQL read stopped at its byte, line or hour limit or part way, so totals are low; the limited read was added 2026-12-22). Deadlocks have the same split in `deadlocksState`: `rows`, `none` (deadlock reads exist, none in range), `counter-only` (no file samples, counter present), `not-recorded`. A permission or version reason comes from the existing `sql-status` card, not from this field.

**REQ-024** (amended 2026-12-22, see notes.md). The recorder's first qhash cycle after a restart (or after its connection's epoch changed) gives no rows (it emits no deltas), so no made-up row can appear in `topStatements`. A window that holds one later sample shows that sample's real deltas. Test: `internal/bbsql/extras_qhash_bl1004_test.go` (TestBL1004FirstQHashCycleAfterARestartGivesNoRows).

### The three doors and Code mode

**REQ-030** (Goal 2; parity rule 2026-12-03). MCP `blackbox_get_series` returns a `sql` object (today the tool output has no `sql` key: `bbSeriesIn` at `internal/mcp/blackbox.go:357-376` does not decode it and the output map at `:660-665` does not write it) holding `topStatements`, `topStatementsState`, `deadlocksState`, `deadlocksCut` and `deadlocksTotal`, unchanged from the server. The CLI `unravis blackbox series` prints a "TOP STATEMENTS" table (RANK, STATEMENT, CPU TIME, TOTAL TIME, DISK READS, TIMES RUN, PLANS SEEN, NEW PLAN: the same words as the panel, REQ-042) and a "DEADLOCKS" line under the group rows when `--group sqlDmv`, `sqlDmv.health` or `sqlDmv.qhash` is asked; `-o json` prints the same as the MCP tool. Code mode gets the same through the tool. Help text on each says the kinds and fields exist and what "new plan seen" means.

**REQ-031**. `internal/clicore/schemas/blackbox.series.json`, `internal/clicore/schemas/blackbox.events.json`, `internal/capdata/capabilities.json`, `internal/capdata/llms.txt`, `docs/llms.txt`, `internal/clicore/cmdtree/testdata/adapter-contracts.golden` and `internal/codemode/bindings/testdata/unravis.d.ts` describe the new fields (generated files are regenerated with the generator the failing test names, never merged by hand). The existing golden tests pass. The packet writes the contract fragment `docs/mcp/contract-fragments/BL-1004-P-02.md` and never edits `ContractVersion` or `docs/mcp/CHANGELOG.md` (SHARED-RULES R2: BL-1009 P-17 makes the one bump for rc.84).

### Web screen (waits for the approved prototype)

**REQ-040** (R1b). On the Blackbox chart screen, each `deadlock` marker is drawn on the time axis of every chart in the range, like a dump or restart; `deadlock-seen` is drawn lighter. Hover or focus says, in plain words, "A deadlock happened here: SQL Server stopped one of two sessions that were waiting on each other. Exact time: 14:02:11 UTC." and for the counter kind "SQL Server counted a deadlock in this reading (time is approximate)." The "What happened" list includes both kinds. Not a "Recorder note: deadlock" fallback (`blackboxHappened.ts:203-214`).

**REQ-041** (R1c). A "Top statements" view lists `topStatements` for the range on screen, with a column header that names the sort ("CPU time in this range"), a short statement label and the plain words in REQ-042. It follows the range and the host on screen. It offers a way to open the "New plan seen" marker's statement and back. No query text, no object name column in this release (D-1 A): one sentence says object names are not recorded yet.

**REQ-042** (copy rules for a first-time investigator; `docs/prototypes/KNOWN-CONFUSIONS.md`, `PIPELINE.md`). One sentence at the top of the panel says what the panel is ("The statements that used the most SQL Server time in this range."). The words: "Statement" for a query hash (the code behind a "?" help: "SQL Server's short code for this kind of statement. It is not the statement's text."). Columns, named once and used the same in the CLI table: "CPU time" (processor time the statement used), "Total time" (how long SQL Server took in all to run it), "Disk reads" (pages read), "Times run", "Plans seen". The phrase "New plan seen" with help "SQL Server used a different way to run this statement. This is often normal; it is worth a look when the statement also got slower." No "plan handle", "fingerprint" as the only label, "qhash", "delta", "DMV" or "hash" on the first screen. Two statements never show the same label. The sort is named in the header, never a silent dropdown.

**REQ-043** (states: empty, loading, error, long, many, keyboard). Empty `none`: "No statement was heavy in this range. SQL Server was read." Empty `not-recorded`: "SQL statements are not recorded for this range" plus one reason, in the words of the Open status SQL card: "SQL detail is switched off for this computer (the Deep setting)", "The SQL reader is not running" or "This SQL Server is too old for this view" (the "SQL reader" is the part of the Blackbox that reads SQL Server, not a Windows service). `cut`: "Some readings were cut, so these totals are lower than the real ones." Loading: the chart's existing skeleton. Error: the existing series error text. Long hashes or numbers: truncated with the full value on focus. Many: 20 rows then "20 of N" (N is not returned; say "the 20 heaviest"). Keyboard: marker and rows reachable by Tab, Enter opens the explanation, Esc closes. 1440 and 390 px.

**REQ-044** (Reachable: `.github/PULL_REQUEST_TEMPLATE.md` "Does a person reach this?"). From Home, a Playwright test follows the clicks Home > More > Blackbox > the host > Open charts > the SQL group view and finds the Top statements view and a deadlock marker, on mock data labelled MOCK in the PR body. Parity section names `unravis blackbox series --group sqlDmv.qhash`, `blackbox_get_series`, and Code mode `blackbox_get_series`.

**REQ-045** (clumsy-user finding CLU-20: the investigator must not count 50 markers as all of them). When `deadlocksCut` is above 0, the panel, the chart's marker legend and the CLI DEADLOCKS line say "Showing the newest 50 of N deadlocks", where N is `deadlocksTotal`; the MCP and Code mode answer carry the same two numbers and their tool text says what they mean. The sentence is built from the answer's two numbers, never from counting markers on the client.

### Footprint (budget for read-time work)

**REQ-050**. Server cost of `topStatements`: one pass over the SQL samples already read for the window (at most 288 qhash samples in 24 hours at 5 minutes, at most 50 rows each, so at most 14,400 rows; at the longest window the route allows, 7 days = `bbMaxSpan` at `internal/server/blackbox.go:179`, 2,016 samples and at most 100,800 rows). The series route already reads and sums every qhash sample in the window for the existing `sqlDmv.qhash` lines, so `topStatements` adds no read and is not cut to a shorter span (it must agree with those lines). Bound by two tests: allocations for a full 24-hour fixture and for a full 7-day fixture stay under stated limits set at the first run plus 25%, asserted with `testing.AllocsPerRun`, and the answer adds at most 20 rows and 20 plan lists of at most 8 entries each (`plans` cut at 8, the rest counted in `plansMore`). No new statement, no new file, no new recorder state. A `throttled` marker eval does not apply (nothing runs on the recording path); the packet says so in its footprint note.

### Live proof

**REQ-060** (Goal 5; BL-791, BL-808). On BG-SRV-UK-01, with the owner's own typed message for any change: the counter marker is read from `blackbox series --group sqlHost` and compared with the owner's own count; after Deep is on (D-3), `sqlDmv.qhash` returns pairs, `topStatements` is non-empty after two cycles, and the hourly deadlock read returns `rows` or `none`, and the measured cost of the file read is written down. Nothing is ticked in `docs/BACKLOG.md` that these reads did not show.

## Non-goals

Query plans, victim and resource ids, query text (D-4 A), object names (D-1 A), Query Store, blocking chains, a deadlock graph picture, plan forcing, alerts, any write to SQL Server, any new collector.

## Traceability

| REQ | Goal item | Decision | Evidence |
|---|---|---|---|
| 001 | 4 | none | `docs/blackbox/BL-810-822-security-review-brief.md`; `docs/research/blackbox-sql-security-review.md` |
| 002, 003 | 3 | D-4, D-1, D-5 | `internal/bbsql/allowlist.go:317-355`; `CLAUDE.md` |
| 010-012, 045 | 1 | D-2 | `blackbox_sqlseries.go:389-455`; `blackbox_series.go:718-724`; `internal/mcp/blackbox.go:736` |
| 020-024 | 2 | D-5, D-6 | `blackbox_sqlseries.go:111-137`; `extras_qhash.go:106-157` |
| 030, 031 | 1, 2 | none | `internal/mcp/blackbox.go:357-376`, `internal/clicore/cmdtree/blackbox_reads.go:55-71` |
| 040-045 | 1, 2 | waits for prototype (`decisions.md`, Prototype approval) | `BlackboxCharts.svelte:370`, `blackboxHappened.ts:203` |
| 050 | 2 | none | `docs/blackbox/BL-810-822-footprint.md` budget pattern |
| 060 | 5 | D-3 | `docs/remote/SQL-SERVICE-RUNBOOK.md` |
