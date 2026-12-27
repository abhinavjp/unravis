# Mongo collector (BL-797)

Status: spec, 2026-11-30. Build is held until `RECORDER-CREDENTIALS.md` is reviewed (it supplies the sealed credential) and the panel prototype is approved. Owner go for BL-797 is in the 2026-11-30 relay. Nothing here is built.

## 1. What it records and why

Mongo problems the Blackbox must explain after the fact: connection exhaustion, a cache that is full and evicting, a replica that fell behind, a long-running or blocked operation, a slow disk behind WiredTiger, an election. Each field below answers one of those and nothing more. **No document, query filter, update body or collection name beyond the namespace of a slow operation is ever read or stored.**

All of it comes from four admin commands (read-only actions only), plus the log and config file paths already collected by the "Log and config file paths" row.

| Group | Source | Fields kept | Why |
|---|---|---|---|
| `mongo.status` (core) | `serverStatus` with the heavy sections switched off (`repl:0, metrics:0, locks:0, tcmalloc:0, wiredTiger:1, connections:1, opcounters:1, network:1, mem:1, globalLock:1, asserts:1, extra_info:1`) | uptime, connections current/available/totalCreated, opcounters (per op type, as a rate), network bytes in/out, memory resident/virtual, globalLock queue readers/writers and activeClients, asserts, page faults | Exhaustion, load, queued work. |
| `mongo.cache` (core) | the `wiredTiger.cache` and `wiredTiger.concurrentTransactions` parts of the same answer | bytes in cache, max bytes, dirty bytes, pages read into and written from cache, eviction counters, tickets available read/write | Cache pressure and ticket starvation. No extra command. |
| `mongo.repl` (core, only when the server is in a replica set) | `replSetGetStatus` | own state, primary, per member: state, health, ping, optime lag in seconds, last heartbeat age; election count from `electionMetrics` where present | Lag and elections. |
| `mongo.ops` (optional group, on the optional cadence) | the `$currentOp` aggregation stage on `admin` (`allUsers: true`) with `$match {active: true, secs_running: {$gte: 2}}`, an allow-list `$project` and `$limit: 20` (the plain `currentOp` command has no projection or limit) | opid, op type, namespace (`db.collection`), secs_running, waitingForLock, planSummary (the plan type, e.g. `COLLSCAN`), client address, numYields | Long and blocked operations. **Only the allow-listed fields are projected on the server side, so `command`, `originatingCommand`, `msg` and `appName` (which can carry caller text) are never held in memory.** An allow-list, not a drop-list. |
| `mongo.slow` (optional, only when profiling is already on) | counts only from `system.profile`: number of entries in the window and the slowest millis; no entry bodies | profile level, count, max millis | Whether the server's own profiler saw slow operations, without reading what they were. |

Fields that need a right the role does not have come back as a fixed reason, not an error, and the group says `no-access` once per start (not every round).

## 2. Role and account

Defined in `RECORDER-CREDENTIALS.md` section 3: a custom minimal role (`serverStatus`, `replSetGetStatus`, `inprog`, and `find` on `system.profile`; `connPoolStats`, `top`, `getLog` and `listDatabases` are left out because no group here uses them) or the built-in `clusterMonitor` (which may lack `find` on `system.profile`; then `mongo.slow` reports `no-access`). The action list is the four commands' needs only, checked on the sandbox before the generated script is written (see `RECORDER-CREDENTIALS.md` section 3). The app refuses an account whose privileges are outside an allow-list of resource/action pairs (`mongo-role-too-wide`; it tolerates `clusterMonitor`'s own `find` on `config.*` and `local.system.replset`), found by reading the account's own privileges with `connectionStatus: {showPrivileges: true}`, never by trying a read.

## 3. Footprint budget

Per round, one connection reused for the whole run, one request in flight at a time:
- `mongo.status` and `mongo.cache`: one `serverStatus` per snapshot interval (15 s default, the owner's interval is law). Budget: 1 command per round. **The reply size and CPU caps are set after measuring on the sandbox**: `serverStatus` sections are all or nothing, and the `wiredTiger` section alone is typically tens of KB, so a 4 KB cap was wrong. The recorder keeps only the listed fields; the cap is on what it stores, and a separate cap bounds what it parses.
- `mongo.repl`: one `replSetGetStatus` per snapshot interval, replica sets only. Budget 1 command, 3 KB reply.
- `mongo.ops`: one `$currentOp` per optional tick, on the same 15/30/60 s own-load ladder as the other optional groups (bl813 SPEC), cap 20 operations. Heaviest on a server with thousands of connections, so it is the one that may move up the ladder with a visible `throttled own-cpu:mongo.ops` marker when the recorder is over its own budget.
- `mongo.slow`: one count query on `system.profile` per optional tick, with `maxTimeMS` 500. `system.profile` is a small capped collection with no secondary index, so a `ts` filter scans it; that is acceptable at the default size and is a reason to keep it optional. **Not run when profiling is off.** A failed count is never a zero: `slow-cancelled` is a count stopped at that limit, `slow-failed` is one the server answered with an error or a broken connection, and an account without the right names `profile` under `denied`. None of them makes the group `failing`, and the next round counts the same window again. Measured in a MongoDB 7 container (2026-12-27): 1 to 2 ms on the default profile under load, 176 to 290 ms on a 1 GB profile of 149,000 entries.
- Memory: one answer held at a time, bounded by the caps above. Network: the measured reply sizes, written into this note once measured (the old 20 KB figure is withdrawn). Disk: the same series format as the other groups.

Enforcing test: a bench-style budget test per group in `internal/blackbox` that feeds a captured fixture reply (largest realistic: 2000 connections, 40 replica members) and fails if the parse allocates over its cap or the stored series for one round exceeds its byte budget. The same test fails if the projection ever lets a `command`, `filter` or `query` field through (planted marker in the fixture).

The server's latency is never enforced: a `serverStatus` that takes long is recorded with its measured time as an ordinary value; the recorder never fails a read or doubles a back-off because it was slow, and the core tier (`mongo.status`, `mongo.cache`, `mongo.repl`) is never thinned. These three groups must be added to the core-tier list in bl813 SPEC for that to hold.

## 4. Failure behaviour (record under stress)

- State words, not `throttled` markers (the `throttled` reasons are a closed set): the group's own state is one of `mongo-no-credential`, `mongo-auth-refused`, `mongo-unreachable`, `ok`, the same mechanism as Redis. The rest of the recorder is unaffected.
- Credential missing or refused: the state word says so; the core-tier rule means no retry back-off ladder for a refused credential beyond the cheap check when the sealed file changes.
- Mongo unreachable: the state word, retried on a fixed interval.
- TLS (BL-1040): the recorder connects the way the sealed credential says (`off`, `system` = the machine store, `custom` = only the stored CA text, `insecure`); see `docs/blackbox/RECORDER-CREDENTIALS.md`. A TLS failure is `mongo-unreachable` to the recorder's state word; the five TLS stages (`mongo-tls-needed`, `-name`, `-untrusted`, `-invalid`, `-refused`) are told only by `set-mongo-credentials` when the login is saved. On a Mongo with `requireTLS` and a private CA (the uk-01 case) save the login with `--mongo-tls custom --mongo-ca-file`.
- A host so busy that Mongo answers slowly: nothing is dropped and slowness is not recorded as a failure.
- Connection string never carries the password; the sealed file is read on every (re)connect.

## 5. Charts and the case view

Series are named `mongo.*` and are picked up by the existing Blackbox charts ("What happened") with plain labels: "Mongo connections used", "Mongo cache full", "Replica lag". The case Timeline shows them through the case's Blackbox source; no case ever asks for a Mongo connection.

## 6. Build slices

1. `internal/bbmongo`: sealed credential store (same shape as `bbredis/password.go`) and the commands `set-mongo-credentials` / `clear-mongo-credentials`.
2. Collector: `mongo.status` + `mongo.cache` + `mongo.repl`, with fixture tests, the budget test and the planted-marker test.
3. Optional groups `mongo.ops` and `mongo.slow`.
4. Panel Mongo section (after the prototype is approved) and the generated `mongosh` script.
5. Live check on the Sable sandbox Mongo (`BG-SRV-UK-01 - sandbox read`), before and after footprint numbers, then tick BL-797.

## 7. Open questions

- Does `BG-SRV-UK-01` run Mongo, and is it a replica set? (Sable has two Mongo records; read the server's own facts before writing the generated script.) Default if not answered: build for both single node and replica set; `mongo.repl` stays off on a single node.
- Whether the owner wants `mongo.slow` at all when profiling is off on the server (it records nothing then). Default: off.
