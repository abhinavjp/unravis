# BL-1002 plan

**Mode: detailed.** Deciding factor: the item looked UI-only in the backlog but is not. The series answer lacks 8 of 19 numbers and all flags (`internal/server/blackbox_series_iislog.go:53-83`), there is no reason data for left-out sites, the lane picker needs an importer change, the check picker has no row, and nothing was ever read from real IIS. Five paths cross backend, recorder, importer, web and process, with the shared files of BL-1003. A compact plan would hide those edges.

Brief rules applied: packets are small; no two packets in one wave share a write path; every packet has deterministic evals and a parity block; UI packets wait for prototype approval (BL-1011); builders follow `docs/prototypes/fidelity/PACKET-TEMPLATE.md` (hub job id per packet).

## Assumption about owner go
The brief names the W0 items that already have the owner's go (BL-1008, BL-1009, BL-1012, BL-1004). BL-1002 is not on that list. W0 here means "read side, docs and prototypes only, no new collector, no UI build": the BL-1001 order (8 Dec 2026 09:51 to 10:02 UTC) covers it, and the first thing to confirm with the owner if in doubt. P-04 changes the recorder (a few bytes, no new collector) and is the one W0 packet that needs his D-1 answer first.

## Packets

| ID | Name | Wave | Release | Risk | Depends on |
|---|---|---|---|---|---|
| P-01 | Series answer: all keys and flags | W0a | rc.84 | medium | none |
| P-02 | Demo recording carries IIS rows (also for BL-1003) | W0a | rc.84 | low | none |
| P-05 | Read-only look at UK-01 and scrubbed snapshot | W0a | rc.84 (record) | low | none (owner only if the group is missing there, D-3) |
| P-03 | Doors: site selector, help text, three-place key test | W0b | rc.84 | medium | P-01 (P-02 for the recording) |
| P-04 | Recorder writes why sites are left out | W0b | rc.84 if D-1 = A before the cut, else rc.85 | medium | P-01; D-1 = A |
| P-06 | Prototype (BL-1011) | W0b | none (gates rc.85) | low | P-01, P-05; D-3 |
| P-07 | Contract, plain names, card model | W1a | rc.85 | low | BL-1011 approval, P-01 |
| P-08 | Lane picker: importer and four lanes | W1a | rc.85 | medium | BL-1011 approval, P-02 |
| P-10 | Check picker row | W1a | rc.85 | medium | BL-1011 approval; D-2 = A |
| P-09 | Cards in Open charts | W1b | rc.85 | medium | P-07 |
| P-12 | Browser test | W1c | rc.85 | low | P-09, P-08, P-10, P-02 |
| P-11 | Live proof on UK-01, tick | W2 | rc.85 | medium | all above, owner's time |

W0a, W0b, W1a, W1b, W1c are ordered steps inside one wave label: a step starts when the previous step's dependencies are merged. No two packets in the same step share a write path (checked in the table below).

## Dependency edges (real ones only)

```
P-01 -> P-03, P-04, P-06, P-07
P-02 -> P-03 (recording), P-08, P-12
P-05 -> P-06 -> [owner approval BL-1011] -> P-07, P-08, P-10
P-07 -> P-09 -> P-12 -> P-11
P-08, P-10 -> P-12
[D-1 = A] -> P-04 ; [D-2 = A] -> P-10 ; [D-3] -> P-05, P-06
```

## No shared write path in a step

| Step | Packets | Paths (distinct) |
|---|---|---|
| W0a | P-01, P-02, P-05 | `internal/server/blackbox_series_iislog*.go` + `testdata/series-iislog-keys.json`; `internal/server/blackbox_demo*.go`; `docs/blackbox/LIVE-CHECK-IISLOG-2026-12.md` + `docs/prototypes/research/bl1002-*.json` |
| W0b | P-03, P-04, P-06 | `internal/mcp/*`, `internal/clicore/cmdtree/*`, codemode d.ts; `internal/blackbox/iislog.go`, `sample.go`, series iislog file + fixture (P-04 only), footprint doc; `web/prototype/*`, `docs/prototypes/*` |
| W1a | P-07, P-08, P-10 | `web/src/lib/blackboxSeries.ts`, `blackboxCompare.ts`, `blackboxIisLog.ts`, contracts; `internal/importer/bbsource/*`, `bbLanes.ts`, `bbLanesCopy.ts`; `internal/blackbox/items/*`, `blackboxChecks.ts` |
| W1b | P-09 | `web/src/components/BlackboxIisLogCards.svelte`, `BlackboxCharts.svelte` |
| W1c | P-12 | `tools/e2e/specs/bb-charts-iislog.spec.ts` |

Files shared with BL-1003 and who owns them first: `internal/server/blackbox_demo.go` (P-02, then BL-1003 only reads), `internal/mcp/blackbox.go` and `internal/clicore/cmdtree/blackbox_reads.go` (P-03 writes the `http` sentence too), `web/src/lib/blackboxSeries.ts` and `blackboxCompare.ts` (P-07, then BL-1003 W1b), `web/src/lib/tracing/bbLanes.ts` and `bbLanesCopy.ts` (P-08, then BL-1003 W1b), `web/src/components/BlackboxCharts.svelte` (P-09, then BL-1003 W1c), `docs/prototypes/registry.json` (P-07, then BL-1003 W1b), `docs/prototypes/research/blackbox-chart-groups.md` (P-06).

## Who must do what live

| Step | Who | Needs the owner's own typed message? |
|---|---|---|
| P-05 read of UK-01 recordings and one log count | Agent with the read-only remote tool, or the owner pastes one count | No (read only). Yes if the group is missing and a recorder update is needed (a remote write) |
| P-04 live check of the reason lines | Owner updates UK-01's recorder | Yes, his own typed message |
| P-11 | Owner looks at the card; agent records | No writes |

## Parity test plan (extra task 3)

One fixture, three readers, the CLI by construction:
1. Fixture `internal/server/testdata/series-iislog-keys.json` (P-01).
2. Server: `go test ./internal/server -run TestIISLogSeriesFullKeyList` (P-01) asserts `buildBBSeries` returns every fixture key.
3. MCP and CLI: `go test ./internal/mcp -run TestBBIISLogKeysThroughTheTool` (P-03) runs the real server handler, calls `blackbox_get_series` with `["iisLog.W3SVC1"]` and `["iisLog"]`, asserts every key (flags included) and the 40-line cut. The CLI is `unravis blackbox series` (`internal/clicore/cmdtree/blackbox_reads.go:53`), op `blackbox.series`, which runs the same tool (`internal/clisrv/handler_test.go:99`); `TestBlackboxSeriesCLIRunsTheTool` (P-03) pins that mapping.
4. Code mode: the declaration `blackbox_get_series` in `internal/codemode/bindings/testdata/unravis.d.ts:3615`, kept current by the capabilities and codemode tests (P-03 Eval 4).
5. Screen: `web/tests/bl1002.iislog.model.test.cjs` (P-07) asserts the keys the cards draw equal the fixture.

## Release targets

rc.84: P-01, P-02, P-03, P-05, and P-04 if D-1 = A is answered first. rc.85: every UI packet, P-08, P-10, P-12, P-11. If the owner approves the prototype before the rc.84 cut and the W1 steps merge in time, the build can ride rc.84 (the owner's aim is "next or next-to-next"); the plan does not count on it.

## Risks

| Risk | Effect | Mitigation |
|---|---|---|
| No real IIS data exists; UK-01's recorder may not have the group, or its logs may not be daily W3C | Prototype and live proof blocked; the owner must update the recorder (remote write) | P-05 first, D-3 asks only if needed |
| Answer size: 32 sites x 19 keys x 600 points is about 17.5 MB, over the 16 MiB limit | A 413 on the charts for a busy IIS host | REQ-005, P-01 worst-case test and priority cut |
| MCP 40-line cap hides exact 5xx lines on multi-site hosts | The doors silently lack numbers the card shows | REQ-007 selector (P-03), `truncated` stays true |
| Counts per reading mislead as "per second" or "per minute" | Wrong reading of load | D-4, window words (REQ-018) |
| `time-taken` includes client network time | A slow-client log looks like a slow server | help line (REQ-015) |
| QueueFull 503 is in HTTPERR, not the site log | 5xx under-counts what visitors saw | help line (REQ-016); HTTPERR is a separate requirement |
| P-04 changes the recorder (group no longer silent when all sites are left out) | A group that was silent now writes rows; old tests expect not-applicable | the packet keeps not-applicable for "no IIS here"; footprint test |
| `BlackboxCharts.svelte` and `lib/blackbox*.ts` fall under the existing `blackbox-status` fidelity gate (`docs/prototypes/registry.json`) | The old gate may need fresh verdicts | UNVERIFIED how `affectedScreens` reacts (read `tools/prototypes/gate/incremental.mjs` before P-09); run both gates |
| Hand-listed recorder rows in several web files (`blackboxStatusCapture.ts`, wizard) | A row appears in one screen and not another | P-10 Changes 3 greps and extends each |

## Live-proof steps

See P-05 and P-11. What cannot be proven here: any behaviour on real IIS (log layout, rates, rollover time, recorder account rights on the log folders). It is named in each packet.
