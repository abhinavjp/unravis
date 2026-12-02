# BL-791 / BL-792 research

Goal: get the `UnravisBlackboxSql` service installed and granted on a host through the Salt tool, check every sampler on a live host (BL-791), and read the 17 extra kinds back (BL-792). Docs only. Anything not read from the repo is marked UNVERIFIED.

## What exists today

Install and enable (BL-791):
- Two SQL paths. The host recorder reads 13 Windows counters with no SQL login (`sqlHost`). The service `UnravisBlackboxSql` (`internal/bbsql`, virtual account `NT SERVICE\UnravisBlackboxSql`, locked `<folder>\sql`) runs allowlisted read-only statements and writes `bb-sql-<hour>.ndjson` (`internal/blackbox/sqlservice.go:25-29`, `internal/bbsql/runner.go:209-215`).
- `install-sql` creates the service STOPPED and prints the grant; it never runs SQL (`sqlservice.go:759`, `cmd/unravis-blackbox/main.go:694`). The owner runs the grant in SSMS (rule C14). `enable-sql` clears the off latch and starts it (`sqlservice.go:931`, `main.go:710`). A start before the grant latches a denial (W8-03). `setup-sql` does install, login and enable in one call.
- The grant is `VIEW SERVER PERFORMANCE STATE` (inline note for SQL 2019 and older) plus `VIEW ANY DATABASE` (`cmd/unravis-blackbox/grant.go:8-34`). `install-sql` cannot know the server version, so it cannot pick the right text. The SQL version on UK-01 is UNVERIFIED.
- Locks: admin-only settings file, install marker `sql-install.json` (`sqlservice.go:118`), launch grant, SQL folder lock (REG-1/SEC). Settings: `sql.profile` (standard, everything, deep), `sql.extras`, `sql.queryText` (`internal/blackbox/config.go:128-185`).
- `sql-status` answers in plain words with the next step, and prints the grant when needed (`main.go:640-655`, words in `sqlwords.go:42-81`). It goes through the common `answer` writer, which has `--json` (`main.go:212-216`, `:370`, `:433`); the flag allow-list narrows only `config-*` commands (`main.go:393-413`), so `sql-status --json` is accepted.
- Published status has four fields only: enabled, state, lastOK, failures (`internal/blackbox/server.go:72-77`). There is no per-sampler state; `ExtrasOff()` (`extras.go:354`) is not published. Per-sampler proof therefore has to come from the sample files.

Salt tool (`tools/remote`):
- Read-only by default. Writes go WriteRequest, then a 12-hex hash (valid 60 minutes, used once), then WriteApprove with a note (`Invoke-RemoteSalt.ps1` about 277 and 301-333). Fixed verbs only: `service.*`, `update.*`, and `blackbox.collector/counter/rollback` (`RemoteSalt.Lib.ps1:798-799`, command tails 843-853). Salt command size limit is about 17,500 characters, chunking exists (`docs/remote/UPDATE.md:28`).
- There is no verb for `install-sql`, `enable-sql`, `sql-status` or the grant. New verbs are needed; the grant is not scriptable by us (rule C14: the Blackbox never runs the grant; `main.go:697`, `sqlcli_test.go:444`, W8-03).
- Turning extras on is also missing: `config set` only takes `<collector-id> on|off [--every]` and `counters.extra add|remove` (`cmd/unravis-blackbox/configchange.go:64-95`, `internal/blackbox/configchange.go:36-37`). `sql.profile` and `sql.extras` exist in the config (`config.go:175-189`, read by `sqlEnabledExtras`, `sqlrunner.go:115-121`) but no Salt-reachable command can change them. On the Standard profile the 17 kinds never write a line. Whether the service rereads the profile or needs a restart is UNVERIFIED (read `sqlrunner.go` startup).
- Host version: BACKLOG BL-763 (line 749) says UK-01 runs rc.62; COVERAGE-MATRIX section 7 (lines 136-146) says rc.69. UNVERIFIED which is current (memory notes rc.69 live on Nov 28, so BACKLOG is probably stale).

Read-back (BL-792):
- Writer: 17 extras registered in `internal/bbsql/extras_*.go`, tiers Everything, Deep, Text (`extras.go:121,172-213,256,289`). Each has its own back-off and off-switch.
- Reader: `SampleKinds` lists 7 Standard kinds plus `health` (`readback.go:13-22`). `decodeSQLLine` switches on kind (`sqlsamples.go:308-370`, health at 360-364); any other kind is a corrupt line. `SQLSample` holds one field per kind (`sqlsamples.go:83-98`). Chart lanes: `addSQLSeries` and `addHealthSeries` (`internal/server/blackbox_sqlseries.go:93-261, 274-338`).
- Shapes: single-row extras write one object, not an array (`extras_gauge.go:9-19`): conns, grants, pendingio, trans, workers (`extraSingleRow` users), plus mem and facts (cap `CapSingleRow`=1, `output.go:38`). All other extras write arrays. Caps are exported constants (`CapWaiting`=64, `CapLocks`=256, `CapQHash`=50, `CapRG`=32, `CapLatches`=20, `CapAGDetail`=128, `CapPerfctr`=1024, `CapMemClerks`=10, `CapFactsDB`=512, `CapFactsCfg`=256).
- Names: `factsdb`, `agdetail` and `rg` carry numeric ids only (`databaseId`, `poolId`; `extras_facts.go:107-141`, `extras_agdetail.go:44`, `extras_rg.go:29,42`), `factscfg` a `cfgId`, `perfctr` a fixed short key `k` plus numeric `db` (`extras_perfctr.go:196-203`). The writer drops names on purpose. So id to name needs a decision (SPEC open question 2).
- String fields in payloads, all engine-defined or fixed, none user-named: perfctr `k` (fixed table key), mem `clerkType` (`^[A-Za-z0-9_]{1,60}$`, `extras_mem.go:152`), locks `lockType` / `lockMode` / `lockStatus` (`extras_locks.go:36-37`), latches `latchClass` (`extras_latches.go:30`), qhash `qHash` (`^0x[0-9A-Fa-f]{16}$`, `extras_qhash.go:47`), waiting `waitType` (`ValidWaitType`).
- qhash is numbers only (`extras_qhash.go:34,61-67`) and goes to `bb-sql`. Only `qtext` (scrubbed statement text, tier Text) goes to `bb-sqlq-*`, which `/sql/files` does not serve (`runner.go:1111-1123`, `server.go:120`, keeper allow-list `internal/keeper/backend.go:745-746`).

## Options

| Option | Pro | Con |
|---|---|---|
| A. Salt verbs for sql-status (read) and install-sql / enable-sql (write) | Same approval gate as `update.*`; nothing runs unattended | Needs new verbs and fixture tests |
| B. Do everything by hand on the host | Nothing to build | Not repeatable, not checked |
| C. Per-sampler verify from sample files (reader path) | No new binary on host, works once files exist | Only shows kinds that wrote a line |
| D. New per-sampler status field in status.json | Direct | Writer change on every host, wider contract |

## Recommendation

A plus C. Add `blackbox.sqlstatus` as a read verb, `blackbox.installsql` and `blackbox.enablesql` as write verbs, and one fixed-enum write verb `blackbox.sqlprofile standard|everything|deep` backed by a new `config set sql.profile` change in the existing checked, rolled-back change pipeline. Nothing else. Verify per sampler on the app side by comparing the kinds the profile expects (`ExtrasForProfile`) with the kinds found by `ReadSQLSamples` over the existing `/sql/files` route. Print both grant variants (2019 and older, 2022 and newer) in `install-sql` instead of detecting the version. Read the 17 kinds with one strict decoder per kind, copying the BL-790 health pattern, with caps taken from the writer's exported constants.

## Facts to check

- Does the SQL service reread `sql.profile` live, or only at start (then `service.restart` of `UnravisBlackboxSql` is needed, and the `service.*` verbs may not allow that name)? UNVERIFIED.
- SQL Server version and the current Blackbox build on UK-01 (UNVERIFIED; nobody has read the host).
- Whether any extra is already on in UK-01's `blackbox.json` (UNVERIFIED).
- Exact Decode output type of perfctr, rg, qhash, latches, waiting, locks, agdetail (derived values, not raw rows): read each `Decode` return type before writing its reader struct.
