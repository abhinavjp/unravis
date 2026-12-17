# Remote Salt access (read-only by default)

A small PowerShell tool in `tools/remote/` that lets Claude (or you) run a short list of read-only Salt commands on the
Salt master over SSH and pull logs back for debugging. It uses the built-in Windows OpenSSH client (`ssh.exe`), so nothing
else is installed. It works in Windows PowerShell 5.1 and PowerShell 7.

## Setup (once)

1. `powershell -File tools\remote\Initialize-RemoteEnv.ps1` creates `%USERPROFILE%\.unravis-remote\.env` from
   `tools/remote/remote.env.example`, makes it readable by your Windows user only, and opens it in Notepad.
2. Type the values yourself. The file lives outside the repo and outside any synced folder (the tool refuses a `.env`
   inside a git repo or OneDrive/Dropbox). Never paste the password anywhere else.
3. Prefer a key (`SSH_KEY_PATH`, OpenSSH format). A PuTTY `.ppk` key must be exported first: PuTTYgen, Conversions,
   Export OpenSSH key. Set either `SSH_KEY_PATH` or `SSH_PASSWORD`, not both.
4. Trust the server once (no silent trust-on-first-use):
   - `Invoke-RemoteSalt.ps1 -Action ShowHostKey` prints the server's key fingerprints. It probes with `ssh` itself, because the Windows `ssh-keyscan` (9.5) cannot negotiate with newer servers (OpenSSH 10).
   - Compare with what you know is right (for example from the server console), put it in `SSH_HOST_KEY_FINGERPRINT`,
     then `Invoke-RemoteSalt.ps1 -Action TrustHost`. It saves the key only if it matches the pinned fingerprint.
5. `-Action Check` tests the connection. `-Action Keys` lists minions. Put the minion id(s) in `SALT_MINION_TARGETS`.

## `.env` fields

| Field | Meaning |
|---|---|
| `SALT_MASTER_HOST` | Master hostname or IP. |
| `SSH_PORT` | Default 22. |
| `SSH_USER` | SSH login. |
| `SSH_PASSWORD` / `SSH_KEY_PATH` | One of the two. The password is passed to ssh only through a child-process environment variable (askpass helper), never on a command line. |
| `SSH_HOST_KEY_FINGERPRINT` | `SHA256:...` of the master's key. Required to trust a host. |
| `SALT_MINION_TARGETS` | Comma list of exact minion ids Salt commands may target. No globs. Empty means no minion commands. |
| `SALT_USE_SUDO` | Default true: runs `sudo -n salt ...`. If sudo needs a password the tool stops and says so; it never feeds the password to sudo. |
| `REMOTE_LOG_PATHS` | Comma list of folders log reads may touch. Empty means no file reads. Keep these folders writable only by administrators and service accounts (see the link rule under Safety rules). A colon is allowed only as a drive letter followed by a separator (`C:\logs`, `C:/logs`); an entry with a colon anywhere else, or a drive-relative one (`C:logs`), is now refused when the tool reads its settings — every action except `Audit`, which only reads the local audit log. Rename the folder or correct the entry. |
| `REMOTE_MODE` | `readonly` (default) or `write`. |
| `SQL_GRANT_ALLOWED` | Default `false`. `blackbox.grantsql` and `blackbox.revokesql` are refused unless this is `true` (and `REMOTE_MODE=write`). See the C14 change below. |

## Running things

```powershell
$t = 'tools\remote\Invoke-RemoteSalt.ps1'
& $t -Action Check
& $t -Action Salt -Target web01 -Fn test.ping
& $t -Action Salt -Target web01 -Fn grains.item -FnArgs kernel   # one grain per call when started with -File
& $t -Action SaltRun -Fn manage.up
& $t -Action Run -Target web01 -Cmd 'tail -n 50 /var/log/unravis/app.log'   # no quotes or spaces inside paths
& $t -Action LogList -Target web01 -Path 'C:\ProgramData\Unravis' -Os windows
& $t -Action LogTail -Target web01 -Path 'C:\ProgramData\Unravis\app.log' -Lines 200 -Os windows
& $t -Action LogGrep -Target web01 -Path '...' -Pattern 'ERROR'
& $t -Action EventLog -Target web01 -LogName Application -Lines 50
& $t -Action Audit        # what was run, newest last
```

Add `-DryRun` to any action to see exactly what would be sent without connecting. Output longer than `-MaxPrint` is
saved under `~/.unravis-remote/pulled/` (newest 20 kept) and the path is printed.

## Blackbox: read its settings, change them, pull a bundle

Needs `unravis-blackbox.exe` (with `config` and `bundle`, B5 and B8) installed on the minion in `%ProgramFiles%\Unravis Blackbox`.

```powershell
& $t -Action BlackboxShow -Target web01        # collectors, on/off, intervals, counters (runs: unravis-blackbox config show --json)
& $t -Action BlackboxHistory -Target web01     # last changes, from the recorder's own audit chain
& $t -Action BlackboxStatus -Target web01
& $t -Action BlackboxSqlStatus -Target BG-SRV-UK-01   # read: unravis-blackbox sql-status --json (UK-01 only)

# A change: same gate as a service restart. Needs REMOTE_MODE=write.
& $t -Action WriteRequest -Target web01 -Fn blackbox.collector -Name redis.info -FnArgs on,every=60
& $t -Action WriteRequest -Target web01 -Fn blackbox.counter.add -Name '\Memory\Available MBytes'
& $t -Action WriteRequest -Target web01 -Fn blackbox.keep -Name days -FnArgs 30      # keep.days 1-365 (30 on a Live host, see docs/blackbox/RETENTION-LIVE.md)
& $t -Action WriteRequest -Target web01 -Fn blackbox.keep -Name maxGB -FnArgs 3       # keep.maxGB 0.1-10000 (digits and one point only)
& $t -Action WriteRequest -Target web01 -Fn blackbox.rollback -Name last
& $t -Action WriteApprove -Hash <12 hex> -ApprovalNote '<the owner's go>'

# SQL sampler service, BG-SRV-UK-01 only, same request/approve gate (steps: docs/remote/SQL-SERVICE-RUNBOOK.md)
& $t -Action WriteRequest -Target BG-SRV-UK-01 -Fn blackbox.installsql   # install-sql --json (service stays stopped)
& $t -Action WriteRequest -Target BG-SRV-UK-01 -Fn blackbox.grantsql     # fixed read-only grant, needs SQL_GRANT_ALLOWED=true
& $t -Action WriteRequest -Target BG-SRV-UK-01 -Fn blackbox.enablesql    # enable-sql --json (starts the service)
& $t -Action WriteRequest -Target BG-SRV-UK-01 -Fn blackbox.revokesql    # fixed revoke, service must be stopped, needs the flag
& $t -Action WriteRequest -Target BG-SRV-UK-01 -Fn blackbox.sqlfetchcert
& $t -Action WriteRequest -Target BG-SRV-UK-01 -Fn blackbox.sqlprobeset -Name port -FnArgs 1655
& $t -Action WriteRequest -Target BG-SRV-UK-01 -Fn blackbox.sqlprofileset -Name profile -FnArgs deep
& $t -Action WriteRequest -Target BG-SRV-UK-01 -Fn blackbox.sqlprofileset -Name queryText -FnArgs on

# One bundle zip, then its manifest (has the zip's SHA-256 as the recorder wrote it)
& $t -Action LogPull -Target web01 -Path 'C:\ProgramData\Unravis Blackbox\snapshots\case-1.zip'
```

- Only these verbs exist: collector on/off/every, counter add/remove, keep days/maxGB (`blackbox.keep`, nothing but the names `days` and `maxGB`), rollback of the last change, and the SQL verbs below.
  Ids and counter paths use a strict character set (stricter than the recorder's own
  check: no `& ^ " $ *`, one `%` at most), every value is single-quoted, and the command starts with a variable because Salt
  reads a leading `&` as YAML.
- The recorder checks the change, restarts, waits up to 60 s for a healthy recorder and **rolls back by itself** if it is not.
  A change therefore takes 1 to 2 minutes; the approve call waits up to 200 s. If it times out, run `BlackboxShow` and
  `BlackboxHistory` before asking again.
- `LogPull` reads one `.zip` or `.manifest.json` that sits in a `snapshots` folder directly inside a folder named in
  `REMOTE_LOG_PATHS`, as base64 pieces (default 192 KB, `-ChunkKB 16..1024`, at most `-MaxMB` 512). The minion refuses a link
  (junction or symbolic link) in the file or any parent folder. A copy whose SHA-256 differs from the one the minion computes is
  deleted. For a `.zip` it then pulls the `.manifest.json` beside it and compares `ZipSHA256` in code. Saved under
  `~/.unravis-remote/bundles/` (newest 10 kept). The audit log gets one line at the start and one at the end, not one per piece.
  Not verified: Salt output limits, speed, a 100 MB bundle (start with 5 MB).
- **SQL sampler verbs** (`blackbox.installsql`, `blackbox.grantsql`, `blackbox.enablesql`, `blackbox.revokesql`): no name, no
  arguments, `BG-SRV-UK-01` only, fixed text. `installsql` and `enablesql` run the recorder's `install-sql --json` and
  `enable-sql --json`. `grantsql` and `revokesql` run one fixed read-only SQL recipe with Windows sign-in as the minion's account
  (no password anywhere). The grant covers only `NT SERVICE\UnravisBlackboxSql`: `CREATE LOGIN` for it, then `VIEW SERVER [PERFORMANCE] STATE` and
  `VIEW ANY DATABASE` (version picked inside the recipe). A test keeps the text equal to `cmd/unravis-blackbox/grant.go`.
- `blackbox.sqlfetchcert` saves the local SQL Server certificate to `server.der` and takes no name or arguments.
  `blackbox.sqlprobeset` accepts one value for `port` (1–65535 or `clear`), `instance` (a local instance name or `clear`),
  or `certificate` (`fetched` or `off`). Both are limited to `BG-SRV-UK-01` and use the request and approval gate.
- `blackbox.sqlprofileset` uses the same target and approval gate. Give `-Name profile` with one of `standard`, `everything`,
  or `deep`, or `-Name queryText` with `on` or `off`. Query text requires `deep`, and switching to a lower profile clears it.
  These settings are recorded in config history and can be rolled back. A running SQL service restarts to load changes.
  A stopped SQL service loads them at its next start. The write outcome reports whether the SQL service restarted.
- A change fails loudly: Salt runs with `--retcode-passthrough` and the command ends with the recorder's exit code, so a refused
  change or a rollback exits non-zero. The hint then says to check `BlackboxShow` and `BlackboxHistory`.
- This master refuses `--retcode-passthrough` for the SQL verbs. Success comes from the
  output text (`GRANT-OK` for grant, `REVOKE-OK` for revoke, and the recorder's `--json` line for the other SQL verbs) and
  anything unrecognised fails. `grantsql` prints `GRANT-OK` only if the login holds exactly `CONNECT SQL`, `VIEW ANY DATABASE` and
  `VIEW SERVER [PERFORMANCE] STATE` (state `G`) and no server role (direct server rights only; database-level mappings are not checked). The request stores the recipe SHA-256, the hash covers it, and
  approve refuses if the rebuilt recipe differs. The audit `ran` line records `outcome=` and the rights found.

## Safety rules

- **Read-only by default.** Allowed: `test.ping`, `test.version`, `grains.*`, `status.*`, `service.status`,
  `service.get_all`, `file.file_exists`, `file.stats`, `file.read` (inside `REMOTE_LOG_PATHS`), a short `salt-run`
  list (`manage.*`, `jobs.*`), and `cmd.run` limited to `tail head cat type Get-Content ls dir Get-ChildItem` on
  allowed paths. `-Cmd` has a strict character set (no quotes at all, `\` only inside drive-letter paths) and each
  command has its own allowed flags (`tail`/`head`: `-n`/`-c` plus a number; `Get-Content`: `-Tail`, `-TotalCount`,
  `-Raw`). Follow modes (`-f`, `-Wait`) are refused. Prefer the recipes (`LogTail`, `LogGrep`, `LogList`, `EventLog`).
- Everything else is refused and logged: `state.apply`, other `cmd.*`, installs, file writes/deletes, reboots,
  globs and compound targets.
- **Log paths are checked as text, not as links.** The tool matches the words you type against `REMOTE_LOG_PATHS`; it cannot see
  what the minion's disk holds. A junction or symlink inside an allowed folder (made by anyone who can write there) would let a
  read land outside the list, so **the log roots and everything under them must not be writable by ordinary users** — administrators
  and the service accounts only. Alternate data streams are refused as well: a colon is accepted only as the drive letter of a Windows
  path that has a separator after it (`C:\ProgramData\Unravis\a.log` is fine, `a.log:metadata` and `C:logs` are not), on Windows and
  Linux paths alike.
- Every word is single-quoted for the master's shell, and arguments Salt would parse as YAML (`": "`, `" #"`) are rejected.
- **Write mode** is tiny: `service.start|stop|restart` of one non-protected service, the Blackbox and update verbs above, and the
  four SQL verbs, only when `REMOTE_MODE=write`.
  `-Action WriteRequest` prints the exact command and a hash and runs nothing. `-Action WriteApprove -Hash <h>
  -ApprovalNote '<quote of the owner's go in the thread>'` runs it. A pending request is valid 60 minutes, is used once,
  and is checked against its hash. **This gate relies on the operator following the process; it is not a technical lock**
  (anyone who can run the script on this PC with write mode on can approve). Keep `REMOTE_MODE=readonly` unless a change is
  actually needed. Remote logins, `sshd`, `salt-minion` and other access-critical services are protected. Nothing here
  applies Salt states.
- **C14 change (owner-authorised 2026-11-28):** rule C14 said the tool never runs the SQL grant. The owner cannot be on the server
  and authorised the tool to run the one minimal read-only grant. It is off by default: `grantsql` and `revokesql` refuse unless
  `SQL_GRANT_ALLOWED=true` is set in `~/.unravis-remote/.env`. Set it only with the owner's go and clear it afterwards. Details and
  rollback: `docs/remote/SQL-SERVICE-RUNBOOK.md`.
- **Audit:** every attempt, run or refused, is a JSON line in `~/.unravis-remote/audit.log` (256 KB cap, one rotation),
  with the password and password/token-looking text redacted. SQL writes also record the request hash (`request <hash>`) and, for grant
  and revoke, the recipe's SHA-256 prefix. Output is redacted the same way before it is printed or saved.
- The `.env` and `~/.unravis-remote` are private to your Windows user (checked by SID on every run).

## Verified live (2026-11-26, one master with 27 Windows minions)

Password login through askpass (password-only auth), pinned host key, `sudo -n salt`, `salt-key -L`, `test.ping`,
`grains.item`, `service.*`, `salt-run manage.up`, and the `LogList`, `LogTail`, `LogGrep` and `EventLog` recipes on a
Windows minion. Not yet exercised on a real server: write mode, the Blackbox verbs (including the SQL verbs and `BlackboxSqlStatus`), `LogPull`, and any Linux minion recipes. If sudo on the master
asks for a password, the tool stops and says so; fix it with a sudoers rule for the SSH user, not by sharing the password.
