# P-11 The "Windows services" lane in the Blackbox charts

**Item folder** `.forge/bl-1008-service-state-recorder/` (spec.md, decisions.md, context.md). Run every Eval in Git Bash from the repository root, except lines starting `cd`, which run from the folder they name. `$BASE` is the commit the builder branched from; the builder writes `Base: <sha>` in the first commit message (SHARED-RULES R3).
**Wave** W1 (waits for the owner's approval of the prototype in the BL-1011 round). **Release** rc.85. **Risk** medium (UI; fidelity gate). **Spec** REQ-019, REQ-020, REQ-021.

## Outcome

In the Blackbox charts, a lane group "Windows services" shows each watched service as a step line or coloured band with word legend, change markers with the time in the tooltip, restart ticks, honest gaps and a one-line note for names not found and names left out. It reads the same series route and change list as the CLI and MCP and looks like the approved prototype.

## Write scope

UNVERIFIED file names for the new component (the prototype does not exist yet); the existing ones were found by grep (`web/src/components/BlackboxCharts.svelte`, `web/src/lib/blackboxSeries.ts`, `tools/e2e/specs/bb-charts.spec.ts`). Eight files:

- `web/src/lib/blackboxSeries.ts` (`GROUP_TITLES` entry `services` = "Windows services", plain names, the state words)
- `web/src/lib/blackboxServices.ts` (new: state words and colours, change markers from `serviceChanges`, notes from `serviceNotes`, first-screen sentence)
- `web/src/components/ServiceStateLane.svelte` (new, name may follow the prototype)
- `web/src/components/BlackboxCharts.svelte` (mount the lane, lane picker and check picker entry)
- `web/tests/blackboxServices.test.cjs` (new unit test of the word and colour table)
- `tools/e2e/specs/bb-services-lane.spec.ts` (new; test titles start `BL-1008-01:`, `BL-1008-02:`, and so on, so `run-e2e.ps1 -Only BL-1008-01,BL-1008-02,...` matches them: the runner needs the id followed by a colon, `tools/e2e/run-e2e.ps1:31`)
- `docs/prototypes/registry.json` (the build line for the fidelity gate)
- `docs/prototypes/reviews/bl-1008-services-ui-r1.md` (the fresh reviewer's report)

## Must not change

- The other lanes and their order, the zoom and time-axis code, the series route and its answer (P-04 owns them).
- `web/dist` and any generated bundle (never committed by hand: PR template).
- The approved prototype files.

## Changes

1. Build the lane exactly as the approved prototype (`Depends on`), including the empty, loading, error, many, long-name and keyboard states of REQ-020.
2. Words and tooltips from REQ-021; Windows' number only in a tooltip next to its word. One name everywhere on screen: "Windows services" (lane, check and picker); never "Service state".
3. A gap is a gap; "could not be read" and "not installed" have their own look, never the look of "stopped".
4. The lane picker and the check picker list "Windows services".
5. The lane note lists `serviceNotes`: "Added, not found on this host: ..." and "Left out because more than 16 matched: ...".
6. Unit test of the table (every number 0 to 7 has a word, a colour and a tooltip; no number is shown alone).
7. Playwright spec: mocks the series route with a service that stops and starts, follows the click path from home (`Home > More > Blackbox > (a Blackbox) > What happened`, then the lane), reads the words, tabs through the markers.
8. The web catalogue `web/src/lib/blackboxCatalogue.ts` (the Record wizard's list) gets no entry in this packet: UNVERIFIED whether a test ties it to `catalogue.go` (grep of `web/tests`, `tools/ci` and `internal` for `blackboxCatalogue` found none); the BL-746 wizard item owns it.
9. PR body has `## Parity` (below), `## Deviations from the approved prototype`, a What's new fragment (JSON, `docs/whatsnew/README.md`) and the screenshot report read by a fresh reviewer.

## Proof

Mock proof by the spec; live proof by P-12 on a real recording. Build-fidelity gate: `node tools/prototypes/fidelity-gate.mjs` for the registered prototype (the exact arguments come from `docs/prototypes/registry.json` after the prototype is registered; UNVERIFIED until BL-1011 registers it).

## Depends on

- Prototype approval (not buildable before). Approved means: `docs/prototypes/contracts/blackbox-charts-services.md` exists and cites the owner's approval (27 Dec 2026, cmsg_01DwkXosespyiK2P96Piv7XHEtX6h8byKgMfGriH57seVx, of `web/prototype/blackbox-charts-services-PROTOTYPE.html` at a50ca50de). If it is missing, stop. `docs/prototypes/registry.json` holds fidelity-gate build lines, not approvals: this packet adds the lane's build line (Write scope) together with its attestation.
- P-04 (the route), P-13 and P-05 (the change list and notes through the doors), P-10 (so the parity text is true when this merges).
- Lane U (SHARED-RULES R1): edits `web/src/components/BlackboxCharts.svelte`, `web/src/lib/blackboxSeries.ts` and `docs/prototypes/registry.json`; starts after the last packet of BL-1002 to BL-1007 that edits any of these files is merged (for the chart files that is BL-1005 P-10) and rebases on develop first. BL-1009 P-18 starts after this packet.

## Eval

1. `cd tools/e2e && npx playwright test specs/bb-services-lane.spec.ts --reporter=line` exits 0 in under 90 seconds, and `grep -c "BL-1008-0" tools/e2e/specs/bb-services-lane.spec.ts` (from the repository root) is at least 3.
2. `cd web && node --test tests/blackboxServices.test.cjs` exits 0.
3. `cd web && npm run check` exits 0.
4. `node tools/completeness/check.mjs --mode pr --base $BASE --head HEAD` exits 0.
5. `node tools/ci/check-parity-answer.mjs --base $BASE --pr-body-file <pr body file>` exits 0.
6. `grep -c "services" web/src/lib/blackboxSeries.ts` is at least 1.
7. `grep -rn "Service state" web/src/lib/blackboxSeries.ts web/src/lib/blackboxServices.ts web/src/components/ServiceStateLane.svelte` prints nothing (grep exit 1: one name on screen).
8. `node tools/prototypes/fidelity-gate.mjs` for the registered prototype exits 0 (arguments from the registry).
9. `bash tools/ci/prepush.sh` ends with "ready to push".
10. Scope: `git diff --name-only $BASE..HEAD | grep -vxFf <(sed -n '/^## Write scope/,/^## Must not change/p' .forge/bl-1008-service-state-recorder/packets/P-11-service-state-lane.md | grep -o '`[^`]*`' | tr -d '`')` prints nothing (the build line of `registry.json` and the fresh reviewer's report are in the scope).

## Parity

- CLI: `unravis blackbox series --group services` and `unravis blackbox events` (the lane reads the same series and the same `serviceChanges`).
- MCP: `blackbox_get_series` (group `services`) and `blackbox_get_events` (`serviceChanges`).
- Code mode: `unravis.blackbox_get_series` and `unravis.blackbox_get_events`.
