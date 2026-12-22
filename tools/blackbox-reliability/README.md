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

## What the runs proved so far

From the `blackbox-reliability-evidence` artifact of workflow runs `48809882413` and `48814566482` on `windows-2022`:

- **R01 (install):** service running, recovery actions `5/15/60 s`, non-crash failure flag `TRUE`.
- **R02 (hard kill):** restarted in `6 s`.
- **R08 (CPU saturation 60 s):** recorder PID unchanged and `lastSample` kept advancing.
- **R10 (update mid-run):** hash matched and recording continued.
- **R17 (remove):** host service, SQL service, install record, and ACE all gone.
- **Installer uninstall (BL-1105):** not run here, because the hosted run has no installer binary (it needs the full embedded-payload build). The revoke the installer calls is the same Windows code `unravis-blackbox remove` uses, which R17 proves on a real VM (`noLeftoverAce`); the setup wiring is proven by `internal/setup` tests with fakes and a compile-time assertion.

Gaps confirmed on the VM:

- **R03 (folder deleted while running):** before PR 932 the manifest stayed missing and status said no recording (`FM-040`, observed in run 48824798082: folder recreated, samples did not resume within 121 s). PR 932 repairs the folder, manifest and open file while recording; the expectation is now `pass`, so a regression fails the harness.
- **R04 (corrupt settings):** fixed by PR 935: the service starts from its last-known-good copy and leaves a `settings-fallback` note (`FM-032`). The scenario passes only when the service keeps recording AND the note is in the recording.
- **R04b (corrupt settings at minute zero):** the copy from 90 s of healthy running is deleted first; the recorder must still start from the settings copy kept for Scan this PC and leave the same `settings-fallback` note (`FM-032`).
- **R05b (stopped without marker):** fixed in the PR for BL-1111: `status` now prints a `Next:` line (and `--json` has a `next` field) when the service is stopped (R07 does the same when it is not installed), so the expectation is now `pass` (`FM-013`).
- **R07 / R07b (`sc delete` while running):** R07 checks that after the process ends `status` names `not-installed` and says to install; R07b checks that while the delete-marked service is still running, `status` flags `removing the recorder`, `doctor --json` reports `host-service` reason `marked-for-delete`, and `sc.exe qc UnravisBlackbox` reports `1072` (`FM-014`).
- **R14 (`enable-sql` with no SQL service):** corrected in the PR for BL-1111: the answer already named `setup-sql` and the check was too strict, so the expectation is now `pass` (`FM-007`).
- **R12 (standard user running `install-sql`):** fixed by PR 941 (rc.90): the answer now says to run in an administrator PowerShell (`FM-003`). Observed on the hosted run of PR 950 (run 48897464803): `saysElevated=True`.
- **R13 (named admin with write access to program folder):** fixed by rc.90 warn-not-block (PR 941): `install-sql` now warns about the wide rights, names the account and still installs; nothing is refused and no permission is changed (`FM-009`). The scenario passes only when the command succeeds and its answer names the account.

## Consent-run fixes (R20-R27, BL-1109)

`scenarios/05-consent-fixes.ps1` runs the doctor's one-press fixes (start-recorder, repair-service, update-recorder, apply-settings, enable-sql, repair-sql-service) against the real services on the hosted VM, through `probe-fixrun`. The probe builds the real app server in-process and posts to `/api/blackbox/this-pc/doctor/fix`, so fresh-read preconditions, the 30 s cooldown, the pinned-build guard, the real elevation call (argument list, answer file, wait) and the audit line all run as shipped.

Only the Windows permission prompt is scripted. The proof seam is `internal/blackbox/elevate_proof_windows.go`, behind the `blackboxproof` build tag, so it is not in any shipped binary and the probe refuses to run outside a GitHub-hosted runner.

Covered: approve (R20-R23, R26, R27), declined prompt with state byte-for-byte unchanged and the cooldown refusal (R24), pinned-build guard refusing a changed program with zero prompts (R25). Repair is step 1 of two and answers `partial` until the service is started.

Not proved by this: the real UAC dialog, a person clicking in an interactive session, a production SQL Server (R26 and R27 only check what the runner can show), reboot behaviour.

## Release check

`tools/release/check-blackbox-reliability.mjs` (BL-1102) enforces this harness before promotion (`Promote-Develop.ps1`) and release (`Release.ps1`). It requires a successful `workflow_dispatch` run of `blackbox-reliability.yml` triggered by the repository owner within the last 7 days on the exact git tree (`git rev-parse <sha>^{tree}`), with one unexpired `blackbox-reliability-evidence` artifact (<= 5 MB) whose `results.json` matches `expectations.json` read from `<sha>` and has `verdict === 'ok'` on every row. Pull request runs do not qualify because they run on a synthetic merge commit. If no usable run exists, it waits on an in-flight run for the same SHA or dispatches the workflow on a temporary branch at exactly that commit (`blackbox-check/<sha>`, deleted when the check ends, also after a failed dispatch or a timeout), so a later merge into develop cannot change what is tested; `--no-dispatch` (used by `-DryRun` and `-CheckOnly`) reports `would dispatch` and exits `1`. Any API, parse, timeout, or dispatch error fails closed with exit `2`.
