# BL-1009 Fast paths: spec

Traced to `context.md` (Goal, PDF R9 lines 245-251, R2 line 168) and `decisions.md` (D-1 to D-6). Updated 2026-12-26 to the owner's answers of 2026-12-23 in `decisions.md`, which win over the recommendations this spec first assumed: D-1 A (the recorder builds, on by default), D-2 C (raw stays the default), D-3 none (no "still running" answer), D-4 A (nothing for audit reads), D-5 a new option (plan the groups, do not run; its own packet, not built here), D-6 a new option (a busiest-processes list per hourly summary). D-1b (disk) is still open. Requirements the answers withdrew keep their number and are marked withdrawn, so older references still resolve. Numbers marked SET-BY-P-04 are not guessed here: packet P-04 sets them from the measurements of P-01 and P-02 and records them in `docs/blackbox/FASTPATHS-FOOTPRINT.md`. Any packet that holds one of those numbers depends on P-04.

## Terms (plain)

- **Minute roll-up:** for each UTC minute and each numeric figure of a Blackbox recording: how many readings, their sum, lowest, highest, first and last. The average is sum divided by count.
- **Raw:** the hourly sample files, as today.
- **Auto:** the reader chooses roll-up or raw by rules in REQ-010.
- **Handle (the "ticket"):** withdrawn by D-3 (no "still running" answer is built). It was: the id of a read that is still running. MCP and Code mode call it `resultId`, the CLI `--result-id`. Asking again with it returns the finished answer (REQ-015).
- **Names for people and for builders:** people read "per-minute summary", "every reading" and "still reading". "Roll-up", "resolution" and "handle" are builder and agent words and never appear on a screen.

## Requirements: the roll-up

**REQ-001 What a roll-up holds.** For each minute and figure: `count`, `sum`, `min`, `max`, `first`, `last` (first and last by time), plus the minute start in UTC. The average is derived (sum / count), never stored and never averaged again across minutes except as sum divided by count (Azure and Prometheus pages, `research/F-rollups-and-ranked-answers-primary.md` section 2). Check: `go test ./internal/blackbox -run TestBL1009Fold -count=1` (P-03) on a fixture with known values.

**REQ-002 Same figures as the series.** The set of figure keys, their names and units equal the `lines` of `buildBBSeries` for the same samples (same tree walk, same skipped fields, same name rules, same rate rule). Check: a test folds the fixture and builds a series; the two key sets are equal.

**REQ-003 Percentile figures.** Keys that are percentiles (`.p50`, `.p95`, `.p99`, and the IIS log time percentiles) keep `min`, `max`, `last` and `count`; they have no `sum`, so no average is offered for them ("do not take the average of an average", Prometheus). A reader asked for the average of such a figure gets `max` and says so. Check: `TestBL1009FoldPercentiles`.

**REQ-004 Counters become rates first.** A cumulative counter becomes a rate between two readings of the same run before it is rolled up; a reset (counter lower than before) and a run change give no rate (`internal/server/blackbox_series.go:552-565`). Check: fixture with a reset and a restart; the roll-up has no value for the reset minute.

**REQ-005 Gaps are absent.** A minute with no readings has no row. A figure not read in a minute (a group skipped, a counter missing) has no entry for that minute. Nothing is written as zero. `count` stays so a thin minute (1 reading of 4) can be seen. Check: fixture with a missing group; golden has no zero.

**REQ-006 Size limit.** A roll-up file holds at most `MaxRollupKeys` figures (SET-BY-P-04; the series answer today caps at 400, `bbSeriesMaxKeys`). When a recording has more, the file says `overflow: true` and lists how many figures were left out, and readers report the answer as truncated (never silently). Check: `TestBL1009Overflow`.

**REQ-007 Built by the recorder, at low priority, on by default (D-1 A).** The summaries are on unless `blackbox.json` says `"summaries": {"minute": false}`; a missing or empty setting is on. No live server gets them without a recorder update, which is the owner's step. When an hour file is closed (the hour roll), the recorder builds the roll-up of that hour in the background. Rules: one build in flight; sampling never waits for it; no time limit anywhere; work is bounded by file size (`MaxRollupInputBytes`, SET-BY-P-04) and decoded samples; the recorder's below-normal priority stays (`internal/blackbox/host.go:111-113`). If a build is still running when the next hour closes, or the recorder is over its own CPU, heap or private-bytes budget, the build is skipped and tried again by backfill (REQ-008), and a build is also skipped, without a marker, when adding its file would put the recordings folder over the size limit (REQ-031); a skip for load writes a `throttled` marker using existing reasons only (`still-running` or `own-cpu`, group name `rollup`, `internal/blackbox/throttle.go:10-17`; the closed set of reasons does not grow). Check: `TestBL1009BuildNeverBlocksAppend` (an Append during a slow fake build returns within the normal test bound without waiting for the build, measured by a channel, not a clock), `TestBL1009ThrottledMarker` (marker detail `still-running:rollup` passes `parseThrottleDetail`).

**REQ-008 Catch-up.** Closed hours without a roll-up (history from before the update, a skipped build, a build that failed) are filled in at low priority, newest first, at most `BackfillPerPass` hours per housekeeping pass (SET-BY-P-04), one in flight, never the file being written. Check: `TestBL1009Backfill` (24 hours without roll-ups, 3 passes, order newest first, count per pass equals the limit).

### The roll-up file

**REQ-009 Equal to raw.** On a window that starts and ends on a whole UTC minute, the count, lowest, highest and average of a figure read from roll-ups equal those read from raw (average within 1e-9 relative), and a series built from roll-ups equals the raw series when the bucket is a whole number of minutes and the window is minute-aligned (averages, lowest, highest, first, last). Check: `TestBL1009RollupEqualsRaw` on a fixture of 3 hours at 15 s cadence with gaps, a restart and a counter reset.

**REQ-010 Resolution input (D-2 C).** One optional input `resolution`: `raw`, `auto`, or a whole number of minutes 1 to 60 (`minute` is accepted as 1). **`raw` is the default** (absent means raw: every reading, the answer as before). `auto` means: a series read uses the per-minute summaries when the window is longer than 2 hours, and every reading when it is 2 hours or shorter or when the call asks for something a summary does not hold (rows, the SQL service's groups); it never refuses and the answer says which was used. `raw` never reads a summary. One parser, `blackbox.ParseResolution` (`internal/blackbox/resolution.go`), is used by every door; its refusal sentence is fixed by REQ-035. A number N reads the summaries and merges them into N-minute steps (counts and sums added, lowest and highest taken, first and last kept by time); when the asked points do not fit the window the step is wider and the answer names it. The tool text advises `auto` on long windows. Check: `TestBL1009ResolutionParse` (accepted and refused values, the 2-hour rule), `TestBL1009SeriesAutoAndMinutes` (route), `TestBL1009SeriesMCPResolution` (MCP), `TestBL1009CLIResolutionAutoAndMinutes` (CLI).

**REQ-011 Whole minutes.** A read from roll-ups widens the window to whole minutes (start down, end up) and says so in the answer's `start` and `end`. Check: a window 10:00:20 to 10:59:40 answers 10:00:00 to 11:00:00.

**REQ-012 Say what was used.** An answer that used the summaries carries `resolution` (`minute`; `raw` when `auto` chose every reading), `resolutionMinutes` (the step used), and `summary`: `source` (summary, raw, mixed or none), `summaryHours`, `rawHours` (each with the reason its summary was not used), `limited`, `notIncluded`, `busiestProcesses` (REQ-037) and one plain sentence. In plain words for people: "Each point is the average of one minute; the lowest and highest are kept. Zoom in for every reading." Check: `TestBL1009GoldenAnswer`.

**REQ-013 No mixing in one hour.** An hour is read from its roll-up or from raw, never both for the same minute (Mimir page). The open hour (being written) is read raw. Check: `TestBL1009MixedHours` (hours 1 and 3 with roll-ups, hour 2 without: counts add up with no double count).

**REQ-014 Predicted size, never time.** Withdrawn with REQ-015 (D-3): no call is held back before it starts. The read is bounded as it runs (file cap, byte budget, at most 26 hours folded from raw) and says how far it got.

**REQ-015 No "still running" answer (D-3, changed by the owner).** Nothing returns HTTP 202, a handle or a status object. A read that cannot cover the whole window answers with what fits, newest first, and says how far it got: `coveredFrom` (the answer is complete from there), `summary.limited`, and `next` on the MCP tool (the window to ask for the rest). Never a time limit as the trigger. Check: `TestBL1009SeriesMinuteResolution` (the limited case), `TestBL1009SeriesMCPResolution` (the tool text says so).

**REQ-016 Lifecycle.** A roll-up file is removed when its hour file is removed (`Store.Remove` and the housekeeping age, size and free-space rules). Its bytes count in the recordings size, so `keep.maxGB` covers raw plus roll-ups (D-1); what the size rule removes first is REQ-031. It is not a recording file: it never appears in the manifest `Files` list and `ValidFileName` is false for it, so coverage, first/last sample and gap code do not see it. It never removes the file being written. Check: `TestBL1009RemoveTakesRollup`, `TestBL1009HousekeepCountsRollup`, `TestBL1009RollupNotARecording`.

**REQ-017 Footprint budget.** SET-BY-P-04, from the proposal in `plan.md`: CPU of one hour's build, peak extra heap, extra disk per hour as a share of the raw hour, backfill hours per pass. The packet records the measurement commands and the numbers in `docs/blackbox/FASTPATHS-FOOTPRINT.md` (pattern: `IIS-QUEUE-COUNTERS-FOOTPRINT.md` "Budget" table), and a deterministic test enforces allocation bytes and counts (pattern: `internal/blackbox/budget_pergroup_test.go`, no wall time). Check: `TestBL1009RollupFootprint`.

**REQ-018 Torn or unreadable roll-up.** A roll-up that fails its own check (short, wrong version, checksum) is ignored for that hour, the hour is read raw, and the answer lists it under `rollup.unreadable`. It is never an error and never a partial number. Check: `TestBL1009TornRollup`.

**REQ-019 Same words as lines; process names only in the busiest list.** Figure names in the summaries are the same text the lines carry today and go through the same clean-up in each door (`cleanText`). Besides figure names and numbers a summary holds only the image names of its busiest-processes list (REQ-037, D-6): no paths, no query text, no process id, no log or start names. Check: `TestBL1009NoTextReachesASummary`.

### Doors

**REQ-020 One implementation.** Fold, merge, write, read and predict live in `internal/blackbox` (files `rollup*.go`). `internal/server` and `internal/clioffline` call them. After P-11 the old tree walk and its helper tables are gone from `internal/server`: `grep -rn 'bbSeriesSkip\|bbNameFields\|bbTCPStateNames' internal/server --include=*.go | grep -v _test | wc -l` prints 0 (it prints a positive number today) and `grep -c 'func (b \*bbBuckets) walk' internal/server/blackbox_series.go` prints 0. Check: those greps in P-11 (a `func.*fold` grep is not used: it matches `strings.EqualFold`).

**REQ-030 Longer window with summaries.** `blackbox_get_series` and `unravis blackbox series` accept a window of up to 7 days (the route already allows it, `bbMaxSpan`, `internal/server/blackbox.go:179`) when `resolution` is `auto` or a number; with `raw` the window stays at 24 hours (`internal/mcp/blackbox.go:782`). `ops blackbox` keeps 24 hours for rows and 7 days for `--summary` (`internal/ops/window.go:16-17`). Check: `TestBL1009SeriesMCPResolution` (window rule).

**REQ-021 Limits in the tool text.** Each tool and command that takes `resolution` says: the accepted values, the default, that the window widens to whole minutes, what a summary hides (short spikes inside a minute are kept as lowest and highest), and the longest window. Check: `TestEveryToolIsSelfDocumenting` and `TestEveryCommandIsSelfDocumenting` pass; `grep -c "resolution" internal/mcp/blackbox.go internal/mcp/ops.go internal/clicore/cmdtree/blackbox_reads.go internal/clicore/cmdtree/ops_blackbox.go` is at least 2 in each.

**REQ-022 Parity.** `resolution` exists in: CLI `unravis blackbox series --resolution raw|auto|1-60`, MCP `blackbox_get_series`, Code mode the same tool. Not built yet: `unravis ops blackbox --resolution` (with `--summary`), MCP `ops_blackbox` and Salt `unravis.blackbox(resolution=...)`. There is no handle (D-3), so no `--result-id` or `cancel` for it. Check: the generated-file drift tests in `internal/capabilities`, `internal/clicore/cmdtree`, `internal/codemode/bindings` and `internal/mcp`.

**REQ-023 Contract (SHARED-RULES R2).** `resolution` is a new optional argument and the new answer fields are additive, so BL-1009 alone needs no contract bump now that no call returns a status object (D-3; `docs/mcp/CHANGELOG.md:5`). Check: `TestBL893ChangelogMatchesContract`, `TestManifestEqualsCommittedGolden`.

### Audit batch reader (D-5)

**REQ-024 Audit source groups (D-5, changed by the owner): plan, do not run.** With more than 8 audit sources the tool plans the groups of at most 8 and refuses before any query, returning the groups for the agent to run one call at a time. Built 2026-12-26 in one place, `internal/mcp/sourceplan.go` (`planSources` over `audit.PlanBatches`), for the seven tools that take `sourceIds`: `audit_compare`, `audit_get_activity`, `audit_get_patterns`, `audit_get_daily`, `audit_get_hourgrid`, `audit_get_endpoint_daily`, `audit_get_stall_minutes` (not with `aroundRecordId`, which needs one source). The refusal is `invalid_arguments` with `error.plan`: `groups` (source ids in the order given, at most 8 each, each ready as the next call's `sourceIds`) and `issues` (position from 0, name, `unknown-name` or `ambiguous-name`). Only the list of connected sources is read. The CLI gives the same object with `-o json` and prints the flags of each group as text, exit 2; Code mode passes it on in `error.plan`. Each group is its own answer: rates and ratios are not added across groups. A label is accepted in a planned call; a call that runs takes ids only, as before. A bridge scoped to a host plans from its grant only: a source outside it reads like a name that does not exist. `sourceIds` now says `maxItems` 40, so a client that checks the schema can ask for a plan. No contract bump: such a call failed before with the same code, and `plan` is an added optional field. Check: `TestBL1009PlanInsteadOfARead`, `TestBL1009PlanNamesAndIssues`, `TestBL1009PlanStaysInTheGrant`, `TestBL1009PlanBounds` (`internal/mcp`), `TestBL1009ComparePlanIsTheSameOnEveryDoor` (`internal/clicore/cmdtree`), `TestBL1009ScriptGetsTheSourcePlan` (`internal/codemode`).

**REQ-025 No new load.** Unchanged in intent (D-4 A: nothing new for audit reads, one audit comparison at a time); with D-5 as answered Unravis runs no batch at all.

### Owner-protection rules (from the clumsy-user review)

**REQ-031 Summaries never cost raw days (D-1b, answered yes on 26 Dec).** When the recordings folder is over `keep.maxGB`, or the free-space rule applies, the housekeeping pass removes summary files first, oldest hour first, and removes a recording only when no summary is left to give. There is no 24-hour exemption for summaries (the first draft kept the newest 24 hours of them; that could cost a recording, so it is gone: the keep floor protects recordings only). So the hours of raw kept under any limit are the same with and without summaries; `docs/blackbox/BL-1009-footprint.md` states "raw days kept before and after". A build (hour close or catch-up) is skipped when the folder has no room for it plus one more hour of recording, or when the drive is within 1 percent point of its free-space limit, so nothing is built just to be removed (no churn); the skip writes no marker and is counted as `held` in the recorder's own log line. One stated exception: a summary a reader holds open cannot be removed in that pass. Check: `TestBL1009RollupsGoBeforeRaw` (two folders, five size limits, two free-space shortfalls: the same recordings kept), `TestBL1009BackfillSkipsWhenOverSize`, `grep -c "Raw days" docs/blackbox/BL-1009-footprint.md` at least 1.

**REQ-032** Withdrawn by D-3 (it described the handle of the "still running" answer, which is not built).

**REQ-033** Withdrawn by D-3 (it described the handle of the "still running" answer, which is not built).

**REQ-034 Source list limits.** Built 2026-12-26 with REQ-024: names are trimmed and compared ignoring case; more than 40 is refused whole with "Give between 1 and 40 sources at a time; split the list."; none keeps the sentence it had; 8 or fewer behaves as before.

**REQ-035 Refusals say what is accepted.** A refused `resolution` says "resolution: raw, auto, or 1 to 60 minutes" (`blackbox.ResolutionRefusal`), the same sentence in every door. Check: `TestBL1009ResolutionParse` (`0`, `61`, `5m`, `1.5` and more each refused with it), the door tests of REQ-010.

**REQ-036** Withdrawn by D-3 (it described the handle of the "still running" answer, which is not built).

**REQ-037 Busiest processes per hour (D-6, changed by the owner).** No per-minute process lines. Each hourly summary keeps one small list: the at most 8 programs with the highest CPU reading of the hour and the at most 5 with the most memory (working set) that are not already in it, so at most 13. All processes of one image name count as one program: in each reading their CPU and memory are added, and the peak is the highest such total. Per program: image name, peak CPU percent, peak working set and private bytes, and in how many readings it was listed. Privacy as the raw process rows: the image base name only (a name with a path separator, a control character or over 128 bytes is left out, not cleaned), never a path, command line, user or process id. A read merges the hours it touches into one list (top 8 and top 5 again) and adds the hour of each CPU peak; it speaks for whole hours. Doors: `summary.busiestProcesses` on the series route, `blackbox_get_series` (MCP and Code mode) and a "Busiest processes" table on the CLI. The list from stored summaries equals the one folded from raw. Check: `TestBL1009BusiestProcesses`, `TestBL1009NoTextReachesASummary`, `TestBL1009SeriesMCPResolution`, `TestBL1009CLISeriesResolution`.

## UI requirements (wait for the prototype of BL-1011; packet P-18)

**REQ-026** The charts ask for `resolution` `auto` on long windows (D-2 C: raw stays the default for every other caller) and say "per-minute summary" next to the chart title, with "Zoom in for every reading". The words come from the prototype; the rules here are: one plain sentence, the same sentence that REQ-012 gives the agent, no jargon (`docs/prototypes/KNOWN-CONFUSIONS.md`).
**REQ-027** A control "Show every reading" (button, keyboard reachable) switches to raw for the shown window when raw fits the caps; when it does not, the control says why and offers a smaller window.
**REQ-028** States: empty (no roll-up and no raw), loading (the ordinary loading state; there is no "still reading" state, D-3), part answered ("complete from ..." from `coveredFrom`), error (failed with the plain reason), long (7 days), many (400 lines), keyboard (control reachable, focus visible).
**REQ-029** The chart marks hours read raw inside a summary window ("these hours have no summary yet") from `rollup`. Gaps stay gaps.

## Non-goals

- New collectors; roll-ups of audit data; time limits; concurrency changes; per-minute lines of processes (the hourly busiest list of REQ-037 stands in); roll-ups over the recorder's HTTP source; changing the recorder's sampling.
- A UI before the prototype is approved.
- The "still running" answer and its handle (D-3).

## Plain-English copy rules

First-time investigator reading. Say "per-minute summary" and "every reading". Do not say roll-up, downsample, bucket, aggregation, handle, or resolution on a screen. Agent-facing text may use `resolution` and `handle` as field names, with one plain sentence next to each.
