# P-18 Charts use the per-minute summary when zoomed out (UI)

Wave W1. Risk medium. Release: rc.85. Depends on an approved prototype.

## Outcome

The Blackbox charts ask for a summary when the window is long, say "per-minute summary" in plain words, show which hours have no summary yet, show "Still reading. 3 of 12 hours done" for a handle, and offer "Show every reading" for the exact data. Zooming in goes back to raw.

## Write scope

- `web/src/lib/blackboxSeries.ts` (request type `:33`, answer check `:52-64`, sentence helpers)
- `web/src/components/BlackboxCharts.svelte` (label near `:616`, state strip, control)
- `web/src/lib/blackboxSeries.test.ts` (UNVERIFIED name: `ls web/src/lib | grep -i blackboxSeries`; use the existing test file)
- `tools/e2e/specs/blackbox-fast-paths.spec.ts` (new; test titles carry BL-1009)
- `docs/whatsnew/fragments/bl-1009-per-minute-summary.md` (new; format per `docs/whatsnew/README.md`)

## Must not change

The approved prototype's layout and words (build-fidelity gate), the series request when the window is 2 hours or less (unchanged), `web/dist`, `cmd/unravis-*/ui` (generated, never committed: PR template), other Blackbox components.

## Changes

1. Request `resolution` automatically for windows above 2 hours (REQ-026); never for 2 hours or less.
2. The label and the control come from the prototype. The sentence is the one of REQ-012, in the prototype's words; `T.bucket(...)` (`BlackboxCharts.svelte:616`) keeps saying the point width.
3. States (REQ-028): empty, loading with progress from the status object, error with the plain reason, long (7 days), many (400 lines), keyboard (control reachable, visible focus, Enter and Space).
4. Hours read raw inside a summary window are marked from `rollup` (REQ-029). Gaps stay gaps, never zero.
5. Playwright: `UIT-BL1009-*` flows at 1440 and 390, dark and light, empty/loading/error/long/many, keyboard; screenshot report read by a fresh reviewer (`docs/prototypes/PIPELINE.md` step 10).

## Proof

Fidelity gate against the prototype, Playwright, and the live check of P-19.

## Depends on

Prototype BL-1011 approval (not buildable before). P-11 and P-13 merged; P-17 for the generated contract.

## Eval

1. `npx playwright test tools/e2e/specs/blackbox-fast-paths.spec.ts` passes in under 90 seconds; `grep -c 'BL-1009' tools/e2e/specs/blackbox-fast-paths.spec.ts` is at least 6.
2. `node tools/prototypes/fidelity.mjs` against the approved prototype exits 0 (arguments per `docs/prototypes/PIPELINE.md`; UNVERIFIED, read it first).
3. `npx vitest run web/src/lib/blackboxSeries` exits 0 (runner name UNVERIFIED: `grep -n '"test' web/package.json`).
4. `grep -c 'Show every reading' web/src/components/BlackboxCharts.svelte` is at least 1 (words from the prototype; replace with the approved words if they differ and say so).
5. `grep -ci 'roll-up\|rollup\|downsampl\|bucket' web/src/components/BlackboxCharts.svelte` counts only identifiers and comments: `grep -n 'T\.' web/src/lib/blackbox*.ts | grep -ci 'roll-up\|downsampl'` is 0 (no jargon in user text).
6. `node tools/ci/check-parity-answer.mjs --base origin/develop --pr-body-file <body>` exits 0.
7. `node tools/completeness/check.mjs --mode pr --base origin/develop --head HEAD` exits 0.

## Parity

- CLI: `unravis blackbox series --resolution minute`.
- MCP: `blackbox_get_series` with `resolution`.
- Code mode: `unravis.blackbox_get_series` with `resolution`.
Parity eval: the chart reads the route that P-12's `TestBL1009SeriesMCPEqualsRoute` compares with the MCP and CLI doors; the e2e spec asserts the request body carries `resolution` for a 7-day window.
