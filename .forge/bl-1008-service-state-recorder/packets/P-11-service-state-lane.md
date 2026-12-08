# P-11 The "Service state" lane in the Blackbox charts

**Wave** W1 (waits for the owner's approval of the prototype in the BL-1011 round). **Release** rc.85. **Risk** medium (UI; fidelity gate). **Spec** REQ-019, REQ-020, REQ-021.

## Outcome

In the Blackbox charts, a lane group "Windows services" shows each watched service as a step line or coloured band with word legend, change markers with the time in the tooltip, restart ticks, and honest gaps. It reads the same series route and change list as the CLI and MCP and looks like the approved prototype.

## Write scope

UNVERIFIED file names for the new component; the existing ones were found by grep (`web/src/components/BlackboxCharts.svelte`, `web/src/lib/blackboxSeries.ts`, `tools/e2e/specs/bb-charts.spec.ts`).

- `web/src/lib/blackboxSeries.ts` (`GROUP_TITLES` entry `services`, plain names, the state words)
- `web/src/lib/blackboxServices.ts` (new: state words and colours, change markers from `serviceChanges`, first-screen sentence)
- `web/src/components/ServiceStateLane.svelte` (new, name may follow the prototype)
- `web/src/components/BlackboxCharts.svelte` (mount the lane, lane picker and check picker entry)
- `web/tests/blackboxServices.test.cjs` (new unit test of the word and colour table)
- `tools/e2e/specs/bb-services-lane.spec.ts` (new; test titles carry `BL-1008`)
- `docs/prototypes/registry.json` (the build line for the fidelity gate)
- `docs/prototypes/reviews/bl-1008-services-ui-r1.md` (the fresh reviewer's report)

## Must not change

- The other lanes and their order, the zoom and time-axis code, the series route and its answer (P-04 owns them).
- `web/dist` and any generated bundle (never committed by hand: PR template).
- The approved prototype files.

## Changes

1. Build the lane exactly as the approved prototype (`Depends on`), including the empty, loading, error, many, long-name and keyboard states of REQ-020.
2. Words and tooltips from REQ-021; Windows' number only in a tooltip next to its word.
3. A gap is a gap; "could not be read" and "not installed" have their own look, never the look of "stopped".
4. The lane picker and the check picker list "Windows services".
5. Unit test of the table (every number 0 to 7 has a word, a colour and a tooltip; no number is shown alone).
6. Playwright spec: mocks the series route with a service that stops and starts, follows the click path from home (`Home > More > Blackbox > (a Blackbox) > What happened`, then the lane), reads the words, tabs through the markers.
7. PR body has `## Parity` (below), `## Deviations from the approved prototype`, and the screenshot report read by a fresh reviewer.

## Proof

Mock proof by the spec; live proof by P-12 on a real recording. Build-fidelity gate: `node tools/prototypes/fidelity-gate.mjs` for the registered prototype (the exact arguments come from `docs/prototypes/registry.json` after the prototype is registered; UNVERIFIED until BL-1011 registers it).

## Depends on

Prototype BL-1011 approval (not buildable before). P-04 (the route), P-05 (the change list through the doors), P-10 (so the parity text is true when this merges).

## Eval

1. `npx playwright test tools/e2e/specs/bb-services-lane.spec.ts` exits 0 in under 90 seconds and `grep -c "BL-1008" tools/e2e/specs/bb-services-lane.spec.ts` is at least 3 (run from `tools/e2e` as the other specs are; UNVERIFIED exact runner line: copy the one used for `bb-charts.spec.ts` in `docs/prototypes/PIPELINE.md`).
2. `cd web && node --test tests/blackboxServices.test.cjs` exits 0.
3. `cd web && npm run check` exits 0.
4. `node tools/completeness/check.mjs --mode pr --base origin/develop --head HEAD` exits 0.
5. `node tools/ci/check-parity-answer.mjs --base origin/develop --pr-body-file <pr body file>` exits 0.
6. `grep -c "services" web/src/lib/blackboxSeries.ts` is at least 1.
7. `node tools/prototypes/fidelity-gate.mjs` for the registered prototype exits 0 (arguments from the registry).
8. `bash tools/ci/prepush.sh` ends with "ready to push".

## Parity

- CLI: `unravis blackbox series --group services` and `unravis blackbox events` (the lane reads the same series and the same `serviceChanges`).
- MCP: `blackbox_get_series` (group `services`) and `blackbox_get_events` (`serviceChanges`).
- Code mode: `unravis.blackbox_get_series` and `unravis.blackbox_get_events`.
