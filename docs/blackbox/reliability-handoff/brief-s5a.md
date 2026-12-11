# Brief S5a: clean-VM "break it" harness for the Unravis Blackbox recorder

You work in the git worktree at D:\Scratch\bbrel-s5 (branch claude/bbrel-s5-harness). Do not commit, push or touch any other folder. Do not load skills. Report every defect you notice while reading, but only change the files listed under "Allowed files".

## Why
On 11 Dec 2026 SQL recording silently did not work on a production server because the recorder's SQL Windows service (`UnravisBlackboxSql`) was never installed; `install-sql` had printed only "The SQL command could not be completed.". The failure CATEGORY is: setup steps that can be skipped or fail silently, services that die or are removed, and messages that hide the real reason. We need a harness that runs the REAL `unravis-blackbox.exe` on a disposable Windows VM (a GitHub-hosted `windows-2022` runner), deliberately breaks it, and records evidence. Today many scenarios are KNOWN to fail; later changes will fix them one by one. So every scenario carries an expectation: `pass` or `known-gap:<FM-id>` (ids from docs/blackbox/failure-modes.json). The job fails only on an UNEXPECTED result: a `pass` scenario that fails, or a `known-gap` scenario that now passes (message: "now passes, flip the expectation"). Evidence is the product: every scenario writes logs and JSON that show what was run and what came back.

## Read first (read-only)
- docs/blackbox/failure-modes.json and FAILURE-MODES.md (the catalogue you serve; use its FM ids)
- cmd/unravis-blackbox/main.go (all commands: install, start, stop, apply, update, remove, status, sql-status, install-sql, enable-sql, remove-sql, setup-sql, config set/show, snapshot, run ...), helptext.go, statuscmd.go
- internal/blackbox/service.go, service_windows.go, sqlservice.go, sqlservice_windows.go (what the commands do to services, ACLs, folders)
- tools/release/Invoke-Smoke.ps1 and .github/workflows/verify-release.yml (existing clean-VM style and conventions; PowerShell 7 and Windows PowerShell 5.1 both exist on the runner: write scripts that run under `pwsh`)
- docs/ci/COMPLETENESS-GATES.md is NOT needed.

## Allowed files (create only these)
- `.github/workflows/blackbox-reliability.yml`
- `tools/blackbox-reliability/Invoke-Reliability.ps1` (entry point)
- `tools/blackbox-reliability/Lib.ps1` (helpers; pure functions testable without admin)
- `tools/blackbox-reliability/scenarios/*.ps1` (one file per scenario group)
- `tools/blackbox-reliability/expectations.json`
- `tools/blackbox-reliability/Test-Lib.ps1` (self-test of the pure helpers; runs anywhere with pwsh, no admin, no services)
- `tools/blackbox-reliability/README.md` (short: what it is, the safety rule, how to add a scenario)

## Safety rule (most important, build it first and test it)
This harness installs and deletes Windows services and rewrites folder ACLs. It must NEVER run on a developer PC or any real server. `Invoke-Reliability.ps1` refuses to do anything unless ALL hold: `$env:GITHUB_ACTIONS -eq 'true'` and `$env:RUNNER_ENVIRONMENT -eq 'github-hosted'`; no service named `UnravisBlackbox` or `UnravisBlackboxSql` exists yet; `C:\Program Files\Unravis Blackbox` does not exist; the process is elevated. Refusal exits 3 with a one-line reason and touches nothing. There is no override flag. `Test-Lib.ps1` covers the refusal logic with injected inputs.

## What the harness does
1. Build the recorder from source: `go build -o <out>\unravis-blackbox.exe ./cmd/unravis-blackbox` (Go version from go.mod; the workflow uses actions/setup-go like .github/workflows/ci.yml, with third-party actions pinned to full commit SHAs exactly as ci.yml does). Check how releases stamp a version (tools/release, ldflags) and do the same if cheap, else skip.
2. Run scenarios in a fixed order, each in a function that returns a result object: `{ id, title, fm, status: pass|fail|skipped, expectation, verdict: ok|unexpected-fail|now-passes|unexpected-skip, observed: <short plain text>, evidence: [file names] }`. A scenario that cannot run (for example SQL Server is absent) is `skipped` with a reason and is NEVER counted as pass; a `pass` expectation with a skip is `unexpected-skip` (fails the job) unless the expectation says `skip-ok`.
3. Evidence under `$env:RUNNER_TEMP\bb-evidence\<scenario-id>\`: the exact command lines, their stdout, stderr and exit code, `sc.exe qc/qfailure/qfailureflag/query` output for both services, `icacls` of the program folder and settings file, the last 50 events of the Application and System logs from this run for sources UnravisBlackbox, UnravisBlackboxSql and Service Control Manager, and the recorder's `status --json` and `sql-status --json`. Never print or store any secret (there are none on a hosted VM, but keep the habit). Upload the folder as a workflow artifact (actions/upload-artifact pinned by SHA) and write a Markdown table of all scenarios to `$env:GITHUB_STEP_SUMMARY`.
4. Exit code 0 only when every verdict is `ok`.

## Scenarios (implement all; group them in scenario files)
Use an existing default install location and the real commands. Wait for conditions with a bounded poll loop (never a fixed sleep alone) and report the wait outcome. The default sampling interval is 15 s; use `status --json` `lastSample` / `samples` to prove recording is alive.
- R01 host install: `unravis-blackbox install ...` (find the right flags in main.go/helptext.go; name `reliability`, a free local port, default folder under the runner temp drive if a flag allows it, else default). Expect: service `UnravisBlackbox` Running within 60 s; `status --json` shows samples growing across two polls; `sc qfailure` shows 3 restart actions; `sc qfailureflag` shows the flag set. Expectation `pass`.
- R02 kill the host process hard (`taskkill /F /PID`). Expect the service back to Running with a new PID within 90 s and samples growing again. Expectation `pass`.
- R03 recording folder deleted while running. Delete the recorder's data folder contents or the folder itself; expect recording to resume (folder re-created) within 120 s and a gap visible in status/ manifest. Expectation `known-gap:FM-040`.
- R04 settings file corrupted (write garbage into blackbox.json as admin), restart the service. Expect the recorder keeps recording from last-known-good OR the failure is visible in `status --json`/`doctor` with the real reason. Expectation `known-gap:FM-032`. Restore the file afterwards.
- R05 service stopped by `sc stop` (clean stop), no marker: observe; expect `status` says stopped and the harness records that nothing restarts it. Then `unravis-blackbox start`. Expectation `pass` for the start; record the stopped state as observed evidence (use a sub-check named R05b `known-gap:FM-013` asserting that something visible tells a human it is stopped without a marker: status text must contain the word "stopped" AND a fix hint containing `start`).
- R06 `sc config UnravisBlackbox start= disabled` then try `start`: expect a plain sentence that names "disabled" and the fix. Expectation `known-gap:FM-014`. Restore start type afterwards.
- R07 `sc delete UnravisBlackbox` while running, then `status`: expect the output names that the service is missing and says to run `install`. Expectation `pass` if it already does, else `known-gap:FM-014`; decide by reading statuscmd.go, then confirm what really happens and set the expectation to what is true NOW (a first run will correct you; say in the README that expectations are corrected after the first CI run).
- R08 CPU saturation: start one busy-loop job per logical core for 60 s at normal priority while recording; expect samples keep arriving (count within 2x the interval tolerance) and no service restart. Expectation `pass`.
- R09 full disk: create a small fixed VHD (diskpart on the runner, 64 MB, NTFS, mounted at a drive letter or folder), configure the recorder folder on it with the smallest allowed budget, fill the volume with a filler file, wait; expect the recorder keeps running and `status` shows a free-space/gap condition rather than silently stopping. Expectation `pass`; if diskpart/VHD is not possible on the runner, mark `skipped` with the reason and `skip-ok`.
- R10 upgrade mid-run: build a second binary (same source, different version stamp or a trivially different file) and run `unravis-blackbox update` (check main.go for its flags: it takes a new program path and a hash) while running. Expect Running on the new binary afterwards and recording continues. Expectation `pass`; if the command needs an unavailable input, document why in `skipped`.
- R11 install-sql as admin on a box with no SQL Server: expect it succeeds or fails with a SPECIFIC sentence naming the real reason and the fix. Record the exact text. Expectation: `known-gap:FM-002` if the text is the generic "The SQL command could not be completed.", else `pass`; decide from what you can establish by reading, correct after the first run.
- R12 install-sql as a STANDARD (non-admin) local user: create the user (`net user bbstd <random password generated in the script> /add`, never print it), run the command via `Start-Process -Credential` (or `runas`/scheduled task if Start-Process cannot), capture output. Expect the sentence says to run elevated/as administrator. Expectation `known-gap:FM-003`. Delete the user afterwards.
- R13 the incident: create a second local administrator `btlsupport1` (random password), grant it an explicit Modify entry on `C:\Program Files\Unravis Blackbox` with `icacls`, then run `install-sql` elevated. Expect: either success with a warning naming the account and risk (the product rule is warn, never block) or a refusal sentence that names the account. Expectation `known-gap:FM-009` (today it refuses with the generic sentence). Remove the entry and user afterwards.
- R14 enable-sql with the SQL service absent: expect sentence that says the SQL service is missing and to run install-sql. Expectation `known-gap:FM-007`.
- R15 enable-sql with the service present but no SQL Server running: after install-sql + enable-sql, observe the service for 3 minutes: record state transitions (Running/Stopped/restarts) and the content of `sql-status --json` and `status --json` SQL line. Expectation `known-gap:FM-008` asserting that enable-sql must NOT print "enabled and running" while the service exits within 30 s of start with a refusal; if SQL Server happens to be present on the runner image (check `Get-Service MSSQL*`; record the result), also record that.
- R16 kill the SQL service process after enable-sql (if it is running); expect it restarts. Expectation `pass` if the process runs, else `skipped`.
- R17 `remove` (host uninstall) with the SQL service installed: expect no `UnravisBlackboxSql` service, no `sql-install.json`, no leftover launch ACEs for NT SERVICE\UnravisBlackboxSql on the program folder files. Expectation `pass`; read service.go Remove to decide, correct after the first run.
- R18 (verification of the check, not of the product) a canary: a scenario named R00 that deliberately reports a `known-gap` that must fail, proving that the harness detects failures. It runs the recorder `status` on a folder that does not exist and expects the fixed "No Blackbox recording" sentence (expectation `pass`), then asserts the harness' own verdict logic with a synthetic result. Keep it small.

Order so that destructive scenarios run last and each scenario cleans up (restores service, users, ACLs) in a `finally`, because later scenarios depend on a working install. If a cleanup fails, abort the remaining scenarios with a clear message instead of cascading failures.

## Constraints
- No new dependencies (no Pester; plain PowerShell). Compatible with PowerShell 7 on windows-2022.
- Plain, specific messages; no jargon beyond the product's own words.
- Pin third-party actions to full commit SHAs, copying the SHAs used in .github/workflows/ci.yml for checkout, setup-go and upload-artifact where present (if upload-artifact is not used there, look in other workflows).
- Workflow triggers: `pull_request` limited to paths `tools/blackbox-reliability/**`, `.github/workflows/blackbox-reliability.yml`, `cmd/unravis-blackbox/**`, `internal/blackbox/**`, `internal/bbsql/**`, `internal/setup/**`; plus `workflow_dispatch`; `timeout-minutes: 40`; `permissions: contents: read`. Branch filter: base develop.
- Do not edit any Go code.

## Verify
- `pwsh -NoProfile -File tools/blackbox-reliability/Test-Lib.ps1` must pass on this PC (it uses no services). Also run `pwsh -NoProfile -Command "[System.Management.Automation.Language.Parser]::ParseFile(...)"` over every script to prove they parse. NEVER run Invoke-Reliability.ps1 or any scenario script on this PC: a live production recorder service named UnravisBlackbox is installed here and must not be touched. The refusal logic is verified only through Test-Lib.ps1 with injected inputs, and the entry script must call the guard before anything else (no function definitions with side effects before it).
- Validate the workflow YAML is well-formed.
- Report: files created, commands run and their results, and every assumption you could not verify (flags you guessed, behaviours you could not confirm).
