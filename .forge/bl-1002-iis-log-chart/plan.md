# BL-1002 plan

**Mode: detailed.** Deciding factor: the item looked UI-only in the backlog but is not. The series answer lacks 8 of 19 numbers and all flags (`internal/server/blackbox_series_iislog.go:53-83`), there is no reason data for left-out sites, the lane picker needs an importer change, the check picker has no row, and nothing was ever read from real IIS. Five paths cross backend, recorder, importer, web and process, with the shared files of BL-1003. A compact plan would hide those edges.

Brief rules applied: packets are small; no two packets in one wave share a write path; every packet has deterministic evals and a parity block; UI packets wait for prototype approval (BL-1011); builders follow `docs/prototypes/fidelity/PACKET-TEMPLATE.md` (the "hub job id" is the id the Runner Hub gives the build job; it goes in the fidelity ledger row).

## Assumption about owner go
The brief names the W0 items that already have the owner's go (BL-1008, BL-1009, BL-1012, BL-1004). BL-1002 is not on that list. W0 here means "read side, docs and prototypes only, no new collector, no UI build": the BL-1001 order (8 Dec 2026 09:51 to 10:02 UTC) covers it, and the first thing to confirm with the owner if in doubt. P-14 changes the recorder (a few bytes, no new collector) and is the one W0 packet that needs his D-1 answer first; if D-1 is still open when it starts, it builds the recommendation (A) and says so in the PR.

Run every Eval in Git Bash from the repository root, except lines that start with `powershell`. Decisions are answered by the owner in chat (`BL-1002 D-1 A`); Forge clarify writes the answer and `Status` into `decisions.md`; a packet says what it builds while the status is `open`. Each decision there ends with "If you do not answer: ...", which is what the build does in that case.

## Packets

| ID | Name | Wave | Release | Risk | Depends on |
|---|---|---|---|---|---|
| P-01 | Series answer: all keys and flags | W0 step 1 | rc.84 | medium | none; lane S (place 1 in the R1 order) |
| P-02 | Demo recording carries IIS rows (also for BL-1003) | W0 step 1 | rc.84 | low | none |
| P-05 | Read-only look at UK-01 and scrubbed snapshot | W0 step 1 | rc.84 (record) | low | none (owner only if the group is missing there, D-3) |
| P-14 | Recorder writes why sites are left out | W0 step 1 | rc.84 | medium | D-1 = A (build A while D-1 is open) |
| P-03 | Doors: site selector, help text, three-place key test | W0 step 2 | rc.84 | medium | P-01 (P-02 for the recording); lane D (place 1 in the R1 order), lane S after P-01 |
| P-06 | Prototype (BL-1011) | W0 step 2 | none (gates rc.85) | low | P-01, P-05; D-3 |
| P-04 | Series and doors carry the left-out numbers | W0 step 3 | rc.84 | medium | P-01, P-03, P-14; lane S |
| P-13 | rc.84 partial-group allowance line (SHARED-RULES R6) | W0 step 4 | rc.84 | low | P-04 (P-03 if P-04 is dropped); no wait for other items' lines (R1b) |
| P-07 | Contract, plain names, card model | W1 step 1 | rc.85 | low | BL-1011 approval, P-01; lane U |
| P-08 | Lane picker: importer and four lanes | W1 step 1 | rc.85 | medium | BL-1011 approval, P-02; lane U |
| P-10 | Check picker row | W1 step 1 | rc.85 | medium | BL-1011 approval; D-2 = A |
| P-09 | Cards in Open charts | W1 step 2 | rc.85 | medium | P-07; lane U |
| P-12 | Browser test | W1 step 3 | rc.85 | low | P-09, P-08, P-10, P-02 |
| P-11 | Live proof on UK-01, tick | W2 | rc.85 | medium | all above, owner's time |

W0 step 1 to 4 and W1 step 1 to 3 are ordered steps inside one wave: a step starts when the previous step's dependencies are merged. Order between items is the lane order of SHARED-RULES R1, not the step number. No two packets in the same step share a write path (checked in the table below). If D-1 is answered B, P-14 and P-04 are dropped and P-13 follows P-03. The packet count is 14.

## Dependency edges (real ones only)

```
P-01 -> P-03, P-04, P-06, P-07
P-03 -> P-04
P-14 -> P-04
P-04 -> P-13   (P-03 -> P-13 if P-04 is dropped)
P-02 -> P-03 (recording), P-08, P-12
P-05 -> P-06 -> [owner approval BL-1011] -> P-07, P-08, P-10
P-07 -> P-09 -> P-12 -> P-11
P-08, P-10 -> P-12
[D-1 = A] -> P-14, P-04 ; [D-2 = A] -> P-10 ; [D-3] -> P-05, P-06 ; [D-5 = A] -> P-07, P-09
Cross-item: none for `partial-groups.txt` (append-only, SHARED-RULES R1b: BL-1003 P-11 and this item's P-13 each add one line, rebase on develop and keep both). Fragment writers P-01, P-03, P-04 -> BL-1009 P-17 (it folds their fragments and merges after them).
```

## Lane places (SHARED-RULES R1)

| Lane | This item's packets, in lane order | Next in the lane |
|---|---|---|
| S series route | P-01 (place 1), P-03 (only its edit of `internal/clicore/schemas/blackbox.series.json`), P-04 | BL-1003 P-02, then BL-1003 P-03, BL-1004 P-01, ... |
| D doors | P-03 (place 1) | BL-1004 P-02 |
| U web screens | P-07 (`blackboxSeries.ts`; its `registry.json` entry is an append, R1b), P-08 (`bbLanes.ts`, `bbLanesCopy.ts`), P-09 (`BlackboxCharts.svelte`); P-10 only if a lane U file must change (its Changes 3) | BL-1003 P-06, P-07, P-08, then BL-1004 and later |
| C coverage, K matrix | none | none |

SHARED-RULES R1b settles it: BL-1002 does not edit `internal/blackbox/sample.go` (that file belongs to BL-1008 P-01). `IISLogGroup` is in `internal/blackbox/iislog.go:83` (grep `type IISLogGroup`), and P-14 is the recorder packet that edits that file.

## No shared write path in a step

| Step | Packets | Paths (distinct) |
|---|---|---|
| W0 step 1 | P-01, P-02, P-05, P-14 | `internal/server/blackbox_series_iislog*.go` + `testdata/series-iislog-keys.json` + `docs/mcp/contract-fragments/BL-1002-P-01.md`; `internal/server/blackbox_demo*.go`; `docs/blackbox/LIVE-CHECK-IISLOG-2026-12.md` + `docs/prototypes/research/bl1002-*.json`; `internal/blackbox/iislog*.go` + footprint doc |
| W0 step 2 | P-03, P-06 | `internal/mcp/blackbox.go` + new mcp test, `internal/clicore/cmdtree/blackbox_reads.go` + new test, `internal/clicore/schemas/blackbox.series.json`, fragment, generated files (d.ts, `capdata/*`, `docs/llms.txt`, goldens); `web/prototype/*`, `docs/prototypes/*` |
| W0 step 3 | P-04 | series iislog file, fixture (group keys), two new test files, fragment |
| W0 step 4 | P-13 | `tools/release/partial-groups.txt` |
| W1 step 1 | P-07, P-08, P-10 | `web/src/lib/blackboxSeries.ts`, `blackboxCompare.ts`, `blackboxIisLog.ts`, contracts, registry; `internal/importer/bbsource/*`, `bbLanes.ts`, `bbLanesCopy.ts`; `internal/blackbox/items/*`, `blackboxChecks.ts` |
| W1 step 2 | P-09 | `web/src/components/BlackboxIisLogCards.svelte`, `BlackboxCharts.svelte` |
| W1 step 3 | P-12 | `tools/e2e/specs/bb-charts-iislog.spec.ts` |

Files shared with BL-1003 and who owns them first: `internal/server/blackbox_demo.go` (P-02, then BL-1003 only reads), `internal/mcp/blackbox.go` and `internal/clicore/cmdtree/blackbox_reads.go` (P-03 writes the `http` sentence too), `web/src/lib/blackboxSeries.ts` and `blackboxCompare.ts` (P-07, then BL-1003 P-06; BL-1003 waits for P-07 because of these two files, not because of `registry.json`), `web/src/lib/tracing/bbLanes.ts` and `bbLanesCopy.ts` (P-08, then BL-1003 P-07), `web/src/components/BlackboxCharts.svelte` (P-09, then BL-1003 P-08), `docs/prototypes/registry.json` (append-only, R1b: each adds its own entry), `docs/prototypes/research/blackbox-chart-groups.md` (P-06), `tools/release/partial-groups.txt` (append-only, R1b: P-13 and BL-1003 P-11 each add one line), `internal/server/blackbox_series*.go` (lane S: P-01, P-04, then BL-1003 P-02 and P-03).

## Names

| On screen | Means | Builders only |
|---|---|---|
| IIS request logs | the numbers read from IIS's request log files, one card per website | group `iisLog`, folder `W3SVC<id>` |
| Site name (or "Site 12" when the configuration gives none) | the website | `W3SVC12` |
| Counted in each reading | the number of requests the recorder counted since its last reading (about 15 seconds) | `coverSec` |
| Server errors (HTTP 5xx) | requests that got a server-error answer | `status5xx` |
| Slowest 1 in 100 requests | the time taken was at most this long for 99 of 100 requests | `p99Ms`, "percentile" never on screen |

## Contract fragments (SHARED-RULES R2)

P-01, P-03 and P-04 each write `docs/mcp/contract-fragments/BL-1002-P-nn.md`. This item never edits `contract.go` or `docs/mcp/CHANGELOG.md`; BL-1009 P-17 owns the contract number and folds the fragments in, so P-17 merges after P-01, P-03 and P-04 (each of those three packets names P-17 as its successor; R1 lane D lists only P-03, so the coordinator adds P-01 and P-04 to P-17's fixed list). All three changes are additive (new lines, a selector, clearer text).

## Live steps need a saved Blackbox named BG-SRV-UK-01

`--host BG-SRV-UK-01` matches only a saved Blackbox whose name equals it (ignoring case, `internal/mcp/blackbox_host.go:87`). Before P-05 and P-11: `unravis blackbox status -o json` must list it. If it does not, use `--id <id>` of the pulled copy (BL-1010 saves pulled copies under other names), or stop and ask the owner to save it.

## Who must do what live

| Step | Who | Needs the owner's own typed message? |
|---|---|---|
| P-05 read of UK-01 recordings and one log count | Agent with the read-only remote tool, or the owner pastes one count | No (read only). Yes if the group is missing and a recorder update is needed (a remote write) |
| P-14 live check of the reason lines | Owner updates UK-01's recorder | Yes, his own typed message |
| P-11 | Owner looks at the card; agent records | No writes |

## Parity test plan (extra task 3)

One fixture, three readers, the CLI by construction:
1. Fixture `internal/server/testdata/series-iislog-keys.json` (P-01).
2. Server: `go test ./internal/server -run TestIISLogSeriesFullKeyList` (P-01) asserts `buildBBSeries` returns every fixture key.
3. MCP and CLI: `go test ./internal/mcp -run TestBBIISLogKeysThroughTheTool` (P-03) runs the real server handler, calls `blackbox_get_series` with `["iisLog.W3SVC1"]` and `["iisLog"]`, asserts every key (flags included, group keys included) and the 40-line cut; `TestBBIISLogSelectorSchema` and `TestBBIISLogUnknownSiteRefused` (P-03) pin the schema and the refusals; `TestBBIISLogLeftOutThroughTheTool` (P-04) covers the left-out lines. The CLI is `unravis blackbox series` (`internal/clicore/cmdtree/blackbox_reads.go:53`), op `blackbox.series`, which runs the same tool (`internal/clisrv/handler_test.go:99`); `TestBlackboxSeriesCLIRunsTheTool` (P-03) pins that mapping.
4. Code mode: the declaration `blackbox_get_series` in `internal/codemode/bindings/testdata/unravis.d.ts:3615`, regenerated by P-03 and kept current by the capabilities and codemode tests (P-03 Eval 4).
5. Screen: `web/tests/bl1002.iislog.model.test.cjs` (P-07) asserts the keys the cards draw equal the fixture.

## Release targets

rc.84: P-01, P-02, P-03, P-04, P-05, P-13, P-14 (P-04 and P-14 build the recommendation when D-1 is still open; they are dropped if D-1 is B). rc.85: every UI packet, P-07 to P-10, P-12, P-11. P-06 is a prototype and gates rc.85. If the owner approves the prototype before the rc.84 cut and the W1 steps merge in time, the build can ride rc.84 (the owner's aim is "next or next-to-next"); the plan does not count on it. The feature group spans both releases, so P-13 adds the partial-group allowance line (SHARED-RULES R6).

## Risks

| Risk | Effect | Mitigation |
|---|---|---|
| No real IIS data exists; UK-01's recorder may not have the group, or its logs may not be daily W3C | Prototype and live proof blocked; the owner must update the recorder (remote write) | P-05 first, D-3 asks only if needed |
| Answer size: 32 sites x 19 keys x 600 points is about 17.5 MB, over the 16 MiB limit | A 413 on the charts for a busy IIS host | REQ-005, P-01 worst-case test and priority cut |
| MCP 40-line cap hides exact 5xx lines on multi-site hosts | The doors silently lack numbers the card shows | REQ-007 selector (P-03), `truncated` stays true |
| The site selector is not an enum value, so the tool schema, the CLI schema and the Code mode type must all change | A caller is refused by the schema before the handler runs | P-03 Changes 1 (`anyOf`), Eval 1 `TestBBIISLogSelectorSchema`, regenerated d.ts |
| Counts per reading mislead as "per second" or "per minute" | Wrong reading of load | D-4, window words (REQ-018) |
| `time-taken` includes client network time | A slow-client log looks like a slow server | help line (REQ-015) |
| QueueFull 503 is in HTTPERR, not the site log | 5xx under-counts what visitors saw | help line (REQ-016); HTTPERR is a separate requirement |
| P-14 changes the recorder (group no longer silent when all sites are left out) | A group that was silent now writes rows; old tests expect not-applicable | the packet keeps not-applicable for "no IIS here"; it edits only the assertions it changes; footprint test |
| The chart cannot say when the reading was switched off | An empty stretch looks like "no traffic" | D-5 A words say it may have been switched off; exact times are a separate item |
| `BlackboxCharts.svelte` and `lib/blackbox*.ts` fall under the existing `blackbox-status` fidelity gate (`docs/prototypes/registry.json`) | The old gate may need fresh verdicts | UNVERIFIED how `affectedScreens` reacts (read `tools/prototypes/gate/incremental.mjs` before P-09); run both gates |
| Hand-listed recorder rows in several web files (`blackboxStatusCapture.ts`, wizard) | A row appears in one screen and not another | P-10 Changes 3 greps and extends each |

## Live-proof steps

See P-05 and P-11. What cannot be proven here: any behaviour on real IIS (log layout, rates, rollover time, recorder account rights on the log folders). It is named in each packet.
