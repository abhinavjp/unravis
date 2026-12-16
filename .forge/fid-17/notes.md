# FID-17: filter the recorder's capability words to the known ones

## Goal, behavior and acceptance

Allocated requirement: "`RecorderCapabilities` from the recorder is not filtered to the known capability words; filter it."
(`internal/server/blackbox_sqlstatus.go`, `recorderCapabilityWords`, returns the recorder's list after a length cap only.)

Today the words the installed recorder prints in its `/status` reach `recorderCapabilities` in the this-PC answer as they are. A word this
build does not know (a newer recorder, a hand-edited answer, a typo) is passed on, so the page can be told a recorder "answered" with
capabilities the app cannot name, and a word that only looks like a known one (different case, extra spaces) is shown as if it were real.

After the change only words from this build's closed list (`blackbox.RecorderCapabilities()`) are passed on, in the recorder's order.
Nothing else moves: the 32-word cap on the answer stays (an answer with more than 32 words is still refused as a whole), the sign-in facts
still depend on `sql.signInFacts` being among the words, and a recorder that cannot be asked still gives none.

Acceptance: an automated test on the real data path (the this-PC route, through the probe of the installed recorder) fails without the
change and passes with it; the known words, the sign-in facts and the length cap behave exactly as before.

## Reuse map and plan

- `internal/blackbox/sqlchecks.go` already owns the closed list (`RecorderCapabilities`) and the `Supports*` helpers: add one small
  exported helper there (`KnownCapabilityWords`) so the list stays in one place. No second list, no new type.
- `internal/server/blackbox_sqlstatus.go` `recorderCapabilityWords`: call the helper instead of `slices.Clone`. The other capability
  readers (`recorderReports` in `blackbox_record.go`, `SupportsDiskDrives` in `blackbox_disks.go`) ask for one known word, so an unknown
  word cannot change their answer; they are left alone.
- Tests: `internal/server/blackbox_capabilities_test.go` (new) on the existing `newSignInEnv` rig, which installs the Blackbox on this PC
  and lets the test set what the recorder's status says; `internal/blackbox/sqlchecks_test.go` for the helper itself.

## Failure states / contracts

- Unknown word, empty word, wrong case, word with spaces: dropped, never echoed in the JSON answer.
- Only unknown words: no capabilities at all, `sqlSignInFacts` false, no sign-in method or name.
- More than 32 words: still no capabilities (unchanged).
- Recorder stopped, unreachable or read from a folder: unchanged (none).
- No HTTP route, CLI verb, MCP tool, Code mode binding or state schema changes. The JSON field keeps its name and shape; a list that
  becomes empty is omitted exactly as an absent list is today.
- Backend/UI: the page already reads `recorderCapabilities`; no screen changes, so no prototype is needed. CLI/MCP/Code mode parity: not
  applicable (no new capability). Concurrency: none (no shared state touched). Footprint: one linear pass over at most 32 words.

## Evidence to fill

1. Red run before the change: `go test ./internal/server -run FID17` and `go test ./internal/blackbox -run KnownCapabilityWords`, logs kept
   under `.forge/fid-17/`.
2. Green run after the change with the same commands, plus `go test ./internal/server ./internal/blackbox` and `go test -race` on the two
   packages.
3. Fresh independent review and a separate security review; fix findings and rerun.
4. Full `bash tools/ci/prepush.sh` on the task branch; baseline failures disclosed, no weakened checks. Dispatcher `packets-verified` stays
   unrecorded.
5. Coordinator merges the integration branch into this task, integrates with `--no-ff`, reruns the impacted tests. The backlog stays open
   until the change is reachable in a real run.
