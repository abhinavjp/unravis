# Remote Salt settings file (`.env`)

The file lives outside the repo at `C:\Users\Abhinav\.unravis-remote\.env`. It is never committed, synced or pasted into chat. Type the values in yourself.

## Create it (one line, never overwrites an existing file)

```powershell
pwsh -NoProfile -File D:\Projects\api-audit-explorer\tools\remote\Initialize-RemoteEnv.ps1
```

It copies `tools/remote/remote.env.example` only when the file is missing, removes everyone else's access, checks the result and opens Notepad. Safe to run again: it re-checks only.

## Permissions (what the script sets; run by hand to repair)

```powershell
$d = "$env:USERPROFILE\.unravis-remote"
icacls $d /inheritance:r /grant:r "${env:USERNAME}:(OI)(CI)F" "SYSTEM:(OI)(CI)F" /T
icacls $d /remove CodexSandboxUsers /T
icacls "$d\.env"          # expect only your account and SYSTEM
```

Editors sometimes bring `CodexSandboxUsers` back on save. Re-run the one-line command after editing.

## Variables

| Variable | What to put | Notes |
|---|---|---|
| `SALT_MASTER_HOST` | `192.168.1.40` | Needs the UK VPN connected. |
| `SSH_PORT` | `22` | |
| `SSH_USER` | your Salt/SSH user | |
| `SSH_PASSWORD` | the password, or leave empty with a key | Used through a helper; never on a command line. |
| `SSH_KEY_PATH` | full path to an OpenSSH private key | Leave `SSH_PASSWORD` empty when used. |
| `SSH_HOST_KEY_FINGERPRINT` | `SHA256:...` | From the admin, then compare with `-Action ShowHostKey`. |
| `SALT_MINION_TARGETS` | `BG-SRV-UK-01` | Exact ids, no wildcards. |
| `SALT_USE_SUDO` | `true` | |
| `REMOTE_LOG_PATHS` | `D:\UnravisBlackbox,D:\UnravisUpdate,C:\Users\btlsupport1\AppData\Local\Programs\Unravis` | Read-only roots. |
| `REMOTE_MODE` | `readonly` | `write` only for one approved action, then back. |
| `SQL_GRANT_ALLOWED` | `false` | `true` only with the owner's go for one grant. |
