# MongoDB recorder: footprint record

The recorder's own cost on the Mongo server must be negligible. This page says what it sends, how often, what it costs, and which test holds it. Plan: `MONGO-COLLECTOR.md`. Rule: `LOAD-NOT-DURATION.md`. Measured 2026-12-01 over fakes (no Mongo was started or contacted); anything not measured says so.

## 1. What one sample does

The commands are a closed list built in `internal/bbmongo/allow.go:15-55` (no write, no find, no document read). One session, one connection, one request in flight (`internal/bbmongo/client.go:92` pool size 1; the `use` lock in `internal/blackbox/mongo.go:34`). Cadence is the recorder's interval (15 s default; 5, 15, 30 or 60 allowed, `config.go:374`).

| Group | Command(s) | When | Where |
|---|---|---|---|
| `mongo.status`, `mongo.cache` (core group `mongo`) | one `serverStatus` with `repl`, `metrics`, `locks`, `tcmalloc` switched off | every sample | `mongo.go:308`, `allow.go:58-70` |
| `mongo.repl` (same group) | one `replSetGetStatus`, only when `hello` named a replica set | every sample, replica sets only | `mongo.go:353-361` |
| `mongo.ops` (optional group `mongoOps`) | one `$currentOp` aggregation, active operations over 2 s, allow-listed fields, `$limit` 20 | every optional tick; off unless the profile is `everything` or `ops` is set | `mongo_ops.go:74`, `allow.go:77-88`, `mongo_settings.go:59-75` |
| `mongo.slow` (same optional group) | one `listDatabases` (`nameOnly`), then one count on `system.profile` per database, at most 8 databases, `maxTimeMS` 500 | every optional tick; off unless the profile is `everything` or `slow` is set | `mongo_ops.go:100-107`, `mongo_ops.go:28`, `allow.go:27,91-96` |

Note: the slower reads do not run on a once-a-minute cadence of their own. `mongoOps` has no cadence of its own; it runs every optional tick, and only the recorder's own-load ladder (15/30/60 s, bl813) can slow it. Nothing in `mongo_ops.go` or the `mongoOps` row of `budget_pergroup_test.go` sets a once-a-minute rule. They are the heavy reads, so they are off by default.

Nothing scans a user collection or reads a document. The only collection touched is `system.profile` (a count, `maxTimeMS` 500), and only when the slow row is on. `$currentOp` projects an allow-list so `command`, `msg` and `appName` never leave the server.

## 2. One-time costs

- **Sealed credential read and login**: only on connect or reconnect (`mongo.go:225-249`): read the sealed file, open the session, then `connectionStatus` (privilege check) and `hello`. Never per sample.
- **Status file** (`mongostatus.go`): rewritten when the state, major version, replica flag, wide flag or saved-login metadata changes, or the last write is over an hour old. A local or absent login is checked at most once a minute. The sealed login is read for status when the credential file changes. `TestMongoStatusWrittenOnlyOnChange` verifies that unchanged rounds skip the write and that a state change is published at once. The status file is written to a temp file, then renamed.
- **Listener-owner check**: `bbmongo.ListenerCheck` (`listener.go:19`, Windows implementation in `internal/bbredis`) runs inside the dialer (`listener.go:43`), once per new TCP connection: one read of the TCP table plus the program check. It is never run per sample on a live connection. Not measured here (Windows TCP table, no live host).
- **BL-1040 remote setup**. The API warning issues a process-local HMAC token for the canonical endpoint, Encryption mode and saved link ID. The token expires in 10 minutes. The CLI uses the typed `--accept-remote` flag. Remote Off requires an explicit Encryption choice in either entry point. The keeper binds each Mongo credential ticket to the canonical endpoint and the elevated helper checks it before connecting. Setup looks up the initial IPv4 candidate. Saving a remote pin attempts one administrator audit entry and reports a failed write without blocking the save.
- **BL-1040 remote egress**. The LocalSystem recorder connects directly to the accepted port. Each hostname dial uses one lookup and connects to a selected IPv4 literal. System and Custom verify the server's certificate for the name. Off and Insecure require the lookup to contain the IPv4 address sealed at acceptance. An older Off or Insecure pin without an IPv4 address requires fresh acceptance. Pinned dials fail if local interfaces cannot be listed, and the selected local address always gets the listener-owner check. Link-local, unspecified, multicast, limited broadcast and IPv6 literals cannot be pinned. The Mongo command cadence is the same. Each sample with a remote pin checks the sealed file's modification time so the next sample stops using a replaced or removed login. Remote latency and network cost were not measured.
- **Group start** (`mongo.go:154`): when no credential is saved, one 700 ms dial to 127.0.0.1 to see whether anything listens. Once, at start.
- Not verified: the driver may keep its own monitor connection to the server (a heartbeat the code does not set; no `SetHeartbeatInterval` in `internal/bbmongo`). Its rate and cost are the driver's defaults and were **not measured**; it would also pass the owner check above.

## 3. Numbers

Command: `go test ./internal/blackbox -run 'PerGroup|Budget' -v -count=1` (all passed; `ok api-audit-explorer/internal/blackbox 0.576s`).

| Group | Measured per round (bytes, allocs) | Cap (bytes, allocs) | Fake |
|---|---|---|---|
| `mongo` | 13,132 and 119 | 39,000 and 350 | 2000-connection `serverStatus`, 40-member `replSetGetStatus` |
| `mongoOps` | 12,394 and 104 | 38,000 and 320 | 20 running operations, 2 databases with one profile count |

`TestMongoRoundBudgetBytesAndAllocs` (`mongo_test.go`) gave 13,136 B and 119 allocs for the core round. Caps are about three times the measurement. These are the recorder's own allocations, not the server's cost.

Benchmark: `go test ./internal/blackbox -run xxx -bench Mongo -benchmem -count=1` found no Mongo benchmark (it printed only `PASS`). ns/op: **not measured**.

Load on the Mongo server (commands per sample, then per minute at the 15 s default, 4 samples a minute):

| Setup | Commands per sample | Per minute |
|---|---|---|
| Standard profile, single server | 1 (`serverStatus`) | 4 |
| Standard profile, replica set | 2 (+ `replSetGetStatus`) | 8 |
| `everything`, replica set, N databases (N up to 8) | 4 + N, at most 12 | 16 + 4N, at most 48 |
| Every connect or reconnect, once | 2 (`connectionStatus`, `hello`) | not per minute |

At a 60 s interval divide by 4; at 5 s multiply by 3. These are counted from the code, not observed on a server.

Reply sizes: the fake fixtures are `serverstatus_big.json` 1,950 bytes and `replset_40.json` 10,757 bytes (extended JSON text in `internal/bbmongo/testdata`; the BSON size was not measured, and a real `serverStatus` with `wiredTiger` is described in the plan as tens of KB, not measured here). The `$currentOp` reply is at most 20 documents. The `listDatabases` reply is names only. A count reply is one small document. Any single reply over the ceiling of 4 MB (`DefaultReplyCeiling`, `client.go:33,135`) is refused with `ErrReplyTooLarge`.

## 4. Before and after

- Commands sent to Mongo per minute: before this change, 0. After, 4 on a single server and 8 on a replica set at the defaults, up to 48 with the `everything` profile (section 3).
- Binary: `unravis-blackbox.exe` grew from 13,394,432 to 16,256,512 bytes (+2.86 MB, built with `-ldflags="-s -w"`) because of the official Mongo driver. Measured on 2026-12-01 with `go build -ldflags="-s -w"` before and after the driver import; not re-measured since.

## 5. The rule that applies

- No time cut-offs on recording and no back-off from a slow answer (`LOAD-NOT-DURATION.md`). A slow `serverStatus` is stored as a value, `ServerStatusMs` (`mongo.go:309,342`). The core group is never thinned for a busy host (`TestPerGroupCoreTierNeverThinned`); only `mongoOps` may move up the 15/30/60 s ladder when the recorder is over its own budget.
- The only duration limits in the code are guards: a socket that stays silent 20 s is dropped and that round is skipped with a marker, no back-off, and the next round reconnects (`mongo.go:120,313`); the `maxTimeMS` 500 on the profile count protects the server, and a cut count is the skip marker `slow-cancelled`, not an error (any other failure of the count is `slow-failed`; `slowFailed` in `mongo_ops.go`); the dial and server-selection limits of 5 s (`client.go:29-30`).
- Under stress (held states, `mongo.go:185-210`): a failed connect or a down server holds the group 30 s, doubling to 5 min. A missing, refused or too wide account waits 10 min, or until the sealed file changes (checked with one `Stat` per round). An untrusted listener is reported as `not-trusted` and nothing is sent. While held, no command is sent. A command the account may not run is remembered as denied for the run and not asked again (`mongo.go:303,357`). The rest of the recorder is unaffected.
