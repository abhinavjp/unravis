# Contract: blackbox-coverage

Prototype file: `web/prototype/blackbox-coverage-PROTOTYPE.html`
Approved by nachi: 8 Dec 2026 (#814, as the `blackbox-status` entry of `docs/prototypes/registry.json` records it: "the Coverage screen is its own screen"). Owner message: 8 Dec 2026 19:18 UTC, "BL1005-PROTO2: A - approve the Coverage prototype with windows as shown; build it" (cmsg_0154i2a1DFEjyop1DCimMhQM3zku6TN6KfzntgvPcbXBBB, as `docs/BACKLOG.md` BL-AUD-058 quotes it).
Gate module: `tools/prototypes/gates/blackbox-coverage/` (slug `blackbox-coverage`). Backlog: BL-1186.

Container: panel (`section.panel#coverage`, one panel opened over Blackbox status, Blackbox charts or the Blackbox list; Close goes back to the one that opened it).
Layout regions: head (title and host, Refresh, "?"), body (headline, SQL command, Window, table, gap list, retention), foot (Close).

| Component | Widget type | Notes |
|---|---|---|
| Title and host | `h1` and a line "the computer called <name>" | |
| Refresh | Button | Reads the recording again, then says what it found. |
| Help | "?" button, opens a text block | `aria-expanded`; Esc closes it. |
| Headline | Status banner (`aria-live`), icon, one sentence, hint, sometimes one button | One per state; `good`, `warn`, `bad`, `idle`. Try again for a failed or cut-short read. |
| SQL command | Box with the read-only command, "Copy command" | Only when the SQL login is the problem. |
| Window | Strip: where the windows come from, two lines (Investigation window, Comparison period) | |
| Window buttons | Change, Add a comparison period, Remove, Last 24 hours, Use the case's windows again, Open the investigation (link) | |
| Window picker | Form in a dialog: date, hour and minute fields, calendar, quick ranges, Cancel, Apply | 7 days at most; the red sentence says why Apply is off. |
| Table | Real `table` "Recording by data type": Data, Right now, Investigation window, Comparison period | One row per kind of data; the comparison column only when there is a comparison period. |
| Chip | Icon and word | Recording, Quiet, Saved, Times unreliable, Behind, Stopped, Not recorded, Not readable, Cannot tell; Recorded, Partly recorded. |
| Gaps | Button "Partly recorded (N gaps) ›", opens a list | One list for every button, scrolls, "Close list". |
| SQL row note | Sentence and "Show details" | Opens a detail row. |
| Retention | Sentence | Kept N days, how far back, what limited it. |
| Try again | Button | Read limit: off for 10 seconds, counts down. |
| Add a Blackbox | Button | Only when no Blackbox is saved. |
| For the team | `details` | The prototype's own notes, not part of the product. |

Not part of the screen: the "Example data" select and the theme button of the prototype toolbar. They choose the state.

Key states: the options of `#coverage-case` ("Example data"), dark and light, 1440 and 390: All fresh, Stopped, SQL behind, SQL unreadable, Saved copy, Copy stopped, Clock wrong, SQL unknown, Never recorded, Read error, Loading, No Blackboxes, Long name, Cut short, Read limit, Gaps, Earlier gaps, Sign-in failed, Too many rights, SQL denied, SQL absent, SQL off, Case both windows, Comparison missing, Window gap, Window too long, No case, Changed from case. `fixtures()` in the gate module lists the ones it takes the built screen to.

Opened from (built): the Coverage button of Blackbox status (`BlackboxStatusOverview`), of Blackbox charts (`BlackboxCharts`) and the Blackbox list (`BlackboxPanel`). Data: `POST /api/blackbox/{id}/coverage` (`internal/server/coverage_screen.go`), the answer of `blackbox_get_coverage`.
Primary buttons: Refresh, Try again, Apply, Close.
Reuse allowed: the app's `WindowPicker` for the window picker, if it matches the prototype's form.
Deviations: three, listed in `tools/prototypes/gates/blackbox-coverage/deviations.mjs` (pop-up and shared date button accepted by the owner in decision round 2027-01-01-unravis-coverage-screen-differences; Redis and MongoDB rows under the 26 Dec standing authority). Each further one needs approval.
