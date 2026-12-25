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


## P-01 shared series fields (2026-12-22, workstream 3, branch external3/bl-1004-p01)

Base: 895ab0221 (branch external3/bl-1003-p02 with develop merged; series-lane predecessor PR 1336 in review). BL-1003 P-03 is parked on a live read; the owner said to go on to the next packet (say so in the PR).

Found on develop before building:
- BL-1172 item 11 already records plan flips: `bbsql.QHash.PlanChange` (`qPlanChange`) and `Plans` (`internal/bbsql/extras_qhash.go`), read back through `bbsql.ValidQHash`. Reused: a row with `qPlanChange` in the window sets `planSeen`/`planSeenAt` (covers a flip whose earlier plan was read before the window); `ValidQHash` guards every row the ranking reads.
- BL-812 (built 9 Dec) is recorder-side (slow statements); nothing on the read side to reuse or skip.
- The deadlock dedupe rule (one instant read twice or in two zones counts once, deadlocks and legacy health samples) is the rule of `addHealthSeries`.
- Counter key: `sqlHost.<instance>.deadlocksPerSec`, default instance `MSSQLSERVER` (`sqlInstanceLabel`, `internal/blackbox/sqlhost.go`).

Built: `blackbox_sqldeadlocks.go`, `blackbox_sqltop.go`, five fields on `bbSeriesSQL`, the marker merge in `blackbox_series.go` (plus one line in the sample loop that hands each host sample's SQL instances to the counter collector, because the reading times are not kept anywhere else), tests `blackbox_bl1004_test.go`, golden, footprint note.

Choices the packet left open: one cap of 50 covers both marker kinds (deadlocksTotal counts both) so markers stay under the MCP cap of 100; the 8 newest plans are kept when a statement has more; planSeenAt is the newest qualifying time.

## Review fixes (2026-12-22, branch external3/bl-1004-p01)

- HIGH planSeen false positives: the recorder drops a pair's row in any interval where it did not run (`bbsql` qhashSampler.Decode), so an old cached plan that ran again counted as new. Now a newly seen plan counts only with `qPlanChange` or a `qPlanCreated` inside the BL-1172 window of the previous sample: `freshPlan` exported as `bbsql.FreshPlan` and reused, not copied. TestBL1004PlanSeenNeedsAFreshPlan (failed before: the 72 h old plan gave planSeen). TestBL1004PlanSeen's flip row now carries a creation time.
- MEDIUM MCP marker cap: `capSlice` kept the oldest 100 markers, so 120 recorder notes dropped the deadlock. `bbPickMarkers` keeps deadlock, then deadlock-seen (newest first), then the rest; `markersTruncated` added to blackbox_get_events and its description (catalog digest and unravis.d.ts regenerated). TestBL1004EventsKeepDeadlockMarkersUnderTheCap (internal/mcp).
- MEDIUM REQ-024 amended, not enforced: the recorder's first cycle after a restart gives no rows (it emits no deltas), so no made-up row can appear; a window with one later sample shows that sample's real deltas. TestBL1004FirstQHashCycleAfterARestartGivesNoRows (internal/bbsql, pins existing behaviour).
- LOW deadlocksTotal counts markers: documented on the field and in REQ-010 (field name kept, the spec fixes it).
- LOW a file time suppressed every instance's counter marker: now only the instance the SQL service reads (`bbSQLFileInstance(m.Probe)`; port only = unknown = all). TestBL1004FileTimeSuppressesOnlyTheSameInstance.
- LOW a statement with only qPlanChange rows ranked with CPU 0: left out of the ranking (REQ-020 amended). TestBL1004FlipOnlyStatementIsNotRanked; TestBL1004PlanSeen's flagged statement got a next row with figures.
- LOW a byte-limited or failed SQL read said rows: it says `cut` (REQ-023/REQ-043 words: totals are lower). TestBL1004LimitedReadSaysCut.

## P-02 doors and contracts (2026-12-22, workstream 3, branch external3/bl-1004-p02)

Base: c4c949950 (external3/bl-1004-p01, P-01 in review; develop to be merged in after P-01 merges). Factory: `factory link bl-1004-sql-deadlocks-top-statements --branch external3/bl-1004-p02 --bl BL-1004 --executor external-3` (stage was already implement).

Found before building:
- P-01 already passes deadlock markers through `blackbox_get_events` (`bbPickMarkers`, `markersTruncated`) and already created `internal/mcp/blackbox_bl1004_test.go` with one test, so that file now holds 4 `func TestBL1004` (Eval 1 says 3).
- The MCP fake already has `seriesFn`; reused instead of adding `rawSeries` (no change to `blackbox_test.go`).
- `bbsql.ValidQHash` is the recording's own read-back check of the hash shape; reused for the door's re-check (no second regex).
- `bbNoteTitles` must hold only words that are in `web/src/lib/blackboxHappened.ts` (TestBLAUD081EventsWordsAreTheApps), and the web has no deadlock words yet (P-05), so the two deadlock meanings sit in `bbMarkerMeaning`'s switch, in the spec's REQ-040 words.
- capabilities.json takes its tool summaries from `internal/capabilities/docs.go` (outside the write scope); the new field names reach it through the `groups` input description of the MCP tool and the CLI `--group` usage. llms.txt did not change (the generator puts no argument text there).

Built: `BlackboxSeriesSQL` (internal/mcp/blackbox.go) with `deadlockMarkers`/`deadlockSeenMarkers` (counted from the server's markers, for the CLI line; the series tool returns no markers) and `droppedRows`; series output `sql` only for sqlDmv, sqlDmv.health, sqlDmv.qhash and only when the app sent the BL-1004 states; CLI Top statements table, state sentences, DEADLOCKS line, events meanings and a markers-cut line; schemas; contract fragment. The cut sentence uses deadlocksTotal minus deadlocksCut of deadlocksTotal, never a count of markers.

Outside the listed write scope, regenerated by the package's own command: `internal/mcp/testdata/catalog.sha256` (TestCatalogDigest -update). Edited by the brief: docs/BACKLOG.md and this folder. Not changed: outputschema.go/result.go, so unravis.d.ts carries `sql` in the tool's description, not as a typed property.

## P-02 review fixes (2026-12-22, branch external3/bl-1004-p02)

- MEDIUM counter-only wording: the server sets `counter-only` only when no deadlock marker was found and only the counter was read (internal/server/blackbox_sqldeadlocks.go, the state switch after the cut), so "Counted by SQL Server: exact times are not recorded" read as if deadlocks happened. CLI sentence, MCP series description, CLI schema (and so unravis.d.ts) now say "No deadlock counted in this range; only SQL Server's counter is read on this setting, so exact times are not recorded." Tests: TestBL1004CLIDeadlocksCutSentence (counter-only case), TestBL1004MCPEventsListsDeadlockMarkers (description). plan.md P-05 still lists the old web words for this state; the web copy should take the new sentence.
- MEDIUM Code mode typing, scope extension: `"sql": of(BlackboxSeriesSQL{})` in internal/mcp/bindings.go and `"sql": jsonType("object")` in internal/mcp/outputschema.go stableTypes (TestNarrowingOnlyNarrows refuses a narrowed field the advertised schema lacks; not added to result.go stable, so sql stays optional). unravis.d.ts now types `sql?: BlackboxSeriesSQL`. Regenerated: unravis.d.ts, catalog.sha256, adapter-contracts.golden.
- LOW an empty qPlanHash passed bbsql.ValidQHash (an older recording names no plan); the server never lists a plan without a hash (blackbox_sqltop.go skips it), so the door drops and counts such a row. TestBL1004MCPDropsMalformedRows (droppedRows 4).
- LOW untested branches: the events "markers were cut at 100" line (TestBL1004CLIEventsPrintsDeadlockMarkers, 102 markers), the counter-only sentence, and an unknown deadlock state, which now prints no Deadlocks: line instead of a bare one (TestBL1004CLIDeadlocksCutSentence).
- LOW capabilities (internal/capabilities/docs.go, outside P-02's listed scope; the finding needs it): series summary names the top statements and deadlock numbers, events summary the deadlock markers, and both MCP and CLI entries refuse "SQL statement text, object names". capabilities.json, both llms.txt and followups.golden regenerated (llms.txt stays at 210 lines).
- NIT help says "Top statements table" and "Deadlocks: line", the words the output prints (spec REQ-030 still says "TOP STATEMENTS"/"DEADLOCKS"; the output wording was kept).
- NIT `// winok: parsed as JSON` on the two golden reads.
- New assertions went into the existing TestBL1004 functions so Eval 1 and 2 counts do not grow (cmdtree stays at 3; mcp stays at 4, P-01's test included).

## P-04 BL-816 order: the D-5 split list (2026-12-25, workstream 3, branch external3/bl-1004-p04)

Base: e0662541fc59291d4b688a05c5843f853e0dcf35 (origin/develop). Factory: `factory link bl-1004-sql-deadlocks-top-statements --branch external3/bl-1004-p04 --bl BL-1004 --executor external-3` (`start` said the state already exists).

Decision: the owner answered D-5 on 2026-12-23 (cmsg_01DwkXosespyiK2P96Piv7XHVR4Cu1v4sHBBMNM1NSnRDp, page line "APPROVE A: split list (25 by total CPU, the rest by CPU per minute since cached), measured in the UK-01 read-only checks before use; falls back to B automatically if the measurement shows a real cost"; on that page B was today's list). The packet assumed option B, so the packet, spec.md (REQ-003 amended, new REQ-025, trace row) and plan.md were updated first; P-08 step 4 names the split and fallback measurement.

Found before building:
- The lint (`internal/bbsql/allowlist.go` lintStatementFrags) allows exactly one SELECT and bans UNION; it has no rule on OVER or RANK, so a window function in ORDER BY passes with no lint change. `query_plan` is banned outside the two reviewed fragments, so the window cannot tie-break on query_plan_hash; RANK (ties at place 25 all stay in the first part) is deterministic without it, and the final tie-break uses the alias `qplanhash` as before.
- `creation_time` was already read (BL-1172, q_plan_created), so no new column.
- Statement lookup is one text per sampler id (`Statement(s.ID())` in extras.go); a second text for bb:qhash would need a second id and tag.

Fallback mechanism chosen: one constant. `stmtQHash = qhashSelect + qhashOrderSplit` is sent; `stmtQHashTotalCPU = qhashSelect + qhashOrderTotalCPU` is today's statement, byte-identical (checked once against origin/develop with a throwaway test), linted by TestXQSplitFallbackIsTodaysListBL1004, not in the send policy. Falling back = change that one line, the pinned order in TestXQCandidateOrderIsPinnedBL1004, and the panel sentence (REQ-025); no owner question. Not a settings switch: a new setting needs its own CLI, MCP and Code mode doors and config plumbing in internal/blackbox (outside this packet), and nobody needs to flip it after the one measurement. Not a runtime self-measurement: the recorder sees only its own wall time, not the server CPU or sort memory the owner's "real cost" is about. The fallback rule (CPU median more than 10% and 50 ms above the fallback's, elapsed over 1 s, or a sort spill the fallback lacks) is written in docs/blackbox/BL-810-822-footprint.md before any number; the thresholds are my choice.

Built: extras_qhash.go (shared SELECT part, split order, fallback constant, Known-limits comment), two new tests in extras_qhash_test.go, the bb:qhash load note in cost_budget_test.go, BL-816-footprint.md section, BL-810-822-footprint.md measure item 2, security record "Addendum: BL-816 order" (written by the builder; independent review pending; verdict line unchanged), BACKLOG BL-1004 line.

Not measured: the statement has not run on a real SQL Server (cost and parse): not measured; measured in the UK-01 read-only checks before use (decision D-3 A).

## P-04 review findings (2026-12-25)

- The fallback is a code change, not a runtime switch: the exact sentence ("If the UK-01 measurement shows a real cost, the statement is switched back to today's list (a one-line change and a new release candidate), without asking the owner again; Deep is not turned on with the split list until the measurement passes.") is now in spec REQ-025, plan D-5 note, the packet, the security addendum's Cost paragraph, `BL-810-822-footprint.md` item 2, `BL-816-footprint.md` and the `extras_qhash.go` header and `stmtQHash` comments. No runtime switch was built.
- The real-cost thresholds in `BL-810-822-footprint.md` item 2 are labelled as set by the builder (the owner may change them); the 1 s elapsed limit applies only while the fallback's median stays under 1 s.
- The 5-minute floor is attributed to the round 4 decision page details, not to the approved page line (spec, plan, packet).
- Both full statement texts are in `docs/blackbox/BL-816-footprint.md` between two markers, written by `go test ./internal/bbsql -run TestXQStatementsInFootprintDocBL1004 -update` and pinned by the same test (it failed before the block was written).
- Addendum wording: a window sort plus the top-N sort, not "one sort". Stale "top 50 by cumulative CPU" comments in `extras_qhash.go` reworded to the split list.
