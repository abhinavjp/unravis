# BL-1008 notes

## P-01 model and settings (workstream 3, branch external3/bl-1008-p01, 2026-12-22)

Base: e86c538a187737c85e4be060dc9a068904ba09ae (origin/develop).

What was there: nothing of the services model on develop (no `ServicesGroup`, `ServiceRow` or `services` settings block). The
Sample had no `services` key; `Config` had no `services` block. `testConfig` (catalogue_test.go) is reused for valid settings in tests.

What was built:
- `internal/blackbox/services_model.go`: `ServicesGroup`, `ServiceRow`, state numbers 0 to 7 and `ServiceStateWord`, the safe-name
  rule `safeServiceName`, `defaultServiceWatch` (D-1 A list), `capWatched` (owner, then targets, then defaults by name; 16 rows),
  the reading type `serviceReading` (name, owner-added, state, process id, exit code, read kind only) and `serviceTracker`.
- `internal/blackbox/sample.go`: `Services *ServicesGroup` (`services,omitempty`).
- `internal/blackbox/config.go`: `ServicesSettings{Watch}` as `services`, validated in `Validate` (at most 8, safe-name rule, no
  wildcard, no duplicate ignoring case; unknown keys refused by the existing strict decoder); an empty block is not written.
- Tests: services_model_test.go (6 eval tests plus `TestBL1008ServicesBlockJSON`), services_settings_test.go (2),
  services_privacy_test.go (1). No group is registered, so the recorder writes nothing new yet (P-02).

Factory: the item was at stage prototype. Linked to this branch, skipped prototype (the lane prototype is in the BL-1011 round;
backend packets do not depend on it) and clarify (D-2 to D-4 still open), and recorded spec-complete and plan-complete by hand
(`--manual`; they were recorded pass under discover on 2026-12-08), then advanced to implement, the same way BL-1004 was moved.
Review fix: `factory skip` writes status `not-needed`, which said neither stage was needed although REQ-019 needs a lane
prototype and D-2 to D-4 are open. Both are now status `skipped` (not a pass; `factory status` lists them under "Skipped stages
(not passed)"), with a history entry each. No CLI command records an earlier optional stage as `skipped` (`skip` writes
`not-needed`; `invalidate` would move the item back to prototype), so the two statuses were set by hand and checked with
`factory validate`.

Open owner decisions: D-2, D-3 and D-4 are still `open` in decisions.md. This packet is built to the recommended options:
D-2 exact names only (a `*`, `?` or `[ ]` name is refused), D-3 every reading (the block is written every round that has
something to say), D-4 the exit code recorded while stopped. If D-4 is answered B, drop `ExitCode` and its test lines. decisions.md
is not edited here; the merge gate "OWNER BL-1008 D-2 to D-4" still holds.

Readings of the spec that a reviewer should check:
- REQ-007 rule 2: a pause and continue (running, pausing, paused, resuming, running, same process) is not "came up again"
  (REQ-007, REQ-021) and counts no restart (review fix; the first build counted it). Leaving running or a pause state for not
  installed, stopped, starting or stopping, then running again, counts one. A service first seen stopped that then starts counts
  one restart. One stop-and-start (stopping, stopped, starting, running) counts once. A process id change while running counts.
- `changedAt` moves only on a state change (REQ-007 rule 1); a process id change while running adds a restart but no change time.
- A read with a state number outside 1 to 7 is treated as unreadable (named in `unreadable`, no row), never as a guessed state.
- A name that fails the safe-name rule (only a per-process target of kind service can hold one: `Validate` allows 128
  characters with spaces for targets) is not a candidate for the 16 rows: `capWatched` gives it no slot and does not leave it
  out, and `round` ignores it in the left-out list, so `truncated` is set only when the cap drops a name (review fix; the first
  build set `truncated` for it even with fewer than 16 matches). Refusing such names in `Validate` was not done: the targets
  rule is outside the `services` settings block of this packet's write scope and would refuse existing blackbox.json files.
  The tracker also drops any reading whose name fails the rule from every list.
- Only installed names plus services seen earlier in this run go through `capWatched`; owner-added names that are not
  installed are handed to `round` outside the cap, take no row slot and are listed in `notFound`.

Not proven: nothing here runs on a live server; the Windows reader, the group registration and the footprint are P-02 and P-03.

## P-02 Windows group and catalogue (workstream 3, branch external3/bl-1008-p02, 2026-12-25)

Base: e0662541fc59291d4b688a05c5843f853e0dcf35 (origin/develop).

Write scope: the owner's 22 Dec assignment reserves this packet to executor external-3 and says each packet names its write
scope, so `internal/blackbox/catalogue.go` and `internal/blackbox/groups.go` (named in the packet's write scope) were allowed for
this packet only. groups.go needed no change: its `case "services"` was already on develop. catalogue.go: one line (the title).

What was there: develop already had a first P-02 build from another thread (commits bc3a4fcc6, 888eb2664, 01f1be4d3, 23 Dec):
`services_group.go` registered the group and listed every service every sample through `osServiceRows`
(`resolve_map_windows.go:193`), the `case "services"` in `applyGroup`, the catalogue entry, a `services` budget row of
100,000 B and 600 allocs, the entrypoints line, the matrix and expectation rows. It did not meet the packet: a full listing
every round (REQ-008a), no kept handle and nothing closed on Close (REQ-008f), no status-only per-service read and so no
"unreadable" for access denied (REQ-004, REQ-005), no reason line (REQ-006b), a budget row 25 times the 4,000 B ceiling
(REQ-008d), no `ServicesWatchReport`, a title that was not the spec's, and none of the ten Eval tests.

What was done:
- `services_group.go` renamed to `services.go` (the packet's name) and rewritten: one service manager handle opened with
  connect and enumerate, kept between rounds, given up after a manager error and reopened next round, closed on Close (a
  round after Close opens nothing); the names listed at start, on the round after a "does not exist" answer, and every 30
  minutes; one status read per watched service per round with `SERVICE_QUERY_STATUS`; denied or failed reads are
  `unreadable`; not applicable with "none of the watched services is installed on this host" (an owner-added name keeps the
  group on so it is listed as not found, REQ-022); `ServicesWatchReport` shares the watch rule (`watchServices`).
- `services_windows.go` (new): the reader. Listing through `mgr.Mgr{Handle}.ListServices` on the kept handle (the same call
  `facts_windows.go` uses, names only); each service opened with the status right, `QueryServiceStatusEx`, closed. The
  right constants are checked against x/sys/windows at build time.
- `services_other.go`: not applicable ("this system has no Windows service manager").
- `services_model.go` (P-01's file, outside this packet's write scope, changed because REQ-008d could not be met without it):
  the tracker made one lower-case string and one pointer per row every round (36 allocs over 12 services); it now caches the
  lower-case key per name and puts a round's change times and exit codes in one slice each. No behaviour change (all P-01
  tests pass). Measured 928 B and 4 allocs; the row is 2,000 B and 10 allocs.
- `budget_pergroup_test.go`: the services row and a rig fake (`pgSCM`: 200 installed, 12 watched, one change a round).
  `docs/blackbox/LOAD-NOT-DURATION.md` row updated (outside the write scope; REQ-008d names that table).
- Catalogue title "Windows services: running or stopped, and when it changed"; `docs/blackbox/collection-matrix.json`
  regenerated with `-update` (title only).
- `docs/ui/entrypoints.json` already had `"host.services"` (a "What happened" UI path: the series builder walks the sample
  generically, so `services.<name>.state` lines reach the chart and `blackbox series`). Not changed.

Implementation choice (restart counting, kept from P-01, `services_model.go` as merged in #1342): pause and resume are not a
restart. Spec REQ-007.2 says "Two reads of the same running process never count"; a paused service keeps its process
(states 6, 7, 5 back to 4, same process id); REQ-021 defines restarts as "times the service came up again". A stop then
start, or a new process id while running, counts one.

Leftover not removed: `osServiceRows`, `serviceListed` and the name cache in `resolve_map_windows.go` were written for the
every-sample listing and are now used by nothing; the packet says not to edit that file, so they stay (Windows build only;
lint runs on Linux). `serviceRow` and `errServicesUnread`, which that file needs, moved to `services_windows.go`.

Scope check (Eval 9) lists files outside the packet's list: `services_group.go` (renamed), `services_model.go`,
`LOAD-NOT-DURATION.md`, `collection-matrix.json`, `docs/BACKLOG.md`, this file and `state.json` (brief-required), and
`services_windows_test.go` (review fix: the Windows reader's own test, Windows only).

Not proven: nothing ran on Windows. P-03 measures the Windows round.

### P-02 review findings (2026-12-25)

- A watched service seen earlier in this run and missing from the last listing is now read every round (still one
  read per watched service). "Does not exist" for it lists nothing more; a status for it means it is back, so it shows
  the next round with its state and the round after lists the names again. Before, it stayed "not installed" (state 0)
  until the 30-minute listing. Test: `TestBL1008ServicesGroupReinstalledShowsNextRound`; the read count in
  `TestServicesGroupOneQueryPerService` now includes the removed service.
- Only a lost service manager gives the handle up: `ERROR_INVALID_HANDLE` (6), `RPC_S_SERVER_UNAVAILABLE` (1722),
  `RPC_S_CALL_FAILED` (1726), `RPC_S_CALL_FAILED_DNE` (1727) from `OpenService` or `QueryServiceStatusEx`
  (`serviceReadErr`, `services_windows.go`; numbers in `services.go`, checked against x/sys/windows at build time). Any
  other failure makes only that service unreadable. Tests: `TestBL1008ServicesGroupOtherReadErrorKeepsHandle`,
  `TestBL1008ServiceManagerLostCodes`.
- A name Windows cannot take (UTF-16 conversion fails) is unreadable, not "does not exist" (which would list every
  round). Test: `TestBL1008ServicesStatusBadNameIsUnreadable` (Windows only; built with `GOOS=windows go test -c`, not run).
- `SafeServiceName` exported (`services_model.go`) so `internal/server` can use the rule instead of a copy.

Follow-ups (outside this packet's write scope, need a backlog item):
- `osServiceRows` in `resolve_map_windows.go` (~192) is dead code: nothing calls it since this packet, and its comment
  ("the Windows reader of the services group") is wrong. Remove it with `serviceListed` and the name cache, and move
  `serviceRow`/`errServicesUnread` back if still needed.
- `TestServicesGroupAskedRightsAreLeast` proves only what the fake receives; that the real reader asks Windows for those
  rights is proven only once P-03 runs on Windows.

## P-04 series, change list and notes (workstream 3, branch external3/bl-1008-p04, 2026-12-25)
What was there: P-02 (#bc3a4fcc6) had already put `services` into `bbSeriesGroups` (after `vm`, so after `events`) and the
generic walk charted `services.<name>.state`, `.restarts` and `.exitCode` with unit `count`, the raw key as label and no
safe-name check (a hand-edited name with a path or account reached the keys: the new privacy test failed on develop).
- `internal/server/blackbox_series_services.go`: own buckets and cap like the IIS log group; state value = last state read
  in the bucket (a state is never averaged), lo/hi still show movement; friendly labels for the D-1 A defaults from a fixed
  table, owner-added names alone; the state word list comes from `blackbox.ServiceStateWord`; rows failing the safe-name rule
  (or a state above 7) and unsafe names in `unreadable`, `notFound`, `leftOut` are dropped and counted in the group cover's
  new `unreadable` count; safe `unreadable` names go to the cover's `unread` list; 32-line cap (restarts lines of services
  that restarted are kept first); `serviceChanges` (oldest first, the newest 100 kept, `serviceChangesTruncated`);
  `serviceNotes` from the newest block. Record ids are stamped in the handler with the Blackbox id; the shape is
  `mcp.bbRecID`'s, written out because unravis-lite links `internal/server` without `internal/mcp` (a test pins equality).
- `internal/server/blackbox_series.go`: the hook, the answer fields, the cover field.
Readings a reviewer should check: `from` and `restart` are only given when an earlier row of the same recorder run is in the
window; a change whose time is before the window start is not listed; the safe-name rule is a copy of the unexported
`internal/blackbox.safeServiceName` (internal/blackbox was out of scope; exporting it is a one-line follow-up).
Factory: linked without the BL-1008 claim (held by external3/bl-1008-p02).
### P-04 review findings (2026-12-25)
- `restart` is now optional like `from`: left out when no earlier reading of the same recorder run is in the window (the
  count before the change is unknown), given as true or false otherwise.
- A restart the recorder counts by a new process id (running to running, P-01 `observe`) moves no `changedAt`. The series walk
  now sees the count rise between two readings of one run with the state running in both and no new change time, and lists
  an entry at that reading's own time (`state` 4, `from` 4, `restart` true). Its time is the reading that first showed the
  rise, so the true restart is within the readings' gap before it. internal/blackbox is unchanged.
- The restarts lines kept first under the line cap are those whose count rose between two readings of one run in the window
  (was: any count above 0, also one reached before the window).
- The group cover lookup is guarded: if `services` ever leaves `bbSeriesGroups`, the lines and changes still come, with a
  stand-in cover.
- `bbSafeServiceName` now calls the recorder's exported rule `blackbox.SafeServiceName` (#1444), so there is one rule.
Changes for existing callers (since #1401 the generic walk charted `services`):
- the line `services.<name>.exitCode` is gone (the exit code is on the stop's `serviceChanges` entry);
- a state point is the last state read in its bucket, no longer the average (lo and hi still show movement);
- the services lines come after the iisLog lines and have their own 32-line cap outside the shared line budget, so the CLI
  and MCP size limits, which cut from the end, cut them first;
- the state line's unit is `state` (was `count`); web/src/lib/blackboxSeries.ts seriesUnit maps an unknown unit to count.

## P-05 MCP doors and Code mode typings (workstream 3, branch external3/bl-1008-p05, 2026-12-28)
Depends on: BL-1005 P-03's outcome (the ops coverage reader judged by the coverage package, with `status`, `statusSay`,
`behindHostSeconds`) is on develop through #1165 (`bl1005-coverage-doors`, merged 2026-12-17); no commit names "P-03" itself.
What was there: `services` was already in `bbSeriesGroupNames` (P-02), so the group passed schema validation and
`TestBBGroupsAreTheRealSeriesGroups` already listed it; only the words, the events field and the notes were missing.
Choices:
- The events answer names the cut flag `serviceChangesTruncated` (as `markersTruncated` and `rowsTruncated`), not `truncated`; both
  fields are always present on events (empty list, false). The tool remakes each record id with `bbRecID` (kind `servicechange`), as
  it does for every other record, and keeps the newest 100 if the app ever sent more.
- `serviceNotes` comes back only when `services` is one of the asked groups and a list is not empty. The tool drops any name that
  fails `blackbox.SafeServiceName` in both lists and in the changes (the app drops them already; this is a second guard).
- The group's words live in `bbServicesDoc` in the groups description; the events description lists the change fields with the
  state words. No "SCM", "PID" or bare number (each state number has its word); `TestBBServicesPrivacy` checks the two phrases and
  the two jargon words.
Files outside the write scope, all needed by the packet's own changes (Eval 6 lists them):
- `internal/mcp/bindings.go` (two entries): without them the Code mode typing said `serviceNotes?: Record<string, never>` (an
  object with no keys) and `serviceChanges?: unknown[]`; now `BlackboxServiceNotes` and `BlackboxServiceChange[]`.
- `internal/capabilities/docs.go` (the blackbox_get_events summary and refuses line): Eval 4 wants `serviceChanges` twice in
  capabilities.json, and the manifest only held the groups text.
- Regenerated goldens, by their own update commands: `internal/mcp/testdata/catalog.sha256`,
  `internal/mcp/testdata/outputschema/blackbox_get_{events,series}.json` (`-run 'TestOutputSchemasGolden|TestCatalogDigest' -update`),
  `internal/clicore/cmdtree/testdata/followups.golden` (`UPDATE_GOLDEN=1 ... -run ParityCompareAndFollowUps`: the guide embeds llms.txt),
  this file and `state.json` (factory link, without the BL-1008 claim, which external3/bl-1008-p02 holds).
Not proven: nothing ran on a Windows server; the CLI words (P-13) and `TestServicesDoorsAgree` are not built yet.
2026-12-28 (P-13 review): P-11's What's new fragment must list the CLI `blackbox series --group services` notes ("Added, not found
on this host", "Left out (more than 16 matched)", state lines printed with their words) and the `blackbox events` "Service changes"
table, and the MCP/Code Mode fields from P-05 too (`serviceChanges`, `serviceChangesTruncated`, `serviceNotes`). P-13's PR defers
its What's new note to that fragment.
2026-12-28 (P-07): P-11's What's new fragment must also name `unravis ops blackbox --group services` (and MCP `ops_blackbox` with group `services`): the file reader now prints the service names, states and the `notFound` and `leftOut` lists without `--include-text`; P-07's PR defers its What's new note to that fragment.
