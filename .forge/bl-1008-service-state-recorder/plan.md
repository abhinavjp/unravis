# BL-1008 Windows services recorder: plan

**Mode: detailed.** Deciding factor: the item crosses eight Go packages (recorder, dashboard server, MCP, CLI, file reader, settings CLI, Salt module, generated manifest), adds a native Windows read that has never run on a live host, changes what the AI-facing file reader may print (D-5), and ends in a UI lane that must wait for a prototype. Thirteen small packets with real edges keep every builder to a handful of files.

Item folder: `.forge/bl-1008-service-state-recorder/` (spec.md, decisions.md, context.md). Run every Eval in Git Bash from the repository root (lines starting `cd` run from the folder they name; Windows-only lines say "On Windows"). `$BASE` in an eval is the commit the packet was cut from (stacked packets: the parent's tip), written by the builder in the first commit message as `Base: <sha>` (SHARED-RULES R3). Every packet ends its Eval list with the same scope check: the changed paths are exactly the Write scope.

Releases: W0 (backend, doors, docs) targets **rc.84**. W1 (the lane) targets **rc.85** after the owner approves the prototype in the BL-1011 round. W2 (live proof) follows each build. "rc" here is release candidate; it is not the RC Agent.

**Owner go.** BL-1008 is on the brief's list of items whose W0 owner go is already given, so W0 starts on the BL-1001 order without a new question.

## Names (one name per thing on screen)

| Thing | Name people read | Name in code |
|---|---|---|
| The lane, the check and the picker entry | Windows services | group `services` |
| The data type in coverage | Windows services (data type `services`) | `services` |
| The collector in settings | Windows services: running or stopped, and when it changed | `host.services` |
| The item title in the backlog | Service state recorder (R1g) | BL-1008 |
| Per-minute summaries (BL-1009) | per-minute summary for people, roll-up for builders | n/a here |

## Packets

| Packet | Name | Wave | Release | Risk | Builder size (hand-written files) |
|---|---|---|---|---|---|
| P-01 | model, settings and privacy test | W0 step 1 | rc.84 | low | 6 files |
| P-02 | group, Windows reader, catalogue entry, footprint row | W0 step 2 | rc.84 | medium | 8 files |
| P-04 | series group, change list and notes (shared server code) | W0 step 2 | rc.84 | medium | 4 files |
| P-03 | footprint evidence, Windows machine test, benchmark, doc | W0 step 3 | rc.84 | low | 5 files |
| P-05 | MCP door and Code mode typings (group, change list, notes) | W0 step 3 | rc.84 | medium | 5 files plus 4 generated |
| P-08 | `config set services.watch add\|remove` and `config show` | W0 step 3 | rc.84 | medium | 5 files |
| P-13 | CLI door and the two schema files | W0 step 4 | rc.84 | low | 5 files plus generated |
| P-07 | file reader group, names through it, Salt allow-list | W0 step 5 | rc.84 | high | 8 files plus 4 generated |
| P-06 | coverage type `services`: tests of the data side, no product code | W0 step 6 | rc.84 | low | 2 test files |
| P-09 | documentation | W0 step 7 | rc.84 | low | 3 files |
| P-10 | contract fragment and drift-clean proof | W0 step 7 | rc.84 | low | 1 file plus generated |
| P-11 | "Windows services" lane in the charts | W1 | rc.85 | medium | 8 files |
| P-12 | live proof on a real host | W2 | rc.84 then rc.85 | medium | 2 docs |

The "steps" inside W0 order packets of this item: every packet in a step can start the moment its dependencies are merged, and packets in one step share no path. The steps are longer than before because the shared merge lanes (below) put some packets in a line.

## Merge lanes (SHARED-RULES R1: a packet starts only when the packet before it in its lane is merged to develop; it rebases first)

| Lane | This item's packets, in order | Starts after (other items) | Next after this item |
|---|---|---|---|
| S series route (`blackbox_series*.go`, series test, `schemas/blackbox.series.json`, `internal/blackbox/sample.go`) | P-01, then P-04, then P-13 (schema only) | BL-1004 P-01 | BL-1009 P-11 |
| D doors (`mcp/blackbox.go`, `outputschema.go`, `blackbox_reads.go`, `ops_blackbox.go`, `blackbox_window.go`, `unravis.py` and its test) | P-05, then P-13, then P-07 | BL-1005 P-03 | BL-1009 P-09 |
| C coverage (`blackbox_coverage.go`, `blackbox_recid.go`, `COVERAGE-MATRIX.md`) | P-06 (tests only, edits none of these files; it only waits for the BL-1005 rule it tests), then P-09 (the one lane C file this item edits: `COVERAGE-MATRIX.md`) | BL-1005 P-06 (and P-05 for the doc) | none |
| U web screens (`BlackboxCharts.svelte`, `blackboxSeries.ts`, `registry.json`) | P-11 (rc.85). P-02's one added line in `docs/ui/entrypoints.json` is an append-only edit (SHARED-RULES R1b): it is not in this lane and waits for nobody | P-11: the last BL-1002 to BL-1007 packet that edits these files (BL-1005 P-10) | BL-1009 P-18 |

Contract (SHARED-RULES R2): this item never edits `ContractVersion` or `CHANGELOG.md`. P-10 writes the fragment `docs/mcp/contract-fragments/BL-1008-P-10.md`; BL-1009 P-17 folds it. Packets P-05, P-13 and P-07 each regenerate the generated files they change (listed in their Write scope), so no packet is red on its own; P-06 is tests only. BL-1009 P-17 names every fragment writer in a fixed list and does not merge before them (R2A-34): for this item that is P-10 (the fragment `BL-1008-P-10.md`) and, because P-10 comes last, also P-05, P-13, P-07.

## Dependency edges (real ones only)

```
P-01 -> P-02 -> P-03
P-02 -> P-08
P-01 -> P-04 -> P-05 -> P-13 -> P-07 -> P-06 -> P-09
P-04 -> P-06
P-05, P-13, P-06, P-07 -> P-10
P-01 to P-10, P-13 -> P-12 (steps 0 to 6)
prototype BL-1011 approval + P-04 + P-05 + P-13 + P-10 -> P-11 -> P-12 (step 7)
cross-item (lane order, see the table above):
  BL-1004 P-01 -> P-01 ; BL-1005 P-03 -> P-05 ; BL-1005 P-06 -> P-06
  (P-02 has no cross-item edge: its one added line in docs/ui/entrypoints.json is append-only, SHARED-RULES R1b)
  P-04 -> BL-1009 P-11 ; P-07 -> BL-1009 P-09 ; P-10 -> BL-1009 P-17 ; P-11 -> BL-1009 P-18
```

Why each in-item edge is real: P-02, P-04 and P-07 need the `Sample.Services` type and the safe-name rule from P-01. P-03 tests the group P-02 registers. P-08 needs `ServicesWatchReport` from P-02. P-05 and P-13 read the answer P-04 builds. P-07 follows P-13 only because of lane D. P-06 needs P-07's presence entry because `ops coverage` finds data types through it (and BL-1005 P-02 for the type mapping its tests rely on). P-09 follows P-06 only because of lane C (`COVERAGE-MATRIX.md`). P-10 is the fragment and the drift-clean proof, so it goes after the packets whose texts it describes.

Same-step write paths were checked: no file appears in two packets of the same step.

## Wave and what can start now

- **Start now (W0 step 1):** P-01, as soon as BL-1004 P-01 is merged (lane S). Owner decisions D-1 to D-4 are needed before P-01 is *merged*, not before it starts; the builder writes for the recommended answers and the packet says what changes otherwise. `decisions.md` has a `Your answer` line (with its `Status`) and an "If you do not answer" line for each decision; a packet that depends on one says "answered" must be there, or build the recommendation and say so in the PR.
- **After P-01:** P-02 and P-04 in parallel; then P-03, P-05 and P-08 in parallel; then P-13, P-07, P-06 one after the other (lane D, then C), then P-09 and P-10 in parallel.
- **Hub or local delegation:** per `~/.claude/runner-hub.md` and `~/.claude/model-allocation.md`: Sonnet at medium effort for P-01, P-02, P-04, P-05, P-06, P-08, P-13; Haiku for P-09 and P-10 and the mechanical lists of P-03; P-07 gets Sonnet at high effort with a fresh Sonnet reviewer (it changes what the AI reader prints; Opus review only if the reviewer finds a rights or privacy issue). P-02, P-03 and P-07 include Windows-only code: the builder must run on a Windows machine (this PC) and run `GOOS=windows go vet`.

## Live-proof steps and who does them (W2, P-12)

| Step | Who | Needs |
|---|---|---|
| 0: a saved Blackbox named exactly `BG-SRV-UK-01` (or the pulled copy's `--id`) | the builder reads `unravis blackbox status -o json`; the owner saves it if none | none |
| 1 to 3, 6: install, read `config show`, read the series and coverage on BG-SRV-UK-01 | the owner's normal update path; the reads are read-only | the build installed on UK-01 |
| 4: the recorder's own CPU with the group off and on | owner or the person with host access | none beyond reads; if a Go toolchain is not on UK-01, use the status page figures |
| 5: stop and start one low-risk watched service and read the two changes | **the owner or a host administrator, on his own typed go** (no remote write is planned by this item; no Salt state or remote tool verb is added; SHARED-RULES R7) | a test service or a time the owner picks |
| 7: the lane against a real recording | the builder of P-11 and a fresh reviewer | P-11 merged and installed |

## Proposed `docs/BACKLOG.md` edits (for the coordinator; this groom does not edit the file; SHARED-RULES R8: ticks only from P-12, in a small separate PR)

1. On BL-1008 add fields: `Group: blackbox-services; Path: CLI: unravis blackbox series --group services (lane: Home > More > Blackbox > (a Blackbox) > What happened > Windows services); Test: tools/e2e/specs/bb-services-lane.spec.ts`. Keep the tag `backend + UI` so it is not ticked before the lane and the live read.
2. New item **BL-1008a** [Should, backend] "Salt module group allow-list drift: `counters`, `queries`, `sessions`, `waiting` are not reader group names (`tools/salt/_modules/unravis.py:33` vs `internal/clioffline/blackbox_group.go:32`); decide with the BL-990/991 thread whether to remove them; P-07 adds a test that stops new drift."
3. New item **BL-1008b** [Could, deferred, needs the owner's go] "Exact change time and crash count from the Service Control Manager events (7034 count, 7036 time): needs a new allow-list design because those events carry the service name in text and the `events` group stores numbers only (`internal/blackbox/events.go:12`)."
4. New item **BL-1008c** [Could, deferred] "Wildcard names for owner-added services (D-2 option B)." Only if the owner asks.
5. New item **BL-1008d** [Could, deferred] "A recorder that is handed a refused `blackbox.json` keeps running with the last good settings (framework rule for every key; today the file is refused as a whole; found by review R1, CLU-37)."
6. Under the tag rule `docs/BACKLOG.md:18`: the backend slices are `backend only` until P-11 and P-12 step 7 pass; do not tick before.

## Release train risk (needs the coordinator or the owner)

`tools/release/check-feature-groups.mjs` (SHARED-RULES R6: the packet that makes rc.84 release-ready adds the allowance line; this item names the exact line below) stops a promote when a feature group is only partly merged (backend merged, UI not). BL-1008 ships backend in rc.84 and the lane in rc.85. Three ways through, in order of preference:

1. Ship the lane in the same release (rc.85 for everything) if the owner approves the prototype soon enough; no gate problem.
2. Put a dated allowance line in `tools/release/partial-groups.txt` (format `group | reason | expiry YYYY-MM-DD`; the expiry is the rc.85 date, to be set when it is known). The exact line: `blackbox-services | rc.84 shipped the recorder group, the series, events, coverage and file-reader doors (BL-1008 P-01 to P-10, P-13); the Windows services lane (P-11) waits for the owner's approval of the prototype | <rc.85 date>`. The packet that makes rc.84 release-ready adds it (SHARED-RULES R6); it is not in this item's write scope.
3. A flag: not recommended. The group is on by default by design; an off-by-default flag would change what the owner tests on the first live run.

Option 2 matches what other groups did (see the lines in that file).

## Overlaps with other grooming items (shared paths, merge order)

| Other item | Shared path | Rule |
|---|---|---|
| BL-1005 coverage screen | `internal/mcp/blackbox_coverage.go`, `blackbox_recid.go`, `COVERAGE-MATRIX.md` (lane C) | SHARED-RULES R5: BL-1005 owns the list of seven kinds, "always listed" and the status words (D-2 A: a never-recorded type shows "Not recorded"). BL-1005 P-01/P-02 already add the constant and the group-to-type mapping, and this item's P-07 adds the presence entry in the file reader; P-06 is two test files that run after BL-1005 P-06 (R2A-01). Its test files are named `_data_` so they cannot collide with BL-1005's. Coverage fix for stale `events` is theirs. |
| BL-1009 roll-ups, `resolution` argument | `internal/mcp/blackbox.go`, `internal/server/blackbox_series.go`, `tools/salt/_modules/unravis.py`, generated files | Lanes S and D put this item's P-04 before BL-1009 P-11 and P-07 before BL-1009 P-09. Roll-ups must include the `services` numbers only as min, max (state) and last (restarts); a mean of a state number means nothing. Tell the BL-1009 groomer: services lines are `state` unit, roll up with min, max and last, never average. The contract number is BL-1009 P-17's alone (SHARED-RULES R2). |
| BL-1011 prototypes | the lane look | The prototype brief is the "waits for prototype" list in `decisions.md` plus REQ-019 to REQ-021. |
| BL-1012 ranked answers | `ops_blackbox`, series | "What rose first" must treat a service state change (a drop from 4 to 1) as a deviation: the list of deviations reads `serviceChanges` (it needs no new collector). |
| BL-690 catalogue, BL-746 wizard | `catalogue.go` | The wizard's "Custom" collector list shows the new id; no change by this item. |

## Honest limits and what is not verified

- No live host was read. Every Windows API fact comes from Microsoft pages read on 2026-12-08 (`research/C-service-state-primary.md`).
- The cost of one round is unmeasured; "about 1 ms" is a target. The CI limits (4,000 bytes, 40 allocations) are ceilings I set from the shapes in the existing table (a 12-row block of about 40 bytes each); the builder sets the row at about twice the measured figure and below the ceiling.
- The read shape is fixed (one status query per watched service per round; the installed names are listed at start, on "does not exist" and every 30 minutes). Whether a single listing per round would be cheaper is unmeasured; P-03 only measures the chosen shape and reports it.
- The Salt allow-list drift is a finding from reading two files; whether the module is used live with these names is not verified.
- File names for the lane component (P-11) are not verified until the prototype exists.

## Owner answer 2026-12-08

D-1 A recorded. Nothing in any packet changes (they were written for A). The merge gate on P-01 now covers D-2 to D-4 only.

