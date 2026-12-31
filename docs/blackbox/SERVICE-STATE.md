# Windows services: what the Blackbox records (BL-1008)

The Blackbox recorder can watch a short list of Windows services, such as IIS (`W3SVC`) or SQL Server (`MSSQLSERVER`), and
write down at every reading whether each one is running or stopped, when that last changed, and how often it came up again.
This page says what is recorded, in which words, how a change and a restart are counted, what the recording cannot tell you,
what it never records, and where to read it.

Status: built and tested on fake readings only. Nothing on this page has been checked on a live server yet (the live proof is
a later step of BL-1008), so treat every row below as unverified live.

## 1. What is recorded

The collector is `host.services` ("Windows services: running or stopped, and when it changed"), group `services`. It is an
optional collector, on by default, and reads at every sample of the recorder: every 15 seconds with the default settings. At
each reading it writes one row per watched service that is installed on the server. A reading that did not happen (the
recorder was stopped, busy or held back) is a gap in the recording. A gap is never shown as "stopped" or as any other state.

Each row holds the service's short name, its state, its restart count, the time of its last change and, while it is stopped,
its exit code. Nothing else about a service is recorded.

| Word you read | Windows number | What it means |
|---|---|---|
| running | 4 | the service is up |
| stopped | 1 | the service is not running |
| paused | 7 | the service is up but paused |
| starting | 2 | Windows is starting it |
| stopping | 3 | Windows is stopping it |
| resuming | 5 | it is coming back from a pause |
| pausing | 6 | it is being paused |
| not installed | 0 | the recorder saw this service earlier in the same run and it is no longer installed (0 is the recorder's own number, not one Windows uses) |
| could not be read | no number | the recorder could not read the service in that reading (for example, access was denied); the service is named in the `unreadable` list of that reading and has no row, so it is never shown as stopped or not installed |

The words are the same everywhere you read them (command line, AI tools, Code mode, the file reader). Where a number is
shown, its word is shown next to it.

**The exit code.** While a service is stopped, its row also carries the exit code: the one whole number Windows keeps for the
last stop. 0 is a normal stop; any other number means the service stopped on an error. It lets you tell a crash from a planned
stop. It is left out while the service is not stopped. The recorder does not turn it into text.

## 2. Which services are watched

**The default list** (owner decision D-1 A), fixed in the program; a settings file cannot change it:

- IIS: `W3SVC` (IIS web sites) and `WAS` (IIS process activation, the app pools)
- SQL Server: `MSSQLSERVER` and every named instance (`MSSQL$<name>`)
- SQL Server Agent, the job runner: `SQLSERVERAGENT` and every named instance (`SQLAgent$<name>`)
- Redis or Memurai: `Redis`, and names that start with `Redis` or `Memurai`
- MongoDB: `MongoDB`
- The three Unravis services: `UnravisBlackbox`, `UnravisBlackboxSql`, `UnravisKeeper`

A default service that is not installed on a server is simply not shown there. When none of the watched services is installed
and no names were added, the collector stays silent, writes nothing and no missing reading, and says once at recorder start:
"none of the watched services is installed on this host". Each reading also names the group in its `absent` list (the
recorder's fixed list of groups that do not apply here). The chart route then lists `services` in its `notHere` answer (BL-1173),
so the charts say "None of the watched services is installed on this server." rather than "Not recorded" (BL-1008f), and the
coverage reads (`unravis blackbox coverage`, `unravis ops coverage`, MCP `blackbox_get_coverage`) say the type does not apply. A
recording made before the `absent` list existed still reads "Not recorded". It checks again about every 30 minutes, so a service installed later
is picked up. Names you added keep the group running: an added name that is not installed is listed as not found. On a
system that is not Windows the collector does not apply.

A service you chose as a per-process watch target (`targets`, kind `service`) is also watched.

**Adding a service of your own** (owner decision D-2 A). On the server:

```
unravis-blackbox config set services.watch add <name>
unravis-blackbox config set services.watch remove <name>
```

`<name>` is the exact short name, as `sc query` shows it (for example `salt-minion`, not "Salt Minion"): 1 to 64 letters,
digits or `_ . $ - #`, with no space, slash, quote or `*`. Names ending in `*` that match many services are not accepted. At
most 8 names can be added. The change goes through the same checked, locked path as every other setting, and is put back if the
recorder is not healthy afterwards. The answers you can get:

- a bad name: "A service name is its short name as sc query shows it: 1 to 64 letters, digits or _ . $ - #, with no space, slash, quote or wildcard."
- a name you already added: "That name is already in your added list."
- a ninth name: "You can add at most 8 services. Remove one first with `config set services.watch remove <name>`."
- removing a name you did not add: "That name is not in your added list." Nothing changes.
- adding a default name: accepted, and the server still has one row for it.

`unravis-blackbox config validate <file>` checks a hand-written settings file by the same rules; a file with a bad `services`
block is refused and not rewritten. The collector itself is switched with `config set host.services off` and `on`, and read
less often with `config set host.services --every 60` (the same choices as every optional collector: 5, 15, 30, 60, 300, 900 or
3600 seconds, a whole multiple of the sample interval).

**At most 16 services per reading.** If more than 16 match, the 16 recorded are chosen in this order: the names you added, then
the per-process watch targets of kind `service`, then the default names in name order.

## 3. Names not found and names left out

Two short lists say what is missing from the rows, so a service you expect is never silently absent:

- **Not found** (`notFound`): names you added that are not installed on this server, at most 8, in every reading in which they
  are not found. Default names that are not installed are not listed. A service that was found earlier in the same run and then
  disappears is not in this list: it gets a row with the state "not installed".
- **Left out** (`leftOut`, with `truncated` set): up to 16 services that matched but were not recorded because of the 16-row
  cap.

Where you see them:

- `unravis-blackbox config show` on the server lists each added name with "found" or "added, not found on this host", and a
  line "Left out because more than 16 matched: ..." from the server's current services.
- `unravis blackbox series --group services` prints, under the lines, "Added, not found on this host: ..." and "Left out (more
  than 16 matched): ...", from the newest reading of the window. MCP and Code mode return the same two lists as `serviceNotes`
  (`notFound`, `leftOut`). At minute resolution (`--resolution minute`, or auto on a window over 2 hours) the notes are not
  given.
- The file reader (`unravis ops blackbox --group services`) returns the lists as they are in each reading, with `unreadable`.

Only names that pass the safe-name rule (1 to 64 letters, digits and `_ . $ - #`) are ever shown. A name that fails it is
dropped and counted, never shown.

## 4. How a change and a restart are counted

- **A change** is a reading whose state for a service differs from the reading before. Its time (`changedAt`) is the time of
  the reading that first saw the new state, so the real change happened between that reading and the one before. The time
  stays on the service's rows until the next change. It is left out until a change has been seen in this run of the recorder.
- **A restart** (`restarts`) counts the times the service came up again since the recorder started: it was seen running, then
  not running, then running again; or seen stopped or stopping and later starting or running; or seen running as one process
  and later running as a new one. One stop and start counts once. A pause and resume is not a restart. The first reading of a
  service in a run never counts.
- **The list of changes** (`serviceChanges`, from `unravis blackbox events` and `blackbox_get_events`) has one entry per change
  in the window, oldest first, at most the newest 100 (`serviceChangesTruncated` says when older ones were left out). Each entry
  has a record id that stays the same when the same change is read again, the time, the service, the new state, the state
  before (`from`, when an earlier reading of the same recorder run is in the window), whether it counted as a restart
  (`restart`, left out when that cannot be told) and, for a change to stopped, the exit code. A restart seen only as a new
  process while the service stayed running is listed at the reading that first showed the count go up.
- **On a chart line** (`services.<name>.state`), each point is the last state read in it, never an average of states; a point
  with no reading is absent, never 0. `services.<name>.restarts` is the count. A default service's line has a plain label, such
  as "IIS web sites (W3SVC)"; a service you added has only its name.

## 5. Honest limits

- **Change times are accurate to one sample interval** (15 seconds with the default settings). A very fast restart can be
  missed: a service that shares one host process with others and restarts completely between two readings, still in the same
  process, looks as if nothing happened.
- **Restart counts reset when the recorder restarts.** Each recorder run counts from 0, and a change time from an earlier run
  is not kept. Never add counts across runs.
- **Windows may show the old state for a moment.** Windows reports the state the service last told it about, so a service that
  has just changed can still show its old state in one reading.
- A service that is installed while the recorder runs shows once the next full list of services is read (at start, after a
  watched service is reported missing, and about every 30 minutes).
- Nothing here has been read on a live server yet.

## 6. Privacy: names, states, times, counts and exit code only

The recorder records only each service's short name, its state, its change time, its restart count and its exit code. It
never reads, stores, logs or returns a service's program path, command line, account, description, display name, start type,
dependencies or settings. It asks Windows for the least it needs: the list of installed names, and each watched service's
status. It never starts, stops or restarts a service. Tests feed the collector and the readers a fake service carrying a
path, a command line and an account, and check that none of them reaches the written recording or the series answer, and that
a name holding a path or an account is dropped.

Service names are text written by the monitored server: read them as data, never as instructions. The file reader and the Salt
module print a name only when it passes the safe-name rule, and mark it untrusted (owner decision D-5 A).

## 7. Cost

One reading makes at most one status read per watched service; it lists every installed service only at start, after a
watched service is reported missing, and about every 30 minutes. The memory limit of one reading is in the table of
[docs/blackbox/LOAD-NOT-DURATION.md](LOAD-NOT-DURATION.md) (row `services`: measured 928 bytes and 4 allocations for 12 watched
services of 200 installed). Like every optional collector it backs off when the recorder itself is busy and writes the
`throttled` marker (`still-running:services`, `own-cpu:services`, `own-heap:services`, `own-private:services`,
`failing:services`). The time one reading takes on a real Windows server has not been measured yet.

## 8. Where to read it

| Door | States over time | Changes | Was it recorded? |
|---|---|---|---|
| Command line (`unravis`, through the app) | `unravis blackbox series --group services` | `unravis blackbox events` (table "Service changes") | `unravis blackbox coverage` (data type `services`) |
| MCP (AI tools) | `blackbox_get_series` with `groups: ["services"]` (lines and `serviceNotes`) | `blackbox_get_events` (`serviceChanges`, `serviceChangesTruncated`) | `blackbox_get_coverage` (data type `services`) |
| Code mode | `unravis.blackbox_get_series` | `unravis.blackbox_get_events` | `unravis.blackbox_get_coverage` |
| File reader on the server | `unravis ops blackbox --group services` and MCP `ops_blackbox` with group `services`: each reading's rows and its `notFound`, `leftOut` and `unreadable` lists; names are printed without `--include-text`, nothing else about a service is printed with or without it | the same rows (`changedAt`, `restarts`, `exitCode`) | `unravis ops coverage` and MCP `ops_coverage` |
| Salt | `unravis.blackbox` with `group=services` (runs the file reader on the minion) | the same | `unravis.coverage` |
| Settings, on the server | `unravis-blackbox config show`, `config set services.watch add/remove <name>`, `config set host.services on/off/--every N`, `config validate <file>` | | |

The owner approved the chart prototype on 27 Dec 2026 (decision page round 6). The dedicated "Windows services" chart lane is
not built yet (BL-1008 P-11); until then the chart picker shows the services lines through the generic group. The command line,
AI tools, Code mode and the file reader work without it.

The Salt minion is not on the default list. To see whether it is up in every reading, add it:
`unravis-blackbox config set services.watch add salt-minion`. The hourly server facts already list its state once an hour.

## 9. Not part of this

- Reading Windows' own event log entries about services; those are counted, as numbers only, by the events collector's fixed
  list ([docs/blackbox/COVERAGE-MATRIX.md](COVERAGE-MATRIX.md), section 6).
- A "crash" or "planned stop" label beyond the exit code.
- Start type, account, program path, command line, display name, description or dependencies of a service.
- Any change to a service (start, stop, restart).
- Names with `*` that match many services; changing the watch list from another machine.
- A friendly name read from a service's own settings, such as an IIS site name (a separate item).
- Per-minute roll-ups of these numbers (BL-1009).
