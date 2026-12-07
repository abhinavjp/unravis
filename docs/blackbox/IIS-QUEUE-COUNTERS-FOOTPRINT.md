# IIS queue counters footprint

Backlog BL-104 and BL-114. Rule `LOAD-NOT-DURATION.md`. Allocation measurements use fake counters on Windows (2026-12-06).

## Why these counters

- `http` already records HTTP.sys queue depth, oldest queued request age, rejection rate and arrival rate per app pool.
- `iis` already records active requests, active threads and WAS health ping latency for selected app pools.
- `aspnet` already records machine-wide requests queued, requests rejected, request wait time, application restarts and requests current.

The existing `http` query now also reads `\ASP.NET Applications(__Total__)\Requests In Application Queue`. It measures the classic ASP.NET application queues across applications with one fixed path. IIS Integrated mode does not use these application queues and reports zero there. [Microsoft IIS guidance](https://learn.microsoft.com/en-us/iis/application-frameworks/building-and-running-aspnet-applications/aspnet-20-breaking-changes-on-iis), [Microsoft PDH path examples](https://learn.microsoft.com/en-us/aspnet/signalr/overview/performance/using-signalr-performance-counters-in-an-azure-web-role)

The same query reads `\Web Service(_Total)\Current Blocked Async I/O Requests` and `\Web Service(_Total)\Total Blocked Async I/O Requests`. The gauge shows how many requests are held by IIS bandwidth throttling at the sample. The per-second rate shows blocking that occurred between samples, including when the current count has returned to zero. It uses the existing two-baseline gate and restarts warm-up when the cumulative value drops. [Microsoft Web Service counter reference](https://learn.microsoft.com/en-us/previous-versions/aa394345(v=vs.85))

Using the existing `http` query lets each aggregate record whenever its provider is available, independently of the machine-wide ASP.NET object's version fallback. The three fields carry numbers only. Missing and unusable readings are omitted and genuine zeros are retained. The `/series` response lists them under `http` with labels and units. The same group is available through `unravis blackbox series --group http`, MCP `blackbox_get_series`, and Code mode `unravis.blackbox_get_series`.

### Versioned ASP.NET Apps object (review fix, 2026-12-06)

On a host where an older ASP.NET owns the generic `ASP.NET Applications` object, the 4.x applications report under the versioned object instead. Microsoft's ASP.NET performance counter write-up names the pattern: generic categories (`ASP.NET`, `ASP.NET Applications`) and versioned ones (`ASP.NET vx.xxxxx`, `ASP.NET Apps vx.xxxxx`), with the highest registered version owning the generic ones. [Microsoft ASP.NET Internals: performance counters](https://learn.microsoft.com/en-us/archive/blogs/josere/asp-net-internals-performance-counters-implementation-details). The query therefore also reads `\ASP.NET Apps v4.0.30319(__Total__)\Requests In Application Queue` as a second fixed path. It is optional like the others: absent means no reading, not zero. Only one value is recorded in `applicationQueueRequests`: the generic reading when it is valid (a real zero counts), otherwise the versioned one. They are never added together. Limit: the exact string `ASP.NET Apps v4.0.30319` and the `__Total__` instance on that object come from the pattern above and a published counter list, not from a host we read, and a host with an older ASP.NET registered and its applications on 4.x can show a generic zero that hides a versioned non-zero (the generic reading is preferred by design). Check with `typeperf -qx "ASP.NET Apps v4.0.30319"`. The machine-wide `aspnet` group keeps its own two-object fallback (`ASP.NET`, `ASP.NET v4.0.30319`) for the global counters.

### HTTP.sys object with no queue yet (review fix, 2026-12-06)

The group opens with a tolerant wildcard query. When the `HTTP Service Request Queues` object exists but has no instance at that moment (no app pool queue yet), the open used to fail as a whole and the three fixed totals were lost with it. Now a wildcard with no instances is left out of the handles but remembered, the fixed counters stay readable, and the next refresh (run only when the process set changes, as before) adds the queues when they appear. An empty wildcard also no longer fails a refresh or a collect round; queues that vanish simply leave. Only the wildcard-tolerant open does this: strict opens, the plain-tolerant open and all other groups still fail on a wildcard with no instances, and a real PDH failure on a wildcard still fails. A source with no readable counter at all and only empty wildcards is reported as a plain error, never as "not applicable". The PDH status for an object with no instance (`0x800007D1`) is from the header, not from a host.

### Other review fixes

- The file importer carries the three fields (`ASP.NET Applications` / `Requests In Application Queue` / `__Total__`, `Web Service` / `Current Blocked Async I/O Requests` / `_Total`, and the recorder's own rate as `Blackbox IIS` / `Blocked Async I/O Requests/sec`). The three counter names are added to the case-export counter list. No schema change.
- The `/series` label of `http.applicationQueueRequests` says in plain words that 0 is normal in Integrated pipeline mode.
- The versioned counter adds one reading per round on the existing query: no new handle count beyond one, no new query, no extra I/O; the per-group budget fixture reads it and `TestPerGroupFootprintBudget` still measures 3,352 bytes and 21 allocations for `http`.

## Budget

| Resource | Per recorded round | Basis |
|---|---|---|
| CPU | Up to 4 more PDH counters (3 plus the optional versioned application queue one) on the already-open query | Fixed paths, with one formatted read per available counter and one rate calculation. The shared engine checks readings for NaN and Inf before accepting them. Same query collection, refresh triggers and cadence. |
| Memory | 2,840 → 3,352 bytes allocated (+512) | `TestPerGroupFootprintBudget`, 64 measured rounds after warm-up using the shared fake counter source. Existing limit 5,700 bytes. |
| Allocations | 15 → 21 (+6) | Same measurement with all three readings present. Existing limit 30 allocations. |
| Disk | About 90 extra uncompressed JSON bytes when all three fields have short values | Three optional scalars in the existing sample. The exact size varies with the digits and rate precision. |
| I/O | No extra operations | Same query and sample write. |
| SQL | None | No SQL work. |

## Tests that hold it

- Fake readings exercise all three paths, missing objects and readings, unexpected application and site names, invalid status, NaN and Inf, rate warm-up and reset, and genuine zero values in JSON.
- `TestHTTPApplicationQueueVersionedObject` (generic first, never summed, invalid readings, other versions ignored), `TestHTTPOpenedWithMissingCountersCollectsAndRefreshes` (fixed-only, Web-Service-only and HTTP.sys-only sources collect, refresh and pick up a queue that appears), and the `pdh_wild_empty_windows_test.go` tests (empty wildcard keeps the fixed counters, refresh while empty, instances appearing and vanishing, strict opens still failing, a real failure still failing) cover the review fixes. The importer reads the three fields in `TestHTTPTotalsAreCarriedWithoutQueues`.
- Series tests exercise labels, units, zero values, omission from older samples and access to machine totals when per-pool rows exceed the CLI and MCP line cap. The Code mode declaration snapshot includes the `http` group help.

## Not measured

No real IIS host was used. The versioned object name, the empty-wildcard PDH status and queue pick-up after a pool starts are also unverified on a host. Counter availability under the recorder account, values under Classic and Integrated workloads, bandwidth-throttling behavior, native PDH CPU cost and live recording-to-series parity remain unverified.
