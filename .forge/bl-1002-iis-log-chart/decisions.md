# BL-1002 decisions for the owner

Only calls that change what the owner sees or can do, what is stored, or are costly to reverse. The owner sees these in one wizard round (BL-1011) together with the prototype.

## D-1. How does the chart know why a site has no line?

The backlog item asks for a plain reason when there is no line, including "log format not read". Five of the six reasons (reset, rollover, no time-taken column, layout not proved, behind, unreadable) are flags the recorder already writes per site. The sixth is not: a site whose log is hourly, weekly, size-based, NCSA or IIS-format is left out silently, and when every site is like that the whole group goes quiet with no reason in the recording (`internal/blackbox/iislog.go:159-190`, `:236-241`). Nothing in the data says which.

| Option | What it means |
|---|---|
| A. Recorder writes a small left-out count with the reason (log format, logging off, central log) | Recorder change, a few bytes per sample, needs a new recorder build on each server before the reason shows there. Exact reason on screen, and the same words in the CLI, MCP and Code mode. |
| B. No recorder change. The card says one fixed sentence when a site has no line at all: "Not read. Usually logging is off, or the log is not a daily W3C file." | Nothing to deploy, but it cannot say which, and cannot tell a left-out site from a site that has no traffic. |

Recommendation: **A**, in one small packet (P-04), with B's sentence as the fallback shown for recorders that predate it. The owner's text is explicit that the reason must be plain, and a guess in the app that is sometimes wrong is worse than a one-field recorder change.
Blocks: P-04 (recorder) and the final wording of the empty-site card. Everything else proceeds without it.

## D-2. Does "IIS request logs" get its own tick in What to record?

Today the check picker has one always-on row "Web server (IIS)" and no way to switch the log reading off from the screen (only by editing `collectors` in `blackbox.json`). The group reads log files from the server's disk (numbers only) and is on by default whenever IIS is there.

| Option | What it means |
|---|---|
| A. Its own row "IIS request logs (numbers only)", default on, with the cost word and the folder right it needs | The owner can turn the reading off from the screen, and CLI `blackbox record set` and MCP `blackbox_set_record` can too. Touches the catalog, the recorder map and the web checks model. |
| B. Only add one figure line to the always-on "Web server (IIS)" row | Smaller. No switch; the entry is informational. |

Recommendation: **A**. It is the only group that opens log files, and a person who reads "numbers only" will want to see that it can be switched off. Default on keeps today's behaviour.
Blocks: P-10 (check picker).

## D-3. Real numbers for the prototype and the proof

No real iisLog number exists today (nothing was ever run on real IIS). The owner tests only with live data, so the prototype should show UK-01's numbers, with site names reduced to the site id. That needs the recorder on BG-SRV-UK-01 to be a build that has the group and IIS to write daily W3C logs. If it is not, one recorder update on UK-01 is needed, and a remote write may only be done on the owner's own typed message.

| Option | What it means |
|---|---|
| A. Read what UK-01 already records now; if the group is missing there, the owner says "update UK-01 recorder" in his own words, then the packet captures one hour | Real numbers, one remote write by the owner's go |
| B. Show the prototype with numbers made by the repo's own test generator, clearly labelled, and prove live later | No remote write now. Against the owner's rule; the prototype would not be approved on real data |

Recommendation: **A**. Step 1 is a read-only look (P-05); the owner is asked only if the read shows the group is missing.
Blocks: P-05, then the prototype P-06.

## D-4. Counts per reading or per minute

The recorder counts requests per sample window (15 s normally, longer when the recorder slows its optional groups). A line of "requests" is therefore "requests in each reading", not per minute.

| Option | What it means |
|---|---|
| A. Keep the recorded count and label it "in each reading (about N s)", N from the reading itself | The chart equals the CLI, MCP and recording numbers exactly |
| B. Show per minute on the chart (count divided by the window) | Easier to compare with the IIS log by hand, but the chart then differs from the three doors unless they change too |

Recommendation: **A**. Parity matters more, and the window length is already in the answer (`iisLog.coverSec`).
Blocks: the labels in P-07 and the prototype's axis words.

## Waits for the prototype (not asked now)

- Card layout: one card per site stacked, or a site chooser with one card; where status classes, exact 5xx and slow buckets sit; how many sites show before "show more".
- How the flag reasons look (a note under the card, markers on the axis, or both).
- Whether the quick question "Is the website slow or failing?" exists and which lines it picks.
- Colours of status classes (not red for 4xx alone; the existing palette rules apply).
