# P-03 Object name design note and the footprint doc's settled facts

Item folder: `.forge/bl-1004-sql-deadlocks-top-statements/` (spec.md, decisions.md, context.md). Run every Eval in Git Bash from the repository root (lines starting `pwsh` excepted). `$BASE` is the commit this packet branched from; the builder writes `Base: <sha>` in the first commit message (SHARED-RULES R3).

Wave W0 step 1 (docs only, parallel with P-00 and P-01). Release: rc.84. Risk: low. Model: Sonnet, medium effort; the note is then an input to a later Opus review, not a decision.

## Outcome

1. `docs/blackbox/BL-1004-object-name-design.md` states, for decision D-1, exactly what options B and C would be: the draft statement text in the repo's own style, the lint fragments or approved source each needs, the permission each needs and why `OBJECT_NAME` may come back empty on UK-01, the footprint budget, and the read-only check the owner can run to decide. Nothing in it is built.
2. `docs/blackbox/BL-810-822-footprint.md` no longer says the system_health file size is unverified: it says what Microsoft's page says, with the URL and date.

## Write scope

- `docs/blackbox/BL-1004-object-name-design.md` (new).
- `docs/blackbox/BL-810-822-footprint.md` (edit the "Source" paragraph under "Server load notes" and the last paragraph "Not measured" only).

## Must not change

Code, tests, the allowlist, `docs/BACKLOG.md`, any other docs file. The design note must not contain a working grant script or a credential.

## Changes

1. Design note sections, in this order: `## Why this is a decision` (R1 text, what is recorded today, the two grep results from `context.md`), `## Option B: procedure names from sys.dm_exec_procedure_stats` (draft statement with `TOP`, a row cap, the tag comment `/* unravis:bb:<id> */`, the new `lintApprovedFrom` entry in `internal/bbsql/allowlist.go`; what it gives: top procedures by CPU delta, no hash join, because that view has no `query_hash`), `## Option C: object of a statement through the text function` (draft with `sys.dm_exec_sql_text(sql_handle)` limited to `objectid` and `dbid` only; the lint change like `extraLintFrags` for `bb:qtext` (`internal/bbsql/allowlist.go`); the APPLY cost note from `internal/bbsql/extras_qtext.go`; why `statement_` and `_handle` bans still hold for every other statement), `## Grant check` (Microsoft: `OBJECT_NAME` returns NULL without permission on the object, needs CONNECT to the database; the Unravis login holds `CONNECT SQL`, `VIEW ANY DATABASE`, `VIEW [SERVER PERFORMANCE] STATE`; what `VIEW ANY DEFINITION` would add and that it is outside C8), `## Read-only check for the owner` (a SELECT the owner runs in SSMS while connected as the service login, or a Salt read if one exists, that shows whether `OBJECT_NAME(object_id, database_id)` is NULL for a few cached procedures; marked as run by the owner, never by an agent), `## Footprint budget` (statements added, rows, cadence, per-resource table in the style of `BL-810-822-footprint.md`, the `throttled` marker rule, the measurement command), `## What the reviewer must decide`.
2. Footprint doc fix: replace "A reviewer believes SQL Server 2022 may use much larger files, up to about 10 files of 100 MB (1 GB in all); this is UNVERIFIED" with the Microsoft statement: files are 5 MB x 4 by default and 100 MB x 10 on Standard and Enterprise editions (Use the system_health session, Microsoft Learn, updated 2026-10-19, https://learn.microsoft.com/en-us/sql/relational-databases/extended-events/use-the-system-health-session?view=sql-server-ver17). Add one sentence: the edition of the SQL Server on UK-01 is still unknown, so the hourly read is 20 MB or up to 1 GB there. Keep every other sentence.

## Proof

Read by P-00's reviewer as an input and by the owner for D-1. No test exists for a document; the Eval is file assertions.

## Depends on

Nothing. Decision D-1 is what the note informs; it does not need the answer. No merge lane (two documents). This packet is the only one that edits `docs/blackbox/BL-810-822-footprint.md`'s file-size sentence (P-09 only adds measured numbers).

## Eval

1. `test -f docs/blackbox/BL-1004-object-name-design.md` exits 0.
2. `grep -c '^## ' docs/blackbox/BL-1004-object-name-design.md` prints 7.
3. `grep -c '^## Option B\|^## Option C\|^## Grant check\|^## Read-only check for the owner\|^## Footprint budget' docs/blackbox/BL-1004-object-name-design.md` prints 5.
4. Both draft statements carry the pattern the lint demands: `grep -c 'unravis:bb:' docs/blackbox/BL-1004-object-name-design.md` is at least 2 and `grep -c 'TOP ' docs/blackbox/BL-1004-object-name-design.md` is at least 2.
5. No secrets or grants to write: `grep -ciE 'password|sysadmin|CREATE LOGIN' docs/blackbox/BL-1004-object-name-design.md` prints 0 and `grep -cE 'GRANT ' docs/blackbox/BL-1004-object-name-design.md` prints 0 (`GRANT ` is matched case-sensitively so that the required `## Grant check` heading of Eval 3 does not count, while a GRANT statement in the note still does; the Grant check section names rights in prose only; write "grant statement" never `GRANT `).
6. `grep -c 'this is UNVERIFIED' docs/blackbox/BL-810-822-footprint.md` prints 0 and `grep -c 'learn.microsoft.com/en-us/sql/relational-databases/extended-events/use-the-system-health-session' docs/blackbox/BL-810-822-footprint.md` prints 1.
7. Only the write scope changed: `git diff --name-only $BASE..HEAD | grep -vxF -e docs/blackbox/BL-1004-object-name-design.md -e docs/blackbox/BL-810-822-footprint.md | wc -l` prints 0.
8. `node tools/completeness/check.mjs --mode pr --base $BASE --head HEAD` exits 0.

## Parity

- CLI: no: design note and a doc fix, no capability changes
- MCP: no: design note and a doc fix, no capability changes
- Code mode: no: design note and a doc fix, no capability changes
