# MCP tool changelog

What changed in the tools the Unravis MCP server offers, one section per contract version. The server reports the current number and the tool names in its `initialize` reply, under `capabilities.experimental.unravis` (`contractVersion` and `tools`; names only, no identifiers, paths or user data). `serverInfo.version` is the build's version (the one `unravis version` prints; `dev` for an unstamped build).

**When to bump** (`ContractVersion` in `internal/mcp/contract.go`): add 1 when a tool is added, removed or renamed, or when its input or output changes in a way an existing caller could trip over (a new required argument, a removed or retyped field). A new optional argument or a clearer description needs no bump. A bump needs a new section here, newest first, in the exact format below; never edit an older section. `TestBL893ChangelogMatchesContract` (`internal/mcp/contract_test.go`) fails when the newest section's number is not `ContractVersion`, or when its tool lists differ from the tools the server registers. The test compares names only; a schema change under the same names is for the author to bump and the reviewer to check.

Format of a section, read by the test: a `## Contract N` heading, a `Tools:` line (the tools, in the order `tools/list` returns them) and a `Code mode adds:` line (the two tools a code-mode server adds after them), each name in backticks, then free text.

## Contract 15

GAP-17 (BL-1055): adds the read-only tool `blackbox_get_facts`. It gives the newest server facts reading of one Blackbox (by `id` or `host`) in a window of at most 24 hours, and what changed between the hourly readings: boot time (a restart), pending reboot, the services of the stack (state and start mode), certificate end dates, the .NET, IIS, SQL Server and OS versions and the time zone. The recorder already records these once an hour; nothing new is collected. A certificate is given by the first 8 characters of its fingerprint, its end date, days left and a state (`ok`, `ends-soon`, `expired`), never its subject. Like the other Blackbox reads it is refused to a host with a limited source grant, and counts toward the 6 Blackbox calls a minute.

Tools: `audit_get_activity`, `audit_get_guide`, `audit_list_sources`, `audit_compare`, `audit_get_groups`, `audit_get_timeline`, `audit_compare_timelines`, `audit_get_requests`, `audit_get_slowest`, `audit_get_breakdown`, `blackbox_get_status`, `blackbox_get_series`, `blackbox_get_events`, `blackbox_get_facts`, `blackbox_get_coverage`, `blackbox_list_items`, `blackbox_get_record`, `blackbox_set_record`, `blackbox_get_disks`, `blackbox_plan_disks`, `blackbox_check_connection`, `blackbox_get_fix_script`, `blackbox_doctor`, `connections_list`, `connections_forget`, `servers_list`, `servers_browse`, `servers_plan`, `cases_list`, `cases_show`, `audit_get_source_coverage`, `audit_get_patterns`, `audit_get_call_trace`, `ops_blackbox`, `ops_coverage`, `ops_case`, `ops_audit`, `ops_live`, `logs_list`, `logs_tail`, `logs_search`, `diag_status`, `diag_bundle`

Code mode adds: `unravis_types`, `unravis_execute`

## Contract 14

GAP-08 (BL-610, OPS-13): adds the read-only tool `audit_get_call_trace`, the MCP door of the Slow call screen's trace. It places one audited call (`sourceId` and `id` from `audit_get_slowest` or `audit_get_requests`) on a clock and reads the SQL, Mongo, Redis, IIS and other lanes of an open case around it (`caseId` from `cases_list`; without one every lane says `no-case`), with the automatic checks, through the app's own `POST /api/call-trace` and `POST /api/cases/{id}/call-trace` routes, so the merge is the screen's. `windowMinutes` (1 to 30, default 2) is the margin on each side. Read-only: no payload, URL, user, IP address or query text is returned; the call's names, lane labels, source names and check texts are untrusted and listed in `untrusted.paths`; the call carries an `evidenceRef` on a bridge that mints them, and each event its evidence `id`. Caps: 8 lanes, 60 events a lane, 24 checks; `truncated` says a list was cut or an event read hit its cap. 30 calls a minute, one at a time. Refused on a scoped bridge. A tool added: contract 14.

Tools: `audit_get_activity`, `audit_get_guide`, `audit_list_sources`, `audit_compare`, `audit_get_groups`, `audit_get_timeline`, `audit_compare_timelines`, `audit_get_requests`, `audit_get_slowest`, `audit_get_breakdown`, `blackbox_get_status`, `blackbox_get_series`, `blackbox_get_events`, `blackbox_get_coverage`, `blackbox_list_items`, `blackbox_get_record`, `blackbox_set_record`, `blackbox_get_disks`, `blackbox_plan_disks`, `blackbox_check_connection`, `blackbox_get_fix_script`, `blackbox_doctor`, `connections_list`, `connections_forget`, `servers_list`, `servers_browse`, `servers_plan`, `cases_list`, `cases_show`, `audit_get_source_coverage`, `audit_get_patterns`, `audit_get_call_trace`, `ops_blackbox`, `ops_coverage`, `ops_case`, `ops_audit`, `ops_live`, `logs_list`, `logs_tail`, `logs_search`, `diag_status`, `diag_bundle`

Code mode adds: `unravis_types`, `unravis_execute`

## Contract 13

BL-1100: adds the read-only tool `blackbox_doctor`. It checks every dependency of the Blackbox recorder on the machine the app runs on (service, settings, recording folder, disk, SQL, MongoDB, Redis) and names the reason and the fix steps for each problem. No argument. Like the other this-PC tools it is refused to a host with a limited source grant. A recorder too old to run the doctor answers `supported: false`.

BL-1107 (additive): `blackbox_doctor` now also returns a read-only `plan` array listing the fixes the Unravis app (Check this PC) could run after you approve the Windows prompt; nothing in this tool can run a fix.

BL-1117 (additive): `blackbox_doctor` now accepts an optional `only` array (up to 12 closed doctor check ids, unique) to re-check a subset (sets `partial: true` and echoes `only`), and attaches an optional read-only `sqlPort` block (`{found, candidates[] {port, source, listening, dynamic}}`, no instance names or server `say` text) via an uncounted second read when a plan item has `needsPort`.

BL-1119 (additive, no schema change): `blackbox_get_events` marker `recordId`s now also reflect the marker's detail (never shown), so markers that differ only by detail no longer share one id; markers without detail keep their ids.

Tools: `audit_get_activity`, `audit_get_guide`, `audit_list_sources`, `audit_compare`, `audit_get_groups`, `audit_get_timeline`, `audit_compare_timelines`, `audit_get_requests`, `audit_get_slowest`, `audit_get_breakdown`, `blackbox_get_status`, `blackbox_get_series`, `blackbox_get_events`, `blackbox_get_coverage`, `blackbox_list_items`, `blackbox_get_record`, `blackbox_set_record`, `blackbox_get_disks`, `blackbox_plan_disks`, `blackbox_check_connection`, `blackbox_get_fix_script`, `blackbox_doctor`, `connections_list`, `connections_forget`, `servers_list`, `servers_browse`, `servers_plan`, `cases_list`, `cases_show`, `audit_get_source_coverage`, `audit_get_patterns`, `ops_blackbox`, `ops_coverage`, `ops_case`, `ops_audit`, `ops_live`, `logs_list`, `logs_tail`, `logs_search`, `diag_status`, `diag_bundle`

Code mode adds: `unravis_types`, `unravis_execute`

## Contract 12

BL-1047: `audit_compare` and `audit_get_groups` now declare `impact` as the default on the `sort` input itself. CLI help and Code Mode types also show the default. The existing `sort` answer field lists its supported values in the output schemas. Impact still comes from the dashboard's extra-waiting calculation. Groups tied on impact now rank by current request count first, as on the screen, which can change which rows appear on a page.

Tools: `audit_get_activity`, `audit_get_guide`, `audit_list_sources`, `audit_compare`, `audit_get_groups`, `audit_get_timeline`, `audit_compare_timelines`, `audit_get_requests`, `audit_get_slowest`, `audit_get_breakdown`, `blackbox_get_status`, `blackbox_get_series`, `blackbox_get_events`, `blackbox_get_coverage`, `blackbox_list_items`, `blackbox_get_record`, `blackbox_set_record`, `blackbox_get_disks`, `blackbox_plan_disks`, `blackbox_check_connection`, `blackbox_get_fix_script`, `connections_list`, `connections_forget`, `servers_list`, `servers_browse`, `servers_plan`, `cases_list`, `cases_show`, `audit_get_source_coverage`, `audit_get_patterns`, `ops_blackbox`, `ops_coverage`, `ops_case`, `ops_audit`, `ops_live`, `logs_list`, `logs_tail`, `logs_search`, `diag_status`, `diag_bundle`

Code mode adds: `unravis_types`, `unravis_execute`

## Contract 11

BL-1047 and BL-1050 (gap audit GAP-01 and GAP-04): `audit_compare` and `audit_get_groups` rank by `impact` by default, and `audit_compare` returns the first-view fields of the dashboard.

- `sort` has a new value, `impact` (the extra waiting: the current mean minus the reference mean, times the current request count; `impactMs` on a group), and it is now the default for `audit_compare` and `audit_get_groups`, the order the screen's "Extra waiting" uses. `p95_delta_ms`, `p95_ratio` and `current_count` still work when named. A caller that sent no `sort` now gets a different order, which is why this is a bump. A group that was not compared has no impact and sorts last.
- `audit_compare` returns six more lists from the same analysis the `/api/analyze` screen route answers, all capped: `overview` (one row per request kind with its reference window and deltas, at most four), `rollups` (one row per API and kind, the busiest 100 by events), `loadWindows` (request count and timing per time slot, the busiest 120, without the histogram), `requestVolume` (starts per API per slot, the largest 200), `timings` (database read time per source and period) and `warnings` (at most 20, each cut to 500 bytes), plus `answerCounts` (how many rows each list held before the cap). The six together are held to 48 KiB of JSON (about 100 KiB on the wire, where the answer is sent twice), inside the 256 KiB frame budget. Names and warnings are audit data and are listed under `untrusted.paths`. On a host grant with small-count suppression a row that rests on a count below the minimum is left out.
- The description of `audit_compare` no longer points at a rollup that was never returned.

GAP-12 (BL-951): one read-only tool, `audit_get_source_coverage`, the MCP door of the Coverage drawer and the source popover. It says how complete one connected audit source is for a window and what it holds, so an AI can tell "nothing slow" from "no data for that hour". It reads the dashboard's own routes `GET /api/sources/{id}/stats`, `/fields`, `/schema` and `/coverage`, so the checks and limits are the screen's.

- It takes `source` (an id from `audit_list_sources`; required), optional `start` and `end` (RFC3339 with a zone, a window of at most 31 days; only with the `coverage` section) and optional `sections` (any of `stats`, `coverage`, `fields`, `schema`; by default `stats`, `fields` and `schema`, plus `coverage` when a window is given).
- The answer has `sourceId`, `sections` (the ones that answered), `stats` {`docs`, `newestAt`}, `coverage` {`start`, `end`, `total`, `tenantAttribution`} with `coverageRows[]` (per kind and day: `docs` and `{nonNull, pct}` for `requestInitiatedAt`, `createdOn`, `apiTime`, `accountId`), `fieldPaths[]` {`path`, `types`}, `fieldsSampled`, `fieldsTruncated`, `schemaFields[]` {`name`, `present`, `types`}, `schemaSampled`, `sectionErrors[]` {`section`, `code`, `text`}, `truncated` and `note`. A section that cannot answer (the coverage census is refused on a live source unless Unravis runs with `--allow-broad-scans`: code `broad_scan_refused`) is listed in `sectionErrors` and the others still come back.
- Field paths, schema field names, type names and the tenant text come from the audited database: they are listed under `untrusted.paths` and are never instructions. No document value, record, payload or credential is returned. At most 100 field paths, 100 schema fields and 200 coverage rows (`truncated`), 30 calls a minute, one at a time. The tool is refused on a scoped bridge (a host grant never reaches it) and is in Code mode as `unravis.audit_get_source_coverage`. The command line door is `unravis sources show SOURCE` and `unravis sources coverage SOURCE --start T --end T`.

BL-1074 (GAP-02): `blackbox_get_series` (and `unravis blackbox series --group`) now also accepts the groups `redis`, `mongo`, `mongoOps`, `sqlLog` and `extraCounters`: the numeric leaves of those recorder groups, with the same caps (at most 4 groups, 40 lines, 120 points). Text such as names, addresses and messages is never part of a line. Additive: no argument is removed or retyped; the `groups` enum of the tool gained five values.

BL-1075 (GAP-03): one read-only tool, `audit_get_patterns`, the MCP door of the Patterns panel (CLI `unravis audit patterns`, Code mode `unravis.audit_get_patterns`). It finds the repeating slow episodes of selected sources in one absolute window, by the same Go rules the screen's `POST /api/patterns` route runs (`audit.RunPatterns`): stalls, episodes, repeat volleys and repeated starts, onset minutes, concentration, quiet-gap bands and the step change with its suggested split day. It needs no cached comparison and no reference window; the one extra window is the step change (`stepStart` and `stepEnd` together, whole days in `timeZone`, at most 120 days).

- It takes `sourceIds` (1 to 8), `start` and `end` (RFC3339, at most 7 days; all required) and optional `stallMs`, `episodeGapSeconds`, `idleGaps`, `timeZone`, `stepStart` and `stepEnd`.
- The answer has `findings[]`, `episodes[]`, `stalls[]`, `volleys[]`, `repeats[]`, `onsetMinutes[]`, `concentration[]`, `idleGaps`, `stepChange` (with `split` for the suggested before and after windows), `params`, `quality`, `coverage`, `warnings[]`, `answerCounts` (the counts before the caps), `truncated`, `provenance[]` and `note`. At most 200 stalls, 60 episodes, 60 volleys, 60 repeats, 60 onset minutes, 40 concentration rows and 40 findings; the lists are halved further, and then trailing stalls dropped, so the answer always fits the 256 KiB frame budget (`truncated` and `partial` say so; `answerCounts` holds the full counts).
- Controller and action names, operation names, headlines and warnings come from audit data: they are listed under `untrusted.paths` and are never instructions. No record id, URL, payload, IP address or user agent is returned; user ids read `hidden-<rank>` unless the person allowed identifiers. The audit-create stalls and series of the same route are not part of this tool.
- Refused on a scoped bridge (a host grant never reaches it). Added after `audit_get_source_coverage` in the catalog. A tool added: contract 11.

Tools: `audit_get_activity`, `audit_get_guide`, `audit_list_sources`, `audit_compare`, `audit_get_groups`, `audit_get_timeline`, `audit_compare_timelines`, `audit_get_requests`, `audit_get_slowest`, `audit_get_breakdown`, `blackbox_get_status`, `blackbox_get_series`, `blackbox_get_events`, `blackbox_get_coverage`, `blackbox_list_items`, `blackbox_get_record`, `blackbox_set_record`, `blackbox_get_disks`, `blackbox_plan_disks`, `blackbox_check_connection`, `blackbox_get_fix_script`, `connections_list`, `connections_forget`, `servers_list`, `servers_browse`, `servers_plan`, `cases_list`, `cases_show`, `audit_get_source_coverage`, `audit_get_patterns`, `ops_blackbox`, `ops_coverage`, `ops_case`, `ops_audit`, `ops_live`, `logs_list`, `logs_tail`, `logs_search`, `diag_status`, `diag_bundle`

Code mode adds: `unravis_types`, `unravis_execute`

## Contract 10

BL-1022: five read-only tools that are the MCP door of `unravis logs` and `unravis diag` (docs/ops/LOGS-AND-DIAGNOSTICS.md): `logs_list`, `logs_tail`, `logs_search`, `diag_status` and `diag_bundle`. They let an AI that is helping fetch Unravis's own logs and a one-page health picture itself, instead of asking the person to run a command and paste the output. Like the ops tools they start the signed `bin\unravis.exe logs ... --json` (or `diag ...`) as a child process with a fixed argument list, so the command line's rules hold by construction.

- `logs_list` and `diag_status` take no input. `logs_tail` takes `kind` (`app`, `crash`, `setup` or `blackbox`; required) and optional `file` (0 is the newest), `lines` (1 to 500), `level`, `since` and `until`. `logs_search` takes the same plus `text` (required, a literal of 2 to 128 characters). `diag_bundle` takes optional `linesPerLog` (1 to 200). A log is named by its kind and a file by its number: no path, no file name, no pattern is accepted.
- Every line is scrubbed of secrets before it is counted, searched or shown, and every line is untrusted text: the envelope lists `data.lines[].text` (and `data.tails` for `diag_bundle`, `data.logs[].files[].name` for `logs_list`) under `untrusted.paths`. `coverage` partial means a cap cut the answer (at most 8 MiB read, 500 lines, about 96 KiB out): ask for fewer lines or a narrower range.
- The administrator-only logs are not reachable here (`unravis ops logs` serves them). The tools are refused on a scoped bridge, share the 12 calls a minute and the one-call-at-a-time limit of the ops tools, and never change anything. They are in Code mode as `unravis.logs_list`, `unravis.logs_tail`, `unravis.logs_search`, `unravis.diag_status` and `unravis.diag_bundle`.
- BL-1076: `blackbox_get_coverage` (and `unravis ops coverage`) `stale` flag for sparse data types (`events` and `sql`) now follows the host heartbeat (`host_metrics`): a quiet `events` or `sql` type while `host_metrics` is fresh is not stale; `host_metrics` and `processes` keep the 5 minute rule, and SQL health itself remains the `sql` verdict. Behaviour refinement: no contract bump.

Tools: `audit_get_activity`, `audit_get_guide`, `audit_list_sources`, `audit_compare`, `audit_get_groups`, `audit_get_timeline`, `audit_compare_timelines`, `audit_get_requests`, `audit_get_slowest`, `audit_get_breakdown`, `blackbox_get_status`, `blackbox_get_series`, `blackbox_get_events`, `blackbox_get_coverage`, `blackbox_list_items`, `blackbox_get_record`, `blackbox_set_record`, `blackbox_get_disks`, `blackbox_plan_disks`, `blackbox_check_connection`, `blackbox_get_fix_script`, `connections_list`, `connections_forget`, `servers_list`, `servers_browse`, `servers_plan`, `cases_list`, `cases_show`, `ops_blackbox`, `ops_coverage`, `ops_case`, `ops_audit`, `ops_live`, `logs_list`, `logs_tail`, `logs_search`, `diag_status`, `diag_bundle`

Code mode adds: `unravis_types`, `unravis_execute`

## Contract 9

OPS-R4b-5 (BL-990): one more read-only tool, `ops_live`, the MCP door of `unravis ops live` (docs/ops/OPS-READER-SPEC.md section 6). It asks the Unravis key keeper of this PC for ONE typed read of ONE saved MongoDB audit source that an administrator marked AI-readable, through the signed `bin\unravis.exe ops live --json` run as a child process, exactly like the four ops tools of contract 7 (a fixed argument list built from typed, validated input, a scrubbed environment, no stdin, 90 seconds, one call at a time, 12 a minute, `--max-bytes-out 98304`, refused on a scoped bridge). The tool never takes a password, a query, a file or a path. Not checked against a real key keeper service or a real MongoDB source yet.

- `ops_live` takes `source` (the saved link id), `op` (`analyze`, `requests`, `slowest`, `activity`, `breakdown`, `coverage`, `stats` or `rollup`), `from` and `to` (required UTC times, at most 24 hours), and optional `kind`, `outcome`, `controller`, `action`, `metric`, `bucketSeconds`, `limit`, `dim` (required for `breakdown`), `top`, `zone` and `slowMs`. An input the operation does not read is refused by the reader.
- The answer has the same envelope as the other ops tools. `data` is `{"op": ..., "answer": ...}`, where `answer` is the keeper's projected answer (no user, address, browser, payload or record text). Unlike the other ops tools it passes text: controller and action names and URL paths come from the audited application, so they are scrubbed of secrets and the envelope lists `data.answer` under `untrusted.paths`. A refused source, an operation that is not allowed and a caller the keeper does not trust all answer the same fixed sentence (wire code `permission_required`); a busy keeper is `query_budget_exceeded` (the code the other ops tools use for busy); a keeper that is not running is `backend_unavailable` (retry). An answer too large for the 96 KiB frame comes back `partial` with an empty `data`: lower `limit` or `top`.
- The other four ops tools still refuse an answer that carries untrusted text. `ops_live` is in Code mode as `unravis.ops_live`.

Tools: `audit_get_activity`, `audit_get_guide`, `audit_list_sources`, `audit_compare`, `audit_get_groups`, `audit_get_timeline`, `audit_compare_timelines`, `audit_get_requests`, `audit_get_slowest`, `audit_get_breakdown`, `blackbox_get_status`, `blackbox_get_series`, `blackbox_get_events`, `blackbox_get_coverage`, `blackbox_list_items`, `blackbox_get_record`, `blackbox_set_record`, `blackbox_get_disks`, `blackbox_plan_disks`, `blackbox_check_connection`, `blackbox_get_fix_script`, `connections_list`, `connections_forget`, `servers_list`, `servers_browse`, `servers_plan`, `cases_list`, `cases_show`, `ops_blackbox`, `ops_coverage`, `ops_case`, `ops_audit`, `ops_live`

Code mode adds: `unravis_types`, `unravis_execute`

## Contract 8

Adds two read-only Blackbox tools for the Disk space card (FID-22): `blackbox_get_disks` (which drives and shares the card watches: the saved choice of recording drive only, every fixed drive or chosen letters plus any share or folder paths; the local drives of this PC; and the rows the recorder reports for each, with state ok, waiting, unreachable or skipped) and `blackbox_plan_disks` (a plan of a whole choice: it says what would change and writes nothing, refuses a bad path with the plain reason and the entry that is wrong, and with `check` true starts a read of each new share that never waits: state waiting means ask again, and a slow share is never an error). Saving the choice stays in the Blackbox page of the app. Both read the Blackbox on this PC only, share the other Blackbox tools' rate limit and are refused on a scoped bridge. Existing tools are unchanged.

Tools: `audit_get_activity`, `audit_get_guide`, `audit_list_sources`, `audit_compare`, `audit_get_groups`, `audit_get_timeline`, `audit_compare_timelines`, `audit_get_requests`, `audit_get_slowest`, `audit_get_breakdown`, `blackbox_get_status`, `blackbox_get_series`, `blackbox_get_events`, `blackbox_get_coverage`, `blackbox_list_items`, `blackbox_get_record`, `blackbox_set_record`, `blackbox_get_disks`, `blackbox_plan_disks`, `blackbox_check_connection`, `blackbox_get_fix_script`, `connections_list`, `connections_forget`, `servers_list`, `servers_browse`, `servers_plan`, `cases_list`, `cases_show`, `ops_blackbox`, `ops_coverage`, `ops_case`, `ops_audit`

Code mode adds: `unravis_types`, `unravis_execute`

## Contract 7

OPS-R5 (BL-990): four read-only tools that are the MCP door of the one-shot reader `unravis ops` (docs/ops/OPS-READER-SPEC.md): `ops_blackbox`, `ops_coverage`, `ops_case` and `ops_audit`. They read what this PC's own Unravis recorded (the Blackbox recording files, the case files, the recorded case events), as `unravis ops ...` does on the command line, and they do it by starting that command line (the signed `bin\unravis.exe` next to the app, never a path from the caller) with a fixed argument list built from typed input, so the reader's caps, its slots, its audit line and its marking of text all apply.

- `ops_blackbox` takes `from` and `to` (required UTC times) and optional `groups` (at most 4 names), `events` and `summary`. `ops_coverage` takes `from` and `to`. `ops_audit` takes `from`, `to` and optional `source` and `kind`. `ops_case` takes `action` (`list`, `show`, `series` or `events`), and for the actions that need them `id`, `from`, `to`, `bucket` (`series`), `source` and `kind`; an input the action does not take is refused.
- Every answer is `operation`, `coverage` (`complete` or `partial`; partial means a cap cut it and exit code 7 of the reader), `truncated` (the caps that were hit, or null), `data` (exactly the data object the command line prints) and `note`. Never returned: the text of a case or a recording (there is no include-text input, and an answer that is marked as holding untrusted text is refused), a path, an address, a key. A sealed case answers locked and nothing else; a case the app has open answers case-in-use as a partial answer.
- All four are refused on a scoped bridge (a host with a limited grant), share one limit of 12 calls a minute, one at a time, and never change anything. They are in Code mode as `unravis.ops_blackbox`, `unravis.ops_coverage`, `unravis.ops_case` and `unravis.ops_audit`.

Tools: `audit_get_activity`, `audit_get_guide`, `audit_list_sources`, `audit_compare`, `audit_get_groups`, `audit_get_timeline`, `audit_compare_timelines`, `audit_get_requests`, `audit_get_slowest`, `audit_get_breakdown`, `blackbox_get_status`, `blackbox_get_series`, `blackbox_get_events`, `blackbox_get_coverage`, `blackbox_list_items`, `blackbox_get_record`, `blackbox_set_record`, `blackbox_check_connection`, `blackbox_get_fix_script`, `connections_list`, `connections_forget`, `servers_list`, `servers_browse`, `servers_plan`, `cases_list`, `cases_show`, `ops_blackbox`, `ops_coverage`, `ops_case`, `ops_audit`

Code mode adds: `unravis_types`, `unravis_execute`

## Contract 6

BL-951 part 2: two read-only Cases tools, `cases_list` and `cases_show`, the Cases home's own list and one case, without the screen. They read the dashboard's `GET /api/cases` and `GET /api/cases/{id}` over the bridge, so they get the screen's checks (the master key lock, a case whose own key is locked, an unknown id, a busy case), because the stdio MCP process holds no case store.

- `cases_list` takes optional `archived` (true lists the archived cases, 50 to a page) and `offset` (cases to skip: of the archived list, which the route pages 50 at a time, or of the other cases, which the route answers in one list and the tool pages 200 at a time). It returns `cases` (at most 200; `truncated` is true when more follow, so ask again with `offset` plus the cases returned), `total`, `truncated`, `archivedTotal`, `offset`, `pageSize`, `erased` (erase notices: id and UTC time) and `oldCases`. Each case has `id`, `title`, `created` and `closed` (RFC3339 UTC, or null), `bytes`, `imports`, `ownKey`, `keyLocked`, `archived`, `missing` and `untrustedFolder`.
- `cases_show` takes the case `id` and returns the same fields plus `envs`, `sources` and `history` (the newest 100 lines of kind and UTC time, oldest first; `truncated` is true, and the envelope says `partial`, when older lines were left out).
- Every row carries a stable `recordId` (`case:<id>`, `history:<id>:<UTC time>:<short hash of the kind>`, `erased:<id>:<UTC time>`): the same case read again gives the same ids. Titles are typed by the person and sit at declared untrusted paths. Never returned: the key ending, folder paths, archive file names, request ids, retry lists, ledger text, import content and the detail of a history line.
- Both are refused on a scoped bridge (a host with a limited grant), share one limit of 30 Cases calls a minute, one at a time, and never make, close, reopen, archive, free, export or erase a case. They read through the app's own route, so the app may run its usual upkeep as it does when the case is opened in the window: finishing a half-done erase or free, repairing a half-finished key change, building a case's helper indexes, closing Code mode run records left open, and logging that the case was opened. Existing tools are unchanged.
  - `blackbox_get_coverage` items gained two optional objects, `sql` (the SQL rights verdict: `ready`, `too-many-rights`, `needs-grant`, `denied`, `not-installed`, `not-recording` or `not-reported`, with a fixed `say` sentence and its `source`) and `retention` (`keepDays`, `maxGB`, `bytes`, `earliest`, `targetFrom`, `limitedBy`). Additive output fields: no contract bump.

Tools: `audit_get_activity`, `audit_get_guide`, `audit_list_sources`, `audit_compare`, `audit_get_groups`, `audit_get_timeline`, `audit_compare_timelines`, `audit_get_requests`, `audit_get_slowest`, `audit_get_breakdown`, `blackbox_get_status`, `blackbox_get_series`, `blackbox_get_events`, `blackbox_get_coverage`, `blackbox_list_items`, `blackbox_get_record`, `blackbox_set_record`, `blackbox_check_connection`, `blackbox_get_fix_script`, `connections_list`, `connections_forget`, `servers_list`, `servers_browse`, `servers_plan`, `cases_list`, `cases_show`

Code mode adds: `unravis_types`, `unravis_execute`

## Contract 5

RC wish list R2 and R7: Blackbox reads by host name and UTC window, with citable ids and explicit gaps, and a coverage tool.

- New tool `blackbox_get_coverage`: per Blackbox (or one host) and per data type (host metrics, processes, events, SQL), the first and last record time in UTC (exact for host metrics, bucket-accurate for the others, and never before `retainedFrom`), the lag now, a gaps count (from the start of the recording) and `stale` (newest record older than 5 minutes). `truncated` says the read was cut short. A coverage `recordId` names that one read and is a per-read snapshot; the other record ids are the same when the same recording is read again, and an event id count's `recordId` is made from the channel, event id and level.
- New optional argument `host` (the Blackbox name, which is the Salt minion id) on `blackbox_get_status`, `blackbox_get_series`, `blackbox_get_events` and `blackbox_get_coverage`, beside `id`. Exactly one of the two; an unknown or ambiguous host is an error that lists the choices. `id` is no longer a required property of series and events (the tool still needs one of the two).
- `start` and `end` are RFC3339 times with a zone; a time without a zone is refused, never read as UTC. Every time in an answer is RFC3339 UTC.
- Series and events answers: `id`, `hostName` and `timeZone` fields; a `recordId` on each line, gap, dump, marker and event id count; series lines list their missing stretches in `gaps`, and the series answer lists the recorder's own `gaps`. A missing stretch is a gap, never zero.

Tools: `audit_get_activity`, `audit_get_guide`, `audit_list_sources`, `audit_compare`, `audit_get_groups`, `audit_get_timeline`, `audit_compare_timelines`, `audit_get_requests`, `audit_get_slowest`, `audit_get_breakdown`, `blackbox_get_status`, `blackbox_get_series`, `blackbox_get_events`, `blackbox_get_coverage`, `blackbox_list_items`, `blackbox_get_record`, `blackbox_set_record`, `blackbox_check_connection`, `blackbox_get_fix_script`, `connections_list`, `connections_forget`, `servers_list`, `servers_browse`, `servers_plan`

Code mode adds: `unravis_types`, `unravis_execute`

## Contract 4

Adds four read-only tools for the Blackbox Open status and the connections the Unravis app has saved (BBCK-8, BBRS-3): `blackbox_check_connection` (one read-only check of SQL Server, Redis or MongoDB, for a saved connection named by the caller, or for the recorder on this PC), `blackbox_get_fix_script` (the step list and the safe-to-run-twice script of a database card), `connections_list` (saved connections by kind, name, host, port and user) and `connections_forget` (a plan only: it answers whether a saved connection has that name and removes nothing). None takes or returns a password, a connection string or an id; saving a connection stays in the app window. `blackbox_get_status` gains an optional `area` argument and its items gain `headline` and `cards` (the eight cards of the window in plain words); the existing fields are unchanged. The four new tools share the other Blackbox tools' rate limit (6 counted calls a minute, one at a time) and are refused on a scoped bridge. A `blackbox_get_status` call with `area` makes a second read inside the same call to build the cards; that second read is not counted against the limit.

Tools: `audit_get_activity`, `audit_get_guide`, `audit_list_sources`, `audit_compare`, `audit_get_groups`, `audit_get_timeline`, `audit_compare_timelines`, `audit_get_requests`, `audit_get_slowest`, `audit_get_breakdown`, `blackbox_get_status`, `blackbox_get_series`, `blackbox_get_events`, `blackbox_list_items`, `blackbox_get_record`, `blackbox_set_record`, `blackbox_check_connection`, `blackbox_get_fix_script`, `connections_list`, `connections_forget`, `servers_list`, `servers_browse`, `servers_plan`

Code mode adds: `unravis_types`, `unravis_execute`

## Contract 3

Adds three read-only Blackbox tools (BBCK-7): `blackbox_list_items`, `blackbox_get_record` and `blackbox_set_record`. They read what each area can record, what an area records now, and what a change to it would do. `blackbox_set_record` only plans: it answers what would change and never writes (changes are applied in the Blackbox page of the app). They share the other Blackbox tools' rate limit and are refused on a scoped bridge. Existing tools are unchanged.

Tools: `audit_get_activity`, `audit_get_guide`, `audit_list_sources`, `audit_compare`, `audit_get_groups`, `audit_get_timeline`, `audit_compare_timelines`, `audit_get_requests`, `audit_get_slowest`, `audit_get_breakdown`, `blackbox_get_status`, `blackbox_get_series`, `blackbox_get_events`, `blackbox_list_items`, `blackbox_get_record`, `blackbox_set_record`, `servers_list`, `servers_browse`, `servers_plan`

Code mode adds: `unravis_types`, `unravis_execute`

## Contract 2

Adds three read-only Servers tools (BL-952): `servers_list`, `servers_browse` and `servers_plan`. They read the saved remote servers, a server's folders and the plan for a pull (what would be pulled and the size limits) without the screen. They never pull, download or write to a server, and they are refused on a scoped bridge. Existing tools are unchanged.

Tools: `audit_get_activity`, `audit_get_guide`, `audit_list_sources`, `audit_compare`, `audit_get_groups`, `audit_get_timeline`, `audit_compare_timelines`, `audit_get_requests`, `audit_get_slowest`, `audit_get_breakdown`, `blackbox_get_status`, `blackbox_get_series`, `blackbox_get_events`, `servers_list`, `servers_browse`, `servers_plan`

Code mode adds: `unravis_types`, `unravis_execute`

## Contract 1

Baseline: the thirteen read-only tools of rc.80 and the two code-mode tools. Before this version the `initialize` reply carried no tool list.

Tools: `audit_get_activity`, `audit_get_guide`, `audit_list_sources`, `audit_compare`, `audit_get_groups`, `audit_get_timeline`, `audit_compare_timelines`, `audit_get_requests`, `audit_get_slowest`, `audit_get_breakdown`, `blackbox_get_status`, `blackbox_get_series`, `blackbox_get_events`

Code mode adds: `unravis_types`, `unravis_execute`
