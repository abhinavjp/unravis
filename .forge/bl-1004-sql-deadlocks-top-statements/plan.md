# Plan: BL-1004 SQL deadlocks, plan changes and top statements in the charts

Item: BL-1004 (requirements R1b, R1c). Related items: BL-810, BL-822 (built, no security review record), BL-816 (partly built), BL-791, BL-808 (live proof), BL-790. Target release: rc.84 for the backend, the three doors and the review record (W0); rc.85 for the screens and the live proof (W1, W2). The package rules `docs/research/rc-agent-grooming/SHARED-RULES.md` (R1 to R8) override anything below that disagrees.

How to run the Evals: every Eval line runs in Git Bash from the repository root, except lines that start with `pwsh`. A Go test the packet creates is counted with `go test <pkg> -run '^(A|B)$' -count=1 -v 2>&1 | grep -c '^--- PASS: '` (a plain `-run` exits 0 even when no test matches). `$BASE` is the commit a packet branched from, written as `Base: <sha>` in its first commit message (R3).

## Mode

`detailed`. Deciding factors: (1) the work touches one gated allowlist path (the recorder's SQL) only by reading it, but the review record is a release gate, so the security packet must be separate and finish first; (2) the shared series code, the MCP tool, the CLI and Code mode must change in lock-step and are proven by one golden file, which needs an explicit order; (3) the UI half cannot start until the owner approves the prototype (BL-1011); (4) the live proof uses a production server and needs owner-typed writes. A compact plan would hide these edges.

## Assumption about owner go

The brief names the W0 items that already have the owner's go (BL-1008, BL-1009, BL-1012, and for BL-1004 only the security review record, P-00). P-01 to P-03 are read-side code and docs with no new collector and start on the BL-1001 order (8 Dec 2026 09:51 to 10:02 UTC), as the BL-1002 plan says; the owner is asked to confirm that (see the triage, "Open for the owner"). Nothing here turns Deep on or writes to a server: that is D-3 and the owner's own typed message.

## What this item does and does not add

Reads only. No new collector, no new SQL statement and no new grant in W0 or W1: the recorder already records `bb:deadlocks` (hourly, Deep only, file timestamps) and `bb:qhash` (every 5 minutes, Deep only, top 51 pairs by cumulative CPU with per-interval deltas) and the counter `deadlocksPerSec` (every profile). The work is to carry that data through the shared series answer, the doors and the screen. Anything that needs a new statement (object names, query text, change-ordered candidates) is a decision (D-1, D-4, D-5) and is gated (P-03 is a design note, P-04 is gated). Amended 2026-12-25: the owner answered D-5 with the split list (owner message cmsg_01DwkXosespyiK2P96Piv7XHVR4Cu1v4sHBBMNM1NSnRDp), so P-04 changes the order of the existing `bb:qhash` statement (no new statement, view, column, right or cadence).

## Builder notes for the owner decisions (kept out of decisions.md on purpose)

- D-1 B = a new allowlisted statement on `sys.dm_exec_procedure_stats` with `OBJECT_NAME(object_id, database_id)` and a new approved source in the lint (`lintApprovedFrom`, `internal/bbsql/allowlist.go`). D-1 C = extend `bb:qhash` through `dm_exec_sql_text(...).objectid` (the text function is banned except in `bb:qtext`; the APPLY runs per cached plan, as `internal/bbsql/extras_qtext.go` says) with a lint exemption. Microsoft says `OBJECT_NAME` "returns NULL ... if a caller does not have permission to view the object"; the Unravis SQL login has no object permission. UNVERIFIED on UK-01: a one-read check in P-08 can settle it.
- D-3: the write is `blackbox.sqlprofileset -Name profile -FnArgs deep` (request, then approve with the owner's own words). The measurement list is "Measure on a live instance before enabling" in `docs/blackbox/BL-810-822-footprint.md`.
- D-4 B needs a `qtext` decoder in `internal/blackbox/sqlsamples.go`; the earlier review of showing query text is still open (`FID-10` and `DEV-8` in `docs/prototypes/fidelity/`).
- D-5: this is the BL-816 limit, `internal/bbsql/extras_qhash.go:48`. B = `ORDER BY` on CPU per second of plan age using `creation_time`, one statement. C (a second read for recent statements) breaks BL-816's own budget of zero extra reads and is not offered to the owner. **Answered 2026-12-23 (owner message cmsg_01DwkXosespyiK2P96Piv7XHVR4Cu1v4sHBBMNM1NSnRDp):** neither A nor B but a split list in the same one statement: 25 places by total CPU, the rest by CPU per minute since cached, with a 5-minute floor; measured in the UK-01 read-only checks before use. The 5-minute floor is not in the line the owner approved: the owner approved the round 4 decision page line "split list (25 by total CPU, the rest by CPU per minute since cached)", and the page's details named the 5-minute floor. Fallback (a code change, not a runtime switch): If the UK-01 measurement shows a real cost, the statement is switched back to today's list (a one-line change and a new release candidate), without asking the owner again; Deep is not turned on with the split list until the measurement passes. Today's list is the 50 with the most total CPU, and the panel sentence is reworded with it (spec REQ-025, packet P-04).
- D-6 field name `planSeen`; Query Store needs `VIEW DATABASE PERFORMANCE STATE` (BL-794 area).
- Answers are recorded by Forge clarify in `decisions.md` (`Your answer`, `Status: answered`); the owner replies in chat as `BL-1004 D-n X`. Each decision ends with "If you do not answer: ...", which is what the build does in that case.

## Names (one name per thing in screen text)

| Thing | Screen name | Code or builder name |
|---|---|---|
| One query shape | Statement | `qHash` (the code behind a "?") |
| The panel | Top statements | `topStatements` |
| A different plan for a statement | New plan seen | `planSeen` |
| Columns | CPU time, Total time, Disk reads, Times run, Plans seen | `cpuUs`, `elapsedUs`, `reads`, `execs`, `plans` |
| SQL part of the Blackbox | The SQL reader (never "service") | the SQL collector |
| Marker kinds | Deadlock (exact), Deadlock (counted, time approximate) | `deadlock`, `deadlock-seen` |

## Packets

| Packet | Wave | Release | Risk | Model and effort | One line |
|---|---|---|---|---|---|
| P-00 security review record | W0 step 1 | rc.84 (gate) | high (review) | Opus, high; reviewer only, never the builder | Writes `docs/blackbox/BL-810-822-security-review-record.md` with a verdict |
| P-01 shared series fields | W0 step 1 | rc.84 | medium | Sonnet, medium | `sql.topStatements`, `deadlock` and `deadlock-seen` markers, states, golden file, footprint note |
| P-03 object-name design and footprint fix | W0 step 1 | rc.84 | low | Sonnet, low | Design note for D-1 and the fix of the UNVERIFIED sentence |
| P-02 doors and contracts | W0 step 2 | rc.84 | medium | Sonnet, medium | MCP, CLI, Code mode return the same fields; schemas, capabilities, goldens, contract fragment |
| P-05 web model and copy | W1 step 1 | rc.85 | medium | Sonnet, medium | TypeScript model, plain names, deadlock items in "What happened" |
| P-06 top statements panel | W1 step 2 | rc.85 | medium | Sonnet, medium, Impeccable and slop check | The Top statements view, states, e2e |
| P-07 deadlock markers on charts | W1 step 3 | rc.85 | medium | Sonnet, medium, Impeccable and slop check | Markers on the time axis and their words |
| P-08 live proof on UK-01 | W2 | rc.85 | medium | Sonnet for the reads; owner for writes | `LIVE-CHECK-BL-1004.md` |
| P-09 backlog and footprint numbers | W2 | rc.85 | low | Haiku or Sonnet, low | The item's tick PR (R8): ticks only what live read proved; real numbers |
| P-04 BL-816 candidate order: split list (D-5 answered) | W2 | rc.85 | high | Workstream 3 builds; an independent reviewer reads the addendum | D-5 answered (split list); P-00 does not fail; used on a server only after the P-08 step 4 measurement, with the fallback rule |

## Merge lanes (SHARED-RULES R1)

| Lane | This item's place |
|---|---|
| S series route | P-01 after BL-1003 P-03; BL-1008 P-01 after P-01. P-02 also edits `internal/clicore/schemas/blackbox.series.json` (a lane S file with no BL-1004 P-02 slot): it takes the slot after P-01 and merges before BL-1008 P-01 starts. |
| D doors | P-02 after BL-1002 P-03; BL-1005 P-02 after P-02. |
| U web screens (rc.85, after the prototype approval) | P-05, P-06, P-07 as one block, after the last BL-1003 lane-U packet; BL-1005 P-08 after P-07. |
| C, K | none |

## Dependency edges (real ones only)

```
P-00 (review) ------------------------------> P-08 step 5 (turn Deep on)      [verdict not fail]
P-00 ---------------------------------------> P-04 (allowlist change)         [verdict not fail]
P-01 ---------------------------------------> P-02, P-05, P-08
P-02 ---------------------------------------> P-05 (Parity lines true), P-06, P-08
P-05 ---------------------------------------> P-06 ---------> P-07           [P-06 and P-07 both edit BlackboxCharts.svelte]
prototype approval (decisions.md) ----------> P-05, P-06, P-07
P-03 ---------------------------------------> P-09 (P-03 owns the file-size sentence; P-09 only adds measured numbers)
P-08 ---------------------------------------> P-09; P-04 in use (measurement of the split statement, fallback rule)
D-3 A (owner measures before Deep) ---------> P-08 step 5
lane S: BL-1003 P-03 -> P-01 -> BL-1008 P-01     lane D: BL-1002 P-03 -> P-02 -> BL-1005 P-02
lane U: last BL-1003 U packet -> P-05 -> P-06 -> P-07 -> BL-1005 P-08
contract fragment: P-02 -> BL-1009 P-17 (P-17 folds BL-1004-P-02.md and merges after P-02)
```

No other edges. P-00, P-01 and P-03 share no write path and run together. P-02 waits for P-01 because it reads the golden file and the new field names. P-05, P-06 and P-07 are serial because P-05 owns `web/src/lib/**` and P-06 and P-07 both touch `BlackboxCharts.svelte`.

## Waves

- W0 step 1 (start on the BL-1001 order; owner go is explicit only for P-00): P-00, P-01, P-03. Write paths: P-00 `docs/blackbox/BL-810-822-security-review-record.md`; P-01 `internal/server/blackbox_sqldeadlocks.go`, `blackbox_sqltop.go`, `blackbox_sqlseries.go`, `blackbox_series.go`, `blackbox_bl1004_test.go`, golden, `docs/blackbox/BL-1004-footprint.md`; P-03 `docs/blackbox/BL-1004-object-name-design.md` and one sentence in `docs/blackbox/BL-810-822-footprint.md`. No overlap.
- W0 step 2: P-02 (after P-01 merged).
- W1 (waits for the owner's approval of the BL-1011 prototype, recorded in `decisions.md` under "Prototype approval"): step 1 P-05, step 2 P-06, step 3 P-07.
- W2: P-08 (needs rc.84 installed on the reading PC, P-00 verdict, D-3), then P-09. P-04 is built now (D-5 answered, split list); the P-08 step 4 measurement of the split statement decides whether it stays or falls back to today's list.

Build-order note for the release: rc.84 ships P-00, P-01, P-02, P-03 (no screen change, so the owner sees nothing new in the app but the CLI and MCP answers carry the new fields; the existing charts still work because new fields are additive). rc.85 ships P-05 to P-07, the P-08 live file and P-09. No `Group:` field is set on BL-1004 in `docs/BACKLOG.md`, so no partial-group line (R6, `tools/release/partial-groups.txt`) is planned; if the owner adds a group, the packet that makes rc.84 release-ready (P-02) adds the line.

Contract version (R2): P-02 writes `docs/mcp/contract-fragments/BL-1004-P-02.md` and never edits `ContractVersion` or `docs/mcp/CHANGELOG.md`; BL-1009 P-17 folds the fragment into the one rc.84 bump, so P-17 merges after P-02 (R1 lane D lists P-02 among the fragment writers; P-02 names P-17 as its successor).

## Prototype brief for BL-1011 (the owner approves this before W1)

One screen, two parts, in the Blackbox charts for a host and a time range (prototype id `bl-1004-sql-top`). The brief for the prototype builder (standalone HTML with an embedded real-data snapshot from the golden answer or a real UK-01 read, never wired into the app):

1. Top statements: a ranked list for the range on screen. One sentence of purpose above it. Columns in plain words: Statement (short label), CPU time, Total time, Disk reads, Times run, Plans seen, a "New plan seen" mark. The sort is named once in the header ("CPU time in this range"). Click or Enter on a row opens a short explanation of what each number means ("?"). No query text and no object name in this release.
2. Deadlock markers on the time axis: exact (solid) and approximate (lighter), a legend, a hover and focus explanation, a count chip at 390 px, and the sentence "Showing the newest 50 of N deadlocks" when the list is cut (REQ-045).
3. States to show: loading, error, "No deadlock in this range, SQL Server was read", "Counted by SQL Server, exact times are not recorded on this setting", "Not recorded for this range, with the reason", "cut" (more readings than are kept), long names, 20 rows, keyboard order, 1440 and 390 wide, dark and light.
4. Words to settle (decision D-6): "New plan seen" and how to explain it without "fingerprint" or "plan handle".
5. Real data: the snapshot must use the shape of the golden file (P-01). Until live UK-01 data is recorded on Deep, the snapshot uses a real recording from another host or the counter-only case, and says so on the prototype page.

## Parity test plan (new fields are in shared code)

The server builds the answer once in `bbSeriesAnswer` (P-01). A single golden file `internal/server/testdata/bl1004-series.golden.json` holds the expected answer for a fixed recorded fixture. Four tests read it:

1. `TestBL1004GoldenAnswer` (server): the answer equals the golden byte for byte. Shows the numbers are computed once, in one place.
2. `TestBL1004MCPSeriesKeepsServerNumbers` and `TestBL1004MCPEventsListsDeadlockMarkers` (P-02): the MCP tool returns the golden's `sql.topStatements` and markers unchanged.
3. `TestBL1004CLISeriesPrintsServerNumbers` and `TestBL1004CLIEventsPrintsDeadlockMarkers` (P-02): the CLI prints the same rank, hash and CPU text.
4. `web/tests/blackbox.sqltop.model.test.cjs` (P-05) and the e2e specs (P-06, P-07): the panel's first row hash and CPU text, and the marker count on screen, equal the golden's.

Code mode calls the same MCP tool, so `adapter-contracts.golden` and `unravis.d.ts` (P-02) are the proof there. Plan fingerprint and delta rank are computed server-side only; no door and no screen recomputes them.

## Live-proof steps and who does them

Full list in `packets/P-08-live-proof-uk01.md`. Short form:

- Agent, reads only: recorder and SQL status on BG-SRV-UK-01; the counter series; the series and events answers after Deep has run; the privacy check (no text in new fields, `qtext` absent); recorder CPU from the beat lines. These reads need a saved Blackbox named exactly `BG-SRV-UK-01`; check with `unravis blackbox status -o json` and, if there is none, use the id of the pulled copy or ask the owner to save it.
- Owner (SSMS, read-only on UK-01): the server's own deadlock count for the window (BL-791 side); the cost measurement of the deadlock and qhash statements (D-3 A); confirm one statement hash and its CPU.
- Owner's own typed message for any remote write: `blackbox.sqlprofileset -Name profile -FnArgs deep` (request and approve), and the rollback to `everything` if anything is heavy. The agent never plans, requests or approves a write on its own.
- BL-791 and BL-808 are ticked in P-09 only for the parts the live file shows (what was read on UK-01), nothing more.

## Risks

1. Clash with BL-1002, BL-1003, BL-1005, BL-1008 and BL-1009 on `web/src/components/BlackboxCharts.svelte`, `web/src/lib/blackboxSeries.ts`, `web/src/lib/blackboxHappened.ts` and `internal/server/blackbox_series.go`. Mitigation: SHARED-RULES R1 lanes (table above); new UI goes in new components (one import line and one mount in the shared file); `blackbox_series.go` gets small edits only.
2. Hourly deadlock file scan cost on Standard and Enterprise (event files up to 1 GB total by default there) against the 5 s limit; BL-812 is the planned fix. Mitigation: D-3 A (the owner measures first) and the stop rule in P-08 step 4.
3. Unsalted fingerprints: `query_hash` and `query_plan_hash` are shown as hex. Accepted by the existing design (`docs/blackbox/BL-810-822-footprint.md`); P-00 Q-questions re-check it.
4. Object names may be NULL for the service login (`OBJECT_NAME` without permission); this is why D-1 A shows hash and plan only. UNVERIFIED on UK-01.
5. Deadlock detail (who lost, which tables) is not recorded; the screen says so. Not a bug, an owner-visible limit.
6. Counter series key for `deadlocksPerSec` is UNVERIFIED in the live answer shape; P-01 and P-08 step 2 read it before the marker rule is trusted.
7. UK-01 records the `everything` profile, so Deep extras do not exist there until the owner types the change; without it only the counter-based marker can be proven live (P-08 steps 2 and 3).
8. The MCP tool today returns no `sql` object; P-02 adds it. A schema or golden mismatch fails the CI parity gate, so P-02 regenerates the goldens in the same commit.
9. Reuse of release numbers: rc.84 and rc.85 are targets; the coordinator decides final numbers.
10. The new component files match the `builtGlobs` of the registry screen `blackbox-status`, so the CI fidelity check asks for a clean re-attestation (a full gate run, about 50 minutes) or an owner-approved waiver on each UI PR (see P-06 Changes 7). The BL-1011 round decides whether the BL-1004 prototype joins that gate or gets its own slug.

## Factory gates

`goal-recorded` is recorded with evidence `.forge/bl-1004-sql-deadlocks-top-statements/context.md`; `spec-complete` with `spec.md`; `plan-complete` with `plan.md`. The `prototype` stage is `not-needed` in the state machine (`factory validate` rejects `pending` ahead of the current stage); the prototype round is BL-1011 and runs after this plan, and UI packets P-05 to P-07 wait for its approval in their Depends on. The `clarify` stage is skipped with an honest reason (the owner decisions are listed in `decisions.md`, with a Status line each; they are asked by the coordinator, not here). No later gate is recorded.

## Owner answer 2026-12-08 (F-02, decision D-7 A)

The owner accepted the plan-cache (`bb:qhash`) read in Deep mode only, with five guard rails, and reversed the 2026-11-13 BL-102 rejection for that read. Recorded in: `decisions.md` (D-7), `docs/blackbox/BL-810-822-security-review-record.md` ("Owner decision on F-02", F-02 now `accepted by owner`, open findings 11), `docs/research/blackbox-sql-security-review.md` and `docs/BACKLOG.md` BL-102. No packet changes shape. Packets that carry a note: P-00, P-01, P-04, P-08. Deep stays off everywhere until the live measurement, D-3 A and the owner's typed switch.

