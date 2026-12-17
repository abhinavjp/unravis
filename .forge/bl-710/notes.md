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

After the two reviews (2026-12-17) the acceptance also holds three things the first implementation got wrong: the word is on disk
**before** the previous program is started again; a result is written only for the attempt the helper was started for; and a swap that
never happened stays `never-started` instead of being recorded as a rollback.

## Failure states and contracts

- The result file lives beside `pending.json` in the update folder (`<program folder>\updates\result.json`), which only administrators
  and the system may write. It is written with the atomic writer and mode 0600 and never carries a path, an error text or a hash.
- The outcome is a closed list: `never-started`, `rolled-back`, `done`. Anything else is not a result.
- A result is only read for the marker it belongs to: same `from` and `to`, and written no earlier than the marker. A result for another
  version, an older result, a damaged or oversized file, an unknown key or an unknown word is ignored and the age rule applies.
- A result is only **written** for the attempt the helper was started for. The updater passes the marker's word (`markerToken`: a
  digest of from, to and time, so it carries no version by itself) as the internal flag `--for-marker` of the recorder's `update`
  verb; the helper writes nothing unless the marker on disk still has that word. An update started from the app's own button carries
  no word and writes nothing at all, and a marker replaced while a helper ran is not judged by that helper's outcome.
- `done` while the running program is not the marker's target is contradictory; it is treated as a failure (skip), never as a retry.
- The helper writes `never-started` **before** it stops or changes anything, `rolled-back` at the top of `back()` — before the failed
  program is stopped, the previous one put back or started again — and only when the new program was actually put in place; a refused
  rename leaves `never-started`, because the new program never ran on this server. `done` is written when the new program is in
  place. A helper that dies before the first write leaves no result, which is the old behaviour.
- An earlier attempt's result is removed **before** a new marker is written, so a crash between the two cannot leave a result that
  names the version the next attempt is about to try.
- The retry guard (`retried.json`, BL-717) is unchanged and still fails closed: a `never-started` result gets at most one extra try, and
  only when the note could be written.
- No route, screen, capability, MCP tool, Code-mode binding or state schema changes, and no new user-facing CLI verb: the one added
  flag is internal to the recorder's `update` verb and is only passed by the recorder's own updater. The log sentences change; the
  status page does not. Pull request says "no visible change".

## Reuse map

- `internal/blackbox/service_update.go` `Manager.update()`: the outcome points already exist (`back(...)` for a rollback, the two success
  returns, and every "nothing was changed" return before the swap). Add one small `noteOutcome` that writes the word; `back` gains one
  boolean saying whether the new program was ever put in place, and no other control flow changes.
- `internal/blackbox/selfupdate.go` `Reconcile`, `staleMarker`, `retriedBefore`, `noteRetry`, `pending`: keep the marker, the guard and the
  age fallback; add one branch that prefers the helper's own result.
- `writeFileAtomic` (`internal/blackbox/config.go`) for the write; the strict readers in this package (`DisallowUnknownFields`, size caps,
  `os.Lstat` regular-file check) for the read.
- Tests reuse `newSURig` (`selfupdate_test.go`) and `updateRig` (`service_update_test.go`); no new harness.

## Plan

1. Commit these notes. (done)
2. Red tests first, with the real failing output kept: `Reconcile` with a `rolled-back` result on an old marker must skip; with a
   `never-started` result on a fresh marker must retry once; a result for another version, an older result and a damaged result must be
   ignored; a second `never-started` must skip; the helper must write the three words (and none without a marker). (done: eight of the
   eleven tests were red on the pre-change code, `red-tests.log`; three — another version or older result, damaged result, no result
   without a marker — pass before and after and are guards)
3. Implement `internal/blackbox/update_result.go` (write/read, closed list, strict reader) and the two call sites; remove a stale result
   when a new marker is written and in `DropStalePending`. (done)
4. Green run of `internal/blackbox` with and without `-race`, `go vet`, gofmt clean. (done without `-race`; the `-race` run fails in
   code this item does not touch, see below)
5. Coordinator: independent adversarial review, separate security review, full prepush, integration. (reviews done and their findings
   fixed, see below; prepush and integration pending)

## Review round (2026-12-17)

Both reviews found the same MUST: `rolled-back` was written after the previous program had been started again, so the program that
starts could read `never-started` and offer a version that had just been rolled back. They also found that the helper adopted whatever
marker was on disk, that a swap that never happened was recorded as a rollback, and that a result could outlive a marker that failed to
be written. All four are fixed; the five tests that hold them were red on the reviewed commit (`red-review-fixes.log`) and green after
(`green-review-fixes.log`). `review-adversarial.md` and `review-security.md` hold the findings and what was done with each.

## Evidence to fill

`.forge/bl-710/red-tests.log` (first round, eight red), `.forge/bl-710/red-review-fixes.log` (review round, five red),
`.forge/bl-710/green-tests.log`, `.forge/bl-710/green-review-fixes.log`, `.forge/bl-710/green-package.log`, `review-*.md`, gate evidence.

The `-race` run (`green-race.log`) ends `race exit=1`: `TestCompositionFootprintGate`, which
`docs/desktop/baseline-go-race.windows.txt` already lists, and `fatal error: checkptr: misaligned pointer conversion` at
`internal/blackbox/resolve_map_windows.go:126`. Neither is in code this item touches; the same run on a clean checkout is the check
that settles it, and it is not done yet.

Not proven: no real update, no killed helper, no test server; the behaviour is proven against the package's fakes and the real files
only. A new program that starts, judges itself successful, removes the marker and is then rolled back by the helper leaves no marker to
judge — the same as on `develop`.

## Lint round (gate step 11)

The first complete gate run on the integrated tree failed step 11 with three `gosec` G304 findings: `os.Open(path)` and
`os.ReadFile(filepath.Join(dir, pendingName))` in `update_result.go`, and the test's own read of its temporary folder. Each path is the
program's own update folder plus a constant file name, and the read in `readUpdateResult` follows a check that the file is a regular
file of at most `updateResultMaxBytes`, so each line now carries `// #nosec G304 -- <reason>` in the form the repository already uses
elsewhere. `gofmt` is clean and `go test ./internal/blackbox/ -count=1` is `ok 79.873 s`. The three lines are the whole change; no
behaviour moved.
