# BL-1004 build notes

## P-03 object-name design note and footprint fix (2026-12-22, workstream 3, branch `external3/bl-1004-p03`)

Base: d0bb45c29e6366b79ad99241f08ac39ebf68c8ee (origin/develop).

Factory: `start` refused ("State already exists"), so the existing item was reused: `factory link bl-1004-sql-deadlocks-top-statements --branch external3/bl-1004-p03 --bl BL-1004 --executor external-3`, then `factory advance` (plan -> implement; plan-complete had passed).

Found on develop before writing:
- No object name is recorded anywhere in the recorder (`grep` over non-test `internal/bbsql/*.go` hits only `extras_deadlocks.go:38` and `extras_perfctr.go:7,42`). The only `OBJECT_NAME(` in non-test Go is `internal/dbhealth/sql.go:153`, the separate database health check.
- Since grooming: BL-812 built (2026-12-09, slow read is a `slowReads` marker, not a failure); PR #1176 (2026-12-17) lets Heaviest queries (`qhash`) be ticked outside Deep with a load warning; BL-1172 added `qPlanChange`/`qPlans` to `bb:qhash`. None of them records object names, so the design note was still owed; nothing of P-03 existed.
- The security review record already settles the file size (F-09) and sets conditions for D-1 B or C (ruling (b), condition 6, F-03).

Done:
- `docs/blackbox/BL-1004-object-name-design.md` (new): the seven sections the packet asks for. Draft statements for B (`bb:procstats`) and C (`bb:qobject`) were checked against the real `lintStatementFrags` with a throwaway test that was deleted (results written in the note).
- `docs/blackbox/BL-810-822-footprint.md`: the UNVERIFIED file-size sentence replaced by Microsoft's statement with URL and date, plus the UK-01 edition sentence; one clause added to "Not measured". Every other sentence kept.

Not done, on purpose:
- No code, test, allowlist or BACKLOG.md change (the packet's Must not change). The common brief's BACKLOG append is skipped because the packet forbids editing `docs/BACKLOG.md` and a docs-only packet has no Go test to name.
- The footprint doc's "Known risk" bullet still says BL-812 "was left alone on purpose"; BL-812 is built now. That bullet is outside P-03's write scope (P-09 or a later footprint edit should update it).

Eval conflict: Eval 3 needs the heading `## Grant check`, and Eval 5 (`grep -ciE '...|GRANT |...'`) matches that heading case-insensitively, so Eval 5 prints 1 (the heading only), never 0.

## P-03 review fixes (2026-12-22)

Checked against Microsoft Learn: `sys.dm_exec_procedure_stats` (updated 2026-11-09: `sql_handle` "can be used to correlate with queries in sys.dm_exec_query_stats that were executed from within this stored procedure"), `sys.dm_exec_query_stats` (2026-11-02, `plan_handle`), `sys.dm_exec_plan_attributes` (2026-07-20: `objectid`, `dbid`; for Adhoc/Prepared plans `objectid` is a hash of the batch text), `sys.dm_exec_cached_plans` (2026-09-21: `objtype`, permissions), MSSQLSERVER_916 (2023-02-28).

- Design note: the "only link" and "no shared key" claims withdrawn; option D (plan handle and plan attributes join, `bb:qmodule`) added as a `###` subsection of option C, so Eval 2 still counts 7 `## ` headings. The C draft now groups by statement code, dbid and objectid (the MIN pairing and the DISTINCT count were wrong). `USE master;` added before `EXECUTE AS LOGIN`. The note now says B, C and D all write object names into the recording and need the owner's go.
- Throwaway lint test (deleted, nothing committed): D draft accepted with its fragment, refused without (`_handle`); the `procedure_stats` variant the same; a `bb:qmodule` text selecting `qs.sql_handle` refused even with the fragment; one selecting `OBJECT_DEFINITION` accepted (F-03 still needed); corrected C accepted with fragment, refused without (`sql_text`).
- decisions.md D-1: rows B and C no longer say a name cannot be matched / C is the only way; a Fact paragraph names both matching ways. Recommendation and Status unchanged. Not changed: row C still says "every 5 minutes" while the note's C draft runs hourly.
- Packet Eval 5 split: `password|sysadmin|CREATE LOGIN` case-insensitive, `GRANT ` case-sensitive, so the required `## Grant check` heading no longer counts while a GRANT statement still does. Evals 1-6 pass. Eval 7 with `$BASE` = d0bb45c2 prints 108, all from the develop merge (d29732559); against the merge base with origin/develop only `.forge` files of this item differ besides the two docs.
