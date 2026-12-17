# BL-630: the security review, finding by finding

This file covers the two findings the security review raised (the ones marked "(security)"); the rest are in
`review-adversarial.md`. Both were fixed in this worktree, on branch `external/bl-630`, with local commits only. Nothing
was pushed, merged, tagged or opened as a pull request.

Line numbers are the ones in this worktree at the time of writing.

## 1. SHOULD (security) — the ancestor walk may need a right the SQL service does not hold

**What it was.** `SecureSQLCrashDir` opened every ancestor up to the drive root with
`openDirNoFollow(p, windows.READ_CONTROL)`. `GrantSQLLaunchAccess` deliberately grants the service SID only read/execute
on the program, read on the settings file and traverse on the folders it passes through, and `SeChangeNotifyPrivilege`
covers traverse, not `READ_CONTROL`. If the service SID lacks `READ_CONTROL` on any ancestor, the whole feature silently
switches itself off and logs only a fixed sentence.

**What changed, both halves.**

1. **The ancestors are now opened with `windows.FILE_READ_ATTRIBUTES`** and the walk starts at the crash folder's parent.
   Those handles exist only to refuse a reparse point and to pin each folder against rename — `openDirNoFollow` shares
   read and write but never delete — and that needs no more right than reading attributes. The crash folder itself is
   unchanged: it is still opened with `READ_CONTROL` (its owner is read in `verifySQLCrashFolder` /
   `openSQLCrashObject`) and with `READ_CONTROL|WRITE_DAC` where its permission list is written. The reparse-point
   refusal did not get weaker: a junction in place of the crash folder is still refused by the folder's own
   `openDirNoFollow`, and a junction above it is still refused by the path check in `openSQLCrashObject`
   (`finalPath` against the requested path).
2. **A folder that cannot be made private now logs its own fixed sentence**,
   `sql: Crash capture could not be made private.`, distinct from
   `sql: Could not complete crash capture preparation.` used for any other capture trouble. The wiring wraps the
   `SecureDir` callback only to record which of the two happened; the error itself never reaches a log line, and no
   path, name, panic text, SQL text, driver error or OS error is printed.

**Where.** `internal/blackbox/sqlcrash_windows.go:109-146` (comment and the walk; `FILE_READ_ATTRIBUTES` at line 139);
`cmd/unravis-blackbox/sqlrunner.go:112-132` (the wrapper and the two fixed sentences);
`docs/remote/SQL-SERVICE-RUNBOOK.md:132-136` ("When it cannot be made private").

**Pinned by.** The existing Windows security tests still pass unchanged (the reparse, hard-link, unexpected-child and
untrusted-owner refusals), and `cmd/unravis-blackbox/sqlcrash_loop_test.go:408` proves the distinct sentence is logged
and that no path or OS error reaches it.

**Not proven.** No `UnravisBlackboxSql` service was installed or started on this machine, so the right the real service
SID holds on the real ancestors was not measured; the change lowers the right asked for, it does not prove the service
holds it. `TestSQLCrashRealOwnerReadAcceptsATrusteeOwnedObject` (`internal/blackbox/sqlcrash_windows_test.go:359`) covers
the owner read, not the ancestor rights.

## 2. SHOULD (security) — the report's audience is wider than the notes said

**What it was.** The summary is written into the sidecar `sql-status.json`, and the recordings folder is locked with
`secureSDDL(true)` = `D:PAI(A;OICI;FA;;;SY)(A;OICI;FA;;;BA)(A;OICI;GRGX;;;BU)` (`internal/blackbox/service.go:390`,
`internal/blackbox/service_windows.go:34`), so `BUILTIN\Users` can read that file directly: any local account learns
that the SQL recorder crashed N times and when. The item's contract is "local only" and the runbook said reading the
folder needs an elevated prompt.

**What changed.** The documents are now true, as the review asked, and the feature was not weakened:

- `docs/remote/SQL-SERVICE-RUNBOOK.md:113-124` says plainly that the summary is in `sql-status.json`, that any local
  user who can read the recordings folder can read it, and that it carries a count and a UTC time only.
- `.forge/bl-630/notes.md` (Third pass) says the same and corrects the earlier "Decision 2", which was true of the
  reader but not of the file.
- Both record the **alternative the owner can take instead**: drop `CrashReport` from `SQLPublic`, so only the locked
  `sql\status.json` (and the elevated local `sql-status` answer) carries it. That makes the audience match the folder
  lock, at the price of hiding the report from an unelevated local reader. It was not done here: the item's contract
  asks for the local SQL status to carry it, and the reviewer asked for the documents to be made true rather than for
  the feature to be weakened.

**A nuance the review did not mention.** `SQLPublisher` has no production caller (the Second pass says so and the
grep still finds none), so the sidecar carries the report only when an elevated SQL verb rewrites it through
`PublishSQLSignIn` (`install-sql`, `set-sql-login`, `clear-sql-login`, `remove-sql`), not on every minute. The exposure
is real, it is just not continuous; the documents describe the file's audience, which does not depend on how often it
is written.

## What was not fixed, and why

- **The audience itself.** The sidecar is still readable by `BUILTIN\Users`; only the documents changed. The
  alternative (dropping `CrashReport` from `SQLPublic`) is recorded as an owner decision, not taken.
- **The older-reader hazard.** `crashReport` is a new key in the `v:1` sidecar and `ReadSQLPublic` is a
  `DisallowUnknownFields` parser, so an older recorder on the same machine refuses the whole sidecar. The closed key
  set in the test now names the key (`internal/blackbox/sqlpublic_test.go:68-110`); the hazard for an older binary is
  unchanged, because a version bump would change the `v:1` contract.
- **No new log sentence was added for the ancestor-rights failure specifically.** The distinct sentence covers every
  reason the folder could not be proved private, including a missing right above it; naming the right would put an OS
  detail in a log line, which the item's rules forbid.

## Fixed-sentence and no-leak rules, re-checked after the changes

- Every log sentence added or kept is a fixed sentence: `sql: Crash capture could not be made private.`,
  `sql: Could not complete crash capture preparation.`, `sql: Could not read previous crash reports.`,
  `sql: Could not store the previous crash report; it will be retried.`, `sql: Could not mark the previous crash
  report.`
- No path, panic text, SQL text, driver error or OS error reaches a log line, the status file, the sidecar, the diag
  log or the CLI answer. `TestSQLCrashRefusedCaptureStillReportsEarlierDumps` asserts it for the new sentence.
- `SQLStatus.CrashReport` stays `json:"-"`; the public HTTP `/status` document is unchanged
  (`internal/blackbox/sqlcrash_test.go:14` still pins the exact four-field shape).
