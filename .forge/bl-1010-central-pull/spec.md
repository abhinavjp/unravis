# BL-1010 Central pull finished: spec

Each requirement is observable and testable. Trace column: G = Goal in `context.md`, D-n = a decision, E = evidence in `context.md`. Words in the UI follow `docs/remote/SERVERS-DESIGN.md` section 6 ("machine", not "minion"; "Salt master" only where the owner chose it) and `docs/prototypes/KNOWN-CONFUSIONS.md`.

## 1. One saved Blackbox per host, named by the minion id

| ID | Requirement | Trace |
|---|---|---|
| REQ-001 | A pulled Blackbox is saved under the exact Salt minion id of the machine it was pulled from (for example `BG-SRV-UK-01`), with that id also stored as the recorder name. The label has no date and no server address. | G, E (`servers.go:1177`, `blackbox_host.go:69`) |
| REQ-002 | MCP `blackbox_get_status`, `blackbox_get_series`, `blackbox_get_events`, `blackbox_get_coverage` and the CLI `unravis blackbox coverage --host BG-SRV-UK-01` resolve a pulled host by its minion id, matched ignoring case, with no "unknown" or "more than one" answer when exactly one entry has that name. | G, E |
| REQ-003 | A pull of the same machine, kind and folder reuses the same job folder, so the saved Blackbox location does not change. After the second pull `unravis blackbox status` lists the same number of saved Blackboxes as before it. | G |
| REQ-004 | The folder id is derived only from machine, kind and folder (never from time or a counter), is of the form `job-` plus 16 lowercase hex characters, and is the same on every run and on every PC for the same inputs. | G |
| REQ-005 | A manual pull the owner starts for a different time range into the same origin updates the same folder (same rule). A pull the owner marks "get again" (`fresh`) still reads every file again into the same folder. | G, `docs/remote/SKIP-COPIED-FILES.md` |
| REQ-006 | If a saved Blackbox with the same name already exists and it is not this pulled folder, the pulled copy is saved as `<minion id> (pulled copy)` and the screen says in one sentence why; no entry is replaced or deleted. | D-6 |
| REQ-007 | A machine with two saved Blackbox folders gets the second one as `<minion id> / <last folder name>`; the first keeps the plain minion id. | G |
| REQ-008 | Old saved Blackboxes named with `(pulled ...)` are not renamed or merged. The screen shows how many there are and removes them only when the owner clicks and confirms a count. | D-7 |
| REQ-009 | The pulled folder's own `manifest.json` stays the recorder's (the provenance record is `pull-record.json`, `pull.go:30-32`). Nothing in a pulled folder is written by Unravis except the existing job files. | E |

## 2. Logs that name no computer are filed under the minion id

| ID | Requirement | Trace |
|---|---|---|
| REQ-010 | The import check answer for each file says which computer the log names: `computer.state` is `listed` (with the host-list label), `unlisted` (with the name found) or `none`. The existing `verdict` values are unchanged. | G, E (`import_check.go:48-76, 366-376`) |
| REQ-011 | In "Use in this case", a pulled log with `computer.state` `none` is imported with the host set to the machine's minion id. A log with `listed` is imported as today (host from the file). | G |
| REQ-012 | A log with `unlisted` is NOT filed under the minion id. It keeps today's "not on your computer list" fix. A test imports a log that names `OTHER-HOST` from a job of machine `BG-SRV-UK-01` and expects the fix card, not a silent filing. | E (BL-979 rule) |
| REQ-013 | The computer list (`hosts.json`) is written only when REQ-011 needs it: the minion id is not yet a label or alias in the list. Then exactly one entry is added with that label; nothing else in the list changes, and a role or time zone is not guessed. A log kind that needs a time zone (`hostNeed == host-tz`) asks for the zone before the entry is written. | G, E (`ComputerFix.svelte:15-37`) |
| REQ-014 | Name matching for the minion id uses `importer.HostKey` rules (case, surrounding spaces, one trailing dot, listed short name for a fully qualified name), because the minion id may be lowercase or fully qualified (`minion_id_lowercase`, `minion_id_remove_domain`, research note G). | E |
| REQ-015 | The dialog says in plain words which logs were filed under which machine and why ("These logs do not say which computer they came from, so they were filed under BG-SRV-UK-01"). | UI copy |

## 3. Last pull state: read from disk

| ID | Requirement | Trace |
|---|---|---|
| REQ-020 | For every saved server and every machine, the app reports `pullState` per kind and folder: `lastPullAt` (UTC, end of the newest finished job), `lastOkAt`, `state` (`never`, `running`, `up-to-date`, `behind`, `stopped`, `failed`), `files`, `bytes`, `resume` (`{done, total}` of an interrupted job) and `blackboxId` and `blackboxName` when one was saved. | G |
| REQ-021 | The state is read from the job folders on disk (`pull-origin.txt`, `pull-record.json`, `*.state`), so it survives an app restart. It is not read from the in-memory job list (`servers.go:894`, capped at 30). | E |
| REQ-022 | `behind` means the newest finished pull is older than twice the machine's interval, or there is none and the choice is on. Without a choice `behind` is never shown, only the time. | G |
| REQ-023 | The reader never opens a connection, never reads a file's content and never follows a link: it reads only the three bookkeeping file kinds and folder metadata, using the same no-follow handling as `pull/prune.go`. | E |
| REQ-024 | An unreadable or damaged record gives `state` `unknown` with a plain reason; it never gives `up-to-date`. A missing value is absent, never zero. | spec rule "honest gaps" (R-contract in the requirements text) |

## 4. Keep this machine current: choice, schedule and the load it may cause

| ID | Requirement | Trace |
|---|---|---|
| REQ-030 | Per machine and folder the owner can switch "keep current" on or off, set an interval (default 60 minutes, 15 to 1440), a window (default 30 days, 1 to 365), a byte cap per run (default 2 GiB, 0.1 to 64 GiB) and a rate (default 1 MiB per second, 0.05 to 25). The choice is stored on this PC in a plain JSON file beside `servers-audit.jsonl`; it holds no secret. | D-5 |
| REQ-031 | The choice is off for every machine until the owner turns it on. Turning it on is a write on this PC only; it writes one audit line with the actor (`ui`, `cli`), the server id, the machine, the verb `keep-current-on` or `keep-current-off`, outcome and reason. A failed audit write stops the change (as `srvAuditAppend`, `servers.go:341-347`). | E |
| REQ-032 | A scheduled run exists only while the app is open and only under the owner's own logon, using the sealed secret already in the registry. No scheduler runs as another identity and no secret is copied. | D-4, E (`SERVERS-DESIGN.md` 4.7) |
| REQ-033 | Across all machines only one scheduled pull is in flight (and none while a manual pull runs on that server, `srvJobs.add`, `servers.go:935`). A due run that cannot start is queued, never dropped, and shown as "waiting". | E |
| REQ-034 | A scheduled run uses the stable folder (REQ-004), `Parallel` 1, the owner's rate, and `PerJob` equal to the byte cap; files are taken newest first, so a capped first run leaves the oldest days for the next run. | G |
| REQ-035 | A run that reaches the byte cap or is stopped is `stopped`, not `failed`; the next run resumes from the saved `.state` offsets (`pull.go:451-481`). A changed file is read again from byte 0; it is never half-resumed. | E |
| REQ-036 | After the app closes and opens again, a missed run is shown as "behind" and runs once, at once, not once per missed interval. | G |
| REQ-037 | Pulled files for a machine are trimmed locally: a file that is no longer in the server's plan and is older than the window is removed from the stable folder; nothing else is deleted. Removal uses the no-follow root handling of `pull/prune.go`. | D-5 |
| REQ-038 | More than 8 machines kept current are read in batches of at most 8 per read; the screen says so in one plain sentence ("12 computers are read 8 at a time"). The grouping and the reader belong to the BL-1009 batch reader; this item supplies the machine list and the sentence. | G, BL-020, BL-1009 |

## 5. Never a time limit on a slow server; load limits instead

| ID | Requirement | Trace |
|---|---|---|
| REQ-040 | No new duration limit is added. `pull.Limits.MaxDuration` stays 0 for manual and scheduled pulls (`plan.go:24`). A Salt chunk that returns no answer in its `-t` is retried (same offset, same read) with a pause that grows to a ceiling; the retry count has no cap, only the owner's stop or the byte cap ends a run. A real error (not allowed, host key changed, sign-in refused, disk full, audit failed) stops the run. | `LOAD-NOT-DURATION.md`; research note G section 1 |
| REQ-041 | A pull never raises the load of the server it reads: one chunk in flight for a scheduled pull, a pause between chunks that keeps the owner's rate, and no extra read of any file. | G |
| REQ-042 | If the owner accepts D-8 A, each scheduled chunk's PowerShell sets its own process priority to below normal before reading, and the command text still passes the grammar (character set, exact id, allowed folder, no shell string built from input). Test vectors in `internal/remote/grammar/testdata` include the new text. | D-8 |
| REQ-043 | Footprint budget on the READ side (the machine): per chunk one PowerShell process, target at most 0.25 s of CPU time and 50 MB peak private bytes (PROPOSED, not measured), at most 1 chunk per second per machine on a scheduled pull, and zero writes on the machine. The budget doc `docs/remote/CENTRAL-PULL-FOOTPRINT.md` states the measure command and the "before and after" numbers from BG-SRV-UK-01 before the item is ticked. | owner footprint rule; research note G section 4 |
| REQ-044 | The PC side stays small: at most 1 file open for write, a 64 KiB read buffer (as `pull.go:516-517`), and the scheduler wakes at most once a minute to compare times (no polling of any server). | E |
| REQ-045 | Skipped or deferred runs leave a visible marker on the pull state (`skipped: busy | waiting | cap-reached`) with the time; this is the pull analogue of the recorder's `throttled` marker. Test: the state after a cap-reached run says `cap-reached`. | `docs/blackbox/*-footprint.md` pattern |

## 6. CLI, MCP and Code mode

| ID | Requirement | Trace |
|---|---|---|
| REQ-050 | `unravis servers pull --id ID --kind KIND --dir PATH [--machine NAME] [--since-hours N] [--fresh] [--yes] [--wait]` starts the same job the screen starts. Without `--yes` it is a dry run: it prints the plan and exits 6 (needs `--yes`). With `--yes` it starts the job and prints the job id and exits 0 at once; `--wait` follows it with no deadline. | E (exit 6 pattern, BL-962) |
| REQ-051 | `unravis servers keep-current --id ID --machine NAME --kind KIND --dir PATH --on|--off [--interval M] [--days N] [--cap-gib G] [--rate-mib R] [--yes]` changes the choice; without `--yes` it prints what it would change and exits 6. | G |
| REQ-052 | Both writes run only as owner operations of the app (capability row "people at the keyboard only: not for automation, an AI host or the sandbox", as `sources.import`). They are not reachable through MCP, Code mode or a scoped bridge. The exact-path allow-list of the in-process POST is widened by exactly the new shapes and its allow-list test is extended. | E (`clisrv/sources_import.go:20-60`) |
| REQ-053 | Every write names its actor in the audit line (`ui`, `cli`, or `schedule` for a run the app starts on the owner's earlier choice; `mcp` and `code` are reserved for BL-955). The new `Actor` field is `omitempty`, so an audit file written before it still verifies. | BL-955, E (`audit.go:231-244`) |
| REQ-054 | MCP `servers_list` and `unravis servers list -o json` and Code mode `unravis.servers_list` show `pullState` per machine with the same fields (REQ-020) and add `keepCurrent` (`on`, `intervalMinutes`, `windowDays`, `capBytes`). The MCP allow-list struct keeps no new text field that comes from a server. A `## Contract` section in `docs/mcp/CHANGELOG.md` and `ContractVersion` bump record it. | G, E |
| REQ-055 | MCP and Code mode do not pull and do not change the choice. In the PR: `later: BL-955`, reason: a pull copies files and needs the BL-956 security decision. | item text |
| REQ-056 | Every new command has help an AI can use alone: a Short line, an example, flag usage, and an Exit codes paragraph (the pattern and test of `servers_reads_help_test.go`). | PR template |

## 7. Screens (prototype first; states)

| ID | Requirement | Trace |
|---|---|---|
| REQ-060 | Servers screen, per machine: a switch "Keep this computer up to date" with the plain sentence ("Unravis copies new Blackbox files from it about every hour while this app is open. It only reads."), the last pulled time and the state word, and a line when a run is waiting or capped. The owner can reach it from the home screen by clicks (Servers drawer, saved server, machine). | G, D-1 |
| REQ-061 | Blackbox view: a saved Blackbox that came from a pull shows "Pulled from <machine>, last pulled <time>" and the same state word, and a "Pull now" button that starts the same manual pull. Which component carries it is decided in the prototype (D-9). The step 9 host reading card and every control of the screens it replaces keep working ("nothing the old screen did is lost", KNOWN-CONFUSIONS 2026-12-07). | D-9 |
| REQ-062 | States for both screens: empty (no machine ticked: one sentence and the next step), loading (progress, never a spinner without text), error (a plain sentence and what to do, from `srvClassify` reasons), long names (wrap, never cut a minion id), many machines (27: a filter, the batch note), keyboard (every switch and button reachable and labelled), dark and light, 390 and 1440 widths. Time shown as local with UTC on hover; "never" and "unknown" are words, never "0". | UI checklist |
| REQ-063 | Copy is checked for a first-time investigator: no "minion", "job", "stable folder", "origin", "scrub". Allowed: "machine", "copy", "up to date", "behind", "stopped, will carry on". Each word has a title or help text. | `SERVERS-DESIGN.md` 6 |
| REQ-064 | More than 8 machines chosen for a case: the "Use in this case" step says "N computers are added 8 at a time because a case reads 8 sources" and adds them in batches; none is dropped silently. | REQ-038, BL-020 |

## 8. Security and audit (Opus review required, see `plan.md` P-R1)

| ID | Requirement | Trace |
|---|---|---|
| REQ-070 | No password, key, token or Salt secret appears in any new answer, audit line, log, CLI output, MCP result or error. A test marshals each new answer and greps for the sealed test secret. | design section 5 |
| REQ-071 | Every new route is in `internal/server/testdata/parity-routes.txt` (`cli` for the pull start and the keep-current write, `ui-only` with a reason for the rest) and the parity test passes. | E |
| REQ-072 | A remote write is never planned: no verb of this item changes a server, a Salt key, or the master. Writes are on this PC (settings, staged files, saved Blackbox list, computer list). Any later remote write needs the owner's own typed message. | brief |
| REQ-073 | The audit chain of an older file (no `actor`) verifies with the new code; a new line with `actor` verifies; a line with the actor edited after writing fails verification. | E |
| REQ-074 | The scheduler cannot start a pull for a server with an unpinned or changed host key, or a machine not in the saved list (`service.pick`, `salt.go:96-108`). | E |

## Non-goals

No new collector or agent. No MCP or Code mode pull. No direct SSH route. No change to what the Blackbox recorder writes. No change to retention on the server. No gzip or append-resume (the SKIP-COPIED-FILES deferred list).

## Footprint budget, measurement and marker

- Budget: REQ-043 and REQ-044. Numbers are proposals until measured on BG-SRV-UK-01.
- Measure command (on the machine, read-only, run by the owner or through the remote Salt tool): `Get-Process powershell | Select CPU,PrivateMemorySize64` sampled during one chunk, plus `Get-Counter '\Process(powershell*)\% Processor Time'`; recorded in `docs/remote/CENTRAL-PULL-FOOTPRINT.md` as before (idle), during a scheduled pull at the default rate, and after.
- Marker: REQ-045.
- The one honest cost note from the evidence: a chunk is one Salt round trip of about 5 seconds on the real master (`saltmaster.go:62` comment), so 128 KiB per chunk is about 25 KiB per second per stream; the BL-732 live pull moved 98.5 MB in two jobs (more than 20 minutes for the first). The default rate is therefore a ceiling, and the real rate will be set by Salt, not by us.
