# Open charts: From / To range
Status: v1 draft-awaiting-approval
HTML: prototype.html
Changes existing screen: yes

The prototype draws only what changes plus three counters. Everything else on the screen (quick questions, Busiest programs, Earlier / Later / Zoom, values table, markers, Coverage, Close) stays as today and is not redrawn.

## Wording
| Where | Text |
|---|---|
| New button | Custom |
| Form | From / To / Show this range |
| Warning title | Part of this range has no recording. |
| Warning body | Oldest saved reading: <time>. Older recordings are deleted after <days> days. |
| Warning actions | Start at oldest reading / Keep recordings longer from now on |
| Keep recordings longer | Opens "Days to keep" on the Blackbox status screen, with a way back |
| Partial figures | ", loaded part only" / ", saved part only" |
| Partial load | Older part not loaded yet. / Load the rest / Stop loading |
| Order error | From must be earlier than To. The chart still shows the previous range. |

## States
- Last 7 days
- Custom form open
- Before recording
- Older than saved
- Loading
- Stopped early
- What happened
- From after To

## Open questions for the owner
- P-001: draw a long read as each day arrives (A), or wait and then draw (B).
- P-002: warning under the toolbar with a coverage strip (A), or inside the date boxes with shading only (B).

## Acceptance
- Any From/To length is accepted; more than the saved history warns and still shows what exists.
- The same From/To works in the UI, CLI, MCP and Code Mode, with the same partial and missing flags.
- The 7-day preset shows all 7 days (today the oldest are dropped).
- Code Mode gets the same schema and type definitions, checked by tests only. No build can run a Code Mode script yet (`cmd/audit-explorer/codemode.go:20`, spawner is nil; BL-366, BL-367, BL-574), so Code Mode is not verified live and must not be reported as such.

## Simulated vs Verified
Verified: readings, times and counts come from this computer's recorder (10-minute averages). Simulated: long-read progress, stop, and the 15-day case, because only 7 days are saved. Nothing calls the app.

## Acceptance tests
- Last 7 days: lines for all saved days, no warning.
- Custom form open: From and To filled with the shown range; previous preset stays applied.
- Before recording: warning, no lines, hatched range.
- Older than saved: warning, saved part drawn, older part hatched.
- Loading: progress text and Stop; saved part not yet loaded is marked as not loaded.
- Stopped early: "Load the rest" fills the gap; figures labelled as loaded part.
- What happened: figures for the chosen range only, labelled if partial.
- From after To: error text, previous chart unchanged.
