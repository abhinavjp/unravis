# BL-623 notes (workstream 3, 2026-12-22)

Four parts of the item, checked on develop (1821dcf3e):

1. `tools/ci/watch-test-windows.ps1` Get-Process per window per poll: mostly done before. Line 94 `$skip` (commit fb4c070b3) caches
   every window judged not to be a test's by window handle, and skipped windows are not asked about again. Handles of gone windows
   are dropped because Windows reuses handles. Gap fixed after review: a window whose process `.Path` was null (elevated or another
   user's process) or whose Get-Process failed was never put in `$skip`, so it was asked about every 50 ms. The loop now decides on
   `.ProcessName -like '*.test'` (readable without elevation), so a real `*.test.exe` window is still caught, and puts every other
   window, including one whose process cannot be read at all, in `$skip`. The root-pid descendant check is unchanged. Note: the C#
   `Visible()` already passes on only windows whose image (QueryFullProcessImageName) ends in `.test.exe`, so a null `.Path` there
   was most likely an elevated `*.test.exe`, which the old loop neither logged nor cached; reading `ProcessName` now logs it.
   PowerShell is not installed here, so the script was not parse-checked or run.
2. `internal/setup/notice_windows.go` `closeThreadWindows`: a tidy-up, not a bug fix. The old code called `syscall.NewCallback` per
   call, but its closure captured nothing, and the Go runtime caches callbacks by function value, so every call already reused one
   slot and 2500 calls would not have failed. Checked in go1.27.5 `$(go env GOROOT)/src/runtime/syscall_windows.go`:
   `compileCallback` builds `key := winCallbackKey{(*funcval)(fn.data), cdecl}` (line 316) and returns the existing slot when
   `cbs.index[key]` is found (lines 320-324); only a new key takes a slot, and past `cb_max` (2000, `zcallback_windows.go` line 5)
   it throws "too many callback functions" (lines 331-334). A closure literal that captures nothing is one static funcval, so the
   key never changed. The callback is now `closeWindowCallback`, made once at package level, which makes the reuse explicit and
   keeps it safe if someone later adds captured state. Test: `internal/setup/notice_callback_windows_test.go`
   (`TestBL623CloseThreadWindowsManyCallsStayFine`, 2500 calls on the test's own window-less thread): a smoke check that many calls
   stay fine, not a regression test (the old code would pass it too). Windows-only; compiled here with `GOOS=windows go vet` and
   `GOOS=windows go test -c`, not run.
3. `tools/ci/prepush.sh` `watch_start`: fixed. When `/proc/$$/winpid` is unreadable or not a process id (empty, not a number, or 0) it warns once and
   does not start the watcher; `watch_noroot` keeps the second call (step 9) from warning again. Checked with `bash -n` and a small
   harness that fakes a Git Bash host on Linux (one warning, no watcher pid); node tools/ci/test-prepush-{result,scoped,steps}.mjs pass.
4. Rule 9 (`docs/ci/THREAD-GATE.md`, rules for a thread's change): added that the watcher sees only windows owned by a `*.test.exe`, so
   a box from a child process that is not itself a `*.test.exe` is not seen, and that prepush skips the watcher with a WARN line
   when it cannot find its own Windows process id.

Owed before ticking: one prepush run on the owner's Windows PC with the watcher quiet.

- Added internal/setup/notice_callback_test.go (all OSes): TestBL623CloseThreadWindowsMakesNoCallbackPerCall reads notice_windows.go and fails if closeThreadWindows calls NewCallback or no package-level callback exists. Fails on develop notice_windows.go. The Windows smoke check stays as a sibling.
