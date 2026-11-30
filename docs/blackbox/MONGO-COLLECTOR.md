# Mongo collector (BL-797)

Status: spec, 2026-11-30. Build is held until `RECORDER-CREDENTIALS.md` is reviewed (it supplies the sealed credential) and the panel prototype is approved. Owner go for BL-797 is in the 2026-11-30 relay. Nothing here is built.

## 1. What it records and why

Mongo problems the Blackbox must explain after the fact: connection exhaustion, a cache that is full and evicting, a replica that fell behind, a long-running or blocked operation, a slow disk behind WiredTiger, an election. Each field below answers one of those and nothing more. **No document, query filter, update body or collection name beyond the namespace of a slow operation is ever read or stored.**

All of it comes from four admin commands (read-only actions only), plus the log and config file paths already collected by the "Log and config file paths" row.

| Group | Source | Fields kept | Why |
|---|---|---|---|
| `mongo.status` (core for a Mongo host) | `serverStatus` with the heavy sections switched off (`repl:0, metrics:0, locks:0, tcmalloc:0, wiredTiger:1, connections:1, opcounters:1, network:1, mem:1, globalLock:1, asserts:1, extra_info:1`) | uptime, connections current/available/totalCreated, opcounters (per op type, as a rate), network bytes in/out, memory resident/virtual, globalLock queue readers/writers and activeClients, asserts, page faults | Exhaustion, load, queued work. |
| `mongo.cache` | the `wiredTiger.cache` and `wiredTiger.concurrentTransactions` parts of the same answer | bytes in cache, max bytes, dirty bytes, pages read into and written from cache, eviction counters, tickets available read/write | Cache pressure and ticket starvation. No extra command. |
| `mongo.repl` (only when the server is in a replica set) | `replSetGetStatus` | own state, primary, per member: state, health, ping, optime lag in seconds, last heartbeat age; election count from `electionMetrics` where present | Lag and elections. |
| `mongo.ops` (optional group, on the slower optional cadence) | `currentOp` with the filter `{active: true, secs_running: {$gte: 2}}` and a hard cap of 20 operations | opid, op type, namespace (`db.collection`), secs_running, waitingForLock, planSummary (the plan type, e.g. `COLLSCAN`), client address, numYields | Long and blocked operations. **The `command` field is dropped on the server side of the call by a projection and is never held in memory.** |
| `mongo.slow` (optional, only when profiling is already on) | counts only from `system.profile`: number of entries in the window and the slowest millis; no entry bodies | profile level, count, max millis | Whether the server's own profiler saw slow operations, without reading what they were. |

Fields that need a right the role does not have come back as a fixed reason, not an error, and the group says `no-access` once per start (not every round).

## 2. Role and account

Defined in `RECORDER-CREDENTIALS.md` section 3: a custom minimal role (`serverStatus`, `replSetGetStatus`, `connPoolStats`, `top`, `getLog`, `listDatabases`, `inprog`, and `find` on `system.profile`) or the built-in `clusterMonitor`. The exact action list is checked on the sandbox before the generated script is written. The app refuses an account that can read user collections or write (`mongo-role-too-wide`), found by reading the account's own roles with `connectionStatus: {showPrivileges: true}`, never by trying a read.

## 3. Footprint budget

Per round, one connection reused for the whole run, one request in flight at a time:
- `mongo.status` and `mongo.cache`: one `serverStatus` per snapshot interval (15 s default, the owner's interval is law). Budget: at most 1 command and 4 KB of reply per round; under 5 ms of recorder CPU; on the server a `serverStatus` with those sections off is a constant-time counter read.
- `mongo.repl`: one `replSetGetStatus` per snapshot interval, replica sets only. Budget 1 command, 3 KB reply.
- `mongo.ops`: one `currentOp` per optional tick (slow-group cadence, every 5th round, same as the other optional groups), cap 20 operations, 8 KB reply. Heaviest on a server with thousands of connections, so it is the one that may slow down with a visible `throttled` marker when the recorder is over its own budget.
- `mongo.slow`: one count query on `system.profile` per optional tick, with `maxTimeMS` 500 and no scan beyond the time index. **Not run when profiling is off.**
- Memory: one answer held at a time, bounded by the caps above. Network: under 20 KB per round. Disk: the same series format as the other groups.

Enforcing test: a bench-style budget test per group in `internal/blackbox` that feeds a captured fixture reply (largest realistic: 2000 connections, 40 replica members) and fails if the parse allocates over its cap or the stored series for one round exceeds its byte budget. The same test fails if the projection ever lets a `command`, `filter` or `query` field through (planted marker in the fixture).

The server's latency is never enforced: a `serverStatus` that takes long is recorded as `slow-answer` with the measured time; the recorder never fails a read because it was slow, and the core tier (`mongo.status`, `mongo.cache`, `mongo.repl`) is never thinned.

## 4. Failure behaviour (record under stress)

- Credential missing or refused: the group writes one marker with a fixed reason (`mongo-no-credential`, `mongo-auth-refused`) and retries on the normal back-off; the rest of the recorder is unaffected.
- Mongo unreachable: `mongo-unreachable` marker, retry with the same back-off as Redis.
- A host so busy that Mongo times out: `slow-answer` marker with the measured seconds; nothing is dropped.
- Connection string never carries the password; the sealed file is read once and on change.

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
