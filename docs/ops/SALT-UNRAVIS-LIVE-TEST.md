# Unravis Salt Module Live Test Plan

STATUS: NOT RUN.
This plan waits for the owner's own typed go in the project thread.
Nothing below is run by any agent without that go.

Related docs: [SALT-AGENT-REQUIREMENT](SALT-AGENT-REQUIREMENT.md),
[REMOTE-SALT-SUDOERS](REMOTE-SALT-SUDOERS.md), [OPS-READER-SPEC](OPS-READER-SPEC.md),
[REMOTE-SALT](REMOTE-SALT.md).

## 1. Scope and target

- Target server: `BG-SRV-UK-01` first.
- Read-only only. There is no write step in this plan.
- The module has no write function, so a write is not possible through it anyway.

## 2. Pre-conditions

Before any step runs:

- The module is deployed by the Salt admin (see [SALT-AGENT-REQUIREMENT](SALT-AGENT-REQUIREMENT.md)).
- `sys.list_functions unravis` on the target shows exactly the six functions.
- The minion config `unravis.conf` is in place with the real signer thumbprint, not the placeholder.
- The ACL is in place, OR the owner says to test without it first. Note which.
- Unravis is installed machine-wide under Program Files on the target.
- The Unravis recorder is running on the target.

## 3. How commands are run

The RC Agent today reaches Salt through `tools/remote/Invoke-RemoteSalt.ps1`. That tool's allow-list does NOT include `unravis.*` yet. So the agent cannot run these commands through that tool at this time.

Follow-up item: add `unravis.*` (and only the needed functions) to the `tools/remote` allow-list after this plan passes and after the identity conflict in [SALT-AGENT-REQUIREMENT](SALT-AGENT-REQUIREMENT.md) is resolved.

Until then, the commands below are for the Salt admin or the owner to run on the master, as the `rc-agent` identity (PLACEHOLDER) or as the admin.

All commands are read-only. They only read what Unravis knows. They do not change the server.

## 4. Expected output shape

When an Unravis function runs, it returns one envelope as a JSON object with these keys.

| Key | Meaning |
| --- | --- |
| ok | True if the call worked, false if not |
| schema | Envelope schema name |
| fn | The function that ran, e.g. unravis.blackbox |
| table_rev | Revision of the table layout returned |
| untrusted | True. Data from servers is never trusted |
| notice | Fixed text that says the data is untrusted |
| exit_code | Exit code of the Unravis program |
| truncated | True if output was cut |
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

If `ok` is false, read `error.code` and `error.message`. The codes are listed in section 7 of [SALT-AGENT-REQUIREMENT](SALT-AGENT-REQUIREMENT.md). Reader exit code 7 with valid JSON returns `ok=true` and `partial=true`.

## 5. Test steps and pass/fail table

Run each command on the target `BG-SRV-UK-01`. Fill the Result column.

Use real UTC times near now for the window tests. The times below are examples.

| # | Command | Expected | Pass/Fail | Notes |
| --- | --- | --- | --- | --- |
| 1 | `salt BG-SRV-UK-01 unravis.health` | `ok=true`, `log_writable=true` | | |
| 2 | `salt BG-SRV-UK-01 unravis.version` | ok=true, version in untrusted_data | | |
| 3 | `salt BG-SRV-UK-01 unravis.coverage` | ok=true, table in untrusted_data | | |
| 4 | `salt BG-SRV-UK-01 unravis.blackbox from_utc=2026-12-06T10:00:00Z to_utc=2026-12-06T11:00:00Z` | ok=true, 1 hour window | | |
| 5 | `salt BG-SRV-UK-01 unravis.blackbox from_utc=2026-12-05T00:00:00Z to_utc=2026-12-06T01:00:00Z` | `ok=false`, `error.code=window_too_large` (25 hours) | | |
| 6 | `salt BG-SRV-UK-01 unravis.blackbox from_utc=x to_utc=2026-12-06T11:00:00Z` | `ok=false`, `error.code=bad_window` | | |
| 7 | `salt BG-SRV-UK-01 unravis.nonexistent` | Refused by Salt when the explicit ACL list applies, or "not available" from the minion | | |
| 8 | `salt BG-SRV-UK-01 unravis.version foo=1` | `ok=false`, `error.code=unknown_argument` | | |
| 9 | `salt BG-SRV-UK-01 unravis.blackbox from_utc=2026-12-06T10:00:00+01:00 to_utc=2026-12-06T11:00:00Z` | `ok=false`, `error.code=bad_window` | | |

## 6. Footprint measurement

Goal: make sure the module does not overload the recorder.

Steps:
- Before: note the recorder CPU on `BG-SRV-UK-01`.
- During: run test 4, the 1-hour blackbox. Note recorder CPU during the run.
- After: note recorder CPU again. It should return to the before level.

Concurrency test:
- Start 5 calls to `unravis.blackbox` at the same time on the same minion.
- The module refuses extra calls while a reader is running, with `ok=false` and `error.code=busy`.
- The recorder must not fail. After the calls, recorder CPU returns to normal.

Fill in:

| Measure | Before | During | After |
| --- | --- | --- | --- |
| Recorder CPU % | | | |
| 5 concurrent: how many came back busy | | | |
| Recorder still healthy after? | | | |

## 7. What this plan does NOT do

- No write to any server.
- No change to Salt config.
- No change to the minion config.
- No deploy or sync. That is done by the Salt admin before this plan.
- No run through `tools/remote` until the allow-list is updated (follow-up).

## 8. Results

Not yet run.
