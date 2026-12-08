# P-17 switch-screen

Item folder: `.forge/bl-1007-ai-readable-mark/` (spec.md, decisions.md, context.md). Run every Eval in Git Bash from the repository root, except lines starting `powershell`. `$BASE` is the commit this packet branched from; the builder writes `Base: <sha>` in the first commit message (SHARED-RULES R3).

Wave W1-B (new, 2026-12-08), after P-16 and the owner's approval of the B prototype. Risk medium (shows and presses a security policy). Touches credentials: no. Release: rc.85 or later. Model: Sonnet, high effort; the build is checked by the hard fidelity gate against the approved prototype (SHARED-RULES R9; owner rule 2026-12-05: never show a build that differs from its prototype). Replaces the held P-05 and carries the held P-09 (the use-settings warning).

## Outcome

On each saved MongoDB connection (Connections page and the open-sources popover) a chip ("AI can read", "AI blocked: allow again"), a switch that opens a short panel (database, collection, the reads, "Allow"), the Windows administrator prompt wait state, the result, "Take this away", the states of the spec, and the warning in "Use settings" for an allowed connection. Reached by clicks from home. Nothing the Connections page did is lost (Use settings, Forget, the SQL rows, Test, the keeper card, the 40-connection count, the Blackbox fix buttons).

## Write scope

- `web/src/components/sources/AiReadable*.svelte` (new)
- `web/src/components/sources/ConnectionsPage.svelte` (a chip and a button in each MongoDB row; lane U)
- `web/src/components/SourcePopover.svelte` (the chip)
- `web/src/components/ConnectionsDrawer.svelte` (only the use-settings warning; in no lane: grep of every packet found no other writer, UNVERIFIED, repeat the grep)
- `docs/ui/entrypoints.json` (the `ui` click path on the line P-13 and P-15 added)
- `docs/prototypes/fidelity/bl-1007-ai-readable-switch.packets.json`, `docs/prototypes/fidelity/bl-1007-ai-readable-switch.attest.json` (new)
- `web/dist/**` (rebuilt from a clean install, as the repository's rule for generated web files says; UNVERIFIED the exact command: `.forge/bl-1009-fast-paths/plan.md` and SHARED-RULES R5 name it)

## Must not change

`web/src/lib/aiReadable.ts` and the copy file (P-16: read only), the approved prototype, any Go file.

## Changes

1. Build exactly the approved prototype states; every sentence comes from the copy file.
2. The press sends one POST and shows the waiting state until the answer or the timeout; it never polls; one read on open, on Refresh and after a press (not more than once in 5 seconds).
3. Keyboard order: card, panel, reads, "Allow", result; focus returns to the card; Esc closes the panel; the result is announced. 390 px and 1440 px, dark and light, no sideways scroll, 30 rows, a long label wraps.
4. Run the hard gate: `tools/prototypes/fidelity-gate.mjs`, `tools/prototypes/attest.mjs --slug bl-1007-ai-readable-switch`, the packets ledger (each packet a `hubJob` id). A drift is a strike and blocks promote (build-fidelity gate, 2026-12-05).
5. Run Impeccable and the AI-slop pass on the built screen (owner rule 2026-11-25).

## Proof

The fidelity gate and the tests of P-18. Real data: P-20.

## Depends on

P-16 and the owner's approval of the B prototype. Lane U (SHARED-RULES R1): `web/src/components/sources/ConnectionsPage.svelte` goes after BL-1006 P-04; the packet starts when BL-1006 P-04 is merged to develop and rebases first. `ConnectionsDrawer.svelte` and `SourcePopover.svelte` are in no lane.

## Eval

1. `node tools/prototypes/fidelity-gate.mjs --slug bl-1007-ai-readable-switch` exits 0 (UNVERIFIED the exact flags: the builder uses the usage of `docs/prototypes/PIPELINE.md`) and `node tools/prototypes/attest.mjs --slug bl-1007-ai-readable-switch` exits 0.
2. `cd web && npm run build` exits 0 and `git status --porcelain web/dist | wc -l` prints 0 after the commit (the generated files are committed from a clean install).
3. `grep -c 'ai-readable' docs/ui/entrypoints.json` is at least 1 and `go test ./internal/server -run '^TestEntrypointsCoverEverything$' -count=1 -v 2>&1 | grep -c '^--- PASS: '` prints 1.
4. `cd tools/e2e && npx playwright test specs/sources-limit.spec.ts specs/ui-connect-mongo.spec.ts specs/keeper.spec.ts` exits 0 (nothing the page did is lost).
5. `git diff --name-only $BASE..HEAD | grep -v '^web/src/components/\|^web/dist/\|^docs/ui/entrypoints.json$\|^docs/prototypes/fidelity/bl-1007-ai-readable-switch' | wc -l` prints 0.
6. `node tools/completeness/check.mjs --mode pr --base $BASE --head HEAD` exits 0.

## Parity

- CLI: `unravis sources ai-readable mark`, `unmark`, `list` (exist; the screen is their window twin).
- MCP: `no: the switch grants an AI access, so the AI it grants must not be able to press it.`
- Code mode: `no: the switch grants an AI access, so the AI it grants must not be able to press it.`
