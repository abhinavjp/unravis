# P-18 More than 8 computers: batches with a plain note; old pulled copies

> **DEFERRED LAST (owner order, 8 Dec 2026). Release label: later. This note overrides the Release and Wave fields below.** The owner's main flow is: the RC agent reaches the Salt master, the master reaches the minion, and the minion reaches that server's own Unravis. There is no common (central) Unravis for now. This packet belongs to the central flow (one PC Unravis copying Blackbox files from many servers, its saved-computer screens, the pull scheduler or keep-up-to-date), so it is NOT built in rc.84 or rc.85 and nothing in rc.84 or rc.85 waits for it. The rest of this packet is unchanged and is built only when the owner re-opens the central flow. Owner answers already given: D-2 (any server can be selected, no restriction; still no remote write without his typed message) and D-8 A (low priority and a short pause for scheduled copies only, after the security review approves the command).

Item folder: `.forge/bl-1010-central-pull/` (spec.md, decisions.md, context.md). Wave: W1 step 6 (UI, after P-15 and P-17). Risk: medium. Release: rc.85. Covers REQ-038, REQ-064, REQ-008, REQ-087. Needs prototype approval and the BL-1009 batch planner and doors.

## Outcome

When more than 8 computers are chosen for a case, the "Use in this case" step says "N computers are added 8 at a time, because a case reads 8 sources" and adds them in batches; none is dropped silently. The saved-servers panel offers the confirmed removal of old time-stamped pulled copies (D-7), saying how many list entries go, that the list entries cannot be brought back, and how many saved cases use a copy by name; a copy a case uses stays unless the owner ticks it.

## Write scope

- `web/src/components/servers/UseTimeline.svelte` (batch loop and sentence; after P-17)
- `web/src/components/servers/SavedServers.svelte` (old copies line)
- `web/src/lib/serversTimeline.ts` (the helper `addTimelineInBatches`, chunk of 8; after P-17)
- `web/src/lib/copy/serversKeepCopy.ts` (the new sentences of this packet; the file P-15 creates)
- `web/tests/serversBatches.test.cjs` (new)
- `web/tests/serversOldCopies.test.cjs` (new)
- `tools/e2e/specs/servers-batches.spec.ts` (new)

## Must not change

- Any file outside `## Write scope`.
- The approved prototype (`docs/prototypes/servers-keep-current/`): the build matches it or lists each deviation (`## Deviations` in the PR; build-fidelity gate).
- Anything the screen did before: every control of `ServersPage` and the Blackbox status pop-up keeps working (KNOWN-CONFUSIONS 2026-12-07).
- Words: no "minion", "job", "origin", "scrub" or "machine" on the first view (REQ-063).
- The 8-source cap logic of the tracing route (`tracingMaxSources` in `internal/server/tracing.go:27`, BL-020; on the screen side `MAX_EXPLICIT_SOURCES` in `web/src/lib/tracing/sources.ts:121`, and `maxSources` in `web/src/lib/appState.svelte.ts` and `web/src/lib/types.ts`) and the BL-1009 batch planner and doors: this packet only calls them.
- Any Go file (this packet is UI only).

## Changes

1. Chunk the chosen groups by 8 in the order shown with `addTimelineInBatches` (new), which calls the existing `addTimeline` for each chunk; show progress "batch 2 of 4".
2. If the case already holds sources, count them: the sentence uses the room that is left, not 8 (UNVERIFIED how the case reports its source count: `grep -rn 'MAX_EXPLICIT_SOURCES' web/src` finds it in `web/src/lib/tracing/sources.ts`).
3. Old copies: count entries whose name contains `(pulled `; a "Remove old pulled copies" button with a confirm dialog that says: how many list entries are removed, that files already copied stay on this PC, that the list entries cannot be brought back, and how many saved cases use a copy by name. A copy that a saved case names is skipped unless the owner ticks it (REQ-087). The removal uses the existing `DELETE /api/blackbox/{id}` (`blackboxApi.forget`, `web/src/lib/blackbox.ts:542`). How the screen learns which cases name a copy is UNVERIFIED (`grep -rn 'blackbox' web/src/lib/cases.ts web/src/lib/caseUse*.ts`); if it cannot without a new route, stop and open a backend packet instead of editing Go here.
4. Ownership: the batch READER (reading 8 sources per call by name) is BL-1009's (P-15 planner, P-16 doors); this packet must not build a second reader. If BL-1009 P-16 is not merged, this packet is not started.

## Proof

- Real data path: the spec uses 12 fake pulled groups. Live: P-21 step 8 with the 27 real computers once enough are pulled.

## Depends on

prototype BL-1011 approval (P-04) and its contract file. Approved when `docs/prototypes/registry.json` lists a screen with `"slug": "servers-keep-current"` and the file `docs/prototypes/contracts/servers-keep-current.md` exists. If either is missing, stop and do not build. Also P-15 (`serversKeepCopy.ts`), P-17 (`UseTimeline.svelte`, `serversTimeline.ts`), BL-1009 P-15 and BL-1009 P-16 (batch planner and batch doors). Needs `decisions.md` D-1 and D-7 Status answered; if D-7 is still open, build A and say so in the PR. No lane place (SHARED-RULES R1).

## Eval

1. Scope check: `git diff --name-only $BASE..HEAD | grep -vxF -f <(sed -n '/^## Write scope/,/^## Must not/s/^- `\([^`]*\)`.*/\1/p' .forge/bl-1010-central-pull/packets/P-18-*.md) | wc -l` prints 0 (`$BASE` = the `Base: <sha>` of the first commit, SHARED-RULES R3).
2. `node web/tests/serversBatches.test.cjs` exits 0 and `grep -c "test('" web/tests/serversBatches.test.cjs` prints 5 (created here: 8 gives no note, 9 gives a note and two batches, 27 gives four batches, 0 gives nothing, a case with room for 3 gives batches of 3).
3. `node web/tests/serversOldCopies.test.cjs` exits 0 and `grep -c "test('" web/tests/serversOldCopies.test.cjs` prints 3 (created here: the confirm text holds the count and "cannot be", a case-named copy is skipped unless ticked, files-stay sentence present).
4. `cd tools/e2e && npx playwright test specs/servers-batches.spec.ts` exits 0 and `grep -c "test('BL-1010" specs/servers-batches.spec.ts` prints 3 (batches note, old copies confirm, case-named copy kept) with every title starting `BL-1010` (run from `tools/e2e`).
5. `grep -c 'addTimelineInBatches' web/src/lib/serversTimeline.ts` is at least 1 (it is 0 before this packet), and the cap code is untouched: `git diff --name-only $BASE..HEAD -- internal/server/tracing.go internal/server/tracing_audit.go web/src/lib/tracing/sources.ts web/src/lib/appState.svelte.ts web/src/lib/types.ts | wc -l` prints 0, and `grep -c 'MAX_EXPLICIT_SOURCES = 8' web/src/lib/tracing/sources.ts` prints 1 (checked on this tree: it is 1 today).
6. `git diff --name-only $BASE..HEAD | grep -c '^internal/'` prints 0 (a UI-only packet; no Go changed).
7. `node tools/prototypes/fidelity-gate.mjs --gate servers-keep-current --built <url of the built app> --out <dir>` then `... --check-verdicts` exits 0 (flags as in the header of `tools/prototypes/fidelity-gate.mjs`).
8. `cd web && npm run check` exits 0 and `cd web && npm test` exits 0.
9. `node tools/completeness/check.mjs --mode pr --base $BASE --head HEAD` exits 0 (R1: entry point, click path, named test containing the item id, live tag).
10. `bash tools/ci/prepush.sh` ends with the line `ready to push` (exit 0).

## Parity

- CLI: `unravis servers list` (the computers the sentence counts).
- MCP: `servers_list`.
- Code mode: `unravis.servers_list`.
- Eval: the batch reader's own CLI, MCP and Code mode lines belong to BL-1009 (P-15, P-16); the PR section for this packet says `no: a screen sentence and a loop over an existing add, no new door needed`.
