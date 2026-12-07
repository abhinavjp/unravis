# SQL status reasons

When the SQL reader of the Blackbox stops or backs off, `unravis-blackbox sql-status` (and `--json`) names a **reason word**, the fixed public **code** of the last failure and its **time**. All three are fixed words: no host, login name, password or driver text is ever stored or printed (rule C10).

## Reason words

| Word | What it means | Next step |
| --- | --- | --- |
| `connect` | SQL Server did not accept the connection (refused, unreachable, wrong port or instance). | Check the port or instance name (`config show`, line `sql.connect`) and that SQL Server is running, then `enable-sql`. |
| `tls` | The secure connection could not be trusted or set up. | Fetch the server certificate (`sql-fetch-cert`) and pin it, then `enable-sql`. |
| `login` | SQL Server refused the Windows login of the SQL service. | Run the grant in SSMS (printed by `sql-status`), then `enable-sql`. |
| `timeout` | The server did not answer the connection in time. | Check that SQL Server is not overloaded or paused; the reader tries again by itself unless it has turned itself off. |
| `query` | Connected, but a check could not finish (a statement failed or ran out of its budget). | Usually passes on its own; if it repeats, read the service log (below). |
| `rights` | The SQL login lacks a permission it needs, or has more rights than the recorder allows, or its rights could not be read. | Remove the extra rights (or give the missing one), then `enable-sql`. |
| `other` | Any other failure. | Read the code and the service log (below). |

A `denied` latch with **no** reason means the status was written by an older version, or the service restarted before a reason was saved. Run `enable-sql` once; if it stops again the reason shows.

## Public codes

`status.json` and `sql-status --json` carry the fixed code of the last failure, for example `login-failed`, `permission`, `too-many-rights`, `connect-failed`, `network`, `tls`, `timeout`, `query-timeout`, `query-failed`, `database`, `failed`. Anything outside the fixed list is dropped when read.

## Where the SQL service writes its own lines

The SQL service writes to the Windows Event Log, **Application** log, source `UnravisBlackboxSql`. It writes fixed codes only, never driver text. The last 10 lines (read-only):

```powershell
Get-WinEvent -FilterHashtable @{LogName='Application'; ProviderName='UnravisBlackboxSql'} -MaxEvents 10 | Format-List TimeCreated, Message
```

## The status file

`D:\UnravisBlackbox\sql\status.json` (under the recorder folder, in `sql`) holds `state`, `failures`, `reason`, `code` and `failedAt` (UTC), next to `enabled` and `lastOK`. `reason`, `code` and `failedAt` appear only after a failed read and are removed after the next good one. The file is read strictly: do not edit it by hand.
