# BL-820 and BL-821: last boot time and link speed: footprint record

Backlog: BL-820, BL-821. Rule: `LOAD-NOT-DURATION.md`. Numbers below are measured over fakes only (2026-12-02).

## What changed

Two optional fields on the hourly `facts` group (`internal/blackbox/facts.go`):

- `bootTime`: last boot, RFC 3339 UTC, one string. Read as now minus `windows.DurationSinceBoot()` (a `GetTickCount64` wrapper). No new dependency.
- `links`: `[{name, mbps}]`, at most 8, sorted by name, names clipped. One `GetAdaptersAddresses` call (iphlpapi) with address lists skipped. Only connected Ethernet and Wi-Fi adapters whose description does not say "virtual" are kept; loopback, tunnel and down adapters are skipped. No addresses are read or stored.

A value that cannot be read is named in `unread` (`links`); nothing fails. Other platforms are unchanged.

## Budget

| Resource | Budget | Why |
|---|---|---|
| CPU, SQL, network | one syscall pair per hour | rides the existing hourly facts read; no new timer |
| Memory | one 16 KB buffer per hour (retried at most twice if larger) | freed after the read |
| Disk | at most about 450 JSON bytes per hour (8 links of about 50 bytes, plus the boot time) | facts is already written once an hour |

## Measured (fake read, `budget_pergroup_test.go`, facts row)

| | bytes/round | allocs/round | limit |
|---|---|---|---|
| Before (no boot time, no links) | 33776 | 222 | 68000 / 450 |
| After (boot time, 8 links) | 34808 | 241 | 68000 / 450 (unchanged: not exceeded) |

## Tests that hold it

`facts_test.go`: `TestFactsLinksAreSortedCappedAndClean`, `TestFactsBootAndLinksJSONShape`, plus the per-group budget test.

## Not measured

Nothing was read on a real Windows server. The real `GetAdaptersAddresses` read, the adapter filter (for example a Hyper-V host's virtual switch, teamed NICs, or a link speed reported as unknown) and the real boot time are unverified. After a sleep or hibernate the tick count may differ from the true boot time.
