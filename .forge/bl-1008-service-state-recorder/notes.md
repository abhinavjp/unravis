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

Open owner decisions: D-2, D-3 and D-4 are still `open` in decisions.md. This packet is built to the recommended options:
D-2 exact names only (a `*`, `?` or `[ ]` name is refused), D-3 every reading (the block is written every round that has
something to say), D-4 the exit code recorded while stopped. If D-4 is answered B, drop `ExitCode` and its test lines. decisions.md
is not edited here; the merge gate "OWNER BL-1008 D-2 to D-4" still holds.

Readings of the spec that a reviewer should check:
- REQ-007 rule 2 is applied literally: "running, then not running, then running" also counts a pause and continue (running,
  pausing, paused, resuming, running) as one restart, and a service first seen stopped that then starts counts one restart.
  One stop-and-start (stopping, stopped, starting, running) counts once. A process id change while running counts.
- `changedAt` moves only on a state change (REQ-007 rule 1); a process id change while running adds a restart but no change time.
- A read with a state number outside 1 to 7 is treated as unreadable (named in `unreadable`, no row), never as a guessed state.
- "Names that fail the safe-name rule are counted, not named" (change 5): the block has no count field in change 1, so such a name
  sets `truncated` and is never named; `capWatched` never keeps it (no row could carry it). The tracker also drops any reading
  whose name fails the rule from every list.

Not proven: nothing here runs on a live server; the Windows reader, the group registration and the footprint are P-02 and P-03.
