# Shared rules for the whole RC Agent package (BL-1002 to BL-1012)

Written after the first goldfish round (reviews/R1-*.md). Updated 2026-12-08 after the owner's answers (see `REPLAN-2026-12-08.md`): R1 lanes D and K, R2, R6 and the new R10 changed. These rules override a packet that says otherwise. A packet that depends on one of them says "SHARED-RULES R<n>".

## R1. One merge lane per hot file (no two packets of different items edit the same file at the same time)

Packets from different items that edit the same file are put in a line. A packet starts only when the packet before it in its lane is merged to develop (it rebases on develop first). The lane order below is final. Items not named in a lane never touch those files.

| Lane | Files (summary) | Order, first to last |
|---|---|---|
| S series route | `internal/server/blackbox_series*.go`, `blackbox_series_test.go`, `internal/clicore/schemas/blackbox.series.json`, `internal/blackbox/sample.go` | BL-1002 P-01 → BL-1002 P-04 → BL-1003 P-02 → BL-1003 P-03 → BL-1004 P-01 → BL-1004 P-02 → BL-1008 P-01 → BL-1008 P-04 → BL-1008 P-13 → BL-1009 P-11 → BL-1012 P-02 → BL-1009 P-13 |
| D doors | `internal/mcp/blackbox.go`, `internal/mcp/ops.go`, `internal/mcp/outputschema.go`, `internal/clicore/cmdtree/blackbox_reads.go`, `internal/clicore/cmdtree/ops_blackbox.go`, `internal/clioffline/blackbox_window.go`, `tools/salt/_modules/unravis.py` and its test | BL-1002 P-03 → BL-1004 P-02 → BL-1005 P-02 → BL-1005 P-03 → BL-1008 P-05 → BL-1008 P-13 → BL-1008 P-07 → BL-1009 P-09 → BL-1009 P-10 → BL-1009 P-12 → BL-1012 P-03 → BL-1012 P-04 → BL-1012 P-05 → BL-1012 P-07 → BL-1009 P-14 → BL-1009 P-17 (last of rc.84). Then, rc.85: BL-1006 P-10 → BL-1006 P-11 (the doors for the source manager; P-11 does the rc.85 bump, R2), and BL-1010 P-02 (deferred last, bumps after). Note: P-17 folds every contract fragment, so it also waits for every other packet that writes a fragment (the fixed list of 18 writers is in BL-1009 P-17 `## Depends on`; BL-1010 P-02 is no longer one of them because it is deferred last). |
| C coverage | `internal/mcp/blackbox_coverage.go`, `blackbox_recid.go`, `ops_coverage.go`, `schemas/ops.coverage.json`, `docs/blackbox/COVERAGE-MATRIX.md` | BL-1005 P-01 → BL-1005 P-01b → BL-1005 P-02 → BL-1005 P-03 → BL-1005 P-05 → BL-1005 P-06 → BL-1008 P-06 → BL-1008 P-09 |
| K clicap matrix and parity | `internal/clicap/matrix.go` + test, `internal/server/testdata/parity-routes.txt`, `internal/capabilities/drift_test.go`, `internal/clisrv/sources_import.go` | `matrix.go`, `matrix_test.go`, `drift_test.go`: BL-1006 P-02 → BL-1007 P-13 → BL-1007 P-15 → BL-1010 P-14 → BL-1010 P-22 (the last two are deferred last; the old BL-1007 P-03 is held). `sources_import.go`: BL-1006 P-02 → BL-1010 P-13 (deferred last). (BL-1006 P-02 first needs BL-1010 P-06, the actor helper, which stays in rc.85; P-06 has no file in this lane.) `parity-routes.txt` is append-only, see R1b |
| U web screens (all rc.85, all after BL-1011 approval) | `web/src/components/BlackboxCharts.svelte`, `web/src/lib/blackboxSeries.ts`, `web/src/lib/tracing/bbLanes.ts`, `copy/bbLanesCopy.ts`, `web/src/lib/blackbox.ts`, `BlackboxPanel.svelte`, `BlackboxStatusDialog.svelte`, `ConnectionsPage.svelte` (`registry.json` and `entrypoints.json` additions are append-only, R1b) | by item: BL-1002 → BL-1003 → BL-1004 → BL-1005 → BL-1006 → BL-1007 → BL-1008 → BL-1009 → BL-1010 (inside an item, its own packet order). BL-1007's lane U packet is now P-17 (the held P-05 is not built); BL-1010's (P-15) is deferred last. |

## R1b. Append-only files are not lanes

These files only ever get one-line or one-entry additions: `docs/ui/entrypoints.json`, `docs/ui/BACKEND-ONLY.md`, `internal/server/testdata/parity-routes.txt`, `tools/release/partial-groups.txt`, `docs/prototypes/registry.json`, `docs/BACKLOG.md`. A packet that only adds its own lines waits for nobody: it rebases on develop, keeps both sides on a conflict, and re-runs the check. Packets must not claim to be "first" in them. A screen packet that edits other lines of `entrypoints.json` (not an addition) is a lane U packet. BL-1002 does not edit `internal/blackbox/sample.go` (that file in lane S belongs to BL-1008 P-01).

If a packet needs a file that is in a lane but the lane lists no packet of its item, it adds that file to its Write scope AND names its place in the lane in `## Depends on`.

## R2. The contract version is bumped exactly once for rc.84, by BL-1009 P-17

- Only BL-1009 P-17 edits `ContractVersion` in `internal/mcp/contract.go`. It is the last packet of the rc.84 doors work and writes the next number after the one in `contract.go` on develop at that moment (today 9, so 10). Evals say "ContractVersion is one higher than `git show origin/develop:internal/mcp/contract.go` had when the packet started", never a fixed number.
- Every other packet that adds or changes a tool, field, group or CLI verb writes a fragment `docs/mcp/contract-fragments/<BL id>-<packet>.md` (plain text, what changed and why) and regenerates the goldens it needs. P-17 folds all fragments into `docs/mcp/CHANGELOG.md` under the new `## Contract <n>` heading and deletes them.
- Generated files (`capabilities.json`, `llms.txt`, `docs/llms.txt`, `unravis.d.ts`, goldens) are never merged by hand: on a conflict the builder re-runs the generator named in the packet. A packet that regenerates such a file lists it in its Write scope.
- Items shipped later do their own bump after rc.84 is on develop, with the same relative rule: in rc.85 BL-1006 P-11 (the help for the open-source rule), BL-1007 (UNVERIFIED whether the switch changes a tool field: P-10 decides, most likely none) and, deferred last, BL-1010 P-02. Since 2026-12-08 BL-1009 P-17 waits for 18 fragment writers (BL-1010 P-02 is no longer one).

## R3. "Only the write scope changed" evals use a base the builder records

The packet eval is `git diff --name-only $BASE..HEAD` lists only paths from the Write scope, where `$BASE` is the commit the builder branched from (the builder writes it into the packet's first commit message as `Base: <sha>`). Never `origin/develop` (that includes packets merged since, or stacked parents). Stacked packets use the parent's tip as `$BASE`.

## R4. Packets are standalone; evals name what exists or what the packet creates

- A test name in an Eval is either already in the tree (grep proof given) or created by this packet (say "created here"). A count eval says what it counts and how.
- A packet whose tests need something a later packet adds (for example matrix rows) moves that part into itself or swaps the order. No packet may depend on a later step.
- Parity rows and matrix rows (`parity-routes.txt`, `clicap` matrix, `drift_test.go`) are added by the packet that adds the route or verb, in the same packet. The "changing commands" set is counted in ONE place, `internal/capabilities/drift_test.go`; items write "adds N changing commands" and the lane K order above keeps the number consistent.

## R5. The coverage `services` row belongs to BL-1005

BL-1005 P-01/P-02 always list all seven kinds; a kind with no recorded line shows "Not recorded". BL-1008 P-06 only adds the data side (the group name and the presence rule the coverage package reads) and a test; it never edits the kinds list or the "only when a point exists" rule. If the two texts disagree, BL-1005's rule wins.

## R6. Release split

Updated 2026-12-08: there is a third label, **deferred last** (script value `later`), for everything that needs ONE central Unravis that reaches many servers (the owner's new main flow is RC agent, Salt master, Salt minion, that server's own Unravis, with no common Unravis for now). Nothing in rc.84 or rc.85 waits for a deferred-last packet (the script checks this). Superseded packets are `held` (not built, no edges). BL-1007 is rc.85 or later and never rc.84.

rc.84 = all backend and door packets (W0) of BL-1002 to BL-1005, BL-1008, BL-1009, BL-1012, the BL-1004 security review record, docs and prototypes for BL-1011. rc.85 = everything that needs BL-1011 prototype approval (screens, lanes), BL-1006/1007 builds (they also need the Opus security reviews), and BL-1010 P-06 (the audit actor helper, which BL-1006 P-02 needs). The rest of BL-1010 is deferred last. Feature-group items that span both (BL-1008, BL-1002, BL-1003) need `tools/completeness` partial-group allowance for rc.84, added by the packet that makes rc.84 release-ready (`docs/ci/COMPLETENESS-GATES.md`); the packet lists the exact line.

## R7. Live reads and remote writes

Any packet step that reads a remote server says `LIVE:` with the host and exact read; it never is the only eval. Remote writes (installing a recorder, changing settings on a server) need nachi's own typed message; a packet states "the owner types this himself" and never plans it for the agent. Credentials, tokens and customer data never appear in a packet or a fixture.

## R9. Fidelity gate on the shared status screen

Packets that touch files matched by the `builtGlobs` of the registry screen `blackbox-status` (BL-1004 P-06/P-07, BL-1005 P-10) carry either the re-attest step (about 50 minutes) or a `Fidelity-Waiver:` line from the owner in `## Depends on`. The BL-1011 round decides whether a screen gets its own gate slug.

## R8. BACKLOG ticks

Only the W2 live-proof packet of an item ticks BACKLOG items, and only for what the live read proved. Ticks go in a small separate PR per item to avoid conflicts; on a conflict keep both sides (union).

## R10. One PC, one Unravis, until the owner decides otherwise (added 2026-12-08)

Several live-proof packets (BL-1002 P-05 and P-11, BL-1003 P-01 and P-10, BL-1004 P-04 and P-08, BL-1005 P-11, BL-1008 P-12, BL-1009 P-01 and P-19, BL-1012 P-08) read a saved Blackbox named like the host with `--host`, on the PC that runs the packet, and have a "pulled copy" fallback. With no common Unravis, the same proof is made on the server's own Unravis, reached through the Salt master and minion (the RC agent's path), or on the owner's PC against a pulled copy when he allows it. A packet keeps its proof text; the builder who runs it on the day says which of the two paths was used and never reports the other as verified. No packet starts a pull or a scheduler (deferred last). Remote writes still need the owner's own typed message (R7).
