# Plan: BL-1004 SQL deadlocks, plan changes and top statements in the charts

Item: BL-1004 (requirements R1b, R1c). Related items: BL-810, BL-822 (built, no security review record), BL-816 (partly built), BL-791, BL-808 (live proof), BL-790. Target release: rc.84 for the backend, the three doors and the review record (W0); rc.85 for the screens and the live proof (W1, W2).

## Mode

`detailed`. Deciding factors: (1) the work touches one gated allowlist path (the recorder's SQL) only by reading it, but the review record is a release gate, so the security packet must be separate and finish first; (2) the shared series code, the MCP tool, the CLI and Code mode must change in lock-step and are proven by one golden file, which needs an explicit order; (3) the UI half cannot start until the owner approves the prototype (BL-1011); (4) the live proof uses a production server and needs owner-typed writes. A compact plan would hide these edges.

## What this item does and does not add

Reads only. No new collector, no new SQL statement and no new grant in W0 or W1: the recorder already records `bb:deadlocks` (hourly, Deep only, file timestamps) and `bb:qhash` (every 5 minutes, Deep only, top 51 pairs by cumulative CPU with per-interval deltas) and the counter `deadlocksPerSec` (every profile). The work is to carry that data through the shared series answer, the doors and the screen. Anything that needs a new statement (object names, query text, change-ordered candidates) is a decision (D-1, D-4, D-5) and is gated (P-03 is a design note, P-04 is gated).

## Packets

| Packet | Wave | Release | Risk | Model and effort | One line |
|---|---|---|---|---|---|
| P-00 security review record | W0.1 | rc.84 gate | high (review) | Opus, high; reviewer only, never the builder | Writes `docs/blackbox/BL-810-822-security-review-record.md` with a verdict |
| P-01 shared series fields | W0.1 | rc.84 | medium | Sonnet, medium | `sql.topStatements`, `deadlock` and `deadlock-seen` markers, states, golden file, footprint note |
| P-03 object-name design and footprint fix | W0.1 | rc.84 | low | Sonnet, low | Design note for D-1 and the fix of the UNVERIFIED sentence |
| P-02 doors and contracts | W0.2 | rc.84 | medium | Sonnet, medium | MCP, CLI, Code mode return the same fields; schemas, capabilities, goldens |
| P-05 web model and copy | W1.1 | rc.85 | medium | Sonnet, medium | TypeScript model, plain names, deadlock items in "What happened" |
| P-06 top statements panel | W1.2 | rc.85 | medium | Sonnet, medium, Impeccable and slop check | The Top statements view, states, e2e |
| P-07 deadlock markers on charts | W1.3 | rc.85 | medium | Sonnet, medium, Impeccable and slop check | Markers on the time axis and their words |
| P-08 live proof on UK-01 | W2 | rc.84 and rc.85 | medium | Sonnet for the reads; owner for writes | `LIVE-CHECK-BL-1004.md` |
| P-09 backlog and footprint numbers | W2 | rc.85 | low | Haiku or Sonnet, low | Ticks only what live read proved; real numbers |
| P-04 BL-816 candidate order (GATED) | W2-gated | rc.85 at the earliest | high | Sonnet builds; Opus reviews the addendum | Only if D-5 is B, P-00 does not fail, and P-08 shows a miss |

## Dependency edges (real ones only)

```
P-00 (review) ------------------------------> P-08 step 5 (turn Deep on)      [verdict not fail]
P-00 ---------------------------------------> P-04 (allowlist change)         [verdict not fail]
P-01 ---------------------------------------> P-02, P-05, P-08
P-02 ---------------------------------------> P-05 (Parity lines true), P-06, P-08
P-05 ---------------------------------------> P-06 ---------> P-07           [P-06 and P-07 both edit BlackboxCharts.svelte]
BL-1011 prototype approval -----------------> P-05, P-06, P-07
P-03 ---------------------------------------> P-09 (only the file-size sentence; either may fix it, the first one wins)
P-08 ---------------------------------------> P-09, P-04
D-3 A (owner measures before Deep) ---------> P-08 step 5
```

No other edges. P-00, P-01 and P-03 share no write path and run together. P-02 waits for P-01 because it reads the golden file and the new field names. P-05, P-06 and P-07 are serial because P-05 owns `web/src/lib/**` and P-06 and P-07 both touch `BlackboxCharts.svelte`.

## Waves

- W0.1 (start now, owner go already given): P-00, P-01, P-03. Write paths: P-00 `docs/blackbox/BL-810-822-security-review-record.md`; P-01 `internal/server/blackbox_sqldeadlocks.go`, `blackbox_sqltop.go`, `blackbox_sqlseries.go`, `blackbox_series.go`, `blackbox_bl1004_test.go`, golden, `docs/blackbox/BL-1004-footprint.md`; P-03 `docs/blackbox/BL-1004-object-name-design.md` and one sentence in `docs/blackbox/BL-810-822-footprint.md`. No overlap.
- W0.2: P-02 (after P-01 merged).
- W1 (waits for the owner's approval of the BL-1011 prototype, which holds the words, layout and states): P-05, then P-06, then P-07.
- W2: P-08 (needs rc.84 installed on the reading PC, P-00 verdict, D-3), then P-09. P-04 only if gated conditions are met.

Build-order note for the release: rc.84 ships P-00, P-01, P-02, P-03 (no screen change, so the owner sees nothing new in the app but the CLI and MCP answers carry the new fields; the existing charts still work because new fields are additive). rc.85 ships P-05 to P-07 and P-09.

## Prototype brief for BL-1011 (the owner approves this before W1)

One screen, two parts, in the Blackbox charts for a host and a time range. The brief for the prototype builder (standalone HTML with an embedded real-data snapshot from the golden answer or a real UK-01 read, never wired into the app):

1. Top statements: a ranked list for the range on screen. One sentence of purpose above it. Columns in plain words: Statement (short label), CPU time, Time waited for the result, Reads, Runs, Plans seen, a "New plan seen" mark. The sort is named once in the header. Click or Enter on a row opens a short explanation of what each number means ("?"). No query text and no object name in this release.
2. Deadlock markers on the time axis: exact (solid) and approximate (lighter), a legend, a hover and focus explanation, a count chip at 390 px.
3. States to show: loading, error, "No deadlock in this range, SQL Server was read", "Counted by SQL Server, exact times are not recorded on this setting", "Not recorded for this range, with the reason", "cut" (more statements than are kept), long names, 20 rows, keyboard order, 1440 and 390 wide, dark and light.
4. Words to settle (decision D-6): "A new plan was seen" and how to explain it without "fingerprint" or "plan handle".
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

- Agent, reads only: recorder and SQL status on BG-SRV-UK-01; the counter series; the series and events answers after Deep has run; the privacy check (no text in new fields, `qtext` absent); recorder CPU from the beat lines.
- Owner (SSMS, read-only on UK-01): the server's own deadlock count for the window (BL-791 side); the cost measurement of the deadlock and qhash statements (D-3 A); confirm one statement hash and its CPU.
- Owner's own typed message for any remote write: `blackbox.sqlprofileset -Name profile -FnArgs deep` (request and approve), and the rollback to `everything` if anything is heavy. The agent never plans, requests or approves a write on its own.
- BL-791 and BL-808 are ticked in P-09 only for the parts the live file shows (what was read on UK-01), nothing more.

## Risks

1. Clash with BL-1002 and BL-1003 on `web/src/components/BlackboxCharts.svelte`, `web/src/lib/blackboxSeries.ts`, `web/src/lib/blackboxHappened.ts` and `internal/server/blackbox_series.go`. Mitigation: new UI goes in new components (one import line and one mount in the shared file), `blackbox_series.go` gets small edits only, and the coordinator serialises packets that touch the same shared file. UNVERIFIED which of those packets is planned in the same release: check the other groomers' `plan.md` files.
2. Hourly deadlock file scan cost on Standard and Enterprise (event files up to 1 GB total by default there) against the 5 s limit; BL-812 is the planned fix. Mitigation: D-3 A (the owner measures first) and the stop rule in P-08 step 4.
3. Unsalted fingerprints: `query_hash` and `query_plan_hash` are shown as hex. Accepted by the existing design (`docs/blackbox/BL-810-822-footprint.md`); P-00 Q-questions re-check it.
4. Object names may be NULL for the service login (`OBJECT_NAME` without permission); this is why D-1 A shows hash and plan only. UNVERIFIED on UK-01.
5. Deadlock detail (who lost, which tables) is not recorded; the screen says so. Not a bug, an owner-visible limit.
6. Counter series key for `deadlocksPerSec` is UNVERIFIED in the live answer shape; P-01 and P-08 step 2 read it before the marker rule is trusted.
7. UK-01 records the `everything` profile, so Deep extras do not exist there until the owner types the change; without it only the counter-based marker can be proven live (P-08 steps 2 and 3).
8. The MCP tool today returns no `sql` object; P-02 adds it. A schema or golden mismatch fails the CI parity gate, so P-02 must update the goldens in the same commit.
9. Reuse of release numbers: rc.84 and rc.85 are targets; the coordinator decides final numbers.

## Factory gates

`goal-recorded` is recorded with evidence `.forge/bl-1004-sql-deadlocks-top-statements/context.md`; `spec-complete` with `spec.md`; `plan-complete` with `plan.md`. The `prototype` and `clarify` stages are skipped here with honest reasons (the prototype round is BL-1011 and runs later; the owner decisions are listed in `decisions.md`). No later gate is recorded.
