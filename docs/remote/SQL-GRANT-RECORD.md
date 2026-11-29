# SQL grant record (BG-SRV-UK-01)

One place for every SQL right given on a host, with its revoke text next to it. Add a row before running anything new. Never grant sysadmin, db_owner, CONTROL or any write right. Credentials are never written here.

## 2026-11-29: Blackbox SQL service login (one-time, nachi's go)

Run once with the owner's sysadmin record (supplied in the child process environment only, never stored), through the three fixed statements. Verified afterwards: exactly these rights, no server role.

Needs SQL Server 2022 or later (VIEW SERVER PERFORMANCE STATE does not exist before it).

```sql
CREATE LOGIN [NT SERVICE\UnravisBlackboxSql] FROM WINDOWS WITH DEFAULT_DATABASE=master;
GRANT VIEW SERVER PERFORMANCE STATE TO [NT SERVICE\UnravisBlackboxSql];
GRANT VIEW ANY DATABASE TO [NT SERVICE\UnravisBlackboxSql];
```

Revoke (stop the service first):

```sql
REVOKE VIEW ANY DATABASE FROM [NT SERVICE\UnravisBlackboxSql];
REVOKE VIEW SERVER PERFORMANCE STATE FROM [NT SERVICE\UnravisBlackboxSql];
DROP LOGIN [NT SERVICE\UnravisBlackboxSql];
```

## claude_diag (read-only diagnostic account, owner's sandbox record)

Already holds: CONNECT SQL, VIEW ANY DATABASE, VIEW SERVER PERFORMANCE STATE, VIEW SERVER STATE, VIEW SERVER SECURITY STATE, ALTER TRACE. No new grant was made in this work. Any further read-only right (for example msdb or Query Store reads for BL-793..795) is listed here first, with its revoke text, before it is run.
