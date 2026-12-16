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

## Evidence (2026-12-17, Windows 10.0.26300, Go 1.27.5, Node 22.22.0)

- Red, final tests against the original code: `.forge/fid-17/red-server.log` (three failures: unknown words reached the page, unknown-only
  words gave capabilities, a 32-word answer kept unknown words) and `.forge/fid-17/red-blackbox.log` (`undefined: KnownCapabilityWords`).
- Green: `.forge/fid-17/green-server.log`, `.forge/fid-17/green-blackbox.log`, `vet.log` (exit 0), `packages.log`
  (`internal/server` 323 s and `internal/blackbox` 129 s, both ok) and `race.log` (`CGO_ENABLED=1 go test -race`, both ok).
- The 32-word cap is unchanged: an answer with more than 32 words still gives no capabilities at all, exactly 32 is answered and filtered.
- Not done: independent adversarial review, separate security review, full prepush, integration. No live recorder was contacted; the
  behaviour is proven against the in-memory recorder world and the real this-PC route only.

## Reviews (2026-12-17)

Two independent fresh-context reviews (adversarial and security) both said **accept**; see `review-adversarial.md` and
`review-security.md`. No MUST finding. What was done with the SHOULDs:

- **Unknown-only recorder now reads as "could not be asked"** (adversarial 5, security 6). Accepted: the app must not act on a word it
  cannot name. The safety net is unchanged — `recordGate` in `internal/server/blackbox_record.go` still refuses a request that needs a
  newer recorder with 409 `bbReasonTooOld`. A dedicated "the recorder could not be understood" state in the web would be a visible
  screen change and needs nachi's prototype approval; it is **not** done here.
- **Red evidence** (adversarial 6). `881ab9887` keeps the first red log; its third assertion was mis-specified (a 9-word list claimed to
  be "more than 32"). The `red-server.log` at HEAD is a re-run of the final test file against the original code, which is the red that
  matters for the change as it stands.
- A test comment that said "cannot be asked" where the test reports no words was corrected.

Left as noted, not changed: duplicates are preserved; `recorderReports` and the disks route keep reading raw words (exact-word checks).
