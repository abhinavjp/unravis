# Settings changes and Bundle from the app, through Salt (design note)

Status: design for owner approval, 28 Nov 2026. Covers the Blackbox page tabs "Settings changes" and "Bundle" (BL-698, BL-618, BL-695). No write path is built until this note is approved.

## 1. Decision: reuse the Go remote layer, do not write a second client

The owner chose "a new Go Salt client" (28 Nov). One already exists, unmerged, on branch `claude/project-thread-xk605v` (the Servers feature, about 13,000 lines): `internal/remote/saltmaster` (Salt over SSH to the master), `sshdirect` (direct SSH), `registry` (sealed server list), `grammar` (the command rules shared with the PowerShell tool), `pull` (hash-checked, resumable, scrubbed copies), `service`, and `docs/remote/SERVERS-DESIGN.md`. A second client would duplicate it and split the security review. So:

- Settings changes and Bundle are two new callers of that layer, added after it lands on develop.
- Until it lands, the only work that does not depend on it is this note and the read-only History view's server shape (section 5).

## 2. Transport

App PC to the Salt master over SSH, then `salt '<exact minion id>' cmd.run` with one fixed `unravis-blackbox` verb. The same shape the PowerShell tool already ran live on BG-SRV-UK-01 (rc.69 update, 28 Nov). No agent, no port opened on the server.

## 3. Trust and credentials

- Host key: pinned SHA256 fingerprint, compared by the owner once. A changed key is a hard stop. No trust on first use, no `InsecureIgnoreHostKey`.
- Credentials live only in the sealed server registry (`servers.dat`, same protector as `blackboxes.dat`). The UI receives `hasSecret`, never the value. Never in the repo, a URL, a process argument, an environment variable, a log, a case file, MCP or code mode.
- The PowerShell tool and `~/.unravis-remote/.env` stay as a developer tool. The app never reads that folder.

## 4. Gates

| Action | Rule |
|---|---|
| Read (history, show, status, bundle pull) | Allowed for the signed-in owner. Fixed verbs, exact minion ids, path allowlist, no globs, no shell. |
| Write (collector on/off/every, counter add/remove, rollback of the last change) | Two steps. The app makes a request and shows the exact command and the plain-words change. A person presses "Approve and send" in the app. Nothing approves on its own: no auto-approve, no schedule, no MCP or code-mode binding, no CLI flag that skips it. A request is good for 60 minutes and is used once. |
| Anything else (state.apply, other commands, file writes, restarts of other services) | Refused and audited. |

The recorder keeps its own safety net: it checks the change, waits 60 seconds for a healthy recorder and rolls back by itself. Every attempt, run or refused, is one line in the app's hash-chained audit with server id, verb, bytes and exit code. A failed audit write stops the operation.

## 5. History view (first slice, read-only)

`unravis-blackbox config history --json` already returns `{lines, verified, problem, pending}` (`blackbox.ConfigHistory`). The route returns it as is, and the tab shows When, Who, Change, Result and a banner when `verified` is false. Needs the remote layer only for the Salt call, so it ships right after that layer.

## 6. Replacing the PowerShell tool

For the app only. The tool stays for operators and CI until the app covers its verbs, then the grammar test vectors in `internal/remote/grammar/testdata` are the shared proof that the two agree.

## 7. Review and order

1. Land the remote layer (owner of that branch). 2. History view and read key checks. 3. Bundle pull, one 5 MB trial first. 4. Write path, only after this note is approved, with one Opus review of the auth and the write gate.
