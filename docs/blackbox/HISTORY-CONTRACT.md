# Historical Blackbox retrieval: the history.v1 contract (BL-1211, packets H0 and H2)

Source of truth for the types is `internal/bbhistory/contract.go`; the engine is `internal/bbhistory/engine.go`. This file states the rules the engine keeps. The audit that asked for it is `docs/research/historical-retrieval-audit.md`.

## What is built, and what is not

Built (fixture-proven, see "Proof"): the contract types, the closed status words, cursor paging, a streaming engine for ONE server over all main collectors and the SQL kinds the reader serves, per-collector coverage, a read report, a byte budget, the read slot and the 40 s wall cap.

Not built: the retention ledger (H1), multi-server fan-out and the merged timeline (H4), the server route, CLI, MCP, Code Mode, `ops` verb and UI doors (H5 to H9), serving SQL statement text (H10), `recordId`s on rows, the windowed coverage judge for redis, mongo, facts, paths, extras and diskCpu (H3). No live read of any real server has been made.

## Time

- Range is `[from, to)` in UTC. A sample at exactly `from` is in the answer. A sample at exactly `to` is not. This is the rule of `blackbox.ReadSamples` (`!T.Before(from) && T.Before(to)`) and the answer echoes it as `"bounds":"[)"`.
- Request times are RFC 3339 with `Z` or an offset; an offset is converted to UTC. A time without a zone does not parse. Every time in an answer is UTC (`"timeZone":"UTC"`).
- A range that reaches past now is cut back to now and `range.clippedTo` says so. A range that starts in the future, is empty, or is longer than 366 days is refused (`bad_request`).

## Closed status words

Every span of every collector carries exactly one: `data`, `no_events`, `never_recorded`, `collector_off`, `collection_failed`, `expired`, `restricted`. Each non-data span also carries a fixed `reason` word and an `evidence` word (`sample`, `sample.missing`, `manifest`, `housekeeping`, `config`, `policy`, `reader`, `inferred`).

| Word | Meaning here | Proof used |
|---|---|---|
| data | the collector has readings in the span | the samples |
| no_events | recorded, nothing to report (event collectors only: events, dumps, SQL deadlocks and health) | the group is in the samples with no entry, or the SQL hour file exists with no line of the kind |
| never_recorded | the hour ends before the recording began | manifest `created` (else the first run) |
| collector_off | the recording ran, this collector was not in it | the samples never held the group; no SQL file for the hour; the source has no SQL; or the caller said so (`Options.Off`, evidence `config`) |
| collection_failed | the recording should hold it and does not | a `Missing` word on the samples; a manifest gap (reason carries the cause); a listed file that is missing or unreadable; no file for an hour after the oldest kept one; a read that stopped before the hour (`read-stopped-*`) |
| expired | housekeeping removed it | a `housekeeping` manifest event naming a file range that covers the hour; else `inferred` (see below) |
| restricted | not served to this caller | `Options.Restricted`; the SQL folder is locked to this account; statement text (always) |

Collector status is `data` when it has readings anywhere in the range, otherwise the leading missing word (restricted, collection_failed, expired, never_recorded, collector_off, no_events). `complete` is true only when every span is `data` or `no_events`. Data with `complete:false` is partial and the spans say where. An hour is never healthy or zero because it is missing.

`Options.Off` is today's settings. It only renames hours that have no reading and never hides one: the audit's point that a setting says nothing about a past time is kept.

### Expired without H1

The manifest keeps its newest 200 events, so the housekeeping record of an old removal can be gone. An hour older than the oldest kept file, with no removal record, no gap and not before the recording began, is reported `expired` with `evidence:"inferred"` and reason `older-than-oldest-kept-file-no-removal-record`. That is a claim by elimination, not proof. H1 (a ledger of removed hours) turns it into `evidence:"ledger"`. A consumer that needs proof must treat `inferred` as unproven.

## Coverage and read report

- Coverage is given for every requested collector, even an empty one, per UTC hour clipped to the range, merged into spans. It is on the first page only (empty cursor) because it needs a pass over the whole range.
- `read` reports files, samples, torn, dropped, missing and corrupt file names, bytes read against the budget, the most samples held at once (`peakSamplesHeld`), the SQL counts (`notServed` counts statement-text lines that were skipped, never decoded), and why a read stopped (`byte-budget`, `reader-limit`, `time-cap`, `cancelled`, `page-full`). `complete` is false for any lost, torn, corrupt or cut input.
- Hours not reached because a read stopped are `collection_failed` with reason `read-stopped-<why>`. They are never data and never zero.

## Paging

- `page.limit` rows (default 500, at most 5000) and at most `Options.MaxPageBytes` of row JSON (default 1 MiB); a page always holds at least one row.
- Rows are ordered by `(t, collector, seq, run)`. `nextCursor` is the position after the last row; it is empty on the last page. The cursor is tied to the query (server, range, collectors); another query's cursor is refused. A page after the first is the timeline alone.
- A timeline-only page stops reading once it knows there is one more row (read stopped `page-full`).

## Memory and time bounds

- One hourly file's samples are held at once (the existing reader decodes one file at a time through `clioffline.ReadWindow`); the window is never loaded whole. Plus the page (at most `MaxPageBytes`) and, for coverage, one small code per collector per hour of the range (at most 8,784 hours).
- The existing read slot applies to every hour read (`blackbox.ReadSamples`, `ReadSQLSamplesFor`). Input is capped at `Options.MaxReadBytes` (128 MiB default) over the whole read; the wall cap is 40 s. The reader's own per-file limits (100,000 decoded samples, 128 MiB per call) still apply and are reported as `reader-limit`.
- Not bounded here: one hour at the `all` process scope is about 20 MB of file; its decoded form is held for that hour (the reader's own behaviour, not changed by this package).

## SQL statement text

Never served. `sqlDmv.qtext` is always `restricted` (reason `statement-text-not-served`, evidence `policy`) and is never read. The hook for the future decision is `statementTextServed()` in `contract.go`: it returns false and nothing is built behind it. BL-1175 and BL-1066 still forbid statement text to the RC Agent, ops, MCP and Code Mode; packet H10 reconciles that with owner decision D3 and changes every guard together.

## Proof

All tests are fixtures (folders written by `internal/bbhistory/history_test.go`), named `BL-1211 fixture: ...`: the 11 Dec 2026 15:00 to 17:00 UTC example, boundary samples exactly at from and to, a missing hour, a manifest gap, an expired hour (housekeeping record and inferred), a never-recorded hour, collector off and Missing words, a torn file, a lost file, SQL off, a source with no SQL access (a locked SQL folder is coded but not fixture-tested), a restricted collector, statement text in a SQL file, paging across a cursor, a refused foreign cursor, the page byte budget, a spent read budget, the wall cap, a clipped future range, and a 7 day range with 168 files that asserts one hour held at once and a heap growth bound. Not proven: any live recorder, a share or URL source, a day with a daylight-saving change in the host zone (all times are UTC), reads over 7 days.
