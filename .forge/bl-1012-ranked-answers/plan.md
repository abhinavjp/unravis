# BL-1012 Ranked answers: plan

**Mode: compact.** Deciding factor: backend-only, no recorder change, no screen, one new package plus four thin door edits. The cross-item edges are the only hard part, and they are listed below and in `.forge/bl-1009-fast-paths/plan.md` (the whole step table is there).

Rules for this plan: `docs/research/rc-agent-grooming/SHARED-RULES.md` (R1 lanes, R2 one contract bump, R3 `$BASE`, R4 standalone packets, R6 release split, R7 remote writes, R8 ticks) overrides any packet text. Run every Eval in Git Bash from the repository root, except lines that start with `powershell`. Item folder for every packet: `.forge/bl-1012-ranked-answers/`.

Waves: `W0` backend and doors (owner go given in the brief), `W2` live proof. Inside W0 the order is `step 1, step 2, ...` and uses the step numbers of the BL-1009 plan, because the two items edit the same files. A packet in a merge lane also waits for the previous packet of its lane to be merged to develop, whatever its step says.

Release (R6): every packet of this item is **rc.84** (BL-1012 has no screen). Cut line: if a packet is not merged when rc.84 is cut, its contract fragment stays out of BL-1009 P-17's section and the packet moves to rc.85.

Owner decision D-1 is answered C (2026-12-08: two lists, "changed first" and "changed most", up to 10 items each). D-2 to D-4 are not answered yet; the plan builds the recommendation of each (normal level from the quiet start; all groups on series and the asked groups on ops; opt-in `rank`); each has a `Your answer:` line (with its `Status:`) and an "If you do not answer:" line in `decisions.md`. If an answer differs: D-2 B/C is a new input and a spec change; D-3 changes P-02 and P-03 only; D-4 B removes the `rank` input from P-04, P-05, P-07 and P-03.

Names (one name on screens and in answers): "changed first" and "changed most", "normal level", "quiet start of this window"; builders may say rank, `ranked`, onset in code comments only.

## Packets

| Packet | Name | Wave and step | Risk | Release | Depends on (lane places in the packet) |
|---|---|---|---|---|---|
| P-01 | ranker-core (`internal/bbrank`, 19 golden pairs, two lists) | W0 step 1 | low | rc.84 | none |
| P-02 | series-route-ranking | W0 step 6 | medium | rc.84 | P-01, BL-1009 P-03, P-11; lane S after BL-1009 P-11, before BL-1009 P-13 |
| P-03 | ops-reader-ranking | W0 step 8 | medium | rc.84 | P-01, BL-1009 P-03, P-09, P-12; lane D after BL-1009 P-12 |
| P-04 | mcp-doors | W0 step 9 | medium | rc.84 | P-02, P-03, BL-1009 P-10, P-12; lane D after P-03 |
| P-05 | cli-series-rank | W0 step 10 | low | rc.84 | P-02, P-04, BL-1009 P-12; lane D after P-04 |
| P-07 | salt-rank | W0 step 11 | low | rc.84 | P-03, P-05, BL-1009 P-10; lane D after P-05 |
| P-06 | doors-equal-test | W0 step 12 | low | rc.84 | P-04, P-05, P-07 |
| (BL-1009 P-17) | the contract bump and generated files, all items | W0 step 14 | low | rc.84 | the fixed list of fragment writers in BL-1009 P-17 (this item: P-03, P-04, P-05, P-07); P-17 is the last packet of lane D, after P-07 and BL-1009 P-14 (BL-1010 P-02 is deferred last, 2026-12-08) |
| P-08 | live-tuning (this PC, UK-01 read-only) | W2 | medium | rc.84 (proof of the installed build) | P-01 to P-07 installed; owner message for any remote write |

Total: 8 packets (none added or removed by the R1 triage).

Why these steps: the series hook sits in `internal/server/blackbox_series.go` (lane S: BL-1009 P-11, then P-02, then BL-1009 P-13). The ops flag, the MCP tools, the CLI series command and the Salt module are in lane D, which is one line: BL-1009 P-09, P-10, P-12, then P-03, P-04, P-05, P-07 of this item, then BL-1009 P-14. Each of those packets also regenerates the generated files, so no two run at once and none waits for a later packet to turn green: there is no stacked group and no integration branch. P-01 is the only packet that can start now: it needs nothing from BL-1009 (it defines its own input type; REQ-001).

## Merge lanes of this item

| Lane | Files of this item | Place |
|---|---|---|
| S series route | `internal/server/blackbox_series.go` (one hook) | after BL-1009 P-11, before BL-1009 P-13 |
| D doors | `internal/clioffline/blackbox_window.go`, `internal/clicore/cmdtree/ops_blackbox.go`, `internal/mcp/blackbox.go`, `internal/mcp/ops.go`, `internal/clicore/cmdtree/blackbox_reads.go`, `tools/salt/_modules/unravis.py` | P-03, P-04, P-05, P-07 in this order, after BL-1009 P-12 and before BL-1009 P-14 |

Other files: `internal/clicore/schemas/ops.blackbox.json` (P-03) and `internal/clicore/schemas/blackbox.series.json` (P-05) are edited together with their CLI flag because their `input` has `additionalProperties` false; `internal/mcp/blackbox_record.go` only P-04; `internal/capabilities/rank_parity_test.go` only P-06.

## Generated files (R2)

P-03, P-04 and P-05 add a flag or an input, so each regenerates the files its change moves and lists them in its Write scope, with a fragment `docs/mcp/contract-fragments/BL-1012-P-<nn>.md`. The eight paths are in `generated-set.txt` in this folder; the three commands are in `.forge/bl-1009-fast-paths/plan.md` ("Generated files"). P-02 and P-06 change no tool, flag or CLI verb that the manifest lists; P-07 is the Salt module, not part of the MCP contract, and writes only a one-line fragment (SHARED-RULES R1) and no generated file. BL-1009 P-17 folds all fragments.

## Dependency edges

`P-01 -> P-02`; `P-01 -> P-03`; `BL-1009 P-03,P-11 -> P-02`; `BL-1009 P-03,P-09,P-12 -> P-03`; `P-02,P-03 -> P-04 -> P-05 -> P-07`; `P-03 -> P-07`; `P-04,P-05,P-07 -> P-06`; `P-07 -> BL-1009 P-14`; `P-02 -> BL-1009 P-13`; `{P-03,P-04,P-05,P-07} -> BL-1009 P-17` (fragment writers, each names P-17 as successor; P-07 writes a one-line fragment because SHARED-RULES R1 lists it); `P-07 -> BL-1009 P-14 -> BL-1010 P-02 -> BL-1009 P-17` (lane D, SHARED-RULES R1); `P-01..P-07 -> P-08`.

## Shared-path check inside each step (this item's packets only)

- Step 1: `internal/bbrank/*`. Nothing else in step 1 touches it.
- Step 6: P-02 (`internal/server/blackbox_series*.go`), alongside BL-1009 P-10 (`internal/mcp/ops.go`, `unravis.py`): disjoint.
- Steps 8 to 11: one packet each, in lane D order.
- Step 12: P-06 (`internal/capabilities/rank_parity_test.go` and a fixture) alongside BL-1009 P-14 (MCP and CLI files): disjoint.

## Verified and not verified

Verified by reading: where the onset run rule lives (`internal/investigate/hostlane.go:32-33,254-290`, `facts.go:665`), the line id format (`internal/mcp/blackbox.go:642`), how the series route reads and buckets, how `ops_blackbox` runs the child, the Salt module argument style, the contract bump rule (`docs/mcp/CHANGELOG.md:5`, `:49`), the existing test names used in Evals (checked against the tree by the R1 triage), that `internal/capabilities` can import the server, clioffline and mcp packages without a cycle (`go list -deps` shows none of them imports it).

Not verified (UNVERIFIED, each has its grep in the packet): that `blackbox_get_record` accepts the line kind for a ranked item (P-04); that the repo remote tool does not need a `rank` argument (P-07); the accuracy of the thresholds on live data (P-08).

## Footprint

The ranker allocates under 8 MiB for 400 figures by 1,440 minutes (a test assertion, P-01) and runs inside a read that already exists. No collector, no recorder change, nothing written, no time limit added.

## Live-proof

A live read through `--host` needs a saved Blackbox named exactly as the host: check with `unravis blackbox status -o json`; if none exists use `--id <id>` of the pulled copy, or stop and ask the owner to save it (`internal/mcp/blackbox_host.go:84-89`). Remote writes (deploying the Salt module with `rank` to BG-SRV-UK-01) need nachi's own typed message (R7); ticks in `docs/BACKLOG.md` are made only by P-08, in a small separate pull request (R8).

## Risks

1. Thresholds are guesses until P-08 runs on live data; the first live answers may list too many or too few figures.
2. "Changed first" can be read as "caused". Mitigation: the closing sentence of REQ-013, no cause words (tested), tool text saying order and size only.
3. If BL-1009 is slower than planned, P-02 and P-03 wait with it; P-01 can still ship alone as an unused package, which is not worth a release on its own.
4. Ranking uses the minute fold of BL-1009 P-03; if that fold changes its bin type, P-02 and P-03 convert in one place each.
5. A window that starts in the middle of the incident makes the quiet start bad. Mitigation: REQ-020 tells the reader to choose an earlier window.

## Owner answer 2026-12-08

D-1 C: two lists. Changed: spec REQ-004, REQ-011, REQ-012, REQ-013, REQ-015 (19 golden pairs), context size line, and the packets P-01 (core and goldens), P-02 (series route), P-03 (ops reader), P-04 (MCP text), P-05 (CLI print), P-06 (doors equal test), P-08 (live tuning). P-07 (Salt) passes only the `rank` flag and does not change. Release stays rc.84; no new packet.

## Owner answers of 2026-12-23 (D-2, D-3, D-4) and what was built on 2026-12-26

These answers replace "not answered yet" above. D-2: normal is the time just before the window or a time the caller gives, so every door has two more inputs. D-3: the ops reader ranks every group of machine figures whatever `--group` says. D-4: opt-in, as planned.

P-02 to P-07 are built. Differences from the packets:
- The converter `clioffline.RankWindow` reads the minutes itself (`blackbox.ReadMinuteRollup`), also for the time it compares with, instead of taking the bins of the door's own read. One read more, and one answer for every resolution, shape and door.
- P-06 is in `internal/clicore/cmdtree/rank_doors_test.go`, not `internal/capabilities`: that package can already start the dashboard, the MCP bridge and the ops reader over one recording on disk.
- P-04: `blackbox_get_record` looks up no citation (REQ-009), so the test compares the item's id with its line's id.
- P-07: the module's flag kind takes "true" as text for every flag, so `rank="true"` is accepted.
- The fragments are `docs/mcp/contract-fragments/BL-1012-series-rank.md` and `BL-1012-ops-rank.md`.

An independent review of 2026-12-26 led to the kinds of figures of REQ-006, the counts in REQ-003 and REQ-006, two more empty reasons (REQ-012) and REQ-022.

P-09 (added 2026-12-26, built the same day): the SQL Server service's figures of REQ-002 (decision D-3, "SQL groups only when asked"). Files: `internal/clioffline/blackbox_rank_sql.go` (the one choice), `internal/blackbox/figures/kind.go` and `sqlshort.go` (kinds and plain names), one field of the ranker's input (`Figure.OwnClock`), and one line in each door. Fragment `docs/mcp/contract-fragments/BL-1012-sql-rank.md`.

Left of this item: decision D-5 (the rule for a percentage) and P-08 (live tuning), which now also covers the steps for SQL figures: 5 milliseconds is a small step for a wait time summed over a minute.
