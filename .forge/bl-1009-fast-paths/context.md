# BL-1009 Fast paths: context

Groomed 8 Dec 2026 on branch `claude/rc-agent-grooming` (develop at e17e9178). Read-only on product code.

## Goal

**Problem.** Long reads are slow, and a slow read has no answer except waiting. The PDF (R9, lines 245-251) says a comparison takes about 5 minutes and the agent has a time budget per incident. Blackbox reads today open every hourly file of the window and decode every sample (`internal/blackbox/reader.go:912-970`), then bucket in memory (`internal/server/blackbox_series.go:482-640`). This PC measured 7.7 s wall and 5.1 s CPU for a 7-day summary of 4 groups (`docs/ops/OPS-READER-FOOTPRINT.md`, "ops blackbox and ops coverage"). BG-SRV-UK-01 holds about 45 MB a day (`docs/blackbox/RETENTION-LIVE.md:62`, from its 2 Dec status, not measured), so 7 days is about 315 MB, above the reader's 256 MiB cap (`internal/ops/caps.go:14`). A 7-day summary there is probably cut short today (not checked yet: packet P-02 measures it on UK-01).

**Outcome.**
1. The recorder keeps a per-minute summary of every numeric figure beside each hourly file, built at low priority, never slowing the server (load limits, not time limits).
2. `ops blackbox --summary`, `blackbox_get_series`, `ops_blackbox` and the charts can ask for `resolution` and read the summary instead of the raw samples, and always say which one they used.
3. A read that is predicted to be too big gives a "still running" answer with a handle to read later, instead of a wait.
4. The audit side reads sources named in batches of 8.
5. The charts use the summary when zoomed out and say "per-minute summary"; the exact data is one zoom away.

**Done when.** (Steps that are yours are written "You will need to".)
- A 7-day summary of 4 groups on this PC and on UK-01 completes, not cut short, in less than half the raw time, and gives the same count, lowest, highest and average as the raw read on a window that starts and ends on a whole minute (a Go test and a live check).
- The first look of PDF R9 (audit, server and SQL for one host, 2 hours) is timed on UK-01 and the result is written down (W2). You will need to: type "update the recorder on UK-01" in chat before the live checks (the update changes a Live server), and approve the disk number (D-1b) when you see it. The 60-second goal is measured, not enforced.
- A series read that would open more files or bytes than the cap returns a status object and a handle (to a caller that asks for one, REQ-036), not an error and not a wait.
- Each new input and field is in the CLI, MCP and Code mode, the Salt module passes `resolution`, and the contract has one new section.

**Not in scope.** New collector or agent (deferred items stay deferred). Audit per-minute summaries "per API and source" and concurrent audit comparisons (decision D-4). Time limits of any kind (see "R9 against the owner rules"). A change to what the recorder samples. Roll-ups of per-process lists (D-6). Pulling roll-ups over the HTTP source of a remote recorder (later, `later: BL-1010`).

## What R9 asks, line by line

PDF `docs/research/rc-agent-grooming/source/Unravis-Developer-Requirements.txt`, lines 245-251.

| R9 text | BL-1009 says | Result |
|---|---|---|
| "Pre-aggregated per-minute summaries per API and source for quick reads" (249) | Per-minute roll-ups of host metrics and the new groups | Host half only. "Per API and source" is audit data (Mongo). The audit endpoints slot at 15 minutes or more (`internal/audit/rollup.go:56-58`, `rollupMinSlot`). Not built here: D-4. |
| "explicit timeouts" (249) | "load limits, not timeouts" | Settled by owner rule 2026-11-29, `docs/blackbox/LOAD-NOT-DURATION.md`: never fail a read only because it is slow. The "still running" handle plays the part a timeout would. Predicted size, not elapsed time, triggers it. Not reopened. |
| a "still running" response (249-250) | "still running" answer with a handle, using BL-388 handles | Built here. BL-388 is not built (`docs/BACKLOG.md:468-469`): the MCP side has one 10-minute result slot (`internal/mcp/bridge.go:23`, `tools.go:95`). D-3. |
| "concurrent read-only calls" (250) | not in BL-1009 | Today: 8 file reads at once (`internal/blackbox/reader.go:104-108`), 2 `ops` reader slots (`OPS-READER-FOOTPRINT.md`), one audit comparison at a time. Not changed. D-4. |
| "limits stated in the tool descriptions" (250) | not in BL-1009 | Cheap, in: every packet that adds an input writes the limit in the tool text (REQ-021). |
| "Done when: A first look (audit + server + SQL for one host and a 2-hour window) completes in under 60 seconds" (251) | not in BL-1009 | A measurement in W2 (P-19), not an enforced limit. A 2-hour window is 3 hourly files (about 1 to 6 MB); the host part of that look is not the slow part. The 5 minutes the PDF names (line 247) is the audit comparison (`internal/mcp/schema.go:108` "can take five minutes"). So R9's goal may depend more on the audit side than on roll-ups. P-01 and P-02 time each part before anything is sized. |

**R1h.** BL-1009's title says "R9 and R1h". The letter R1h is not in the PDF: the PDF's R1 (lines 124-151) is a list of bullets without letters. `grep -n "R1h" docs/BACKLOG.md docs/research/*.md` finds only BL-1009, the triage and the BL-1001 text. By the order of the bullets (a SQL, b-c deadlocks and plans, d IIS log, e IIS queue, f Windows events, g service state, h server metrics per minute, i per-process history, j application errors, matching BL-1002 R1d, BL-1003 R1e, BL-1008 R1g, BL-804 R1f) R1h is "Server metrics per minute: CPU, RAM, disk free per volume, per app pool memory and requests" (PDF line 145). UNVERIFIED: the mapping is by position, not by a letter in the PDF.

## The PDF also asks for a `resolution` input

The `server_metrics` row of the PDF tool table has an input "resolution (1-60 min)" (line 168; the PDF-to-text step scrambles the table, so this pairing is by the order of the tool names; UNVERIFIED against the PDF). BL-1009 says `--resolution minute|raw`. A per-minute roll-up can be merged into 1 to 60 minute steps by adding counts and sums and taking lowest and highest, so both fit (D-2).

## Evidence in the repo

| What | Where |
|---|---|
| Series route reads all samples of the window, then buckets | `internal/server/blackbox_series.go:427-441`, `:482-640` |
| Chart request shape: `points`, `width`, `shape` "m4" | `internal/server/blackbox_series.go:41-53`, `web/src/lib/blackboxSeries.ts:33` |
| Bucket floor is the recorder cadence, never narrower | `internal/server/blackbox_series.go:487-491` |
| Counter rates are made between two samples of the same run | `internal/server/blackbox_series.go:552-565` |
| Key naming: the tree walk | `internal/server/blackbox_series.go:285-338` (`walk`; helpers `bbSeriesSkip`, `bbNameFields`, `bbTCPStateNames`, `bbJoin` live in `internal/server`) |
| IIS log lines have their own buckets and caps | `internal/server/blackbox_series_iislog.go` |
| Reader bounds: 192 files, 128 MiB, 100,000 samples, 8 concurrent reads | `internal/blackbox/reader.go:75-76,85-108,912-970` |
| Hourly files, manifest, append-only, flush per sample | `internal/blackbox/store.go:39-60`, `Remove` `:717-746` (deletes only a name that passes `ValidFileName`, `manifest.go:201`) |
| Retention and size cap rules, 24 h keep floor | `internal/blackbox/housekeeping.go:1-60`, `docs/blackbox/RETENTION-LIVE.md` |
| Sizes: this PC 20.5 MB a day, 169 hourly files = 144 MB; UK-01 about 45 MB a day (not measured) | `docs/blackbox/RETENTION-LIVE.md:57-66` |
| Measured: 7-day summary 4 groups, 7.7 s wall, 5.1 s CPU, complete; five 24 h row reads at once hit the 5,000-row cap | `docs/ops/OPS-READER-FOOTPRINT.md` |
| `ops blackbox --summary`: window up to 7 days, caps 5,000 rows, 4 groups, 256 MiB read, 2 MiB out, 60 s wall (a "load guard") | `internal/ops/window.go:16-17`, `internal/ops/caps.go:12-18,63-72`, `internal/clicore/cmdtree/ops_blackbox.go:464-468` |
| Summary code reads every sample and keeps count, min, max, mean per figure | `internal/clioffline/blackbox_window.go:288-307` |
| MCP `ops_blackbox` runs the child, `summary` flag, 90 s, one at a time | `internal/mcp/ops.go:260-288,669-683`, `docs/mcp/CHANGELOG.md` Contract 9 text |
| MCP `blackbox_get_series`: window at most 24 h, 1-120 points | `internal/mcp/blackbox.go:595-617,782-783` |
| Salt module: `blackbox` reader with `summary_window_hours` 168; wall limit 120 to 300 s; reads the child's JSON | `tools/salt/_modules/unravis.py:39-45,1086-1089`, `_LIMITS` `:80-84` |
| The repo's remote tool read gate lists only core Salt functions, no `unravis.*` | `tools/remote/RemoteSalt.Lib.ps1:228-241` (`grep -n "unravis\." tools/remote/RemoteSalt.Lib.ps1` finds none in the gate) |
| Result handles: one slot, ten minutes | `internal/mcp/bridge.go:23`, `internal/mcp/tools.go:95`, CLI `--result-id` `internal/clicore/cmdtree/audit.go:256,293` |
| Audit sources per call: 1 to 8 | `internal/audit/models.go:13`, `internal/mcp/schema.go:77` |
| Recorder runs at below-normal priority; one read in flight per source, `throttled` markers with a closed set of reasons | `internal/blackbox/host.go:111-113`, `internal/blackbox/throttle.go:10-17`, `docs/blackbox/LOAD-NOT-DURATION.md` |
| Footprint doc pattern | `docs/blackbox/IIS-QUEUE-COUNTERS-FOOTPRINT.md` ("Budget" table), `LOAD-NOT-DURATION.md` ("Per-group footprint budgets") |
| Generated files that move with any tool text change | `internal/capdata/capabilities.json`, `internal/capdata/llms.txt`, `docs/llms.txt` (`internal/capabilities/drift_test.go`) |
| Chart sentence about the bucket already exists | `web/src/components/BlackboxCharts.svelte:616` (`T.bucket(bucketWords(answer.bucketSeconds), ...)`) |

Prior art from the web is in `research/F-rollups-and-ranked-answers-primary.md`: store sum and count and derive the average (Azure, Prometheus), keep raw as the zoom-in level (Thanos), never read roll-up and raw for the same minute (Mimir), a status object with a closed status set (Azure guidelines, RFC 9110), not MCP Tasks as the only handle.

## Two facts that shape the design

1. **A minute roll-up is not automatically small.** At the 15-second cadence a minute holds 4 readings. A roll-up row of count, sum, lowest, highest, first and last is 6 numbers to replace 4. On this PC one hourly file is about 0.86 MB (20.5 MB a day / 24); how many numeric figures a sample holds, and so how big a roll-up is, is not known. UNVERIFIED. Packet P-01 counts the figures and P-04 sets the encoding and the size limit from the count. The gain is decode cost (flat numbers instead of the whole sample tree) and the cut of rows for coarser steps, not bytes. Target, a proposal to confirm with the numbers: roll-up bytes per hour at most one quarter of the raw hour.
2. **Two code paths read the files.** The series route runs in the dashboard (`internal/server`); `ops blackbox` runs as a child through `internal/clioffline`. The roll-up writer, reader and the minute fold live in `internal/blackbox` (both already import it). Neither door keeps a copy.

## What is unavailable

- UK-01 numbers (sizes, timings): not measured. P-02 asks the owner (or the RC Agent) for read-only calls. The repo's remote tool cannot call `unravis.blackbox` (read gate above), so the timing call is made from the Salt master by the owner or the RC Agent, as documented in `docs/ops/SALT-AGENT-REQUIREMENT.md:67`. Whether the module is deployed on UK-01 and the ACL allows it: UNVERIFIED (`docs/ops/OPS-READER-LIVE-CHECK.md:34` says the module update, `allow_live` and the ACL need nachi's message).
- Number of numeric figures per sample: UNVERIFIED until P-01.
- BL-388 store: not built.
- Real audit timing for the 60-second first look: P-01 (this PC, if a source is connected) and P-19.

## Impact coverage

| Area | Effect |
|---|---|
| Actors | RC Agent (7-day summaries, long series), investigator on the charts, owner (disk use, an rc update on Live hosts). |
| States | Roll-up missing for an hour (older history, recorder not updated, build failed): that hour is read raw, and the answer says which hours were read how (REQ-012). Roll-up present but the recorder was restarted mid-hour: the roll-up of a closed hour only; the open hour is read raw. A minute with no readings is absent. |
| Permissions | Read-only for all readers. The recorder writes only beside its own files in its own folder; `ops` readers never write (`internal/ops/guard`). The Salt module and MCP keep their allow-lists; the new input is a typed enum. |
| Integrations | Salt module `unravis.blackbox` gets `resolution`. CLI, MCP, Code mode as listed in `plan.md`. Central pull (BL-1010) copies hourly files: roll-up files beside them need the same rule (`later: BL-1010`). |
| Footprint | Recorder: one fold per closed hour plus a catch-up of old hours, at below-normal priority, one in flight. Budget numbers are set in P-04 after P-01 and P-02. Disk: counted against `keep.maxGB`. |
| Regressions | Default behaviour changes only in `auto` (D-2); existing tests of the raw path stay. Series values from a roll-up equal the raw values on whole-minute windows (REQ-009). Retention: a roll-up is removed with its hour (REQ-016). |
| Time limits that already exist | `ops` wall cap 60 s (a load guard, `caps.go:62-66`), MCP ops child 90 s (Contract 9 text), Salt wall 120-300 s, web read 150 s (`web/src/lib/requestTimeout.ts`, listed WRONG in `LOAD-NOT-DURATION.md` and tracked by BL-814). This item removes the reason to hit them; it does not touch them. |

## Open human decisions

`decisions.md`: D-1 where roll-ups are built, D-1b the disk they may use (answered later, after the measurement), D-2 what `resolution` accepts and the default, D-3 how "still running" works, D-4 the audit-side parts of R9, D-5 the shape of the 8-source batch reader, D-6 per-process lists. UI choices wait for the prototype of BL-1011.
