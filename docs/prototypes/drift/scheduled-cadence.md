# Drift: scheduled-cadence (What happened notes + tour)

Prototype: web/prototype/scheduled-cadence.html. Built: BlackboxCharts.svelte, Tour.svelte. Checked 2026-11-30.

## How it was checked
- `node tools/prototypes/fidelity.mjs` ran against the running app. It cannot reach this screen: the prototype is a standalone shell and the real screen needs four clicks from the page load, which the tool does not do. Its initial and drawer states reported the expected shell differences only (not a result for this screen).
- A bespoke capture took What happened at 1440 and 390 on both sides (prototype days: Normal, A real gap, Busy server; built: a mock API with 2 held-back notes and one 14-minute gap). One fresh Sonnet compared the sets.
- The tour was driven in a real browser (vite + mock API) at 1440 and 390: 8-step and 3-step paths, Esc, Skip, Done, arrows, Tab, replay, first-entry auto-start.

## Differences and rulings
| Difference | Ruling |
|---|---|
| "Show Windows events near ..." button absent in the mock capture | Not drift: it only shows for a restart or crash gap that has Windows events within a minute. The mock's gap is a plain gap with no events. Covered by source and unit tests only, not seen in a browser. |
| Verdict says the recorder is fine while notes show held-back readings | By design (owner-approved copy): the verdict is about the recorder only, with the scope line under it. The count of held-back readings is stated separately. |
| Verdict, scope line and range caption sit in the scroll body, under the existing "How to read these charts" strip and the Last / View bars | Deviation, accepted: the real container is reused. Title stays "Charts: <server>". |
| A "N readings were held back" summary with chips above the Normal gaps bar | Deviation, accepted (the contract allows the summary). |
| Normal gaps chevron on its own line; "What this shows" is a boxed strip | Minor, existing component styles. |
| Row icons are plain dots; row copy "No samples for 14 min" (the held-back row says "Held back: X" since BL-AUD-081, as the prototype does, so it is no longer a difference) | Minor, real data wording. |
| Timeline lanes expanded, and Recording health expanded | Not drift: the prototype collapses lanes only when all are empty; this recording has data. |
| Tour step 1 (header Blackbox button) is dropped at 390 | Deviation: at narrow width the button is inside the More menu. The counter shows 7 steps. |
| No "Start the tutorial" button in the header | Deviation: the header is crowded. The button is in the Blackbox panel, the status cards and What happened. |
| The status pop-up has no recorder verdict / scope line / "held back in the recording" line | Deviation: those texts exist in the copy file but are not shown on a status screen yet. The verdict lives on What happened. |
| Tour step 3 (example day swap) | Not built: the real server's rows are used. |
| Prototype controls bar, five example days, tutorial-memory switch, stub toasts | Prototype-only, not built. |

## Not verified on live data
Everything above was seen on a mock API, not on UK-01.
