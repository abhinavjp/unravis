# P-10 A slow Salt answer is retried, never a failure by time

Wave: W1.1. Risk: medium. Release: rc.85. Covers REQ-040, REQ-041.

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

None.

## Eval

1. `go test ./internal/remote/saltmaster -run 'TestChunkRetry' -count=1` passes: `TestChunkRetryNoAnswerThenData`, `TestChunkRetryNeverGivesUpOnCount` (200 failures then success), `TestChunkNoRetryOnNotAllowed`, `TestChunkRetryStopsOnCancel`.
2. `go test ./internal/remote/saltmaster -count=1` passes (existing tests unchanged).
3. `grep -rn 'MaxDuration' internal/remote | grep -v _test | grep -v 'plan.go\|pull.go' | wc -l` is 0 (no new duration limit).
4. `go test ./internal/remote/pull -count=1` passes.
5. `node tools/completeness/check.mjs --mode pr --base origin/develop --head HEAD` exits 0
6. `bash tools/ci/prepush.sh` ends with the line `ready to push` (exit 0)

## Parity

- CLI: `no: an internal read behavior; the screen and servers list show the waiting note through pullState.skipped`.
- MCP: `no: not a tool; read through servers_list`.
- Code mode: `no: same reason as MCP`.
- Eval: none needed beyond the unit tests; the note field is in P-01's `Skipped` values.
