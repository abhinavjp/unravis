# BBM-1: read-only Blackbox tools on MCP and Code Mode: footprint record

Packet: BBM-1 (from the Opus security review). Rule: `LOAD-NOT-DURATION.md`. Numbers come from reading the code and from tests over a fake dashboard that counts requests (2026-12-01). **Nothing was run against a live recorder, a real dashboard or a real Blackbox.**

## What changed

Four tools on the MCP bridge (`internal/mcp/blackbox.go`, `blackbox_host.go`, `blackbox_coverage.go`): `blackbox_get_status`, `blackbox_get_series`, `blackbox_get_events`, `blackbox_get_coverage`. They add no timer, no background work and nothing to the recorder. Each call is one request from the AI tool to the dashboard the person already runs; the dashboard then does what its own Blackbox page does.

## Load of each call

| Call | Requests to the dashboard | What the dashboard does | Caps |
|---|---|---|---|
| `blackbox_get_status` (no id) | 1 `GET` of the Blackbox list, then none for 30 seconds (cache per bridge) | probes every saved Blackbox in parallel and starts the recorder status reads, as the Blackbox page does | list answer read up to the bridge's 16 MB body limit; only the listed fields are kept |
| `blackbox_get_status` (id) | 1 `POST .../check` with no body | one probe of that Blackbox | the dashboard caps the answer at 16 KB |
| `blackbox_get_series` | 1 `POST .../series` | one read of the recording for the window, plus the SQL samples | window at most 24 h; 1 to 120 points (default 60); 1 to 4 groups from a fixed list; width sent as 0, no shape; at most 40 lines kept; processes only if asked for |
| `blackbox_get_events` | 1 `POST .../series` with 1 point | the same read as a series call | window at most 24 h; at most 20 event ids, 50 dumps, 100 gaps, 100 markers, 100 host breaks |
| `blackbox_get_coverage` (no id, no host) | 1 `GET` of the Blackbox list (cached 30 seconds) | nothing beyond the list read: the answer is built from the recorders' own status | none new |
| `blackbox_get_coverage` (id or host) | 1 cached list read, then 2 `POST .../series` (the last 24 hours, and the last 10 minutes so the newest record is exact to a few seconds) | the same reads as two series calls | at most 3 calls, all counted by the 6 a minute limit and run one after the other |
| any tool with `host` instead of `id` | the cached list read (no extra request inside 30 seconds) | none | the host name is matched against the saved names only; no request carries it |

Limits enforced by the bridge, before any request is made: at most 6 Blackbox calls a minute per bridge (a cached list read does not count), one in flight at a time (a second call is refused with `busy`, never queued). The dashboard's own limits are higher (7 days, 600 points, 400 keys); the bridge only asks for less.

Each call returns after one dashboard answer. There is no polling, no retry loop beyond the existing one retry after a restarted dashboard, and no time limit that stops recording: the existing five-minute operation deadline of every MCP tool applies to the AI tool's wait, not to the recorder.

## Memory and size

The tool answer is built from a fixed set of fields, with every host-written string cut at 200 runes and control characters removed, so its size is bounded by the caps above: at most 40 lines x 120 points x 4 numbers for a series, plus 8 processes (the dashboard's own cap). It must fit the existing 256 KiB frame budget of the MCP envelope; rows are dropped from the end and the answer says so if it does not.

## Recorder footprint

Zero change. No recorder code, collector, wire format or file was touched; the per-group budget tests in `internal/blackbox` are unchanged.

## Tests that hold it

`internal/mcp/blackbox_test.go`: `TestBBPathBuildsOnlyTheThreeRoutes`, `TestBBIDFuzzIsRefusedWithZeroRequests`, `TestRawRequestRefusesEveryBlackboxRoute`, `TestBBMethodsAndBodies` (exact requests made per tool), `TestScopedBridgeRefusesTheBlackboxTools`, `TestBlackboxBoundsAreRefusedBeforeAnyRequest`, `TestBBLinesAreTrimmedAndTruncatedIsSet`, `TestBBRateLimitAndOneInFlight`, `TestBBStatusListIsCachedFor30Seconds`. All use a fake dashboard that counts hits.

## Not measured

Not measured on a live system: the real cost of the dashboard list probe and of a 24 hour series read on a large recording or a remote share, the real answer sizes (the fake answers are small), and whether the 6 calls a minute limit is comfortable for a real investigation. The tests prove the limits are enforced, not that these numbers suit a live recorder.
