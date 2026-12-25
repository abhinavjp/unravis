# CLI, MCP and Code Mode gap audit (Unravis and Blackbox): triaged, groomed, MoSCoW, phased

Date: 2026-12-10 (audit), triage and phasing added the same evening at nachi's request ("triage and groom them too, add MoSCoW, add into specific phases"). Read-only audit of `origin/develop` at `c2467bbff`, with the web sources under `web/src`. Nothing was built or run; every verdict is "per the code". Rule from nachi: everything gets a CLI equivalent, and done means CLI, MCP, Code Mode, guide, tooltips, help and What's new ship with the item.

Successor of `docs/research/ui-parity-gaps.md` (3 Dec, route level, stale). A visual explorer with filters (value, size, MoSCoW, phase, rc, area, missing surface) sits next to this file: `cli-parity-gap-explorer.html` (double click, the data is inside). The five judgement calls were decided overnight on the recommended answers (section "Decisions made"); the wizard round `docs/releases/parity-gaps-round.json` is kept so nachi can overrule any of them.

## Result

1. **66 open gaps** (59 screen has it and a door lacks it, 5 a door has it and the screen lacks it, 2 stale lists); 2 more are closed on purpose (secrets, trust).
2. **MoSCoW: 13 Must, 31 Should, 16 Could, 6 Won't this round.** Must means it answers "when, where and why was it slow" or its absence gives a false or missing answer; value 5 gaps are all Must.
3. **12 phases, rc.89 to rc.100**, four or five main items each (small riders aside), about 12 to 16 builder-hours a phase on the RC87 sizing (S 1 h, M 3 h, L 6 h). The nine Must phases come first; Could items are last; 6 Won't items are not scheduled.
4. **27 gaps had no backlog item and now have real numbers BL-1047 to BL-1073**, added to `docs/BACKLOG.md`; the others keep their existing BL or point at the parent wave (BL-610, BL-990, BL-950 to BL-956).
5. **Five judgement calls were decided overnight** (nachi asleep, all reversible, recommended answers adopted): phase numbering against the RC87 plan, writes after the audit line, statement text (qtext), suspect rules into Go, and the TLS screens. See "Decisions made"; he can overrule any of them in the wizard round.

## Built so far

Status as of 2026-12-14 on `origin/develop` (contract 22). "Built" means merged with CLI, tool, Code Mode, help and What's new; the live-data check and the BACKLOG tick are tracked per item in `docs/BACKLOG.md`.

| Gap | State | Merged PRs | Notes |
|---|---|---|---|
| GAP-01, GAP-02, GAP-03, GAP-04, GAP-12 | Built | #910 (rc.89 packs), #926 (BL-1047, impact as default sort) | compare ranking and fields, series groups, source coverage, patterns |
| GAP-34 | Built | #916 | worked examples on every command, description on every tool input |
| GAP-05 | Built | #1013 | `ops blackbox` and `ops coverage` read the SQL service files |
| GAP-06 | Built | #1014, #1031 | slow commands, latency spikes and Mongo operations as rows; #1031 puts the names through fixed lists (privacy review) |
| GAP-07 | Built | #1007 | `cases lanes` with a reason per empty lane |
| GAP-08 | Built | #1010 | `audit call-trace` and `audit_get_call_trace` |
| GAP-09 | Built | #1018 | suspect rules in Go behind POST /api/cases/{id}/suspects |
| GAP-10 | Built | #1033, #1035 | SQL extras decoded and served on every door |
| GAP-11 | Built | #1021 | `cases tracing\|suspects\|timeline`, tool `cases_timeline` |
| GAP-14, GAP-15, GAP-16 | Built | #1034 | load correlation, request pages by state and order, breakdown by hour and size |
| GAP-17 | Built | #1027 | `blackbox facts` |
| GAP-18 | Built | #1032 | free-space history per drive in `blackbox series` |
| GAP-28 | Slice built | #1016 | `servers pull`, `pulls`, `pull-status`, `pull-discard`; review fixes in open #1029; the screen fetch part is not done |
| GAP-19, GAP-20, GAP-21 | Built | #1037 | daily, hour and endpoint reads, operation table, activity filters, stall minutes |
| GAP-31 | Built | #1043 | `blackbox status` shows the recorder service of this PC |
| GAP-32 | Built | #1046 | `cases show --section` (source tags, imported files, environment names, sampler) |
| GAP-33 | Built | #1047 | `cases health` and `cases verify`, tool `cases_health` (contract 20); starting a health run or a file check stays in the app |
| GAP-37 | Built | #1051 | `servers test` and `servers audit-verify`, tool `servers_check` (contract 21); the Audit log Check button is UI (REACH-12), not built |
| GAP-56 | Built | #1054 | `update status` and `update check`, tool `update_status` (contract 22); the offline check of a server without the app stays `unravis.exe --check-update` |
| GAP-35 | Built | #1056 | the guide routes every tool and names what has no door; `MCP.md` count kept equal to the catalog by a test; llms.txt shows optional filter members |
| GAP-13, GAP-23, GAP-24, GAP-30 | Built | #1049 | `hosts list`, `cases resource`, `blackbox diagnostics`; coverage lists redis, mongo and iis_log with a reason (contract 23); #1049 review: ship |
| GAP-25 | Built | #1060 | `sources scan`, tool `discover_scan`; hardening of the scan lifecycle and wording from the Opus review is a follow-up PR |
| GAP-22 | Not built | none | counted ERRORLOG lines are already readable as `blackbox series --group sqlLog`; discrete rows need a server change in `bbRowsAnswer` |
| GAP-36 | Not built | none | help notes and glossary terms are screen work (web/src and a rebuilt dist) and wait for a first-time-reader review |

Phase state (14 Dec): P5 done except GAP-22; P1 done, P2 done, P3 done except GAP-45 (TLS screens, a UI item that needs its approved prototype), P4 done, P7 has the GAP-28 slice only, P8 done except GAP-36 (help notes and glossary, screen work). P5, P6, P9 and the Could phases are not started.

## Remainder and owners (14 Dec 2026)

Everything below is not built on purpose. Each line has an owner and what it waits for; none of it is waiting on the builders.

| What | Why not built | Owner | Waits for |
|---|---|---|---|
| GAP-45 TLS fields on the Redis and Mongo connect screens | UI: needs an approved prototype (prototype pipeline) | nachi approves the prototype; the build thread builds | a prototype run through the pipeline, then nachi |
| GAP-36 help notes and glossary terms on analysis screens; chart picker names for the SQL, Redis and Mongo groups; the "Server facts" status card; the Audit log Check button (REACH-12); SlowCallScreen help note (BL-1121); Blackbox row list and chart drawing (BL-1120) | all are web/src screen work | build thread, after a first-time-reader review or an approved prototype | the prototype pipeline |
| Screen calls the Go suspect rules (GAP-09 follow-up) | refactor of a screen's own logic; the screen still uses its TypeScript copy, a parity test keeps them equal | build thread | UI fidelity gate re-run |
| GAP-22 discrete SQL ERRORLOG rows | needs a server change in `bbRowsAnswer` | backlog thread (BL-1059) | a slot in a phase |
| GAP-26, GAP-43, GAP-44 writes (case create, import, source add/edit/remove), GAP-28 rest (fetch one pulled file, keep-current), GAP-39, 42, 48 (recorder settings, history, rollback), GAP-47, 38, 27 (live SQL and Mongo lanes) | writes and live reads each need the audit line (built for pull) plus an Opus review per item; GAP-27 is the riskiest read | backlog thread, phases P6 to P9 | one item at a time, Opus review first |
| GAP-40 SQL statement text (qtext) | Won't this round: person-only if ever shown (decision D3) | nachi | first live use of the SQL recorder |
| Could items GAP-29, 41, 46, 49 to 55, 57 to 61 and Won't items GAP-62 to 66 | rated Could or Won't | backlog thread | capacity |
| Live proof for every built item | no live data on this PC for most (no case, no SQL admin rights, UK-01 untouched) | nachi / the thread with UK-01 access | UK-01 admin rights; BL-1046 children stay unticked until then |

Reviews: the Opus security reviews of #1016, #1014, #1033/#1035, #1046/#1047/#1051/#1054 and #1049/#1060 all gave "ship"; their low findings are fixed in #1029, #1031, #1040, #1059 and one follow-up for #1049/#1060.

## Phase plan

One phase is one rc. Main items run three at a time; riders are small (1 h) items that share files with a main item. Hours are builder-hours on the RC87 sizing (S 1, M 3, L 6). Every item carries its doors and words inside it (BL-1030) and its What's new note (BL-1029); the rc is never held for pictures.

**Prerequisite for every write.** The hash-chained operations audit line (OPS-09, BL-610) opens P6 and needs its Opus security review; no write (import, case create, source add, pull, settings save) ships before it.

**Numbering caveat.** `docs/releases/RC87-PLAN.md` already puts SQL depth and old Mongo servers in rc.89 and reach and convenience in rc.90. Decision D1 (made overnight) starts parity at rc.89, so those two phases move behind the nine Must phases. Changing it is cheap: only the rc numbers shift, no item changes.

| Phase | rc | Theme | Main items | Hours | Why this order | Status |
|---|---|---|---|---|---|---|
| P1 | rc.89 | The first screens get doors, and the remote reader sees SQL | GAP-01 (M1h), GAP-02 (M1h), GAP-03 (M3h), GAP-04 (M3h), GAP-05 (M3h), GAP-12 (S1h), GAP-34 (M1h) | 13 | Fixes what an AI sees first: the answer fields and the ranking of the main comparison, Patterns, and the recorder groups it is refused today. | Built (#910, #916, #926, #1013) |
| P2 | rc.90 | The investigation timeline in Go | GAP-07 (M3h), GAP-09 (M3h), GAP-11 (M6h), GAP-17 (S1h), GAP-18 (S1h) | 14 | Lanes with reasons, then the suspect rules in Go, then the timeline door: one chain, because each step feeds the next. | Built (#1007, #1018, #1021, #1027, #1032) |
| P3 | rc.91 | SQL depth readable, slow calls, TLS on the screens | GAP-06 (M3h), GAP-08 (M3h), GAP-10 (M6h), GAP-45 (M3h) | 15 | Makes recorded SQL extras and Redis/Mongo rows readable, opens one slow call across sources, and ends the TLS dead end on the Connect screens. | Built except GAP-45 (TLS screens, needs the approved prototype) |
| P4 | rc.92 | Day, hour, request and breakdown reads | GAP-14 (S1h), GAP-15 (S1h), GAP-16 (S1h), GAP-19 (S3h), GAP-20 (S3h), GAP-21 (S3h) | 12 | The shape of slowness over days and hours, stuck requests, and the operation view. | Built (#1034, #1037) |
| P5 | rc.93 | Remote trust: diagnostics, coverage, case resource, find files | GAP-13 (S1h), GAP-22 (S3h), GAP-23 (S3h), GAP-24 (S3h), GAP-25 (S3h), GAP-30 (C1h) | 14 | Lets an AI judge whether the data it reads is complete and whether the recorder was healthy. | Not started |
| P6 | rc.94 | First writes: audit line, case, import, source | GAP-26 (S6h), GAP-43 (S3h), GAP-44 (S3h) | 12 | Every write needs the hash-chained audit line first (OPS-09), so it opens this phase. | Not started |
| P7 | rc.95 | Pull, save recorder settings, settings history | GAP-28 (S6h), GAP-39 (S3h), GAP-42 (S3h), GAP-48 (S3h) | 15 | Moves logs from a server and lets the doors change what the recorder records, with the audit line from P6. | GAP-28 slice built (#1016); rest not started |
| P8 | rc.96 | Case reads, guide and help completeness | GAP-31 (S1h), GAP-32 (S1h), GAP-33 (S1h), GAP-35 (S1h), GAP-36 (S1h), GAP-37 (S1h), GAP-56 (S1h) | 7 | Small reads and the words around them: help, guide, glossary and user pages name every twin. | Built except GAP-36 (help notes and glossary: screen work) (#1043, #1046, #1047, #1051, #1054, #1056) |
| P9 | rc.97 | Live lanes, screens for built backends, time and ranges | GAP-27 (S6h), GAP-38 (S3h), GAP-47 (S3h) | 12 | The riskiest read (live SQL and Mongo lanes) after the review, and the five backends with no screen. | Not started |
| C1 | rc.98 | Could 1: browser maths moved to Go, user pages, small drifts | GAP-29 (C1h), GAP-41 (C3h), GAP-50 (C1h), GAP-51 (C1h), GAP-54 (C1h), GAP-55 (C1h), GAP-59 (C3h) | 11 | When capacity allows. | Not started |
| C2 | rc.99 | Could 2: AI access, ledger, bundle, update history | GAP-46 (C3h), GAP-57 (C3h), GAP-58 (C3h), GAP-60 (C3h), GAP-61 (C3h) | 15 | When capacity allows. | Not started |
| C3 | rc.100 | Could 3: recorder commands, sampler, grant scripts | GAP-49 (C6h), GAP-52 (C1h), GAP-53 (C1h) | 8 | When capacity allows. | Not started |
| X | not scheduled | Not scheduled (Won't this round) | GAP-40, GAP-62, GAP-63, GAP-64, GAP-65, GAP-66 | - | Needs a decision, a security review or a reason that is not here yet. | Not scheduled |

Legend inside the table: (M) Must, (S) Should, (C) Could, then builder-hours.

## Decisions made

Nachi asked for no questions overnight, so each call below took the recommended answer. All are reversible: they only move rc numbers or ratings. Overrule any of them in `docs/releases/parity-gaps-round.json` (wizard) and the plan is updated.

- **Where do the parity phases start in the rc order?** Decided: Parity first: parity takes rc.89 onward. Parity starts at rc.89 and the two older phases move behind it: the parity Musts (the first screens, the timeline) answer the product's core question, and the older rc.89 items are mostly built packets that keep.
- **Do command-line writes wait for the audit line?** Decided: Writes wait for OPS-09. Yes: reads first, every write after OPS-09 (phase P6 opens with it). It keeps a remote caller from changing a server without a record.
- **May the recorder's SQL statement text (qtext) ever be shown?** Decided: Person only, never an AI tool. Show it to the person only (screen and command line), never to an AI tool, and decide after the first live use; until then the item stays Won't.
- **Move the suspect rules from the browser into Go (Must or Should)?** Decided: Must, in rc.90. Must, in P2, with golden cases proving the Go verdicts equal the old ones; the timeline door (GAP-11) cannot be complete without it.
- **How soon do the TLS fields reach the Redis and Mongo connect screens?** Decided: Must: prototype now, build in rc.91. Must, prototype in P1 and build in P3 (rc.91); it ends a dead end for a real user.

## How the ranking and ratings work

**Investigation value** (1 to 5) as in the first audit: 5 answers when, where, why it was slow; 4 gets data in reach or makes it trustworthy remotely; 3 trust, completeness, capture set-up; 2 organises or outputs findings; 1 housekeeping.

**MoSCoW**, in nachi's terms: **Must** answers the core question or its absence gives a false answer (all value 5, plus the help debt of the commands those items touch, and the TLS dead end); **Should** is value 4 and the cheap value 3 reads that complete an area; **Could** is value 2 to 3 that waits for capacity or a decision; **Won't (this round)** is destructive, blocked on a security decision, or has no investigation value yet. Size and class as before (S 1 h, M 3 h, L 6 h; read, write with `--yes` and the audit line, or needs the Opus review).

## Ranked list with ratings

| # | Value | Size | MoSCoW | Phase | rc | Gap | Backlog | CLI | MCP | Code Mode |
|---|---|---|---|---|---|---|---|---|---|---|
| GAP-01 | 5 | S | Must | P1 | rc.89 | Default ranking "Extra waiting" (impact) is not a sort option | BL-1047 (new) | partial | partial | partial |
| GAP-02 | 5 | S | Must | P1 | rc.89 | Redis, Mongo, SQL error log and extra counters refused by CLI, MCP, Code Mode | BL-1074 (new) | partial | partial | partial |
| GAP-03 | 5 | M | Must | P1 | rc.89 | Patterns panel (stalls, episodes, step days) | BL-1075 (new) | none | none | none |
| GAP-04 | 5 | M | Must | P1 | rc.89 | `audit_compare` drops overview, rollups, load windows, request volume, timings, warnings | BL-1050 (new) | partial | partial | partial |
| GAP-05 | 5 | M | Must | P1 | rc.89 | The server-side reader cannot open the SQL service files | BL-990 (OPS-R2) | partial | partial | partial |
| GAP-06 | 5 | M | Must | P3 | rc.91 | Redis slowlog and latency rows, Mongo operation list | BL-1051 (new) | none | none | none |
| GAP-07 | 5 | M | Must | P2 | rc.90 | Lanes with the reason text (and BL-612 IIS lane) | BL-612, BL-953 | none | none | none |
| GAP-08 | 5 | M | Must | P3 | rc.91 | Slow call screen and call trace | BL-610 (OPS-13) | none | none | none |
| GAP-09 | 5 | M | Must | P2 | rc.90 | Suspect verdicts are computed in the browser | BL-610 (OPS-13) | none | none | none |
| GAP-10 | 5 | L | Must | P3 | rc.91 | SQL service extras are recorded and never read back | BL-792 | none | none | none |
| GAP-11 | 5 | L | Must | P2 | rc.90 | Investigation timeline, tracing paper, suspects | BL-953 | none | none | none |
| GAP-12 | 4 | S | Should | P1 | rc.89 | Source detail: coverage, fields, schema, stats | BL-951 | none | none | none |
| GAP-13 | 4 | S | Should | P5 | rc.93 | Host map (labels, aliases, time zones) | BL-610 (OPS-15) | none | none | none |
| GAP-14 | 4 | S | Should | P4 | rc.92 | Timeline answer lacks load correlation | BL-1052 (new) | partial | partial | partial |
| GAP-15 | 4 | S | Should | P4 | rc.92 | Request pages: filter by quality state, oldest first, whole query | BL-1053 (new) | partial | partial | partial |
| GAP-16 | 4 | S | Should | P4 | rc.92 | Breakdown: hour of day, request size, time zone, drill row | BL-1054 (new) | partial | partial | partial |
| GAP-17 | 4 | S | Should | P2 | rc.90 | Host facts and watched paths have no reader on screen, CLI or MCP | BL-1055 (new) | none | none | none |
| GAP-18 | 4 | S | Should | P2 | rc.90 | Per-volume free-space history | BL-1056 (new) | partial | partial | partial |
| GAP-19 | 4 | M | Should | P4 | rc.92 | Daily table, hour heat map, endpoint daily, roll-up | BL-951 | partial | partial | partial |
| GAP-20 | 4 | M | Should | P4 | rc.92 | Operation view (one row per API and kind) and "slower than reference" scope | BL-1057 (new) | none | none | none |
| GAP-21 | 4 | M | Should | P4 | rc.92 | Activity: user and operation filters; per-minute stall counts | BL-1058 (new) | partial | partial | partial |
| GAP-22 | 4 | M | Should | P5 | rc.93 | SQL ERRORLOG events as discrete rows | BL-1059 (new) | none | none | none |
| GAP-23 | 4 | M | Should | P5 | rc.93 | Diagnostics (why the recorder runs late) and host reading | BL-610 (OPS-14) | none | none | none |
| GAP-24 | 4 | M | Should | P5 | rc.93 | Case resource view and fired rules | BL-610 (OPS-14) | partial | partial | partial |
| GAP-25 | 4 | M | Should | P5 | rc.93 | Find files on this PC / a server folder, with the reason per file | BL-611 | none | none | none |
| GAP-26 | 4 | L | Should | P6 | rc.94 | Import files into a case | BL-954 | none | none | none |
| GAP-27 | 4 | L | Should | P9 | rc.97 | Live SQL and Mongo lanes | BL-610 (OPS-13) | none | none | none |
| GAP-28 | 4 | L | Should | P7 | rc.95 | Pull files from a server: start, progress, list, discard, fetch | BL-955, BL-732 | none | closed by design | closed by design |
| GAP-29 | 3 | S | Could | C1 | rc.98 | Marker detail is dropped by CLI, MCP, Code Mode | BL-1060 (new) | partial | partial | partial |
| GAP-30 | 3 | S | Could | P5 | rc.93 | `ops coverage` folds Redis, Mongo, IIS log into host metrics | BL-1061 (new) | partial | partial | partial |
| GAP-31 | 3 | S | Should | P8 | rc.96 | This-PC read: state, drives, folders, targets | BL-610 (OPS-05) | partial | partial | partial |
| GAP-32 | 3 | S | Should | P8 | rc.96 | Case detail reads: sources, imports, environments, sampler, views | BL-1062 (new) | partial | partial | partial |
| GAP-33 | 3 | S | Should | P8 | rc.96 | Case health and verify (read) | BL-1063 (new) | none | none | none |
| GAP-34 | 3 | S | Must | P1 | rc.89 | Help debt on the investigation core | BL-959, BL-960 | partial | partial | partial |
| GAP-35 | 3 | S | Should | P8 | rc.96 | Guide and MCP.md say less than the code does | BL-610 (OPS) | n/a | partial | n/a |
| GAP-36 | 3 | S | Should | P8 | rc.96 | In-app help missing on analysis screens | BL-1064 (new) | n/a | n/a | n/a |
| GAP-37 | 3 | S | Should | P8 | rc.96 | Test a server connection, check the audit chain | BL-834 | none | none | none |
| GAP-38 | 3 | M | Should | P9 | rc.97 | Time and range convenience: zone, quick ranges, auto interval, cheap drills | BL-1065 (new) | partial | partial | partial |
| GAP-39 | 3 | M | Should | P7 | rc.95 | Recorder self-cost and settings history are readable nowhere | BL-698 | none | none | none |
| GAP-40 | 3 | M | Won't | X | not scheduled | SQL statement text (qtext) is recorded and never served | BL-1066 (new) | none | closed by design | closed by design |
| GAP-41 | 3 | M | Could | C1 | rc.98 | "What happened" and "Latest compared" are browser maths | BL-1067 (new) | partial | partial | partial |
| GAP-42 | 3 | M | Should | P7 | rc.95 | Save what is recorded and the Disk choice | BL-610 (OPS-09) | partial | partial | partial |
| GAP-43 | 3 | M | Should | P6 | rc.94 | Create, close, reopen a case | BL-954 | none | none | none |
| GAP-44 | 3 | M | Should | P6 | rc.94 | Add, edit, remove an audit source | BL-955, BL-962 | partial | none | none |
| GAP-45 | 3 | M | Must | P3 | rc.91 | Recorder TLS for Redis and Mongo (CLI before screen) | BL-1040 | built | n/a | n/a |
| GAP-46 | 3 | M | Could | C2 | rc.99 | AI-readable mark of a saved Mongo source | BL-610 (OPS) | built | closed by design | closed by design |
| GAP-47 | 3 | M | Should | P9 | rc.97 | Saved Redis connections, Check connection, evidence open, audit-chain check, settings history | BBRS-1, BBCHK-3, BL-349, BL-834, BL-698 | partial | partial | partial |
| GAP-48 | 3 | M | Should | P7 | rc.95 | Remote Blackbox settings history | BL-698 | none | none | none |
| GAP-49 | 3 | L | Could | C3 | rc.100 | Install, start, stop, apply, update, remove, snapshot a recorder | BL-610 (OPS-05) | partial | closed by design | closed by design |
| GAP-50 | 2 | S | Could | C1 | rc.98 | Glossary and plain-words help as text | BL-1068 (new) | none | partial | partial |
| GAP-51 | 2 | S | Could | C1 | rc.98 | Ledger is stale for case series and events | BL-990 (OPS-R3b) | built | built | built |
| GAP-52 | 2 | S | Could | C3 | rc.100 | Case sampler and environments (small writes) | BL-1069 (new) | none | none | none |
| GAP-53 | 2 | S | Could | C3 | rc.100 | SQL grant scripts and access check | BL-1070 (new) | none | none | none |
| GAP-54 | 2 | S | Could | C1 | rc.98 | Parity ledger and register drift | BL-957 | n/a | n/a | n/a |
| GAP-55 | 2 | S | Could | C1 | rc.98 | Logs and diagnostics reads | BL-1022 | built | built | built |
| GAP-56 | 2 | S | Should | P8 | rc.96 | Update status and check (read) | BL-610 (OPS-04) | partial | none | none |
| GAP-57 | 2 | M | Could | C2 | rc.99 | AI access: list hosts, stop and resume, evidence | BL-956, BL-349 | none | closed by design | closed by design |
| GAP-58 | 2 | M | Could | C2 | rc.99 | Ledger of findings and the checklist | BL-1071 (new) | none | none | none |
| GAP-59 | 2 | M | Could | C1 | rc.98 | User pages do not name the doors | BL-1072 (new) | n/a | n/a | n/a |
| GAP-60 | 2 | M | Could | C2 | rc.99 | Recorder bundle, config history and rollback, probes | BL-1073 (new) | built | none | none |
| GAP-61 | 2 | M | Could | C2 | rc.99 | Update history, settings and offline folder verify | BL-610 (OPS-04) | partial | none | none |
| GAP-62 | 2 | L | Won't | X | not scheduled | Export, case report | BL-955 | none | closed by design | closed by design |
| GAP-63 | 2 | L | Won't | X | not scheduled | Download, install, roll back, skip | BL-956 | none | closed by design | closed by design |
| GAP-64 | 1 | S | Won't | X | not scheduled | Code Mode settings and cancel a run | BL-610 (OPS-15) | partial | none | n/a |
| GAP-65 | 1 | S | Won't | X | not scheduled | Forget a saved remote Blackbox | BL-610 (OPS-14) | none | closed by design | closed by design |
| GAP-66 | 1 | L | Won't | X | not scheduled | Archive, restore, free space, erase, orphan files | BL-955 | none | closed by design | closed by design |

## Groomed detail per gap

Standard "done" for every build item (applies unless the row says otherwise): (1) a CLI verb with a worked `Example:` using real flags and `-o json`; (2) an MCP tool with described input and output, untrusted-marked where text comes from data, plan-only for anything that writes; (3) a Code Mode function in `unravis.d.ts` with the contract version bumped and `docs/mcp/CHANGELOG.md` updated; (4) guide and registers (`audit_get_guide` note, `docs/llms.txt`, `MCP.md` row, `parity-routes.txt`, `docs/ui/entrypoints.json`, capability matrix row, the PR "## Parity" section); (5) tooltips and help (HelpNote or Hint on the screen, a Glossary term for a new word, a line on the matching `docs/user` page naming the twin); (6) a What's new note; (7) writes: `--yes`, dry run by default, one audit line naming the actor; (8) a live check on real data, saying what was and was not verified. Items that change a screen also need a prototype approved by nachi first, the build-fidelity gate, and the desktop-first rule.

### GAP-01 Default ranking "Extra waiting" (impact) is not a sort option

- **Must** (value 5, size S, 1 h, read only). The person and the AI see a different top suspect by default; one small change fixes it.
- **Phase:** P1, rc.89. **Backlog:** BL-1047 (new). **Depends on:** none.
- **Scope:** Add sort value `impact` (current mean minus reference mean, times count) to the CLI flag, the MCP schema and the Code Mode types, and make it the door default so it matches the screen.
- **Out of scope:** No new answer fields (GAP-04).
- **Done, beyond the standard list:** audit-help.golden, outputschema, unravis.d.ts and the contract version regenerated; docs/mcp/CHANGELOG.md entry.
- **What's new:** plain text: "The command line and AI tools rank slow APIs by "Extra waiting", the same order as the screen."
- **Screen:** Comparison table default sort. **Routes or code:** POST /api/analyze sort.
- **Why it matters:** The person and the AI see a different top suspect by default: the screen ranks by impact (mean change x count); the doors rank by P95 change, ratio or count.

### GAP-02 Redis, Mongo, SQL error log and extra counters refused by CLI, MCP, Code Mode

- **Must** (value 5, size S, 1 h, read only). An AI cannot read a Redis or Mongo trend that the chart shows; a list change, not a new reader.
- **Phase:** P1, rc.89. **Backlog:** BL-1074 (new). **Depends on:** none.
- **Scope:** Add redis, mongo, mongoOps, sqlLog and extraCounters to the series group allow-list for the CLI, MCP and Code Mode (numeric leaves only), with the same caps.
- **Out of scope:** Row-level slowlog and op lists (GAP-06).
- **Done, beyond the standard list:** The unknown-group test now asserts the new groups answer; `blackbox_get_series` description and guide list the groups; contract bump.
- **What's new:** plain text: "Blackbox series on the command line and in AI tools now reads Redis, MongoDB, SQL log counts and extra counters."
- **Screen:** Charts groups redis, mongo, mongoOps, sqlLog, extraCounters. **Routes or code:** unravis blackbox series --group; blackbox_get_series (allow-list blackbox.go:47-53).
- **Why it matters:** An AI cannot read a Redis memory, eviction or blocked-clients trend, or Mongo queue and cache pressure, that the chart shows.

### GAP-03 Patterns panel (stalls, episodes, step days)

- **Must** (value 5, size M, 3 h, read only). Finds the repeating slow episodes; nothing else in the doors says "every day at 06:10".
- **Phase:** P1, rc.89. **Backlog:** BL-1075 (new). **Depends on:** none.
- **Scope:** `unravis audit patterns` plus tool `audit_get_patterns` and Code Mode function: episodes, concurrent stalls, repeat volleys, onset minute, idle-gap bands, step change, suggested split day, from the same Go rules the screen route runs.
- **Out of scope:** Chart drawing; the saved results of the drawer.
- **Done, beyond the standard list:** Answer text marked untrusted; one reference-window requirement documented; screen parity row updated; HelpNote `patterns` names the twin.
- **What's new:** plain text: "New `unravis audit patterns` and an AI tool for the Patterns panel: the same stalls, episodes and step changes."
- **Screen:** Patterns panel (PatternsPanel). **Routes or code:** POST /api/patterns.
- **Why it matters:** Finds the repeating slow episodes. Nothing else in the doors says "this happens every day at 06:10".

### GAP-04 `audit_compare` drops overview, rollups, load windows, request volume, timings, warnings

- **Must** (value 5, size M, 3 h, read only). The first screens a person reads (Pulse, Where, Traffic) have no equal on any door, and the tool text points at a field that is never returned.
- **Phase:** P1, rc.89. **Backlog:** BL-1050 (new). **Depends on:** GAP-01 touches the same schema.
- **Scope:** Return overview, rollups, loadWindows, requestVolume, timings and warnings from `audit_compare` and `unravis audit compare` (capped, untrusted-marked), or expose them as `audit overview|rollups|load`; fix the description at schema.go:108.
- **Out of scope:** The Operation sort (GAP-20); the browser charts.
- **Done, beyond the standard list:** Byte caps and a result-size test (1 MiB limit); output schema, d.ts, golden, guide and llms.txt regenerated; ledger line `/api/analyze` set to cli (BL-957).
- **What's new:** plain text: "AI tools and the command line now return the same overview, per-API roll-ups and load windows the first screens show."
- **Screen:** Pulse, Where, Overview strip, Operation table, Traffic and slowness, Request volume. **Routes or code:** POST /api/analyze (answer fields Overview, Rollups, LoadWindows, RequestVolume, Timings, Warnings).
- **Why it matters:** The first screens a person reads have no equal on any door. The tool text even tells the AI to use "the rollup" (schema.go:108), which is never returned. Per-API 4xx/5xx split, per-kind P50 to P99 and "is the slowness tied to load" are all in the dropped fields.

### GAP-05 The server-side reader cannot open the SQL service files

- **Must** (value 5, size M, 3 h, read only). On a server run through Salt the SQL waits, requests and blocking are invisible to the reader the RC agent uses.
- **Phase:** P1, rc.89. **Backlog:** BL-990 (OPS-R2). **Depends on:** none.
- **Scope:** `ops blackbox --group sqlDmv` (plus health, qhash) and a `sql` row in `ops coverage`, reading the SQL service files read-only with the same caps, job-object limits and untrusted marking.
- **Out of scope:** New SQL kinds (GAP-10).
- **Done, beyond the standard list:** Footprint note for the reader (no new load beyond the caps); planted-secret test; MCP `ops_blackbox` and Code Mode function updated; Salt module mention.
- **What's new:** plain text: "The server-side reader (`unravis ops blackbox`) now reads SQL Server waits, requests and blocking from the recorder."
- **Screen:** Charts (sqlDmv). **Routes or code:** unravis ops blackbox, ops coverage.
- **Why it matters:** On a server run through Salt, waits, requests, blocking and qhash are invisible to `ops blackbox`, though the screen, CLI and MCP show them.

### GAP-06 Redis slowlog and latency rows, Mongo operation list

- **Must** (value 5, size M, 3 h, needs the Opus security review first). Says WHICH Redis command or Mongo operation was slow; today only a raw read and the case timeline know.
- **Phase:** P3, rc.91. **Backlog:** BL-1051 (new). **Depends on:** GAP-02.
- **Scope:** A row reader for Redis slow commands, Redis latency spikes and Mongo running operations (counts, durations, command names; namespaces only if the privacy review allows), served by series/events on every door and drawn in the chart.
- **Out of scope:** Command arguments and query text: never served.
- **Done, beyond the standard list:** Opus privacy review of what text leaves the recorder; caps per window; screen row list with the same fields; guide notes untrusted text.
- **What's new:** screenshot or skeleton picture: "The Blackbox chart and AI tools list the slowest Redis commands and running MongoDB operations in a window."
- **Screen:** Case timeline lanes only. **Routes or code:** recorded rows with no name key (series walk skips them).
- **Why it matters:** Says WHICH command or operation was slow. Only `ops` raw and the case timeline import them; the chart and every other door cannot.

### GAP-07 Lanes with the reason text (and BL-612 IIS lane)

- **Must** (value 5, size M, 3 h, read only). Open UK-01 report (BL-612): an IIS file is loaded and no lane shows; the reason text answers it.
- **Phase:** P2, rc.90. **Backlog:** BL-612, BL-953. **Depends on:** none.
- **Scope:** `unravis case lanes CASE` (tool `cases_lanes`): rows per lane, the window, and the reason when a lane is empty (no duration, zone rule not validated, host label mismatch, import status). Uses the same lane builder as the screen.
- **Out of scope:** SQL and Mongo live lanes (GAP-27).
- **Done, beyond the standard list:** Fix or explain BL-612 on the real UK-01 file; reason wording reviewed by a first-time reader; lanes help note names the twin.
- **What's new:** plain text: "Case lanes are readable from the command line and AI tools, with a plain reason when a lane is empty."
- **Screen:** Lane list under the tracing paper (CallLanes, BlackboxLanes, SqlLaneStatus). **Routes or code:** GET /api/cases/{id}/lanes.
- **Why it matters:** Answers "my IIS file is loaded but there is no IIS lane" without a person reading code (the UK-01 report).

### GAP-08 Slow call screen and call trace

- **Must** (value 5, size M, 3 h, read only). The step after "which API was slow": one slow call across audit, SQL and IIS.
- **Phase:** P3, rc.91. **Backlog:** BL-610 (OPS-13). **Depends on:** GAP-07.
- **Scope:** `unravis call trace --record ID [--window S]` plus tool and Code Mode function over the same merge as the Slow call screen; compare-two-calls stays on the screen.
- **Out of scope:** Free query text; the record payload (stays closed).
- **Done, beyond the standard list:** Every text field untrusted-marked; evidenceRef carried through; SlowCallScreen gets its missing help note.
- **What's new:** plain text: "The slow call trace (all sources around one call) is available from the command line and AI tools."
- **Screen:** Slow call screen, call trace, minimap, nearby (SlowCallScreen, CallTrace, CallInspector). **Routes or code:** POST /api/call-trace, /api/cases/{id}/call-trace.
- **Why it matters:** One slow call, all sources around it in time. The step after "which API was slow".

### GAP-09 Suspect verdicts are computed in the browser

- **Must** (value 5, size M, 3 h, read only). If the suspect rules stay in TypeScript no door can ever give "ruled out / consistent"; moving them is the precondition.
- **Phase:** P2, rc.90. **Backlog:** BL-610 (OPS-13). **Depends on:** GAP-07.
- **Scope:** Move the suspect verdict rules (lib/tracing/suspects.ts) into Go behind a route; the screen calls the route; the door returns the verdicts with the reason per suspect.
- **Out of scope:** Changing the verdict wording or the rules themselves.
- **Done, beyond the standard list:** Golden cases: the Go verdicts equal the old TypeScript verdicts on fixture timelines; UI fidelity gate re-run; build-fidelity drift log clean.
- **What's new:** plain text: "Suspect verdicts are now worked out by the program, so the screen, command line and AI tools agree."
- **Screen:** Suspects rail (SuspectsRail, lib/tracing/suspects.ts). **Routes or code:** none (client side).
- **Why it matters:** Ruled out / consistent / cannot test yet is the conclusion a person reads. If the rules stay in TypeScript no door can ever give it.

### GAP-10 SQL service extras are recorded and never read back

- **Must** (value 5, size L, 6 h, read only). Memory grants, pending I/O, latch and worker pressure are written and never read: recorded evidence nobody can see.
- **Phase:** P3, rc.91. **Backlog:** BL-792. **Depends on:** GAP-05.
- **Scope:** Decoders and chart groups for the pending SQL kinds (perfctr, mem, memclerks, pendingio, latches, workers, rg, trans, grants, conns, agdetail), then allow them in series on every door and in `ops`. Ship as one item per family if the PR grows (see BL-792).
- **Out of scope:** New recording; SQL facts text; qtext (GAP-40).
- **Done, beyond the standard list:** Per kind: footprint unchanged, corrupt-line count honest (pending kinds no longer counted corrupt), a chart picker name, a plain-word explanation per counter.
- **What's new:** screenshot or skeleton picture: "The SQL part of the Blackbox charts shows memory grants, pending I/O, latch and worker pressure when they were recorded."
- **Screen:** none. **Routes or code:** perfctr, mem, memclerks, pendingio, latches, workers, rg, trans, grants, conns, agdetail, SQL facts (sqlsamples_test.go:583-591).
- **Why it matters:** Memory grants, pending I/O, latch and worker pressure are the usual SQL causes of a slow app. They are written on the Everything and Deep profiles and nothing reads them.

### GAP-11 Investigation timeline, tracing paper, suspects

- **Must** (value 5, size L, 6 h, read only). The product core: where the slow minutes are across sources. Nothing about it is reachable by an AI today.
- **Phase:** P2, rc.90. **Backlog:** BL-953. **Depends on:** GAP-07, GAP-09.
- **Scope:** `unravis case timeline|tracing|suspects CASE [--from --to --zoom]`, tool `cases_timeline`, Code Mode function, over the shared builder; plain reason text per empty lane.
- **Out of scope:** Live SQL and Mongo lanes (GAP-27); drawing.
- **Done, beyond the standard list:** One live check on UK-01 data; the case read limit and master-key lock refusals documented; Tracing paper help names the twin.
- **What's new:** screenshot or skeleton picture: "The investigation timeline is now readable from the command line and AI tools, not only the screen."
- **Screen:** Tracing paper, Suspects rail, zoom window (TracingPaper, TracingChart, SuspectsRail). **Routes or code:** POST /api/cases/{id}/investigation, /tracing, /timeline.
- **Why it matters:** The product core: where the slow minutes are, which source leads, who the suspects are. An AI or a Salt run today cannot ask this at all.

### GAP-12 Source detail: coverage, fields, schema, stats

- **Should** (value 4, size S, 1 h, read only). Coverage tells an AI whether an empty answer means "nothing slow" or "no data for that hour".
- **Phase:** P1, rc.89. **Backlog:** BL-951. **Depends on:** none.
- **Scope:** `unravis sources show|coverage SOURCE`, tool `audit_get_source_coverage`; fields, schema and stats as sections of the same answer.
- **Out of scope:** Editing a source.
- **Done, beyond the standard list:** Coverage drawer help names the twin; ledger rows updated.
- **What's new:** plain text: "New `unravis sources coverage` and an AI tool say how complete an audit source is for a window."
- **Screen:** Coverage drawer and source popover (CoverageDrawer, CoveragePanel, SourcePopover). **Routes or code:** GET /api/sources/{id}/coverage, /fields, /schema, /stats.
- **Why it matters:** Coverage tells an AI whether an empty answer means "nothing slow" or "no data for that hour". The recorder side already has `blackbox coverage`; the audit source side has none.

### GAP-13 Host map (labels, aliases, time zones)

- **Should** (value 4, size S, 1 h, read only). A wrong zone or alias is the usual reason two sources do not line up.
- **Phase:** P5, rc.93. **Backlog:** BL-610 (OPS-15). **Depends on:** none.
- **Scope:** `unravis hosts list` and tool `hosts_list`: label, aliases, roles, zone, cores; no raw host names.
- **Out of scope:** Editing the map (stays on the screen).
- **Done, beyond the standard list:** Planted raw-name test: raw names never in the answer.
- **What's new:** plain text: "New `unravis hosts list` shows the host labels, aliases and time zones Unravis uses to line sources up."
- **Screen:** Host map in Add files and the hosts editor. **Routes or code:** GET /api/hosts (PUT stays on the screen).
- **Why it matters:** Wrong time zone or alias is the usual reason two sources do not line up. A read of the map lets an AI explain a mismatch.

### GAP-14 Timeline answer lacks load correlation

- **Should** (value 4, size S, 1 h, read only). Whether slowness follows load is the first question; the screen shows it, the doors drop it.
- **Phase:** P4, rc.92. **Backlog:** BL-1052 (new). **Depends on:** GAP-04.
- **Scope:** Return loadCorrelation in `audit_get_timeline` and the CLI timeline table.
- **Out of scope:** New correlation maths.
- **Done, beyond the standard list:** Contract bump; description explains the figure.
- **What's new:** plain text: "The timeline answer now says whether slowness followed load."
- **Screen:** Comparison table "load" link. **Routes or code:** Series.loadCorrelation.
- **Why it matters:** Whether slowness follows load is the usual first question and the screen shows it; `audit_get_timeline` returns points only.

### GAP-15 Request pages: filter by quality state, oldest first, whole query

- **Should** (value 4, size S, 1 h, read only). Requests that never finished, oldest first, find the stuck ones; doors only list newest first.
- **Phase:** P4, rc.92. **Backlog:** BL-1053 (new). **Depends on:** none.
- **Scope:** `--state`, `--order oldest` and an all-APIs mode on `audit requests` and `audit_get_requests`.
- **Out of scope:** Export of the list.
- **Done, beyond the standard list:** Page and byte caps unchanged; Incomplete panel help names the twin.
- **What's new:** plain text: "Request lists can be filtered by quality state and read oldest first, like the Incomplete panel."
- **Screen:** Incomplete panel, stale list, quality tiles. **Routes or code:** POST /api/requests (state, order, empty apiKey).
- **Why it matters:** "Requests that never finished, oldest first" finds the stuck ones. Doors list only newest first and need an API key.

### GAP-16 Breakdown: hour of day, request size, time zone, drill row

- **Should** (value 4, size S, 1 h, read only). Only 6 of 8 breakdown dimensions: "slow at 06:00 local" cannot be shown from a normal audit source.
- **Phase:** P4, rc.92. **Backlog:** BL-1054 (new). **Depends on:** none.
- **Scope:** Add hourOfDay and requestSizeBucket dimensions and `--zone` to `audit breakdown` and the tool; return each row's filter.
- **Out of scope:** Zone on every command (GAP-38).
- **Done, beyond the standard list:** Zone names validated; Breakdown tooltips mention the twin.
- **What's new:** plain text: "Breakdown on the command line and AI tools adds hour of day and request size."
- **Screen:** Breakdown panel. **Routes or code:** POST /api/breakdown (dims hourOfDay, requestSizeBucket, tz; row filter).
- **Why it matters:** 6 of 8 dimensions only, so "slow every day at 06:00 local" cannot be shown from a normal audit source.

### GAP-17 Host facts and watched paths have no reader on screen, CLI or MCP

- **Should** (value 4, size S, 1 h, read only). Restart, pending reboot and stopped services are cheap, high-value answers to "what changed on the host".
- **Phase:** P2, rc.90. **Backlog:** BL-1055 (new). **Depends on:** none.
- **Scope:** `unravis blackbox facts --id|--host` and tool: latest host facts and their changes in a window (boot time, pending reboot, services, certificates, .NET, zone); a "Server facts" card on the status screen.
- **Out of scope:** New collectors; certificate subject text beyond fixed words.
- **Done, beyond the standard list:** Scrub test on certificates; screen card follows the approved Open status look (prototype check).
- **What's new:** screenshot or skeleton picture: "The Blackbox shows server facts (boot time, pending reboot, stopped services) and AI tools can read them."
- **Screen:** none (Record picker only turns them on). **Routes or code:** facts (pending reboot, boot time, services, certificates, links, .NET release, zone), paths.
- **Why it matters:** Restart, pending reboot and stopped services are cheap, high-value answers to "what changed on the host".

### GAP-18 Per-volume free-space history

- **Should** (value 4, size S, 1 h, read only). A data or log volume filling up is a classic slowdown; only live state is readable.
- **Phase:** P2, rc.90. **Backlog:** BL-1056 (new). **Depends on:** none.
- **Scope:** Key the per-volume rows by drive letter in the series walk and chart them; same group on every door.
- **Out of scope:** Per-folder usage.
- **Done, beyond the standard list:** Cap of 400 lines respected; chart picker name.
- **What's new:** plain text: "Blackbox charts and AI tools show free space history per drive, not only the recordings drive."
- **Screen:** only the recordings volume is charted. **Routes or code:** volumes rows (no name key, so the series walk drops them).
- **Why it matters:** A data or log volume filling up is a classic slowdown; only live `disks get` shows state.

### GAP-19 Daily table, hour heat map, endpoint daily, roll-up

- **Should** (value 4, size M, 3 h, read only). The day and hour shape of slowness ("Monday mornings") has no door; `audit activity` covers only a part.
- **Phase:** P4, rc.92. **Backlog:** BL-951. **Depends on:** GAP-16 (zone).
- **Scope:** `unravis audit daily|hourgrid|endpoint-daily` and three tools over `/api/daily`, `/api/hourgrid`, `/api/endpoint-daily`, up to 120 days, in a chosen zone.
- **Out of scope:** Roll-up view drawing; Day overlay.
- **Done, beyond the standard list:** Same answer shape as the screen; help notes for daily and hour views (GAP-36) land with it.
- **What's new:** plain text: "Daily, hour heat map and endpoint-daily numbers are available from the command line and AI tools."
- **Screen:** Daily table, Hour heat map, Endpoint daily, Roll-up view (DailyTable, HourHeatmap, EndpointDaily, RollupView). **Routes or code:** GET /api/daily, /api/hourgrid, /api/endpoint-daily.
- **Why it matters:** `audit activity` gives a part. The day and hour shape of slowness is how a person spots "Monday mornings".

### GAP-20 Operation view (one row per API and kind) and "slower than reference" scope

- **Should** (value 4, size M, 3 h, read only). Sorting by 5xx or completion change finds a failing API that is not the slowest.
- **Phase:** P4, rc.92. **Backlog:** BL-1057 (new). **Depends on:** GAP-04.
- **Scope:** `unravis audit operations [--sort traffic|p95|client|server|completion]` and a `--state slower` filter over the rollups returned by GAP-04.
- **Out of scope:** New rollup fields.
- **Done, beyond the standard list:** Operation table tooltips name the twin.
- **What's new:** plain text: "A per-API operations view with sorts by errors and completion change."
- **Screen:** Operation table, scope selector. **Routes or code:** rollups in POST /api/analyze.
- **Why it matters:** Sort by 5xx change or completion change finds a failing API that is not the slowest. Needs the rollups of the item above.

### GAP-21 Activity: user and operation filters; per-minute stall counts

- **Should** (value 4, size M, 3 h, read only). Stalls are counted per minute in the browser; the doors need many pages to redo it.
- **Phase:** P4, rc.92. **Backlog:** BL-1058 (new). **Depends on:** none.
- **Scope:** `--operation` (and `--user-id` where identifiers are allowed) on `audit activity`, plus `audit stall-minutes --around RECORD --pm N` computed in Go.
- **Out of scope:** Chart drawing.
- **Done, beyond the standard list:** Page caps; identifiers stay hidden without the operator switch.
- **What's new:** plain text: "Activity can be filtered by operation, and stall minutes are counted by the program."
- **Screen:** Activity context, Stall minutes (ActivityContext, StallMinutesPanel). **Routes or code:** POST /api/activity.
- **Why it matters:** The server honours userId and operation; the doors do not offer them. The per-minute counts (started, finished, running, running slow) are browser maths over many pages.

### GAP-22 SQL ERRORLOG events as discrete rows

- **Should** (value 4, size M, 3 h, read only). A restart or "I/O taking longer than 15 seconds" is the smoking gun; the chart shows anonymous numbers.
- **Phase:** P5, rc.93. **Backlog:** BL-1059 (new). **Depends on:** none.
- **Scope:** `blackbox events` and the tool return SQL ERRORLOG rows (kind, time, severity, instance), fixed words only.
- **Out of scope:** Message text.
- **Done, beyond the standard list:** Fixed-word list reviewed; chart marker detail.
- **What's new:** plain text: "SQL error-log events (errors, restarts, slow I/O) are listed with time and kind."
- **Screen:** Case timeline only. **Routes or code:** sqlLog.
- **Why it matters:** A restart or "I/O taking longer than 15 seconds" is the typical smoking gun; the chart turns it into anonymous numbers.

### GAP-23 Diagnostics (why the recorder runs late) and host reading

- **Should** (value 4, size M, 3 h, read only). A recorder that runs late makes every other answer suspect.
- **Phase:** P5, rc.93. **Backlog:** BL-610 (OPS-14). **Depends on:** none.
- **Scope:** `unravis blackbox diagnostics --id` and tool `blackbox_get_diagnostics`; host-reading folded into `status --area recorder`.
- **Out of scope:** Log lines beyond the scrubbed cap.
- **Done, beyond the standard list:** Same plain-words verdict as the screen; scrub test.
- **What's new:** plain text: "Why the recorder runs late can be read from the command line and AI tools."
- **Screen:** Diagnostics, Host card (BlackboxDiagnostics, BlackboxHostCard). **Routes or code:** GET /api/blackbox/{id}/diagnostics, POST /{id}/host-reading, POST /validate.
- **Why it matters:** A recorder that runs late makes every other answer suspect.

### GAP-24 Case resource view and fired rules

- **Should** (value 4, size M, 3 h, read only). The rule rows the server fired ("this looks wrong") are in no door.
- **Phase:** P5, rc.93. **Backlog:** BL-610 (OPS-14). **Depends on:** none.
- **Scope:** `unravis cases resource CASE` and tool `cases_resource`: rules fired and series, zoomable window.
- **Out of scope:** Case writes.
- **Done, beyond the standard list:** Locked and busy case refusals documented.
- **What's new:** plain text: "The case resource view (rules fired and series) is readable by command and AI tools."
- **Screen:** Resource panel (ResourcePanel). **Routes or code:** GET /api/cases/{id}/resource, /collect, /series.
- **Why it matters:** The rule rows the server fired (what the screen shows as "this looks wrong") are not in any door.

### GAP-25 Find files on this PC / a server folder, with the reason per file

- **Should** (value 4, size M, 3 h, read only). Answers the UK-01 Redis question: found, readable or not, and why.
- **Phase:** P5, rc.93. **Backlog:** BL-611. **Depends on:** none.
- **Scope:** `unravis ops sources scan FOLDER` (and discover tools): per file kind, readable or not, and the reason (permission, locked, format, zone), read only, allow-listed roots.
- **Out of scope:** Importing (GAP-26).
- **Done, beyond the standard list:** Path-traversal and reparse-point tests; BL-611 closed or explained on the real file.
- **What's new:** plain text: "New file scan says which log files Unravis can read and why not."
- **Screen:** Find on this PC (DiscoverEntry), scans, locate. **Routes or code:** /api/discover/scans*, /capabilities.
- **Why it matters:** Answers the UK-01 Redis question: found, readable or not, and why (permission, locked, format, zone).

### GAP-26 Import files into a case

- **Should** (value 4, size L, 6 h, write: --yes + audit line). Gets IIS and Redis logs in; the check step alone is a read and unblocks BL-611.
- **Phase:** P6, rc.94. **Backlog:** BL-954. **Depends on:** GAP-43, OPS-09.
- **Scope:** `unravis import check FOLDER` (read), then `import run CASE FOLDER --yes` with progress and a final summary, through the same job code; retries as a second slice.
- **Out of scope:** Cancel, discover imports from a pull.
- **Done, beyond the standard list:** Dry run by default; one audit line per run; same checks as the Add files popup; MCP and Code Mode get plan-only.
- **What's new:** plain text: "Files can be checked and imported from the command line with the same checks as Add files."
- **Screen:** Add files popup: importers, check, run, progress, cancel, retries. **Routes or code:** /api/importers, /api/cases/{id}/imports*, /retries*, /discover/imports.
- **Why it matters:** Gets IIS, Redis and other logs in. The check step alone (read) answers "can this file be read, and why not" with no write.

### GAP-27 Live SQL and Mongo lanes

- **Should** (value 4, size L, 6 h, needs the Opus security review first). Valuable and the riskiest read: fixed read-only checks on a live database.
- **Phase:** P9, rc.97. **Backlog:** BL-610 (OPS-13). **Depends on:** GAP-11, Opus review.
- **Scope:** `case lanes sql|mongo` through the key keeper with the same fixed checks.
- **Out of scope:** Any free query text.
- **Done, beyond the standard list:** Opus security review before any build; keeper wire tests; no password path.
- **What's new:** plain text: "Live SQL and MongoDB lanes are readable by the command line through the key keeper."
- **Screen:** SQL and Mongo lane runs. **Routes or code:** POST /api/cases/{id}/lanes/sql, /lanes/mongo.
- **Why it matters:** Runs fixed read-only checks on the live database through saved connections. Valuable and the riskiest read, so it goes through the key keeper.

### GAP-28 Pull files from a server: start, progress, list, discard, fetch

- **Should** (value 4, size L, 6 h, write: --yes + audit line). How server logs reach a case; the plan step already exists.
- **Phase:** P7, rc.95. **Backlog:** BL-955, BL-732. **Depends on:** OPS-09.
- **Scope:** `unravis servers pull|pulls|pull-status|pull-discard --yes` with the screen's limits (512 MiB a file, 4 GiB and 2000 files a job) and a load cap.
- **Out of scope:** Add or edit servers; host-key trust.
- **Done, beyond the standard list:** Audit line; resume and hash check as the screen; MCP and Code Mode stay plan-only.
- **What's new:** plain text: "Pulling files from a saved server works from the command line with the same limits."
- **Screen:** Servers screen pulls with resume and hash check. **Routes or code:** /api/servers/{id}/pulls*, DELETE pulls/{job}, GET pulls/{job}/files/{name}.
- **Why it matters:** This is how server logs reach a case. `servers plan` exists; the pull itself is window only.

### GAP-29 Marker detail is dropped by CLI, MCP, Code Mode

- **Could** (value 3, size S, 1 h, read only). Kind and time survive; only the detail is lost.
- **Phase:** C1, rc.98. **Backlog:** BL-1060 (new). **Depends on:** none.
- **Scope:** A fixed-words detail per marker kind in `blackbox_get_events`.
- **Out of scope:** Free text.
- **Done, beyond the standard list:** Fixed-word list.
- **What's new:** plain text: "Blackbox markers carry their short detail on the command line and AI tools."
- **Screen:** Markers lane. **Routes or code:** blackbox_get_events.
- **Why it matters:** Kind and time survive, the detail (what was throttled, which clock jump) does not.

### GAP-30 `ops coverage` folds Redis, Mongo, IIS log into host metrics

- **Could** (value 3, size S, 1 h, read only). Four coverage types hide whether Redis or Mongo was recorded.
- **Phase:** P5, rc.93. **Backlog:** BL-1061 (new). **Depends on:** GAP-05.
- **Scope:** One coverage type per recorded family, with the reason when it is off.
- **Out of scope:** New recording.
- **Done, beyond the standard list:** Coverage drawer words match.
- **What's new:** plain text: "Coverage lists Redis, Mongo and IIS log separately, with the reason when one is off."
- **Screen:** Coverage drawer (Blackbox). **Routes or code:** ops coverage, blackbox coverage.
- **Why it matters:** "Was Redis actually recorded for this window" cannot be answered; four types only (host, processes, events, sql).

### GAP-31 This-PC read: state, drives, folders, targets

- **Should** (value 3, size S, 1 h, read only). Mostly covered; only the wizard facts are missing.
- **Phase:** P8, rc.96. **Backlog:** BL-610 (OPS-05). **Depends on:** none.
- **Scope:** Add service name, folder, port and bind to `blackbox status --area recorder`; mark drives, folders and targets as window-only pickers.
- **Out of scope:** Install.
- **Done, beyond the standard list:** Ledger rows updated.
- **What's new:** plain text: "Blackbox status shows the recorder's service name, folder and port."
- **Screen:** Place a Blackbox wizard. **Routes or code:** GET /api/blackbox/this-pc, /drives, /folders, /targets.
- **Why it matters:** Mostly covered already; the wizard facts (service name, folder, port, bind) are not.

### GAP-32 Case detail reads: sources, imports, environments, sampler, views

- **Should** (value 3, size S, 1 h, read only). Which sources and files a case holds decides whether a finding can be trusted.
- **Phase:** P8, rc.96. **Backlog:** BL-1062 (new). **Depends on:** none.
- **Scope:** Add sections to `cases_show`: sources, imports, environments, sampler; same fields as the screen minus paths and keys.
- **Out of scope:** Views, workspace.
- **Done, beyond the standard list:** No path or key in the answer (planted test).
- **What's new:** plain text: "`unravis cases show` lists a case's sources, imports and environments."
- **Screen:** Case home, Add files list, Run analysis. **Routes or code:** GET /api/cases/{id}/sources, /imports, /environments, /mongo-sources, /sampler, /workspace, /views, /checklist.
- **Why it matters:** `cases show` gives dates and counts only. Which sources and files a case holds decides whether a finding can be trusted.

### GAP-33 Case health and verify (read)

- **Should** (value 3, size S, 1 h, read only). A trust check before an AI draws a conclusion from a case.
- **Phase:** P8, rc.96. **Backlog:** BL-1063 (new). **Depends on:** none.
- **Scope:** `unravis cases health|verify CASE` and tools; verify runs the read-only check only.
- **Out of scope:** Free, archive.
- **Done, beyond the standard list:** Locked case refusal documented.
- **What's new:** plain text: "Case health and verify checks can be run from the command line."
- **Screen:** Case health panel, Verify a case file (IncompletePanel, EnterCase). **Routes or code:** GET /api/cases/{id}/health, POST .../health/run, GET .../verify.
- **Why it matters:** Trust check before an AI draws a conclusion from a case.

### GAP-34 Help debt on the investigation core

- **Must** (value 3, size S, 1 h, read only). Nachi's rule: help ships with the item. The nine audit commands are touched in P1, so their examples ride with it.
- **Phase:** P1, rc.89. **Backlog:** BL-959, BL-960. **Depends on:** GAP-01, GAP-04.
- **Scope:** Worked examples for the nine `audit` verbs and the other 12 debt commands, and descriptions for the 10 MCP inputs; extend the MCP self-documentation test to all 38 tools and nested fields.
- **Out of scope:** Rewriting existing good help.
- **Done, beyond the standard list:** help-debt.txt and describe-debt.txt empty (BL-959, BL-960); examples use real flags.
- **What's new:** plain text: "Every command and AI tool input now has a worked example or description."
- **Screen:** -. **Routes or code:** internal/clicore/cmdtree/testdata/help-debt.txt (21 commands), describe-debt.txt (10 inputs).
- **Why it matters:** All nine `audit` verbs, the ones used in every investigation, have no worked example. The MCP self-documentation test covers only the 10 audit tools, not the other 28; the test accepts any text containing the word "Example".

### GAP-35 Guide and MCP.md say less than the code does

- **Should** (value 3, size S, 1 h, read only). MCP.md says 33 tools (38 exist) and the guide never says when to use Blackbox, ops, servers or cases tools.
- **Phase:** P8, rc.96. **Backlog:** BL-610 (OPS). **Depends on:** none.
- **Scope:** Generate the MCP.md count; add a "which tool for which question" step and a "what has no door yet" note to the guide; show optional fields in llms.txt.
- **Out of scope:** Rewriting the guide.
- **Done, beyond the standard list:** Drift test covers the count.
- **What's new:** plain text: "The AI guide now says which tool answers which question."
- **Screen:** -. **Routes or code:** audit_get_guide, MCP.md, docs/llms.txt, docs/user/*.md.
- **Why it matters:** MCP.md says 33 tools (38 exist). The ten workflow steps never say when to use the Blackbox, ops, servers or cases tools. llms.txt shows required fields only, so ~20 optional audit filters are invisible. Nothing says which screens' facts have no door yet.

### GAP-36 In-app help missing on analysis screens

- **Should** (value 3, size S, 1 h, read only). No help note on Traffic, Stall minutes, daily and hour views, Slow call, Servers; Glossary lacks "Extra waiting".
- **Phase:** P8, rc.96. **Backlog:** BL-1064 (new). **Depends on:** GAP-19, GAP-08.
- **Scope:** HelpNote ids and Glossary terms written for a first-time investigator, each naming the CLI and tool twin.
- **Out of scope:** New screens.
- **Done, beyond the standard list:** First-time-reader review; copy lint.
- **What's new:** screenshot or skeleton picture: "Help notes and glossary terms for the analysis screens."
- **Screen:** Traffic and slowness, Stall minutes, Daily and hour views, Slow call screen, Servers, Request volume. **Routes or code:** HelpNote ids in lib/copy/helpCopy.ts.
- **Why it matters:** These screens have no help note; the Glossary has no entry for "Extra waiting", load, heat map, lanes or suspects.

### GAP-37 Test a server connection, check the audit chain

- **Should** (value 3, size S, 1 h, read only). Both reads are cheap; a test tells a remote run why a server does not answer.
- **Phase:** P8, rc.96. **Backlog:** BL-834. **Depends on:** none.
- **Scope:** `unravis servers test ID` and `servers audit-verify`; the Audit log Check button for BL-834.
- **Out of scope:** Edit server.
- **Done, beyond the standard list:** Button via the approved prototype; no secret in the answer.
- **What's new:** plain text: "Servers can be tested and their audit chain checked from the command line."
- **Screen:** Test button; Audit log Check (no button yet). **Routes or code:** POST /api/servers/{id}/test, GET /api/servers/audit/verify.
- **Why it matters:** Both read-only. A test tells a remote run why a server does not answer.

### GAP-38 Time and range convenience: zone, quick ranges, auto interval, cheap drills

- **Should** (value 3, size M, 3 h, read only). Each drill costs a full 5-minute comparison on a door; the zone exists only on `ops live`.
- **Phase:** P9, rc.97. **Backlog:** BL-1065 (new). **Depends on:** GAP-16.
- **Scope:** `--zone` on every audit command, `--last 4h` with automatic reference, optional bucketSeconds (auto), flags for the six range filters, and a cheap re-read of a cached result.
- **Out of scope:** New analysis rules.
- **Done, beyond the standard list:** Zone names validated; the 280-second budget respected.
- **What's new:** plain text: "Audit commands take a time zone and quick ranges."
- **Screen:** Time zone toggle, quick ranges, auto chart interval, zoom strip. **Routes or code:** POST /api/analyze.
- **Why it matters:** Each drill costs a full comparison on a door (5 minutes, one at a time); the zone is only on ops live. Flags for the six range filters exist only through --request FILE.

### GAP-39 Recorder self-cost and settings history are readable nowhere

- **Should** (value 3, size M, 3 h, read only). "Did the recorder or a settings change cause this" and the footprint rule need a reader.
- **Phase:** P7, rc.95. **Backlog:** BL-698. **Depends on:** GAP-48.
- **Scope:** `unravis blackbox self` (cpu, heap, tick time) and `blackbox config-history` in the app CLI; both feed the Settings changes tab.
- **Out of scope:** Rollback (GAP-60).
- **Done, beyond the standard list:** Footprint report generated from the reader.
- **What's new:** plain text: "The recorder's own cost and settings history can be read."
- **Screen:** none. **Routes or code:** manifest `self` block, configchange history.
- **Why it matters:** "Did the recorder or a settings change cause this" and the footprint rule need a reader.

### GAP-40 SQL statement text (qtext) is recorded and never served

- **Won't** (value 3, size M, 3 h, needs the Opus security review first). Query text may be a deliberate privacy line; nothing is built until nachi decides.
- **Phase:** X, not scheduled. **Backlog:** BL-1066 (new). **Depends on:** Decision D3.
- **Scope:** Decision only: serve scrubbed statement text to the person (screen, CLI) and never to MCP, or keep it closed.
- **Out of scope:** Everything else.
- **Done, beyond the standard list:** The decision written down in docs.
- **What's new:** no note
- **Screen:** none. **Routes or code:** bbsql qtext (Deep profile, sql.queryText on).
- **Why it matters:** qhash points at a query; without the text a person cannot name it. Likely a deliberate privacy choice, not yet written down.

### GAP-41 "What happened" and "Latest compared" are browser maths

- **Could** (value 3, size M, 3 h, read only). The numbers are readable; only the plain-words summary is browser maths.
- **Phase:** C1, rc.98. **Backlog:** BL-1067 (new). **Depends on:** none.
- **Scope:** `blackbox happened --id --from --to` returning the same sentences from a shared Go function.
- **Out of scope:** New sentences.
- **Done, beyond the standard list:** Golden sentences equal the screen's.
- **What's new:** plain text: "The "What happened" summary is available from the command line."
- **Screen:** BlackboxCharts views. **Routes or code:** POST /api/blackbox/{id}/series.
- **Status (2026-12-22):** Built as BL-1067; what was and was not verified live is on that line in docs/BACKLOG.md.
- **Why it matters:** The series answer is there; the plain-words summary a person reads is not, so an AI re-derives it.

### GAP-42 Save what is recorded and the Disk choice

- **Should** (value 3, size M, 3 h, needs the Opus security review first). A plan that cannot be applied is half a twin; the save is window-only.
- **Phase:** P7, rc.95. **Backlog:** BL-610 (OPS-09). **Depends on:** OPS-09.
- **Scope:** `record set --yes` and `disks set --yes` really save, with the audit line and the rollback the recorder already has.
- **Out of scope:** Other settings.
- **Done, beyond the standard list:** Opus security review (OPS-09); BBM-1 rule updated; MCP stays plan-only.
- **What's new:** plain text: "What the recorder records can be saved from the command line."
- **Screen:** Record picker, Disk space dialog. **Routes or code:** POST /api/blackbox/this-pc/record, /disks.
- **Why it matters:** The CLI says --yes but only plans; the save is window only. A plan that cannot be applied is half a twin.

### GAP-43 Create, close, reopen a case

- **Should** (value 3, size M, 3 h, write: --yes + audit line). Prerequisite for import from the doors: no case, nowhere to put files.
- **Phase:** P6, rc.94. **Backlog:** BL-954. **Depends on:** OPS-09.
- **Scope:** `unravis cases create|close|reopen --yes`; no key operations; MCP and Code Mode plan-only.
- **Out of scope:** Archive, erase.
- **Done, beyond the standard list:** Audit line; ledger rows.
- **What's new:** plain text: "Cases can be created, closed and reopened from the command line."
- **Screen:** Create wizard, Close, Reopen. **Routes or code:** POST /api/cases, /close, /reopen.
- **Why it matters:** Prerequisite for import from the doors: no case, nowhere to put files. No key operations in the first cut.

### GAP-44 Add, edit, remove an audit source

- **Should** (value 3, size M, 3 h, write: --yes + audit line). File sources can go first; saves a trip to the window.
- **Phase:** P6, rc.94. **Backlog:** BL-955, BL-962. **Depends on:** OPS-09.
- **Scope:** `unravis sources add --file|--link NAME --yes`, edit and remove with `--yes`; connection add stays a refusal.
- **Out of scope:** Connection secrets.
- **Done, beyond the standard list:** Refusal names the screen path.
- **What's new:** plain text: "File sources can be added, edited and removed from the command line."
- **Screen:** Connections drawer, source wizard, Run analysis. **Routes or code:** POST /api/sources, PUT/DELETE /api/cases/{id}/sources/{sourceId}, DELETE /api/sources/{id}.
- **Why it matters:** File-based sources can go first. Connection sources hold a secret and stay on the screen by design.

### GAP-45 Recorder TLS for Redis and Mongo (CLI before screen)

- **Must** (value 3, size M, 3 h, write: --yes + audit line). The known example: a person on a TLS server is stuck on the screen (BL-1040 gave the exe the TLS flags only).
- **Phase:** P3, rc.91. **Backlog:** BL-1040. **Depends on:** prototype.
- **Scope:** TLS choice (off, system, custom CA, insecure) on the Connect Redis and Connect Mongo screens, in the exe's words; prototype first.
- **Out of scope:** Certificate management.
- **Done, beyond the standard list:** Prototype approved by nachi, then built; build-fidelity gate; exe help and screen words agree; no password in any command argument.
- **What's new:** screenshot or skeleton picture: "The Redis and MongoDB connect screens now offer TLS."
- **Screen:** Connect Redis, Connect Mongo (no TLS fields). **Routes or code:** unravis-blackbox set-redis-tls, set-redis-password --redis-tls, set-mongo-credentials --mongo-tls.
- **Why it matters:** The known example: the exe takes TLS mode, CA file and server name, but BlackboxRedisConnect and BlackboxMongoConnect have no TLS control, so a person on a TLS server is stuck on the screen.

### GAP-46 AI-readable mark of a saved Mongo source

- **Could** (value 3, size M, 3 h, needs the Opus security review first). A security policy only a command line can change; useful but rare.
- **Phase:** C2, rc.99. **Backlog:** BL-610 (OPS). **Depends on:** prototype.
- **Scope:** Prototype a toggle with the key keeper administrator check.
- **Out of scope:** MCP and Code Mode stay closed.
- **Done, beyond the standard list:** Prototype first; Opus review of the toggle.
- **What's new:** screenshot or skeleton picture: "A switch for the AI-readable mark."
- **Screen:** no toggle (matrix GUI cell is closed). **Routes or code:** unravis sources ai-readable mark|unmark|list.
- **Why it matters:** A security policy (which saved logins the AI reader may use) that only a command line can change.

### GAP-47 Saved Redis connections, Check connection, evidence open, audit-chain check, settings history

- **Should** (value 3, size M, 3 h, read only). Five built backends nobody can reach (BBRS-1, BBCHK-3, BL-349, BL-834, BL-698); they already have doors.
- **Phase:** P9, rc.97. **Backlog:** BBRS-1, BBCHK-3, BL-349, BL-834, BL-698. **Depends on:** prototypes.
- **Scope:** Each backend ships its screen from the approved prototype; no new doors needed.
- **Out of scope:** New features.
- **Done, beyond the standard list:** Each moves out of docs/ui/BACKEND-ONLY.md.
- **What's new:** screenshot or skeleton picture: "Saved Redis connections, check connection, evidence open, audit-log check and settings history screens."
- **Screen:** no screen yet. **Routes or code:** BBRS-1, BBCHK-3, BL-349, BL-834, BL-698 (docs/ui/BACKEND-ONLY.md).
- **Why it matters:** Five built backends with no way in for a person (the register `entrypoints.json` backendOnly list).

### GAP-48 Remote Blackbox settings history

- **Should** (value 3, size M, 3 h, read only). The route exists with no screen and no door; the tab was approved on 27 Nov.
- **Phase:** P7, rc.95. **Backlog:** BL-698. **Depends on:** none.
- **Scope:** The Settings changes tab and `unravis servers blackbox-history ID`, tool `servers_blackbox_history`.
- **Out of scope:** Rollback.
- **Done, beyond the standard list:** Re-check why the route is marked "holds a secret".
- **What's new:** screenshot or skeleton picture: "A Settings changes tab lists a remote recorder's changes."
- **Screen:** Settings changes tab (not built). **Routes or code:** GET /api/servers/{id}/blackbox/config-history.
- **Why it matters:** "Did a settings change cause it" cannot be answered anywhere (recorder agent finding 10). Route exists with no screen and no door.

### GAP-49 Install, start, stop, apply, update, remove, snapshot a recorder

- **Could** (value 3, size L, 6 h, needs the Opus security review first). The exe already does all of it; the gap is discoverability and the audit line.
- **Phase:** C3, rc.100. **Backlog:** BL-610 (OPS-05). **Depends on:** OPS-09.
- **Scope:** `unravis blackbox install|start|stop|apply|update|remove|snapshot` as thin calls to the exe with `--yes`; MCP and Code Mode refuse with a pointer.
- **Out of scope:** Secrets.
- **Done, beyond the standard list:** Opus review; guide points to the exe verbs.
- **What's new:** plain text: "The recorder can be managed from the `unravis` command."
- **Screen:** Place wizard, Update, Remove, Snapshot. **Routes or code:** /api/blackbox/this-pc/install, start, stop, apply, update, remove, snapshot; /pack.
- **Why it matters:** The exe already does all of it locally; `unravis` and the guide do not point to it, and remote use needs the audit line.

### GAP-50 Glossary and plain-words help as text

- **Could** (value 2, size S, 1 h, read only). The glossary a person reads is not available to an AI.
- **Phase:** C1, rc.98. **Backlog:** BL-1068 (new). **Depends on:** GAP-36.
- **Scope:** `unravis glossary [TERM]` generated from the same source as the screen; folded into the guide.
- **Out of scope:** New terms.
- **Done, beyond the standard list:** Same deck.
- **What's new:** plain text: "The glossary is available by command."
- **Screen:** Glossary, Tour, ELI10 toggle. **Routes or code:** none (static).
- **Why it matters:** `audit_get_guide` covers measurement words only; the glossary a person reads is not available to an AI.

### GAP-51 Ledger is stale for case series and events

- **Could** (value 2, size S, 1 h, read only). A ledger line, no behaviour.
- **Phase:** C1, rc.98. **Backlog:** BL-990 (OPS-R3b). **Depends on:** none.
- **Scope:** Update parity-routes.txt.
- **Out of scope:** New doors.
- **Done, beyond the standard list:** Ledger test green.
- **What's new:** no note
- **Screen:** -. **Routes or code:** GET /api/cases/{id}/series, /events (ledger: planned OPS-14).
- **Why it matters:** The reader at rest covers it; the ledger still says planned. Only the open-case path is missing.

### GAP-52 Case sampler and environments (small writes)

- **Could** (value 2, size S, 1 h, write: --yes + audit line). Small writes; the sampler changes what is collected.
- **Phase:** C3, rc.100. **Backlog:** BL-1069 (new). **Depends on:** OPS-09.
- **Scope:** `cases sampler get|set|clear` and `cases environments get|set` with `--yes`.
- **Out of scope:** Views.
- **Done, beyond the standard list:** Audit line.
- **What's new:** plain text: "Case sampler and environments can be set by command."
- **Screen:** Sampler card, environment tags. **Routes or code:** /api/cases/{id}/sampler, /environments.
- **Why it matters:** The sampler changes what is collected into a case.

### GAP-53 SQL grant scripts and access check

- **Could** (value 2, size S, 1 h, read only). Script text is not a secret; low value next to the recorder script.
- **Phase:** C3, rc.100. **Backlog:** BL-1070 (new). **Depends on:** none.
- **Scope:** `unravis connections grant-script KIND`; the access check reuses the saved login.
- **Out of scope:** Passwords.
- **Done, beyond the standard list:** No password input.
- **What's new:** plain text: "The SQL grant script is available by command."
- **Screen:** Connections drawer, grant script. **Routes or code:** GET /api/grant-scripts, POST /api/sql-connections/access.
- **Why it matters:** Script text is not a secret. `blackbox fix-script` covers the recorder; the audit-source side has nothing.

### GAP-54 Parity ledger and register drift

- **Could** (value 2, size S, 1 h, read only). Housekeeping; BL-957 already tracks it.
- **Phase:** C1, rc.98. **Backlog:** BL-957. **Depends on:** none.
- **Scope:** Give each of the 60 undecided routes a plan id or reason; mark this audit as the successor of ui-parity-gaps.md.
- **Out of scope:** Building any door.
- **Done, beyond the standard list:** Ledger test green.
- **What's new:** no note
- **Screen:** -. **Routes or code:** internal/server/testdata/parity-routes.txt, docs/ui/entrypoints.json, docs/blackbox/COVERAGE-MATRIX.md, docs/research/ui-parity-gaps.md.
- **Why it matters:** 60 routes are still "undecided"; `/api/analyze` is marked ui-only though it is built; planned OPS-03/OPS-14 rows are partly built; entrypoints lists the IIS log collector as CLI only; the 3 Dec gap list and the 28 Nov coverage matrix are stale.

### GAP-55 Logs and diagnostics reads

- **Could** (value 2, size S, 1 h, read only). Built for the AI; a person has no logs viewer, and nachi must decide if the CLI is the door.
- **Phase:** C1, rc.98. **Backlog:** BL-1022. **Depends on:** decision.
- **Scope:** A small "Logs and health" drawer or a written decision that the CLI is the door.
- **Out of scope:** New logging.
- **Done, beyond the standard list:** Prototype first if built.
- **What's new:** screenshot or skeleton picture: "A logs and health drawer."
- **Screen:** only /api/logs/info is read by the page. **Routes or code:** unravis logs list|tail|search, diag status|bundle, doctor.
- **Why it matters:** Built for the AI; a person on the screen has no logs viewer or bundle button.

### GAP-56 Update status and check (read)

- **Should** (value 2, size S, 1 h, read only). Fleet question "which servers are behind"; reads only.
- **Phase:** P8, rc.96. **Backlog:** BL-610 (OPS-04). **Depends on:** none.
- **Scope:** `unravis update status|check` (throw-away state, like `--check-update`) and tool `update_status`.
- **Out of scope:** Download or install.
- **Done, beyond the standard list:** No network write; guide line.
- **What's new:** plain text: "New `unravis update status` and `update check`."
- **Screen:** Updates panel, banner, tray (UpdatesPanel, UpdateBanner). **Routes or code:** GET /api/update/status, POST /api/update-check.
- **Why it matters:** Fleet question "which servers are behind". Reads only; no download.

### GAP-57 AI access: list hosts, stop and resume, evidence

- **Could** (value 2, size M, 3 h, needs the Opus security review first). List and the kill switch are cheap; approve from a CLI needs a decision.
- **Phase:** C2, rc.99. **Backlog:** BL-956, BL-349. **Depends on:** decision.
- **Scope:** `unravis grants list` and `unravis mcp stop|resume`; approve and revoke after the decision.
- **Out of scope:** Approving a host.
- **Done, beyond the standard list:** Opus review.
- **What's new:** plain text: "AI access can be listed and stopped by command."
- **Screen:** AI access panel (McpAccessPanel, McpApprovalCard). **Routes or code:** /api/mcp/profiles*, /stop, /resume, GET /api/mcp/evidence/{alias}.
- **Why it matters:** Matrix rows `grant.list|approve|revoke` have no command. List and the kill switch are cheap; approve from a CLI needs a decision.

### GAP-58 Ledger of findings and the checklist

- **Could** (value 2, size M, 3 h, write: --yes + audit line). An AI should read the ledger and may draft entries; a person approves.
- **Phase:** C2, rc.99. **Backlog:** BL-1071 (new). **Depends on:** OPS-09.
- **Scope:** `unravis ledger list`; writes behind `--yes`; MCP read and a draft-only tool.
- **Out of scope:** Reuse and copy-shared.
- **Done, beyond the standard list:** Audit line.
- **What's new:** plain text: "The findings ledger can be read by command."
- **Screen:** Ledger panel, checklist, copy shared, reuse. **Routes or code:** /api/cases/{id}/ledger*, /api/ledger*, /checklist*.
- **Why it matters:** Where findings are kept. An AI should read it first and may draft entries; a person approves.

### GAP-59 User pages do not name the doors

- **Could** (value 2, size M, 3 h, read only). Words around the doors; nothing breaks without it.
- **Phase:** C1, rc.98. **Backlog:** BL-1072 (new). **Depends on:** GAP-36.
- **Scope:** A "Doors" paragraph per user page and a page for the analysis screens; a drift test that each page names its twin.
- **Out of scope:** Rewriting pages.
- **Done, beyond the standard list:** First-time-reader review.
- **What's new:** plain text: "User pages name the command and AI tool for each screen."
- **Screen:** -. **Routes or code:** docs/user/{blackbox,sources,cases,logs}.md; no page for the analysis screens.
- **Why it matters:** Only connect-ai.md covers the doors. The main investigation screen has no listed user page and so no twin note; no test requires one.

### GAP-60 Recorder bundle, config history and rollback, probes

- **Could** (value 2, size M, 3 h, write: --yes + audit line). Exe only; useful after a bad settings change.
- **Phase:** C2, rc.99. **Backlog:** BL-1073 (new). **Depends on:** GAP-48.
- **Scope:** Screen: Settings changes tab with rollback; doors: `blackbox config history` first.
- **Out of scope:** Probes.
- **Done, beyond the standard list:** Opus review of rollback.
- **What's new:** screenshot or skeleton picture: "Roll back a recorder settings change from the screen."
- **Screen:** none (snapshot exists). **Routes or code:** unravis-blackbox bundle, config history|rollback|validate, vm-probe, diag-probe, sql-fetch-cert.
- **Why it matters:** Exe only. The history and rollback are what a person needs after a bad settings change.

### GAP-61 Update history, settings and offline folder verify

- **Could** (value 2, size M, 3 h, read only). Why is this server on rc.N and not rc.N+1.
- **Phase:** C2, rc.99. **Backlog:** BL-610 (OPS-04). **Depends on:** GAP-56.
- **Scope:** `unravis update history|settings get` and `update verify-folder DIR`.
- **Out of scope:** Install.
- **Done, beyond the standard list:** No network write.
- **What's new:** plain text: "Update history and offline folder verify by command."
- **Screen:** Update history list, settings, "update from folder". **Routes or code:** PUT /api/update/settings, /api/update/result/dismiss; setup --verify FOLDER.
- **Why it matters:** Why is this server on rc.N and not rc.N+1 (paused, blocked, staged).

### GAP-62 Export, case report

- **Won't** (value 2, size L, 6 h, write: --yes + audit line). Writes a file with case data; high effort, low investigation value.
- **Phase:** X, not scheduled. **Backlog:** BL-955. **Depends on:** OPS-09.
- **Scope:** unravis export preview|run --yes.
- **Out of scope:** Everything.
- **Done, beyond the standard list:** Scrub step must run.
- **What's new:** no note
- **Screen:** Export panel (preview, confirm, file), case report. **Routes or code:** /api/export*, /api/cases/{id}/export, /report.
- **Why it matters:** Output of an investigation. Writes a file with case data, so the scrub step must run and a person confirms.

### GAP-63 Download, install, roll back, skip

- **Won't** (value 2, size L, 6 h, needs the Opus security review first). Needs OPS-S1 and the Opus review first (BL-956).
- **Phase:** X, not scheduled. **Backlog:** BL-956. **Depends on:** OPS-S1, review.
- **Scope:** `unravis update apply|rollback --yes`.
- **Out of scope:** Everything.
- **Done, beyond the standard list:** Signed only; dry run default; health gate.
- **What's new:** no note
- **Screen:** Update now, roll back. **Routes or code:** POST /api/update/download, /install.
- **Why it matters:** Operations value, high risk. Signed only, dry run default, health gate. Not before the review.

### GAP-64 Code Mode settings and cancel a run

- **Won't** (value 1, size S, 1 h, write: --yes + audit line). Value 1; switching on stays with the owner.
- **Phase:** X, not scheduled. **Backlog:** BL-610 (OPS-15). **Depends on:** none.
- **Scope:** `unravis code settings get`.
- **Out of scope:** Set.
- **Done, beyond the standard list:** None.
- **What's new:** no note
- **Screen:** Code Mode popup (CodeModePopup). **Routes or code:** GET/PUT /api/code/settings, POST /api/code/runs/{id}/cancel.
- **Why it matters:** `code run|types` exist. Switching it on stays with the owner.

### GAP-65 Forget a saved remote Blackbox

- **Won't** (value 1, size S, 1 h, write: --yes + audit line). Value 1; removes a list entry only.
- **Phase:** X, not scheduled. **Backlog:** BL-610 (OPS-14). **Depends on:** none.
- **Scope:** `unravis blackbox forget ID --yes`.
- **Out of scope:** The recorder.
- **Done, beyond the standard list:** None.
- **What's new:** no note
- **Screen:** Place a Blackbox. **Routes or code:** DELETE /api/blackbox/{id}.
- **Why it matters:** Removes a list entry only; the recorder is untouched.

### GAP-66 Archive, restore, free space, erase, orphan files

- **Won't** (value 1, size L, 6 h, write: --yes + audit line). Destroys data; window only is the safer door.
- **Phase:** X, not scheduled. **Backlog:** BL-955. **Depends on:** OPS-09.
- **Scope:** cases archive|restore|free|erase --yes.
- **Out of scope:** Everything.
- **Done, beyond the standard list:** Dry run first.
- **What's new:** no note
- **Screen:** Archive, Erased list, Free space. **Routes or code:** /api/cases/{id}/archive, restore-*, free, DELETE /api/cases/{id}, /orphan-files, /erased/{id}.
- **Why it matters:** Housekeeping; destroys data. CLI only, dry run first, never MCP or Code Mode.

## Closed on purpose

These hold a secret or a trust decision. Parity means a refusal text that names the screen path (and the exe verb where one exists), not a command.

| # | What | Routes | Note |
|---|---|---|---|
| DSG-01 | Add, edit, remove a server; secrets; host key pin and replace | POST/PATCH/DELETE /api/servers*, PUT secret, /host-keys, /pin, /replace-key, /machines, /sources | Check each refusal names the screen path (Home > More > Servers). |
| DSG-02 | Recorder logins, read key, remote Blackbox add and test | /api/blackbox/this-pc/(sql\|redis\|mongo)/*, /reveal-key, PUT /{id}/key, POST /api/blackbox, /test, /check-connection | Check every refusal names the screen path and the exe verb; rc.89 added the password prompt to the uk-01 command. |

Also closed: payloads and record detail, case key and master key, key keeper, saved connection passwords, opening a folder on this PC, and the page's own plumbing routes.

## Counts behind this audit

| Source | Number |
|---|---|
| Routes in the parity ledger | 222: 27 cli, 64 planned (OPS-03 to OPS-15), 131 ui-only (42 secret or credential, 60 undecided, 29 other) |
| MCP tools, Code Mode functions, CLI commands | 38, 38 and 63 (`docs/llms.txt`); `MCP.md` still says 33 tools |
| Recorder collectors in the register | 22 (21 reach a screen, IIS log is listed as command line only: stale) |
| Help debt | 21 commands without an example, 10 MCP inputs without a description |
| Built backends with no screen | 5 (BBRS-1, BBCHK-3, BL-349, BL-834, BL-698) |

## What was checked and what was not

- Route level: `parity-routes.txt`, `docs/ui/entrypoints.json`, `internal/clicap/matrix.go`, `commands.golden`, `unravis.d.ts`, `docs/ops/CLI-PARITY-PLAN.md`, BL-610 and BL-950 to BL-963. Two read-only code reads (recorder read-back; UI features, query inputs, help) wrote full tables with file and line citations; their findings are folded into the gap detail.
- **Not done:** nothing was run on live data, so no row says "live verified"; the recorder read has "inference" notes about the chart's numeric walk that need one live series call per group before building. The sizes and hours are estimates on the RC87 scale (S 1, M 3, L 6), not measured.
- **Out of scope:** the Homestretch and factory board products, the installer window and the tray menu.
- The MoSCoW ratings and phases are one reviewer's proposal; nachi has not seen the five decisions yet.
