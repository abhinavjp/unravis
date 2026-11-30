# Blackbox panel: SQL section shows the recorder's own state

Owner ruling 2026-11-30: Blackbox does not need a separate SQL user. The SQL service signs in as
`NT SERVICE\UnravisBlackboxSql` with the generated grant script. The panel's app-side SQL connection form is removed.

## What the panel shows
- State from the recorder's own `sql-status --json` (run unelevated, 10 s cap, program-integrity guard): `ok`, `needs-grant`, `waiting`.
- `needs-grant` with `showGrant`: the read-only grant script, **Copy script** and **Check again** (a read; no approval).
- A refusal with another reason (`connect`, `tls`, `timeout`, `query`) gets its own sentence and no script.
- Service-manager facts (not installed, stopped) decide first, and only those offer the recorder's own turn-on (`mode: windows`).
- Profile and query-text choices stay.

## Removed from the panel
Saved-connection picker, add-connection form, "Check Blackbox access", "Remove the saved SQL login".
The server routes `/this-pc/sql/login/clear` and the saved-login mode of `/this-pc/sql/setup` stay for now (CLI parity).

## Data path
`cmd/audit-explorer` wires `blackbox.SQLStatusAsker` into `BlackboxDeps.SQLStatus`; `internal/server/blackbox_sqlstatus.go` parses and caps
the answer (states and reasons from fixed lists, script only for `needs-grant`, 8 KB cap) and fills `ThisPc.sql*`.

## Not yet verified live
Reading `sql/status.json` unelevated depends on the folder's ACL. If an ordinary user cannot read it, the state falls back to "waiting".
Check on a real install before ticking any backlog item.
