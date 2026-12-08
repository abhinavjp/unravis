# P-20 Opus security review of the central pull (define now, run after the build)

> **DEFERRED LAST (owner order, 8 Dec 2026). Release label: later. This note overrides the Release and Wave fields below.** The owner's main flow is: the RC agent reaches the Salt master, the master reaches the minion, and the minion reaches that server's own Unravis. There is no common (central) Unravis for now. This packet belongs to the central flow (one PC Unravis copying Blackbox files from many servers, its saved-computer screens, the pull scheduler or keep-up-to-date), so it is NOT built in rc.84 or rc.85 and nothing in rc.84 or rc.85 waits for it. The rest of this packet is unchanged and is built only when the owner re-opens the central flow. Owner answers already given: D-2 (any server can be selected, no restriction; still no remote write without his typed message) and D-8 A (low priority and a short pause for scheduled copies only, after the security review approves the command).

Item folder: `.forge/bl-1010-central-pull/` (spec.md, decisions.md, context.md). Wave: W1 step 5 (after P-06, P-07, P-08, P-09, P-10, P-11, P-12, P-13, P-14, P-19, P-22 are merged to the branch). Risk: high. Model: Opus (the owner's rule: Opus only for design and security review). Release: gate for rc.85. This file DEFINES the review; the reviewer does it.

## Outcome

A written review record, `docs/ops/CENTRAL-PULL-REVIEW-RESULT.md`, that says PASS or FAIL for every scope item below, with findings (severity, `path:line`, fix), and no open blocker. It follows the pattern of `docs/ops/OPS-R4-REVIEW-BRIEF.md` and `OPS-R4-REVIEW-RESULT.md`.

## Write scope

- `docs/ops/CENTRAL-PULL-REVIEW-BRIEF.md` (new: the brief the reviewer reads, built from this file)
- `docs/ops/CENTRAL-PULL-REVIEW-RESULT.md` (new: written by the reviewer)

## Must not change

- Product code: the reviewer is read-only. Findings are fixed in a separate packet by a builder, then the reviewer re-reads only the changed lines.
- No command is run on a server and no secret is opened.

## Changes

1. Scope item 1, credentials: show that no sealed secret, key, token or Salt sign-in value can reach any new answer, audit line, CLI output, error, log line, MCP result or file under `servers-keep.json`. Read `internal/remote/keep/*`, `internal/server/servers_keep.go`, `servers_schedule.go`, `internal/clisrv/servers_write.go`, and the audit lines the scheduler writes (`trim`, `keep-current-pause`: counts only, never file names).
2. Scope item 2, remote reads and the command text: show that the only text sent to a machine is a fixed literal plus exactly quoted values, including the new priority prefix; that the machine id must be a saved exact id; that the folder is a saved folder; that a link or junction out of the folder is still refused. Read `internal/remote/saltmaster/saltmaster.go`, `internal/remote/grammar/*`, `internal/remote/service/origin.go`.
3. Scope item 3, the in-process door: show that `InternalCall` cannot reach any route other than the four allowed shapes (try the 12 refused shapes plus encodings), that MCP, Code mode and a scoped bridge cannot reach the three new ops (`servers.pull`, `servers.pullStatus`, `servers.keepCurrent`: read their matrix rows), and that a request header cannot set the actor (`audit.ActorFrom` reads only the context). Read `internal/clisrv/*`, `internal/clicap/matrix.go`.
4. Scope item 4, the audit chain: show that the `Actor` field keeps old chains verifying, that an edited actor breaks verification, and that a failed audit write stops every new write (pull start, keep-current change, scheduled run). Read `internal/remote/audit/*`, `servers.go` audit calls.
5. Scope item 5, the scheduler: show it runs only in the owner's process under the owner's logon, cannot start for an unpinned key or an unlisted machine, cannot run twice at once on one server, never runs when the app is closed, and has no duration limit that would turn slowness into failure, takes the folder lock of P-07 so two windows cannot copy one folder, skips a run when the drive is nearly full and pauses a computer after three refusals. Read `internal/remote/keep/scheduler.go`, `servers_schedule.go`.
6. Scope item 6, local deletion: show `pull.Trim` removes only recorder files the server stopped listing more than the window ago (the ledger beside the audit file, never in the pulled folder), does nothing when the server list was empty or failed, removes none when it would remove more than half, writes its audit line before it removes anything, never follows a link and never leaves the job folder. Read `internal/remote/pull/trim.go` and `internal/server/servers_schedule.go`.
7. Scope item 7, the ACL: confirm the doc `docs/remote/CENTRAL-PULL.md` states the grant plainly (`cmd.run` is any PowerShell as SYSTEM on UK-01) and say whether `file.seek_read` (research note G) is a worthwhile smaller grant. Opinion only; the owner decides (D-2).
8. Scope item 8, name handling: show that a minion id with odd case or a fully qualified form cannot make a log land under the wrong computer (REQ-012 negative test) and that a name clash cannot replace another saved Blackbox (REQ-006).

## Proof

- Output record: `docs/ops/CENTRAL-PULL-REVIEW-RESULT.md` with a header line `Verdict: PASS` or `Verdict: FAIL`, then eight sections `### Scope 1` to `### Scope 8`, each ending `Result: PASS` or `Result: FAIL`, and a findings table (id, severity `blocker|high|medium|low`, locator, fix, status).
- Cost: the file's first lines carry `Cost: N tokens, M min`.

## Depends on

P-06, P-07, P-08, P-09, P-10, P-11, P-12, P-13, P-14, P-19, P-22 built and merged to `claude/rc-agent-grooming` (or the build branch); P-11 only when D-8 was answered A (with D-8 C it is not built and Scope 2 has no priority prefix to read). Blocks P-21 and the release. The reviewer reads `decisions.md` D-2, D-4 and D-8 as the owner's answers (or marks them open). No lane place (SHARED-RULES R1).

## Eval

1. Scope check: `git diff --name-only $BASE..HEAD | grep -vxF -f <(sed -n '/^## Write scope/,/^## Must not/s/^- `\([^`]*\)`.*/\1/p' .forge/bl-1010-central-pull/packets/P-20-*.md) | wc -l` prints 0 (`$BASE` = the `Base: <sha>` of the first commit, SHARED-RULES R3). Run it once both files exist.
2. `test -s docs/ops/CENTRAL-PULL-REVIEW-RESULT.md` exits 0.
3. `grep -c '^### Scope [1-8]' docs/ops/CENTRAL-PULL-REVIEW-RESULT.md` is 8.
4. `grep -c '^Result: PASS' docs/ops/CENTRAL-PULL-REVIEW-RESULT.md` is 8 (or the file says `Verdict: FAIL` and the build packets are reopened).
5. `grep -c '^Verdict: PASS' docs/ops/CENTRAL-PULL-REVIEW-RESULT.md` is 1.
6. `grep -ci 'blocker.*open' docs/ops/CENTRAL-PULL-REVIEW-RESULT.md` is 0.
7. Every finding row has a locator that exists: `grep -oE '[a-z/_.]+\.go:[0-9]+' docs/ops/CENTRAL-PULL-REVIEW-RESULT.md | sort -u | while read l; do test -f "${l%%:*}" || echo missing $l; done` prints nothing.

## Parity

- CLI: `no: a review document, not a feature`.
- MCP: `no: same reason`.
- Code mode: `no: same reason`.
- Eval: eval 3 covers that the review saw all doors (Scope 3).
