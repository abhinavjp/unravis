# BL-623 notes (workstream 3, 2026-12-22)

Four parts of the item, checked on develop (1821dcf3e):

1. `tools/ci/watch-test-windows.ps1` Get-Process per window per poll: done before. Line 94 `$skip` (commit fb4c070b3) caches every
   window judged not to be a test's by window handle, and line 111 skips cached windows, so Get-Process runs once per new window, not
   on every 50 ms poll. Handles of gone windows are dropped (line 108) because Windows reuses handles. Not changed.
2. `internal/setup/notice_windows.go` `closeThreadWindows`: fixed. The EnumThreadWindows callback is now `closeWindowCallback`, made
   once at package level. Test: `internal/setup/notice_callback_windows_test.go`
   (`TestBL623CloseThreadWindowsManyTimesDoesNotRunOutOfCallbacks`, 2500 calls on the test's own window-less thread; would panic with
   one NewCallback per call). Windows-only; compiled here with `GOOS=windows go vet` and `GOOS=windows go test -c`, not run.
3. `tools/ci/prepush.sh` `watch_start`: fixed. When `/proc/$$/winpid` is unreadable (empty, not a number, or 0) it warns once and
   does not start the watcher; `watch_noroot` keeps the second call (step 9) from warning again. Checked with `bash -n` and a small
   harness that fakes a Git Bash host on Linux (one warning, no watcher pid); node tools/ci/test-prepush-{result,scoped,steps}.mjs pass.
4. Rule 9 (`docs/ci/THREAD-GATE.md`, rules for a thread's change): added the sentence that the watcher sees only windows owned by a
   `*.test.exe`, so a box from a child process is not seen.

Owed before ticking: one prepush run on the owner's Windows PC with the watcher quiet.
