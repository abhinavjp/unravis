# BL-804 · Windows events on BG-SRV-UK-01

## What the recorder does

**rc.69.** Windows `wevtapi.dll` runs a forward `EvtQuery` per channel. XPath matches fixed provider/ID pairs under `System`, plus `TimeCreated[timediff(@SystemTime) <= …]` from startup while the cursor is zero, then `EventRecordID > N`. The shared 750 ms check runs between batches after native setup. It cannot interrupt a call. At most 256 records are fetched, including failed renders, in batches of 64. (`v0.1.0-rc.69:internal/blackbox/events.go:23,94,101,259`; `v0.1.0-rc.69:internal/blackbox/events_windows.go:115–171`)

The outer `budgetMaxGroup = 1s` covers all of `events.Collect`. Expiry writes diagnostic `events:1000:timeout` with the limit as duration, and saves `events: slow` in `Missing` with no event batch. The worker continues. A still-occupied slot reports `events: busy`. The recorder discards the late result and leaves the cursor unacknowledged, so retained records may be read again. Two slow strikes can put this optional group on 10-minute probation. (`v0.1.0-rc.69:internal/blackbox/groups.go:416–454,607–610,645–667`; `v0.1.0-rc.69:internal/blackbox/budget.go:17,43–44,192–210`; `v0.1.0-rc.69:internal/blackbox/diag.go:370–378`; `v0.1.0-rc.69:internal/blackbox/recorder.go:411–429`)

**Develop.** One persistent local pull `EvtSubscribe` per channel starts at the tail. XPath is `*[System[(provider-and-ID pairs)]]` without time, cursor or severity filters. `EvtNext` polls with zero wait. `EvtRender` extracts only ID, level, timestamp and record ID. Samples count by channel/ID/level and keep the latest time. A reverse `EvtQuery` reads one record ID at open or on an empty read with a cursor, to anchor replay or detect a clear. A stale bookmark can force a tail restart marked `lost`. The 256/64 caps, fair shares and 750 ms check remain. (`internal/blackbox/events.go:23–30,68–106,242–307`; `internal/blackbox/events_source.go:97–171,212–225`; `internal/blackbox/events_windows.go:118–198,213–241,278–343`)

## Why the old budget ran out

The repo records **6.4–6.7 s per round** for the old record-ID scan across System and Application on UK-01. The reported timeout only establishes a missed wait limit. Both versions use separate System and Application queries. Security and multi-channel XPath play no part. (`docs/BACKLOG.md:162,195,688`; `LOAD-NOT-DURATION.md:20,29`; `COVERAGE-MATRIX.md:137–143`; `internal/blackbox/events.go:32–36,276–278`)

**NLV (not live-verified) for the reported tick.** Large logs or many nonmatching records may drive the scan. Compare System and Application bytes/record counts and per-channel timings for the time predicate, cursor predicate and reverse probe. Cold start may dominate. Compare the first read after restart with warm idle and busy reads. One native call, or the sum of several, may cross 1 s. Time `EvtQuery`/`EvtSubscribe`, first and later `EvtNext`, and render batches by channel, alongside Event Log service CPU and disk activity. The subscription build’s result on UK-01 is also NLV.

## Smallest change

Dropping a slow result violates the owner rule. Keep develop’s one worker, one-second **serial wait**, round boundary and late delivery. Remove `eventsReadBudget` and the `deadline` argument. Keep `maxEventsPerTick = 256`, `eventsPullBatch = 64`, fair shares and one-record probes. Continue in queue order next tick and use bookmarks on recovery. Match acks by batch identity, including unchanged cursors, and ack only after `Store.Append` so failed writes replay. Keep `events` optional at 15 s by default and preserve all core cadences. (`LOAD-NOT-DURATION.md:5–12,31–36`; `internal/blackbox/group_collector.go:14–35,259–340`; `internal/blackbox/events.go:257–267,323–336`; `internal/blackbox/recorder.go:438–456`; `internal/blackbox/catalogue.go:43–56`)

Set `events.truncated` on capped samples with possible backlog and offer `throttled` detail `read-cap:events` (“Windows events reached the read limit. The next read continues where this one stopped.”). Add that exact pair to the closed `<reason>:<group>` parser and reuse the 10-minute limiter. Keep existing markers for pending work (`still-running:events`), retry back-off (`failing:events`) and own CPU/heap/private-byte skips. `scheduled` validates `<group>:<seconds>` (alphanumeric group, canonical 1–86400) for deliberately slower cadence. (`internal/blackbox/groups_types.go:125–138`; `internal/blackbox/throttle.go:10–16,33–60,63–96`; `internal/blackbox/scheduled.go:9–48`)

## Allowlist and cost

| Channel | Provider and IDs in both versions |
| --- | --- |
| System | `disk`, `Ntfs`, `volmgr` each use 7, 9, 11, 15, 51, 55, 57, 98, 129, 140, 153. `Microsoft-Windows-Resource-Exhaustion-Detector` uses 2004. `Microsoft-Windows-WAS` uses 5002, 5009, 5011, 5013, 5021, 5057, 5074, 5079, 5080, 5117, 5186. |
| Application | `Application Error` uses 1000, 1001, 1002. `.NET Runtime` uses 1026. |

Keep the listed WAS, Application Error and disk pairs (zero added cost). Then consider Defender scan start/end (**UNVERIFIED**, two low-rate IDs expected) and narrowly selected Schannel failures (**UNVERIFIED**, low when quiet, potentially bursty). Each ID adds one XPath term and each match costs one attempt and numeric render, with at most one aggregate row per ID/level per channel. A new channel also costs one subscription and idle poll, plus a one-record probe when due. Confirm each new channel/provider/ID and its rate on a real host before adding it. Defer other G4 candidates until then. (`internal/blackbox/events.go:32–55,71–99,102–151`; `ROOT-CAUSE-SCENARIOS.md:121–133,159–174,239,295`)

## Footprint and build packets

- **Budget.** Everything at 15 s must stay below 1.0% of one core (UK-01 baseline 1.0–1.4%), 32 MiB Go heap and 128 MiB private bytes. Proposed events caps are 15 ms recorder CPU per 15 s on average, 64 KiB retained Go state and 32 KiB encoded event payload per tick. Enforce bytes through fixed row/field sizes and a worst-case encode test. Keep the fake-read gate at 2,000 allocated bytes and 40 allocations/round (baseline 670/12). Compare rc.69, develop and patched builds at equal cadence on cold, idle and burst reads. Measure recorder CPU/peaks, heap/private bytes, handles, bytes written including marker rewrites, Event Log service CPU/I/O and native timings. Check event counts, delayed delivery and core coverage. (`internal/blackbox/budget.go:5–17`; `internal/blackbox/budget_pergroup_test.go:113,531–569`; `LOAD-NOT-DURATION.md:29,72,103–107`; `bl813/SPEC.md:54`)
- **1. Bounded drain.** `events.go`, `events_source.go`, their tests and `budget_composition_test.go` (query fake), all under `internal/blackbox/`. Extend `TestEventsBurstAcrossRoundsNoLossNoDuplicate` and `TestEventsAppendFailureRetry` for both channels and unchanged-cursor retry. Add `TestEventsLateReadKeepsBatch` in `groups_deadline_test.go` for slow open/pull, one worker, late delivery and core samples throughout.
- **2. Mark and enforce.** `internal/blackbox/{group_collector.go,throttle.go,throttle_test.go,budget_pergroup_test.go}` and `internal/server/blackbox_series_test.go`. Add `TestEventsBurstFootprintBudget` for attempt, batch, retained-state and encoded-byte caps. Run `TestPerGroupFootprintBudget`, the marker parser/rate-limit tests, `TestPerGroupCoreTierNeverThinned` and series marker forwarding. Verify on Windows with the existing subscription/reset smoke tests and the UK-01 comparison.
- **3. Confirm and widen.** `internal/blackbox/{events.go,events_test.go,events_windows_test.go}` for verified pairs on existing channels. Check exact XPath, native acceptance, numeric-only output and burst budget. A Defender channel needs owner agreement and a separate packet for `events_source.go`, `groups_types.go` and channel labels, with a test that an unavailable channel leaves System/Application recording. Ask the owner only about that scope, any move to core (G4 says core, runtime says optional), and timeline wording under BL-826. (`ROOT-CAUSE-SCENARIOS.md:239`; `bl813/SPEC.md:5–16,42`; `SCHEDULED-CADENCE.md:36–38`)

## Built

Packets 1 and 2 remove the elapsed-time check between batches. The reader still attempts at most 256 records per tick, pulls at most 64 at a time, and divides the work between System and Application. The existing worker delivers late results, and recovery uses the last acknowledged bookmark. Each batch has its own acknowledgement identity. A failed append replays the same batch, including when the record IDs were unreadable and both cursors stayed the same.

A channel that reaches its share with a possible backlog sets `events.truncated`. The recorder offers the fixed `throttled` detail `read-cap:events` through the existing 10-minute limiter. The series response forwards the marker for later timeline wording under BL-826.

Tests cover both-channel bursts, write failure and retry, slow open and pull with core coverage, the 256-attempt and 64-record batch caps, the 64 KiB retained-state and 32 KiB encoded-payload caps, marker validation and rate limiting, and series forwarding. The per-group fake-read gate remains 2,000 allocated bytes and 40 allocations per round.

**Not live-verified.** This needs a build on BG-SRV-UK-01. Compare rc.69, develop and this build with Everything at 15 s, including the recorder's CPU footprint, native Event Log costs and the delivered counts.
