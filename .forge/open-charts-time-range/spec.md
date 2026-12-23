# Spec: any From/To range in Open charts

## Goal and scope
The presets stay. A custom From/To of any length is added, with a warning when a record may not exist and never a block, the same in UI, CLI, MCP and Code Mode.
Not in scope: a separate "Look back" screen (H9), new collectors or agents, changing how long recordings are kept, widening facts, suspects or operational-command windows beyond 24 hours.
Sources: context.md, decisions.md (D-001, D-002), docs/prototypes/open-charts-time-range/{prototype.html,SPEC.md}.

## Words
- Saved: a reading the recorder holds. Not loaded: saved, but this answer did not read it. Not recorded: nothing saved for that time.

## Requirements
| ID | Behaviour | Scope | Verification | Sources |
|---|---|---|---|---|
| REQ-001 | The presets Last 15 min, 1 h, 6 h, 24 h and 7 days stay, plus Custom with From and To (date and time, this PC's zone, zone named). | UI | e2e | Goal |
| REQ-002 | Any From before To is accepted, whatever its length. A year outside 1970 to 9999 or an unreadable date is rejected as invalid. | all four | unit per surface | Goal |
| REQ-003 | From not earlier than To, From in the future, or a missing field shows an error tied to the fields and leaves the previous chart. CLI/MCP/Code Mode answer INVALID_ARGUMENT with the same reason. A To in the future is read up to now. | all four | unit, e2e | prototype |
| REQ-004 | When the range reaches before the oldest saved reading, the answer says so with that time, and with the days-to-keep when the source reports it (a folder or share does not: that sentence and "Keep recordings longer" are then left out). Saved readings are still returned. | all four | unit with a short recording, with and without days-to-keep; live | Goal, D-002 |
| REQ-005 | UI warning: one banner under the toolbar with "Start at oldest reading" and "Keep recordings longer from now on" (opens Days to keep on the status screen, with a way back). | UI | e2e | D-002 |
| REQ-006 | A coverage strip under the chart and shading in it distinguish saved, not loaded and not recorded. The chart's accessible name states the range and the gap times. | UI | e2e | D-002 |
| REQ-007 | A range needing more than one read is drawn newest day first with progress and Stop. Stopping or a failed part keeps what is drawn, marks the rest not loaded and offers "Load the rest". | UI | e2e with a long fixture; live | D-001 |
| REQ-008 | A part that was not read is never reported as not recorded and never as zero. Figures from a partial read say "loaded part only"; from a range reaching before the oldest reading, "saved part only". | all four | unit, e2e | D-001, prototype |
| REQ-009 | CLI, MCP and Code Mode return in one answer what was read, plus the earliest time it covers and, if older saved time remains unread, how to ask for it. Asking for the rest returns it without repeating what was returned. | CLI, MCP, Code Mode | unit: two calls cover the range exactly | Goal ("same"), D-001 |
| REQ-010 | For the same host and range all four surfaces give the same oldest saved reading, days-to-keep, recorder-level missing stretches and warning, and the same partial flags for the same loaded part. Per-line gaps follow bucket size and are not compared. | all four | one fixture, compared | Goal |
| REQ-011 | Last 7 days draws every saved day in the last 7 by default. "Not loaded" appears only after Stop or a failed read. | UI | live: today about 3 days are lost silently to the read budget | context.md, prototype SPEC |
| REQ-012 | Back returns to the previous range with its loaded/not-loaded state; identical ranges add no step. Dragging to zoom works while loading. | UI | e2e | prototype reviews |
| REQ-013 | A chart with very few points still shows them. Dates show the year when it is not the current year. | UI | unit | prototype reviews |
| REQ-014 | Status changes (range shown, loading, warning) are announced to screen readers; focus is not lost when a button disappears. | UI | e2e | prototype reviews |

## Invariants
- One read's memory and file budgets stay; long ranges are many bounded reads, not one larger one.
- A request can be cancelled, and Stop really stops further reads.
- Existing limits on points, lines, groups, rate, and what leaves the server are unchanged.
- Times without a zone are refused on CLI/MCP/Code Mode, as today.
- Ranges of 24 hours or less answer as today, apart from the added fields.

## Verification limits
Code Mode: no build can run a script today (cmd/audit-explorer/codemode.go:20, BL-366/367/574). It gets the same schema and types, checked by tests only, and is reported as not verified live.
Ranges longer than the 7 days this PC holds are verified live only for the warning and the saved part; progressive loading past that uses a fixture.

## Acceptance scenarios
- Given 7 saved days, when the owner picks a 15-day range, then the saved days draw, the warning names the oldest reading and 7 days, and the older part is marked not recorded. (REQ-002, 004, 006)
- Given a saved range larger than one read, when it loads, then days appear newest first; after Stop the rest is marked not loaded and "Load the rest" completes it. (REQ-007, 008)
- Given the same host and range, when asked through CLI and MCP, then the oldest reading, warning, recorder-level gaps and the partial flags of the same loaded part equal the UI's. (REQ-009, 010)
- Given From after To, then an error shows and the chart is unchanged. (REQ-003)
