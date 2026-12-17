# BL-630 SQL service crash capture

## Goal and current behavior
The host captures crashes; the separate UnravisBlackboxSql process does not. Add a private sql/crash folder and one bounded count/newest-UTC report at next start to LOCAL SQL status, never the recording manifest or HTTP /status. Factory is already started at 29a123d21. Work only on external/bl-630; local commits authorized, publication and independent/security review owned by coordinator.

## Acceptance and failure states
Capture starts immediately after CheckFolderAccess, before login loading. Capture/security/sweep/report failures are nonfatal and log fixed sentences only. Disabled, service down, unreadable login, denied folder, damaged crash files, failed durable status write, immediate SCM restart and repeated restart must remain safe. Mark reports only after synced durable status succeeds; preserve report through tick/auto-off/clean stop. No new route, screen, capability, sign-in wiring or approved C11 contract changes. CLI sql-status is the reachable local door; reading locked status requires elevation and a stale sidecar must not hide a readable local report. No live verification claim.

## Reuse map
- internal/crashlog: Start, CloseUnlessPanic, Unreported, MarkReported, Sweep/Prune reuse runtime capture, sanitation and retention; do not duplicate capture.
- internal/bbsql/runner.go: StatusDoc/writeStatus reuse single SQL status writer; add optional local-only report and durable acknowledgement.
- internal/blackbox/sqlservice_windows.go: protected SQL DACL, owner/ancestor checks reuse security primitives; narrowly adopt verified crash folder/known files only.
- internal/blackbox/server.go and sqlpublic.go: extend strict local readers together, SQLStatus extra fields json:"-" preserves HTTP shape.
- cmd/unravis-blackbox: existing runner/fake DB and CLI fixtures reuse local wiring and projection; SQLPublisher has no production caller and will not be wired.

## Plan and contracts
1. Commit this plan before code. Add regression tests and preserve actual red Windows output.
2. Implement bounded report/status durability and strict readers, with tests.
3. Wire direct crashlog capture with private Windows security and narrow adoption; panic/restart subprocess tests with fake DB seam and injected clock/grace.
4. Add Help and honest What's New fix note, persistent footprint assertions and exact Windows commands. Run targeted Windows and CGO race tests, commit coherent steps, leave clean.
5. Run full prepush after final commit when practicable, report actual outcome or exact background task state. Never push/PR/merge, change auth/settings, edit AGENTS/CLAUDE, backlog/progress, factory state/usage/report, forbidden packages, generated UI or baselines.

## Security and footprint
Raw and scrubbed dumps remain private to SYSTEM, Administrators and the pinned SQL service SID; reject reparse chains, untrusted adoption, hardlinks and unexpected nested files. Do not relax other SQL folder rules. Reuse bounded crashlog retention/read limit; explicitly assert persistent count/byte footprint including reported files and pending leftovers. Report carries count and UTC only, no paths, panic, SQL or driver text. Any inability to prove privacy disables capture, not SQL recording.

## Tests and evidence plan
Tests first: multiple crashes produce one report; immediate panic/restart sanitizes; no repeat marking; failed synced writes retry; tick/status-off/PublishSQLStopped preserve; strict local/sidecar readers and CLI show bounded report while HTTP JSON unchanged. Windows t.TempDir/filepath.Join, no timing ordering; injected Now/Grace. Security tests reuse Windows helpers and exercise private ACL, reparse, hardlink and untrusted cases without claiming real service deployment.

Exact Git Bash command from this worktree (nachi):
```bash
export PATH="$(cd ../toolchains && pwd):$(cd ../toolchains && pwd)/go/bin:$(cd ../toolchains && pwd)/mingw64/bin:$PATH"
CGO_ENABLED=1 go test -count=1 ./internal/crashlog ./internal/bbsql ./internal/blackbox ./cmd/unravis-blackbox
CGO_ENABLED=1 go test -race -count=1 ./internal/crashlog ./internal/bbsql ./internal/blackbox ./cmd/unravis-blackbox
bash tools/ci/prepush.sh
```
Evidence and final limitations will be appended here, never in dispatcher state or backlog.

## Checkpoint state (2026-12-17, coordinator)

The delegated agent stopped before finishing. Its uncommitted work is committed here as a checkpoint, **not** as a finished item.

What exists and is verified in this worktree (Go 1.27.5, Windows 10.0.26300, `CGO_ENABLED=1`):

- `go build ./...` and `go vet ./internal/crashlog ./internal/bbsql ./internal/blackbox ./cmd/unravis-blackbox` are clean.
- `go test -count=1` is green for `internal/crashlog`, `internal/bbsql` and `internal/blackbox`
  (`.forge/bl-630/review-tests.log`).
- **One test fails, in both the plain and the race run**: `cmd/unravis-blackbox.TestSQLCrashReportReachableFromLocalCLI`
  ("local CLI lost crash report"). The red log from before the implementation shows the same failure, so the local CLI door was never
  finished. This must be diagnosed and fixed (or the test corrected with evidence) before the item can be called implemented.
- The changed and new Go files were **not gofmt-clean** (single-space indentation); they are formatted in this checkpoint and the
  package still builds.

Missing against the plan in this packet:

1. The Windows security tests the plan promises: private ACL on the crash folder and files, reparse/junction rejection, hardlink
   rejection, untrusted-owner adoption refusal (`SecureSQLCrashDir`, `SecureSQLCrashFile`, `knownSQLCrashFile` are currently untested).
2. The subprocess panic/restart tests: `runSQLServiceLoopWith` and its `sqlLoopHooks` seams exist but **no test uses them**.
3. Persistent footprint assertions (count/bytes of finished, reported and pending files inside the reserved budget).
4. Operator documentation. No `docs/user` page and no `docs/whatsnew` fragment: the report is local-only (`SQLStatus.CrashReport` is
   `json:"-"`, so the fixed HTTP `/status` and the app page are unchanged). A new in-app Help page would be a visible screen change and
   needs nachi's prototype approval; the honest note for the pull request is "no visible change".
5. Independent adversarial review and separate security review; full prepush; integration.

Points a reviewer must weigh (found while reading, not yet judged):

- `runSQLServiceLoopWith` passes `Grace: -time.Nanosecond` to `crashlog.Start`; `internal/crashlog` documents a negative grace as
  "no grace (tests)". The comment in the code argues SCM restarts only after the previous process exited. Is skipping the pending-file
  grace safe when a second copy could be running?
- `readSQLStatus` now also parses `slowReads` and `lastSlowAt`; before this change those keys were unknown to a
  `DisallowUnknownFields` parser, so a status file carrying them was blanked to "off". That is a behaviour change beyond the crash
  report and needs its own test.
- `ReadSQLStatusFacts` prefers the local status file's crash report over the sidecar's; `SQLPublisher` gained dormant fields and has no
  production caller.
- `sqlDiskBounds` now subtracts `blackbox.SQLCrashBudget(share)` from the sample share; `SQLCrashBudget` is `min(50 MiB, share/4)`.

## Second pass: the red local-CLI door, the two open questions, the evidence (2026-12-17)

### Root cause of the red `TestSQLCrashReportReachableFromLocalCLI`, and what changed

The test wrote a status file whose `crashReport.newestUTC` was `2026-12-01T12:00:00Z`, while the rig's injected clock is
fixed at `2026-10-27 11:05` local (`cmd/unravis-blackbox/main_test.go:108`). `bbsql.ValidCrashReport` refuses a report
dated after the reader's clock plus one minute, so the state the test wrote could never carry a report: `readSQLStatus`
blanked the whole SQL status to "off" and the CLI printed neither `crashReport` nor the text line. The local door itself
was already wired (the text line and `obj["crashReport"]` were in place); only the fixture was impossible.

Two changes:

1. **Test:** the report time now comes from the rig's own clock (`g.d.now().UTC().Add(-time.Hour)`), so it can never
   write a state the validator refuses by design. `TestSQLCrashReportInvalidIsDroppedNotPrinted` pins the other half: a
   report the validator refuses is never printed.
2. **Product:** an OPTIONAL crash report that fails validation is now DROPPED instead of blanking the whole SQL status,
   in `readSQLStatus` and in `ReadSQLPublic`. `bbsql.ValidCrashReport` is unchanged and is still the only gate that lets a
   report through at all. Why: with the key now known to the strict parser, a clock that steps back after a crash (or a
   damaged report) would have turned the SQL section of the public `/status` to "off" - the mirror of "any inability to
   prove privacy disables capture, not SQL recording". It is also what the writer already does (`buildSQLPublic` drops an
   invalid report before writing). Before BL-630 the same file was refused anyway (unknown key), so nothing got weaker.

### Decision 1: the negative pending-file grace stays

`runSQLServiceLoopWith` keeps `Grace: -time.Nanosecond` (no grace) for `crashlog.Start`, and the comment now says why.
The grace exists so a second copy that is still running is not swept. Here there is no second copy:

- the Service Control Manager refuses to start a second instance of a service that is already running, and this is a
  plain singleton service;
- `bbsql.CheckFolderAccess` runs immediately before and refuses any process that is not the `UnravisBlackboxSql` identity,
  so a console or helper copy never reaches the capture at all.

With the 30 s grace kept, the ordinary crash case - the process dies and SCM restarts it within seconds - would leave the
raw dump unsanitized and unreported until some later start, possibly days away. That is a real loss of the feature; the
residual risk (an administrator who deliberately runs a second process under the service SID) is not a supported path.
Kept.

### Decision 2: who may read the local report

Only the local `unravis-blackbox sql-status` verb reads it, in text and in `--json` (`cmd/unravis-blackbox/main.go`).
Nothing else may:

- `SQLStatus.CrashReport` is `json:"-"`, so the fixed HTTP `/status` document and the recording manifest keep their
  shape; `TestSQLCrashLocalReaderAndStoppedPreserveReport` asserts the marshalled SQL status is still exactly the four
  fixed fields;
- the other local readers copy only fixed fields: `OSDoctorEnv.SQLStatus` and `internal/clicore/cmdtree` build their own
  `SQLStatus` value and never carry the report, and `status` builds the same document `/status` serves;
- the report reaches an unelevated local reader through the sidecar `sql-status.json`, a local file that is never served,
  listed, copied or bundled (`TestSQLPublicIsNotServedListedOrCopied`).

No route, screen, capability or sign-in wiring was added, and the public HTTP shape is unchanged.

### What the added tests prove

Windows security (`internal/blackbox/sqlcrash_windows_test.go`: real junctions, a real hard link, real descriptors):

- `TestKnownSQLCrashFileAcceptsOnlyTheGoCaptureNames` - only `crash-<stamp>-<pid>-go{.txt,.pending,.reported.txt}` is
  ever adopted; a `.dmp`, a loose `crash-*` name, a missing `-go`, pid 0, a non-numeric pid, a two-part pid and a bad
  stamp are refused;
- `TestSecureSQLCrashDirLocksTheFolderToTheThreeTrustees` / `TestSecureSQLCrashFileLocksEachCaptureFileToTheThreeTrustees` -
  the folder and each capture file end up with a protected list for SYSTEM, BUILTIN\Administrators and the pinned SQL
  service SID and nobody else, read back from the real descriptor after loosening it with a BUILTIN\Users entry;
- `TestSecureSQLCrashDirRefusesAReparsePointInTheChain` - a junction above the folder and a junction in place of the
  folder are refused with `ErrFolderChanged`, and the link target's descriptor is unchanged;
- `TestSecureSQLCrashDirRefusesAHardLinkedFile` - a file with a second name is refused and nothing is written;
- `TestSecureSQLCrashDirRefusesAnUnexpectedChild` - a subfolder, a `.dmp`, a loose `crash-*` name and a foreign file each
  refuse the WHOLE folder and leave its descriptor as it was;
- `TestSecureSQLCrashDirRefusesAnOwnerItDoesNotTrust` - a foreign owner on the folder, a foreign owner on a file inside,
  and (with no seam at all) the real owner of a folder this account made are all refused with nothing written;
- `TestSecureSQLCrashFileRefusesANameOrAFolderItDoesNotOwn` - the path shape and the name rule of the file lock.

Panic/restart (`cmd/unravis-blackbox/sqlcrash_loop_test.go`: the real `runSQLServiceLoopWith` through `sqlLoopHooks`, a
child test process that really dies so the Go runtime writes the dump, an injected clock, no sleeping):

- `TestSQLCrashPanicInTheRunnerIsReportedOnceAtTheNextStart` - the raw dump survives the crash, the next start sanitizes
  it, reports it once and marks it; an immediate restart reports nothing new and keeps the one summary; the status file
  carries a count and a UTC time only (no path, panic or goroutine text);
- `TestSQLCrashSeveralCrashesProduceExactlyOneBoundedReport` - three crashes that each died before they could report
  leave every dump, and one start turns them into ONE report of 3 and marks all of them;
- `TestSQLCrashFailedDurableWriteLeavesTheFilesUnmarkedAndRetries` - a blocked durable write logs the fixed sentence,
  marks nothing, and the next start retries the same batch;
- `TestSQLCrashTickStatusOffAndCleanStopPreserveTheReport` - a tick, the status-off record and `PublishSQLStopped` keep
  the report and unmark nothing;
- `TestSQLCrashFootprintStaysInsideTheReservedBudget` - finished, reported and pending crash files together stay inside
  `blackbox.SQLCrashBudget(share)`, the count stays inside the retention, and the sample share is reduced by exactly that
  reserve (`sqlDiskBounds`).

Reader behaviour (`internal/blackbox/sqlstatus_slow_test.go`): `slowReads` / `lastSlowAt` are parsed and range-checked
instead of blanking the record (the keys the runner writes used to make the strict reader report SQL as off), while a
negative count, a future or zero time, a non-number and any other unknown key still blank it.

### Evidence

`go vet` on the four packages is clean, and `gofmt -l` prints nothing for every file this pass touched.

- `CGO_ENABLED=1 go test -count=1 ./internal/crashlog ./internal/bbsql ./internal/blackbox ./cmd/unravis-blackbox`
  -> all four packages `ok` (`.forge/bl-630/green-tests.log`).
- `CGO_ENABLED=1 go test -race -count=1 ./internal/crashlog ./internal/bbsql ./internal/blackbox ./cmd/unravis-blackbox`
  -> `internal/crashlog` (2.098 s), `internal/bbsql` (86.377 s) and `cmd/unravis-blackbox` (90.856 s) `ok`; `internal/blackbox`
  FAILED, and the real output is kept in `.forge/bl-630/green-race.log`. Two failures, both in code this item does not touch:
  `TestCompositionFootprintGate` (`private bytes 264151040 exceed the budget 134217728`; the test is listed in
  `docs/desktop/baseline-go-race.windows.txt`), and then `fatal error: checkptr: misaligned pointer conversion` at
  `internal/blackbox/resolve_map_windows.go:126` in `enumServiceProcs`, reached from
  `TestRunHostWithSelectedTargetsRecordsCleanly`. The same two failures come back when the package is run alone under `-race`
  (`.forge/bl-630/race-blackbox-diagnostic.log`, 173.317 s), so they are not a load artefact.
- The checkptr fatal is **not** in the race baseline. No packet of this workstream touches `resolve_map_windows.go` or
  `resolve_map.go` (`git diff --name-only origin/develop...HEAD` on those two paths is empty for every packet), and the same
  fatal at the same line appeared in the BL-710 race run. The clean-develop reproduction that settles it is still to be run;
  until then no claim is made that `-race` is green for this item.

### Not proven

- No real service deployment: no `UnravisBlackboxSql` service was installed, started or crashed; the service identity,
  `CheckFolderAccess` against the locked folder and the service-SID token were never exercised for real. The dumps in the
  tests are real Go panic dumps from a child test process, not from a deployed service.
- The owner rule in the Windows security tests is reached through a new `sqlCrashOwner` seam (a package variable that
  feeds `trustedSQLFolderOwner`; the rule itself is unchanged and is proven to refuse). The folder lock and the file locks
  are proven on separate folders, because a non-trustee account cannot walk back into a folder it has just locked
  (Windows adds SYNCHRONIZE to every `CreateFile`), so "one call locks the folder and its files" was not exercised end to
  end on this non-elevated account.
- No independent adversarial review and no separate security review; no full prepush; no live SQL Server.


## Third pass: the two reviews, fixed (2026-12-17)

Both reviews are in (`review-adversarial.md`, `review-security.md`). Every finding they raised was fixed in this worktree;
nothing was pushed, merged or tagged. The corrections that change what an operator may believe are these three:

### The report's audience is wider than "local only" (security review)

The summary is one field of the sidecar `<recordings folder>\sql-status.json` as well as of the locked
`sql\status.json`. The recordings folder is locked with `secureSDDL(true)` =
`D:PAI(A;OICI;FA;;;SY)(A;OICI;FA;;;BA)(A;OICI;GRGX;;;BU)`, so `BUILTIN\Users` can read that file directly: **any local
account that can read the recordings folder can read "the SQL recorder crashed N times, newest at <UTC>"**. The field
carries a count and a UTC time only - no path, no panic text, no SQL text, no driver text - and the file is never served,
listed, copied or bundled. The earlier "Decision 2" above said the local reader was the only door; that was true of the
*reader* but not of the *file*, and the runbook now says so plainly.

**Alternative the owner can take instead:** drop `CrashReport` from `SQLPublic`, so only the locked `sql\status.json`
(and the elevated local `sql-status` answer) carries it. That makes the audience match the folder lock, at the price of
hiding the report from an unelevated local reader. Not done here: the item's contract asks for the local SQL status to
carry it, and the reviewer asked for the documents to be made true rather than for the feature to be weakened.

### The footprint sentence was stronger than the code (adversarial review)

The runbook said the reserve keeps "the samples and the crash files together inside the owner's one `maxGB` budget". That
is false while a raw dump is being written: `debug.SetCrashOutput` cannot byte-cap the live `.pending` file, and
`crashlog.MaxReadBytes` (4 MiB) caps only what the next start reads in `finish`; `crashlog.Prune` also always keeps the
newest finished file even when it alone is over `MaxBytes`. The runbook now says the reserve bounds FINISHED files at
rest, that a dump in flight is not byte-capped, and that `sqlDiskBounds` reserves exactly `min(50 MiB, share/4)` out of
the sample share.

### A refused capture no longer silences what was already captured (adversarial review)

The unreported scan and the report ran only when `crashlog.Start` returned a capture, and `Start` returns a nil capture
whenever `SecureDir` fails - the exact moment `SecureSQLCrashDir` refuses a reparse point, a hard link, an untrusted
owner or an unexpected child. One stray file in `sql\crash` therefore disabled capture AND silenced for ever dumps that
were already captured and sanitized. Both now run regardless (they read names and modification times only), and the
privacy refusal has its own fixed sentence, `sql: Crash capture could not be made private.`, distinct from
`sql: Could not complete crash capture preparation.`
