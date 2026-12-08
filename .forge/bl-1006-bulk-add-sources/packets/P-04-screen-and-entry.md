# P-04 screen-and-entry

Wave W1 (after P-03). Risk medium. Touches credentials: YES (shows the refusal, clears the text). Targets rc.85. Build-fidelity gate applies.

## Outcome

The screen exactly as the owner approved it, reachable by clicks from home, using P-03 and the existing route; every state of `spec.md` REQ-019; nothing the single add did is lost.

## Write scope

- `web/src/components/sources/BulkAdd.svelte` (the screen)
- `web/src/components/sources/BulkAddTable.svelte` (the result table)
- `web/src/components/sources/ConnectionsPage.svelte` (one entry button next to "+ MongoDB", lines 177-186; BL-1007 P-05 edits this file after this packet)
- `docs/prototypes/contracts/bl-1006-bulk-add.md`
- `docs/prototypes/fidelity/bl-1006-bulk-add.attest.json` (written by `tools/prototypes/attest.mjs`)

If the approved prototype puts the entry elsewhere (the drawer, the Add data tab), the entry file changes accordingly and is named in the contract; the packet list is re-checked for path clashes with BL-1007 before the build starts.

## Must not change

`web/src/lib/appState.svelte.ts`, `web/src/components/ConnectionsDrawer.svelte`, `web/src/components/sources/SourcesHub.svelte`, `web/src/lib/api.ts`, the single add flow and its copy, `web/src/lib/copy/sourcesCopy.ts` (the new words live in `bulkAddCopy.ts`).

## Changes

1. Contract first (`docs/prototypes/contracts/bl-1006-bulk-add.md`): container type, regions, widget types, states; the builder brief carries the prototype path and the contract.
2. Build `BulkAdd.svelte` from P-03 only: paste box, file picker, "Start from my saved connections", "Download an example", Check, table, counts line, Save with numbers, saved sentence, refusal sentence, every state. Saved connections are read once through the existing `GET /api/connections/recent` for the starter; no polling, no timers.
3. The screen never shows or stores an address, user or password; labels from the server are rendered as text (Svelte escapes); a long label wraps.
4. On a whole-file refusal call `dropText`, put focus on the refusal sentence. On close or navigation call `dropText`.
5. Keyboard and focus as in REQ-019; the 390 px layout has no sideways scroll.
6. Run the fidelity gate (`tools/prototypes/fidelity.mjs`, then the attestation) at every state of the prototype; fix the build, never the prototype. Record deviations in the PR under "Deviations".
7. Click path for the PR: Home > ... > Add many from a list (the exact clicks from the approved prototype, written in the PR "Click path" section).

## Proof

Fidelity report with screenshot pairs; PR sections "Click path from the home screen", "Mock versus live data" (says: mock for the unit and e2e runs, live proof in P-07), "Deviations".

## Depends on

P-03; prototype BL-1011 approval; the build-fidelity gate (`docs/prototypes/PIPELINE.md` step 13).

## Eval

1. `cd web && npx svelte-check --tsconfig ./tsconfig.json` exits 0.
2. `cd web && npm test` exits 0 (the node tests incl. `bulk-add.test.cjs`).
3. `node tools/prototypes/fidelity.mjs --proto docs/prototypes/bulk-add-sources-PROTOTYPE.html --built <the running demo url> --out docs/prototypes/fidelity/bl-1006-bulk-add` exits 0 (no FAIL; the flags for each state come from the contract).
4. `node tools/prototypes/attest.mjs` for slug `bl-1006-bulk-add` writes `docs/prototypes/fidelity/bl-1006-bulk-add.attest.json` and exits 0; `grep -c '"differences": 0\|"differences":0' docs/prototypes/fidelity/bl-1006-bulk-add.attest.json` is at least 1 (UNVERIFIED field name: read the file `tools/prototypes/attest.mjs` for the exact key before relying on this line).
5. `grep -rn "localStorage\|sessionStorage\|reportAction\|reportError\|console\." web/src/components/sources/BulkAdd.svelte web/src/components/sources/BulkAddTable.svelte` prints nothing.
6. `grep -rn "fetch(\|api\.\(post\|put\|delete\)" web/src/components/sources/BulkAdd.svelte web/src/components/sources/BulkAddTable.svelte` prints nothing (the screen calls only P-03 functions).
7. `git diff --name-only origin/develop -- web/src | sort` lists only the five paths of the write scope plus the P-03 files, and nothing under `web/dist` (generated files are never committed: `.github/PULL_REQUEST_TEMPLATE.md`).
8. `powershell -File tools/e2e/run-e2e.ps1 -Only UIT-BL1006` passes (the spec is P-05; run it after P-05 lands on the branch; each test under 90 seconds).
9. `node tools/completeness/check.mjs --mode pr --base origin/develop --head HEAD` exits 0.

## Parity

- CLI: `unravis sources import-list --file FILE [--yes]` (the screen calls the same route).
- MCP: `no: it saves credentials-adjacent source links, an owner operation denied to MCP, Code mode and the sandbox by design (BL-962).`
- Code mode: `no: it saves credentials-adjacent source links, an owner operation denied to MCP, Code mode and the sandbox by design (BL-962).`
- Eval: Eval 6 (the screen reaches the backend only through the P-03 client, whose one route is the CLI's route) and P-05's Playwright `UIT-BL1006-10`.
