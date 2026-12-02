# BL-811 plan

Small packets, in dependency order. Each has tests; none adds a SQL statement.

1. Reason codes: `internal/bbsql/errors.go` (`Reason*`, `ReasonOf`), `runner.go` (`StatusDoc.Reason`, written on a failed connect,
   cleared on success), tests for the classifier and the old-file read. Depends on nothing.
2. Port and instance: `internal/blackbox/config.go` (`Probe.Port`, `Probe.Instance`, `validateReach`), `internal/bbsql/conn.go`
   (`ConnConfig.Port`), `cmd/unravis-blackbox/sqlrunner.go` mapping, tests including "honoured whatever `enabled` says".
   Depends on nothing.
3. `config set probe.*`: `internal/blackbox/configchange.go` (three ChangeOps, rollback restores the reach fields),
   `cmd/unravis-blackbox` parsing and the SQL service restart. Depends on 2.
4. Status in words: `internal/blackbox/server.go` (`SQLStatus.Reason`, not served), `sqlwords.go` (`SQLReasonSay`),
   `sql-status` line and JSON. Depends on 1.
5. `sql-fetch-cert`: `cmd/unravis-blackbox/sqlfetchcert.go` against a fake TDS/TLS listener. Depends on 2 (port) and 3 (the certificate
   setting that takes the file it writes).
6. Salt verbs: `tools/remote` (`blackbox.sqlfetchcert`, `blackbox.sqlprobeset`, outcome parsing, tests). Depends on 3 and 5.
7. Docs: this folder, the runbook section, the backlog line.

Live sequence on BG-SRV-UK-01 (held for the owner's go; not done here):

1. Update the recorder to the build that has these verbs (`update.*`).
2. `blackbox.sqlstatus` and read `sql.reason` (expected: `tls` or `connect`).
3. `blackbox.sqlprobeset port 1655` (restarts the SQL service).
4. `blackbox.sqlfetchcert`; the owner compares the SHA-256 and subject with the SQL Server's own certificate.
5. `blackbox.sqlprobeset certificate fetched` (restarts the SQL service).
6. `blackbox.sqlstatus` shows the service healthy; only then tick BL-811.
Rollback: `blackbox.rollback` (restarts SQL again if the reach changed) or `blackbox.sqlprobeset certificate off`.
