# BL-1002 spec: IIS request log chart group

Traces: G = Goal items in `context.md`; D = `decisions.md`; E = evidence row in `context.md`. Words "the doors" mean CLI `unravis blackbox series`, MCP `blackbox_get_series` and Code mode `unravis.blackbox_get_series`.

## Requirements

### The answer (backend, the same series route for the screen and the doors)

| ID | Requirement (observable) | Trace |
|---|---|---|
| REQ-001 | For every site the series answer carries a line for each of: requests, 2xx, 3xx, 4xx, 5xx, exact 500, 502, 503 and 504, timed requests, slower than 1 s, 5 s and 30 s, p50, p95, p99 and max `time-taken`, unreadable log lines, log bytes not read yet. A test lists the keys of one fully populated site and the list has 19 entries, 11 of them the existing ones. | G1, E (answer charts 11 of 19) |
| REQ-002 | The 11 existing keys keep their names, units, labels and relative order (the MCP cut keeps the first lines). | E (MCP cut) |
| REQ-003 | Each flag a site carried in a time bucket (`reset`, `rollover`, `noTimeTaken`, `layoutUnverified`, `behind`, `unreadable`) is answered as an ordinary line of group `iisLog` named for the site and the flag, so the screen and the doors read it with no new answer field. A flag line exists only for a flag that was set in the window. Its label says in words that a point means "this happened in this reading", and that no point means "it did not happen" (the one place where absence is not "not read"). | G2, G4 |
| REQ-004 | `coverSec` and `omitted` stay answered as group lines. `omitted` keeps meaning "sites with logging on that were not read (over the site limit of 32)". `readCapped` is not charted today and stays out of the answer; a site that is being caught up already shows the `behind` flag (REQ-003). | E |
| REQ-005 | The answer for a host with 32 sites, 600 points and the extended keys never exceeds the server response limit (16 MiB, `server.go:35`) in JSON or in the binary M4 form: a test builds that worst case and asserts a 200, not a 413. Up to 8 sites carry every key; beyond that lines are cut lowest-priority first (priority = the key order of REQ-001) and `truncated` is true. Other groups never lose a line to this group (existing test `TestIISLogSeriesCannotCrowdOutOtherGroups`). Arithmetic that makes this necessary: 32 sites x 19 keys x 600 points x 6 numbers x 8 bytes is about 17.5 MB before flags. | G1, E (cap 400, limit 16 MiB) |
| REQ-006 | When the answer is cut (more lines than the cap), `truncated` is true and the lines that stay are the same on the screen and on the doors for the same cap. | E |
| REQ-007 | A caller of the MCP tool or the CLI can ask for one site's lines only (a site selector beside `iisLog`), so a host with several sites does not lose the exact 5xx lines to the 40-line cut. The CLI help, the MCP description, the input schema and the Code mode declaration name the selector. A wrong or absent site is refused in plain words (REQ-026). | G4, E (40 lines) |
| REQ-008 | A row that counted nothing adds no point (a gap), a row that counted and found nothing adds a real zero. Nothing in this item changes that rule. | G2 |
| REQ-009 | No new key, label or flag carries a URL, query, address, user, referer, agent or cookie. The existing privacy test still passes. | E (privacy) |
| REQ-026 | A caller who asks for a site the answer does not have is told so in one plain sentence on every door (the CLI runs the MCP tool). A selector that is not `iisLog.W3SVC<digits>` (for example a site name such as "Default Web Site") is refused before any read with "Give a site as its W3SVC folder number, for example iisLog.W3SVC1. Site names are not accepted." A well-formed id with no line in the window is refused after the read with "No site W3SVC9 has readings in this window. Sites with readings: W3SVC1, W3SVC2." The list holds ids only (at most 32), never names, because names come from the monitored host and are untrusted text. A site that exists but has no point in the window is not refused: its lines come back with their gaps. | G4, CLU-22 |

### The reasons (data for the "why is there no line" text)

| ID | Requirement | Trace |
|---|---|---|
| REQ-010 | Every flag has one plain sentence in the app, kept in one place and used by the card and the lane tooltip: reset ("The recorder just started reading this log, so nothing was counted yet."), rollover ("IIS started a new day's log file."), noTimeTaken ("This log has no time-taken column, so there are counts but no times."), layoutUnverified ("The log's column layout could not be confirmed, so only counts are shown."), behind ("The recorder is catching up on a large log; the rest comes in the next readings."), unreadable ("The recorder could not read this log (a missing permission, or the file is gone)."). Wording final after the prototype. | G2 |
| REQ-011 | A site left out because its log is not a daily W3C file (or logging is off, or one central log is used) shows its reason by D-1: option A names the reason from the recording, option B shows the fixed fallback sentence. A recording that predates the field always shows the fallback sentence. | G2, D-1 |
| REQ-012 | A group that has no readings at all in the window says why from the group's cover counts (the existing "not read in this range" notes), never an empty card. | G2, E |
| REQ-027 | A stretch where the recording has no `iisLog` group at all says "No IIS request log numbers in this stretch. The reading may have been switched off, or this server has no daily IIS logs." (D-5 A; the exact time of a switch-off is not shown, because the series does not carry it). In What to record, unticking IIS request logs shows "Earlier recordings are kept; no new IIS log numbers are recorded." (REQ-022). The demo recording has such a stretch (BL-1002 P-02). | G2, D-5, CLU-42 |

### The screen

| ID | Requirement | Trace |
|---|---|---|
| REQ-013 | Open charts lists a group titled "IIS request logs" at the place of the other IIS groups, with plain line names and a short plain explanation in brackets, for example "Requests (counted in each reading of about N seconds)", "Server errors (HTTP 5xx)", "Slowest 1 in 100 requests (the time taken was at most this long)". Log field names such as `time-taken` appear only in the help. No raw key such as `status5xx` or `W3SVC1` shows as a name. The group has one help behind "?": "IIS is the Windows web server that runs websites. 5xx means the server answered with an error." (counted against the text budget: it is not first-screen text). | G1 |
| REQ-014 | One card per site, titled with the site name from the configuration (id when none, for example "Site 12"). A card draws: requests; the four status classes; exact 500, 502, 503, 504; requests slower than 1, 5 and 30 s; p50, p95, p99 and max. Which lines are drawn at first and how they are grouped is fixed by the approved prototype. | G1, prototype |
| REQ-015 | Percentile lines say they are "at most" values (upper edge of a duration bucket), and the help says that `time-taken` includes time spent sending to a slow client for large replies (Microsoft Learn, 13 Aug 2025). The card never says "server time". | research note claim 6 |
| REQ-016 | The 5xx numbers carry one line of help: "A 503 sent because the pool was full is logged somewhere else, so this number can be lower than what visitors saw." (the somewhere else is the HTTPERR log, named in the prototype's help only). | research claim 5 |
| REQ-017 | A gap is drawn as a gap and hover says why when a flag explains it (REQ-010). A zero is drawn only where the recorder counted zero. Log scale hides zeros and says how many (existing behaviour). | G2 |
| REQ-018 | The counts are labelled by their window: "counted in each reading of about N seconds", N from the reading's `coverSec`; mixed windows in one range say "N to M seconds" (D-4). | D-4 |
| REQ-019 | A quick question "Is the website slow or failing?" (final label from the prototype) selects the site's requests, 5xx, p95 and over-5-s lines. It picks the site with most requests when the host has several. | G1 |
| REQ-020 | States: see the table below. Each has a test or a prototype state. | G1 to G3 |
| REQ-021 | The lane picker (Investigation timeline) has an "IIS request logs" group with at most four lanes (requests, server errors 5xx, slowest 1 in 20, slow above 5 s), each named like the chart and fed by the case-store import of the group, not by `/series`. The importer note that lists groups not read is updated. | G3, E (importer) |
| REQ-022 | The check picker shows the row decided in D-2 and, for option A, it switches only the `web.iislog` collector, reads back from the recorder settings, and is the same through `blackbox_set_record` and `unravis blackbox record set`. | G3, D-2 |

### Proof

| ID | Requirement | Trace |
|---|---|---|
| REQ-023 | One key list (a JSON test fixture) is asserted in three places: the server's `buildBBSeries` output for a fixture recording, the MCP tool `blackbox_get_series` called with group `iisLog` against the real server handler, and the keys the chart code draws. The CLI is covered because `unravis blackbox series` runs the same tool (`op blackbox.series` maps to `blackbox_get_series`, asserted by a test). The Code mode declaration names the same tool and the selector. | G4 |
| REQ-024 | Live: on BG-SRV-UK-01, one hour of recorded numbers for one site equals the count of lines in that site's IIS log for the same minutes (within one request at each edge and with `behindBytes` zero), and the exact 5xx counts equal a count of the status codes in the file. The read of the file is the owner's own or a read-only remote read; no write. | G5 |
| REQ-025 | Build-fidelity gate (`tools/prototypes/fidelity.mjs`) passes for the approved prototype: every state in the contract has a screenshot pair and a verdict. | PIPELINE.md step 13 |

## States (UI)

| State | What the person sees |
|---|---|
| Empty: IIS not on this server, or the group is off | No card. The group appears in "not read in this range" with the plain reason from the cover counts |
| Loading | The existing charts loading state; cards do not flash with zeros |
| Error | The existing charts error line; no card |
| One site, normal | Card with all lines, window words, help |
| Many sites (up to 32) | Cards list with the busiest first; "show more"; the picker lists sites by name |
| Long site name or id | Ellipsis with the full name in the title attribute and in the line label; no overflow at 390 px |
| No times (`noTimeTaken`, `layoutUnverified`) | Counts and classes drawn; percentile and slow lines absent with the reason sentence under the card |
| Reset, rollover | A marker or note at that time; never a zero |
| Behind | A note with the backlog size in plain units (MB), counts so far shown |
| Unreadable | Card with the sentence and no line |
| Left out (not daily W3C, off, central log) | Site or group row with the sentence from D-1 |
| Cut at the cap | "More lines were recorded than this answer carries" (existing truncated wording) plus how to ask for one site |
| Keyboard | Every card control reachable by Tab, Enter and Space; focus visible; Esc closes only the charts pop-up |
| 390 px wide | Cards stack, no sideways scroll (extends `tools/e2e/specs/bb-charts.spec.ts:177`) |

## Plain-English copy rules

First-time investigator, `docs/prototypes/KNOWN-CONFUSIONS.md`: no jargon on the first screen (no "W3C", "HTTP.sys", "percentile" in a label; "Slowest 1 in 100" with the word percentile only in the bracket and help); one sentence per help; the log field name in brackets after the plain name; text budget and "one in, one out" for every added sentence; no "no data" without a reason; tooltips answer "what is this" and "is this bad" without a threshold (no source gives a normal range). Every sentence passes the antislop check.

## Footprint

Reading side (P-01, P-03, P-04): none, no recorder load. Recorder side only if D-1 is A (P-14): budget at most 64 added bytes per sample and 0 extra allocations on the existing 15 s reading; measure with `TestPerGroupFootprintBudget` (limit row 44,000 B and 290 allocs; 21,958 B and 140 allocs is the measured `iisLog` row, comment at `internal/blackbox/budget_pergroup_test.go:142`) and update `docs/blackbox/IIS-REQUEST-LOG-FOOTPRINT.md`; the `throttled` marker rule is unchanged (`internal/blackbox/throttle.go:60`, `group_collector.go:413`).

## Non-goals

HTTPERR rows; URL-level timing; other log formats; changing what the recorder reads; a new collector; remote writes; any "healthy or not" verdict on the group (no source gives a threshold).
