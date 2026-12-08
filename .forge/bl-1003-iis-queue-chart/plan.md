# BL-1003 plan

**Mode: detailed.** Deciding factor: the item looks UI-only ("a chart group with the pool as the line name") but the labels, order and units live in the series answer that CLI, MCP and Code mode share, one unit is probably wrong (`maxQueueItemAge` as `ms`), the item text carries a wrong claim (the Integrated-mode note), nothing was read on a real host, and the web files are shared with BL-1002 in a fixed order. A compact plan would hide those edges.

Brief rules applied: small packets; no two packets in one wave step share a write path; deterministic evals; a Parity block per packet; UI packets wait for the approved prototype (BL-1011); builders follow `docs/prototypes/fidelity/PACKET-TEMPLATE.md` (hub job id per packet).

## Assumption about owner go
BL-1003 is not on the brief's list of items with a standing go (BL-1008, BL-1009, BL-1012, BL-1004). W0 here means read side, docs and prototype only; no new collector, no recorder change, no UI build. The BL-1001 order (8 Dec 2026 09:51 to 10:02 UTC) covers it; confirm with the owner if in doubt.

## Packets

| ID | Name | Wave | Release | Risk | Depends on |
|---|---|---|---|---|---|
| P-01 | Read-only look at the queue counters on UK-01 | W0a | rc.84 (record) | low | none |
| P-02 | Pool labels, order and key list in the series answer | W0a | rc.84 | medium | none |
| P-03 | Units of the queue lines, proven on UK-01 | W0b | rc.84 | medium | P-01, P-02 |
| P-04 | Three-place key test for the pool lines | W0c | rc.84 | low | P-02; BL-1002 P-03 |
| P-05 | Prototype (BL-1011) | W0b | none (gates rc.85) | low | P-01, P-02 |
| P-06 | Contract, plain names, pool card model | W1b | rc.85 | low | BL-1011 approval, P-02; BL-1002 P-07 |
| P-07 | Lane picker wording | W1b | rc.85 | low | BL-1011 approval, P-03; BL-1002 P-08 |
| P-08 | Cards in Open charts | W1c | rc.85 | medium | P-06; BL-1002 P-09 |
| P-09 | Browser test | W1d | rc.85 | low | P-08, P-07; BL-1002 P-02 |
| P-10 | Live proof on UK-01, tick | W2 | rc.85 | medium | P-08, P-09, P-03; owner's time |

W0a, W0b, W0c, W1b, W1c, W1d are ordered steps inside one wave label: a step starts when its dependencies are merged. W1a is BL-1002's step; BL-1003's web steps start after the BL-1002 packet that owns the same file.

## Dependency edges (real ones only)

```
P-01 -> P-03, P-05, P-10
P-02 -> P-03, P-04, P-05, P-06
P-03 -> P-07, P-10
P-05 -> [owner approval BL-1011] -> P-06, P-07
P-06 -> P-08 -> P-09 -> P-10
P-07 -> P-09
Cross-item: BL-1002 P-03 -> P-04 ; BL-1002 P-07 -> P-06 ; BL-1002 P-08 -> P-07 ;
            BL-1002 P-09 -> P-08 ; BL-1002 P-02 -> P-09 ; BL-1002 P-06 research note -> P-05
[D-1 A, D-2 A, D-3 A] -> P-02 wording and P-05 ; [D-4 A] -> P-07
```

## No shared write path in a step

| Step | Packets | Paths (distinct) |
|---|---|---|
| W0a | P-01, P-02 | `docs/blackbox/LIVE-CHECK-IISQUEUE-2026-12.md`, `docs/prototypes/research/bl1003-*.json`; `internal/server/blackbox_series.go`, `blackbox_series_http_test.go`, `testdata/series-http-keys.json` |
| W0b | P-03, P-05 | `blackbox_series.go` (units only), `blackbox_series_http_units_test.go`, `blackbox_series_test.go`, the fixture (units added; P-02 is merged by then); `web/prototype/blackbox-charts-iisqueue-*`, `docs/prototypes/reviews/blackbox-charts-iisqueue-*` |
| W0c | P-04 | `internal/mcp/blackbox_http_parity_test.go` |
| W1b | P-06, P-07 | `web/src/lib/blackboxSeries.ts`, `blackboxCompare.ts`, `blackboxHttpPools.ts`, contract and registry; `web/src/lib/tracing/bbLanes.ts`, `copy/bbLanesCopy.ts` |
| W1c | P-08 | `web/src/components/BlackboxHttpPoolCards.svelte`, `BlackboxCharts.svelte` |
| W1d | P-09 | `tools/e2e/specs/bb-charts-httpqueue.spec.ts` |

Cross-item order for shared files, first owner then BL-1003: `internal/server/blackbox_demo.go` (BL-1002 P-02; BL-1003 only reads), `internal/mcp/blackbox.go` and `internal/clicore/cmdtree/blackbox_reads.go` (BL-1002 P-03 writes the `http` sentence), `web/src/lib/blackboxSeries.ts`, `blackboxCompare.ts`, `docs/prototypes/registry.json` (BL-1002 P-07), `bbLanes.ts`, `bbLanesCopy.ts` (BL-1002 P-08), `BlackboxCharts.svelte` (BL-1002 P-09). P-01's snapshot file in `docs/prototypes/research/` uses the `bl1003-` prefix, so it never meets BL-1002's.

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
2. Server: `go test ./internal/server -run TestHTTPPoolSeries` (P-02).
3. MCP and CLI: `go test ./internal/mcp -run TestBBHTTPPoolLinesThroughTheTool` (P-04) runs the real handler, calls `blackbox_get_series` with `["http"]`, asserts keys, labels, units and the 40-line cut. The CLI is `unravis blackbox series` (op `blackbox.series`, same tool), pinned by BL-1002 P-03 `TestBlackboxSeriesCLIRunsTheTool`.
4. Code mode: the declaration `blackbox_get_series` (`internal/codemode/bindings/testdata/unravis.d.ts:3615`), kept current by BL-1002 P-03's eval.
5. Screen: `web/tests/bl1003.httppools.model.test.cjs` (P-06).

## Release targets

rc.84: P-01, P-02, P-03, P-04 (backend and records), P-05 (prototype, no release). rc.85: P-06 to P-10. If the owner approves the prototype before the rc.84 cut and BL-1002's web packets merge in time, the build can ride rc.84; the plan does not count on it.

## Risks

| Risk | Effect | Mitigation |
|---|---|---|
| `MaxQueueItemAge` is in seconds but labelled `ms` | Every age chart wrong by 1000 | P-01 reads it live, P-03 fixes the unit and pins it; the label says the unit in words |
| `RejectedRequests` or `ArrivalRate` is a running total, not a rate | A rate-looking chart that only climbs | P-01 two readings 15 s apart; P-03 labels it for what it is; a recorder fix would be a new item |
| Empty-queue age comes back as a huge negative or zero | A false zero or a spike on a healthy pool | P-01 records it; P-03 step 3 drops it in the series builder if live data shows it; D-3 A caption |
| The remote tool cannot run `typeperf` (quote ban) | Counter names and units unproven | Owner runs one line; P-01 states what stays UNVERIFIED if he does not |
| Reordering `http` lines changes which lines the doors keep | An old MCP caller sees a different first 40 | Totals stay first; key names unchanged; test pins the order |
| The item text ties the Integrated note to pools | Wrong help on the screen | D-2 A; P-10 corrects the backlog line |
| Web files shared with BL-1002 | Merge conflicts if both start at once | Fixed order in the table above; each BL-1003 web packet lists the BL-1002 packet it waits for |
| Recorder on UK-01 may lack the `http` group or IIS | No live numbers | P-01 first; a recorder update needs the owner's own message |
