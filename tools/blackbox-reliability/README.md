# Blackbox Clean-VM Reliability Harness

This harness runs the real `unravis-blackbox.exe` on a disposable `windows-2022` GitHub-hosted runner, deliberately breaks services, folders, settings, permissions, and disk/CPU, and records evidence for every scenario.

## Safety rule

`Invoke-Reliability.ps1` installs and deletes Windows services, creates/deletes local test users, and modifies ACLs on `C:\Program Files\Unravis Blackbox`. It **must never** run on a developer PC or any real server.

At startup (before doing anything else), `Test-CleanHostedVM` refuses with exit code `3` unless **all** of these hold:

1. `GITHUB_ACTIONS == 'true'`
2. `RUNNER_ENVIRONMENT == 'github-hosted'`
3. No service named `UnravisBlackbox` or `UnravisBlackboxSql` exists
4. `C:\Program Files\Unravis Blackbox` does not exist
5. The process is elevated (Administrator)

There is no override flag.

## Expectations and failure modes

Each scenario carries an expectation in `expectations.json`:

- `pass`: expected to pass today; failure is `unexpected-fail`, skip is `unexpected-skip`.
- `known-gap:<FM-id>`: expected to fail today (linked to `docs/blackbox/failure-modes.json`); passing produces `now-passes` ("now passes, flip the expectation") so fixes are tracked explicitly.
- `skip-ok`: may either `pass` or `skipped` (e.g., when a runner lacks SQL Server or VHD support).

Expectations are corrected after the first CI run to match observed truth on `windows-2022`.

## How to add a scenario

1. Add a function `Invoke-ScenarioRXX` in the appropriate file under `tools/blackbox-reliability/scenarios/` returning `New-ScenarioResult`.
2. Wrap any destructive setup in `try { ... } finally { ... }`, throwing `"[CleanupFailed] ..."` if cleanup fails so remaining scenarios abort cleanly.
3. Call `Save-ScenarioEvidence` to capture `sc.exe`, `icacls`, Event Log, and `status --json` / `sql-status --json` outputs.
4. Add the scenario ID and expectation to `expectations.json` and insert the function name into `$scenarioOrder` in `Invoke-Reliability.ps1` (before destructive uninstall scenarios).
5. Run `pwsh -NoProfile -File tools/blackbox-reliability/Test-Lib.ps1` locally to verify helper logic without touching services.
