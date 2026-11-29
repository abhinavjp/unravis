# BL-811 spec: the SQL service reaches a non-default port, says why it fails, pins the certificate

## Problem

On BG-SRV-UK-01 (SQL Server 2022, TCP port 1655, self-signed instance certificate) the `UnravisBlackboxSql` service shows
"backing-off" with no reason. Two gaps in the code cause or hide it:

1. The server is the fixed text `(local)`. There is no port and no instance setting, so a server that listens on 1655 is not reached.
2. No verb sets or fetches the certificate trust anchor (`probe.serverCertificate`). The default self-signed certificate fails closed
   (correct, kept), and nothing writes the anchor.

## Behaviour

### (a) Failure reason

- Each failed connect records one code from a closed set: `connect` (refused, unreachable), `tls` (certificate not trusted, handshake),
  `login` (Windows login denied), `timeout`, `query`, `other`. The classifier (`internal/bbsql/errors.go`, `ReasonOf`) reads the driver
  error and returns the code only. It never returns driver text, a host, a user or a password.
- The code is one new field `reason` in `<dataDir>\sql\status.json`. An old file without the field still reads; a value outside the set
  is dropped on read.
- `unravis-blackbox sql-status` prints one extra line, "Last failed connect: <code>. <one fixed sentence>", only while the state is
  not healthy and a valid code exists. `sql-status --json` carries `sql.reason`.
- The reason is read for `sql-status` only. It is not served on `/status` (rule C11 keeps four public fields; `SQLStatus.Reason` is
  `json:"-"`).
- `timeout` is reported only when a real connect guard (5 s dial) expired, never because a read was merely slow.

### (b) Port and instance

- `probe.port` (1..65535) and `probe.instance` (a named instance: letter or underscore, then letters, digits, underscore, at most 16
  characters; not `default`, not `mssqlserver`) are new fields of `blackbox.Probe`. They are mutually exclusive and validated in
  `internal/blackbox/config.go` (`validateReach`).
- The host stays local only (rule C12). There is no host field. An instance name is sent as `(local)\<instance>`.
- Both are honoured whatever `probe.enabled` says (that flag is the retired Release 1 switch). A test proves it
  (`TestSQLConnConfigHonoursReachWhateverEnabledSays`).
- `config set probe.port <n>|clear`, `config set probe.instance <name>|clear` and `config set probe.serverCertificate fetched|off` go
  through the existing config-set machinery: lock, snapshot, validation, hash-chained audit and rollback. The certificate setting
  accepts only the file `sql-fetch-cert` wrote (`<dataDir>\sql\server.der`); a path cannot be given.

### (c) `sql-fetch-cert`

- Read-only, local only, administrator only. It dials `127.0.0.1` (then `::1`) on the configured port, else the SQL Browser answer for
  the configured instance, else 1433.
- It sends a TDS PRELOGIN, runs the TLS handshake inside TDS packets, reads the leaf certificate and closes the TCP connection.
  No login packet and no password is read or sent. Nothing is sent after the handshake; the connection is closed without a TLS close alert.
- TLS verification is skipped (`InsecureSkipVerify`) only to read the certificate, because the point is to read a certificate we do
  not yet trust. The answer is the certificate itself, not a trust decision. The pin is applied by a separate, audited step
  (`config set probe.serverCertificate fetched`), and from then on the service verifies the server against that file.
- Only the DER of the public certificate is written, to `<dataDir>\sql\server.der`, through an atomic write. Any other directory is refused;
  an existing non-regular `server.der` (link, directory) is refused. The file is limited to `MaxFetchedCertBytes` (64 KB).
- It prints the SHA-256, subject and notAfter (and a warning if expired). It does not change config.
- No third-party library: Go standard library plus the recorder's own atomic file writer.

### (d) Salt verbs

- `blackbox.sqlfetchcert` (write mode, no arguments, `BG-SRV-UK-01` only) runs `sql-fetch-cert --json`. It grants nothing, so
  `SQL_GRANT_ALLOWED` is not needed. The approve output carries the SHA-256, subject and expiry so the approver can compare them
  with the SQL Server before pinning.
- `blackbox.sqlprobeset` (write mode, `BG-SRV-UK-01` only) takes a closed key and one value: `port <1-65535|clear>`,
  `instance <name|clear>`, `certificate <fetched|off>`. It runs `config set probe.<key> '<value>' --json`. No host, no path, no free text.
- Success of both is judged from the recorder's `--json` line (this master refuses `--retcode-passthrough`), and fails closed.
- The reason code comes back through the existing read verb `blackbox.sqlstatus`, whose output (`sql-status --json`) now carries
  `sql.reason`. No new read verb is needed.

### A probe change needs a SQL service restart

The SQL service reads `blackbox.json` only when it starts. The host's config restart does not touch it, and after auto-off the SQL
process stays running idle, so a changed port, instance or certificate would otherwise not apply and the latch would not re-arm. After
a `probe.*` change (and after a rollback that changes the reach) the recorder therefore stops the SQL service and starts it through
`enable-sql`'s own checks, which also clears the auto-off latch. A SQL service that is not installed or not running is left alone; the
change is read at its next start. A fixed note says which happened. This is a deliberate behaviour of one verb family; no other
setting restarts the SQL service.

## Load not duration

The footprint rule limits load (CPU, memory, disk, IO, SQL statements), not how long something takes. A slow reply from the server is
not a failure. So `sql-fetch-cert` has no hard overall timeout and no read or write deadline: it has only a dial guard (5 s, a real connect that
does not complete), so a slow server is always awaited (a test proves it). The command is bounded by the process lifetime and the Salt
wrapper's own limit. The reason `timeout` is reported only when the dial guard expires, never because a read took long. This change does not alter the
SQL runner's per-statement timeouts (they are reviewed separately) and adds no new hard limit.

## Footprint budget (per change)

| Change | CPU | Memory | Disk | IO | SQL load |
|---|---|---|---|---|---|
| (a) reason code | one switch over an error already in hand, on a failed connect only | none kept; one short string | one extra field (about 20 bytes) in the existing `status.json`, written at the existing cadence | none new | zero extra statements |
| (b) port / instance | one integer and one string in the connection text | none | none | none | zero extra statements; a failed connect is as cheap as today (5 s dial guard, existing back-off). On an instance connect the driver makes one UDP 1434 SQL Browser round trip (one small datagram each way) per connect attempt |
| (c) `sql-fetch-cert` | one TLS handshake, once, on request | one 4 KB packet buffer and one certificate (the file is capped at 64 KB; a real one is a few KB) | one file, at most a few KB, `server.der`, rewritten only on request | one TCP connection to the local port; one UDP 1434 round trip only if an instance is set and no port | zero: no login, no statement |
| (d) Salt verbs | none on the host beyond (b) and (c) | none | none | one Salt call per request | zero |
| probe change restart | one SQL service stop and start, once per change | none | none | none | one new connection by the restarted service, as at any start |

There is no polling, no timer and no new cadence. The recorder's 1% CPU budget is untouched.

## Safety

- Windows sign-in only. No SQL password path, no `TrustServerCertificate=true` anywhere, no credential in any file, log or test.
- The pinned certificate is only the file the recorder itself wrote under the locked SQL folder; no verb names a path.
- Failure texts are fixed sentences chosen by code. Raw driver text, addresses and names are never printed or stored.
- Not touched: `web/`, the SQL statement allowlist, `internal/bbsql/cost_budget_test.go`.

## Done means (real data path)

- Built and tested here: the classifier, the status field and its old-file read, port and instance validation and mapping, the three
  `config set probe.*` verbs with history and rollback and the SQL restart, `sql-fetch-cert` against a fake TDS/TLS listener (including
  a slow server and the fixed failure reasons), the two Salt verbs (request, approve dry run, refusals, fake SSH outcomes).
- NOT verified: anything on BG-SRV-UK-01 or against a real SQL Server (the real TLS-in-TDS handshake, the real certificate, the SQL
  Browser, write access to the locked `sql` folder by the Salt minion's account). BL-811 is not ticked in `docs/BACKLOG.md` until the
  sequence in the runbook has been run live and `sql-status` shows the service healthy.

## Known gaps (also in the report)

- The 60 s health watch of `config set` watches the host recorder, which does not depend on SQL. If the watch auto-rolls a `probe.*`
  change back, the SQL service is not restarted (it never was; it still runs the old reach, which matches the rolled-back file). The
  SQL restart runs after a successful change, and is not itself watched: if the new reach is wrong, the service backs off with a
  reason code, and the fix is another `sqlprobeset` or a rollback.
- If the SQL service restart itself fails (cannot read, does not stop within the 30 s service-control wait, or does not start), the new reach is saved and a fixed note says to run `enable-sql`. The 30 s stop wait is an existing service-control wait, not a limit on a read.
- The reason is classified only on the connect path; a statement that ran out of its budget or a connection that dropped mid-query is
  `query`, never `timeout` or `connect` (`TestReasonOfRepresentativeErrors`).
