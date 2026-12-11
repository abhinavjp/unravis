# Server rollout: state note (BG-SRV-UK-01)

Written 2026-12-09 by the server-rollout owner (thread "Run live checks, coverage verdict, retention"). It replaces the loose state kept in
three threads: "Install SQL recorder on BG-SRV-UK-01", "Build Salt unravis module and team requirement", "Build one-shot read-only ops reader".
The steps are in [UK01-ROLLOUT-RUNBOOK](UK01-ROLLOUT-RUNBOOK.md). Rule for both files: a remote write needs nachi's OWN typed message for that
step; a relayed card tap or another thread's note does not count.

## One line

Everything the rollout needs is built and merged to develop. Nothing has been run on BG-SRV-UK-01 since 2 Dec. Four things block the real check:
Salt access for `rcagent`, the server update to the latest rc, nachi's typed go for each write, and the Salt admin's deploy of the `unravis.*` module.

## What is built and merged (develop at 004bcbb9; latest rc tag rc.85)

| Item | What | Proof so far |
|---|---|---|
| SQL recorder install, grant, enable, revoke via Salt | `blackbox.installsql`, `grantsql`, `enablesql`, `revokesql`, `sqlprofileset` in `tools/remote`; fixed read-only grant; `docs/remote/SQL-SERVICE-RUNBOOK.md` | Tool tests only. On 2 Dec the audit log showed the SQL recorder reading files on UK-01, so it may already be installed and granted. Not confirmed. |
| Manual route without Salt | `docs/remote/MANUAL-UK01-RUNBOOK.md` (written for rc.75: version names there are old) | Steps only |
| Coverage verdict and retention window (PR 713, BL-992) | `unravis blackbox coverage` shows the `sql` rights verdict (`too-many-rights` among others) and `retention` (`earliest`, `limitedBy`) | Passed on this PC's recorder. The `too-many-rights` verdict is covered by tests, not seen live. See `docs/blackbox/LIVE-CHECK-2026-12-06.md` |
| 30-day retention on Live hosts only (PR 723, BL-994) | `unravis-blackbox config set keep.days 30`, `keep.maxGB 3`, Salt `blackbox.keep`; `docs/blackbox/RETENTION-LIVE.md` | Local test rig only. Cost: this PC 20.5 MB/day (30 days about 614 MB); UK-01 about 45 MB/day from its 2 Dec status (30 days about 1.35 GB). Not applied anywhere. |
| IIS request log recorder (BL-798, BL-800), SQL deadlock times and plan hash (BL-810, BL-822) | merged (PRs 720, 718) | Not run on UK-01 |
| Salt module `unravis.*` (BL-991) | `tools/salt/_modules/unravis.py`: version, health, coverage, blackbox, audit, case, live (PRs 717, 728, 771). Read-only, no shell, one allow-list, signed-binary pin, local audit log. `unravis.live` is off by default (`allow_live`). Requirement for the Salt team: `docs/ops/SALT-AGENT-REQUIREMENT.md` | 232 unit tests with a fake reader. CI does not run them. Not deployed. Never run on a Salt master or minion. |
| One-shot read-only ops reader (BL-990) | `unravis ops version, blackbox, coverage, case, audit, live` (PRs 725 to 790). Installer writes the reader pin under `HKLM\SOFTWARE\Unravis`. Audit-log lock bug fixed (PR 790, BL-1000) | Local elevated SYSTEM spike passed on 2026-12-07. Installer pin, service-account refusal and every live read are NOT verified on a real signed install. |

## Update 2026-12-10: UK-01 is on rc.88 and the ops reader runs there

nachi ran this by hand on BG-SRV-UK-01 in a normal (non-SYSTEM) PowerShell, user `btlsupport1` (screenshot in the project thread, 2026-12-10 19:42 UTC):

- `unravis --version` printed `Unravis v0.1.0-rc.88 (commit d385543, built 2026-12-10)`. So the server was updated since rc.77 (2 Dec); the update blocker below is closed.
- `unravis ops version` printed `opsSchema 1`, version 0.1.0-rc.88, commit d3855432f1a33fb0b41e2e442664c6d725131b12, window 24 hours (7 days for a summary), rows 5000, groups 4,
  bytes read 268435456, bytes out 2097152, wall seconds 60, max readers 2, verbs `audit, blackbox, case, coverage, diag, live, logs, version`, untrusted text marked.

What this proves: the installed `unravis` and its one-shot reader start on UK-01 and report their limits. What it does not prove: the reader pin in `HKLM\SOFTWARE\Unravis`, the SYSTEM identity path, any real read, the Salt module, or SQL, retention and BL-804.
The reader now also has `logs` and `diag` verbs (BL-1022).

Next read-only checks on UK-01 (flags as in `docs/ops/OPS-READER-SPEC.md`; `unravis ops <verb> --help` is the final word; where they differ, the source wins) (nachi in the same terminal, or through the Salt `unravis.*` module once the Salt admin deploys it; each only reads; send the output back):

1. In an **elevated** PowerShell (the reader's audit folder `C:\ProgramData\Unravis\ops-audit` is SYSTEM and Administrators only; a normal shell got `INTERNAL: The audit log could not be opened` on 2026-12-10 with no reason; since PR 902 (BL-1077, merged 2026-12-10, in the next rc) the error names the reason (`access-denied`, `missing`, `locked`, `full`, `chain-broken`, `unavailable`, `other`) and the fix, e.g. `PERMISSION_DENIED` "run in a PowerShell opened with Run as administrator"; rc.88 on UK-01 still prints the old message).
   Every data verb needs `--from` and `--to` (UTC with `Z`, at most 24 hours, ending before now), also `ops coverage`. `--summary` and `--events` cannot be combined.
   `unravis ops coverage --from <UTC>Z --to <UTC>Z --json`: per data type first and last record, gaps, `retainedFrom`, staleness.
2. `unravis ops blackbox --from <UTC>Z --to <UTC>Z --summary --json`, then the same with `--events` instead of `--summary`: real samples and events. Look for `events:1000:timeout` (BL-804).
3. `unravis ops diag status --json`. If it still fails when elevated, run `Get-Acl C:\ProgramData\Unravis\ops-audit | fl`.
4. `Get-ItemProperty HKLM:\SOFTWARE\Unravis | select OpsReader*` and compare `OpsReaderSHA256` with `(Get-FileHash 'C:\Program Files\Unravis\bin\unravis.exe').Hash` (the reader pin, OPS-R4B-I1).
5. `unravis-blackbox sql-status --json` (SQL state and rights verdict) and `unravis-blackbox config show --json` (`keepDays`, `maxGB`).

## What blocks the real check (in order)

1. **Salt access.** Since about 2 Dec the master refuses `cmd.run` and `file.stats` for `rcagent` on BG-SRV-UK-01 (AuthorizationError). `test.ping` and
   `service.status` work. Fix is the Salt admin's: allow `cmd.run` and `file.*` for `rcagent` on BG-SRV-UK-01 (tier 2 in `REMOTE-SALT-SUDOERS.md`), or
   restore the passwordless `sudo -n` rule. nachi's earlier answer: not granted yet. The UK VPN must be up to reach 192.168.1.40.
   Until this is fixed every Salt step falls back to the manual route (runbook, route B).
2. **Server version.** Closed 2026-12-10: UK-01 runs rc.88 (see the update above). Update again only when a newer rc is needed.
3. **nachi's typed go** for each write (grant, enable, keep.days, mark source, `allow_live`). Write flags on his PC (`REMOTE_MODE`, `SQL_GRANT_ALLOWED`) are off and stay off until then.
4. **Salt admin deploys the module.** Unravis does not run `saltutil.sync_modules`. The admin reviews the file, pins its SHA-256, adds the ACL and `unravis.conf`
   with the real signer thumbprint.

## What stays unverified until the live run

- `too-many-rights` verdict on a real SQL service; the SQL recorder collecting real samples on UK-01; its footprint.
- BL-804 `events:1000:timeout` on UK-01. The fix (no elapsed-time cut, ack after append) ships in every tag since rc.76. On this PC's recorder no `events:1000` appears. UK-01's own `diagnostics.log` was never read through Salt. Unproven.
- Retention 30 days applied to a real host.
- Salt-launched reader: SYSTEM identity check, key keeper opening the process, signed-file success path, read-only MongoDB login check, footprint at the largest window.
- Skipped live checks from `LIVE-CHECK-2026-12-06.md` that write or need Salt: BL-892 round trip, BL-962 real save, BL-952 browse and plan, BL-979, the BL-963 stale flag after a 5 minute recorder stop.

## Known findings that are open

- Closed in code, not yet seen live: coverage marked `events` stale after a quiet 10 minutes while the host was recording. PR 905 (BL-1076, merged 2026-12-10, in the next rc) judges `events` and `sql` staleness by the host heartbeat; `host_metrics` and `processes` keep the 5 minute rule. A dead events or SQL collector no longer shows as `stale` (read `recorded`/`last`, and the `sql` verdict). Re-run `unravis blackbox coverage --host <name>` on a rc that has it to tick BL-1076.
- UK-01's `ops` error (BL-1077): to see which reason it was on rc.88, run the next read in an elevated PowerShell; the reason words arrive with the next rc.
- A remote recorder cannot report why SQL stopped (rule C11 keeps `/status` at four SQL fields), so coverage `sql` shows `not-reported` or `not-recording` for it. Read the rights verdict on the server with `unravis-blackbox sql-status --json`.
- BL-1000 flaky tests under load remain tracked in the backlog.

## Backlog ids to tick, and only after the real pass

New 2026-12-11 (built, tests green, not live): BL-1076 (coverage heartbeat rule, re-run coverage on a real recorder), BL-1077 (audit-open reasons, needs an elevated `unravis ops diag status --json` on a server running a rc that has PR 902).

BL-992 (all live checks), BL-994 (retention applied and read back), BL-804 (events timeout), BL-991 (Salt module live test), OPS-R4B-V1 and OPS-R4B-I1 (reader on a real install),
BL-850 and BL-851 (Servers copy, owned by the remote server connect thread, not this file).

## Hand-off

The three threads above have nothing more to build for this rollout. The runbook is the one place for the steps; this note is the one place for the state.
Update this file when a step passes or fails (date, what was read, what was changed), not the threads.

## Finding 2026-12-10 (nachi's first run of the reader on UK-01, rc.88, normal shell)

- `ops coverage` without a window: refused (INVALID_ARGUMENT, start time missing). The code needs a window on coverage; `OPS-READER-SPEC.md` still says it takes none. Spec to fix.
- `ops blackbox ... --summary --events`: refused (cannot be combined). Spec line 22 shows both; spec to fix.
- `ops diag status`: INTERNAL "audit log could not be opened". Probably a non-elevated shell against the admin-only audit folder; unconfirmed. If it also fails elevated, the folder or its access list is missing (installer, OPS-R4B-I1).
