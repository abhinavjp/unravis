# Contract: open-charts-time-range
Prototype file: docs/prototypes/open-charts-time-range/prototype.html
Approved by nachi: date 2026-12-22 (approved by user, variant A)
Container: the existing Open charts dialog (BlackboxCharts). No new screen.
Layout regions: range toolbar; Custom form row under it; warning and coverage strip; counter list and charts as before.

| Component | Widget type | Notes |
| --- | --- | --- |
| Custom | button at the end of the preset group | opens the form; previous range stays applied |
| From / To | StampField pairs + "Show this range" | app zone named; errors on the form |
| Warning | text + two actions | "Start at oldest reading", "Keep recordings longer from now on" |
| Coverage strip | bar, role="img" | recorded, no recording, not loaded yet |
| Partial load | text + Stop loading / Load the rest | verdicts and "nothing happened" withheld |

Key states (screens/ in docs/prototypes/open-charts-time-range/screens): after-last-7-days, after-custom-form-open, after-before-recording, after-older-than-saved, after-loading, after-stopped-early, after-what-happened, after-from-after-to.
Primary buttons: Show this range.
Reuse allowed: StampField, existing buttons and inline error.
Deviations: From and To are the app's StampField (separate date and time boxes), because the app bans browser date-time boxes.
