# BL-630: the adversarial review, finding by finding

Both reviews of this item are in. This file covers the findings of the adversarial review; the two findings marked
"(security)" are in `review-security.md`. Every finding below was fixed in this worktree, on branch `external/bl-630`,
with local commits only. Nothing was pushed, merged, tagged or opened as a pull request.

Line numbers are the ones in this worktree at the time of writing.

## 1. MUST — a partially marked batch let the durable report regress

**What it was.** `ReportCrashes` built the summary from the unreported files alone and assigned it, never consulting the
durable report. `writeStatus` writes the status and THEN marks file by file, so a process that died after the durable
write but after only some `crashlog.MarkReported` calls left leftovers behind: the next start saw only those and
overwrote an already durable `{Count:3, NewestUTC:T3}` with `{Count:1, NewestUTC:T1}`. Both fields went down and the
operator lost crashes that had already been reported.

**What changed.** `ReportCrashes` now reads the durable report first and the summary can only move forward: the count is
`max(len(files), durable.Count)` and the newest time is `max(newest of files, durable.NewestUTC)`. The leftover files are
still acknowledged (they are marked after the next synced durable write, as before); they are simply never counted a
second time. `r.crashLoaded` is set so the lazy read in `writeStatus` cannot overwrite the merged value.

**Where.** `internal/bbsql/status.go:91` (`ReportCrashes`), the merge at `internal/bbsql/status.go:109-118`, the durable
read helper at `internal/bbsql/status.go:52`.

**Pinned by.** `internal/bbsql/status_test.go:138`
(`TestSQLCrashReportNeverStepsBackFromAPartiallyMarkedBatch`: a durable `{3, T}`, one unmarked file older than `T`, the
next start keeps `{3, T}` and marks the file) and the same through the real service wiring at
`cmd/unravis-blackbox/sqlcrash_loop_test.go:374`
(`TestSQLCrashPartiallyMarkedBatchKeepsTheDurableReport`).
`internal/bbsql/status_test.go:162` (`TestSQLCrashReportCountsANewBatchForward`) pins the other half: a genuinely new
batch still counts forward.

**Red before the fix (real output).** With the old body restored:

```
--- FAIL: TestSQLCrashReportNeverStepsBackFromAPartiallyMarkedBatch (0.03s)
    status_test.go:153: the next start stepped the durable report back: &{Count:1 NewestUTC:2026-12-01 10:00:00 +0000 UTC}, want {3, 2026-12-01 11:00:00 +0000 UTC}
--- FAIL: TestSQLCrashPartiallyMarkedBatchKeepsTheDurableReport (0.04s)
    sqlcrash_loop_test.go:398: the next start stepped the durable report back: &{Count:1 NewestUTC:2026-12-16 20:28:38 +0000 UTC}, want {3, 2026-12-16 21:28:38 +0000 UTC}
```

## 2. SHOULD — a refused capture also refused the report, for ever

**What it was.** `cmd/unravis-blackbox/sqlrunner.go` gated the whole `Unreported` / `ReportCrashes` block on
`capture != nil`, and `crashlog.Start` returns a nil capture whenever `SecureDir` fails (`internal/crashlog/crashlog.go:101`)
— exactly when `SecureSQLCrashDir` refuses a reparse point, a hard link, an untrusted owner or an unexpected child. One
stray file in `sql\crash` therefore disabled capture AND permanently silenced dumps that were already captured and
sanitized.

**What changed.** The scan and the report now run whether or not the capture could be prepared. They read file names and
modification times only, never a dump's content, and the dumps they report were sanitized by an earlier start. The two
fixed log sentences are unchanged (`Could not read previous crash reports.` / `Could not store the previous crash report;
it will be retried.`).

**Where.** `cmd/unravis-blackbox/sqlrunner.go:138-147` (the block is no longer conditional).

**Pinned by.** `cmd/unravis-blackbox/sqlcrash_loop_test.go:408`
(`TestSQLCrashRefusedCaptureStillReportsEarlierDumps`): a `SecureDir` that refuses, an earlier finished dump, and the
start still reports one crash and marks the file.

**Red before the fix (real output).**

```
--- FAIL: TestSQLCrashRefusedCaptureStillReportsEarlierDumps (0.01s)
    sqlcrash_loop_test.go:425: the privacy refusal was not logged as its own fixed sentence: [sql: Could not complete crash capture preparation.]
```

(the assertion order in the committed test puts the report first, so the "a refused capture silenced the dumps" message
is the one a reader sees today).

## 3. SHOULD — a clock that steps back lost the report in both directions

**What it was.** `bbsql.ValidCrashReport` refuses a `NewestUTC` more than a minute ahead of the reader's clock, and
`Finished.Time` is the dump's modification time. After a step back the dump looks like it is in the future, so
`ReportCrashes` returned `errWriteFailed` on every start for ever; and `ReadCrashReport` dropped an already durable
report, so the next `writeStatus` wrote a status with no report at all.

**What changed, in both directions.**

- Write time: a newest time ahead of the clock is clamped to "now" before it is validated
  (`internal/bbsql/status.go:105-107`), so the report is written instead of failing on every start.
- Read of the durable report: the clock is no longer part of that rule. A report already on disk is kept whenever its
  count is in range and its time is a real UTC instant (`crashReportShape`, `internal/bbsql/status.go:24`), so a step
  back cannot erase it and the next status write carries it over. `ReadCrashReport` therefore no longer takes a reader
  clock (`internal/bbsql/status.go:52`; callers `internal/bbsql/runner.go:983`,
  `internal/blackbox/sqlservice.go:1336`).
- Readers are unchanged: `ValidCrashReport` (`internal/bbsql/status.go:36`) is still the only gate that lets a report
  into an answer, so a report dated ahead of the reader is still dropped and never printed.

**Pinned by.** `internal/bbsql/status_test.go:191` (`TestSQLCrashReportClampsADumpTimeAheadOfTheClock`) and
`internal/bbsql/status_test.go:216` (`TestReadCrashReportKeepsADurableReportAheadOfTheClock`, which also proves the
reader still refuses to answer it and that a count outside the retention is still refused).

**Red before the fix (real output).**

```
--- FAIL: TestSQLCrashReportClampsADumpTimeAheadOfTheClock (0.01s)
    status_test.go:205: a dump dated ahead of the clock was refused: A SQL sample or status file could not be written.
--- FAIL: TestReadCrashReportKeepsADurableReportAheadOfTheClock (0.02s)
    status_test.go:224: a durable report ahead of the clock was dropped: <nil>
```

(The second red run had to give the temporary old code a clock that sees the report as "ahead"; the committed test uses
the runner's own clock, which is what the production reader used.)

## 4. SHOULD — `lastSlowAt` blanked the whole SQL status on the same clock hazard

**What it was.** `readSQLStatus` returned the whole `off` object when `p.LastSlowAt` was more than a minute ahead of
`now`, although `crashReport`, `reason`, `code` and `failedAt` in the same function drop only the bad field. A clock step
back after a statement timeout turned the recorder's own SQL section to "off".

**What changed.** An out-of-range value is dropped and the record is kept: a negative `slowReads`, and a zero or future
`lastSlowAt`. Neither field is part of `SQLStatus`, so nothing of a dropped value can reach an answer.

**Where.** `internal/blackbox/server.go:407-416` (and the doc comment at `internal/blackbox/server.go:341-348`).

**Pinned by.** `internal/blackbox/sqlstatus_slow_test.go:19`
(`TestReadSQLStatusParsesSlowReadKeysAndDropsOutOfRange`): "a negative count", "a time in the future" and "the zero
time" moved from `off` to `on, field dropped`, and every subtest also proves the published record still holds no slow
key. "a count that is not a number" and "any other unknown key" still blank the record.

**Red before the fix (real output).**

```
--- FAIL: TestReadSQLStatusParsesSlowReadKeysAndDropsOutOfRange/a_negative_count (0.01s)
        sqlstatus_slow_test.go:42: state = "off", want "on" (body {"enabled":true,"state":"on","failures":0,"slowReads":-1})
--- FAIL: TestReadSQLStatusParsesSlowReadKeysAndDropsOutOfRange/a_time_in_the_future (0.02s)
        sqlstatus_slow_test.go:42: state = "off", want "on" (body {"enabled":true,"state":"on","failures":0,"lastSlowAt":"2026-12-16T22:39:22Z"})
--- FAIL: TestReadSQLStatusParsesSlowReadKeysAndDropsOutOfRange/the_zero_time (0.01s)
        sqlstatus_slow_test.go:42: state = "off", want "on" (body {"enabled":true,"state":"on","failures":0,"lastSlowAt":"0001-01-01T00:00:00Z"})
```

## 5. SHOULD — the runbook's footprint sentence was stronger than the code

**What it was.** `docs/remote/SQL-SERVICE-RUNBOOK.md` said the reserve keeps "the samples and the crash files together
inside the owner's one `maxGB` budget". That is false while a raw dump is being written: `debug.SetCrashOutput` cannot
byte-cap the live `.pending` file, `crashlog.MaxReadBytes` (4 MiB) caps only the read in `finish`, and `crashlog.Prune`
always keeps the newest file even if it alone exceeds `MaxBytes`.

**What changed.** The runbook now says the reserve bounds FINISHED files at rest, that a raw dump in flight is not
byte-capped, that pruning always keeps the newest file even when it alone is over the cap, and that `sqlDiskBounds`
reserves exactly `min(50 MiB, share/4)` out of the sample share.

**Where.** `docs/remote/SQL-SERVICE-RUNBOOK.md:125-131` ("What is kept, and what the reserve does NOT bound"). The same
correction is recorded in `.forge/bl-630/notes.md` (Third pass).

## 6. SHOULD — no test proved a SUCCESSFUL adoption through the real owner read

**What it was.** Every "locks to the three trustees", reparse, hard-link and unexpected-child test in
`internal/blackbox/sqlcrash_windows_test.go` stubs `sqlCrashOwner` to return `bbsql.FolderOwnerSID()`; only one subtest
used the real `sqlCrashOwner`, and it proved the refusal direction. A defect in the real owner read would fail closed,
so the tests would stay green while capture was permanently off in production.

**What changed.** One new test exercises the real `sqlCrashOwner` with no seam installed, in the success direction:

- on a folder this account owns, the real handle read must equal the independent Win32 named read
  (`ownerSIDFromWindows`) and must be a canonical SID string;
- every trustee SID must survive the same round trip (`windows.StringToSid(...).String()`) and be accepted by
  `trustedSQLFolderOwner` — the read returns exactly that form;
- when this machine has a folder a trustee really owns that this account can open, the real adoption path
  (`openSQLCrashObject`) must ACCEPT it, and the handle read must agree with the named read. When no such folder exists
  the test says so in its log and the deterministic half still runs.

**Where.** `internal/blackbox/sqlcrash_windows_test.go:359`
(`TestSQLCrashRealOwnerReadAcceptsATrusteeOwnedObject`).

**Red before the fix (real output).** With the real read made to fail closed (the defect the test exists to catch):

```
--- FAIL: TestSQLCrashRealOwnerReadAcceptsATrusteeOwnedObject (0.01s)
    sqlcrash_windows_test.go:383: the real owner read failed on a folder this account owns: blackbox: could not read the owner
```

On this machine the opportunistic half did find a trustee-owned object and the adoption succeeded, so the success
direction is exercised here and not skipped.

## 7. NOTE — a new key in the `v:1` sidecar

**What it was.** `internal/blackbox/sqlpublic.go` writes `SQLPublic.CrashReport` into `sql-status.json`, and
`ReadSQLPublic` is a `DisallowUnknownFields` parser, so an older reader on the same machine refuses the whole sidecar.
`TestSQLPublicNeverHoldsNameServerOrPassword` still asserted a closed key set that did not include `crashReport`.

**What changed.** The allowed set names `crashReport`, and a second case publishes a sidecar WITH a report and proves it
still holds a count and a UTC time only, no other key, and none of the secret bits the test hunts for.

**Where.** `internal/blackbox/sqlpublic_test.go:68-110`.

## Not fixed, and why

- **The older-reader hazard itself.** The test now names the key, but an OLDER recorder binary on the same machine still
  refuses a sidecar that carries `crashReport`, because the key is new in `v:1`. Making that safe needs either a version
  bump (which changes the `v:1` contract) or a compatibility shim in the older reader; neither is in this item's scope
  and the rule here is to leave the public documents exactly as they are.
- **The monotone summary can keep an ahead-of-clock time.** Because a durable report ahead of the clock is now kept and
  the summary only moves forward, a time that landed ahead of the clock (a step back) stays in the durable file until a
  later batch carries a newer one. Readers still refuse to answer it. Bounding how far ahead a durable time may be would
  reintroduce "the report is lost in both directions", so it was not done.
- **The pending-file grace is still skipped** (`Grace: -time.Nanosecond`). That was decided in the Second pass and no
  review finding asked for it to change.
- **No `-race` run in this pass.** The verification asked for is `go vet`, `go test -count=1` and `gofmt -l`; the known
  `-race` failures in `internal/blackbox` recorded in the Second pass are untouched by this work.

## Review round 2 (2026-12-17)

A second review of this branch found two defects in the fixes above. Both are fixed here with local commits only
(`2946e091`, `f8db6524`); nothing was pushed. Red output before each fix: `red-review2.log`; every command after both
fixes: `green-review2.log`.

### Defect 1 — the max() merge lost new crashes (fixes finding 1 above)

**What it was.** `ReportCrashes` merged a scan with the durable report by `max()`. A durable `{3, T-3h}` plus exactly one
genuinely new crash became `{3, now}`, and a crash loop (each restart finds the one dump the last run left) showed `1`
for ever. `TestSQLCrashReportCountsANewBatchForward` only covered a new batch larger than the durable count.

**Meaning chosen: cumulative.** `Count` is how many crashes of the service have been reported so far, `NewestUTC` the
newest of them. Why: finding 1's own fix, its code comment ("never replaced by a smaller count") and the runbook all
commit to a count that never goes down, and a count that never goes down but must reflect a new crash can only be
cumulative; a per-start "batch" count would have to drop from 3 to 1 and would hide a crash loop. The retention bound
every reader enforces (`crashReportShape`, at most `crashlog.DefaultMaxFiles` = 10, pinned by
`TestReadCrashReportKeepsADurableReportAheadOfTheClock`) is kept, so the count saturates at 10 ("10 or more") instead of
being refused.

**What changed.** Files whose crash time is after the durable newest time are new and added; files at or before it are
leftovers of a batch already counted (finding 1's case) and are marked again without being counted. Marked files never
reach `ReportCrashes`. A time ahead of the clock is still clamped to now. The expected count of
`TestSQLCrashReportCountsANewBatchForward` moves from 3 to 4 (1 durable + 3 new). Residual, only after a clock step
back: a leftover of a clamped batch can be counted once more, and a new crash dated before the durable time is marked
but not counted (documented in `internal/bbsql/status.go` and the runbook).

**Pinned by** (`internal/bbsql/status_test.go`): `TestSQLCrashReportCountsOneNewCrashAfterALargerDurableReport`,
`TestSQLCrashReportCountsOnlyTheNewFilesOfAMixedBatch`, `TestSQLCrashReportCountsEveryRestartOfACrashLoop`,
`TestSQLCrashReportSaturatesAtTheRetentionBound`, and the corrected `TestSQLCrashReportCountsANewBatchForward`. The
earlier tests for the partially marked batch, the clock clamp and tick/stop preservation pass unchanged.

### Defect 2 — a refused crash folder was still scanned and marked (reverses finding 2 above, security)

**What it was.** Finding 2 made `crashlog.Unreported` and `MarkReported` run even when `SecureSQLCrashDir` refused the
folder. Neither checks links: with a junction in place of `sql\crash` the scan listed another folder and MarkReported
renamed files there, and files nobody vouched for were counted.

**What changed.** `cmd/unravis-blackbox/sqlrunner.go` records what `SecureDir` proved (`sqlCrashFolder`: unchecked,
refused, verified) and `sqlCrashMayScan` allows the scan only for a verified folder. A refused folder, or one that could
not even be created, is not listed, counted or renamed; the durable report stays as an earlier start wrote it, and the
existing fixed sentence `sql: Crash capture could not be made private.` is logged (`sqlCrashPrepLine`). A capture that
fails after the folder was verified (sweep, prune, pending file) still reports earlier dumps: the folder and every file
in it were just proved private, so that half of finding 2 stands. The runbook says so.

**Pinned by** (`cmd/unravis-blackbox/sqlcrash_loop_test.go`): `TestSQLCrashRefusedFolderIsNeverReadCountedOrMarked`
(replaces `TestSQLCrashRefusedCaptureStillReportsEarlierDumps`, which pinned the opposite),
`TestSQLCrashVerifiedFolderStillReportsWhenCaptureCannotStart`, `TestSQLCrashScanDecisionOnlyTrustsAVerifiedFolder`,
`TestSQLCrashUncreatableFolderIsNeverListed`; Windows only
(`cmd/unravis-blackbox/sqlcrash_refuse_windows_test.go`): `TestSQLCrashJunctionedFolderIsRefusedAndNothingBehindItIsTouched`
(real junction, real `SecureSQLCrashDir`).

**Not proven.** The Windows-only test was compiled (`GOOS=windows go vet`) but not run: this round ran on Linux.
`-race` ran for `internal/bbsql` and `cmd/unravis-blackbox` only.

## Review round 3 (2026-12-17, whole-diff reviewer)

An independent reviewer read the whole BL-630 diff and raised four findings. Each was checked against the code first; all
four held. Fixed with local commits only on `external/bl-630` (`5f0c7864`, `7e989ce0`, `c477833f`, `972e13cd`,
`6c5dfb16`); nothing was pushed. Red output (tests written, no fix): `red-review3.log`; every command after all fixes:
`green-review3.log`.

### Finding 1 — compatibility: strict older readers lose the whole SQL status

**Checked.** True for both files. Every reader of the v:1 sidecar `sql-status.json` (`ReadSQLPublic`, develop's too) and,
before this round, every reader of `sql/status.json` (`readSQLStatus`, `bbsql.ReadCrashReport`; the ops coverage read in
`internal/clicore/cmdtree/ops_coverage.go` goes through `ReadSQLPublic` and `ReadSQLStatusFacts`) decodes with
`DisallowUnknownFields`, so one new key makes them refuse the whole file: the SQL state reads "off" and the CLI says
"unknown". Develop's own runner already writes `slowReads`/`lastSlowAt` into `status.json`, which develop's reader does not
know, so develop has the same defect for slow reads.

**(a) Sidecar — fixed (`5f0c7864`).** `crashReport` is out of `SQLPublic`, `ReadSQLPublic` and the publisher's
change-compare: the v:1 key set is develop's exactly (the "decision the owner can take instead" the runbook already
named). `ReadSQLStatusFacts` takes the report from the runner's own locked `status.json`, so only an elevated local
reader sees it, which also makes the audience match the folder lock. The sidecar reader stays strict: its closed key
set is a documented contract, so a future key there needs `v: 2`. Pinned by
`TestSQLPublicSidecarAfterACrashStillDecodesWithAStrictOlderReader` (develop's reader struct, strict, on a sidecar
written after a crash; the report still reaches the elevated door) and `TestSQLPublicNeverHoldsNameServerOrPassword`
(closed key set without `crashReport`); `TestSQLCrashInvalidReportIsDroppedAndTheStatusSurvives` now checks the
sidecar-first door instead of a sidecar carrying the report.

**(b) `sql/status.json` — fixed (`7e989ce0`).** Choice: keep `crashReport` in `status.json` (the item's contract puts the
report in the local status; no new file format) and make this build's readers ignore a key they do not know.
`readSQLStatus` and `bbsql.ReadCrashReport` drop `DisallowUnknownFields`; everything else stays strict (size cap, one
JSON value, required fields, types of known keys, closed words, state/enabled agreement). An unknown key's value is never
copied: only named fields are. Why not a second file: it would need its own lock, writer, atomic replace and reader for
one count and one time, and an older CLI would still break on `slowReads` from develop. Why not a v2 of `status.json`:
older readers refuse it just the same. CLIs older than this change still report the SQL service as unknown while they
read `status.json` after a crash (or a slow read); that is written in the runbook's new "Compatibility" bullet.
`TestStatusSQLNoInstanceOrError` changed meaning on purpose: it still proves no extra key's text reaches `/status`, but
now that the record keeps its own fields instead of reading "off" (it pinned the strictness that caused this finding).
Pinned by `TestReadSQLStatusIgnoresAKeyANewerRunnerAdds`, `TestReadCrashReportIgnoresAKeyANewerRunnerAdds`, the
"any other unknown key" case of `TestReadSQLStatusParsesSlowReadKeysAndDropsOutOfRange` (now "on", value not published)
and `TestOpsCoverageReadsSQLServiceStateAndProfileEndToEnd/status file with a newer runner's keys is still working`.

### Finding 2 — an unexpected child in `sql\crash` failed the whole SQL setup — fixed (`c477833f`)

**Checked.** True: `verifySQLCrashFolder` refuses any child that is not a Go capture name (e.g. `desktop.ini`) and
`secureSQLDirWithWarnings` returned that error, so `install-sql`/`enable-sql` failed with "unsafe SQL crash storage".

**Fix.** The decision is the portable `sqlCrashFolderSetup` (`internal/blackbox/sqlcrash.go`): a folder that passed
verification is adopted as before; one that failed ANY check is not adopted, not locked, not trusted, and setup returns
the fixed warning `sql-crash-folder-left` (folder path only, never the cause text) and completes the rest of the SQL
setup. Capture stays off because the service's `SecureSQLCrashDir` refuses the same folder at start and the runner then
neither lists nor renames anything there (round 2). A reparse point in the crash folder's place is refused before the
decision and still fails the setup. Note: the SQL data folder above is still locked with an inheritable list, so
Windows may add those inherited SYSTEM/Administrators/service entries to a non-protected crash folder; its own entries,
owner and files are not changed. Pinned by `TestSQLCrashFolderSetupAdoptsOnlyAVerifiedFolder` (portable) and, Windows
only, `TestSecureSQLDirLeavesAnUnverifiedCrashFolderAndWarns` (desktop.ini, a foreign owner, a real junction).

### Finding 3 — a deleted crash file stayed pending and logged on every write — fixed (`972e13cd`)

**Checked.** True: `MarkReported` wraps the rename error with `%w`, so a missing file failed with `os.ErrNotExist`, stayed
in `pendingCrashes` and logged "sql: Could not mark the previous crash report." on every status write.

**Fix.** `os.ErrNotExist` counts as acknowledged (nothing left to rename). Any other failure is still retried on every
write but its sentence is logged once per file (`Runner.crashMarkLogged`), and the entry is cleared once the file is
marked. Pinned by `TestSQLCrashMarkOfADeletedFileIsAcknowledgedAndOtherFailuresLogOnce` (deleted file: no log, not
pending; a real rename failure: logged once over six writes, marked on the retry once the obstacle is gone).

### Finding 4 — more than 10 unreported files were never reported — fixed (`6c5dfb16`)

**Checked.** True: `ReportCrashes` returned `errWriteFailed` for more than `crashlog.DefaultMaxFiles` files, so nothing
was written or marked and every start met the same pile.

**Fix.** The newest `DefaultMaxFiles` by time are counted (the count saturates at 10; every new crash is newer than every
leftover, so none is lost from the count) and all files are acknowledged. Runbook says so. Pinned by
`TestSQLCrashReportMoreFilesThanKeptStillReportsAndAcknowledgesAll` (13 files, in order and reversed).

### Verification and what is not proven

`gofmt -l` (changed files), `go build ./...`, `go vet` and `GOOS=windows go build ./...` / `go vet` on `internal/bbsql`,
`internal/blackbox`, `internal/crashlog`, `cmd/unravis-blackbox`, `internal/clicore/...`, `go test -count=1` on the same,
`go test -count=1 -race` on `internal/bbsql` and `cmd/unravis-blackbox`: all pass (`green-review3.log`). This round ran on
Linux: `TestSecureSQLDirLeavesAnUnverifiedCrashFolderAndWarns` was compiled (`GOOS=windows go vet`) but not run.
