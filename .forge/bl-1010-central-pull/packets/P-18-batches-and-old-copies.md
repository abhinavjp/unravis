# P-18 More than 8 computers: batches with a plain note; old pulled copies

Wave: W1.U2 (UI, after P-15 and P-17). Risk: medium. Release: rc.85. Covers REQ-038, REQ-064, REQ-008. Needs prototype approval and the BL-1009 batch reader.

## Outcome

When more than 8 computers are chosen for a case, the "Use in this case" step says "N computers are added 8 at a time, because a case reads 8 sources" and adds them in batches; none is dropped silently. The saved-servers panel offers the confirmed removal of old time-stamped pulled copies (D-7).

## Write scope

- `web/src/components/servers/UseTimeline.svelte` (batch loop and sentence; after P-17)
- `web/src/components/servers/SavedServers.svelte` (old copies line)
- `web/src/lib/serversTimeline.ts` (batching helper: chunk of 8; after P-17)
- `web/src/lib/copy/serversCopy.ts` (the new sentences; after P-15)
- `web/tests/serversBatches.test.cjs` (new)
- `tools/e2e/specs/servers-batches.spec.ts` (new)

## Must not change

- Any file outside `## Write scope`.
- The approved prototype (`docs/prototypes/servers-keep-current/`): the build matches it or lists each deviation (`## Deviations` in the PR; build-fidelity gate).
- Anything the screen did before: every control of `ServersPage` and the Blackbox status pop-up keeps working (KNOWN-CONFUSIONS 2026-12-07).
- Words: no "minion", "job", "origin" or "scrub" on the first view (REQ-063).
- The 8-source cap logic of the tracing route (`tracingMaxSources`, BL-020) and the BL-1009 batch reader: this packet only calls them.

## Changes

1. Chunk the chosen groups by 8 in the order shown; add each chunk with the existing `addTimeline`; show progress "batch 2 of 4".
2. If the case already holds sources, count them: the sentence uses the room that is left, not 8 (UNVERIFIED how the case reports its source count: `grep -n 'MAX_EXPLICIT_SOURCES' web/src -r`).
3. Old copies: count entries whose name contains `(pulled `; a Remove button with a confirm dialog that names the count; uses the existing Blackbox remove route.
4. Ownership: the batch READER (reading 8 sources per call by name) is BL-1009's packet; this packet must not build a second reader. If BL-1009's reader is not merged, this packet is not started.

## Proof

- Real data path: the spec uses 12 fake pulled groups. Live: P-21 step 8 with the 27 real machines once enough are pulled.

## Depends on

prototype BL-1011 approval (P-04) and its contract file, P-15, P-17, the BL-1009 batch reader packet (id set by that groomer).

## Eval

1. `node web/tests/serversBatches.test.cjs` exits 0 with cases 8 (no note), 9 (note, two batches), 27 (four batches), 0.
2. `npx playwright test tools/e2e/specs/servers-batches.spec.ts` passes under 90 seconds; titles contain `BL-1010`.
3. `grep -c 'batch' web/src/lib/serversTimeline.ts` is at least 2 and `grep -rn 'tracingMaxSources' web/src | wc -l` equals its count on `origin/develop` (the cap code is untouched).
4. `git diff origin/develop --stat -- internal | wc -l` is 0 (a UI-only packet; no Go changed).
5. `node tools/prototypes/fidelity-gate.mjs --gate servers-keep-current --built <url of the built app> --out <dir>` then `... --check-verdicts` exits 0 (flags as in the header of `tools/prototypes/fidelity-gate.mjs`).
6. `cd web && npm run check` exits 0 and `cd web && npm test` exits 0.
7. `node tools/completeness/check.mjs --mode pr --base origin/develop --head HEAD` exits 0 (R1: entry point, click path, named test containing the item id, live tag).
8. `bash tools/ci/prepush.sh` ends with the line `ready to push` (exit 0).

## Parity

- CLI: `unravis servers list` (the machines the sentence counts).
- MCP: `servers_list`.
- Code mode: `unravis.servers_list`.
- Eval: the batch reader's own CLI, MCP and Code mode lines belong to BL-1009; this packet adds `no new capability: a screen sentence and a loop over an existing add`.
