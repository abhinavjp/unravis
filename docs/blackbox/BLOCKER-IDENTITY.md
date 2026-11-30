# BL-815: root blocker identity in `bb:requests`

Status: built and tested with fake rows. NOT verified on a live SQL Server (see the last section).

## Why

A blocking chain today shows how many requests are blocked, for how long, and how many head blockers there are (`blocked`, `maxBlockMs`,
`headBlockers`). It does not say WHICH session is at the head or WHICH statement it is running, so the investigator cannot go from
"blocked for 8 s" to "this query". Root-cause scenario G1 (`ROOT-CAUSE-SCENARIOS.md`) asks for exactly two values: the head blocker's
session number and its `query_hash`.

## What is added

Two columns on the existing `bb:requests` read (`internal/bbsql/allowlist.go`, `stmtRequests`). No second statement, no new source, no
subquery, no text:

| column | stored as | meaning |
|---|---|---|
| `head_spid` | `headSessionId` (number, 1 to 32767) | session number of the head blocker |
| `head_qhash` | `headQueryHash` (`0x` plus 16 hex digits) | `query_hash` of the statement that session is running now |

Both are `omitempty` in the sample file, so a group with no head-blocked request writes exactly the line it wrote before.

### Exact meaning

Per wait-type group (the row `bb:requests` already produces): the head blocker that directly blocks the request with the LONGEST wait
among the requests directly blocked by a head blocker. A head blocker is a session that blocks others and is itself not blocked
(`blocking_session_id = 0` or no running request). Ties on wait time go to the higher session number. Requests blocked by a session in
the middle of a chain are not candidates for the pair (they are still counted in `blocked` and `maxBlockMs`, as before). For A waits on
B waits on C, A's wait contributes no identity to its group; the existing `head_blockers` count follows the same direct-blocker rule.

The hash identifies the blocker's current statement, not necessarily the statement that took the lock. A session can run an UPDATE in
an open transaction, keep its locks, and move on to another statement. The hash is a pointer, not proof of what took the lock.

With MARS (multiple active result sets), the self-join can match several active requests of one blocker session. This can inflate `tasks`
and `blocked` counts (a pre-BL-815 limitation), and can select a sibling request's hash. This is rare.

### How the pair stays one blocker

The statement packs one key per candidate request: `wait_time` (4 bytes) + `blocking_session_id` (4 bytes) + the blocker's own
`query_hash` (8 bytes, all zero when it has none). It takes ONE `MAX` of that key and unpacks the session from bytes 5 to 8 and the hash
from bytes 9 to 16. Both columns read the same `MAX`, so a session can never be paired with another session's hash.
`TestRequestsBlockerIdentityCost` asserts the two key expressions are identical and the offsets are 5/4 and 9/8.

### A blocker with no running statement

A sleeping session holding an open transaction has no row in `sys.dm_exec_requests`, so there is no hash. The key carries the all-zero
hash; Decode turns it into "unknown" (the field is absent). The session number is still recorded. This is the usual uncommitted-transaction
case, and the session number is the useful part there.

### Validation (writer and reader share it)

`bbsql.ValidRequests` is the single check. The writer's decode (`normalizeHeadBlocker`) and the reader (`internal/blackbox/sqlsamples.go`)
both call it:

- session number nil, or 1 to 32767 (`session_id` is a smallint);
- hash nil, or the strict `0x` plus 16 hex digits (the same `qHashRe` `bb:qhash` uses); never the all-zero hash (that is stored as nil);
- a hash without a session number is refused (they come from one packed value);
- a bad value makes the whole sample a fixed error (`bbsql: invalid head blocker identity`); no row content ever enters an error.

The raw `session_id`, `blocking_session_id` and `query_hash` columns are still unknown columns and are still refused. Only the two
aliased columns are mapped.

## Backward compatibility

- Old recordings (no keys): read as unknown, not zero, not an error (`TestDecodeSQLLineRequestsHeadBlockerIdentity`,
  `TestRequestsHeadBlockerFileRoundTrip`).
- The sample line version stays 1.
- An OLDER reader built before BL-815 rejects the new keys as unknown fields and skips those `bb:requests` lines as damaged. During a
  mixed-version rollout with the recorder updated but the app still old, those lines are not shown until the app is updated. Update the
  app first, then the recorder. Lines without the new keys still read.

## Footprint budget

| resource | budget | basis |
|---|---|---|
| SQL statements | +0 (still one `bb:requests` read per 15 s) | `TestRequestsBlockerIdentityCost`: one SELECT, one source `sys.dm_exec_requests`, no `;`, no CTE or APPLY |
| SQL load | same self-join, same GROUP BY and ORDER BY; two more aggregates over rows it already visits | `loadRequestsBlocker` in `cost_budget_test.go` |
| Rows | unchanged: TOP 257 fetched, 256 kept | `CapRequests`, `statementCap`, `TestRequestsHeadBlockerRowCap` |
| Text | none: one `varchar(18)` hash, one smallint-range number | column list pinned to eight columns |
| Recorder CPU | under 1% of one core: at-cap tick CPU measured against a 150 ms per-tick budget (1% of a core over 15 s) | `TestSQLBudgetAtCapPayload` |
| Memory | no state kept; decode is per-tick and stateless | `TestSQLBudgetWorkingSet` and its 10 MB growth cap, unchanged |
| Disk | at most 59 bytes a row at maximum width (60 allowed), 15 KB a line at the 256-row cap; typical rows add 0 (no blocker, keys omitted) | `budgetBlockerIdentityRowBytes` |
| IO | one append per tick, as before | unchanged |

Measured at maximum width (60-character wait type, every number at its maximum, a blocker on every one of 256 rows, which cannot happen
live): largest line 68,157 bytes against the new bound of 65,536 + 256 x 60 = 80,896. The old 64 KiB line bound was raised by exactly the
identity's worst case (`budgetAtCapMaxLineCap`); the 128 KiB per-tick bound, the 150 ms CPU bound and the row caps are unchanged. This
changes a budget constant in `budget_test.go` on purpose and it is the one place a reviewer should look.

Before and after numbers on BG-SRV-UK-01 (the live recorder CPU and the statement's real cost on the server) are NOT measured: see below.

## Record even when saturated

The SQL service tier has no host-load skip: nothing in `internal/bbsql` reads host load to skip or widen a read (checked by search; the
rule is also stated in `LOAD-NOT-DURATION.md`). This change adds no skip. When the service cannot answer, the markers that already exist
apply and none is added:

- the BL-811 closed failure reason (`connect`, `tls`, `login`, `timeout`, `query`, `other`) in `status.json` and `sql-status`;
- the back-off and AutoOff state in `status.json`;
- a missing sample (`rows` null; never an empty array and never a zero), which the timeline shows as "no reading".

The closed `throttled` reason set is not widened and no new event kind is added. A slow answer is never a failure
(`LOAD-NOT-DURATION.md`; BL-812 and BL-813 own the runner side and are not duplicated here).

## Tests (all fake data)

- `internal/bbsql/requests_blocker_test.go`: decode of the pair, `[]byte` hash, NULL and mixed replies, absent columns (old shape),
  zero hash to unknown, bad identities, closed alias set, `ValidRequests` table, row cap, file round trip and old-format row.
- `internal/bbsql/cost_budget_test.go`: `TestRequestsBlockerIdentityCost` (single statement, cap, eight columns, one source, one shared key,
  load note, per-row byte bound). `TestEveryAllowlistedStatementStatesItsLoad` still runs over `bb:requests`: its xml check now covers
  the `loadRequestsBlocker` note as well as the plain DMV note (one condition widened, nothing weakened); the second existing test is untouched.
- `internal/bbsql/output_test.go`, `requests_test.go`: the "numbers only" and "no `query`/`session` key" gates are kept; the exemption is
  exactly `Requests.HeadSessionID` (`*uint32`) and `Requests.HeadQueryHash` (`*string`), and the one key `headQueryHash`.
- `internal/blackbox/sqlsamples_test.go`: the reader on old lines, new lines and bad identities.

## NOT live-verified

The T-SQL has only passed the init-time allowlist lint and unit tests with fake rows. Nothing has run on a SQL Server. Before ticking BL-815
on BG-SRV-UK-01:

1. The statement runs without error on SQL Server 2022 (`sql-status` healthy, a `bb:requests` line is written).
2. The conversions behave as designed: `smallint` to `binary(4)` (sign and left padding), `int` wait time to `binary(4)` ordering under
   `MAX` for non-negative values, `varbinary` concatenation, `SUBSTRING` of the key, `CONVERT(varchar(18), ..., 1)` on a substring
   (must give `0x` plus 16 uppercase hex digits), and `CAST` back to `int`.
3. With a real blocker (an open transaction holding a lock, a second session waiting): the recorded `headSessionId` is the blocker's
   session and `headQueryHash` matches `query_hash` of the blocker's statement in `sys.dm_exec_requests` and in `bb:qhash`.
4. A sleeping blocker (open transaction, no running statement) records the session and no hash.
5. The before and after cost of the read on the live server, and the recorder's own CPU, are recorded with the usual before and after
   numbers.
6. The timeline or investigation view does not yet show this identity: no UI was changed. A hash alone is shown to the investigator only
   once a UI item (with prototype and approval) is made. The server side (`internal/server/blackbox_sqlseries.go`) reads `Requests` only
   to sum `tasks`, `blocked`, `headBlockers`, `maxWaitMs` and `maxBlockMs` into numeric series, so the two new fields are RECORDED, not
   surfaced: no API response or web client carries them yet, and no server test has a fixture with an identity.
7. Blast radius of a bad statement on the live server. If the new columns make the `bb:requests` read fail (a T-SQL error), or a
   returned value fails `ValidRequests`, `Runner.tick` returns through `r.fail`. That ends the whole tick (samplers after `bb:requests`
   do not run that tick), counts one service-wide failure (`State.OnFailure`), doubles the back-off interval, drops the connection, and
   after `AutoOffFailures` (10) consecutive failed ticks latches `AutoOff` for the WHOLE SQL recorder until the owner re-enables it.
   This is how every sampler already behaves, but this change edits the one statement that was working, so an untested T-SQL mistake
   can switch off all SQL recording on BG-SRV-UK-01. Check `sql-status` right after installing, before leaving it unattended.
   A possible fallback to the previous statement after a statement error is not built; it needs a visible marker and an owner decision.
