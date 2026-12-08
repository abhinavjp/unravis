# P-18 Charts use the per-minute summary when zoomed out (UI)

Item folder: `.forge/bl-1009-fast-paths/` (spec.md, decisions.md, context.md). Wave W1. Risk medium. Release: rc.85. Depends on an approved prototype. Lane U (all rc.85 web screens): after BL-1008 P-11, before BL-1010 P-15 to P-18 (SHARED-RULES R1); rebase on develop first.

## Outcome

The Blackbox charts ask for a summary when the window is long, say "per-minute summary" in plain words, show which hours have no summary yet, show "Still reading. 3 of 12 hours done" for a ticket (handle), and offer "Show every reading" for the exact data. Zooming in goes back to raw. The chart opts in to the ticket (`acceptHandle`) only now, so rc.84 charts never see a status object (REQ-036).

## Write scope

- `web/src/lib/blackboxSeries.ts` (request type `:33`, answer check `:52-64`, sentence helpers)
- `web/src/lib/blackbox.ts` (`series()` at `:573-577`: a 202 answer becomes a typed "still running" result; no other function)
- `web/src/lib/copy/blackboxChartsCopy.ts` (the new words; they come from the prototype)
- `web/src/components/BlackboxCharts.svelte` (label near `:616`, state strip, control)
- `web/tests/blackbox.series.rollup.test.cjs` (new; same loader pattern as `web/tests/blackbox.charts.test.cjs`)
- `tools/e2e/specs/blackbox-fast-paths.spec.ts` (new; test titles start `BL-1009-nn:`)
- `docs/whatsnew/fragments/bl-1009-per-minute-summary.md` (new; format per `docs/whatsnew/README.md`)
- the fidelity attestation files the gate writes for the approved prototype (`docs/prototypes/fidelity/<slug>.attest.json` and `<slug>.packets.json`, names from its contract)

## Must not change

The approved prototype's layout and words (build-fidelity gate), the series request when the window is 2 hours or less (unchanged), `web/dist`, `cmd/unravis-*/ui` (generated, never committed: PR template), other Blackbox components, `docs/prototypes/registry.json` (the BL-1011 round owns it).

## Changes

1. Request `resolution` automatically for windows above 2 hours (REQ-026); never for 2 hours or less. Send `acceptHandle: true` and handle the 202 status object (REQ-015, REQ-036).
2. The label and the control come from the prototype. The sentence is the one of REQ-012, in the prototype's words; `T.bucket(...)` (`BlackboxCharts.svelte:616`) keeps saying the point width. Screens never say roll-up, resolution, handle, downsample or aggregation.
3. States (REQ-028): empty, loading with progress from the status object, error with the plain reason, long (7 days), many (400 lines), keyboard (control reachable, visible focus, Enter and Space). A running read can be cancelled with a plain "Stop reading" control only if the prototype has it (REQ-033); otherwise the cancel stays a door feature.
4. Hours read raw inside a summary window are marked from `rollup` (REQ-029). Gaps stay gaps, never zero.
5. Playwright: `BL-1009-nn:` flows at 1440 and 390, dark and light, empty/loading/error/long/many, keyboard; screenshot report read by a fresh reviewer (`docs/prototypes/PIPELINE.md` step 10).

## Proof

Fidelity gate against the prototype, the model test, Playwright, and the live check of P-19.

## Depends on

Prototype BL-1011 approval (not buildable before). Approved when `docs/prototypes/contracts/<slug>.md` exists for the BL-1011 slug of this prototype (the contract is written only after nachi approves, `docs/prototypes/PIPELINE.md` step 9) and `docs/prototypes/registry.json` lists that slug under `screens`. The slug is chosen in the BL-1011 round: UNVERIFIED, `ls docs/prototypes/contracts | grep -i 'summary\|minute\|fast'` prints nothing today. If the contract file does not exist, stop. Also P-11 and P-13 merged; P-17 for the generated contract. Lane U place: after BL-1008 P-11, before BL-1010.

## Eval

1. `cd tools/e2e && npx playwright test specs/blackbox-fast-paths.spec.ts` exits 0 in under 90 seconds; `grep -cE "test\('BL-1009-[0-9]{2}: " tools/e2e/specs/blackbox-fast-paths.spec.ts` is at least 6 (titles start with the id and a colon, so `powershell -File tools/e2e/run-e2e.ps1 -Only BL-1009-01` can match them).
2. `node tools/prototypes/fidelity.mjs` against the approved prototype exits 0 (arguments per `docs/prototypes/PIPELINE.md`; UNVERIFIED, read it first).
3. `cd web && node --test tests/blackbox.series.rollup.test.cjs 2>&1 | grep -c '^# pass 6$'` prints 1 and the same command with `'^# fail 0$'` prints 1 (six tests created here: request has `resolution` above 2 hours, none at 2 hours or less, status object becomes the "still reading" text with progress, hours read raw are marked, `acceptHandle` is sent, no jargon in the sentences).
4. `grep -c 'Show every reading' web/src/lib/copy/blackboxChartsCopy.ts` is at least 1 (words from the prototype; replace with the approved words if they differ and say so).
5. `grep -c 'per-minute summary' web/src/lib/copy/blackboxChartsCopy.ts` is at least 1, and `grep -ci 'roll-up\|rollup\|downsampl\|resolution\|handle\|aggregat' web/src/lib/copy/blackboxChartsCopy.ts` prints 0 (it prints 0 today and must stay 0: no jargon in user text).
6. `git diff --name-only $BASE..HEAD | grep -vxF -e web/src/lib/blackboxSeries.ts -e web/src/lib/blackbox.ts -e web/src/lib/copy/blackboxChartsCopy.ts -e web/src/components/BlackboxCharts.svelte -e web/tests/blackbox.series.rollup.test.cjs -e tools/e2e/specs/blackbox-fast-paths.spec.ts -e docs/whatsnew/fragments/bl-1009-per-minute-summary.md | grep -vc '^docs/prototypes/fidelity/'` prints 0 (`$BASE` is the commit the branch was cut from, written in the first commit message as `Base: <sha>`; SHARED-RULES R3).
7. `node tools/ci/check-parity-answer.mjs --base origin/develop --pr-body-file <body>` exits 0.
8. `node tools/completeness/check.mjs --mode pr --base origin/develop --head HEAD` exits 0.

## Parity

- CLI: `unravis blackbox series --resolution minute`.
- MCP: `blackbox_get_series` with `resolution`.
- Code mode: `unravis.blackbox_get_series` with `resolution`.
Parity eval: the chart reads the route that P-12's `TestBL1009SeriesMCPEqualsRoute` compares with the MCP and CLI doors; the e2e spec asserts the request body carries `resolution` and `acceptHandle` for a 7-day window.
