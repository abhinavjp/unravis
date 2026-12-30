# Historical Blackbox retrieval: the history.v1 contract (BL-1211, packets H0 and H2)

Source of truth for the types is `internal/bbhistory/contract.go`; the engine is `internal/bbhistory/engine.go`. This file states the rules the engine keeps. The audit that asked for it is `docs/research/historical-retrieval-audit.md`.

## What is built, and what is not

Built (fixture-proven, see "Proof"): the contract types, the closed status words, cursor paging, a streaming engine for ONE server over all main collectors and the SQL kinds the reader serves, per-collector coverage, a read report, a byte budget, the read slot and the 40 s wall cap.

Built since: the removed-hours ledger in the manifest (H1: `removed`, `removedSince`; written by every file removal, `internal/blackbox/manifest.go`, `store.go`), multi-server fan-out with one merged timeline and record ids (H4: `RunMany`), and the server route (H5: `POST /api/blackbox/history`, below).

Not built: the CLI, MCP, Code Mode, `ops` verb and UI doors (H6 to H9), enabling SQL statement text (H10 is built, off), MCP-rule record ids (the default id is `<server>:<collector>:<UTC time>:<collector>|<run>|<seq>`), the windowed coverage judge for redis, mongo, facts, paths, extras and diskCpu (H3). No live read of any real server has been made.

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
| collector_off | the recording ran, this collector was not in it | the samples never held the group; no SQL file for the hour; the source has no SQL; or the caller said so (`Options.Off`, evidence `config`). Reason `not-applicable` (evidence `sample`): the samples carry an `absent` list that names the collector, meaning the recorder found it does not apply on this PC (for example no IIS). Not a failure; a `Missing` word in the same hour still wins. Recordings written before the list existed have none and read as before (`not-in-recorded-samples`) |
| collection_failed | the recording should hold it and does not | a `Missing` word on the samples; a manifest gap (reason carries the cause); a listed file that is missing or unreadable; no file for an hour after the oldest kept one. An hour the read never reached is NOT this word (see `coverageTo` below) |
| expired | housekeeping removed it | a `housekeeping` manifest event naming a file range that covers the hour; else `inferred` (see below) |
| restricted | not served to this caller | `Options.Restricted`; the SQL folder is locked to this account; statement text (unless every door of `STATEMENT-TEXT-PROTECTION.md` that applies is enabled; none is) |

Collector status is `data` when it has readings anywhere in the range, otherwise the leading missing word (restricted, collection_failed, expired, never_recorded, collector_off, no_events). `complete` is true only when every span is `data` or `no_events`. Data with `complete:false` is partial and the spans say where. An hour is never healthy or zero because it is missing.

`Options.Off` is today's settings. It only renames hours that have no reading and never hides one: the audit's point that a setting says nothing about a past time is kept.

### Expired: the ledger, and what is still inferred

Every removal of a recording file adds its hour to `manifest.removed` (merged spans, at most 512; the oldest is dropped past that and `removedSince` moves up). An hour in the ledger is `expired` with `evidence:"ledger"`: proof. `removedSince` says when the folder began keeping it: an hour that ended after that moment and is neither a kept file, in the ledger, nor before the recording began was not removed by this recorder, so it is a `collection_failed`, not an expiry. Folders written before the ledger have no `removedSince`, and for them the older rule below still applies.

Older rule: the manifest's event list holds at most 200 events. When it is full it drops the oldest repeat events first (host-still-slow, collect-still-failing, write-still-failing, and every throttled marker after the oldest one with the same detail), then the oldest events of any kind, so an older stretch can keep its rare events while its repeated notes are gone. The housekeeping record of an old removal can still be gone. An hour older than the oldest kept file, with no removal record, no gap and not before the recording began, is reported `expired` with `evidence:"inferred"` and reason `older-than-oldest-kept-file-no-removal-record`. That is a claim by elimination, not proof. The ledger replaces it for every removal made after it was introduced. A consumer that needs proof must treat `inferred` as unproven.

## Coverage and read report

- Coverage is given for every requested collector, even an empty one, per UTC hour clipped to the range, merged into spans. It is on the first page only (empty cursor) because it needs a pass over the whole range.
- `read` reports files, samples, torn, dropped, missing and corrupt file names, bytes read against the budget, the most samples held at once (`peakSamplesHeld`), the SQL counts (`notServed` counts statement-text lines that were skipped, never decoded), and why a read stopped (`byte-budget`, `reader-limit`, `time-cap`, `cancelled`, `page-full`). `complete` is false for any lost, torn, corrupt or cut input.
- Hours not reached because a read stopped (`byte-budget`, `reader-limit`, `time-cap`, `cancelled`) are not given any status word: nothing was learned about them, so no word may be claimed. The server then has `coverageTo` (the start of the first hour not read in full; that hour is left out too, since it was read only in part), every collector is `complete:false`, and its spans end at `coverageTo`. Ask again with `from = coverageTo` for the rest; each request stays inside its own read budget. When not even the first hour could be read, `coverageTo` equals the range start, the server is `collection_failed` with reason `read-stopped-<why>` and has no coverage (asking again the same way will not help: name fewer collectors or try later). Before MCP contract 28 these hours were `collection_failed` / `read-stopped-*`, which said the recording had lost hours it still held.
- Measured on a live recording (this PC, about 1 MB an hour, `docs/blackbox/LIVE-CHECK-2026-12-20-history.md`): the 128 MiB budget covers about 5.5 days in one request; 7 days take two.

## Paging

- `page.limit` rows (default 500, at most 5000) and at most `Options.MaxPageBytes` of row JSON (default 1 MiB); a page always holds at least one row.
- Rows are ordered by `(t, collector, seq, run)`. `nextCursor` is the position after the last row; it is empty on the last page. The cursor is tied to the query (server, range, collectors); another query's cursor is refused. A page after the first is the timeline alone.
- A timeline-only page stops reading once it knows there is one more row (read stopped `page-full`).
- A first page can hold no rows when the coverage of several servers spent the request budget (a server it left no room for is `collection_failed` / `request-budget` with `coverageTo` at the range start). It then still has a `nextCursor`, at the range start: the timeline pages that follow read little and give every server's rows.

## Memory and time bounds

- One hourly file's samples are held at once (the existing reader decodes one file at a time through `clioffline.ReadWindow`); the window is never loaded whole. Plus the page (at most `MaxPageBytes`) and, for coverage, one small code per collector per hour of the range (at most 8,784 hours).
- The existing read slot applies to every hour read (`blackbox.ReadSamples`, `ReadSQLSamplesFor`). Input is capped at `Options.MaxReadBytes` (128 MiB default) over the whole read; the wall cap is 40 s. The reader's own per-file limits (100,000 decoded samples, 128 MiB per call) still apply and are reported as `reader-limit`.
- Not bounded here: one hour at the `all` process scope is about 20 MB of file; its decoded form is held for that hour (the reader's own behaviour, not changed by this package).

## SQL statement text

Protected statement text (owner decision D3, packet H10) is built and **off on every interface** until an independent security review is recorded. The rules, the switch and the review checklist are `STATEMENT-TEXT-PROTECTION.md`. As shipped, `sqlDmv.qtext` is `restricted` (reason `statement-text-not-served`, evidence `policy`) and no statement file is read. With a door enabled, a request that names `sqlDmv.qtext` gets the answer's `untrustedStatementText` object (labelled, scrubbed, bounded, audited); a recording that is not a local folder stays `restricted` (`statement-text-local-only`).

## Proof

All tests are fixtures (folders written by `internal/bbhistory/history_test.go`), named `BL-1211 fixture: ...`: the 11 Dec 2026 15:00 to 17:00 UTC example, boundary samples exactly at from and to, a missing hour, a manifest gap, an expired hour (housekeeping record and inferred), a never-recorded hour, collector off and Missing words, a torn file, a lost file, SQL off, a source with no SQL access, a locked SQL folder, a range over UTC midnight, a 30 day range mostly removed (`proof_test.go`), a restricted collector, statement text in a SQL file, paging across a cursor, a refused foreign cursor, the page byte budget, a spent read budget, the wall cap, a clipped future range, and a 7 day range with 168 files that asserts one hour held at once and a heap growth bound. Not proven: any live recorder, a share or URL source, a day with a daylight-saving change in the host zone (all times are UTC), reads over 7 days.

Synthetic 7-day performance (29 Dec 2026, `SYNTH_PERF=1 go test ./internal/bbhistory -run TestSynthSevenDay -v -timeout 30m`, a 4 core Linux container, not a server): with every group (40,320 samples, 264 MiB) coverage of the week took 4 calls and 21 s, the whole timeline 719 pages and 190 s (slowest page 451 ms, 2.2 GiB read over all pages, about 9 times the recording). At `all` process scope (497 MiB a day) coverage took 28 calls and 41 s, a first page 1.5 s (128 MiB budget, 6 hours reached), one hour on day 4 345 ms. Every call stayed inside 128 MiB and 40 s and held one hourly file (240 samples).

## Several servers (H4)

`RunMany(ctx, []Server, Request, Options)` reads each server on its own under its own budgets, one after the other (the read slot is shared). A server that cannot be read is `status:"collection_failed"` with a reason (`unreachable`, `busy`, `not-listed`) and the others are unaffected. `servers[].status` is `data` when the server was read; its coverage says how completely. The timeline is one list ordered by `(t, server, collector, seq, run)`; each row has a `recordId` unique across servers. A page reads at most one page of rows from each server after the cursor, merges them, and returns the first page of the merge, so merged pages equal the merged whole. At most 16 servers; the same server twice is refused.

## The route (H5)

`POST /api/blackbox/history` with the history.v1 request plus `"servers":["bb-<id>", ...]` (saved Blackbox ids, one to 16). The session token, host and origin checks and the 1 MiB body limit are the route table's, as for every Blackbox route. Added here: 6 reads a minute and one read at a time (429 `rate` / `busy`); only a listed Blackbox is read (an unlisted id is a failed server, `not-listed`); a malformed request (range empty, in the future or over 366 days, unknown collector, page over 5000, a cursor from another query) is a 400 before it spends the budget; the audit line `blackbox history read` carries counts, the range and how the read ended, never an id, host, path or key. Collectors restricted by policy (statement text) answer `restricted`. Until H6 to H9 land the route has no caller in the app: `docs/ui/entrypoints.json` lists it as backendOnly under BL-1211.

## Partial servers: the `complete` flag (H6 to H8)

A server's `status` is one of the closed words and says whether the server could be read at all (`data`) or why not. A server read with `status:"data"` can still have lost part of the range, so every server also carries one boolean, `complete`, and the CLI, the MCP tool and the ops reader print it first (the MCP answer and the ops data also have it at the top level, true only when every server is complete; the MCP envelope's `partial` is its negation).

`complete` is true only when all of these hold: no file of the read was torn, dropped, missing, corrupt or written by a newer version; nothing stopped the read (`byte-budget`, `time-cap`, `cancelled`; a page that stopped only because it was full does not count); the SQL files were read without drops, damage, limits or a lock; and no requested collector has a span that is `collection_failed`, `expired` or `never_recorded`. `collector_off`, `no_events` and `restricted` are not lost data, so they do not make a server incomplete. A server that could not be read at all is never complete. A later page (no coverage) judges the read alone.

## Doors (H6 to H8)

| Door | How | Notes |
| --- | --- | --- |
| Route | `POST /api/blackbox/history` | H5; the only reader of saved Blackboxes. |
| CLI | `unravis blackbox history --server ID\|HOST ... --from T --to T [--collector C ...] [--limit N] [--cursor C]` | Runs the MCP tool, so its limits (6 Blackbox calls a minute, one at a time, 366 days, 16 servers) are the tool's. The table says `Complete: NO` and names the partial servers on its first line; `-o json` prints the tool's data. Like every command of this CLI the default format is the table; `UNRAVIS_OUTPUT=json` makes JSON the default. |
| MCP | `blackbox_get_history` (contract 27) | `servers` takes ids or host names; scoped (limited-grant) bridges refuse it like the other Blackbox tools; recorded text is cleaned again and listed as untrusted (`timeline[].values`, `servers[].reason`, `run`). |
| Code Mode | `unravis.blackbox_get_history({...})` | Typed binding in `internal/codemode/bindings/testdata/unravis.d.ts`. |
| Ops reader | `unravis ops history --from T --to T [--collector C ...] [--limit N] [--cursor C]` | One server (the local recording), no route. Inside the ops boundaries: a 24 hour window ending no later than now, the load guard, the Budget counts the bytes the engine reads, an audit line per call, no folder path or id, text values of rows left out. A missing hour is data (`complete:false`), not an exit code; only a cap gives exit 7. Salt: `unravis.history` (table revision 2026-12-18.1). |

The statement text of SQL stays unserved on every door until its review is recorded (`STATEMENT-TEXT-PROTECTION.md`). Recorded values are data fields only; no sentence of any door repeats a recorded string.

## Review fixes (BL-1211)

- **A stop is not the end.** Any stop of a server's read other than a full page (`byte-budget`, `time-cap`, `reader-limit`, `cancelled`) means there is more to read. The merged page is cut at the last row of the earliest stopped server, `page.nextCursor` points there, and that server says `complete:false`. A stopped server that read no row at all gives an empty page without a cursor (a budget smaller than one hour of one file cannot be paged past). The same holds for one server.
- **An early failure stays.** A server that a page could not read (in full) is named in the cursor. On later pages it says `complete:false` with reason `earlier-page-incomplete`: its rows before the cursor are not in the pages. Start again without a cursor to get them.
- **Requests.** No SQL file is asked for an hour with no listed recording file. After a source refuses the read key or throttles this PC, nothing more is asked of it in that read.
- **Gap reasons** are `recorder-gap-late`, `recorder-gap-restart`, `recorder-gap-crash`, `recorder-gap-disk-low` or `recorder-gap-other`.
- **Collector names.** `sqlDmv` means every SQL kind the reader serves (`sqlDmv.requests`, `sqlDmv.qhash`, ...); `sqlDmv.qtext` is not part of it, is asked for by its own name and is answered `restricted`. A test runs every collector name quoted in the docs and help through the request check.
- **Host paths.** No row holds a host folder. The `paths` collector gives a path of the recorder's own fixed list by name and any other as `added path N` (as `blackbox_get_facts`); the `logs` collector gives the file name only; any other text of a row has a drive path or UNC path replaced by `(path withheld)`. The engine does this, so the route, CLI, MCP and ops reader return the same rows; the MCP tool masks again.
- **Request budget.** One request over all its servers has one wall clock (90 s) and one byte allowance (256 MiB), shared by the servers in order (each server also keeps its own 40 s and 128 MiB). A server the budget leaves no room for is answered `collection_failed` with reason `request-budget` (or `cancelled` when the caller went away), `complete:false`, and no rows of any other server are shown past the point where its rows would be unknown; ask for such a server again in its own request. The read stops when the client disconnects (the route passes the request context), which frees the one-at-a-time slot.
- **SQL bytes.** The bytes of the SQL files count in the read budget (`MaxReadBytes`, the caller's `OnRead`, the request allowance). A SQL read the budget stops is `byte-budget`, never a quiet hour. A SQL hour may overshoot a budget the caller lowered by at most the reader's own 64 MiB per hour.
