# Live read-only check of the AI reader on BG-SRV-UK-01 (OPS-R7 runbook)

STATUS: NOT RUN. Written 2026-12-07. Nothing in this file is run by an agent. Every step that changes something on a server or on the PC
needs nachi's own typed message for that step (see "Who may do what").

Related: [OPS-READER-SPEC](OPS-READER-SPEC.md) (design, section 6a the mark), [OPS-R4B-PLAN](OPS-R4B-PLAN.md) (what shipped, unverified list),
[SALT-UNRAVIS-LIVE-TEST](SALT-UNRAVIS-LIVE-TEST.md) (the older plan for the five existing `unravis.*` functions),
[SALT-AGENT-REQUIREMENT](SALT-AGENT-REQUIREMENT.md) (the Salt module and its ACL), [OPS-READER-FOOTPRINT](OPS-READER-FOOTPRINT.md) (numbers measured on the owner PC).

## 0. What this checks, and what it does not

The AI reader asks the Unravis key keeper for a typed read of one MongoDB audit source that an administrator marked. The reader runs as
SYSTEM (launched by Salt), the keeper holds the saved login, and the answer is data, never instructions. This check answers one question:
**does that chain work on the real server, and does it stay light?** It is read-only against the audit database and the recorder.

Not part of this check: any change to the audit database, the recorder's settings, Salt master configuration, or the SQL sampler.

## 1. Known gap before step 1: the Salt module has no live function yet

`tools/salt/_modules/unravis.py` has six functions. Its `audit` function builds `unravis ops audit --source X --from T --to T [--live]`. That is
the **case** audit (events of the cases of the shared install); it has no `--live` flag, so `unravis.audit live=true` ends in an unknown-flag error.
The live read is the separate verb `unravis ops live` (PR 766). So the check needs a Salt module change first (a new function, called
`unravis.live` below; the name is a proposal): `argv = ("ops", "live")` with the typed parameters `source`, `op`, `from_utc`, `to_utc` and
the optional ones of the verb (`kind`, `outcome`, `controller`, `action`, `metric`, `bucket_seconds`, `limit`, `dim`, `top`, `zone`, `slow_ms`),
every one validated by the module the way `unravis.blackbox` validates its own, `allow_live` still required, the same envelope, audit line and
limits. That module change, and its deploy by the Salt admin, are a separate item (not done; the commands in section 5 do not exist until it is).
Until then the live read can be checked only locally (section 4, step L), which proves the keeper chain but not Salt.

## 2. Who may do what

| Action | Who | Needs |
|---|---|---|
| Read this file, run section 3 and 4 checks that only look | an agent | nothing |
| Deploy the module update, edit `unravis.conf` (`allow_live: true`), ACL for `unravis.live` | Salt admin | nachi's message that the check may start |
| **Mark** the source (`unravis sources ai-readable mark`, a policy WRITE) | nachi, in a terminal opened with Run as administrator, on the server or through his own remote session | nachi's own act. Salt cannot mark: the keeper refuses SYSTEM |
| Run the `unravis.live` reads below through Salt | nachi or the Salt admin; an agent only through `tools/remote` after its allow-list names the function (not yet) | nachi's typed go |
| **Unmark** and set `allow_live: false` at the end | nachi / Salt admin | part of the same go; the end state must be the start state |

## 3. Pre-conditions (all must be true; write the evidence next to each)

1. Installed machine-wide under `C:\Program Files\Unravis` and the build is **signed** (an unsigned build gets no pin: see 2 below). Version: ______.
2. The reader pin exists: `HKLM\SOFTWARE\Unravis` holds `OpsReaderPath`, `OpsReaderSHA256`, `OpsReaderSigners`, written by the installer (item OPS-R4B-I1).
   Check from an administrator PowerShell: `Get-ItemProperty HKLM:\SOFTWARE\Unravis | Select OpsReader*`. The SHA-256 must equal
   `(Get-FileHash 'C:\Program Files\Unravis\bin\unravis.exe').Hash` and the signer must be the release certificate. After every update, check again. ______
3. The key keeper service `UnravisKeeper` is running and the saved MongoDB link for the audit source exists on this server. ______
4. The module update of section 1 is deployed; `sys.list_functions unravis` shows exactly the new list. `unravis.conf` has the real signer thumbprint. ______
5. `unravis.health` returns `ok=true`. ______
6. The Unravis recorder is running (so the footprint check has something to protect). Note its process name and how its CPU is read (section 6). ______

If 1 to 3 fail, `unravis ops live` ends PERMISSION_DENIED (exit 4) or UPSTREAM_UNAVAILABLE (exit 3). That is a missing pin or service, not a Salt fault.

## 4. Local checks first (no Salt; nachi or an administrator on the server)

The first ops read needs PowerShell opened with Run as administrator or SYSTEM (as Salt runs it) to create the audit folder. An audit-open `access-denied` or `missing` response means run elevated (exit 4); `locked` means retry in a few seconds (exit 7); `full` means do not delete audit files: free space elsewhere or find what blocks their clean-up (exit 1); `chain-broken` means do not delete or edit the folder, an administrator reviews it first (exit 1). `unavailable` and `other` need administrator investigation (exit 1). Do not widen the folder DACL.

| # | Command (PowerShell on the server) | Expected | Result |
|---|---|---|---|
| L1 | `unravis sources ai-readable list` | the saved link id and label, `marked: no` | |
| L2 | as administrator: `unravis sources ai-readable mark --source ID --database DB --collection COLL --ops analyze,stats,coverage,requests,slowest,activity,breakdown,rollup` | exit 0, marked | |
| L3 | as a normal user (not elevated): the same mark command | refused, exit 4, nothing changed | |
| L4 | as a normal user: `unravis ops live --source ID --op stats --from T0 --to T1 -o json` | refused, exit 4: audit-open `access-denied` if the audit folder cannot be accessed, otherwise "That source is not available to the AI reader." (the keeper answers only SYSTEM) | |
| L5 | as SYSTEM (for example `PsExec -s` or a scheduled task run as SYSTEM, once): `unravis ops live --source ID --op stats --from T0 --to T1 -o json` | exit 0, `meta.untrustedText: true`, the answer is `data.answer` | |

Use `T0` and `T1` UTC with a Z, at most 24 hours apart. L5 is the first time the SYSTEM identity check, the process and token open, the
signed-file check and the read-only login check meet a real system; each failure has its own fixed word in the keeper log
(`C:\ProgramData\Unravis\keeper\audit.log`, the line with `ops.read` and the `reqId` that the CLI audit line also holds). Read it after every step.

## 5. Reads through Salt (needs the `unravis.live` function of section 1)

Use exact minion id `BG-SRV-UK-01`, `salt -t 300`, UTC times with Z. Examples use a window of 15 minutes ending now; fill the time.

| # | Command | Expected | Result |
|---|---|---|---|
| S1 | `salt -t 300 BG-SRV-UK-01 unravis.health` | `ok=true`, `log_writable=true` | |
| S2 | `salt -t 300 BG-SRV-UK-01 unravis.live source=ID op=stats from_utc=T0 to_utc=T1` | `ok=true`, `untrusted=true`, `data` holds the answer | |
| S3 | one call per op: `op=analyze`, `requests`, `slowest`, `activity`, `breakdown dim=statusCode`, `coverage`, `rollup` (same window) | each `ok=true`; `requests` rows carry only controller, action, kind, outcome, status, times, durations and sizes (no id, URL, user or address) | |
| S4 | the largest window: `from_utc` 24 h before `to_utc`, `op=analyze`, then `op=requests limit=100` | `ok=true`, or `partial=true` with a cap named; never a timeout error from the module | |
| S5 | `op=breakdown` with a `dim` not in statusCode, pollingType, hourOfDay, requestSizeBucket | `ok=false`, `bad_value`, no keeper call (check the keeper log shows none) | |
| S6 | a source id that is not marked (use another saved link) | `ok=false`, the one fixed refusal sentence, no hint whether the link exists | |
| S7 | an op the mark does not allow (re-mark with `--ops stats` only, then ask `analyze`) | the same fixed refusal | |
| S8 | `window` over 24 h, a zone-less time, an offset time | `window_too_large` / `bad_window` | |
| S9 | `allow_live: false` in the config, then S2 | `live_disabled` | |
| S10 | stop the `UnravisKeeper` service (Salt admin / nachi), then S2, then start it | an upstream-unavailable error with fixed words, no keeper text; the service restarts cleanly | |

Stopping a service is a change: do S10 only with nachi's own message for that step, in a quiet period.

After S2 to S8 compare the keeper log with the Salt audit line (`C:\ProgramData\UnravisSaltModule\audit.log`): every read has a `start` line
before it and an end line; the `reqId` appears in both; no secret, URI or password appears in either.

## 6. Footprint: 5 concurrent runs at the largest window

Goal: the reader and the keeper do not slow the recorder, and they stay inside their own limits (two reader slots, the keeper's one running
and one waiting ops.read, 12 reads a minute per SID, answer at most 2 MiB, 60 s).

1. Before: record, for 5 minutes, the recorder process CPU % and working set, the keeper process CPU % and working set, and the audit database
   server's own load if the owner has a way to read it without a change. Use only read commands that already exist (the recorder's own samples,
   `tools/remote` read actions, Task Manager through nachi's session). Do not add commands to any allow-list for this check.
2. During: start 5 `unravis.live` calls at the same moment with the largest window (S4's `op=analyze` and `op=requests limit=100`), from one
   Salt master call each in the background. Expected: one runs, one waits, the rest return `busy` (exit 7, INCOMPLETE) at once; none waits past 15 s.
3. After: record the same values for 5 minutes. They should return to the before level.

| Measure | Before | During | After |
|---|---|---|---|
| Recorder CPU % (process) | | | |
| Recorder working set MB | | | |
| Keeper CPU % / working set MB | | | |
| Reader (`unravis.exe`) peak CPU time, wall time, working set (from the Salt envelope `duration_ms`, `limits_applied`) | | | |
| Calls: ok / busy / other | | | |
| Recorder still healthy after (`unravis.coverage`, gaps in its own samples) | | | |

A gap in the recorder's samples during step 2 is a failure of the footprint rule: stop, report, and do not repeat at that window.

## 7. What to record

For every row of sections 4 to 6: the exact command, the time (UTC), the exit code or `ok`, `error.code`, `duration_ms`, `truncated`/`partial`,
and a pass/fail. Also: the `reqId` of one read and the matching keeper log line, the Unravis version and the signer, the keeper log lines for
L3, L4, S6 and S7 (to see that refusals are logged and the reason is only in the log), whether any keeper error text reached a caller (it must not),
and anything that surprised you. Put the results in `docs/ops/OPS-READER-LIVE-CHECK-RESULT.md` (new) and tick OPS-R4B-V1 in `docs/BACKLOG.md`
only for what passed on the real server. Items not run stay open.

## 8. End state

Unmark the source (`unravis sources ai-readable unmark --source ID`, nachi, administrator), set `allow_live: false` again unless nachi decides
otherwise, confirm `unravis sources ai-readable list` shows `marked: no`, and confirm the recorder is healthy. The start state and the end state must be the same.

## 9. Unverified until this runs

The SYSTEM identity check from a Salt-launched process; the keeper's service account opening a SYSTEM process and token; opening the running
image; the signed-file success path; the read-only login check against the real MongoDB (`connectionStatus` privileges); a real MongoDB source
through the keeper; the Salt path; the footprint of any of it on a busy server.
