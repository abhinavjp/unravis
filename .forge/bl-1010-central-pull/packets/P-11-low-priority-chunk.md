# P-11 A scheduled chunk read runs at low priority on the computer

> **DEFERRED LAST (owner order, 8 Dec 2026). Release label: later. This note overrides the Release and Wave fields below.** The owner's main flow is: the RC agent reaches the Salt master, the master reaches the minion, and the minion reaches that server's own Unravis. There is no common (central) Unravis for now. This packet belongs to the central flow (one PC Unravis copying Blackbox files from many servers, its saved-computer screens, the pull scheduler or keep-up-to-date), so it is NOT built in rc.84 or rc.85 and nothing in rc.84 or rc.85 waits for it. The rest of this packet is unchanged and is built only when the owner re-opens the central flow. Owner answers already given: D-2 (any server can be selected, no restriction; still no remote write without his typed message) and D-8 A (low priority and a short pause for scheduled copies only, after the security review approves the command).

Item folder: `.forge/bl-1010-central-pull/` (spec.md, decisions.md, context.md). Wave: W1 step 2. Risk: high (changes the PowerShell text sent to a production server; Opus review P-20; owner decision D-8). Release: rc.85. Covers REQ-042, REQ-043.

## Outcome

When a pull is marked low priority (scheduled pulls only), each Windows chunk read first lowers its own PowerShell process priority to below normal, then reads exactly as before. Manual pulls send the same text as today.

## Write scope

- `internal/remote/saltmaster/saltmaster.go` (only `readChunk` and a context helper)
- `internal/remote/saltmaster/saltmaster_priority_test.go` (new)
- `internal/remote/grammar/testdata/vectors.json` (only if the vectors cover read command text: UNVERIFIED, run `grep -n 'readChunk\|cmd.run' internal/remote/grammar/grammar_test.go` first; otherwise leave it alone)

## Must not change

- Any file outside `## Write scope`.
- The sealed secret path: no secret, key or password may enter a new answer, log line, audit line or error (REQ-070).
- Any remote write: this packet only reads servers (REQ-072).
- The path checks, `resolve`, `kwargs` and the Linux `dd ... | base64` branch (a Linux `nice` is not part of this item; D-8 does not ask for it).
- Manual pull command text: byte-identical to today (a test asserts it).
- Any `cmd.run` text that is not a chunk read.

## Changes

1. Add `saltmaster.WithLowPriority(ctx)` and read it in `readChunk`.
2. Windows low-priority text: a fixed literal prefix that sets `[System.Diagnostics.Process]::GetCurrentProcess().PriorityClass='BelowNormal'` inside `try{}catch{}` (a refusal must not stop the read), then the existing `[IO.File]::Open(...)` script. No part of the prefix is built from input.
3. Keep the existing `dd` text for Linux unchanged.
4. Research note `docs/research/rc-agent-grooming/research/G-central-pull-primary.md` section 2: whether the priority setting is accepted for the minion's account and changes the cost is UNVERIFIED; P-21 step 6 measures it. If it does nothing, D-8 option C applies and this packet is reverted.

## Proof

- Real data path: unit tests against the fake master; the real effect is measured on BG-SRV-UK-01 in P-21 step 6, with the owner's approval of the one command that runs on the server.

## Depends on

P-10 (same file, applied after it). Needs `decisions.md` D-8 Status answered (A); if it is still open this packet is not started, because it changes the text sent to a production server. No lane place (SHARED-RULES R1).

## Eval

1. Scope check: `git diff --name-only $BASE..HEAD | grep -vxF -f <(sed -n '/^## Write scope/,/^## Must not/s/^- `\([^`]*\)`.*/\1/p' .forge/bl-1010-central-pull/packets/P-11-*.md) | wc -l` prints 0 (`$BASE` = the `Base: <sha>` of the first commit, SHARED-RULES R3).
2. `go test ./internal/remote/saltmaster -run 'TestManualChunkTextUnchanged|TestLowPriorityChunkTextHasFixedPrefix|TestChunkTextFuzz' -count=1 -v 2>&1 | grep -c '^--- PASS: '` prints 3 (created here: `TestManualChunkTextUnchanged` compares the exact string to a golden captured before this change; `TestLowPriorityChunkTextHasFixedPrefix` asserts the prefix and that the rest equals the manual text; `TestChunkTextFuzz` runs a fuzz over path, offset and size that never yields text with an unquoted input byte, seeds from the existing vectors).
3. `go test ./internal/remote/saltmaster ./internal/remote/grammar -count=1` passes.
4. `grep -c 'BelowNormal' internal/remote/saltmaster/saltmaster.go` prints 1 (it is 0 before this packet).
5. `node tools/completeness/check.mjs --mode pr --base $BASE --head HEAD` exits 0.
6. `bash tools/ci/prepush.sh` ends with the line `ready to push` (exit 0).

## Parity

- CLI: `no: an internal command text; nothing for a person to run or read`.
- MCP: `no: same reason, not an MCP surface`.
- Code mode: `no: same reason`.
- Eval: none needed beyond the unit tests; the footprint numbers are in `docs/remote/CENTRAL-PULL-FOOTPRINT.md` (P-21).
