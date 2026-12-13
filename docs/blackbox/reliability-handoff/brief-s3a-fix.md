# Brief S3a-fix: fix the defects an independent review found in commit 9690092a1

Repository root is the current directory (Go module); it holds branch claude/bbrel-s3a at commit 9690092a1 (the previous work: unravis-setup made aware of the recorder's SQL service `UnravisBlackboxSql`). Read `git show --stat HEAD` and the files named below. Do not commit or push. If Go is missing, say so and write the code and tests carefully. Edit only: `internal/setup/plan.go`, `internal/setup/uninstall.go`, `internal/setup/layout.go`, `internal/setup/system.go`, `internal/setup/fake.go`, `internal/setup/os_windows.go` (only if a Windows hook must be wired), `internal/setup/plan_sql_test.go`, `internal/setup/uninstall_sql_test.go`. Do not edit `internal/blackbox/sqlservice*.go`, `settings_open_windows.go`, `thispc.go` (another team edits them).

Hard rules: never loosen a check; never change an ACL beyond what existing recorder code already does; never arm a SQL service the owner had stopped; setup must never fail an upgrade because of the SQL service unless it truly cannot replace the program.

## Fix each of these (each came from a reviewer with a concrete scenario)

F1. The notes in `plan.go` (about lines 337 and 917) tell the person to run `unravis-blackbox enable-sql` after the launch permission could not be restored. That does not restore the permission: `EnableSQL` never grants it, so the service still cannot read its replaced program. Change both notes to a fix that works: "Run setup again once the cause is fixed (a repair run restores it). If it still fails, run as administrator: unravis-blackbox remove-sql, then install-sql, run the grant it prints, then enable-sql." Name the service `UnravisBlackboxSql` and say plainly it is not recording. Update the test that asserts the old text.

F2. Orphan SQL service on uninstall: `Manager.Remove` returns not-installed before it reaches its SQL block when the host service is gone, and setup swallows that, so `UnravisBlackboxSql` stays registered, pointing at a deleted program, with no message. Fix in `removeBlackbox` (`uninstall.go`): after `m.Remove`, read the SQL service state; if it still exists, call the SQL manager's `RemoveSQL(cfg, cfg.Name)` (with `DeleteData` following the uninstall's delete-recordings choice) when the config is usable, and if that is not possible or fails, add a leftover line through `p.leftf` that names `UnravisBlackboxSql` and the fix (`unravis-blackbox remove-sql`). Also make `blackboxPresent()` (about line 61) count a present SQL service so the step is not skipped when only the SQL service remains.

F3. `bbEnv` does not implement `RevokeSQLLaunchGrants`, so on uninstall `revokeSQLLaunch` does nothing and `RemoveSQL` deletes the install record that lists the entries, leaving the SQL account's read entries behind forever. Add `RevokeSQLLaunchGrants` to `bbEnv` the same way `GrantSQLLaunchAccess` was added (hook on `System`, falls back to `blackbox.OSEnv{}`; look at the exact method signature and the unexported `sqlLaunchGrant` type in `internal/blackbox/sqlservice.go` lines 60-95: if the parameter type is unexported and cannot be named from package setup, STOP and report that instead of changing `internal/blackbox/sqlservice*.go`). Add the fake hook and a test that the revoke happens on uninstall.

F4. Regression: when `blackbox.json` is unreadable (so `cfg` is empty/invalid) and the SQL service is installed, `RemoveSQL` fails at `cfg.Validate()`, `Manager.Remove` takes its failure path and the HOST service is no longer deleted (it was before this change). Fix: wire `SQL: sqlMgr` into the Manager only when `cfg.Validate() == nil`; when it is not usable, leave `SQL` nil (old behaviour for the host) and report a leftover line for a remaining SQL service as in F2. Add a test.

F5. `NeedsAdminFor` in `layout.go` (about line 219) checks only keeper and host services, but `stopServices` now also stops the SQL service. Add `blackbox.SQLServiceName` to its list so the approval is asked up front.

F6. A SQL service that will not stop must not abort an upgrade by itself. In `stopServices`, for `blackbox.SQLServiceName` only: if the stop fails, log it (`t.log`) and continue (the program replace will report a real failure if the file is locked); keep failing for the other two services as before. Add a test.

F7. `RestoreSQLLaunchAfterReplace` may return `(false, nil)` (no install record, or a record bound to a custom config). Then the service cannot read its replaced program, but the code still restarts it and says nothing useful. Treat `!granted` like an error: set `sqlRestoreFailed` and do not restart. Say it in a note only when the SQL service WAS running before the upgrade (use `p.svcWasRunning[blackbox.SQLServiceName]`); otherwise only log it. Also, if the `State` call before the restore fails, do not silently skip: set `sqlRestoreFailed` and log.

F8. (a) The note "did not come back after the upgrade" must not appear when the SQL service was stopped before the upgrade (see F7). (b) In `uninstall.go` the `res.SQLNote` from `Remove` is only logged; it asks the person to act, so add it as a leftover line through `p.leftf` instead of (or as well as) the log.

## Tests to add or fix (each must fail if the production change is reverted)
1. Rollback: the upgrade fails after the SQL service was stopped (inject a fault after the stop, for example in the program replace or a later step; see how existing tests inject faults in `fake.go`); assert the SQL service is running again afterwards and the old program is back.
2. Grant timing: in the running-SQL upgrade test assert the order in the fake's log: stop SQL, replace the program, grant, start SQL; and assert the grant's arguments name the installed program and settings paths and the SQL service SID.
3. Upgrade with `Opts.Blackbox == nil`: assert it does not abort when the SQL stop fails (F6) and no grant is attempted.
4. `(false, nil)` restore (no install record): service not restarted, note only if it had been running (F7).
5. SQL start failure after the grant: the note names the service and the working fix text (F1).
6. Orphan uninstall (host service absent, SQL present) removes the SQL service or lists a leftover (F2); missing/invalid config (F4) still deletes the host service and lists the SQL leftover.
7. Fix the weak assertion in `TestUninstallReportsSQLRemovalFailureAsLeftover`: `strings.Contains(line, blackbox.ServiceName)` also matches `UnravisBlackboxSql`; assert on a text that distinguishes them.

## Verify
`go build ./... && go vet ./internal/setup/ ./internal/blackbox/ && gofmt -l internal/setup internal/blackbox` (must print nothing) `&& go test ./internal/setup/... ./internal/blackbox/ -count=1`. Report files changed, commands and results, which findings you could not fix and why, and every assumption you could not verify.
