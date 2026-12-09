# Independent review of PR 797 (hidden consoles), hub job 106268 (no-context, gemini lane), verified line by line by me

## Disposition
- 1 quoting, 2 detached pipes, 3 interactive Hide, 4 PENDING list, 5 lock deadline, 6 .Result hang, 7 corrupt JSON, 9 Undo-WhatIf message: real, FIXED in the follow-up PR (hub job 106270, reviewed and applied).
- 8 guard false negatives: (c) wscript without //B + hidden-launch.vbs FIXED; (a) windowsHide anywhere in args and (b) same-named variable in another function remain as known limits of the textual guard (not fixed; it errs toward reporting more, and the Go guard test plus code review cover them).
- 10 --root forwarding: FALSE, logs() takes the same args as other commands; no change.
- Added: factory logs --help and -h; BL-1024.
- Checks run (small, targeted): test-tasklog, test-check-hidden-windows, check-hidden-windows (243 files), Test-HiddenTask.ps1 (real scheduled tasks unchanged), go build + go test ./internal/winhide.

## Reviewer's raw findings
# Independent Code Review: Hidden Unattended Tasks & Task Logging

Environment note: This review was performed on Linux without Windows, `pwsh`, or `go` installed. `node tools/ci/check-hidden-windows.mjs` was executed (`ok: every child process in 7 file(s) is started hidden.`); `node tools/factory/tasklog/test-tasklog.mjs` ran through `names`, `rotation`, and `index` before failing in `corruptIndex` because `tools/factory/lib/cli-util.mjs` is not present in this workspace. All PowerShell, VBScript, and Go code was reviewed by reading.

## Findings

1. **High** — `tools/factory/tasklog/hidden-launch.vbs:13-14`
   - **What is wrong:** Command-line re-quoting uses `Replace(arg, """", "\""")` and only quotes when `Len(arg) = 0 Or InStr(arg, " ") > 0`. Trailing backslashes before the closing quote are not doubled, backslashes preceding an embedded quote (`\"`) become `\\"` instead of `\\\"`, and arguments containing tabs (`vbTab`) without spaces are left unquoted.
   - **Failing scenario:** Passing a path with a space and trailing backslash (e.g. `C:\Program Files\My App\`) or an argument with a tab (`a\tb`) through `wscript.exe //B //Nologo hidden-launch.vbs`: `wscript.exe` unquotes `WScript.Arguments` via `CommandLineToArgvW`, and `hidden-launch.vbs` re-emits `"C:\Program Files\My App\"`, which escapes the closing quote and merges subsequent arguments into one corrupted token.
   - **One-line fix:** Implement full `CommandLineToArgvW` quoting in `hidden-launch.vbs` (quote on empty, space, tab, or `"`; double backslashes before `"` and before the closing `"`).

2. **High** — `tools/factory/tasklog/HiddenTask.ps1:247-256`
   - **What is wrong:** `Start-HiddenDetached` sets `$psi.RedirectStandardOutput = $true` and `$psi.RedirectStandardError = $true` and intentionally never drains either stream (nor disposes `$p`). On Windows, anonymous pipe buffers are small (typically 4–64 KB), so any detached child that writes more than one buffer to stdout or stderr blocks permanently on `WriteFile` while the parent is alive.
   - **Failing scenario:** `tools/maint/Housekeeping.ps1:495` launches `Housekeeping.ps1 -Event $Event -Worker` via `Start-HiddenDetached`; if the worker or a child (`git`, `go`, PowerShell error/output stream) emits >64 KB before the hook exits, the worker deadlocks indefinitely while holding `housekeeping.lock`.
   - **One-line fix:** Do not attach undrained pipes in `Start-HiddenDetached` (launch via `wscript.exe //B //Nologo hidden-launch.vbs` / `run-task.mjs`, or redirect stdout/stderr to `NUL`).

3. **High** — `internal/hscli/scripts.go:298-300` and `internal/cicli/exclusive_cmd.go:86-88`
   - **What is wrong:** `runPowerShell` (documented as *"with this terminal for input"*) and `uci exclusive` call `winhide.Hide(cmd)` while also setting `cmd.Stdin = os.Stdin` and forwarding stdout/stderr to the caller's terminal. On Windows, `winhide.Hide` sets `CREATE_NO_WINDOW`, which detaches the child from the caller's console and gives it a separate, invisible console; interactive programs that open `CONIN$`/`CONOUT$` or call `ReadConsole`/`SetConsoleMode` (e.g. passphrase prompts, `Read-Host -AsSecureString`, `ssh`, `gh`) cannot read user keystrokes from the caller's terminal.
   - **Failing scenario:** Running `homestretch` (`hscli`) to execute a release script that prompts for a signing passphrase or interactive confirmation on the terminal: `pwsh` starts with `CREATE_NO_WINDOW`, fails or hangs reading from its invisible console, and cannot receive keyboard input.
   - **One-line fix:** Remove `winhide.Hide(cmd)` from interactive commands that attach `os.Stdin` to the user's terminal and add a `// winhide:ok` opt-out comment.

4. **High** — `tools/ci/check-hidden-windows.mjs:28-33`
   - **What is wrong:** `PENDING` still excludes `tools/factory/watchdog/Install-Watchdog.ps1`, `tools/maint/Housekeeping.ps1`, `tools/maint/Clean-Scratch.ps1`, and `tools/release/Invoke-RcSlot.ps1` from `kindOf()` even though all four installers have already been converted.
   - **Failing scenario:** A regression adds `New-ScheduledTaskAction -Execute 'pwsh.exe'` or an unhidden `Start-Process` to any of those four scripts; `check-hidden-windows.mjs` skips the file and exits 0.
   - **One-line fix:** Remove the `PENDING` set and `if (PENDING.has(rel)) return null;` from `tools/ci/check-hidden-windows.mjs`.

5. **Medium** — `tools/factory/tasklog/lib/tasklog.mjs:78-100`
   - **What is wrong:** In `withIndexLock`, when the 5000 ms `deadline` expires (or `mkdirSync` fails with a non-`EEXIST` error), the loop exits with `held = false` and still executes `action()` unlocked. Additionally, the stale-lock threshold is 10000 ms while the wait deadline is 5000 ms, so any process arriving within 5 seconds of a crashed lock holder will never clear the stale lock and will instead run unlocked.
   - **Failing scenario:** A lock holder crashes, and two scheduled tasks finish 2 seconds later; both wait 5 seconds without clearing the 10-second stale lock, fall through with `held = false`, and perform concurrent `readIndex`/`writeIndexAtomic` calls on `index.json`, losing one task's run record.
   - **One-line fix:** Make `deadline` exceed the stale-lock threshold (e.g. 12000 ms) and abort/return an error if `held` is `false` instead of running `action()` unlocked.

6. **Medium** — `tools/factory/tasklog/HiddenTask.ps1:222-228`
   - **What is wrong:** `Start-HiddenProcess` calls `[Threading.Tasks.Task]::WaitAll(@($out, $err), 2000)` (on timeout) and `WaitAll(..., 5000)` (on normal exit), then unconditionally reads `$out.Result` and `$err.Result`. If `WaitAll` returns `$false` because a grandchild process inherited and kept a pipe handle open, `.Result` blocks synchronously until the grandchild exits.
   - **Failing scenario:** `Start-HiddenProcess -WaitMs 1500` runs a command whose grandchild survives `taskkill /T` and keeps stdout open; `WaitAll(..., 2000)` times out, and `$out.Result` hangs `Start-HiddenProcess` indefinitely instead of returning `124`.
   - **One-line fix:** Only read `$out.Result` / `$err.Result` when the task's `IsCompletedSuccessfully` is true (otherwise treat unread output as empty).

7. **Medium** — `tools/maint/Convert-TasksToHidden.ps1:62-68, 103`
   - **What is wrong:** `Read-OriginalActions` calls `ConvertFrom-Json` without a `try/catch` and is called at line 103 outside the per-task `try/catch`. Under `$ErrorActionPreference = 'Stop'`, a corrupt or truncated `original-actions.json` terminates the entire script immediately.
   - **Failing scenario:** `original-actions.json` is empty or invalid JSON; running `Convert-TasksToHidden.ps1 -Undo` crashes at line 66 before restoring any task, leaving all converted tasks unrecoverable by `-Undo`.
   - **One-line fix:** Wrap `ConvertFrom-Json` in `Read-OriginalActions` in `try/catch` (returning `[ordered]@{}` or backing up the corrupt file with a warning).

8. **Medium** — `tools/ci/check-hidden-windows.mjs:174-195, 225-230, 287`
   - **What is wrong:** Three static-analysis false negatives: (a) `args.some((a) => HIDE.test(a))` matches `windowsHide: true` anywhere inside a callback or nested call in the argument list; (b) `variableHides(masked, name)` matches any `const|let|var <name> = ...` anywhere in the file, so a variable name like `opts` defined with `windowsHide: true` in one function suppresses checks on a different `opts` in another function; (c) `checkPs` accepts `New-ScheduledTaskAction -Execute 'wscript.exe'` without verifying `//B` or `hidden-launch.vbs`.
   - **Failing scenario:** A script calls `exec('cmd', () => spawn('x', { windowsHide: true }))` or defines `const opts = { windowsHide: true }` in one helper and `spawn('cmd', opts)` with a different `opts` in another; `check-hidden-windows.mjs` reports clean while the unhidden call flashes a console window.
   - **One-line fix:** Check `windowsHide: true` only on the top-level options object of the call (and require `//B` and `hidden-launch.vbs` for `wscript.exe` in `checkPs`).

9. **Low** — `tools/maint/Convert-TasksToHidden.ps1:115`
   - **What is wrong:** In `-Undo -WhatIf`, the message formats `$($rec.Execute)`, but `$rec` stores an `.Actions` array (`$rec.Actions[0].Execute`) and has no `.Execute` property.
   - **Failing scenario:** Running `Convert-TasksToHidden.ps1 -Undo -WhatIf` prints `would restore the original action ()` with an empty executable name.
   - **One-line fix:** Change `$($rec.Execute)` to `$($rec.Actions[0].Execute)` on line 115.

10. **Low** — `tools/factory/factory.mjs:151, 193`
    - **What is wrong:** `main()` forwards `[...leading, ...args]` (which includes `--root` if passed before the subcommand) to `logs()`, while `logs()` calls `parseArgs` without `root: 'value'` in its options map.
    - **Failing scenario:** Running `factory --root /path/to/repo logs` fails option parsing with an unknown `--root` flag instead of displaying task logs.
    - **One-line fix:** Call `logs(args)` without `leading` on line 193 (or add `root: 'value'` to `logs`'s `parseArgs` options).

VERDICT: FINDINGS
