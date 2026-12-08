# P-16 Blackbox view: "Pulled from this computer, last pulled ..."

> **DEFERRED LAST (owner order, 8 Dec 2026). Release label: later. This note overrides the Release and Wave fields below.** The owner's main flow is: the RC agent reaches the Salt master, the master reaches the minion, and the minion reaches that server's own Unravis. There is no common (central) Unravis for now. This packet belongs to the central flow (one PC Unravis copying Blackbox files from many servers, its saved-computer screens, the pull scheduler or keep-up-to-date), so it is NOT built in rc.84 or rc.85 and nothing in rc.84 or rc.85 waits for it. The rest of this packet is unchanged and is built only when the owner re-opens the central flow. Owner answers already given: D-2 (any server can be selected, no restriction; still no remote write without his typed message) and D-8 A (low priority and a short pause for scheduled copies only, after the security review approves the command).

Item folder: `.forge/bl-1010-central-pull/` (spec.md, decisions.md, context.md). Wave: W1 step 3 (UI). Risk: medium. Release: rc.85. Covers REQ-061, REQ-062, REQ-063, REQ-091, D-9. Needs the owner's approval of prototype P-04.

## Outcome

A saved Blackbox that came from a pull shows one line with the computer's name, the last pulled time, the state word and a "Pull now" button (disabled while its own request is in flight; a second pull answers "Already copying this computer."). The step 9 host reading card is untouched.

## Write scope

- `web/src/components/BlackboxPulledLine.svelte` (new)
- `web/src/components/BlackboxPanel.svelte` (one mount line; the prototype contract decides row or pop-up top, D-9)
- `web/src/components/BlackboxStatusDialog.svelte` (one mount line, only if D-9 chooses the pop-up; BL-1005 also edits this file, so merge order is noted in the PR)
- `web/src/lib/blackbox.ts` (a `pulled` lookup by `blackboxId` from the servers list)
- `web/src/lib/copy/blackboxPulledCopy.ts` (new: the new sentences of this packet)
- `tools/e2e/specs/blackbox-pulled-line.spec.ts` (new)

## Must not change

- Any file outside `## Write scope`.
- The approved prototype (`docs/prototypes/servers-keep-current/`): the build matches it or lists each deviation (`## Deviations` in the PR; build-fidelity gate).
- Anything the screen did before: every control of `ServersPage` and the Blackbox status pop-up keeps working (KNOWN-CONFUSIONS 2026-12-07).
- Words: no "minion", "job", "origin", "scrub" or "machine" on the first view (REQ-063), and no "Behind" or "Stopped" (recorder-health words).
- `web/src/components/BlackboxHostCard.svelte` (the two-window reading card).

## Changes

1. Match a saved Blackbox to a pull by `pullState.blackboxId` from `GET /api/servers` (no new route).
2. Show: "Pulled from BG-SRV-UK-01. Last pulled 12 minutes ago. Up to date." and the state words of REQ-062; "Pull now" starts the same manual pull as the Servers screen (route `POST /api/servers/{id}/pulls`).
3. Old time-stamped copies (D-7) are handled in P-18 only: this packet shows no remove button for them.
4. State words exactly as REQ-063 ("Up to date", "Not caught up", "Paused, will carry on", "Failed", "Never pulled", "Unknown"). UNVERIFIED mount file: `grep -n 'HostCard\|StatusDialog' web/src/components/BlackboxPanel.svelte` shows both are mounted there; the builder edits the one the approved contract names.

## Proof

- Real data path: the spec uses a fake servers list that carries `blackboxId`. Live: P-21 step 4 (the same entry before and after a second pull).

## Depends on

prototype BL-1011 approval (P-04) and its contract file. Approved when `docs/prototypes/registry.json` lists a screen with `"slug": "servers-keep-current"` and the file `docs/prototypes/contracts/servers-keep-current.md` exists. If either is missing, stop and do not build. Also P-01, P-07 (the name and one entry). Needs `decisions.md` D-1 and D-9 Status answered (D-9 is answered in the prototype round). Lane U (SHARED-RULES R1): this packet edits `BlackboxPanel.svelte`, `BlackboxStatusDialog.svelte` and `web/src/lib/blackbox.ts`, so it comes after BL-1009 P-18 (the last item before BL-1010 in the lane; BL-1005 also edits these files).

## Eval

1. Scope check: `git diff --name-only $BASE..HEAD | grep -vxF -f <(sed -n '/^## Write scope/,/^## Must not/s/^- `\([^`]*\)`.*/\1/p' .forge/bl-1010-central-pull/packets/P-16-*.md) | wc -l` prints 0 (`$BASE` = the `Base: <sha>` of the first commit, SHARED-RULES R3).
2. `cd tools/e2e && npx playwright test specs/blackbox-pulled-line.spec.ts` exits 0 and `cd tools/e2e && grep -c "test('BL-1010" specs/blackbox-pulled-line.spec.ts` prints 6 (never pulled, up to date, not caught up, paused will carry on, name clash copy, double click sends one request); every `test(` title starts with `BL-1010`.
3. `git diff --stat $BASE..HEAD -- web/src/components/BlackboxHostCard.svelte | wc -l` prints 0 (the host reading card is unchanged).
4. `cat web/src/components/BlackboxPanel.svelte web/src/components/BlackboxStatusDialog.svelte | grep -c '<BlackboxPulledLine'` prints 1 (one mount, chosen by the contract).
5. Parity eval: `go test ./internal/clicore/cmdtree -run 'TestServersListPullStateSharedWithMCP' -count=1 -v 2>&1 | grep -c '^--- PASS: '` prints 1 (created in P-02): the `blackboxId` the line matches on is a field of `servers_list`.
6. `node tools/prototypes/fidelity-gate.mjs --gate servers-keep-current --built <url of the built app> --out <dir>` then `... --check-verdicts` exits 0 (flags as in the header of `tools/prototypes/fidelity-gate.mjs`).
7. `cd web && npm run check` exits 0 and `cd web && npm test` exits 0.
8. `node tools/completeness/check.mjs --mode pr --base $BASE --head HEAD` exits 0 (R1: entry point, click path, named test containing the item id, live tag).
9. `bash tools/ci/prepush.sh` ends with the line `ready to push` (exit 0).

## Parity

- CLI: `unravis servers list` (shows `blackboxName` and last pulled) and `unravis blackbox status`.
- MCP: `servers_list` (same fields), `blackbox_get_status`.
- Code mode: `unravis.servers_list`.
- Eval: eval 5 above. "Pull now" write: CLI `unravis servers pull` (P-14); MCP and Code mode `later: BL-955`.
