# BL-710: the update helper writes its own result

## Goal and current behaviour

Allocated requirement (docs/BACKLOG.md, BL-710): "The Blackbox update helper (`service_update.go` `Update`) writes no result of its own, so a
restart on the old version cannot tell 'the swap failed and was rolled back' from 'the helper never got to the swap' except by the age of
`pending.json`. W-44 uses 30 minutes (`staleAfter`) as that stand-in: an older marker retries the version once (`retried.json`), a younger
one skips it. Better: have the helper write a result file (done, rolled-back, never-started) that the service reads in `Reconcile`."

Today `SelfUpdater.Reconcile` (`internal/blackbox/selfupdate.go`) reads `pending.json` and decides from its age:
`p.To == u.Version` is success; otherwise a marker older than `staleAfter` (30 minutes) that has not had its one retry is offered again
and a younger one is skipped for good. Two wrong outcomes follow from guessing by age:

- a helper that was killed **before** the swap and a restart that comes quickly (inside 30 minutes) reads as "the new program failed", so
  the version is skipped for good even though it never ran;
- a helper that **rolled back** and a restart that comes late (a server that was off for an hour) reads as "the helper never finished",
  so a version that already failed here is offered again.

## Acceptance

The helper records what became of the attempt it was started for, and `Reconcile` decides from that record instead of the marker's age:
`rolled-back` never retries, `never-started` gets the one extra try the guard already allows, and a marker with no usable result keeps the
old age behaviour (so a marker written by an older helper, or a helper that died before it could write anything, behaves exactly as
before). An automated test on the real data path fails without the change. The backlog item stays **open**: the live check the backlog
asks for (a real update killed before the swap on a test server, and the next start offering the version again) cannot be done here.

## Failure states and contracts

- The result file lives beside `pending.json` in the update folder (`<program folder>\updates\result.json`), which only administrators
  and the system may write. It is written with the atomic writer and mode 0600 and never carries a path, an error text or a hash.
- The outcome is a closed list: `never-started`, `rolled-back`, `done`. Anything else is not a result.
- A result is only read for the marker it belongs to: same `from` and `to`, and written no earlier than the marker. A result for another
  version, an older result, a damaged or oversized file, an unknown key or an unknown word is ignored and the age rule applies.
- `done` while the running program is not the marker's target is contradictory; it is treated as a failure (skip), never as a retry.
- The helper writes `never-started` **before** it stops or changes anything, `rolled-back` when the previous program is put back (or was
  still in place), and `done` when the new program is in place. A helper that dies before the first write leaves no result, which is the
  old behaviour.
- The retry guard (`retried.json`, BL-717) is unchanged and still fails closed: a `never-started` result gets at most one extra try, and
  only when the note could be written.
- No route, screen, capability, CLI verb, MCP tool, Code-mode binding or state schema changes. The log sentences change; the status page
  does not. Pull request says "no visible change".

## Reuse map

- `internal/blackbox/service_update.go` `Manager.update()`: the outcome points already exist (`back(...)` for a rollback, the two success
  returns, and every "nothing was changed" return before the swap). Add one small `noteOutcome` that writes the word; no new control flow.
- `internal/blackbox/selfupdate.go` `Reconcile`, `staleMarker`, `retriedBefore`, `noteRetry`, `pending`: keep the marker, the guard and the
  age fallback; add one branch that prefers the helper's own result.
- `writeFileAtomic` (`internal/blackbox/config.go`) for the write; the strict readers in this package (`DisallowUnknownFields`, size caps,
  `os.Lstat` regular-file check) for the read.
- Tests reuse `newSURig` (`selfupdate_test.go`) and `updateRig` (`service_update_test.go`); no new harness.

## Plan

1. Commit these notes.
2. Red tests first, with the real failing output kept: `Reconcile` with a `rolled-back` result on an old marker must skip; with a
   `never-started` result on a fresh marker must retry once; a result for another version, an older result and a damaged result must be
   ignored; a second `never-started` must skip; the helper must write the three words (and none without a marker).
3. Implement `internal/blackbox/update_result.go` (write/read, closed list, strict reader) and the two call sites; remove a stale result
   when a new marker is written and in `DropStalePending`.
4. Green run of `internal/blackbox` with and without `-race`, `go vet`, gofmt clean.
5. Coordinator: independent adversarial review, separate security review, full prepush, integration.

## Evidence to fill

`.forge/bl-710/red-*.log`, `.forge/bl-710/green-*.log`, review notes, gate evidence. Not proven: no real update, no killed helper, no
test server; the behaviour is proven against the package's fakes and the real files only.
