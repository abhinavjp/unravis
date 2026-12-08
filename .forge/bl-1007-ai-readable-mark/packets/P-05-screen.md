# P-05 screen

> **HELD 2026-12-08 (owner answered BL-1007 D-1 B).** This packet was written for the A design (a prepared command, no switch in the window). It is superseded by the B plan (P-10 to P-20) and is NOT built. It stays here for reference: P-10 decides what carries over, and P-13 and P-16 carry over the read helper, the read route and the web library. It has no place in the dependency graph.

Item folder: `.forge/bl-1007-ai-readable-mark/` (spec.md, decisions.md, context.md). Run every Eval in Git Bash from the repository root, except lines starting `powershell`.

Wave W1, after P-04, P-09 (the warning inside Use settings, so the fidelity gate of this packet sees every state), after BL-1006 P-04 (both edit `ConnectionsPage.svelte`) and after P-03 (the `entrypoints.json` line) and after the owner approves the prototype (BL-1011). Release: rc.85. Risk medium. Shows a security policy; in the P-07 review. Passes the hard build-fidelity gate.

## Outcome

The approved screen on the Connections page and the source popover: the chip on each saved MongoDB row, the "Let the AI agent read this" panel with the three-step handoff, "Copy the command" and "Copy N commands", "Take this away", the "I ran it" check, every state of REQ-003, the age words and the audit line. No control in it changes a mark.

## Write scope

- `web/src/components/sources/AiReadablePanel.svelte` (new)
- `web/src/components/sources/AiReadableChip.svelte` (new)
- `web/src/components/sources/ConnectionsPage.svelte` (a chip and a button on each MongoDB row; nothing removed)
- `web/src/components/SourcePopover.svelte` (the chip on the row of an open MongoDB source)
- `docs/ui/entrypoints.json` (adds the `ui` click path to the line P-03 wrote for `GET /api/keeper/ai-readable`; the click path is the one of the approved prototype)
- `docs/prototypes/fidelity/bl-1007-ai-readable.packets.json` (the ledger: every work packet of the screen with its `hubJob` id; shape in `docs/prototypes/fidelity/PACKET-TEMPLATE.md`)
- `docs/prototypes/fidelity/bl-1007-ai-readable.attest.json` (written by `attest.mjs`)

## Must not change

`web/src/lib/aiReadable.ts` and the copy file (P-04's; changes go back to P-04), `web/src/components/ConnectionsDrawer.svelte` (P-09's), `docs/prototypes/registry.json` (read only), `web/dist` (the integrator rebuilds from a clean install), Use settings, Forget, Test, the SQL rows, the keeper card, the 40-connection count, the Blackbox fix buttons (REQ-017), the guard test, any Go file.

## Changes

1. Read the contract `docs/prototypes/contracts/bl-1007-ai-readable.md` and the registry entry for the slug `bl-1007-ai-readable` (its `builtGlobs` must match the write scope above; if the entry is missing, stop). Build exactly the approved prototype; every sentence comes from `aiReadableCopy.ts`.
2. Open the panel from a button on the row (path from home: the Connections page, then the row). Focus moves into the panel; Esc closes it and focus returns to the row.
3. State comes from one GET on open, on Refresh and on "I ran it" (never more than once in 5 seconds; no timer). While the read runs the screen shows the loading state. A `wait` answer shows the wait sentence and keeps the earlier rows on screen marked "may be out of date".
4. The label is rendered as text only (no `{@html}`); a label of `<img src=x onerror=...>` shows as text.
5. The command shows as text in a read-only block with a copy button that announces "Copied". If the browser refuses the clipboard the block stays selected and visible and the screen says "Copy it by hand" (REQ-025). The window never runs a command; there is no `fetch` with a method other than GET in these files.
6. An empty box shows its own message from `emptyFieldMessage` and Copy stays off (REQ-023). "Take this away" opens the same three steps with `buildUnmarkCommand`; the row shows `ageWords` (REQ-024).
7. "I ran it" reads again. If the row is still not allowed it shows "Still not allowed. Check the terminal said Run as administrator."
8. Names the effect: "The agent reads it through `ops_live`" with the way to see it (`unravis ops live`), never running it.
9. Keyboard order row, panel, reads, copy, "I ran it"; 390 and 1440 widths, dark and light; no information by colour alone (icon plus words).
10. Run the hard fidelity gate (Eval 3 and 4) at every state of the prototype; fix the build, never the prototype. Record deviations in the PR under "Deviations". Click path for the PR and for `entrypoints.json`: written in the PR "Click path" section and as the `ui` text of the route row.

## Proof

Fidelity report with screenshot pairs; PR sections "Click path from the home screen", "Mock versus live data" (says: mock for the unit and e2e runs, live proof in P-08), "Deviations".

## Depends on

- P-04 (functions and copy), P-09 (the Use settings warning, built first so one gate run sees it).
- Prototype approval (BL-1011): `docs/prototypes/contracts/bl-1007-ai-readable.md` exists, `docs/prototypes/registry.json` holds a screen with slug `bl-1007-ai-readable`, and the factory gate `owner-approved` of the prototype stage is `pass`; if any is missing, stop.
- The build-fidelity gate (`docs/prototypes/PIPELINE.md` Step 13).
- Lane place (SHARED-RULES R1, lane U "web screens", all after BL-1011 approval): after BL-1006 P-04 (it edits `ConnectionsPage.svelte` too) and after this item's P-03 (P-05 adds the `ui` text to the `entrypoints.json` line P-03 added, which makes it a lane U packet, R1b). It rebases on develop before it starts.

## Eval

1. `npm --prefix web run check` exits 0.
2. `npm --prefix web test` exits 0 (the node tests incl. `ai-readable.test.cjs`).
3. `node tools/prototypes/fidelity-gate.mjs --gate bl-1007-ai-readable --built <the running demo url> --out tools/e2e/report/fidelity-bl-1007` exits 0, then `node tools/prototypes/fidelity-gate.mjs --gate bl-1007-ai-readable --check-verdicts --out tools/e2e/report/fidelity-bl-1007` exits 0 (the builder wrote a verdict for every state pair; `tools/prototypes/fidelity.mjs` is deprecated for registered prototypes and is not used). The demo build answers the route with the demo state, so the gate states that need a keeper answer are driven by the prototype's own fixtures through the gate's state list; any state the gate cannot reproduce is listed in the PR, not skipped.
4. `node tools/prototypes/attest.mjs --slug bl-1007-ai-readable --report-dir tools/e2e/report/fidelity-bl-1007` exits 0, and `node -e "const g=require('./docs/prototypes/fidelity/bl-1007-ai-readable.attest.json').gate;process.exit(g.states>0&&g.fail+g.missing+g.unreproducible+g.uncoveredControls+g.capsHit===0?0:1)"` exits 0 (the keys are the ones `buildAttestation` writes in `tools/prototypes/attest.mjs`).
5. `node -e "const l=require('./docs/prototypes/fidelity/bl-1007-ai-readable.packets.json');process.exit(l.slug==='bl-1007-ai-readable'&&l.packets.length>=3&&l.packets.every(p=>Number.isInteger(p.hubJob)||p.lapse)?0:1)"` exits 0 (the screen packets: P-04, P-09, P-05).
6. `grep -rn "{@html" web/src/components/sources/AiReadablePanel.svelte web/src/components/sources/AiReadableChip.svelte` prints nothing, and `grep -rn "setInterval\|setTimeout\|localStorage\|sessionStorage" web/src/components/sources/AiReadablePanel.svelte web/src/components/sources/AiReadableChip.svelte` prints nothing.
7. `grep -rn "fetch(\|api\.\(post\|put\|delete\)\|method: *['\"]\(POST\|PUT\|PATCH\|DELETE\)" web/src/components/sources/AiReadablePanel.svelte web/src/components/sources/AiReadableChip.svelte` prints nothing (the panel calls only the P-04 client).
8. `grep -c '"GET /api/keeper/ai-readable": *{[^}]*"ui"' docs/ui/entrypoints.json` prints 1, and `go test ./internal/server -run '^TestEntrypointsCoverEverything$' -count=1 -v 2>&1 | grep -c '^--- PASS: '` prints 1 (exists, `internal/server/entrypoints_test.go:170`).
9. `cd tools/e2e && npx playwright test specs/sources-limit.spec.ts specs/ui-connect-mongo.spec.ts specs/keeper.spec.ts` exits 0 (nothing the Connections page did is lost, REQ-017).
10. `npm --prefix web run build` exits 0 (the integrator rebuilds `web/dist` from a clean install, so this packet does not commit `dist`).
11. `git diff --name-only $BASE..HEAD | grep -vxF -e web/src/components/sources/AiReadablePanel.svelte -e web/src/components/sources/AiReadableChip.svelte -e web/src/components/sources/ConnectionsPage.svelte -e web/src/components/SourcePopover.svelte -e docs/ui/entrypoints.json -e docs/prototypes/fidelity/bl-1007-ai-readable.packets.json -e docs/prototypes/fidelity/bl-1007-ai-readable.attest.json | wc -l` prints 0, and `git diff --name-only $BASE..HEAD | grep -c '^web/dist'` prints 0 (`$BASE` = the `Base: <sha>` line of this packet's first commit, P-09's tip: SHARED-RULES R3).

The end-to-end spec is P-06; this packet does not run it (no packet depends on a later one).

## Parity

- CLI: `unravis sources ai-readable <verb>` (the panel prepares the command; the CLI is the door that writes).
- MCP: `no: the mark grants an AI access, so the AI it grants must not be able to set it.`
- Code mode: `no: the mark grants an AI access, so the AI it grants must not be able to set it.`
- Eval: Eval 7 (the screen has no write request) together with P-06's `TestBL1007NoAIReadableWriteDoor`.
