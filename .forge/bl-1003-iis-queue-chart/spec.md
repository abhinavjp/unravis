# BL-1003 spec: Waiting requests per pool

Traces: G = Goal items in `context.md`; D = `decisions.md`; E = evidence row; R = research note claim. "The doors" = `unravis blackbox series --group http`, MCP `blackbox_get_series` (group `http`), Code mode `unravis.blackbox_get_series`. Perfmon is the Performance Monitor that comes with Windows; its counters are what the recorder reads. An app pool is one group of websites that IIS runs together.

## Requirements

### The answer (backend; same code for the screen and the doors)

| ID | Requirement (observable) | Trace |
|---|---|---|
| REQ-001 | Every per-pool line of group `http` has a plain label that names the pool and the Perfmon counter, for example "Requests waiting in the queue (CurrentQueueSize), pool OrdersPool". No per-pool line has its key as its label. A test over a three-pool recording asserts this for 12 lines. | G3, E (label = key) |
| REQ-002 | The three machine-wide lines keep their labels and stay first; after them the lines are in field order, all pools together: every pool's size, then every pool's oldest age, then rejected, then arrival, pools in name order inside each field. With the 40-line cut of the doors the size of every pool survives for up to 37 pools, and `truncated` is true when lines are cut. | G3, E (order, cap) |
| REQ-003 | Units in the answer are right for the counter: `maxQueueItemAge` carries the unit the live read proves (expected seconds, `sec`; expected unit change from `ms`), `arrivalRate` is `perSec` if the Windows performance counter reports a per-second value, `rejectedRequests` carries the unit the live read proves (a per-second rate or a running total) and its label says which. Each unit change has a test and a line in the contract fragment of P-03. Until P-01's read is done this requirement is open. | G5, R new finding 1, 5 |
| REQ-004 | The label of the oldest-age line says it has no value while nothing is waiting (D-3 A), in the doors too. | D-3 |
| REQ-005 | No per-pool label or caption contains "Integrated". The ASP.NET application queue line keeps "0 is normal in Integrated pipeline mode" (existing test `blackbox_series_test.go:51` still passes). The per-pool size line's label ends "0 means nothing was waiting." | G2, D-2, R claim 2 |
| REQ-006 | A pool name with dots, spaces, parentheses or a `#2` suffix stays one pool: its four keys split correctly on the screen and in the doors, and the name shown is the recorded name with control characters removed. A test uses "api.example.com pool (blue)#2". | E (names) |
| REQ-007 | A pool that has no reading in a bucket leaves a gap there, never a zero; a pool whose counters were not readable shows in the group's "not read" note. | G (R1 Done when) |

### The screen

| ID | Requirement | Trace |
|---|---|---|
| REQ-008 | Open charts shows a card "Waiting requests per pool" (D-1 A), one line per pool named by the pool, busiest pool (highest peak size, then oldest age) first, at most 5 drawn at first with a chooser for the rest. Final layout from the approved prototype. | G1, D-1 |
| REQ-009 | The card's first sentence reads: "Requests that reached the server and are waiting for a website to pick them up. Usually 0." (final wording from the prototype). A pool is one group of websites that IIS runs together (an application pool). Under it, one line each for size, oldest, turned away, arriving, in plain words with the Perfmon name in brackets. | G1 |
| REQ-010 | A second card (D-1 A) holds the machine-wide lines under its own plain title; it carries the Integrated-mode note on the ASP.NET application queue line only. | G2, D-1, D-2 |
| REQ-011 | A flat-zero range says "Nothing waited in this range." (a true reading shown as zero; log scale hides zeros and says how many). A range with no reading says why from the group's cover note. | G1 |
| REQ-012 | A help line says: when a pool's queue is full (limit 1000 unless changed), IIS refuses new requests with a 503; that refusal is logged in a different log (HTTPERR) that this chart does not read. Behind one "?". | R claims 1 and 5 |
| REQ-013 | The oldest-age strip is in the unit the live read proves (REQ-003) and, per D-3 A, shows the caption instead of an empty chart when the size line is 0 for the whole range. | D-3 |
| REQ-014 | States: empty (no IIS or no pools), loading, error, one pool, many pools (30), long or dotted names, `#n` names, growing queue, rejected burst, age absent while empty, pool recycled mid-range, counters not readable, keyboard (Tab to every control, Esc closes only the charts), 390 px without sideways scroll. | G1 |
| REQ-015 | The quick question for the web becomes a per-pool one (final label from the prototype) and picks at most 6 lines with the busiest pool's size and age first. | E (quick question) |
| REQ-016 | Lane picker: per D-4 A the existing lane `hq` keeps the busiest pool and its tooltip names that pool; the lane copy no longer says "Integrated" anywhere and says "running total" or "per second" for `rej` only as the live read proves. | G4, D-4 |

### Proof

| ID | Requirement | Trace |
|---|---|---|
| REQ-017 | One key list fixture `internal/server/testdata/series-http-keys.json` (keys, labels, units of a three-pool recording) is asserted by a server test, by the MCP tool called against the real server handler, and by the web card model. The CLI is covered by the op mapping test of BL-1002 P-03 (`TestBlackboxSeriesCLIRunsTheTool`). | G3 |
| REQ-018 | Live on BG-SRV-UK-01: the pool names, the four counter names (`typeperf -qx "HTTP Service Request Queues"`, a Windows command that lists a counter set, or the recorder's own recording), and the units match what the series shows; one chosen minute matches Perfmon within one reading; the empty-queue age behaviour is recorded. | G5 |
| REQ-019 | Build-fidelity gate passes for the approved prototype. | PIPELINE.md step 13 |
| REQ-020 | Two pools whose cleaned names are equal when case is ignored (for example "Shop" and "shop", or names that differ only by a trailing space) never get two equal labels: the later one gets the suffix " (2)" (then " (3)"), and the key is unchanged. A test over a recording with such pools asserts that no two labels of group `http` are equal. | CLU-43, E (names) |

## Plain-English copy rules

First-time investigator: no "HTTP.sys" or "kernel" in a label (words "waiting for a website" instead; the technical name in the help and in brackets); one sentence per help; the Perfmon name in brackets; "0 means nothing was waiting" rather than a verdict; no threshold (no source gives one); "turned away" for rejected; every sentence passes the antislop check; text budget "one in, one out" (`docs/prototypes/KNOWN-CONFUSIONS.md`).

## Footprint

None. Reading side only; the sampler's own budget (3,352 B, 21 allocs) is not touched.

## Non-goals

HTTPERR by reason; thresholds; recording pool limits (`queueLength` per pool is not recorded: the help says "1000 unless changed"); lanes chosen by pool name (D-4 B); a new collector.
