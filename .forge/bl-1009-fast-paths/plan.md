# BL-1009 Fast paths: plan

**Mode: detailed.** Deciding factors: the item touches the recorder (runs on Live hosts), two read paths (dashboard and `ops` child), five doors (CLI, MCP, Code mode, Salt, charts) and three generated files; it has a measurement step that must come before sizing; and it shares hot files with other items, which SHARED-RULES R1 puts in merge lanes. A compact plan would hide the edges.

Rules for this plan: `docs/research/rc-agent-grooming/SHARED-RULES.md` (R1 lanes, R2 one contract bump, R3 `$BASE`, R4 standalone packets, R6 release split, R7 remote writes, R8 ticks) overrides any packet text. Run every Eval in Git Bash from the repository root, except lines that start with `powershell`. Item folder for every packet: `.forge/bl-1009-fast-paths/`.

Waves: `W0` backend and doors (owner go given in the brief), `W1` waits for the prototype approval of BL-1011, `W2` live proof. Inside W0 the order is `step 1, step 2, ...`. Steps show what can run in parallel inside this item and the sibling item `bl-1012-ranked-answers`; a packet in a merge lane (below) also waits for the previous packet of its lane to be merged to develop, whatever its step says.

Release (R6): every W0 packet of this item and of BL-1012 targets **rc.84**, including the handle (P-13, P-14) and the batch reader (P-15, P-16). P-18 (UI) is **rc.85**. Cut line: if a packet is not merged when rc.84 is cut, its contract fragment stays out of P-17's section, the packet moves to rc.85 and the bump of rc.85 is written after rc.84 is on develop with the same relative rule (R2, last bullet). The owner's goal is the next or next-to-next rc (`docs/research/rc-agent-completion-triage.md`).

Names (use one name on screens and in answers): people read "per-minute summary", "every reading" and "still reading"; builders and agents may say roll-up, `resolution` and handle (`resultId`).

## Packets of this item

| Packet | Name | Wave and step | Risk | Release | Depends on (lane places in the packet) |
|---|---|---|---|---|---|
| P-01 | measure-local | W0 step 1 | low | rc.84 (note only) | none |
| P-02 | measure-uk01 (owner or RC Agent runs it) | W0 step 1 | low | rc.84 (note only) | none |
| P-03 | minute-core | W0 step 1 | medium | rc.84 | none |
| P-15 | batch-planner | W0 step 1 | low | rc.84 | D-5 answer (or build the recommendation) |
| P-04 | limits-codec-budget (the sizing packet) | W0 step 2 | medium | rc.84 | P-01, P-02, P-03 |
| P-05 | recorder-writer | W0 step 3 | high | rc.84 | P-03, P-04 |
| P-06 | rollup-lifecycle | W0 step 4 | medium | rc.84 | P-05 |
| P-08 | rollup-reader | W0 step 4 | medium | rc.84 | P-03, P-04, P-05 |
| P-07 | backfill | W0 step 5 | medium | rc.84 | P-04, P-05, P-06 |
| P-09 | ops-reader-resolution | W0 step 5 | medium | rc.84 | P-08; lane D after BL-1008 P-07 |
| P-11 | series-server | W0 step 5 | high | rc.84 | P-08; lane S after BL-1008 P-04 |
| P-10 | ops-mcp-salt | W0 step 6 | medium | rc.84 | P-09; lane D |
| P-12 | series-mcp-cli | W0 step 7 | medium | rc.84 | P-10, P-11; lane D |
| P-13 | handle-store | W0 step 7 | high | rc.84 | P-11, BL-1012 P-02; lane S (last) |
| P-14 | handle-doors | W0 step 12 | medium | rc.84 | P-13, P-12, BL-1012 P-07; lane D |
| P-16 | batch-doors | W0 step 13 | medium | rc.84 | P-15, P-13, P-14 (order of generated files) |
| P-17 | contract-goldens (the one bump, all items) | W0 step 14 | low | rc.84 | the fixed list of fragment writers in the packet (16 required, 2 conditional since 2026-12-08), last of the rc.84 lane D (BL-1010 P-02 is deferred last) |
| P-18 | ui-charts-summary | W1 | medium | rc.85 | prototype BL-1011 approval, P-11, P-13, P-17 |
| P-19 | live-proof | W2 | medium | rc.84 (proof of the installed build) | P-05 to P-17; owner's message for remote writes |

Total: 19 packets (none added or removed by the R1 triage).

## Whole schedule with BL-1012 (lane order of SHARED-RULES R1; one line is one merge)

| Step | BL-1009 | BL-1012 |
|---|---|---|
| W0 step 1 | P-01, P-02, P-03, P-15 | P-01 ranker core |
| W0 step 2 | P-04 | |
| W0 step 3 | P-05 | |
| W0 step 4 | P-06, P-08 | |
| W0 step 5 | P-07, P-09 (lane D), P-11 (lane S) | |
| W0 step 6 | P-10 | P-02 series route (lane S, after P-11) |
| W0 step 7 | P-12 (lane D), P-13 (lane S, after BL-1012 P-02) | |
| W0 step 8 | | P-03 ops reader (lane D, after P-12) |
| W0 step 9 | | P-04 MCP doors |
| W0 step 10 | | P-05 CLI series door |
| W0 step 11 | | P-07 Salt |
| W0 step 12 | P-14 (lane D, after BL-1012 P-07) | P-06 doors-equal test |
| W0 step 13 | P-16 | |
| W0 step 14 | P-17 | |
| W1 | P-18 | |
| W2 | P-19 | P-08 tuning |

Lane D is serial because each of its packets also regenerates the generated files (R2): P-09, P-10, P-12, BL-1012 P-03, P-04, P-05, P-07 and P-14. Each merges to develop before the next starts (R1); there is no stacked group and no integration branch.

Merge lanes of this item (each packet's own Depends on repeats its place):

| Lane | Files of this item | Order for this item |
|---|---|---|
| S series route | `internal/server/blackbox_series.go` | BL-1008 P-04, then P-11, then BL-1012 P-02, then P-13 |
| D doors | `internal/clioffline/blackbox_window.go`, `internal/clicore/cmdtree/ops_blackbox.go`, `internal/mcp/ops.go`, `tools/salt/_modules/unravis.py`, `internal/mcp/blackbox.go`, `internal/clicore/cmdtree/blackbox_reads.go` | BL-1008 P-07, then P-09, P-10, P-12, BL-1012 P-03, P-04, P-05, P-07, then P-14, then P-17 (last of rc.84; it folds every fragment, SHARED-RULES R1; BL-1006 P-10 and P-11 follow it in rc.85) |
| U web (rc.85) | `web/src/components/BlackboxCharts.svelte`, `web/src/lib/blackboxSeries.ts`, `docs/prototypes/registry.json` | BL-1008 before P-18; BL-1010 after |

Other shared files, ordered by edges only: `internal/blackbox/store.go` P-05 then P-06; `internal/mcp/schema.go` and `tools.go` only P-16. The CLI input schema `internal/clicore/schemas/blackbox.series.json` (`additionalProperties` false) is edited together with its CLI flag by P-12 (`resolution`), BL-1012 P-05 (`rank`) and P-14 (`result-id`, `cancel`); those three are already one line by lane D. `internal/clicore/schemas/ops.blackbox.json` is edited by P-09 and BL-1012 P-03.

## Generated files (R2)

A packet that adds or changes a tool, flag, field or CLI verb regenerates the files its change moves and lists them in its Write scope, with a fragment `docs/mcp/contract-fragments/BL-1009-P-<nn>.md` (plain text: what changed and why). The eight paths are in `generated-set.txt` in this folder (and in the BL-1012 folder). Commands (never edit these files by hand; on a rebase conflict re-run them):

1. `go test ./internal/capabilities -run TestUpdateGolden -update` (`capabilities.json`, `llms.txt`, `docs/llms.txt`, and `docs.go` only if the drift test asks for a curated entry)
2. `UPDATE_GOLDEN=1 go test ./internal/clicore/cmdtree -run 'ParityCompareAndFollowUps|SnapshotCommandTree|SnapshotAdapterContracts'` (`followups.golden`, `commands.golden`, `adapter-contracts.golden`)
3. `go test ./internal/codemode/bindings -update` (`unravis.d.ts`)

P-17 folds all fragments (this item's and the other items') into one new `## Contract <n>` section and deletes them.

## Dependency edges (real ones)

`P-01,P-02,P-03 -> P-04 -> P-05 -> {P-06,P-08}`; `P-06 -> P-07`; `P-08 -> {P-09,P-11}`; `P-09 -> P-10 -> P-12`; `P-11 -> P-12`; `P-11 -> BL-1012 P-02 -> P-13`; `P-12 -> BL-1012 P-03 -> P-04 -> P-05 -> P-07 -> P-14`; `P-13 -> P-14`; `P-15 -> P-16`; `P-13 -> P-16`; `P-14 -> P-16`; `{every fragment writer, fixed list in P-17: required BL-1002 P-01/P-03, BL-1003 P-02, BL-1004 P-02, BL-1005 P-02/P-03, BL-1008 P-10, this item's P-09/P-10/P-12/P-14/P-16, BL-1012 P-03/P-04/P-05/P-07; conditional BL-1002 P-04, BL-1003 P-03} -> P-17` (BL-1010 P-02 left on 2026-12-08); `P-17 + prototype + P-11 + P-13 -> P-18`; `P-05..P-17 -> P-19`. The sizing packets (P-04 and everything holding a number from it: P-05, P-07, P-08, P-13) depend on the measurement packets P-01 and P-02.

Cross-item edges: BL-1012 P-02 needs the minute fold (P-03) and the series change (P-11); BL-1012 P-03 needs P-03, P-09 and, by lane D, P-12. BL-1012 P-04, P-05, P-07 follow P-12 and P-10 by lane D. P-14 follows BL-1012 P-07. P-09 follows BL-1008 P-07 and P-11 follows BL-1008 P-04 (lane places). P-17 is last of rc.84 and covers every item that wrote a fragment (BL-1010 P-02 was first in R2A-33; it is deferred last since 2026-12-08, so P-14 is now directly before P-17).

## Waiting on the owner

Each decision has a `Your answer:` line (with its `Status:`) and an "If you do not answer:" line in `decisions.md`; a packet whose decision is still `open` builds the recommendation and says so in its pull request.

| Decision | Blocks |
|---|---|
| D-1 where built | answered: A; P-05 to P-08 |
| D-1b disk number, approved after P-04 | P-05 to P-08 are merged only after the disk number is approved |
| D-2 values and default of `resolution` | answered: C (raw default); P-09 to P-12 |
| D-3 still-running handle shape | answered: none; P-13, P-14 dropped |
| D-4 audit side of R9 | nothing in W0; a new item after P-19 |
| D-5 batch reader shape | answered: plan, do not run; one new packet, open |
| D-6 per-process lists | answered: busiest list per hourly summary; P-03, P-05, P-11, P-12 |

## Live-proof steps and who does them

A live read through `--host` needs a saved Blackbox named exactly as the host: check with `unravis blackbox status -o json`; if none exists use `--id <id>` of the pulled copy, or stop and ask the owner to save it (`internal/mcp/blackbox_host.go:84-89`).

| Step | Who | Needs |
|---|---|---|
| P-01 timings on this PC | any builder | a running recorder with 7 days |
| P-02 Part A sizes through the remote tool | owner PC | `~/.unravis-remote` settings (read-only actions) |
| P-02 Part B timings with `unravis.blackbox` | nachi or the RC Agent from the Salt master | the module on UK-01 (UNVERIFIED) |
| Update the recorder on UK-01 | nachi: his own typed message for each `WriteRequest` / `WriteApprove` | `docs/remote/UPDATE.md` |
| Equality, handle and cost checks on this PC | builder after a local install | rc candidate |
| First look of R9 on UK-01 | RC Agent | audit source on UK-01 (the PDF says there is none connected on 3 Dec) |

Remote writes are never done by a packet without the owner's own typed message in chat (R7). Ticks in `docs/BACKLOG.md` are made only by P-19, in a small separate pull request, only for what the live read proved (R8).

## Footprint

Recorder: one fold per closed hour plus a few catch-up hours a pass, at below-normal priority, one in flight, no time limit. Proposed budget (P-04 sets the final numbers): CPU of one build at most 300 ms per hour, peak extra heap at most 16 MiB, extra disk at most a quarter of the raw hour, counted in `keep.maxGB`; roll-ups are removed before raw hours (REQ-031). `throttled` marker: `still-running:rollup` and `own-cpu:rollup`, tested in P-05 and, for the catch-up loop, in P-07.

## Honest status of what is checked

Verified by reading code and docs: every path and line cited in `context.md`; the existing test names used in the Evals (checked against the tree by the R1 triage). Not verified: UK-01 sizes and timings, the figure count per sample, the exact name pattern of hourly files, the recorder hook position, source name uniqueness in audit. Each is marked UNVERIFIED in the packet that depends on it, with the grep to run.

## Replan 2026-12-26 (owner answers of 2026-12-23)

The answers in `decisions.md` win over the recommendations this plan assumed. What changes:

| Decision | Answer | Effect on the packets |
|---|---|---|
| D-1 | A: the recorder builds, on by default, with a switch-off | P-05 to P-08 as planned; built 26 Dec. Each live server still needs the owner's typed message for its recorder update. |
| D-1b | A: yes, use the extra space (26 Dec, cmsg_01VVUHoHEyyvssnDwyqE3iAcPhULQ5B2RcCzD7xPEugeBP) | Measured 4 to 10% of raw at 5 s and 12 to 27% at 15 s; a summary over a quarter of its recording is not kept. Summaries are removed before recordings and none is built into a full folder (P-06, P-07). |
| D-2 | C: raw stays the default; `auto` and 1 to 60 minutes on request | P-08, P-11, P-12 built with raw as the default and one parser. P-09, P-10 (`ops blackbox`, Salt) not built yet. |
| D-3 | none: no "still running" answer | **P-13 and P-14 are dropped.** The read says how far it got. No contract bump is needed for BL-1009 alone. |
| D-4 | A: nothing for audit reads | No packet. |
| D-5 | new option: plan the groups, refuse before any query | **P-15 and P-16 are replaced by one planner packet, open, not started.** It no longer depends on the handle. |
| D-6 | new option: a busiest-processes list per hourly summary | Added to P-03 and P-05 (fold and file) and P-11, P-12 (doors); built 26 Dec. |

Remaining: D-1b answer; P-09, P-10; the D-5 planner packet; P-17 goldens with the other items; P-18 charts after the prototype (BL-1011); P-19 live proof.

## Replan 2026-12-08

BL-1010 P-02 is deferred last, so P-17 folds 18 fragments (16 required, 2 conditional). BL-1010 P-15 to P-18 (lane U after P-18) are deferred last too. No other packet of this item changes. Live reads (P-01, P-19) now follow SHARED-RULES R10: they reach a server through the RC agent flow, not through a saved Blackbox of that name on one PC.

