# BL-1172 item 11: plan-change events for `bb:qhash`: footprint

- **No new SQL.** The `bb:qhash` statement, its columns and its permission are unchanged. A plan change and the number of plans are worked out in `Decode` from the baseline map the sampler already keeps (one entry per query hash and plan hash pair, at most 50).
- **Memory cost.** One map entry per pair that is already kept. `Decode` also builds two short-lived maps per cycle (query hashes that had a plan last sample, and plan counts per query hash), each at most 50 entries, dropped when `Decode` returns. Nothing new is kept between cycles.
- **What is stored.** Two optional numbers per row: `qPlanChange` (true on a flip) and `qPlans` (only from 2 up). Hashes and numbers only, never statement or plan text.
- **Served.** `sqlDmv.qhash` on every door (ops reader, chart series, MCP, CLI) gives two pairs with a plan change or several plans, picked apart from the three busiest by CPU and the three with the longest single execution: 24 + 12 + 4 = 40 lines, the cap.
- **Known limits.**
  - Only pairs inside the top 50 by cumulative CPU are seen, so a flip to a new plan is seen only once the new plan climbs into the top 50. The interval in which a plan appears is the first sample that holds it.
  - A flip is claimed only when the new plan's `creation_time` was created within 30 minutes before the previous cycle (a new plan starts at zero CPU and can take several cycles to reach the top 50; the 30 minutes also absorbs a clock difference between the recorder host and the SQL Server). A plan that was cached for hours and only now climbs into the top 50 is NOT reported as a plan change, and so a real change is missed when the new plan reaches the top 50 more than one cycle after it was created. A missed change is preferred to a false one.
  - A plan evicted from the cache and recompiled looks like a flip.
  - The first cycle and an epoch change never report a flip (the baseline is rebuilt). A flip row has zero interval figures because it has no baseline.
  - An older reader refuses a line that carries the new keys, as it did for the earlier BL-1172 fields.
- **Not verified.** Nothing ran on a live SQL Server, and the Go code and tests were written without a Go toolchain: they have not been built or run.
