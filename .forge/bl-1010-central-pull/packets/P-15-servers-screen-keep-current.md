# P-15 Servers screen: keep this computer up to date, last pulled

> **DEFERRED LAST (owner order, 8 Dec 2026). Release label: later. This note overrides the Release and Wave fields below.** The owner's main flow is: the RC agent reaches the Salt master, the master reaches the minion, and the minion reaches that server's own Unravis. There is no common (central) Unravis for now. This packet belongs to the central flow (one PC Unravis copying Blackbox files from many servers, its saved-computer screens, the pull scheduler or keep-up-to-date), so it is NOT built in rc.84 or rc.85 and nothing in rc.84 or rc.85 waits for it. The rest of this packet is unchanged and is built only when the owner re-opens the central flow. Owner answers already given: D-2 (any server can be selected, no restriction; still no remote write without his typed message) and D-8 A (low priority and a short pause for scheduled copies only, after the security review approves the command).

Item folder: `.forge/bl-1010-central-pull/` (spec.md, decisions.md, context.md). Wave: W1 step 5 (UI). Risk: medium. Release: rc.85. Covers REQ-060, REQ-062, REQ-063, REQ-081 to REQ-084, REQ-091 to REQ-093. Needs the owner's approval of prototype P-04 in the BL-1011 round.

## Outcome

On the Servers screen, each folder row of a computer shows the last pulled time and state, and a switch "Keep this computer up to date" with the plain sentence and its settings (how often, how many days, how much per run). The switch calls the same route as the CLI. All states of REQ-062 exist, and so do the safeguards: the first-copy estimate, the confirm before a smaller window deletes local files, the confirm when 5 or more computers are already on, the paused, low-disk, not-copying and clock sentences, and a double click that sends one request.

## Write scope

- `web/src/components/servers/KeepCurrent.svelte` (new)
- `web/src/components/servers/HasMachine.svelte` (mount the new component in each folder row)
- `web/src/lib/serversApi.ts` (two calls: `keep` read and `setKeep`)
- `web/src/lib/servers.ts` (types for `pullState`, `keepCurrent`)
- `web/src/lib/serversFlow.svelte.ts` (load and refresh the state; poll while a run is waiting)
- `web/src/lib/copy/serversKeepCopy.ts` (new: every new sentence of this item for the Servers screen; P-18 adds its own sentences here later)
- `web/tests/servers.test.cjs` (extend)
- `tools/e2e/specs/servers-keep-current.spec.ts` (new)
- `docs/ui/entrypoints.json` (turn the two `keep-current` route entries of P-09 into `ui` entries)
- `docs/ui/BACKEND-ONLY.md` (remove the two lines P-09 added)

## Must not change

- Any file outside `## Write scope`.
- The approved prototype (`docs/prototypes/servers-keep-current/`): the build matches it or lists each deviation (`## Deviations` in the PR; build-fidelity gate).
- Anything the screen did before: every control of `ServersPage` and the Blackbox status pop-up keeps working (KNOWN-CONFUSIONS 2026-12-07).
- Words: no "minion", "job", "origin", "scrub" or "machine" on the first view (REQ-063), and no "Behind" or "Stopped" (those words are for recorder health).

## Changes

1. Add the component with the states and exactly these words (REQ-063): Never pulled, running (progress), Up to date (time, UTC on hover), Not caught up (amber word plus time), Paused, will carry on (with the resume numbers), Failed (the plain reason from `srvClassify` text), Unknown, and off. The JSON codes (`up-to-date`, `behind`, `stopped`) map to these words in `serversKeepCopy.ts`.
2. The switch is a real checkbox with a label; turning it on shows the three settings with their defaults (60 minutes, 30 days, 2 GiB, 1 MiB/s), the first-copy sentence from the route's `estimate` ("The first copy of this computer may take about N hours; M computers are ahead of it") and a one-sentence reminder that Unravis must be open for it to run (D-4 A). The control is disabled while its own request is in flight, so a double click sends one request (REQ-091).
3. Confirms (D-10, REQ-081, REQ-083): save first with `apply` false; if the answer carries `wouldRemove`, show "The next runs will remove N files (X GB) from this PC. This cannot be undone once the server has rotated those days out." with Keep and Remove buttons; if it carries `computersAhead` of 5 or more, show the queue sentence and ask to confirm; only then send `apply` true with `confirm` true.
4. Show the marker sentences: `skipped` `low-disk` ("Skipped: the PC drive is nearly full."), `paused` ("Paused after 3 refusals. Ask the Salt master administrator to allow this computer." and a "Try again" button that saves the choice), `keepCurrent.notCopying` ("Not copying: this computer is no longer in the saved list" or "the server's key changed", with "Turn it off"), `reason` `clock-looks-wrong` ("The clock on this PC looks wrong."), `trimNote` (one plain sentence each), and the total bytes staged across all computers. A refused value shows the sentence the route returns.
5. Wire `serversApi.keep` and `serversApi.setKeep` to `GET` and `PUT /api/servers/{id}/keep-current`; refresh `pullState` from `GET /api/servers`.
6. More than 8 computers on the screen: no change here (P-18).
7. Copy follows REQ-063; every term has a title attribute help text. Update the comment at `web/src/lib/servers.ts:727` that says pulled Blackbox sets are named `<server> / <machine> (pulled 26 Nov 14:20)`: after P-07 they are named by the computer's name. (`MAX_MACHINES` was changed by P-19.)
8. Flip the two `keep-current` entries in `docs/ui/entrypoints.json` to `{"ui":"Home > More > Servers > Get recordings"}` style click paths that really reach the switch, and remove the two lines in `docs/ui/BACKEND-ONLY.md`.

## Proof

- Real data path: the Playwright spec runs against the real built app with the demo-off server and a fake `ServersService` (the route tests are MOCK, say so in the PR). Live click path from home: Servers drawer > the saved server > a computer > Keep this computer up to date, proven by P-21 step 5 on the owner's PC.
- Click path from the home screen for the PR: Home > More > Servers > saved server > computer > switch. The spec starts at home and follows it (R1).

## Depends on

prototype BL-1011 approval (P-04). Approved when `docs/prototypes/registry.json` lists a screen with `"slug": "servers-keep-current"` and the file `docs/prototypes/contracts/servers-keep-current.md` exists. If either is missing, stop and do not build. Also P-09 (route), P-01 (state in the list), P-22 (the CLI field-name proof of eval 5), P-19 (`web/src/lib/servers.ts`: P-19 changes the constants first, this packet then edits the comment at line 727). Needs `decisions.md` D-1 and D-10 Status answered; if D-10 is still open, build A. Lane U (SHARED-RULES R1, R1b): this packet turns the two `keep-current` entries P-09 added from `backendOnly` into `ui` entries, which is an edit of existing lines, not an addition, so it is a lane U packet: it comes after the earlier items' lane U packets that edit `docs/ui/entrypoints.json` (the last of them is BL-1009 P-18).

## Eval

1. Scope check: `git diff --name-only $BASE..HEAD | grep -vxF -f <(sed -n '/^## Write scope/,/^## Must not/s/^- `\([^`]*\)`.*/\1/p' .forge/bl-1010-central-pull/packets/P-15-*.md) | wc -l` prints 0 (`$BASE` = the `Base: <sha>` of the first commit, SHARED-RULES R3).
2. `cd tools/e2e && npx playwright test specs/servers-keep-current.spec.ts` exits 0 and `cd tools/e2e && grep -c "test('BL-1010" specs/servers-keep-current.spec.ts` prints 17 (one title per state and safeguard: never pulled, running, up to date, not caught up, paused will carry on, failed, unknown, off, keyboard, paused after refusals, low disk, not copying, clock wrong, lower-window confirm, queue confirm, double click sends one request, refused value sentence) and every `test(` title starts with `BL-1010`.
3. `node web/tests/servers.test.cjs` exits 0 and `grep -c "test('keep" web/tests/servers.test.cjs` is at least 5 (created here: cases for the state words, the confirm numbers and the estimate; a missing value is never "0").
4. `grep -rniE "minion|machine|behind|stopped|origin|scrub" web/src/components/servers/KeepCurrent.svelte web/src/lib/copy/serversKeepCopy.ts | grep -v 'title=' | grep -v '^[^:]*:[0-9]*:\s*//' | wc -l` prints 0 (no banned word in a new string; a `title=` hover or a code comment may use one).
5. Parity eval: `go test ./internal/clicore/cmdtree -run 'TestServersWriteMatchesRoute' -count=1 -v 2>&1 | grep -c '^--- PASS: '` prints 1 (P-22) and the spec asserts the same `keepCurrent` field names the CLI prints (`intervalMinutes`, `windowDays`, `capBytes`).
6. `node tools/prototypes/fidelity-gate.mjs --gate servers-keep-current --built <url of the built app> --out <dir>` then `... --check-verdicts` exits 0 (flags as in the header of `tools/prototypes/fidelity-gate.mjs`).
7. `cd web && npm run check` exits 0 and `cd web && npm test` exits 0.
8. `go test ./internal/server -run 'TestEntrypointsCoverEverything|TestBackendOnlyDocListsEveryGap' -count=1 -v 2>&1 | grep -c '^--- PASS: '` prints 2.
9. `node tools/completeness/check.mjs --mode pr --base $BASE --head HEAD` exits 0 (R1: entry point, click path, named test containing the item id, live tag).
10. `bash tools/ci/prepush.sh` ends with the line `ready to push` (exit 0).

## Parity

- CLI: `unravis servers keep-current` (writes, P-22) and `unravis servers list` (reads, P-02).
- MCP: `servers_list` (reads); the write is `later: BL-955`.
- Code mode: `unravis.servers_list` (reads); the write is `later: BL-955`.
- Eval: eval 5 above.
