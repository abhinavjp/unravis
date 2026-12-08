# BL-1009 Fast paths: plan

**Mode: detailed.** Deciding factors: the item touches the recorder (runs on Live hosts), two read paths (dashboard and `ops` child), five doors (CLI, MCP, Code mode, Salt, charts) and three generated files; it has a measurement step that must come before sizing; and it shares paths with BL-1012. A compact plan would hide the edges.

Sub-waves: `W0-a` to `W0-i` run in order. Inside one sub-wave all packets run in parallel and share no path. The sub-waves are shared with `bl-1012-ranked-answers` (its packets are in the same table below because the two items edit the same files). `W1` waits for the prototype approval of BL-1011. `W2` is live proof.

Release proposal: P-01 to P-12, P-17 and all of BL-1012 target **rc.84**. P-13 to P-16 (handle and batch reader) and P-18 (UI) target **rc.85**. Cut line: if W0-f is not done in time, ship rc.84 with P-01 to P-12 and BL-1012; P-17 then lists only those names, and the handle and batch names go into a later Contract section (the bump rule allows one bump per release). The owner's goal is the next or next-to-next rc (`docs/research/rc-agent-completion-triage.md`).

## Packets of this item

| Packet | Name | Wave | Risk | Release | Depends on |
|---|---|---|---|---|---|
| P-01 | measure-local | W0-a | low | n/a | none |
| P-02 | measure-uk01 (owner or RC Agent runs it) | W0-a | low | n/a | none |
| P-03 | minute-core | W0-a | medium | rc.84 | none |
| P-15 | batch-planner (after D-5) | W0-a | low | rc.85 | D-5 |
| P-04 | limits-codec-budget (the sizing packet) | W0-b | medium | rc.84 | P-01, P-02, P-03 |
| P-05 | recorder-writer | W0-c | high | rc.84 | P-03, P-04 |
| P-06 | rollup-lifecycle | W0-d | medium | rc.84 | P-05 |
| P-07 | backfill | W0-d | medium | rc.84 | P-05, P-04 |
| P-08 | rollup-reader | W0-d | medium | rc.84 | P-03, P-04, P-05 |
| P-09 | ops-reader-resolution | W0-e | medium | rc.84 | P-08 |
| P-11 | series-server | W0-e | high | rc.84 | P-08 |
| P-10 | ops-mcp-salt | W0-f | medium | rc.84 | P-09 |
| P-12 | series-mcp-cli | W0-f | medium | rc.84 | P-11 |
| P-13 | handle-store | W0-g | high | rc.84 or rc.85 | P-11, BL-1012 P-02 |
| P-14 | handle-doors | W0-h | medium | with P-13 | P-13, P-12, BL-1012 P-04, P-05 |
| P-16 | batch-doors | W0-h | medium | rc.85 | P-15, P-13, D-5 |
| P-17 | contract-goldens (both items) | W0-i | low | with the rest | P-10, P-12, P-14, P-16, BL-1012 P-04, P-05, P-06, P-07 |
| P-18 | ui-charts-summary | W1 | medium | rc.85 | prototype BL-1011 approval, P-11, P-13, P-17 |
| P-19 | live-proof | W2 | medium | after install | P-05 to P-14; owner's message for remote writes |

## Whole schedule with BL-1012 (no two packets in a sub-wave share a path)

| Sub-wave | BL-1009 | BL-1012 |
|---|---|---|
| W0-a | P-01, P-02, P-03, P-15 | P-01 ranker core |
| W0-b | P-04 | |
| W0-c | P-05 | |
| W0-d | P-06, P-07, P-08 | |
| W0-e | P-09, P-11 | |
| W0-f | P-10, P-12 | P-02 series route, P-03 ops reader |
| W0-g | P-13 | P-04 MCP doors, P-05 CLI series door, P-07 Salt |
| W0-h | P-14, P-16 | P-06 doors-equal test |
| W0-i | P-17 | |
| W1 | P-18 | |
| W2 | P-19 | P-08 tuning |

Shared-path check, written once: `internal/server/blackbox_series.go` P-11 (W0-e), BL-1012 P-02 (W0-f), P-13 (W0-g). `internal/clicore/cmdtree/ops_blackbox.go` P-09 (W0-e), BL-1012 P-03 (W0-f). `internal/mcp/ops.go` P-10 (W0-f), BL-1012 P-04 (W0-g). `internal/mcp/blackbox.go` P-12 (W0-f), BL-1012 P-04 (W0-g), P-14 (W0-h). `internal/clicore/cmdtree/blackbox_reads.go` P-12 (W0-f), BL-1012 P-05 (W0-g), P-14 (W0-h). `tools/salt/_modules/unravis.py` P-10 (W0-f), BL-1012 P-07 (W0-g). `internal/blackbox/store.go` P-05 (W0-c), P-06 (W0-d). Generated files and the contract only in P-17 (W0-i). `internal/mcp/schema.go` and `tools.go` only in P-16.

In W0-g, BL-1012 P-04 (`internal/mcp/blackbox.go`, `ops.go`) and P-13 (`internal/server/*`) share nothing; BL-1012 P-05 (`blackbox_reads.go`) and P-07 (`unravis.py`) share nothing with them.

## Dependency edges (real ones)

`P-01,P-02,P-03 -> P-04 -> P-05 -> {P-06,P-07,P-08}`; `P-08 -> {P-09,P-11}`; `P-09 -> P-10`; `P-11 -> P-12`; `P-11 -> P-13 -> P-14`; `P-15 -> P-16`; `P-13 -> P-16`; `{P-10,P-12,P-14,P-16} -> P-17`; `P-17 + prototype -> P-18`; `P-05..P-14 -> P-19`. The sizing packets (P-04 and everything with a number from it: P-05, P-07, P-08, P-13) depend on the measurement packets P-01 and P-02.

Cross-item edges: BL-1012 P-02 and P-03 need the minute fold (P-03) and the series and ops changes (P-11, P-09). BL-1012 P-04, P-05, P-07 follow P-12 and P-10 because they edit the same files. P-14 follows BL-1012 P-04 and P-05. P-17 is last and covers both items.

## Waiting on the owner

| Decision | Blocks |
|---|---|
| D-1 where built and the disk target | P-05 to P-08 (and P-04 reports the real size first) |
| D-2 values and default of `resolution` | P-09 to P-12 |
| D-3 still-running handle shape | P-13, P-14 |
| D-4 audit side of R9 | nothing in W0; a new item after P-19 |
| D-5 batch reader shape | P-15, P-16 |
| D-6 per-process lists | P-03, P-11 |

## Live-proof steps and who does them

| Step | Who | Needs |
|---|---|---|
| P-01 timings on this PC | any builder | a running recorder with 7 days |
| P-02 Part A sizes through the remote tool | owner PC | `~/.unravis-remote` settings (read-only actions) |
| P-02 Part B timings with `unravis.blackbox` | nachi or the RC Agent from the Salt master | the module on UK-01 (UNVERIFIED) |
| Update the recorder on UK-01 | nachi: his own typed message for each `WriteRequest` / `WriteApprove` | `docs/remote/UPDATE.md` |
| Equality, handle and cost checks on this PC | builder after a local install | rc candidate |
| First look of R9 on UK-01 | RC Agent | audit source on UK-01 (the PDF says there is none connected on 3 Dec) |

Remote writes are never done by a packet without the owner's own typed message in chat.

## Footprint

Recorder: one fold per closed hour plus a few catch-up hours a pass, at below-normal priority, one in flight, no time limit. Proposed budget (P-04 sets the final numbers): CPU of one build at most 300 ms per hour, peak extra heap at most 16 MiB, extra disk at most a quarter of the raw hour, counted in `keep.maxGB`. `throttled` marker: `still-running:rollup` and `own-cpu:rollup`, tested in P-05.

## Honest status of what is checked

Verified by reading code and docs: every path and line cited in `context.md`. Not verified: UK-01 sizes and timings, the figure count per sample, the exact name pattern of hourly files, the recorder hook position, the web test runner names, source name uniqueness in audit. Each is marked UNVERIFIED in the packet that depends on it, with the grep to run.
