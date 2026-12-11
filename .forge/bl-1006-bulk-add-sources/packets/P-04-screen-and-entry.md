# P-04 screen-and-entry

> **HELD (owner, 2026-12-08, wizard round 4 answer C): the Bulk add screen is dropped. Do not build.**

> **Update 2026-12-08 (owner chose BL-1007 D-1 B).** Wherever this file says BL-1007 P-03, read BL-1007 P-13 then BL-1007 P-15 (the old P-03 is held); BL-1007 P-05 is now BL-1007 P-17 (lane U); BL-1007 P-07 is now BL-1007 P-19 (the Opus code review). The lane order is in `docs/research/rc-agent-grooming/SHARED-RULES.md` R1.

> **Update 2026-12-08 (owner decision BL-1006 D-1, custom).** The screen must NOT say "30 saved, 8 open at a time" as if the rest were out of reach. It says: saved sources open when they are needed (tracing starts, or the AI agent asks); at most 8 are open at a time; Unravis closes the one used longest ago; the AI agent can read all of them (spec REQ-010). Where this packet says "at most 8 at once" or "8 open", use that sentence.

Item folder: `.forge/bl-1006-bulk-add-sources/` (spec.md, decisions.md, context.md). Run every Eval in Git Bash from the repository root, except lines starting `powershell`.

Wave W1 (after P-03). Risk medium. Touches credentials: YES (shows the refusal, clears the text). Release: rc.85. Build-fidelity gate applies. Covers `spec.md` REQ-001 to REQ-004, REQ-007, REQ-010, REQ-011, REQ-015, REQ-016, REQ-018 to REQ-021, REQ-023 to REQ-027.

## Outcome

The screen exactly as the owner approved it, reachable by clicks from home, using P-03 and the existing route; every state of `spec.md` REQ-019; nothing the single add did is lost; the route has its click path in `docs/ui/entrypoints.json`.

## Write scope

- `web/src/components/sources/BulkAdd.svelte` (the screen)
- `web/src/components/sources/BulkAddTable.svelte` (the result table)
- `web/src/components/sources/ConnectionsPage.svelte` (one entry button next to "+ MongoDB", lines 177-186; BL-1007 P-05 edits this file after this packet)
- `docs/ui/entrypoints.json` (one change: the row `POST /api/sources/import-list` gets a `ui` click path next to its `cli` entry)
- `docs/prototypes/fidelity/bl-1006-bulk-add.packets.json` (the packets ledger the attestation needs: a row for P-03 and for P-04, each with its hub job id)
- `docs/prototypes/fidelity/bl-1006-bulk-add.attest.json` (written by `tools/prototypes/attest.mjs`)

If the approved prototype puts the entry elsewhere (the drawer, the Add data tab), the entry file changes accordingly and is named in the contract; the packet list is re-checked for path clashes with BL-1007 before the build starts.

## Must not change

`web/src/lib/appState.svelte.ts`, `web/src/components/ConnectionsDrawer.svelte`, `web/src/components/sources/SourcesHub.svelte`, `web/src/lib/api.ts`, the single add flow and its copy, `web/src/lib/copy/sourcesCopy.ts` (the new words live in `bulkAddCopy.ts`), `docs/prototypes/registry.json` and `docs/prototypes/contracts/bl-1006-bulk-add.md` (both written after approval by the BL-1011 round and P-01's follow-up; this packet reads them).

## Changes

1. Read the contract `docs/prototypes/contracts/bl-1006-bulk-add.md` (container type, regions, widget types, states) and the registry entry for the slug `bl-1006-bulk-add` (its `builtGlobs` must match the write scope above; if the entry is missing, stop). The builder brief carries the prototype path and the contract. Every work packet of the screen has a hub job id (`docs/prototypes/fidelity/PACKET-TEMPLATE.md`, "Hub job id"); record it in the packets ledger.
2. Build `BulkAdd.svelte` from P-03 only: paste box, file picker, "Start from my saved connections", "Download an example", Check, table, counts line, Save with numbers, saved sentence, refusal sentence, every state. Saved connections are read once through the existing `GET /api/connections/recent` for the starter; no polling, no timers.
3. The screen never shows or stores an address, user or password. Names and labels from the server are rendered as text only (Svelte escapes; no `{@html}`); a long label wraps.
4. On a whole-file refusal call `dropText`, show the line number or count or size sentence from P-03 and put focus on the sentence. On close or navigation call `dropText`.
5. Save sets its busy state in the same frame as the click; on `unknown-outcome` it shows the fixed sentence and moves focus to Check, keeping the text.
6. After Save show the saved sentence with "Saved sources now N of 64" and the sentence on taking a saved source away (REQ-023).
7. Keyboard and focus as in REQ-019; the 390 px layout has no sideways scroll.
8. Run the hard fidelity gate (Eval 3 and 4) at every state of the prototype; fix the build, never the prototype. Record deviations in the PR under "Deviations".
9. Click path for the PR and for `entrypoints.json`: Home > ... > Add many from a list (the exact clicks from the approved prototype, written in the PR "Click path" section and as the `ui` text of the route row).

## Proof

Fidelity report with screenshot pairs; PR sections "Click path from the home screen", "Mock versus live data" (says: mock for the unit and e2e runs, live proof in P-07), "Deviations".

## Depends on

- P-03.
- Prototype approval (BL-1011): `docs/prototypes/contracts/bl-1006-bulk-add.md` exists, `docs/prototypes/registry.json` holds a screen with slug `bl-1006-bulk-add`, and the factory gate `owner-approved` of the prototype stage is `pass`; if any is missing, stop.
- The build-fidelity gate (`docs/prototypes/PIPELINE.md` Step 13).
- Lane place (SHARED-RULES R1, lane U "web screens", all after BL-1011 approval): after the BL-1002 to BL-1005 packets of that lane (the last of BL-1005 is its P-10) and before BL-1007 P-05. It rebases on develop before it starts. `ConnectionsPage.svelte` is the lane file it edits, and it edits an existing line of `docs/ui/entrypoints.json` (the `import-list` row gets its `ui` text, not an added line), which makes it a lane U packet (SHARED-RULES R1b). `docs/prototypes/registry.json` is append-only: it only reads its entry.

## Eval

1. `npm --prefix web run check` exits 0.
2. `npm --prefix web test` exits 0 (the node tests incl. `bulk-add.test.cjs`).
3. `node tools/prototypes/fidelity-gate.mjs --gate bl-1006-bulk-add --built <the running demo url> --out tools/e2e/report/fidelity-bl-1006` exits 0, then `node tools/prototypes/fidelity-gate.mjs --gate bl-1006-bulk-add --check-verdicts --out tools/e2e/report/fidelity-bl-1006` exits 0 (the builder wrote a verdict for every state pair; `tools/prototypes/fidelity.mjs` is deprecated for registered prototypes and is not used).
4. `node tools/prototypes/attest.mjs --slug bl-1006-bulk-add --report-dir tools/e2e/report/fidelity-bl-1006` exits 0, and `node -e "const g=require('./docs/prototypes/fidelity/bl-1006-bulk-add.attest.json').gate;process.exit(g.states>0&&g.fail+g.missing+g.unreproducible+g.uncoveredControls+g.capsHit===0?0:1)"` exits 0 (the keys are the ones `buildAttestation` writes in `tools/prototypes/attest.mjs`).
5. `node -e "const l=require('./docs/prototypes/fidelity/bl-1006-bulk-add.packets.json');process.exit(l.slug==='bl-1006-bulk-add'&&l.packets.length>=2&&l.packets.every(p=>Number.isInteger(p.hubJob)||p.lapse)?0:1)"` exits 0.
6. `grep -rn "localStorage\|sessionStorage\|reportAction\|reportError\|console\.\|{@html" web/src/components/sources/BulkAdd.svelte web/src/components/sources/BulkAddTable.svelte` prints nothing.
7. `grep -rn "fetch(\|api\.\(post\|put\|delete\)" web/src/components/sources/BulkAdd.svelte web/src/components/sources/BulkAddTable.svelte` prints nothing (the screen calls only P-03 functions).
8. `grep -cE '"POST /api/sources/import-list": *\{[^}]*"ui"' docs/ui/entrypoints.json` prints 1, and `go test ./internal/server -run '^TestEntrypointsCoverEverything$' -count=1` exits 0 (exists, `internal/server/entrypoints_test.go:170`).
9. `git diff --name-only $BASE..HEAD | grep -vxF -e web/src/components/sources/BulkAdd.svelte -e web/src/components/sources/BulkAddTable.svelte -e web/src/components/sources/ConnectionsPage.svelte -e docs/ui/entrypoints.json -e docs/prototypes/fidelity/bl-1006-bulk-add.packets.json -e docs/prototypes/fidelity/bl-1006-bulk-add.attest.json | wc -l` prints 0, and `git diff --name-only $BASE..HEAD | grep -c '^web/dist'` prints 0 (`$BASE` = the `Base: <sha>` line of this packet's first commit, P-03's tip: SHARED-RULES R3; generated files are never committed: `.github/PULL_REQUEST_TEMPLATE.md`).
10. `node tools/completeness/check.mjs --mode pr --base $BASE --head HEAD` exits 0.

The end-to-end spec is P-05; this packet does not run it (no packet depends on a later one).

## Parity

- CLI: `unravis sources import-list --file FILE [--yes]` (the screen calls the same route).
- MCP: `no: it saves credentials-adjacent source links, an owner operation denied to MCP, Code mode and the sandbox by design (BL-962).`
- Code mode: `no: it saves credentials-adjacent source links, an owner operation denied to MCP, Code mode and the sandbox by design (BL-962).`
- Eval: Eval 7 (the screen reaches the backend only through the P-03 client, whose one route is the command line's route) and P-05's Playwright `UIT-BL1006-10`.
