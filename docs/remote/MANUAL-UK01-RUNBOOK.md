# BG-SRV-UK-01 by hand (no Salt)

For when remote access is off. Run in an elevated PowerShell on the server. No passwords appear anywhere below. Paste back what each step prints.

The next release (rc.75 once it is released) carries: the SQL latch fix, the SQL panel change, What's new, and the events fix. Do step 2 only after that tag exists.

## 1. Look first (read only)

```powershell
Get-Service UnravisBlackbox, UnravisBlackboxSql | Format-Table Name, Status
Get-Content D:\UnravisBlackbox\manifest.json
Get-Content D:\UnravisBlackbox\diagnostics.log -Tail 40
Get-Content D:\UnravisBlackbox\sql\status.json
& "$env:ProgramW6432\Unravis Blackbox\unravis-blackbox.exe" sql-status --json
```

## 2. Update the recorder (after the release)

Stage the verified `blackbox` archive for the tag under `D:\UnravisUpdate\<tag>\blackbox\`, then:

```powershell
$d = "$env:ProgramW6432\Unravis Blackbox"
Copy-Item "D:\UnravisUpdate\<tag>\blackbox\unravis-blackbox.exe" "$d\unravis-blackbox-update.exe"
& "$d\unravis-blackbox-update.exe" update --json
Remove-Item "$d\unravis-blackbox-update.exe" -Force
```

The recorder keeps `unravis-blackbox.exe.old`. If it does not stay running, stop the service, move `.old` back and start it.

## 3. SQL

The grant text (CREATE LOGIN, `VIEW SERVER [PERFORMANCE] STATE`, `VIEW ANY DATABASE`) is in `docs/remote/SQL-GRANT-RECORD.md`. Grant first, then:

```powershell
& "$env:ProgramW6432\Unravis Blackbox\unravis-blackbox.exe" enable-sql
& "$env:ProgramW6432\Unravis Blackbox\unravis-blackbox.exe" sql-status --json
```

Expect state `ok`. Grant before enable, or a denial latches.

## 4. What to send back

`manifest.json` (self block), the last 40 lines of `diagnostics.log`, `sql\status.json`, the `sql-status` output, and the service states.

## What I need from you, in order

1. Reconnect the UK VPN and confirm `.env` is private (the one-line command in `docs/ops/REMOTE-SALT-ENV.md`), or tell me to wait.
2. Say when the rc.75 tag is out, or I release it (blanket approval stands) and tell you the tag.
3. Run step 1 and paste the output (baseline).
4. Run step 2 with the tag, then step 3, and paste the output.
5. Later: Deep and `sql.queryText on`, only after the footprint is under budget.
