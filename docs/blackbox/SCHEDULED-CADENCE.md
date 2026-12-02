# Scheduled cadence marker (BL-842, wording with BL-826)

Status: spec, 2026-11-30. Recording side built with tests in the same PR. The timeline wording is a prototype first (`web/prototype/`); the real UI is not changed until the owner approves it.

## 1. The question

Three groups are read slower than the owner's snapshot interval, on purpose:

| Group | Declared cadence | Where it is declared |
|---|---|---|
| `facts` | once an hour | `cadenceCatalogue` via `everyGroup` |
| `paths` | once an hour | `cadenceCatalogue` via `everyGroup` |
| `sqlLog` | once a minute | `sqlLogPollEvery` (internal, `errQuiet`) |

Between reads these groups return `errNotApplicable`, which leaves no trace anywhere (no Missing entry, no timing, no marker). A person reading the timeline cannot tell "no SQL log line in the last 15 s" from "the SQL log is only looked at once a minute". The rule (record-under-stress) is that any slower cadence leaves a visible marker.

## 2. Decision: a separate `scheduled` event kind, not a new `throttled` reason

- `throttled` means "the recorder held this back because it was under pressure" (own-cpu, own-heap, own-private, still-running, failing). A declared cadence is not pressure. Putting it under `throttled` would make a healthy recorder look stressed on every timeline, and would let a reader confuse "by design" with "held back".
- The `throttled` reason set is closed and validated (`parseThrottleDetail`). Widening it for a different meaning weakens that check.
- A separate kind keeps each message honest and lets the UI word them differently ("Looked at once an hour, by design" versus "Held back to protect the server").

New manifest kind `EventScheduled = "scheduled"`. Detail is a fixed, validated format `<group>:<seconds>` (group alphanumeric, at most 32 characters, same rule as the throttle detail; seconds a positive integer up to 86400). Anything else is refused by `parseScheduledDetail`, so the detail never carries free text.

## 3. When it is written

- A group declares its cadence by implementing `declaredCadence() time.Duration` (`everyGroup` returns `every`; `sqlLog` returns `sqlLogPollEvery`). A cadence at or under the snapshot interval writes nothing.
- The collector keeps, per group, whether it has produced a real sample in this run. Only then is a mark offered (a host with no SQL Server never claims "SQL log is read once a minute"). `sqlLog` is almost always quiet, so it also offers a mark when `cadenceActive()` is true (an instance was found), without waiting for a sample.
- `Store.recordScheduled` writes one event per group: on the first offer after a start, again when the group's declared seconds change, and then at most once per `scheduledMarkEvery` (1 hour). Roughly 3 events an hour for the three groups; never one per held-back round. Prior events in the manifest seed the limiter after a restart, as `recordThrottled` does, and a clock step back counts as due. At most 60 scheduled events (`maxScheduledEvents`) are kept; past that the oldest scheduled marker is dropped first, so rare events are not pushed out of the 200-event manifest window.
- Core-tier groups are never scheduled; the marker is only for optional groups, and a test fails if a core group declares a cadence.

## 4. Footprint

Nothing runs on a held-back round: the offer is a map lookup per round for three groups. The manifest rewrite happens at most about three times an hour. A test checks the number of manifest writes over 4 hours of 15 s rounds (at most 3 groups x 5 events), and one that steady-state offers do not allocate. The per-group budget test (`budget_pergroup_test.go`, PR 542) is switched to expect marker `scheduled` for `facts`, `paths` and `sqlLog` in a follow-up once both PRs are on develop.

## 5. Timeline wording (prototype first, UI rule)

The recorder writes `scheduled` events with detail `<group>:<seconds>`. Today `noteItem` (`web/src/lib/blackboxHappened.ts`) would show an unknown kind as "Recorder note: scheduled" with no detail, the same defect BL-826 describes for `throttled`. The plain wording per group and reason is designed in the standalone prototype `web/prototype/scheduled-cadence.html` and applied to the real timeline only after the owner approves it. Proposed wording (to be approved):

- `facts:3600`: "Machine facts are read once an hour, by design. A gap between readings is not a fault."
- `paths:3600`: "Log and config file paths are read once an hour, by design."
- `sqlLog:60`: "The SQL Server log is read once a minute, by design."

Plain tone, no jargon; the `throttled` wording (BL-826) sits next to it in the same prototype so the difference ("by design" versus "held back to protect the server") is visible.

## 6. Not live-verified

Built and tested with fakes. It is ticked only after a build with it runs on UK-01 and the three events appear in the manifest and the timeline.
