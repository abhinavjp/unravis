# Homestretch v5, round 2 triage

| # | Finding | Decision | Reason |
|---|---|---|---|
| 1 | Banner vs "rc.69 verified" vs failed release run | Fixed (partly) | Release detail now reads "Code checks on this commit (separate from the release smoke test)". Both facts are real; merging them is a data-model decision, tracked as backlog. |
| 2 | "Failing for" blank while Running | Deferred | Needs the failing-since time from the live feed; backlog. |
| 3 | 9 / 5 / 26 disagreement numbers | Deferred | Live-data filter, CI thread. |
| 4 | "The cause named above" and "Failed first" fight; build card "Every gate passed" | Fixed / Rejected | Tag reworded to "Named in the banner". Step name is the real workflow name. |
| 5 | Dependabot row has no action | Deferred | Refusal text is CI-owned (BL-771). |
| 6 | "Checkout log" link changes view | Deferred | Log viewer unchanged in v5. |
| 7 | Logs "not captured" | Rejected | Prototype data limit; the real app reads every log. |
| 8 | Machines accepting vs a drain in Activity | Rejected | Prototype shim never changes state; real data differs. |
| 9 | "Nothing was changed" toast, Check again | Rejected | Prototype shim behaviour. |
| 10 | "Not part of the prototype data" | Rejected | Prototype data limit. |
| 11 | Promote popover needs PowerShell | Deferred | Button is a separate feature (BL tracked). |
| 12 | Long popovers | Deferred | Copy pass in backlog. |
| 13 | Local failed / GitHub passed explanation buried | Deferred | Would break the 120-word first-screen budget. |
| 14-24 | Three durations, jargon, filter chips, bare ? on mobile, etc. | Deferred | Labelling pass, backlog; none block the three tasks. |

Two rounds done. Remaining items are real-data or log-viewer work outside this request.
