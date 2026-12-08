# P-17 "Use in this case" files logs that name no computer under the computer they were pulled from

> **DEFERRED LAST (owner order, 8 Dec 2026). Release label: later. This note overrides the Release and Wave fields below.** The owner's main flow is: the RC agent reaches the Salt master, the master reaches the minion, and the minion reaches that server's own Unravis. There is no common (central) Unravis for now. This packet belongs to the central flow (one PC Unravis copying Blackbox files from many servers, its saved-computer screens, the pull scheduler or keep-up-to-date), so it is NOT built in rc.84 or rc.85 and nothing in rc.84 or rc.85 waits for it. The rest of this packet is unchanged and is built only when the owner re-opens the central flow. Owner answers already given: D-2 (any server can be selected, no restriction; still no remote write without his typed message) and D-8 A (low priority and a short pause for scheduled copies only, after the security review approves the command).

Item folder: `.forge/bl-1010-central-pull/` (spec.md, decisions.md, context.md). Wave: W1 step 3 (UI). Risk: medium. Release: rc.85. Covers REQ-011, REQ-012, REQ-013, REQ-014, REQ-015, REQ-086. Needs the owner's approval of prototype P-04.

## Outcome

In the "Use in this case" dialog, a pulled log (the check says `computer.pulled` is true) whose check says `computer.state` `none` is imported with the host set to the computer's minion id; if that name is not on the computer list, one entry is added first. A log that names an unlisted computer keeps today's fix card and is never filed under the machine. A file that is not recorded as pulled (copied in by hand) keeps today's rule and the dialog says it was not pulled by Unravis. The dialog says what was done in plain words.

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
- Words: no "minion", "job", "origin", "scrub" or "machine" on the first view (REQ-063).
- `ComputerFix.svelte` and `saveHost` behavior for the import popup (reuse them, do not edit).

## Changes

1. `checkLogs` keeps `{file, importer, computer}` from the check report (P-03). `addTimeline` passes `host: group.target.machine` ONLY when `computer.state === 'none'` and `computer.pulled` is true (REQ-086); for `listed` it passes `''` as today; for `unlisted`, and for `none` with `pulled` false, the file is not filed under the computer: it appears in `skipped` with the existing reason text so the person gets the "not on your computer list" fix, and (when not pulled) one extra sentence "This file was not pulled by Unravis."
2. If the machine id is not yet a label or alias on the computer list (match with the BL-979 HostKey rules, `hostMinionAlias.test.cjs`), call `saveHost(machine, zone, needsNoZone)` once before importing, only when at least one log needs it (REQ-013). A kind that needs a zone (`hostNeed === 'host-tz'`) asks for it first.
3. Add one sentence to the dialog before the Add button (REQ-015).
4. Never write the list when no log needs it (a Blackbox-only group writes nothing).

## Proof

- Real data path: the Playwright spec drives the real dashboard handler with a fake `ServersService` and real check and import routes (the fixtures are an HTTPERR-shaped log that names no computer and an IIS log that names `OTHER-HOST`). Live: P-21 step 7 with a real UK-01 HTTPERR file.

## Depends on

prototype BL-1011 approval (P-04) and its contract file. Approved when `docs/prototypes/registry.json` lists a screen with `"slug": "servers-keep-current"` and the file `docs/prototypes/contracts/servers-keep-current.md` exists. If either is missing, stop and do not build. Also P-03. Needs `decisions.md` D-1 Status answered. No lane place (SHARED-RULES R1).

## Eval

1. Scope check: `git diff --name-only $BASE..HEAD | grep -vxF -f <(sed -n '/^## Write scope/,/^## Must not/s/^- `\([^`]*\)`.*/\1/p' .forge/bl-1010-central-pull/packets/P-17-*.md) | wc -l` prints 0 (`$BASE` = the `Base: <sha>` of the first commit, SHARED-RULES R3).
2. `node web/tests/serversFiling.test.cjs` exits 0; the file holds the six cases `none-lists-minion`, `none-already-listed`, `listed-unchanged`, `unlisted-keeps-fix`, `fqdn-minion-matches-short-name`, `none-but-not-pulled-keeps-rule` (`grep -c "test('" web/tests/serversFiling.test.cjs` prints 6; created here).
3. `cd tools/e2e && npx playwright test specs/servers-log-filing.spec.ts` exits 0; every title starts with `BL-1010`; `grep -c "BL-1010 a log naming OTHER-HOST is not filed under the computer" specs/servers-log-filing.spec.ts` prints 1 (run from `tools/e2e`).
4. `grep -c "state === 'none'" web/src/lib/serversTimeline.ts` is at least 1 (it is 0 before this packet) and `grep -c "pulled" web/src/lib/serversTimeline.ts` is at least 1.
5. `go test ./internal/server -run 'TestImportCheckComputer' -count=1 -v 2>&1 | grep -c -- '--- PASS: TestImportCheckComputer/'` prints 7 (P-03; its golden is the input of the web test).
6. Parity eval: `later: BL-954` has no command to run; the eval is that the PR `## Parity` section carries exactly that text and `node tools/completeness/check.mjs --mode pr --base $BASE --head HEAD` exits 0.
7. `node tools/prototypes/fidelity-gate.mjs --gate servers-keep-current --built <url of the built app> --out <dir>` then `... --check-verdicts` exits 0 (flags as in the header of `tools/prototypes/fidelity-gate.mjs`).
8. `cd web && npm run check` exits 0 and `cd web && npm test` exits 0.
9. `bash tools/ci/prepush.sh` ends with the line `ready to push` (exit 0).

## Parity

- CLI: `later: BL-954`, reason: importing a log from the command line with `--yes` is that item; there is no CLI check or import today.
- MCP: `no: importing a log into a case is an owner operation that MCP never does`.
- Code mode: `no: same reason as MCP`.
- Eval: eval 6 above.
