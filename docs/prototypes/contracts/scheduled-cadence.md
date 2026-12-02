# Contract: scheduled-cadence (What happened notes + first-run tour)

Prototype file: web/prototype/scheduled-cadence.html (standalone, example data)
Approved by nachi: 2026-11-30 ("Prototype approved", 16:43 UTC)
Spec: docs/blackbox/SCHEDULED-CADENCE-TOUR-SPEC.md, recorder side docs/blackbox/SCHEDULED-CADENCE.md

Container: the existing Blackbox charts pop-up (`BlackboxCharts.svelte`), view "What happened". The tour is a modal layer above it (and above the Blackbox drawer and status pop-up for the 8-step run). A different container is a deviation.
Layout regions (What happened, top to bottom): title with server name; recorder verdict line; recorder-only scope line; recorded-range caption; "What this shows" strip (with the held-back definition when held-back notes exist); Recorder notes (Normal gaps, by design bar with "on purpose" chip; held-back rows each with a "?" help box; gap row with the "Show Windows events near ..." button); Timeline (lanes group collapsed as "Timeline lanes (all empty)" when empty); Windows events; Recording health.

| Component | Widget type | Notes |
|---|---|---|
| Recorder verdict | text line | "The recorder is working normally. Nothing to do about the recorder." plus the recorder-only scope line, only from real recording state |
| Held-back summary | text + chips | count from the same list the view renders; chips "recorder at its limit", "recorder's own memory", "last read still running", "will retry" |
| Held-back row | list row + "?" button | the "?" opens a help box (plain words, from a fixed reason table) |
| Normal gaps bar | disclosure ("Show") | label "Normal gaps, by design", chip "on purpose"; never shows a count beside the held-back count |
| Gap action | button | "Show Windows events near <times>", opens and focuses Windows events, marks the times; full width, 44 px tall at 600 px and under |
| Tour | modal popover with spotlight | up to 25 words, title up to 5 words, "n of N", Back / Next (Done on the last) / Skip tour; Esc closes for later |
| Replay | bordered text button | "Start the tutorial" (8 steps) in header, drawer, status pop-up; "Start the tutorial: this screen" (3 steps) in What happened |

Key states (screenshots in docs/prototypes/drift/ after the build):
1. what-happened-normal: open What happened on a recording with no held-back notes.
2. what-happened-held-back: a recording with held-back notes (real or fixture), a "?" open.
3. gap-action: the gap row with the "Show Windows events near ..." button, after pressing it.
4. tour-local-step-1 / tour-full-step-5 at 1440 and 390.

Primary buttons: Next, Done, Start the tutorial, Start the tutorial: this screen.
Reuse allowed: Hint.svelte (anchored popover, focus, single-open), the charts intro strip Show button, Help drawer controls and tokens.
Not built here (prototype-only): the Prototype controls bar, the five example days, the Tutorial memory switch, stub-control toasts. The tour's "example day" swap (step 3 of the prototype) is replaced by the real server's rows; omit the step or use a plain text step when the server has no held-back note.
Deviations: none so far (the builder lists any in the PR under "Deviations").
