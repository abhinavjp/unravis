# P-11 A scheduled chunk read runs at low priority on the machine

Wave: W1.2. Risk: high (changes the PowerShell text sent to a production server; Opus review P-20; owner decision D-8). Release: rc.85. Covers REQ-042, REQ-043.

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
- The path checks, `resolve`, `kwargs` and the Linux `dd ... | base64` branch (Linux has `nice` in P-11's follow-up only if D-8 asks; not here).
- Manual pull command text: byte-identical to today (a test asserts it).
- Any `cmd.run` text that is not a chunk read.

## Changes

1. Add `saltmaster.WithLowPriority(ctx)` and read it in `readChunk`.
2. Windows low-priority text: a fixed literal prefix that sets `[System.Diagnostics.Process]::GetCurrentProcess().PriorityClass='BelowNormal'` inside `try{}catch{}` (a refusal must not stop the read), then the existing `[IO.File]::Open(...)` script. No part of the prefix is built from input.
3. Keep the existing `dd` text for Linux unchanged.
4. Research note G section 2: whether the priority setting is accepted for the minion's account and changes the cost is UNVERIFIED; P-21 step 6 measures it. If it does nothing, D-8 option C applies and this packet is reverted.

## Proof

- Real data path: unit tests against the fake master; the real effect is measured on BG-SRV-UK-01 in P-21 step 6, with the owner's approval of the one command that runs on the server.

## Depends on

P-10 (same file, applied after it). Owner decision D-8.

## Eval

1. `go test ./internal/remote/saltmaster -run 'TestReadChunkPriority' -count=1` passes: `TestManualChunkTextUnchanged` compares the exact string to a golden captured before this change; `TestLowPriorityChunkTextHasFixedPrefix` asserts the prefix and that the rest equals the manual text.
2. `go test ./internal/remote/saltmaster ./internal/remote/grammar -count=1` passes.
3. `grep -c 'BelowNormal' internal/remote/saltmaster/saltmaster.go` is 1.
4. `go test ./internal/remote/saltmaster -run 'TestChunkTextFuzz' -count=1` passes: a fuzz over path, offset and size never yields text with an unquoted input byte (the packet adds this test; seeds from the existing vectors).
5. `node tools/completeness/check.mjs --mode pr --base origin/develop --head HEAD` exits 0
6. `bash tools/ci/prepush.sh` ends with the line `ready to push` (exit 0)

## Parity

- CLI: `no: an internal command text; nothing for a person to run or read`.
- MCP: `no: same reason, not an MCP surface`.
- Code mode: `no: same reason`.
- Eval: none needed beyond the unit tests; the footprint numbers are in `docs/remote/CENTRAL-PULL-FOOTPRINT.md` (P-21).
