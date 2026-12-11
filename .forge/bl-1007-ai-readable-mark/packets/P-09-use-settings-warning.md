# P-09 use-settings-warning

> **HELD 2026-12-08 (owner answered BL-1007 D-1 B).** This packet was written for the A design (a prepared command, no switch in the window). It is superseded by the B plan (P-10 to P-20) and is NOT built. It stays here for reference: P-10 decides what carries over, and P-13 and P-16 carry over the read helper, the read route and the web library. It has no place in the dependency graph.

Item folder: `.forge/bl-1007-ai-readable-mark/` (spec.md, decisions.md, context.md). Run every Eval in Git Bash from the repository root, except lines starting `powershell`.

Wave W1, after P-04 (the helper `useSettingsWarning` and its sentence) and the owner's approval of the prototype (BL-1011); before P-05 so that the fidelity gate of P-05 sees this state. Release: rc.85. Risk low. Credentials: none (it shows a warning; it changes no saved connection and no mark). Added after review CLU-12 (new packet, next free number).

## Outcome

Before a person saves changed settings of a saved MongoDB connection that is allowed for the AI agent, the Use settings form shows: "The AI agent can read this connection. Saving changes blocks it until an administrator allows it again." (REQ-022). The warning reads the allowed state from the one-read route (REQ-014); when that read fails or is not available it shows nothing and blocks nothing.

## Write scope

- `web/src/components/ConnectionsDrawer.svelte` (the saved-card "Use settings" path only; `loadRecent` in `web/src/lib/appState.svelte.ts:1128` sets `savedConnectionId`, which is the id the warning looks up; no edit of that file)

## Must not change

`web/src/lib/appState.svelte.ts`, `web/src/lib/aiReadable.ts` and the copy file (P-04's), `ConnectionsPage.svelte` and `SourcePopover.svelte` (P-05's), the save and Forget behaviour, any Go file (no flag is added to `GET /api/connections/recent`: a keeper read on every list would break the read budget of REQ-014), `web/dist`.

## Changes

1. When the drawer shows the form for a saved connection (`conn.savedConnectionId` set) it calls the P-04 client once (not more than once in 5 seconds, no timer) and passes the rows to `useSettingsWarning(rows, id)`.
2. If the helper returns a sentence, the form shows it in a status line above Save (text only, no `{@html}`); Save stays enabled, because the person may still want to change the settings.
3. If the read fails, answers `wait`, or the route is not available (no key keeper, demo), nothing is shown and Save is unchanged.
4. The warning disappears when the form is closed or another connection is chosen.

## Proof

The node tests of P-04 still pass; `UIT-BL1007-17` in P-06 proves the warning on the finished screen (MOCK; the real state is in P-08).

## Depends on

P-04; prototype approval (the contract file `docs/prototypes/contracts/bl-1007-ai-readable.md` exists). Lane place (SHARED-RULES R1): none; `ConnectionsDrawer.svelte` is in no lane (checked by `grep -ln "ConnectionsDrawer" .forge/*/packets/*.md`: only BL-1006 P-04 names it, in its Must not change).

## Eval

1. `npm --prefix web run check` exits 0, and `node --test --test-reporter=tap web/tests/ai-readable.test.cjs | grep -c '^ok '` prints 13.
2. `grep -c "useSettingsWarning" web/src/components/ConnectionsDrawer.svelte` is at least 1, and `grep -c "{@html\|setInterval\|setTimeout" web/src/components/ConnectionsDrawer.svelte` prints the same number as `git show $BASE:web/src/components/ConnectionsDrawer.svelte | grep -c "{@html\|setInterval\|setTimeout"` (this packet adds none).
3. `cd tools/e2e && npx playwright test specs/ui-connect-mongo.spec.ts specs/sources-limit.spec.ts` exits 0 (Use settings and Forget still work, REQ-017).
4. `git diff --name-only $BASE..HEAD` prints exactly one line, `web/src/components/ConnectionsDrawer.svelte` (`$BASE` = the `Base: <sha>` line of this packet's first commit, P-04's tip: SHARED-RULES R3).

## Parity

- CLI: `unravis sources ai-readable list` (the state the warning reads; the CLI shows the same rows).
- MCP: `no: the mark grants an AI access, so the AI it grants must not be able to set it.`
- Code mode: `no: the mark grants an AI access, so the AI it grants must not be able to set it.`
- Eval: Eval 1 and `UIT-BL1007-17` (P-06). The warning is read only; no door code changes.
