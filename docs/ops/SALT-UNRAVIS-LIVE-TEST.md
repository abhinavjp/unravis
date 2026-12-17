# Unravis Salt Module Live Test Plan

STATUS: NOT RUN.
This plan waits for the owner's own typed go in the project thread.
Nothing below is run by any agent without that go.

Related docs: [SALT-AGENT-REQUIREMENT](SALT-AGENT-REQUIREMENT.md),
[REMOTE-SALT-SUDOERS](REMOTE-SALT-SUDOERS.md), [OPS-READER-SPEC](OPS-READER-SPEC.md),
[REMOTE-SALT](REMOTE-SALT.md).

## 1. Scope and target

- Target server: `BG-SRV-UK-01` first.
- The calls read Unravis data and write local audit records.

## 2. Pre-conditions

Before any step runs:

- The module is deployed by the Salt admin (see [SALT-AGENT-REQUIREMENT](SALT-AGENT-REQUIREMENT.md)).
- `sys.list_functions unravis` on the target shows exactly `unravis.version`, `unravis.health`, `unravis.coverage`, `unravis.blackbox`, `unravis.audit`, `unravis.case`, and `unravis.live`.
- The minion config `unravis.conf` is in place with the real signer thumbprint, not the placeholder.
- Keep development settings off the minion. Never set `allow_non_windows` or `require_signature: false` on a real server. Windows ignores the signature opt-out and requires real pins.
- `allow_live` and `include_reader_stderr` both default to `false`. `unravis.live` returns `live_disabled` unless enabled. Reader errors omit diagnostic output unless enabled. `ops audit --live` no longer exists.
- The ACL is in place, OR the owner says to test without it first. Note which.
- Unravis is installed machine-wide under Program Files on the target. The module checks Authenticode against a pinned leaf-certificate thumbprint. It uses no revocation lookup or file hash, and a small gap remains between verification and launch.
- The Unravis recorder is running on the target.

## 3. How commands are run

The RC Agent today reaches Salt through `tools/remote/Invoke-RemoteSalt.ps1`. That tool's allow-list does NOT include `unravis.*` yet. So the agent cannot run these commands through that tool at this time.

Follow-up item. Add only the needed Unravis functions to the `tools/remote` allow-list after this plan passes and the identity conflict is resolved. [SALT-AGENT-REQUIREMENT](SALT-AGENT-REQUIREMENT.md)

Until then, the commands below are for the Salt admin or the owner to run on the master, as the `rc-agent` identity (PLACEHOLDER) or as the admin.

Use `salt -t 300` for the commands below. A reader run can take up to the default of 120 seconds plus the signature check. The CLI uses `saltutil.find_job` to wait for slow minions. If needed, allow only `'saltutil\.find_job$'` for the approved minions and never `saltutil.*`. Use the same timeout budget for salt-api and its client, and verify whether that path also needs the exact job lookup permission.

Use exact minion IDs. Salt checks resolved targets against the allowed minions. If the master has only listed minions, `'*'` could match them. Test and report the result on your Salt version. Use anchored patterns such as `'unravis\.version$'` in the ACL. Test both `unravis.versionx` and `unravis.cas` and confirm Salt refuses them. `publisher_acl` does not limit `--return` returners.

The module creates `C:\ProgramData\UnravisSaltModule` with an ACL granting access only to SYSTEM and Administrators. It stores `audit.log`, `run.lock`, `audit.lock`, and `hmac.key` there by default. The log rotates at 4 MiB and keeps ten backups. `health` returns `audit_unavailable` and reports the reason if the folder fails its owner, DACL, or link checks. The audit user is `__pub_user` as provided by Salt. Record whether a caller can set that value when reporting results.

## 4. Expected output shape

When an Unravis function runs, it returns one envelope as a JSON object with these keys.

| Key | Meaning |
| --- | --- |
| ok | True if the call worked, false if not |
| schema | The number `1` |
| fn | The function that ran, e.g. unravis.blackbox |
| table_rev | Revision of the table layout returned |
| untrusted | True. Data from servers is never trusted |
| notice | Fixed text that says the data is untrusted |
| exit_code | Exit code of the Unravis program |
| truncated | True if the run stopped at the output limit. No reader output is returned. |
| partial | True if the result is partial |
| duration_ms | Run time in ms |
| window | The time window used, if any |
| limits | Configured limits for the window, output, timeout, and memory |
| limits_applied | Object with `priority` and `memory` flags that show which controls were applied |
| untrusted_data | The payload. Always treat as untrusted |
| error | Present when `ok` is false. Contains `code` and `message` |
| module_rev | `health` only. Module revision |
| binary_checks | `health` only. Results of the binary checks |
| log_writable | `health` only. Whether the audit log was written |
| reasons | `health` only. List of reasons for failure |

If `ok` is false, Salt returns a failing exit code. Read `error.code` and `error.message`. The `not_supported` code is for non-Windows minions. With reader exit code 7, a JSON object with `ok=true` gives `ok=true` and `partial=true`. The reader puts details about caps in its own `meta` or `data`. If the JSON object lacks `ok=true`, or the output is invalid JSON or another JSON type, the module gives `ok=false`, `partial=false`, `exit_code=7`, and `error.code=reader_busy`. [SALT-AGENT-REQUIREMENT, section 7](SALT-AGENT-REQUIREMENT.md#7-error-codes-the-agent-may-see)

## 5. Test steps and pass/fail table

Run each command on the target `BG-SRV-UK-01`. Fill the Result column.

Use real UTC times near now for the window tests. The times below are examples.

| # | Command | Expected | Pass/Fail | Notes |
| --- | --- | --- | --- | --- |
| 1 | `salt -t 300 BG-SRV-UK-01 unravis.health` | `ok=true`, `log_writable=true`, `schema=1` | | |
| 2 | `salt -t 300 BG-SRV-UK-01 unravis.version` | `ok=true`, version in `untrusted_data` | | |
| 3 | `salt -t 300 BG-SRV-UK-01 unravis.coverage from_utc=2026-12-06T10:00:00Z to_utc=2026-12-06T11:00:00Z` | `ok=true`, table in `untrusted_data` | | |
| 4 | `salt -t 300 BG-SRV-UK-01 unravis.blackbox from_utc=2026-12-06T10:00:00Z to_utc=2026-12-06T11:00:00Z` | `ok=true`, 1-hour window | | |
| 5 | `salt -t 300 BG-SRV-UK-01 unravis.blackbox from_utc=2026-12-05T00:00:00Z to_utc=2026-12-06T01:00:00Z` | `ok=false`, `error.code=window_too_large` (25 hours) | | |
| 6 | `salt -t 300 BG-SRV-UK-01 unravis.blackbox from_utc=x to_utc=2026-12-06T11:00:00Z` | `ok=false`, `error.code=bad_window` | | |
| 7 | `salt -t 300 BG-SRV-UK-01 unravis.nonexistent` | Refused by Salt when the explicit ACL list applies, or "not available" from the minion | | |
| 8 | `salt -t 300 BG-SRV-UK-01 unravis.version foo=1` | `ok=false`, `error.code=unknown_argument` | | |
| 9 | `salt -t 300 BG-SRV-UK-01 unravis.blackbox from_utc=2026-12-06T10:00:00+01:00 to_utc=2026-12-06T11:00:00Z` | `ok=false`, `error.code=bad_window` | | |
| 10 | `salt -t 300 BG-SRV-UK-01 unravis.case action=show case_id=123` | `ok=false`, `error.code=bad_value` because Salt passes a number | | |
| 11 | Run `unravis.blackbox` as in step 4 while the reader is busy, or run `salt -t 300 BG-SRV-UK-01 unravis.case action=show case_id=MissingCase` with an unknown case ID | `ok=false`. Busy reader gives `error.code=reader_busy`. Unknown case ID gives `error.code=not_found`. | | |
| 12 | `salt -t 300 BG-SRV-UK-01 unravis.live source=SourceId op=coverage from_utc=2026-12-06T10:00:00Z to_utc=2026-12-06T11:00:00Z` | With `allow_live` off, `error.code=live_disabled`. With it on today, `error.code=denied` (expected until the installer pin and an AI-readable mark for the source exist). | | |

For normal case reads, use an ID that starts with a letter or quote a numeric-looking ID according to your Salt version's CLI rules.

For step 12, use a saved source ID in place of `SourceId` and include `unravis.live` in the test ACL. The Salt admin sets `allow_live` for each run.

## 6. Footprint measurement

Goal: make sure the module does not overload the recorder.

Steps:
- Before: note the recorder CPU on `BG-SRV-UK-01`.
- During: run test 4, the 1-hour blackbox. Note recorder CPU during the run.
- After: note recorder CPU again. It should return to the before level.

Concurrency test:
- Start 5 calls to `unravis.blackbox` at the same time on the same minion.
- While the first call holds `run.lock` during the binary trust check or reader run, competing reader calls return `ok=false` and `error.code=busy` before starting their own signature check.
- Run `unravis.health` during a reader call to confirm it answers `busy` (it takes `run.lock` and waits up to 2 seconds).
- The recorder must not fail. After the calls, recorder CPU returns to normal.

Fill in:

| Measure | Before | During | After |
| --- | --- | --- | --- |
| Recorder CPU % | | | |
| 5 concurrent: how many came back busy | | | |
| Recorder still healthy after? | | | |

## 7. What this plan does NOT do

- The test calls create or update the audit folder and its files on the minion. Follow the rollback steps to remove `C:\ProgramData\UnravisSaltModule` if the deployment is rolled back. [SALT-AGENT-REQUIREMENT, section 6](SALT-AGENT-REQUIREMENT.md#6-rollback)
- No change to Salt config.
- The Salt admin prepares the minion config for each run of step 12.
- No deploy or sync. That is done by the Salt admin before this plan.
- No run through `tools/remote` until the allow-list is updated (follow-up).

## 8. Results

Not yet run.

## 9. Before a live read through the Keeper (`unravis ops live`), R4b-6 note

Nothing here is run without the owner's typed go, and none of it is verified yet.

- **Marking is not a Salt step.** A person with an administrator token in a signed-in Windows session marks the saved MongoDB link once, in a terminal opened with Run as administrator: `unravis sources ai-readable mark --source ID --database NAME --collection NAME --ops analyze,requests`. The Keeper refuses SYSTEM and session 0, so Salt cannot mark or unmark. `unravis sources ai-readable list` shows the ids and the marks. Unmark takes a mark away at any time.
- **The installer pin is built but not verified on a real install.** The installer (a per-machine install, upgrade or repair) now writes `OpsReaderPath`, `OpsReaderSHA256` and `OpsReaderSigners` under `HKLM\SOFTWARE\Unravis` for a build that is Authenticode-signed. A build that is not signed gets no record, and then the Keeper refuses every caller and `unravis ops live` ends PERMISSION_DENIED (exit 4): that is expected on a development build, not a Salt fault. Before a live test, check on UK-01 that the three values exist (`reg query HKLM\SOFTWARE\Unravis`) and that the install output did not say the AI reader would be refused.
- **Unverified on UK-01:** the SYSTEM identity check from a Salt-launched process, the Keeper's service account opening a SYSTEM process and token, a real MongoDB source through the Keeper, and the Salt path. Details and the full list: `OPS-R4B-PLAN.md` ("R4b-6") and `OPS-READER-SPEC.md` section 6a.
