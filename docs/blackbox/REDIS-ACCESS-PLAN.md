# Redis recorder access: packet plan (draft, 2026-11-30)

Read-only plan from a no-context pass; file:line spot-checked (resp.go Auth is at :109, not :116). Packets P1-P13, owner questions at the end.


Nothing was edited and nothing was run. Redis is not installed here, so everything below is read from code.

## 1. What exists
- **Password store.** `bbredis.SavePassword`, `LoadPassword`, `HasPassword`, `RemovePassword` and `PasswordModTime` are in `internal/bbredis/password.go:41,68,98,104,114`. The file is `password.sealed` (`:16`, 4 KB cap `:18`), the doc is `{v, password}` (`:24`), and the writer refuses a missing folder or a symlink (`:41-52`). It does not store a user name.
- **`Client.Auth` is password only.** `resp.go:116-119` sends `{"AUTH", password}`. That is the default user, so this fact is confirmed. `Allowed` bars AUTH from `Do` (`allow.go:33`), and the allowlist covers PING, INFO, SLOWLOG GET, LATENCY LATEST and CLIENT LIST (`allow.go:35-76`).
- **`set-redis-password` and `clear-redis-password`** are in `cmd/unravis-blackbox/redispassword.go:139-194`.
  - They require an administrator (`:101-104`).
  - The folder is created locked, or re-locked if it already exists (`:105-127`).
  - The password comes from stdin, capped at 1 KB (`:157-167`).
  - `redisCheck` (`:58-92`) pings first and returns `redis-no-password` if no password is asked for. It sends the password only after `ListenerCheck` passes. It never reads the Redis version.
  - The six fixed reasons are at `:28-43`.
  - Both commands are registered at `main.go:472,703`.
- **The collector already uses the sealed password.** `redis.go:232-272` pings, loads the password and checks the listener. It then calls `c.Auth(pw)`, and the collector has the same password-only gap.
  - Collector states: `RedisOK`, `password-needed`, `password-refused`, `down`, `not-trusted`, `denied` (`redis.go:96-103`).
  - A refused or missing password is held for 10 minutes unless the sealed file's time changes (`redis.go:138,201-229`).
  - A new failed connect backs off 30 s, doubling to 5 min (`redis.go:134-136`).
- **`sql-status` verb (the pattern to copy).** `main.go:676-697` runs without elevation. It reads `<sqldir>\status.json` (`server.go:328-346`, capped, with an age check). It prints `{ok, sql, grantScript}`.
- **Server side of SQL status.** `program_sqlstatus.go:12-61` has a 15 s cache, a `Fresh` bypass for "Check again", a 10 s ask limit and a hash guard. `blackbox_sqlstatus.go:12-67` implements the cap, shape check and state list:
  - 64 KB in, 8 KB script cap (`:30-34`), states and reasons checked against fixed lists (`:23-26`).
  - Wired at `cmd/audit-explorer/blackbox.go:54`, `server/blackbox.go:88-90,311-316,650`.
- **Web SQL pattern.** `BlackboxSqlCollect.svelte` is 159 lines, `blackboxSql.ts` 92, and `blackboxSqlCopy.ts` 53. The panel mounts it at `BlackboxPanel.svelte:21`.
- **Redis card today** is read from settings only (`blackboxStatus.ts:52-59`).
- **Key keeper handover** exists for SQL only.
  - The wire op is `sql.handover.take` (`keeperwire/wire.go:22-24`).
  - The server side is `SQLStore.HandoverSaved(ref SQLRef)` (`keeper/stores.go:110`).
  - The recorder-side fetch is `fetchHandover` (`cmd/unravis-blackbox/handover.go:69`), and `validHandover` checks the id and pipe (`:40`).
  - The route is `/api/blackbox/this-pc/sql/setup` (`server/blackbox.go:203`).
  - All of it is typed to saved SQL logins. Nothing holds a Redis secret that was just typed.
- **Test seams:** `redisDial` and `redisProtector` (`redis.go:126-128`), `deps.redisCheck` (`main.go:142`), `newFakeServer` (`bbredis_test.go:58`) and `pgRedisConn` (`budget_pergroup_test.go:157`).
- **Backlog and design:** BL-841 and BL-698 (`BACKLOG.md:188,169`) and `RECORDER-CREDENTIALS.md:95-99` (section 9.2) say the same as the code.

## 2. What is missing: packets

**P1 `Auth(user, pw)` and a stored user name.**
- Files: `bbredis/resp.go` and `bbredis/password.go`.
  - Add `Client.AuthUser(user, pw)`, which sends `AUTH user pw`. Keep `Auth(pw)` as a wrapper.
  - Add `ValidUser` (1-64 bytes, no control characters, no space). Document v2 `{v,user,password}`, and v1 files must still load with an empty user.
  - Add `SaveCredential`, `LoadCredential` and `HasCredential`. `LoadPassword` and `SavePassword` become thin wrappers.
- Tests: `TestAuthUserSendsTwoArgsAndNeverEchoes`, `TestCredentialV1FileStillLoads`, `TestCredentialRejectsBadUser`, `TestCredentialRoundTripNeverPlain`.
- Verify: `go test ./internal/bbredis`. A fake RESP server is enough, no real Redis.
- Risk: low. A user name with a space or newline must be refused. Dependencies: none.

**P2 Collector uses user + password.**
- Files: `blackbox/redis.go` (`connect`, `:232-272`).
  - Switch to `LoadCredential` and `AuthUser`. The user and password still go out only after `ListenerCheck`.
  - A read-only ACL user answers `NOPERM` to some commands. The existing `Denied` list (`redis.go:356`) already covers that.
- Tests: `TestRedisGroupAuthsWithUser`, `TestRedisGroupDefaultUserWhenNoUser`, `TestRedisGroupReadOnlyUserNoPermReported`. Reuse `fake: in-memory Redis` from `budget_pergroup_test.go:98`.
- Check: the per-group byte and allocation budget (`budget_pergroup_test.go:98`: 9,000 B, 130 allocs) must still pass.
- Dependencies: P1. Risk: low. Real-Redis step: a live check on this PC.

**P3 `set-redis-password` takes a user, and checks the version.**
- Files: `redispassword.go` and `main.go` flags (`--user`, a separate flag from the secret).
  - Extend `redisCheck(port, user, pw)`.
  - The version check goes AFTER auth succeeds and sends no further secret: read `INFO server` and the `redis_version` field (`parse.go:48`). The collector's allowlist already allows `INFO server`.
  - If a user is given and the major version is below 6, return the new reason `redis-no-acl` and save nothing.
  - Add `redis-user-invalid`, with a fixed sentence.
- Tests: `TestSetRedisPasswordWithUser`, `TestSetRedisUserOnRedis5IsRefused`, `TestSetRedisUserInvalid`, `TestSetRedisNoSecretInAnyAnswer`. Update `redispassword_test.go`.
- Dependencies: P1. Risk: medium. Real Redis is needed to confirm the pre-6 `AUTH user pw` reply. A real Redis 5 or 6 answers `ERR wrong number of arguments`. Test it with a fake that returns that word.

**P4 Recorder writes a small status file.**
- `sql-status` reads a file the SQL service writes. The Redis group has no such file, and `<folder>\redis` is locked to SYSTEM and Administrators (`redispassword.go:101-127`). An unelevated verb cannot read it.
- Files: `blackbox/redis.go` plus a new `redisstatus.go`. The group writes `<folder>\redis-status.json` outside the locked folder. Fields: state word, last OK time, `redisVersionMajor` and `hasCredential`. The `hasCredential` bool is not the secret; it comes from `HasCredential` (`Lstat` only).
- Write it on a state change or once an hour, never every sample.
- Tests: `TestRedisStatusWrittenOnlyOnChange`, `TestRedisStatusHoldsNoSecretOrUser`, `TestRedisStatusAtomicAndCapped`.
- Dependencies: P2. Risk: medium (see section 3.7).

**P5 The `redis-status --json` verb.**
- Files: new `cmd/unravis-blackbox/redisstatus.go`, `blackbox/redisstatus_words.go` (state-to-sentence map, like `sqlwords.go`), and `main.go` dispatch near `:676`.
- Output: `{ok, redis:{state, say, showScript, version, aclPossible, lastOK}, aclScript}`. States: the collector's six, plus `not-installed`, `no-password-needed`, and `too-old-for-user` (below 6).
- The script is built here from `allow.go`'s exact commands, with no password in it (`ACL SETUSER unravis-bb reset on >PASTE_A_PASSWORD -@all +ping +info +slowlog|get +latency|latest +client|list`), plus the revoke text. Unit-test that the script uses only allowlisted commands.
- Tests: `TestRedisStatusVerbJSONShape`, `TestRedisStatusNeverElevatesOrTouchesService`, `TestRedisAclScriptMatchesAllowlist`, `TestRedisStatusOldFileIsUnknown`.
- Dependencies: P4. Risk: low. No real Redis needed.

**P6 Server asker, `ThisPC.redis*` fields and a "Check again" route.**
- Files: `blackbox/program_redisstatus.go`. It would clone `SQLStatusAsker` (`program_sqlstatus.go:12-61`), which could be generalised so the two do not copy each other. Also `server/blackbox_redisstatus.go` with the 8 KB cap and fixed lists, and the wire-up at `cmd/audit-explorer/blackbox.go:54` and `server/blackbox.go:88,311,650`.
- New fields: `RedisState`, `RedisReason`, `RedisSay`, `RedisShowScript`, `RedisAclScript` and `RedisLastOK`. The `writeJSON` size at `server/blackbox.go:650` grows by the script cap.
- Tests: `TestFillRedisIgnoresUnknownState`, `TestFillRedisCapsScript`, `TestFillRedisOversizeInput`, and a copy of the SQL-status cache and fresh tests.
- Dependencies: P5. Risk: low. Test with a fake `Elevator`.

**P7 Keeper secret hold: a new handover kind (largest and riskiest).**
- Gap: the keeper can hand over only a saved SQL login. A typed Redis password needs a new op, e.g. `secret.handover.take`, plus a keeper method to hold a typed secret under a one-time id. It is memory only, 5 min life (`keeper/handover.go:38`), same-session only.
- Files: `keeperwire/wire.go`, `keeper/handover.go` and `stores.go`, `cmd/unravis-keeper`, and recorder-side `cmd/unravis-blackbox/handover.go` (reuse `validHandover`).
- Tests: `TestSecretHandoverIsOneUse`, `TestSecretHandoverExpires`, `TestSecretHandoverWrongSessionRefused`, `TestSecretHandoverNotInLogs`.
- Dependencies: none for the keeper part. Risk: HIGH, and this is the main item for the Opus review (section 3). Needs a real keeper service for a live check (Windows service session); it is testable with the existing keeper test harness.
- Probably too big for one Sonnet builder, so split it. P7a is the wire op and the keeper store. P7b is the recorder-side fetch and the `--secret-handover` flag.

**P8 Command reads the secret from the handover.**
- Files: `redispassword.go` and `main.go`. Add `--secret-handover <id> --keeper-pipe <name>`. Allow exactly one source: stdin, or the handover. Wipe the secret after use.
- Tests: `TestSetRedisFromHandover`, `TestSetRedisBothSourcesRefused`, `TestSetRedisHandoverGoneFixedReason`.
- Dependencies: P3, P7b. Risk: medium.

**P9 Server route `POST /api/blackbox/this-pc/redis/credential` (and clear).**
- Files: new `server/blackbox_redisaccess.go`, routes beside `server/blackbox.go:203`, `blackbox/thispc.go` (`SetRedisCredential`, via `Elev.Run` with only the handover id and the pipe in argv), and `blackbox_demo.go` (the pretend PC).
- Behaviour: take the body (user, password) with a size cap, put the password in the keeper, run the helper, revoke the handover, answer with a fixed reason only.
- Tests: `TestRedisCredentialRouteNeverEchoesSecret`, `TestRedisCredentialRouteRevokesOnFailure`, and a route walk with a planted secret. Review section 6.5 in the design note requires this.
- Dependencies: P7a, P8. Risk: HIGH (security).

**P10 Web: copy and types.**
- Files: new `lib/blackboxRedis.ts`, `lib/copy/blackboxRedisCopy.ts`, and a `blackbox.ts` type extension. State words and beginner-friendly copy for each state, the old-Redis line and the revoke text.
- Tests: vitest `redisState words cover every server state`, and a no-code-words check.
- Dependencies: P6. Risk: low. UI work, so a prototype comes first: `web/prototype/recorder-connect.html` already exists as an untracked file.

**P11 Web: the Redis section component.**
- Files: new `BlackboxRedisCollect.svelte` from the SQL component, plus the `BlackboxPanel.svelte` mount and a card in `blackboxStatus.ts`.
- Contents: the state line, the script with Copy, the address / user / password box that clears at once, Check again, and Clear. Show the password box only when the state allows it.
- Tests: component tests for each state, `password box clears after submit`, `no password in the DOM after save`.
- Dependencies: P9 and P10. Risk: medium.

**P12 Tour step and remote-server instructions.** `Tour.svelte` gets one optional step. For another server, show the script plus the one command to run there. Dependencies: P11. Risk: low.

**P13 Clear.** `POST .../redis/credential/clear` calls `clear-redis-password` through `Elev.Run`; no secret is involved, so it does not need a handover. Dependencies: P9 (same route file; can merge into P9). Risk: low.

**Graph:** P1 → P2 → P4 → P5 → P6 → P10 → P11 → P12. Then P1 → P3 → P8, P7a → P7b → P8, P7a and P8 → P9 → P11, P9 → P13.
**Parallel start:** P1, P7a.

**Test without a real Redis:** P1-P6 and P8-P9 use a fake RESP server (`newFakeServer`), `redisDial` and `deps.redisCheck`. Real checks to do on this PC: P3 (a Redis 5 reply and a Redis 6 ACL reply), P2 (a read-only user collecting), and P11 (live end-to-end).

## 3. Security notes for the Opus review
1. **The new keeper op (P7).** Check one-use, expiry, same-session only, id entropy and memory wipe. Check that no log, audit line, crash dump or error carries the secret. The existing id format is 32 hex (`handover.go:40`).
2. **Argv.** Only the handover id and the pipe name travel in argv (`handover.go:40-62` validation). No secret, no user, no environment variable.
3. **`ListenerCheck` is not sound yet.** `BACKLOG.md` SWP-1126-1 says `pidTrusted` trusts any process under Program Files, and `listener_windows.go` has never run on a live host (`RECORDER-CREDENTIALS.md:54`). The password goes to whatever holds the port, so this blocks the first live send.
4. **The `AUTH user pw` reply on a Redis before 6.** The user goes out with the password. A user name is not secret, but the old-Redis refusal in P3 must happen before the credential is sent. Verify that order in code.
5. **The status file (P4).** It sits outside the locked folder, so check that it holds no user, no secret and no path. It must be atomic and capped, and the reader must tolerate a hostile file (size, age and shape checks, as in `server.go:328-346`).
6. **The seal.** The machine key means any account on the machine can open the file. The folder ACL is the control (`RECORDER-CREDENTIALS.md:10`). Check that the ACL is set before the write (`redispassword.go:105-127`). Check that the v2 document is still atomic and capped.
7. **A user-supplied user name** (P3, P9). Validation, and that it never appears in an answer, log or audit line. The ACL script is built only from the fixed allowlist.
8. **The route walk.** A test that plants a secret and walks every `/api/blackbox/*` answer, pack and bundle for it.
9. **A bad user name with spaces or newlines** cannot break RESP framing, since bulk strings are length-prefixed (`resp.go:139-143`), but `ValidUser` is still needed for the ACL script.

## 4. Footprint
- **Per sample, in the Redis group.** `INFO` runs every sample (`redis.go:285`). One slower read (commandstats, slowlog, latency or clients) runs at most once a minute (`redis.go:137,318`), inside a 900 ms budget (`:131`).
- **New cost from this work.** The `AUTH user pw` command is sent only on connect, not every sample. `LoadCredential` runs only on a reconnect that needs a password (`redis.go:254`).
- **The sealed file** is read once per connect after NOAUTH. It is a few hundred bytes, so a v2 file is no heavier.
- **P4 status file.** The risk is a write every sample. Mitigation: write on change or hourly only, and enforce it with `TestRedisStatusWrittenOnlyOnChange`.
- **`redis-status` and the cache.** The verb costs a process start per ask. The SQL asker mitigates it with a 15 s cache (`program_sqlstatus.go:27`). Copy that. The verb reads a file and does not dial Redis, so it adds no load on Redis.
- **Rule to follow.** LOAD-NOT-DURATION: no new time cut-offs, and no back-off from a slow answer.
- **CI guard.** `budget_pergroup_test.go:98` caps the Redis group at 9,000 bytes and 130 allocations per round. P2 must keep it passing.
- **The 1% of one core figure** is not measured here. The 15 s cadence is the task statement's figure, not verified in code. The design note asks for a measured before and after (`RECORDER-CREDENTIALS.md:65`).

## 5. Open questions for the owner
1. **Redis before version 6.** Is "password only, no user" the accepted answer there (the design note's default, `:98`)?
2. **Password-less ACL user.** Keep the design note's default of a password (Q4, `:108`)?
3. **Keeper change scope.** Do you approve a new keeper operation for typed secrets (P7)? Without it the choices are the stdin path (the person types on the server) or the hash-bound file (`:12`).
4. **Status file place.** Is `<folder>\redis-status.json` outside the locked folder acceptable, given it holds only a state word and the Redis major version?
5. **Redis TLS.** Is it out of scope for this slice (`:119` says a later slice)?

**Not found:** no Redis status file or `redis-status` verb exists (grep of `cmd/` and `internal/` for both, no hit). There is also no stored-user code anywhere in `internal/bbredis`.
