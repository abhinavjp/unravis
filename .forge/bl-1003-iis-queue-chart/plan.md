# BL-1003 plan

**Mode: detailed.** Deciding factor: the item looks UI-only ("a chart group with the pool as the line name") but the labels, order and units live in the series answer that CLI, MCP and Code mode share, one unit is probably wrong (`maxQueueItemAge` as `ms`), the item text carries a wrong claim (the Integrated-mode note), nothing was read on a real host, and the web files are shared with BL-1002 in a fixed order. A compact plan would hide those edges.

Brief rules applied: small packets; no two packets in one wave step share a write path; deterministic evals; a Parity block per packet; UI packets wait for the approved prototype (BL-1011); builders follow `docs/prototypes/fidelity/PACKET-TEMPLATE.md` (the "hub job id" is the id the Runner Hub gives the build job; it goes in the fidelity ledger row).

Run every Eval in Git Bash from the repository root, except lines that start with `powershell`. Decisions are answered by the owner in chat (`BL-1003 D-1 A`); Forge clarify writes the answer and `Status` into `decisions.md`; a packet says what it builds while the status is `open`. Each decision there ends with "If you do not answer: ...", which is what the build does in that case. Every packet starts with an `Item folder:` line.

## Assumption about owner go
BL-1003 is not on the brief's list of items with a standing go (BL-1008, BL-1009, BL-1012, BL-1004). W0 here means read side, docs and prototype only; no new collector, no recorder change, no UI build. The BL-1001 order (8 Dec 2026 09:51 to 10:02 UTC) covers it; confirm with the owner if in doubt.

## Packets

| ID | Name | Wave | Release | Risk | Depends on |
|---|---|---|---|---|---|
| P-01 | Read-only look at the queue counters on UK-01 | W0 step 1 | rc.84 (record) | low | none |
| P-02 | Pool labels, order and key list in the series answer | W0 step 1 | rc.84 | medium | none in this item; lane S after BL-1002 P-04 |
| P-03 | Units of the queue lines, proven on UK-01 | W0 step 2 | rc.84 | medium | P-01, P-02; lane S |
| P-05 | Prototype (BL-1011) | W0 step 2 | none (gates rc.85) | low | P-01, P-02; BL-1002 P-06 (read) |
| P-04 | Three-place key test for the pool lines | W0 step 3 | rc.84 | low | P-02; BL-1002 P-03 |
| P-11 | rc.84 partial-group allowance line (SHARED-RULES R6) | W0 step 4 | rc.84 | low | P-04; no wait for BL-1002 P-13 (append-only file, R1b) |
| P-06 | Contract, plain names, pool card model | W1 step 2 | rc.85 | low | BL-1011 approval, P-02; lane U after BL-1002 P-07 |
| P-07 | Lane picker wording | W1 step 2 | rc.85 | low | BL-1011 approval, P-03; lane U after BL-1002 P-08 |
| P-08 | Cards in Open charts | W1 step 3 | rc.85 | medium | BL-1011 approval, P-06; lane U after BL-1002 P-09 |
| P-09 | Browser test | W1 step 4 | rc.85 | low | P-08, P-07; BL-1002 P-02, P-12 |
| P-10 | Live proof on UK-01, tick | W2 | rc.85 | medium | P-08, P-09, P-03, P-01; owner's time |

W0 step 1 to 4, W1 step 2 to 4 are ordered steps inside one wave: a step starts when its dependencies are merged. Order between items is the lane order of SHARED-RULES R1, not the step number (BL-1003's W1 steps start at 2 because BL-1002's step 1 packets own the same web files first). No two packets in the same step share a write path (table below). The packet count is 11.

## Dependency edges (real ones only)

```
P-01 -> P-03, P-05, P-10
P-02 -> P-03, P-04, P-05, P-06
P-03 -> P-07, P-10
P-04 -> P-11
P-05 -> [owner approval BL-1011, Approved: line] -> P-06, P-07, P-08
P-06 -> P-08 -> P-09 -> P-10
P-07 -> P-09
Cross-item: BL-1002 P-04 -> P-02 (lane S) ; BL-1002 P-03 -> P-04 ; (no edge for `partial-groups.txt`: append-only, R1b) ;
            BL-1002 P-07 -> P-06 ; BL-1002 P-08 -> P-07 ; BL-1002 P-09 -> P-08 ;
            BL-1002 P-02, P-12 -> P-09 ; BL-1002 P-06 research note -> P-05
[D-1 A, D-3 A] -> P-02 wording and P-05 ; [D-2 confirmed] -> P-02 wording ; [D-4 A] -> P-07
```

## Lane places (SHARED-RULES R1)

| Lane | This item's packets, in lane order | Comes after | Next in the lane |
|---|---|---|---|
| S series route | P-02, then P-03 (both `internal/server/blackbox_series.go`) | BL-1002 P-01, BL-1002 P-04 (or P-03) | BL-1004 P-01, then later items |
| D doors | none (the one `http` sentence is written by BL-1002 P-03; P-04 only tests it) | BL-1002 P-03 | BL-1004 P-02 (after BL-1002 P-03) |
| U web screens | P-06 (`blackboxSeries.ts`; its `registry.json` entry is an append, R1b), P-07 (`bbLanes.ts`, `bbLanesCopy.ts`), P-08 (`BlackboxCharts.svelte`) | BL-1002 P-07, P-08, P-09 | BL-1004 P-05 and P-06 |
| C coverage, K matrix | none | none | none |

## No shared write path in a step

| Step | Packets | Paths (distinct) |
|---|---|---|
| W0 step 1 | P-01, P-02 | `docs/blackbox/LIVE-CHECK-IISQUEUE-2026-12.md`, `docs/prototypes/research/bl1003-*.json`; `internal/server/blackbox_series.go`, `blackbox_series_http_test.go`, `testdata/series-http-keys.json`, `docs/BACKLOG.md` (BL-1003 line), `docs/mcp/contract-fragments/BL-1003-P-02.md` |
| W0 step 2 | P-03, P-05 | `blackbox_series.go` (units only), `blackbox_series_http_units_test.go`, `blackbox_series_test.go`, the fixture (units added; P-02 is merged by then), `docs/mcp/contract-fragments/BL-1003-P-03.md`; `web/prototype/blackbox-charts-iisqueue-*`, `docs/prototypes/reviews/blackbox-charts-iisqueue-*` |
| W0 step 3 | P-04 | `internal/mcp/blackbox_http_parity_test.go` |
| W0 step 4 | P-11 | `tools/release/partial-groups.txt` |
| W1 step 2 | P-06, P-07 | `web/src/lib/blackboxSeries.ts`, `blackboxCompare.ts`, `blackboxHttpPools.ts`, contract and registry; `web/src/lib/tracing/bbLanes.ts`, `copy/bbLanesCopy.ts` |
| W1 step 3 | P-08 | `web/src/components/BlackboxHttpPoolCards.svelte`, `BlackboxCharts.svelte` |
| W1 step 4 | P-09 | `tools/e2e/specs/bb-charts-httpqueue.spec.ts` |

Cross-item order for shared files, first owner then BL-1003: `internal/server/blackbox_demo.go` (BL-1002 P-02; BL-1003 only reads), `internal/mcp/blackbox.go` and `internal/clicore/cmdtree/blackbox_reads.go` (BL-1002 P-03 writes the `http` sentence), `web/src/lib/blackboxSeries.ts`, `blackboxCompare.ts` (BL-1002 P-07); `docs/prototypes/registry.json` is append-only (R1b), so P-06 adds its entry without waiting for BL-1002's, `bbLanes.ts`, `bbLanesCopy.ts` (BL-1002 P-08), `BlackboxCharts.svelte` (BL-1002 P-09), `internal/server/blackbox_series*.go` (BL-1002 P-01 and P-04 first), `tools/release/partial-groups.txt` (append-only, R1b: BL-1002 P-13 and P-11 each add one line; nobody waits). P-01's snapshot file in `docs/prototypes/research/` uses the `bl1003-` prefix, so it never meets BL-1002's.

## Names

| On screen | Means | Builders only |
|---|---|---|
| Waiting requests per pool | the card of per-pool queue lines (title also used for the chart group's first card) | group `http`, keys `http.<pool>.<counter>` |
| Waiting inside ASP.NET and held by limits | the card of the three machine-wide lines | `http.applicationQueueRequests`, `blockedAsyncIORequests`, `blockedAsyncIORequestsPerSec` |
| Web requests queued | the lane in the Investigation timeline (the busiest pool, D-4 A) | lane `hq` |
| Requests turned away | requests the queue refused | `rejectedRequests` |
| Are web requests waiting? | the quick question (becomes per pool, REQ-015) | `blackboxCompare.ts` |
| HTTP.sys request queues | not on screen after this item; builders' name of the counter set `HTTP Service Request Queues` | HTTP.sys |

## Contract fragments (SHARED-RULES R2)

P-02 and P-03 (only if a unit changes) write `docs/mcp/contract-fragments/BL-1003-P-nn.md`. This item never edits `contract.go` or `docs/mcp/CHANGELOG.md`; BL-1009 P-17 owns the contract number and folds the fragments in, so P-17 merges after P-02 and P-03 (each names P-17 as its successor; they are lane S packets, so R1's fixed list for P-17 does not name them yet and the coordinator adds them). Both changes are additive (clearer labels and order, key names unchanged), so no bump is needed on this item's account (`docs/mcp/CHANGELOG.md` rule: a clearer description needs no bump).

## Live steps need a saved Blackbox named BG-SRV-UK-01

`--host BG-SRV-UK-01` matches only a saved Blackbox whose name equals it (ignoring case, `internal/mcp/blackbox_host.go:87`). Before P-01 and P-10: `unravis blackbox status -o json` must list it. If it does not, use `--id <id>` of the pulled copy (BL-1010 saves pulled copies under other names), or stop and ask the owner to save it.

## Who must do what live

| Step | Who | Owner's own typed message? |
|---|---|---|
| P-01 series read of UK-01 | Agent, read-only | No |
| P-01 counter read (`typeperf`) | The owner runs one line in his own session, or pastes Perfmon values (the remote read grammar bans quotes, `docs/ops/REMOTE-SALT.md:122-126`) | No write; his own action |
| Recorder update on UK-01 if the `http` group is missing | Owner | Yes, a remote write |
| P-10 | Owner reads Perfmon and looks at the card; agent records | No |

## Parity test plan (extra task 3)

One fixture, three readers, the CLI by construction:
1. Fixture `internal/server/testdata/series-http-keys.json` (P-02; units added in P-03).
2. Server: `go test ./internal/server -run TestHTTPPoolSeries` (P-02: `TestHTTPPoolSeriesLabels`, `TestHTTPPoolSeriesOrder`, `TestHTTPPoolSeriesOddNames`, `TestPoolLabelsAreUnique`).
3. MCP and CLI: `go test ./internal/mcp -run TestBBHTTPPoolLinesThroughTheTool` (P-04) runs the real handler, calls `blackbox_get_series` with `["http"]`, asserts keys, labels, units and the 40-line cut. The CLI is `unravis blackbox series` (op `blackbox.series`, same tool), pinned by BL-1002 P-03 `TestBlackboxSeriesCLIRunsTheTool`.
4. Code mode: the declaration `blackbox_get_series` (`internal/codemode/bindings/testdata/unravis.d.ts:3615`), kept current by BL-1002 P-03's regenerated files.
5. Screen: `web/tests/bl1003.httppools.model.test.cjs` (P-06).

## Release targets

rc.84: P-01, P-02, P-03, P-04, P-11 (backend, records and the partial-group line), P-05 (prototype, no release). rc.85: P-06 to P-10. If the owner approves the prototype before the rc.84 cut and BL-1002's web packets merge in time, the build can ride rc.84; the plan does not count on it. The feature group spans both releases, so P-11 adds the partial-group allowance line (SHARED-RULES R6).

## Risks

| Risk | Effect | Mitigation |
|---|---|---|
| `MaxQueueItemAge` is in seconds but labelled `ms` | Every age chart wrong by 1000 | P-01 reads it live, P-03 fixes the unit and pins it; the label says the unit in words |
| `RejectedRequests` or `ArrivalRate` is a running total, not a rate | A rate-looking chart that only climbs | P-01 two readings 15 s apart; P-03 labels it for what it is; a recorder fix would be a new item |
| Empty-queue age comes back as a huge negative or zero | A false zero or a spike on a healthy pool | P-01 records it; P-03 step 3 drops it in the series builder if live data shows it; D-3 A caption |
| The remote tool cannot run `typeperf` (quote ban) | Counter names and units unproven | Owner runs one line; P-01 records `UNVERIFIED, owner did not run` for what stays unproven |
| Reordering `http` lines changes which lines the doors keep | An old MCP caller sees a different first 40 | Totals stay first; key names unchanged; test pins the order |
| The item text ties the Integrated note to pools | Wrong help on the screen | D-2 confirmed; P-02 corrects the backlog line |
| Web files shared with BL-1002 | Merge conflicts if both start at once | Lane U order in the table above; each BL-1003 web packet lists the BL-1002 packet it waits for |
| Recorder on UK-01 may lack the `http` group or IIS | No live numbers | P-01 first; a recorder update needs the owner's own message |
