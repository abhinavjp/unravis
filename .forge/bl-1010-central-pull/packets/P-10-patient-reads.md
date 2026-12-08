# P-10 A slow Salt answer is retried, never a failure by time

> **DEFERRED LAST (owner order, 8 Dec 2026). Release label: later. This note overrides the Release and Wave fields below.** The owner's main flow is: the RC agent reaches the Salt master, the master reaches the minion, and the minion reaches that server's own Unravis. There is no common (central) Unravis for now. This packet belongs to the central flow (one PC Unravis copying Blackbox files from many servers, its saved-computer screens, the pull scheduler or keep-up-to-date), so it is NOT built in rc.84 or rc.85 and nothing in rc.84 or rc.85 waits for it. The rest of this packet is unchanged and is built only when the owner re-opens the central flow. Owner answers already given: D-2 (any server can be selected, no restriction; still no remote write without his typed message) and D-8 A (low priority and a short pause for scheduled copies only, after the security review approves the command).

Item folder: `.forge/bl-1010-central-pull/` (spec.md, decisions.md, context.md). Wave: W1 step 1. Risk: medium. Release: rc.85. Covers REQ-040, REQ-041.

## Outcome

When a chunk read through Salt returns no answer within its `-t` (the machine is busy), the read is repeated at the same offset after a growing pause; the pull is not failed and no new time limit exists. A real error still stops it.

## Write scope

- `internal/remote/saltmaster/saltmaster.go` (only the chunk read path: `readChunk` and `chunkReader.Read`)
- `internal/remote/saltmaster/saltmaster_retry_test.go` (new)

## Must not change

- Any file outside `## Write scope`.
- The sealed secret path: no secret, key or password may enter a new answer, log line, audit line or error (REQ-070).
- Any remote write: this packet only reads servers (REQ-072).
- `Master.timeout()` default and the `-t` values of the other calls (browse, plan, ping): those are BL-814 items, not this packet.
- The command text of any read (that is P-11).
- `ErrNoMinion`, `ErrOffline` mapping for browse and plan.

## Changes

1. Classify a chunk answer: `no-answer` (`ErrNoMinion` or `reMinionDown` text after the minion was online) is retryable; `not-allowed`, `ErrBadReply`, `ErrShortChunk` after a good answer, host-key, sign-in, disk and cancelled are not.
2. Retry the same `(offset, n)` after a pause that starts at 5 s, doubles to a ceiling of 5 minutes, and never gives up on count or elapsed time; it stops only on context cancel (the owner's Stop or the byte cap).
3. Make the pause function injectable (`Master.Pause func(ctx, d)`) so tests run with no sleeping.
4. Report a `waiting` note through the progress callback so the screen can say the machine is slow, not failed (REQ-062).

## Proof

- Real data path: unit tests against the fake master used by `saltmaster_test.go`. UNVERIFIED on the live master whether a job that missed `-t` still finishes on the minion; the retry is safe either way because it is an idempotent read. Live check: P-21 step 6.

## Depends on

None. No lane place (SHARED-RULES R1); `internal/remote/saltmaster/saltmaster.go` is edited here first, then by P-11.

## Eval

1. Scope check: `git diff --name-only $BASE..HEAD | grep -vxF -f <(sed -n '/^## Write scope/,/^## Must not/s/^- `\([^`]*\)`.*/\1/p' .forge/bl-1010-central-pull/packets/P-10-*.md) | wc -l` prints 0 (`$BASE` = the `Base: <sha>` of the first commit, SHARED-RULES R3).
2. `go test ./internal/remote/saltmaster -run 'TestChunkRetryNoAnswerThenData|TestChunkRetryNeverGivesUpOnCount|TestChunkNoRetryOnNotAllowed|TestChunkRetryStopsOnCancel' -count=1 -v 2>&1 | grep -c '^--- PASS: '` prints 4 (created here; `TestChunkRetryNeverGivesUpOnCount` fails 200 times and then succeeds).
3. `go test ./internal/remote/saltmaster -count=1` passes (existing tests unchanged).
4. `grep -rn 'MaxDuration' internal/remote | grep -v _test | grep -v 'plan.go\|pull.go' | wc -l` is 0 (no new duration limit).
5. `go test ./internal/remote/pull -count=1` passes.
6. `node tools/completeness/check.mjs --mode pr --base $BASE --head HEAD` exits 0.
7. `bash tools/ci/prepush.sh` ends with the line `ready to push` (exit 0).

## Parity

- CLI: `no: an internal read behavior; the screen and servers list show the waiting note through pullState.skipped`.
- MCP: `no: not a tool; read through servers_list`.
- Code mode: `no: same reason as MCP`.
- Eval: none needed beyond the unit tests; the note field is in P-01's `Skipped` values.
