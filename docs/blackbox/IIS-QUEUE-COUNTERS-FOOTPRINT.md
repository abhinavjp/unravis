# IIS queue counters footprint

Backlog BL-104 and BL-114. Rule `LOAD-NOT-DURATION.md`. Allocation measurements use fake counters on Windows (2026-12-06).

## Why these counters

- `http` already records HTTP.sys queue depth, oldest queued request age, rejection rate and arrival rate per app pool.
- `iis` already records active requests, active threads and WAS health ping latency for selected app pools.
- `aspnet` already records machine-wide requests queued, requests rejected, request wait time, application restarts and requests current.

The existing `http` query now also reads `\ASP.NET Applications(__Total__)\Requests In Application Queue`. It measures the classic ASP.NET application queues across applications with one fixed path. IIS Integrated mode does not use these application queues and reports zero there. [Microsoft IIS guidance](https://learn.microsoft.com/en-us/iis/application-frameworks/building-and-running-aspnet-applications/aspnet-20-breaking-changes-on-iis), [Microsoft PDH path examples](https://learn.microsoft.com/en-us/aspnet/signalr/overview/performance/using-signalr-performance-counters-in-an-azure-web-role)

The same query reads `\Web Service(_Total)\Current Blocked Async I/O Requests` and `\Web Service(_Total)\Total Blocked Async I/O Requests`. The gauge shows how many requests are held by IIS bandwidth throttling at the sample. The per-second rate shows blocking that occurred between samples, including when the current count has returned to zero. It uses the existing two-baseline gate and restarts warm-up when the cumulative value drops. [Microsoft Web Service counter reference](https://learn.microsoft.com/en-us/previous-versions/aa394345(v=vs.85))

Using the existing `http` query lets each aggregate record whenever its provider is available, independently of the machine-wide ASP.NET object's version fallback. The three fields carry numbers only. Missing and unusable readings are omitted and genuine zeros are retained. The `/series` response lists them under `http` with labels and units. The same group is available through `unravis blackbox series --group http`, MCP `blackbox_get_series`, and Code mode `unravis.blackbox_get_series`.

## Budget

| Resource | Per recorded round | Basis |
|---|---|---|
| CPU | Up to 3 more PDH counters on the already-open query | Fixed paths, with one formatted read per available counter and one rate calculation. The shared engine checks readings for NaN and Inf before accepting them. Same query collection, refresh triggers and cadence. |
| Memory | 2,840 → 3,352 bytes allocated (+512) | `TestPerGroupFootprintBudget`, 64 measured rounds after warm-up using the shared fake counter source. Existing limit 5,700 bytes. |
| Allocations | 15 → 21 (+6) | Same measurement with all three readings present. Existing limit 30 allocations. |
| Disk | About 90 extra uncompressed JSON bytes when all three fields have short values | Three optional scalars in the existing sample. The exact size varies with the digits and rate precision. |
| I/O | No extra operations | Same query and sample write. |
| SQL | None | No SQL work. |

## Tests that hold it

- Fake readings exercise all three paths, missing objects and readings, unexpected application and site names, invalid status, NaN and Inf, rate warm-up and reset, and genuine zero values in JSON.
- Series tests exercise labels, units, zero values, omission from older samples and access to machine totals when per-pool rows exceed the CLI and MCP line cap. The Code mode declaration snapshot includes the `http` group help.

## Not measured

No real IIS host was used. Counter availability under the recorder account, values under Classic and Integrated workloads, bandwidth-throttling behavior, native PDH CPU cost and live recording-to-series parity remain unverified.
