# P-05 screen

Wave W1, after P-04, after BL-1006 P-04 (both edit `ConnectionsPage.svelte`) and after the owner approves the prototype (BL-1011). Risk medium. Shows a security policy; in the P-07 review. Passes the build-fidelity gate.

## Outcome

The approved screen on the Connections page and the source popover: the chip on each saved MongoDB card, the "Let the AI agent read this" panel with the three-step handoff, "Copy the command" and "Copy N commands", the "I ran it" check, every state of REQ-003, and the audit line. No control in it changes a mark.

## Write scope

- `web/src/components/sources/AiReadablePanel.svelte` (new)
- `web/src/components/sources/AiReadableChip.svelte` (new)
- `web/src/components/sources/ConnectionsPage.svelte` (a chip and a button on each MongoDB card; nothing removed)
- `web/src/components/SourcePopover.svelte` (the chip on the row of an open MongoDB source)
- `docs/prototypes/fidelity/bl-1007-ai-readable.json` (the gate's attestation file; UNVERIFIED: exact name and key, grep `attest.mjs` for it and record the line in the PR)

## Must not change

`web/src/lib/aiReadable.ts` and the copy file (P-04's; changes go back to P-04), `web/dist` (the integrator rebuilds from a clean install), Use settings, Forget, Test, the SQL rows, the keeper card, the 40-connection count, the Blackbox fix buttons (REQ-017), the guard test, any Go file.

## Changes

1. Build exactly the approved prototype and its contract; every sentence comes from `aiReadableCopy.ts`.
2. Open the panel from a button on the card (path from home: Connections page, then the card). Focus moves into the panel; Esc closes it and focus returns to the card.
3. State comes from one GET on open, on Refresh and on "I ran it" (never more than once in 5 seconds; no timer). While the read runs the screen shows the loading state.
4. The label is rendered as text only (no `{@html}`); a label of `<img src=x onerror=...>` shows as text.
5. The command shows as text in a read-only block with a copy button that announces "Copied". The window never runs it; there is no `fetch` with a method other than GET in these files.
6. "I ran it" reads again. If the row is still not allowed it shows "Still not allowed. Check the terminal said Run as administrator."
7. Names the effect: "The agent reads it through `ops_live`" with the way to see it (`unravis ops live`), never running it.
8. Keyboard order card, panel, reads, copy, "I ran it"; 390 and 1440 widths, dark and light; no information by colour alone (icon plus words).
9. Run the build-fidelity gate (`tools/prototypes/fidelity.mjs`, `attest.mjs`) against the approved prototype and record the drift log; a failure blocks the promote (rule: Build-fidelity gate, Dec 5).

## Proof

The fidelity gate output, the node tests of P-04 still passing, and the e2e of P-06.

## Depends on

P-04; BL-1006 P-04; approved prototype and contract (BL-1011).

## Eval

1. `node tools/prototypes/fidelity.mjs --prototype docs/prototypes/ai-readable-PROTOTYPE.html --build web/src/components/sources/AiReadablePanel.svelte` exits 0 (UNVERIFIED: flag names; run `node tools/prototypes/fidelity.mjs --help` and record).
2. `grep -c "{@html" web/src/components/sources/AiReadablePanel.svelte web/src/components/sources/AiReadableChip.svelte` prints 0 for each file.
3. `grep -c "method: *['\"]\(POST\|PUT\|PATCH\|DELETE\)" web/src/components/sources/AiReadablePanel.svelte web/src/components/sources/AiReadableChip.svelte` prints 0 for each file.
4. `grep -c "setInterval" web/src/components/sources/AiReadablePanel.svelte` prints 0.
5. `node --test web/tests/*.test.cjs` exits 0.
6. `powershell -File tools/e2e/run-e2e.ps1 -Only sources-limit` and `-Only ui-connect-mongo` and `-Only keeper` exit 0 (nothing the Connections page did is lost, REQ-017).
7. `npm --prefix web run check` exits 0 and `npm --prefix web run build` exits 0 (scripts at `web/package.json:6`; the integrator rebuilds `web/dist` from a clean install, so this packet does not commit `dist`).

## Parity

- CLI: `unravis sources ai-readable <verb>` (the panel prepares the command; the CLI is the door that writes).
- MCP: `no: the mark grants an AI access, so the AI it grants must not be able to set it.`
- Code mode: `no: the mark grants an AI access, so the AI it grants must not be able to set it.`
- Eval: item 3 (the screen has no write request) together with P-06's `TestBL1007NoAIReadableWriteDoor`.
