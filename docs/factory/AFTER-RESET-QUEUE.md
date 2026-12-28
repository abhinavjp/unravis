# Work queue after the weekly reset (Monday 28 December 2026, 17:00 Dubai)

Written 27 December 2026 at the owner's request (`cmsg_01VVUHoHEyyvssnDwyqE3iAcTzDxcAKsQ3bF8dAS8ee2EZ`).
Take the first row that is open and has no owner. Before starting: `git fetch`, check `factory.mjs claim list` and the
open pull requests, then claim the item. `docs/BACKLOG.md` holds the full text of each item; this page holds only the order
and the owner's answers of 27 December (decision round `2026-12-26-unravis-update-restart`).

| # | Work | Owner's answer | Next step | Done when |
|---|---|---|---|---|
| 1 | v0.1.0-rc.111 and PR 1526 (BL-1178, BL-1141, Find the cause), if still open | Finish first | Continue in the threads that own them. Do not start a second copy. | Released; 1526 merged |
| 2 | BL-1620, old findings and server reason (text is on the branch of PR 1526) | Hide old findings. Show the server's reason, with secrets removed. | After 1526 merges, build both parts, with a test that a secret in the reason never reaches the screen or the other doors | Works on a real recording |
| 3 | BL-1520, Redis check on this PC (security) | Option A: check who holds the port without administrator rights | Build it, then an independent security review before merge | A port held by another Windows user gets no password; a normal user can still test their own Redis |
| 4 | BL-1008, service state recorder | Prototype approved | Build the recorder, chart lane and CLI, MCP and Code mode parity in one pass | Real services show on a real recording |
| 5 | BL-842, slower-cadence marker, timeline half | Prototype approved | Build the timeline wording as in the approved prototype | The markers show in the timeline on UK-01 |
| 6 | BL-1004, deadlocks and top statements | Not approved: the deadlock chart is not clear | Redesign the deadlock chart, pass the prototype checks, show it to the owner. No real screen before a yes. | The owner approves the new prototype |

Rows 3, 4 and 5 are independent of each other. Row 6 needs the owner, so prepare it early and build something else while waiting.

Not in this queue: BL-1010 (the owner chose to wait) and the old Redis logs (list them first, delete nothing).

## What runs without Claude

Seen in the logs of the PC on 27 December, about 12:35 Dubai. All are Windows scheduled tasks that need the PC on.

| Work | Runs by itself | Limit |
|---|---|---|
| Checks | Home Stretch and GitHub run them on every pull request | GitHub Actions is still in use |
| Merges | The watchdog merges a reviewed, registered pull request when its checks are green. PR 1553 went through a re-run and merge this way on 27 December (07:39). | Review and registration still need a session. A real test failure needs a developer. |
| Releases | The release slot froze rc.111 at 12:04; the Factory then runs promote, release and verify | It stops when a promotion check fails |
| Housekeeping | Storage guard every 5 minutes, disk sweep and housekeeping every hour | Deletes nothing ambiguous |
| Monitoring | Pulse every minute, watchdog every 10 minutes | Nothing outside the PC notices when the PC is off |
| Writing code | No | The unattended worker is off. Development waits for Claude. |

- Blackbox charts thread (28 Dec): PR from claude/project-thread-9tz08v holds BL-1120, BL-1376/1362, BL-1620(b), BL-1360; it needs the blackbox-status screen check, then merge. Left: BL-1620(a) reason codes (patch in project files handoff/charts-2812/go; blackbox matrix rule R1 refuses its literal group list, so the groups must come from one shared definition), then BL-1620(c) owner answers.
