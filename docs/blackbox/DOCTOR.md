# Blackbox doctor: spec

Program: Blackbox recorder reliability (catalogue: `FAILURE-MODES.md`). Slice S2. Owner order, 11 Dec 2026: a setup step that was skipped or failed must never stay silent, and no message may hide the real reason.

## What it is

`unravis-blackbox doctor [--json]` checks every dependency of the recorder on this machine and answers, for each, one of: ok, warn, fail, unknown, skipped. Every state other than ok carries the **real reason** (a fixed word) and the **fix** (exact steps, in order). It is read-only: it starts nothing, changes no setting, no service and no ACL, opens no SQL connection and runs no grant.

Doors (parity rule): the same report is available from the recorder CLI, from `unravis blackbox doctor` (CLI), from the MCP tool `blackbox_doctor`, from Code Mode (`unravis.blackbox.doctor()`), from the Salt read verb `unravis.doctor` and from the app's status screen (UI wording follows the prototype pipeline and is a later slice).

The Salt read verb is built as the function `unravis.doctor`, which runs `unravis ops doctor` (CLI). Unlike the other doors it runs the doctor inside `unravis.exe`, not through `unravis-blackbox.exe`, and returns the fixed words only (no `facts`, no `version`, no account name); see `docs/ops/OPS-READER-SPEC.md`. Not yet run through Salt on a server.

## Rules

1. **Never silent.** A check that cannot run (not elevated, file unreadable) is `skipped` with the reason `needs-admin` or `unreadable` and the fix; it is never left out and never `ok`.
2. **Reason and fix always.** Every check state other than ok has a `reason` word from the closed set below, a plain `say` sentence and at least one `fix` step. A test fails for any reason word without a sentence and a fix, and for any sentence that is the generic "could not be completed".
3. **Warn, never block (hard rule).** Wide folder or role rights are reported as `warn` naming the account and the risk; the doctor, and every setup step, still go on. The doctor never changes existing roles, users or ACLs.
4. **Fixed vocabulary, no secrets.** Output holds fixed words, numbers, states, ages and command lines only: no passwords, logins, connection strings, driver text or settings paths. The one exception is the Windows account name in `program-folder-rights` (owner order: name the account and the risk); it is a local Windows principal, never a database login.
5. **Footprint.** At most a handful of file reads, service state queries and one local TCP connect (1 s timeout) per run. No sampling, no scans, no network beyond 127.0.0.1.
6. **Order of fixes.** Fix steps are in the order that works (install the service, then grant, then enable), and never offer a step whose precondition is missing (for example no grant script while the service is not installed).

## Checks (id, reasons)

| Check id | Question | Reasons (closed set) |
|---|---|---|
| `elevation` | Is this run elevated? | `not-elevated` (warn: some checks are skipped) |
| `host-service` | Is `UnravisBlackbox` installed, set to start by itself, running, and set to restart after a failure? | `not-installed`, `stopped`, `stopped-by-person`, `start-disabled`, `no-restart-on-failure`, `marked-for-delete`, `state-unreadable` |
| `recording` | Are samples arriving on time? Is the folder there and writable, with free space? | `no-samples`, `late`, `settings-fallback`, `folder-missing`, `folder-not-writable`, `disk-low`, `gaps` |
| `settings` | Does the settings file parse and match this program? | `unreadable`, `invalid`, `newer-format`, `missing` |
| `sql-service` | Is `UnravisBlackboxSql` installed, set to start by itself, running, and set to restart after a failure? | `not-installed`, `stopped`, `start-disabled`, `no-restart-on-failure`, `marked-for-delete`, `state-unreadable` |
| `sql-reader` | Is the SQL reader sampling? If it turned itself off or is refused, why? | `settings-fallback`, `turned-off`, `denied`, `waiting`, `status-stale`, `connect`, `tls`, `login`, `timeout`, `query`, `rights`, `disk-low`, `other` |
| `sql-port` | Which port does the reader dial (`probe.port` or the default 1433 or the named instance), and does anything listen on it on this machine? | `port-not-set`, `nothing-listening`, `instance-named` |
| `sql-install-record` | Is the SQL install record present and does the service point at this settings file? | `record-missing`, `settings-mismatch`, `settings-not-locked` |
| `mongo` | Is Mongo recording configured, and what is its state word? | the existing Mongo state words plus `not-configured` |
| `redis` | Same for Redis. | the existing Redis state words plus `not-configured` |
| `program-folder-rights` | Which accounts other than SYSTEM, Administrators and the SQL service account can write to the program folder? | `named-account-can-write` (warn, names the account and the risk) |
| `leftovers` | Does a service, install record or ACL entry remain without its program (an uninstall that missed the SQL service)? | `orphan-sql-service`, `orphan-files` |

Overall verdict: `healthy` (all ok or skipped-with-ok-elsewhere), `degraded` (any warn), `failing` (any fail), `unknown` (host service state unreadable).

## Collections and recovery (BL-1174)

A full run (not `--only`) also returns `collections[]`: one entry per recorder group of every collection class, plus one per optional SQL check this server does not record. It is a separate field: the twelve checks, the verdict and the Check this PC screen do not change. Code: `internal/blackbox/doctor_collections.go`.

Each entry is `{class, group, state, reason, say, fix[], action?}`. `state` is the shared state word. `fix` is lines a person copies; the doctor runs none of them. `action` names the approval fix of the Unravis app that does the same, when there is one; the command line, the AI tools and Code mode can only show it.

| Reason | State | Recovery line |
|---|---|---|
| `recording` | observed | none |
| `off` | disabled | `config set <collector> on` (`sql.extras add <check>` for an SQL check) |
| `off-chosen-list` | disabled | tick it under Record > SQL Server (`config set` has no verb for `sql.checks`) |
| `heavy-outside-deep` (`sql:qhash` only: Heaviest queries on outside Deep; a load warning, never changes the verdict) | observed | untick it under Record > SQL Server (optional) |
| `recorder-down` (service stopped) | stale_or_failed | `unravis-blackbox start` |
| `recorder-not-installed` | stale_or_failed | `unravis-blackbox install` |
| `recorder-not-writing` (no recent sample, service not stopped) | stale_or_failed | `unravis-blackbox status`, `doctor --only host-service,recording` |
| `source-failed` (Redis or MongoDB block with a failure word) | stale_or_failed | `redis-status` or `mongo-status` |
| `absent` (no such server) | no_data | none |
| `not-set-up` (Redis or MongoDB never seen or configured) | no_data | `redis-status` or `mongo-status`, only if the server runs here |
| `not-read` (only when `diagnostics.log` recorded the last read as an error) | stale_or_failed | `unravis-blackbox status`, `unravis blackbox diagnostics` (`redis-status`, `mongo-status` for those) |
| `stale` | stale_or_failed | same |
| `no-data` (also an empty read: no events, no such program) | no_data | same |
| `partial` (the block says something could not be read) | stale_or_failed | IIS log: one file per day with `time-taken`, read access to the folder; others: `status`, `diagnostics` |
| `does-not-apply` (the newest samples list the group as absent on this server, for example no IIS) | service_unavailable | none |
| `state-unreadable` | stale_or_failed | run the doctor elevated |
| `samples-unreadable` (read failed, timed out or was cut short) | stale_or_failed | run the doctor again |

Limits: the verdict does not count these entries. The diagnostics log names only slow or failed reads, so an empty read that was never logged as an error shows as `no-data`, not as a failure. Deep-tier SQL checks are not listed (BL-1175), and the standard SQL kinds stay with the `sql-*` checks. A copied command uses the default settings file; after `doctor --config <file>`, add the same option. Not verified through an installed app or on a server.

A door believes only `group` and `reason` and writes the rest itself (`blackbox.RebuildCollection`). No path, site name or file name is in an entry.

Footprint: one extra read of the manifest and the sample files of the last 2 h 5 min, under the 2 s call deadline, once per full run; none on `--only` (the screen's repeated re-checks) and none while the recorder is down. Measured 17 Dec 2026 on the owner's PC (15 s cadence, 160 files, 145 MB): a whole full run took 0.21 s wall time. CPU and IO were not measured separately.

## Data shape (`--json`)

```json
{ "version": "...", "at": "RFC3339 UTC", "verdict": "healthy|degraded|failing|unknown", "elevated": true,
  "checks": [ { "id": "sql-service", "state": "fail", "reason": "not-installed",
                "say": "The SQL recording service is not installed, so SQL recording cannot run.",
                "fix": ["Run as administrator: unravis-blackbox install-sql", "Run the grant it prints in SQL Server Management Studio", "Run: unravis-blackbox enable-sql"],
                "facts": { "service": "UnravisBlackboxSql" } } ] }
```

Text output: one line per check (`[ok] sql-service`, `[FAIL] sql-service: reason ...`), then the numbered fix steps under each non-ok check, then the verdict line. Exit code 0 healthy, 1 degraded or failing (so a script can gate on it), 2 usage.
