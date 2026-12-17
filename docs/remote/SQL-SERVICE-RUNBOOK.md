# Blackbox SQL sampler service on BG-SRV-UK-01 (remote runbook)

How to install, grant, enable, check, roll back and tune the Blackbox SQL sampler service (`UnravisBlackboxSql`) on one host
through the Salt tool in `tools/remote/`. Every step is a request plus an approval, like the `update.*` steps in `UPDATE.md`.

## Change to rule C14 (read this first)

- **The old rule (C14):** the Blackbox only prints the SQL grant; nothing in the tool ever runs it. The owner ran it in SSMS.
- **The change:** the Salt tool can now run that one fixed, minimal, read-only grant (and its revoke) on the host itself.
- **Why:** the owner cannot be on the server. Authorisation, given in the thread on 2026-11-28: "I can't be on the server so you
  have to manage on your own. I am giving you the authorization to do that."
- **Default off.** `blackbox.grantsql` and `blackbox.revokesql` are refused unless `SQL_GRANT_ALLOWED=true` is in the tool's
  settings file (`~/.unravis-remote/.env`, outside the repo) **and** `REMOTE_MODE=write`. Both are checked again at approve.
  Set the flag only with the owner's go and set it back to `false` when the grant is done.
- **Narrow by construction.** No free text anywhere. The SQL text is a constant in `tools/remote/RemoteSalt.Lib.ps1` and a test
  compares it with `grantScript` / `revokeScript` in `cmd/unravis-blackbox/grant.go`. It grants only `CREATE LOGIN` for the service
  account, `VIEW SERVER PERFORMANCE STATE` (2022 and newer) or `VIEW SERVER STATE` (2019 and older), and `VIEW ANY DATABASE`
  (the C8 ceiling). The test fails if sysadmin, db_owner, CONTROL, ALTER or a password appears.
- **Windows sign-in only.** The recipe connects to `(local)` with `Integrated Security=SSPI` as the Salt minion's own account.
  No password, key or login is stored or sent. The audit log never holds a secret.

## The login the grant creates

`NT SERVICE\UnravisBlackboxSql` (the service's own virtual account; `internal/blackbox/sqlservice.go:26-27`).

## Step order

Run each step as `WriteRequest`, then `WriteApprove -Hash <12 hex> -ApprovalNote '<the owner's go>'`. All target `BG-SRV-UK-01`
only; any other target is refused.

```powershell
$tool = '.\tools\remote\Invoke-RemoteSalt.ps1'
```

1. **Recorder updated.** Do the `update.fetch` and `update.blackbox` steps in `UPDATE.md` first. The recorder must have the
   `install-sql`, `enable-sql` and `sql-status` commands. Check with `BlackboxStatus`.
2. **Install the SQL service (stopped).** Creates `UnravisBlackboxSql` and leaves it stopped.
   ```powershell
   & $tool -Action WriteRequest -Target BG-SRV-UK-01 -Fn blackbox.installsql
   & $tool -Action WriteApprove -Hash '<hash>' -ApprovalNote '<approval reference>'
   ```
   Command run on the minion: `& "<Program Files>\Unravis Blackbox\unravis-blackbox.exe" install-sql --json`
3. **Grant (needs `SQL_GRANT_ALLOWED=true`).** Do this before enabling. Starting the service before the grant latches a denial
   (W8-03) and it stays off until enabled again.
   ```powershell
   & $tool -Action WriteRequest -Target BG-SRV-UK-01 -Fn blackbox.grantsql
   & $tool -Action WriteApprove -Hash '<hash>' -ApprovalNote '<approval reference>'
   ```
   The recipe reads `SERVERPROPERTY('ProductMajorVersion')` first (read-only) and picks the form: 16 or higher is the 2022 form,
   anything lower the 2019-and-older form. It skips `CREATE LOGIN` if the login already exists, so it is safe to repeat. It then
   reads `sys.server_permissions` and `sys.server_role_members` back. It prints `GRANT-OK as=<account> major=<n> rights=<list>`
   only when the login holds EXACTLY `CONNECT SQL`, `VIEW ANY DATABASE` and `VIEW SERVER [PERFORMANCE] STATE`, all with state `G`
   (no grant option, no deny), and belongs to no server role. It checks only the login's own direct server rights: it does not look at database users, database roles or ownership left over from an earlier login of the same name, nor at rights that reach the account through a Windows group. On a first grant (login absent) that does not matter; if `sql-status` ever says the login already existed, check those by hand. Anything else prints `GRANT-FAILED` with the unexpected rights and
   exits 1; nothing is rolled back automatically, so the owner decides (`blackbox.revokesql` removes the login).
   The request stores the recipe's SHA-256 and the approval hash covers it. At approve the recipe is rebuilt and the approval is
   refused if the text changed since the request (make a new request and read it again).
   No SQL write uses `--retcode-passthrough` (this master refuses it). Success is read from the output text only: `GRANT-OK` for
   grant, `REVOKE-OK` for revoke, the recorder's `--json` line (`ok:true`, service `UnravisBlackboxSql`, `started` false for
   install and true for enable) for install and enable. Any `-FAILED` text, a recorder `ok:false`, or output that is not
   recognised counts as a failure (the tool exits non-zero).
4. **Enable.** Clears the off latch and starts the SQL service.
   ```powershell
   & $tool -Action WriteRequest -Target BG-SRV-UK-01 -Fn blackbox.enablesql
   & $tool -Action WriteApprove -Hash '<hash>' -ApprovalNote '<approval reference>'
   ```
   Command run: `... unravis-blackbox.exe enable-sql --json`
5. **Check.** A read, works in readonly mode:
   ```powershell
   & $tool -Action BlackboxSqlStatus -Target BG-SRV-UK-01
   ```
   Command run: `... unravis-blackbox.exe sql-status --json`. `--json` is a global flag of the recorder (`cmd/unravis-blackbox/main.go:370`), so all three commands accept it.

If `GRANT-FAILED` shows an access error, the Salt minion's account is not allowed to create a login. The tool does not try
another way. Ask the owner (see UNVERIFIED below).

## Pick the extras profile

Use `-Fn blackbox.sqlprofileset` (BL-808) with either of these arguments.

- `-Name profile -FnArgs standard|everything|deep` sets the extras profile. The default is `standard`.
- `-Name queryText -FnArgs on|off` controls query text capture. Only `deep` allows `on`.

A running SQL service restarts automatically. If the service did not restart, run `blackbox.enablesql` to apply the
saved setting. A config rollback also restores the SQL profile snapshot.

## Read the samples back

- `BlackboxSqlStatus` shows the service state, the last sample and any denial.
- The samples are files under `<recordings folder>\sql\` with a `status.json` (`internal/blackbox/sqlservice.go`, `SQLDataDir`).
  Read them with `LogList` and `LogTail` on that folder. The recordings folder on BG-SRV-UK-01 is assumed to be
  `D:\UnravisBlackbox` (the example in `remote.env.example`); confirm it with `BlackboxShow` first.
- UNVERIFIED: whether a `bundle` zip contains the SQL samples. Nothing in the code read for this runbook shows it, so do not
  rely on `LogPull` for them.

## SQL crash reports (BL-630)

If the SQL service process itself dies (a Go panic or a fatal runtime error), the next start of the service writes one short
summary of what it found, and nothing more. The summary is a single line of the **local** `sql-status` answer:

```
Previous SQL crashes: 2; newest UTC: 2026-12-01T12:00:00Z.
```

- **What the number means.** It is how many crashes of the SQL service have been reported so far, counted once each, and
  the time is the newest of them, in UTC. Each start that finds crash files not yet reported adds the genuinely new ones
  (a crash later than the newest time already reported) to the count; the service does not keep an event list, and an
  immediate restart that finds nothing new reports nothing and keeps the old line. The count is capped at 10 (the number
  of crash files kept), so `10` means "10 or more". If a start finds more than 10 crash files not yet reported (a prune
  failed, or a crash loop outran it), it counts the newest 10 and marks every one of them reported. The summary can only move forward: a start that died after the
  durable write but before it had marked every file leaves leftovers behind, and the next start marks them without
  counting them a second time. Only after the clock steps back can a leftover be counted once more, or a new crash dated
  before the newest reported time be marked without being counted.
- **Where it is stored.** `<recordings folder>\sql\crash`, next to the samples and the status file. Raw dumps are written
  there by the crashed process and are turned into a scrubbed copy at the next start. The summary itself is one field
  (`crashReport`) of `<recordings folder>\sql\status.json`, the locked local status, and of nothing else. It is NOT in the
  sidecar `<recordings folder>\sql-status.json` (review round 3, see "Compatibility" below).
- **Who can read it.** The crash folder and every file in it are locked to `NT AUTHORITY\SYSTEM`, `BUILTIN\Administrators`
  and `NT SERVICE\UnravisBlackboxSql` and nobody else; reading that folder needs an elevated prompt. The raw dumps stay
  there and are never printed, copied into a bundle or sent anywhere. The report carries a count and a UTC time only -
  never a path, a panic message, SQL text or driver text. Because the summary lives only in the locked `sql\status.json`,
  its audience matches the folder lock: `sql-status` shows the line from an elevated prompt; an unelevated reader sees no
  crash line at all (it still sees the sign-in facts and state from the sidecar).
- **Compatibility.** Older builds read both status files with a strict JSON reader that refuses the whole file when it
  meets a key it does not know.
  - The sidecar `sql-status.json` (version 1) therefore never carries `crashReport`: its key set is exactly the one older
    readers know, so an older `sql-status`, `status` or ops coverage read keeps working after a crash.
  - `sql\status.json` does carry it, because the local status is where the report is contracted to live. A CLI or recorder
    built before this change (the same holds for `slowReads`/`lastSlowAt`, which develop's runner already writes) reads the
    whole local SQL status as off once the key is there, so whenever it reads that file (no fresh sidecar; nothing
    refreshes the sidecar while the recorder runs today, so after 30 minutes that is the usual case) it reports the SQL
    service as **unknown** after a crash (or a slow read) until it is updated. Nothing is lost: the SQL samples keep being written, and an updated CLI shows the right
    state and the crash line.
  - From this change on, the readers of `sql\status.json` ignore a key they do not know (it is never copied out, and the
    record keeps its own fields), so a key a later runner adds no longer turns this build's answer to unknown.
- **What is kept, and what the reserve does NOT bound.** At most the newest 10 finished crash files are kept. The reserve
  `min(50 MiB, one quarter of the SQL share)` bounds the FINISHED files at rest, and `sqlDiskBounds` takes exactly that
  reserve out of the SQL sample share (`sample cap = share - reserve`). It does not bound a raw dump in flight:
  `debug.SetCrashOutput` cannot byte-cap the live `.pending` file the crashing process is writing, and
  `crashlog.MaxReadBytes` (4 MiB) caps only what the next start READS when it turns that dump into a scrubbed copy.
  Pruning also always keeps the newest finished file, even when that one file alone is over the byte cap. So a crash
  with a very large dump can briefly exceed the reserve; the bound holds again after the next start.
- **When it cannot be made private.** If the crash folder cannot be proved private (a reparse point, a hard link, an
  untrusted owner, an unexpected child, or a missing right on a folder above it) capture is switched off and the service
  logs the fixed sentence `sql: Crash capture could not be made private.` - a different sentence from any other capture
  trouble (`sql: Could not complete crash capture preparation.`). Nothing in a refused folder is then read, counted or
  renamed (a junction in its place could lead elsewhere, and its files are not vouched for), so the previous summary is
  kept exactly as it was until the folder is fixed. A capture that fails after the folder WAS proved private still
  reports the dumps an earlier start captured and scrubbed; only new dumps stop being written. SQL sampling is never
  affected.
  Setup follows the same rule: when `install-sql` or `enable-sql` finds an existing `sql\crash` folder it cannot prove
  private (an unexpected child such as `desktop.ini`, an owner it does not trust, a folder it cannot open), it no longer
  fails the whole SQL setup with "unsafe SQL crash storage". It finishes the SQL setup, leaves that folder as it is (not
  adopted, not locked), and returns the setup warning `sql-crash-folder-left`; crash capture stays off until the folder
  is fixed (remove the stray file, or the folder, from an elevated prompt) and the service restarts. A reparse point
  (junction) in the crash folder's place still refuses the setup.
- **What it is not.** It is not on the recorder's web status (`/status`), not in the recording manifest, and not in the
  app: it is a local diagnostic for whoever runs the host. A failure to capture or to report never stops SQL sampling;
  the service only logs a fixed sentence and starts again.

## Revoke and rollback

1. Stop the SQL service: `WriteRequest -Fn service.stop -Name UnravisBlackboxSql`, then approve. The revoke refuses to run
   while the service is not Stopped.
2. `WriteRequest -Fn blackbox.revokesql` and approve (needs `SQL_GRANT_ALLOWED=true`). Output ends `REVOKE-OK ... login-was-present=<True|False>`.
3. Set `SQL_GRANT_ALLOWED=false` again.

The fixed text, 2022 and newer:

```sql
REVOKE VIEW ANY DATABASE FROM [NT SERVICE\UnravisBlackboxSql];
REVOKE VIEW SERVER PERFORMANCE STATE FROM [NT SERVICE\UnravisBlackboxSql];
DROP LOGIN [NT SERVICE\UnravisBlackboxSql];
```

2019 and older: the same, with `VIEW SERVER STATE` in place of `VIEW SERVER PERFORMANCE STATE`.

To bring it back: `blackbox.grantsql`, then `blackbox.enablesql`. The service itself stays installed. Removing it
(`remove-sql`) is not a verb in this tool.

## What is audited

Everything goes to `~/.unravis-remote/audit.log` (JSON lines, redacted, 256 KB cap):

- the `WriteRequest` with the verb, the 12-hex hash and the command text;
- every refusal (readonly mode, flag off, extra argument, wrong target, expired, hash mismatch, a used request);
- at approve, a `starting` line and a `ran` line carrying the approval note, `(request <hash>)`, the exit code and the byte count.
  For grant and revoke the command is the verb plus the recipe's SHA-256 prefix, because the real command is a base64 loader
  cut at 400 characters. The `ran` note also records `outcome=ok|failed|unrecognised` and, for grant and revoke, the
  `GRANT-OK` / `REVOKE-OK` line (account, major version, rights found).

No password or key is involved, so none can be logged.

## Not confirmed from code (UNVERIFIED)

- The Salt minion on BG-SRV-UK-01 probably runs as LocalSystem. That account is often not a SQL sysadmin, so SQL may refuse the
  grant. The failure is reported as `GRANT-FAILED as=<account>: <message>`.
- The SQL Server version, and which instance or port it answers on (the sampler reaches `(local)` on the default port unless `probe.port` or `probe.instance` is set: see the BL-811 section below).
- The exact text the recorder prints through Salt for install and enable on this master (success is read from its `--json` line; if the shape differs the tool fails closed and reports `unrecognised`).
- Nothing here has been run against a real minion or SQL Server; only the tests in `tools/remote/Test-RemoteSalt.ps1`.

## BL-811: a SQL Server on a non-default port with a self-signed certificate (BG-SRV-UK-01, port 1655)

Spec: `docs/blackbox/bl811/SPEC.md`. Neither verb below grants anything, so neither needs `SQL_GRANT_ALLOWED`. Both are write mode
(request, then approve), `BG-SRV-UK-01` only. Nothing here has been run live yet.

1. `blackbox.sqlstatus` and read `sql.reason` in the answer (`connect`, `tls`, `login`, `timeout`, `query` or `other`). It is the
   last failed connect only; it is not shown on the recorder's web status.
2. `blackbox.sqlprobeset port 1655` (or `blackbox.sqlprobeset instance <name>`; `clear` removes either). A running SQL service is
   stopped and started again so the change applies and the auto-off latch re-arms; a stopped one is left alone.
3. `blackbox.sqlfetchcert` reads the server's public certificate from the local port (no login, nothing sent after the handshake) and
   saves it as `<dataDir>\sql\server.der`. Its answer shows the SHA-256, subject and expiry. Compare the SHA-256 with the
   certificate on the SQL Server itself before the next step: the fetch has to skip verification (there is nothing to verify against yet).
4. `blackbox.sqlprobeset certificate fetched` pins that file; the service verifies the server against it from then on
   (`certificate off` removes the pin). The SQL service is restarted again.
5. `blackbox.sqlstatus` should now show the service healthy. Undo with `blackbox.rollback` or `blackbox.sqlprobeset certificate off`.

The Salt tool keeps its own wait for the master (the existing transport limit); the fetch itself has no overall time limit, only a
dial guard and an idle guard (see "Load not duration" in the spec). Not confirmed from code: that the minion's account can write to the
locked `sql` folder, the real SQL Server TLS handshake, and the Salt output shape of the two new verbs (a different shape reports `unrecognised`).
