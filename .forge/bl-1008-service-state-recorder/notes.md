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

## P-04 series, change list and notes (workstream 3, branch external3/bl-1008-p04, 2026-12-25)

Base: e0662541fc59291d4b688a05c5843f853e0dcf35 (origin/develop).

What was there: P-02 (#bc3a4fcc6) had already put `services` into `bbSeriesGroups` (after `vm`, so after `events`) and the
generic walk charted `services.<name>.state`, `.restarts` and `.exitCode` with unit `count`, the raw key as label and no
safe-name check (a hand-edited name with a path or account reached the keys: the new privacy test failed on develop).

What was built:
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
- Follow-up: `bbSafeServiceName` (blackbox_series_services.go) is a copy of the recorder's rule. Branch
  external3/bl-1008-p02 adds an exported `blackbox.SafeServiceName`; replace the copy with it when that merges.

Changes for existing callers (since #1401 the generic walk charted `services`):
- the line `services.<name>.exitCode` is gone (the exit code is on the stop's `serviceChanges` entry);
- a state point is the last state read in its bucket, no longer the average (lo and hi still show movement);
- the services lines come after the iisLog lines and have their own 32-line cap outside the shared line budget, so the CLI
  and MCP size limits, which cut from the end, cut them first;
- the state line's unit is `state` (was `count`); web/src/lib/blackboxSeries.ts seriesUnit maps an unknown unit to count.
