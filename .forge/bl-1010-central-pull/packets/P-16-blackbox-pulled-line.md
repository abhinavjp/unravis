# P-16 Blackbox view: "Pulled from this computer, last pulled ..."

Wave: W1.U1 (UI). Risk: medium. Release: rc.85. Covers REQ-061, REQ-062, D-7, D-9. Needs the owner's approval of prototype P-04.

## Outcome

A saved Blackbox that came from a pull shows one line with the computer's name, the last pulled time, the state word and a "Pull now" button. The step 9 host reading card is untouched.

## Write scope

- `web/src/components/BlackboxPulledLine.svelte` (new)
- `web/src/components/BlackboxPanel.svelte` (one mount line; the prototype contract decides row or pop-up top, D-9)
- `web/src/components/BlackboxStatusDialog.svelte` (one mount line, only if D-9 chooses the pop-up; BL-1005 also edits this file, so merge order is noted in the PR)
- `web/src/lib/blackbox.ts` (a `pulled` lookup by `blackboxId` from the servers list)
- `web/src/lib/copy/blackboxCopy.ts` (the new sentences)
- `tools/e2e/specs/blackbox-pulled-line.spec.ts` (new)

## Must not change

- Any file outside `## Write scope`.
- The approved prototype (`docs/prototypes/servers-keep-current/`): the build matches it or lists each deviation (`## Deviations` in the PR; build-fidelity gate).
- Anything the screen did before: every control of `ServersPage` and the Blackbox status pop-up keeps working (KNOWN-CONFUSIONS 2026-12-07).
- Words: no "minion", "job", "origin" or "scrub" on the first view (REQ-063).
- `web/src/components/BlackboxHostCard.svelte` (the two-window reading card).

## Changes

1. Match a saved Blackbox to a pull by `pullState.blackboxId` from `GET /api/servers` (no new route).
2. Show: "Pulled from BG-SRV-UK-01. Last pulled 12 minutes ago. Up to date." and the state words of REQ-062; "Pull now" starts the same manual pull as the Servers screen (route `POST /api/servers/{id}/pulls`).
3. D-7: when the list has entries named with `(pulled `, show "N older copies from earlier pulls" and a Remove button with a count and a confirm; this uses the existing Blackbox remove route (UNVERIFIED which route: `grep -n 'remove' web/src/lib/blackbox.ts`).
4. UNVERIFIED mount file: `grep -n 'HostCard\|StatusDialog' web/src/components/BlackboxPanel.svelte` shows both are mounted there; the builder edits the one the approved contract names.

## Proof

- Real data path: the spec uses a fake servers list that carries `blackboxId`. Live: P-21 step 4 (the same entry before and after a second pull).

## Depends on

prototype BL-1011 approval (P-04) and its contract file, P-01, P-07 (the name and one entry).

## Eval

1. `npx playwright test tools/e2e/specs/blackbox-pulled-line.spec.ts` passes under 90 seconds and every title contains `BL-1010`.
2. `grep -c "test('BL-1010" tools/e2e/specs/blackbox-pulled-line.spec.ts` is at least 6 (never pulled, up to date, behind, stopped, name clash copy, old copies).
3. `git diff --stat origin/develop -- web/src/components/BlackboxHostCard.svelte | wc -l` is 0 (the host reading card is unchanged).
4. `grep -c 'BlackboxPulledLine' web/src/components/BlackboxPanel.svelte web/src/components/BlackboxStatusDialog.svelte` totals 1 (one mount, chosen by the contract).
5. Parity eval: `go test ./internal/server -run 'TestServersListPullStateSharedWithMCP' -count=1` passes (P-02): the `blackboxId` the line matches on is a field of `servers_list`.
6. `node tools/prototypes/fidelity-gate.mjs --gate servers-keep-current --built <url of the built app> --out <dir>` then `... --check-verdicts` exits 0 (flags as in the header of `tools/prototypes/fidelity-gate.mjs`).
7. `cd web && npm run check` exits 0 and `cd web && npm test` exits 0.
8. `node tools/completeness/check.mjs --mode pr --base origin/develop --head HEAD` exits 0 (R1: entry point, click path, named test containing the item id, live tag).
9. `bash tools/ci/prepush.sh` ends with the line `ready to push` (exit 0).

## Parity

- CLI: `unravis servers list` (shows `blackboxName` and last pulled) and `unravis blackbox status`.
- MCP: `servers_list` (same fields), `blackbox_get_status`.
- Code mode: `unravis.servers_list`.
- Eval: eval 5 above. "Pull now" write: CLI `unravis servers pull` (P-14); MCP and Code mode `later: BL-955`.
