# P-17 "Use in this case" files logs that name no computer under the machine

Wave: W1.U1 (UI). Risk: medium. Release: rc.85. Covers REQ-011, REQ-012, REQ-013, REQ-014, REQ-015. Needs the owner's approval of prototype P-04.

## Outcome

In the "Use in this case" dialog, a pulled log whose check says `computer.state` `none` is imported with the host set to the machine's minion id; if that name is not on the computer list, one entry is added first. A log that names an unlisted computer keeps today's fix card and is never filed under the machine. The dialog says what was done in plain words.

## Write scope

- `web/src/lib/serversTimeline.ts`
- `web/src/lib/cases.ts` (only the check-verdict type: add `computer`)
- `web/src/components/servers/UseTimeline.svelte` (the one sentence and the zone ask for a kind that needs it)
- `web/src/lib/copy/serversFilingCopy.ts` (new)
- `web/tests/serversFiling.test.cjs` (new)
- `tools/e2e/specs/servers-log-filing.spec.ts` (new)

## Must not change

- Any file outside `## Write scope`.
- The approved prototype (`docs/prototypes/servers-keep-current/`): the build matches it or lists each deviation (`## Deviations` in the PR; build-fidelity gate).
- Anything the screen did before: every control of `ServersPage` and the Blackbox status pop-up keeps working (KNOWN-CONFUSIONS 2026-12-07).
- Words: no "minion", "job", "origin" or "scrub" on the first view (REQ-063).
- `ComputerFix.svelte` and `saveHost` behavior for the import popup (reuse them, do not edit).

## Changes

1. `checkLogs` keeps `{file, importer, computer}` from the check report (P-03). `addTimeline` passes `host: group.target.machine` ONLY when `computer.state === 'none'`; for `listed` it passes `''` as today; for `unlisted` the file is not imported and appears in `skipped` with the existing reason text so the person gets the "not on your computer list" fix.
2. If the machine id is not yet a label or alias on the computer list (match with the BL-979 HostKey rules, `hostMinionAlias.test.cjs`), call `saveHost(machine, zone, needsNoZone)` once before importing, only when at least one log needs it (REQ-013). A kind that needs a zone (`hostNeed === 'host-tz'`) asks for it first.
3. Add one sentence to the dialog before the Add button (REQ-015).
4. Never write the list when no log needs it (a Blackbox-only group writes nothing).

## Proof

- Real data path: the Playwright spec drives the real dashboard handler with a fake `ServersService` and real check and import routes (the fixtures are an HTTPERR-shaped log that names no computer and an IIS log that names `OTHER-HOST`). Live: P-21 step 7 with a real UK-01 HTTPERR file.

## Depends on

prototype BL-1011 approval (P-04) and its contract file, P-03.

## Eval

1. `node web/tests/serversFiling.test.cjs` exits 0 and prints the cases `none-lists-minion`, `none-already-listed`, `listed-unchanged`, `unlisted-keeps-fix`, `fqdn-minion-matches-short-name`.
2. `npx playwright test tools/e2e/specs/servers-log-filing.spec.ts` passes under 90 seconds; titles contain `BL-1010`; one title is `BL-1010 a log naming OTHER-HOST is not filed under the machine`.
3. `grep -c "host: ''" web/src/lib/serversTimeline.ts` is 1 (only the `listed` path still passes an empty host).
4. `go test ./internal/server -run 'TestImportCheckComputer' -count=1` passes (P-03 golden is the input of the web test).
5. Parity eval: `later: BL-954` has no command to run; the eval is that the PR `## Parity` section carries exactly that text and `node tools/completeness/check.mjs --mode pr --base origin/develop --head HEAD` exits 0.
6. `node tools/prototypes/fidelity-gate.mjs --gate servers-keep-current --built <url of the built app> --out <dir>` then `... --check-verdicts` exits 0 (flags as in the header of `tools/prototypes/fidelity-gate.mjs`).
7. `cd web && npm run check` exits 0 and `cd web && npm test` exits 0.
8. `node tools/completeness/check.mjs --mode pr --base origin/develop --head HEAD` exits 0 (R1: entry point, click path, named test containing the item id, live tag).
9. `bash tools/ci/prepush.sh` ends with the line `ready to push` (exit 0).

## Parity

- CLI: `later: BL-954`, reason: importing a log from the command line with `--yes` is that item; there is no CLI check or import today.
- MCP: `no: importing a log into a case is an owner operation that MCP never does`.
- Code mode: `no: same reason as MCP`.
- Eval: eval 5 above.
