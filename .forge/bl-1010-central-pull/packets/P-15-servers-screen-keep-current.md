# P-15 Servers screen: keep this computer up to date, last pulled

Wave: W1.U1 (UI). Risk: medium. Release: rc.85. Covers REQ-060, REQ-062, REQ-063. Needs the owner's approval of prototype P-04 in the BL-1011 round.

## Outcome

On the Servers screen, each folder row of a machine shows the last pulled time and state, and a switch "Keep this computer up to date" with the plain sentence and its settings (how often, how many days, how much per run). The switch calls the same route as the CLI. All states of REQ-062 exist.

## Write scope

- `web/src/components/servers/KeepCurrent.svelte` (new)
- `web/src/components/servers/HasMachine.svelte` (mount the new component in each folder row)
- `web/src/lib/serversApi.ts` (two calls: `keep` read and `setKeep`)
- `web/src/lib/servers.ts` (types for `pullState`, `keepCurrent`)
- `web/src/lib/serversFlow.svelte.ts` (load and refresh the state; poll while a run is waiting)
- `web/src/lib/copy/serversCopy.ts` (the new sentences)
- `web/tests/servers.test.cjs` (extend)
- `tools/e2e/specs/servers-keep-current.spec.ts` (new)

## Must not change

- Any file outside `## Write scope`.
- The approved prototype (`docs/prototypes/servers-keep-current/`): the build matches it or lists each deviation (`## Deviations` in the PR; build-fidelity gate).
- Anything the screen did before: every control of `ServersPage` and the Blackbox status pop-up keeps working (KNOWN-CONFUSIONS 2026-12-07).
- Words: no "minion", "job", "origin" or "scrub" on the first view (REQ-063).

## Changes

1. Add the component with states: never, running (progress), up to date (time, UTC on hover), behind (amber word plus time), stopped with "will carry on" and the resume numbers, failed with the plain reason from `srvClassify` text, off.
2. The switch is a real checkbox with a label; turning it on shows the three settings with their defaults (60 minutes, 30 days, 2 GiB, 1 MiB/s) and a one-sentence reminder that Unravis must be open for it to run (D-4 A).
3. Wire `serversApi.keep` and `serversApi.setKeep` to `GET` and `PUT /api/servers/{id}/keep-current`; refresh `pullState` from `GET /api/servers`.
4. More than 8 machines on the screen: no change here (P-18).
5. Copy follows REQ-063; every term has a title attribute help text.

## Proof

- Real data path: the Playwright spec runs against the real built app with the demo-off server and a fake `ServersService` (the route tests are MOCK, say so in the PR). Live click path from home: Servers drawer > the saved server > a machine > Keep this computer up to date, proven by P-21 step 5 on the owner's PC.
- Click path from the home screen for the PR: Home > More > Servers > saved server > machine > switch. The spec starts at home and follows it (R1).

## Depends on

prototype BL-1011 approval (P-04) and the contract `docs/prototypes/contracts/servers-keep-current.md` written right after approval (PIPELINE step 9), P-09 (route), P-01 (state in the list).

## Eval

1. `npx playwright test tools/e2e/specs/servers-keep-current.spec.ts` passes under 90 seconds and every `test(` title contains `BL-1010`.
2. `grep -c "test('BL-1010" tools/e2e/specs/servers-keep-current.spec.ts` is at least 8 (one per state: never, running, up to date, behind, stopped, failed, off, keyboard).
3. `node web/tests/servers.test.cjs` exits 0 and its output lists `keep` cases (state words are never "0" for a missing value).
4. `grep -rn "minion" web/src/components/servers/KeepCurrent.svelte web/src/lib/copy/serversCopy.ts | grep -v title= | grep -v '//' | wc -l` is 0 for the new strings (a title attribute may use the word).
5. Parity eval: `go test ./internal/clicore/cmdtree -run 'TestServersWriteMatchesRoute' -count=1` passes (P-14) and the spec asserts the same `keepCurrent` field names the CLI prints (`intervalMinutes`, `windowDays`, `capBytes`).
6. `node tools/prototypes/fidelity-gate.mjs --gate servers-keep-current --built <url of the built app> --out <dir>` then `... --check-verdicts` exits 0 (flags as in the header of `tools/prototypes/fidelity-gate.mjs`).
7. `cd web && npm run check` exits 0 and `cd web && npm test` exits 0.
8. `node tools/completeness/check.mjs --mode pr --base origin/develop --head HEAD` exits 0 (R1: entry point, click path, named test containing the item id, live tag).
9. `bash tools/ci/prepush.sh` ends with the line `ready to push` (exit 0).

## Parity

- CLI: `unravis servers keep-current` (writes, P-14) and `unravis servers list` (reads, P-02).
- MCP: `servers_list` (reads); the write is `later: BL-955`.
- Code mode: `unravis.servers_list` (reads); the write is `later: BL-955`.
- Eval: eval 5 above.
