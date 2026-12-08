# BL-1008 Service state recorder: plan

**Mode: detailed.** Deciding factor: the item crosses eight Go packages (recorder, dashboard server, MCP, CLI, file reader, settings CLI, Salt module, generated manifest), adds a native Windows read that has never run on a live host, changes what the AI-facing file reader may print (D-5), and ends in a UI lane that must wait for a prototype. Twelve small packets with real edges keep every builder to a handful of files and let five of them run at the same time.

Releases: W0 (backend, doors, docs) targets **rc.84**. W1 (the lane) targets **rc.85** after the owner approves the prototype in the BL-1011 round. W2 (live proof) follows each build.

## Packets

| Packet | Name | Wave | Release | Risk | Builder size |
|---|---|---|---|---|---|
| P-01 | model, settings and privacy test | W0 step 1 | rc.84 | low | 6 files |
| P-02 | group, Windows reader, catalogue entry, footprint row | W0 step 2 | rc.84 | medium | 9 files |
| P-04 | series group and change list (shared server code) | W0 step 2 | rc.84 | medium | 4 files |
| P-07 | file reader group, names through it, Salt allow-list | W0 step 2 | rc.84 | high | 7 files |
| P-08 | `config set services.watch add\|remove` | W0 step 2 | rc.84 | medium | 4 files |
| P-09 | documentation | W0 step 2 | rc.84 | low | 3 files |
| P-03 | footprint evidence (throttle markers, size cap, benchmark, doc) | W0 step 3 | rc.84 | low | 4 files |
| P-05 | MCP, CLI and Code mode doors (group, change list) | W0 step 3 | rc.84 | medium | 9 files |
| P-06 | coverage type `services` | W0 step 3 | rc.84 | low | 6 files |
| P-10 | contract section, version bump, regenerated manifest and typings | W0 step 4 | rc.84 | low | 7 files |
| P-11 | "Service state" lane in the charts | W1 | rc.85 | medium | 8 files |
| P-12 | live proof on a real host | W2 | rc.84 then rc.85 | medium | 2 docs |

The "steps" inside W0 exist only because packets in one step must not share a path; every packet in a step can start the moment its dependencies are merged.

## Dependency edges (real ones only)

```
P-01 -> P-02 -> P-03
P-01 -> P-04 -> P-05 -> P-10
P-01 -> P-07 -> P-06 -> P-10
P-04 -> P-06
P-05 -> P-10
P-01 -> P-08
P-01 -> P-09
P-02, P-04, P-05, P-06, P-07, P-10 -> P-12 (steps 1 to 6)
prototype BL-1011 approval + P-04 + P-05 + P-10 -> P-11 -> P-12 (step 7)
```

Why each edge is real: P-02, P-04, P-07, P-08 and P-09 need the `Sample.Services` type and the safe-name rule from P-01. P-03 tests the group P-02 registers. P-05 and P-06 read the answer P-04 builds; P-06 also needs P-07's presence rule because `ops coverage` finds data types through it. P-10 regenerates files that hold the texts of P-05, P-06 and P-07, so it goes last.

Same-step write paths were checked: no file appears in two packets of the same step (the shared files `sample.go`, `config.go`, `groups.go`, `catalogue.go`, `budget_pergroup_test.go`, `mcp/blackbox.go`, `mcp/blackbox_coverage.go`, `ops_blackbox.go`, `configchange.go`, `contract.go`, the generated files each belong to exactly one packet).

## Wave and what can start now

- **Start now (W0 step 1):** P-01. Owner decisions D-1 to D-4 are needed before P-01 is *merged*, not before it starts; the builder writes for the recommended answers and the packet says what changes otherwise.
- **After P-01:** P-02, P-04, P-07, P-08, P-09 in parallel (five builders).
- **After those:** P-03, P-05, P-06 in parallel, then P-10.
- **Hub or local delegation:** per `~/.claude/runner-hub.md` and `~/.claude/model-allocation.md`: Sonnet at medium effort for P-01, P-02, P-04, P-05, P-06, P-08, P-10; Haiku for P-09 and the mechanical lists of P-03; P-07 gets Sonnet at high effort with a fresh Sonnet reviewer (it changes what the AI reader prints; Opus review only if the reviewer finds a rights or privacy issue). P-02 and P-07 include Windows-only code: the builder must run on a Windows machine (this PC) and run `GOOS=windows go vet`.

## Live-proof steps and who does them (W2, P-12)

| Step | Who | Needs |
|---|---|---|
| 1 to 3, 6: install, read `config show`, read the series and coverage on BG-SRV-UK-01 | the RC slot or the owner's normal update path; reads are read-only | the build installed on UK-01 |
| 4: the recorder's own CPU with the group off and on | owner or the person with host access | none beyond reads; if a Go toolchain is not on UK-01, use the status page figures |
| 5: stop and start one low-risk watched service and read the two changes | **the owner or a host administrator, on his typed go** (no remote write is planned by this item; no Salt state or remote tool verb is added) | a test service or a time the owner picks |
| 7: the lane against a real recording | the builder of P-11 and a fresh reviewer | P-11 merged and installed |

## Proposed `docs/BACKLOG.md` edits (for the coordinator; this groom does not edit the file)

1. On BL-1008 add fields: `Group: blackbox-services; Path: CLI: unravis blackbox series --group services (lane: Home > More > Blackbox > (a Blackbox) > What happened > Windows services); Test: tools/e2e/specs/bb-services-lane.spec.ts`. Keep the tag `backend + UI` so it is not ticked before the lane and the live read.
2. New item **BL-1008a** [Should, backend] "Salt module group allow-list drift: `counters`, `queries`, `sessions`, `waiting` are not reader group names (`tools/salt/_modules/unravis.py:33` vs `internal/clioffline/blackbox_group.go:32`); decide with the BL-990/991 thread whether to remove them; P-07 adds a test that stops new drift."
3. New item **BL-1008b** [Could, deferred, needs the owner's go] "Exact change time and crash count from the Service Control Manager events (7034 count, 7036 time): needs a new allow-list design because those events carry the service name in text and the `events` group stores numbers only (`internal/blackbox/events.go:12`)."
4. New item **BL-1008c** [Could, deferred] "Wildcard names for owner-added services (D-2 option B)." Only if the owner asks.
5. Under the tag rule `docs/BACKLOG.md:18`: the backend slices are `backend only` until P-11 and P-12 step 7 pass; do not tick before.

## Release train risk (needs the coordinator or the owner)

`tools/release/check-feature-groups.mjs` stops a promote when a feature group is only partly merged (backend merged, UI not). BL-1008 ships backend in rc.84 and the lane in rc.85. Three ways through, in order of preference:

1. Ship the lane in the same release (rc.85 for everything) if the owner approves the prototype soon enough; no gate problem.
2. Put a dated allowance line in `tools/release/partial-groups.txt` for group `blackbox-services` with the reason "recorder and doors shipped; lane waits for the prototype" and an expiry at the rc.85 date (the file says to finish or flag instead of renewing).
3. A flag: not recommended. The group is on by default by design; an off-by-default flag would change what the owner tests on the first live run.

Option 2 matches what other groups did (see the lines in that file).

## Overlaps with other grooming items (shared paths, merge order)

| Other item | Shared path | Rule |
|---|---|---|
| BL-1005 coverage screen | `internal/mcp/blackbox_coverage.go`, `internal/clicore/cmdtree/ops_coverage.go`, contract section | P-06 adds only the `services` line; whichever merges second rebases and keeps both. Coverage fix for stale `events` is theirs. |
| BL-1009 roll-ups, `resolution` argument | `internal/mcp/blackbox.go`, `internal/server/blackbox_series.go`, `tools/salt/_modules/unravis.py`, `contract.go`, generated files | Roll-ups must include the `services` numbers only as min, max (state) and last (restarts); a mean of a state number means nothing. Tell the BL-1009 groomer: services lines are `state` unit, roll up with min, max and last, never average. Contract numbers are taken in merge order. |
| BL-1011 prototypes | the lane look | The prototype brief is the "waits for prototype" list in `decisions.md` plus REQ-019 to REQ-021. |
| BL-1012 ranked answers | `ops_blackbox`, series | "What rose first" must treat a service state change (a drop from 4 to 1) as a deviation: the list of deviations reads `serviceChanges` (it needs no new collector). |
| BL-690 catalogue, BL-746 wizard | `catalogue.go` | The wizard's "Custom" collector list shows the new id; no change by this item. |

## Honest limits and what is not verified

- No live host was read. Every Windows API fact comes from Microsoft pages read on 2026-12-08 (`research/C-service-state-primary.md`).
- The cost of one round is unmeasured; "about 1 ms" is a target. The CI limits (4,000 bytes, 40 allocations) are ceilings I set from the shapes in the existing table (a 12-row block of about 40 bytes each); the builder sets the row at about twice the measured figure and below the ceiling.
- Which read shape is cheaper (a query per watched service, or one listing of all services) is unmeasured; P-02 and P-03 decide with the benchmark.
- The Salt allow-list drift is a finding from reading two files; whether the module is used live with these names is not verified.
- File names for the lane component (P-11) are not verified until the prototype exists.
