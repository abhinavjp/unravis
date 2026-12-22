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
