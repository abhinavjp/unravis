## Goal
Problem: Open charts offers only fixed presets up to 7 days.
Outcome: the presets stay, plus a custom filter with From date/time and To date/time of any length. Over 7 days shows a warning that a record may not exist, never a block (a recorder keeping 30 days lets the user pick 15). Same behaviour in UI, CLI, MCP and Code Mode.
Done when: on live recordings, a custom From/To longer than 7 days draws (or says plainly which part it could not read or never had) in the UI, and CLI, MCP and Code Mode accept the same range and report the same gaps.
Not in scope: a separate "Look back" screen (H9, parked by owner 22 Dec); new collectors or agents.

Owner's words (22 Dec): "I can give the from time, from date, to date, however much I want to. It will obviously give me a warning ... but still, that is okay. ... that obviously should not be just in UI, but in CLI, MCP, and code mode as well."

## Prototype assessment
Required: new From/To control, warning wording, long-read wait and partial states, coverage/gap-reason strip.

## Why 7 days today (origin/master 585884fd0)
A chosen safety cap, not a data limit.
| Limit | Value | Where |
|---|---|---|
| Server window | 7 days | internal/server/blackbox.go `bbMaxSpan`, `bbWindow.valid()` (shared with other routes: give series its own rule) |
| UI window | 7 days | web/src/lib/blackboxSeries.ts `MAX_SPAN_MS`; `alignedRequest` also caps points by it (would silently move From) |
| Hourly files per read | 192 (8 days) | internal/blackbox/reader.go `MaxReadFiles` |
| Bytes per read | 128 MiB | reader.go `maxReadTotalBytes` |
| Samples per read | 100,000 | reader.go `maxReadTotalSamples` |
| CLI / MCP / Code Mode series | **24 hours**, 120 points | blackbox.series.json, cmdtree/blackbox_reads.go, internal/mcp/blackbox.go |

## Measured on this PC (D:\UnravisBlackbox, 22 Dec, read-only)
- 15 s interval, keepDays 7, maxGB 2. About 1.42 MB/hour, 34 MB/day, 203 MB for 7.5 days.
- `TestRealWeekSeriesFootprint` (packed path), 7-day window: **limited=true**, 23,086 samples (about 4 of 7 days), 5.5 s, 156 MB heap.
- So today's "Last 7 days" already loses its oldest ~3 days here: the byte budget runs out first. Existing defect, fixed by this item.
- Extrapolation (not measured): 7 full days ~10 s, 30 days ~40 s. The read needs streaming/chunking with progress, not bigger buffers.

## Design constraints
- Reader drops the OLDEST files when a budget is spent (`Capped`, `Limited`, `OmittedFiles`): the chart must show "not read", never "no recording".
- Feed time-ordered chunks into one `buildBBSeriesStream` so rates and gaps stay right at joins.
- Coverage strip: reuse `blackbox.history` view=coverage (366 days, reason words, already CLI+MCP; 6 calls/min). It leaves LATER hours unread on budget, series drops OLDEST: spec needs one rule.
- Retention warning comes from that server's real keepDays and oldest held reading, not a fixed 7.
- Facts, suspects and ops commands stay at 24 hours.
- Overlap: branch claude/bl1067-happened (unmerged) changes CLI/MCP/Code Mode blackbox files and goldens; rebase onto it once merged.

## Open decisions (held by the prototype)
- What the user sees during a long read, and how a partly read range looks.
- Warning wording and where coverage/gap reasons sit.
