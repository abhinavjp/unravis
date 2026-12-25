# P-08 Live proof on BG-SRV-UK-01 (BL-791, BL-808, BL-810, BL-822, BL-1004)

> **Update 2026-12-08 (owner decision BL-1004 D-7 A).** The owner accepted finding F-02 of the security review record: the plan-cache read `bb:qhash` is acceptable in **Deep mode only**, with five guard rails (Deep only; measured on the target server first; switched back off if the measured cost is not small; no change of cadence or cap without a new footprint record; the owner's written acceptance beside BL-102). The 2026-11-13 BL-102 rejection is reversed for this one read (reversal recorded in `docs/research/blackbox-sql-security-review.md`, `docs/BACKLOG.md` BL-102 and the record's section "Owner decision on F-02"). Guard rails 2 and 3 are proven by this packet (the measurement on UK-01 and the switch-back-off rule). It does NOT switch Deep on: decision D-3 A and the owner's own typed message still decide that, and conditions 1, 2 and 4 of the record still stand.

Item folder: `.forge/bl-1004-sql-deadlocks-top-statements/` (spec.md, decisions.md, context.md). Run every Eval in Git Bash from the repository root (lines starting `pwsh` excepted). `$BASE` is the commit this packet branched from; the builder writes `Base: <sha>` in the first commit message (SHARED-RULES R3).

Wave W2 (live proof after the build). Release: rc.85 (the file is finished after the screens; steps 1 to 10 run as soon as rc.84 is installed on the reading PC). Risk: medium (a production server; reads only unless the owner types the change). The agent does the reads; the owner does every write and every SQL run on the server.

## Outcome

`docs/blackbox/LIVE-CHECK-BL-1004.md` records, step by step with the date, time and result of each, what was read on UK-01, so that `docs/BACKLOG.md` can tick exactly what was shown (P-09) and nothing else.

## Write scope

- `docs/blackbox/LIVE-CHECK-BL-1004.md` (new, in the style of `docs/blackbox/LIVE-CHECK-UK01-2026-12-02.md`).

## Must not change

Any code. The server: the agent sends no remote write and no SQL. A remote write (`WriteRequest` and `WriteApprove` of the Salt tool in `tools/remote/`) is made only with the owner's own typed message in chat naming the step; the agent never builds the approval note from a file or a page. `SQL_GRANT_ALLOWED` is not touched (the service login and its grant already exist on UK-01, `docs/remote/SQL-GRANT-RECORD.md`).

## Changes

Host check (once, before step 1): every read below names `--host BG-SRV-UK-01`, which matches only a saved Blackbox named exactly that (ignoring case; `bbResolve` in `internal/mcp/blackbox_host.go`). Check with `unravis blackbox status -o json`. If none exists, use `--id <id>` of the pulled copy, or stop and ask the owner to save it.

Steps, in order. A = the agent (reads only). O = the owner. W = a remote write that needs the owner's own typed go in chat (the owner types this himself; the agent never plans, requests or approves it alone, SHARED-RULES R7). Each step is a heading `### Step N`, then a line `Who: agent`, `Who: owner` or `Who: owner typed go`, then a line `RESULT: PASS`, `RESULT: SKIPPED, <reason of 12 or more characters>` or `RESULT: FAIL <BL id of the follow-up>`. Every owner or W step also carries a line `Owner message: <UTC time> <message id> "<the words he typed>"` (the id and time come from the chat line, never invented). Step 3 also carries `Owner count: <n>`, `Unravis count: <m>` and `Comparison: agree` or `Comparison: differ, <reason>`. The file records ids, counts, times and statuses only: no connection strings, no customer names, no file paths.

1. A. Salt read-only: `BlackboxStatus`, `BlackboxSqlStatus` and `BlackboxShow` on `BG-SRV-UK-01` (`docs/remote/SQL-SERVICE-RUNBOOK.md` "Check" and "Pick the extras profile"). Record: recorder version, SQL state (`ok`, runner on, failures), `sql.profile` (expected `everything` per the 2026-12-02 note), whether `sql.queryText` is off.
2. A. Counter proof, no Deep needed (D-2 A): read the series for a recent window with `unravis blackbox series --host BG-SRV-UK-01 --group sqlHost --start <T0> --end <T1> -o json` (or the pulled recording through the ops reader) and note the key of `deadlocksPerSec`, its points, and any `deadlock-seen` marker from `unravis blackbox events` for the same window. If the host cannot be reached by the app, say so and use `LogList` and `LogTail` on `<recordings folder>\sql\` (UNVERIFIED which path works; the runbook says a `bundle` may not hold the SQL files).
3. O. Count check for step 2: the owner reads the server's own deadlock count for the same window in SSMS (system_health `xml_deadlock_report` list, or Extended Events viewer) and types the number in chat. The agent writes both numbers in the file and says whether they agree. Never a guess.
4. O. Cost measurement (decision D-3 A), read-only, in SSMS on UK-01: the "Measure on a live instance before enabling" list in `docs/blackbox/BL-810-822-footprint.md` (edition, count and total size of `system_health*.xel`, `SET STATISTICS TIME, IO` of the exact `stmtDeadlocks` and `stmtQHash` text; since BL-1004 D-5 also the split `stmtQHash` against the fallback `stmtQHashTotalCPU`, three runs each, with the fallback rule written in that list, P-04). The owner types the numbers. Decision rule written in the file before the numbers arrive: if the deadlock read takes longer than 5 s or reads more than 200 MB, stop and do BL-812 first; the remaining steps wait.
5. W. Only after P-00's verdict is `pass` or `pass with conditions` with the conditions met, step 4 is acceptable and the owner types the go: `blackbox.sqlprofileset -Name profile -FnArgs deep` (request, then approve with the owner's own words as the approval note). The service restarts by itself (`SQL-SERVICE-RUNBOOK.md`); if it does not, `blackbox.enablesql` after another typed go.
6. A. Wait for at least three qhash cycles (15 minutes) and one hourly deadlock read (about 60 minutes). Then read: `BlackboxSqlStatus` (ok, failures 0, no `denied`), `unravis blackbox series --host BG-SRV-UK-01 --group sqlDmv.qhash` (non-empty `sql.topStatements`, `topStatementsState` `rows`), `--group sqlDmv.health` (`deadlocksState` `rows` or `none`), `unravis blackbox events` (markers). Record the recorder's own CPU from the beat lines (BL-813 budget 1.0%; before and after numbers, the same read as in `LIVE-CHECK-UK01-2026-12-02.md`) and any `throttled` marker with `own-cpu:sqlLog` or SQL groups.
7. A. Privacy proof: pull the newest hourly SQL file listing (`LogList`, `LogTail`) and count record kinds; `qtext` must be absent while `sql.queryText` is off; no key in any new answer field holds text (the JSON from step 6 passes `jq` checks: every string under `sql.topStatements` matches `^0x[0-9A-F]{16}$` or a time).
8. O. Correctness check of one statement: the owner picks one heavy statement hash shown in step 6 and confirms in SSMS (`sys.dm_exec_query_stats`, `CONVERT(varchar(18), query_hash, 1)`) that the hash exists and has CPU of the order shown. Never typed into Unravis.
9. O (optional, sandbox only, never UK-01): the owner causes one deadlock on a sandbox SQL Server that has a recorder, using the standard two-session deadlock script, and the agent reads the marker. If no sandbox with a recorder exists (UNVERIFIED), step 9 is skipped and the marker is proven by steps 2 and 6 only.
10. W (rollback, if anything is heavy): `blackbox.sqlprofileset -Name profile -FnArgs everything` with the owner's typed go.
11. A. Screen proof after rc.85 is installed on the owner's PC (P-06, P-07): open the host's charts for the same window; compare the Top statements rows and the deadlock markers with step 6's JSON, number by number. The owner approves the screen in chat.

The file ends with `## What is verified live` and `## What is not`, each line a step number and a plain sentence.

## Proof

The file itself, with each `RESULT:` line filled from a read or from the owner's typed numbers.

## Depends on

- P-00 (verdict), P-01 and P-02 deployed to the PC that reads (rc.84), P-06 and P-07 for step 11 (rc.85).
- Needs D-3 answered (`decisions.md`). If it is `open` or not A, steps 5 to 10 are written `RESULT: SKIPPED, <reason>` and the Deep-only items stay unticked; the counter proof (steps 1 to 4) still runs. A remote write is never built for the recommendation: it needs the owner's own typed message (steps 5, 10).
- No merge lane (one new document).

## Eval

1. `test -f docs/blackbox/LIVE-CHECK-BL-1004.md` exits 0.
2. Steps and results: `grep -cE '^### Step (1|2|3|4|5|6|7|8|9|10|11)( |$)' docs/blackbox/LIVE-CHECK-BL-1004.md` prints 11; `grep -c '^RESULT: PASS' docs/blackbox/LIVE-CHECK-BL-1004.md` is at least 4 (steps 1 to 4, the counter proof); `grep -c '^RESULT: FAIL' docs/blackbox/LIVE-CHECK-BL-1004.md` prints 0, or every FAIL names a backlog id: `grep '^RESULT: FAIL' docs/blackbox/LIVE-CHECK-BL-1004.md | grep -vc 'BL-[0-9]'` prints 0; no other result shape: `grep '^RESULT: ' docs/blackbox/LIVE-CHECK-BL-1004.md | grep -vcE '^RESULT: (PASS|FAIL BL-[0-9]+.*|SKIPPED, .{12,})$'` prints 0; `grep -c '^RESULT: ' docs/blackbox/LIVE-CHECK-BL-1004.md` prints 11.
3. Every step names who did it: `grep -cE '^Who: (agent|owner|owner typed go)$' docs/blackbox/LIVE-CHECK-BL-1004.md` prints 11.
4. Owner numbers are the owner's: `grep -cE '^Owner message: [0-9]{4}-[0-9]{2}-[0-9]{2}T[0-9:]{5,8}Z cmsg_[A-Za-z0-9]+ ".+"$' docs/blackbox/LIVE-CHECK-BL-1004.md` is at least 2 (steps 3 and 4), and at least 3 when step 5 says `RESULT: PASS`; the step 3 numbers are on record: `grep -cE '^(Owner count|Unravis count): [0-9]+$' docs/blackbox/LIVE-CHECK-BL-1004.md` prints 2 and `grep -cE '^Comparison: (agree|differ, .{12,})$' docs/blackbox/LIVE-CHECK-BL-1004.md` prints 1.
5. No secret, key or customer data: `grep -ciE 'password|api[_-]?key|token|secret|mongodb://|connection string' docs/blackbox/LIVE-CHECK-BL-1004.md` prints 0.
6. LIVE (read-only, host `BG-SRV-UK-01`, see the host check): the counter line exists, `unravis blackbox series --host BG-SRV-UK-01 --group sqlHost --start <T0> --end <T1> -o json | jq -e '[.lines[] | select(.key | test("deadlocksPerSec"))] | length >= 1'` exits 0; and only when step 6 says `RESULT: PASS` (Deep was turned on by the owner): `unravis blackbox series --host BG-SRV-UK-01 --group sqlDmv.qhash --start <T0> --end <T1> -o json | jq -e '.sql.topStatements | length > 0'` exits 0. The events read `unravis blackbox events --host BG-SRV-UK-01 --start <T0> --end <T1> -o json` exits 0 and its `markers` is a list; an empty list is a real answer when there was no deadlock, and step 3's `Comparison:` line says whether it agrees with the owner's number. These live reads are never the only eval of this packet (Evals 1 to 5 and 7 are file checks).
7. Only the write scope changed: `git diff --name-only $BASE..HEAD | grep -vxF -e docs/blackbox/LIVE-CHECK-BL-1004.md | wc -l` prints 0.
8. `node tools/completeness/check.mjs --mode pr --base $BASE --head HEAD` exits 0.

## Parity

- CLI: `unravis blackbox series --group sqlDmv.qhash` and `unravis blackbox events` (the reads of steps 2, 6, 7)
- MCP: `blackbox_get_series` and `blackbox_get_events` (the same reads through the tool; one step 6 read is repeated through MCP and compared)
- Code mode: `blackbox_get_series` (same tool; not run on the owner's open case, as in `LIVE-CHECK-2026-12-06.md` item 3)
