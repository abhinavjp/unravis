# Charts: the Windows services lane

Version: v1. Status: approved 2026-12-27 (cmsg_01DwkXosespyiK2P96Piv7XHEtX6h8byKgMfGriH57seVx)
Owner's words (decision page ws3 round 6, ws3-decisions R6 rev1): "BL-1008.prototype: APPROVE: build the Windows services chart (BL-1008) as the prototype draws it, at a50ca50de". Lane look approved 25 Dec 2026 (cmsg_01DwkXosespyiK2P96Piv7XHJ5tRLr5enQohmrZZdF2XET): "APPROVE A: the Windows services chart draws one coloured bar per service with the state written in it".
HTML: ../../../web/prototype/blackbox-charts-services-PROTOTYPE.html
Changes existing screen: yes
Backlog: BL-1008, packet P-11. Contract: `docs/prototypes/contracts/blackbox-charts-services.md`. Baseline: `BASELINE.md`.

What was approved is the HTML at commit a50ca50de (sha256 `127fd3d2dc30b32aae8c4019b0373f0951e865d52e070e0f7ccbfc17ae730e3a`). This spec was written after the approval, from that HTML; where the two differ, the HTML wins. Every time, service and stop code in it is example data.

## Wording

Fixed words, copied from the HTML. `<...>` is filled from the data.

| Where | Text |
|---|---|
| Card heading | Windows services |
| Range | Last hour / 6 hours / 24 hours |
| Filter | Only changed services; on: "Showing <n> of <m> services: the ones that changed." or "No service changed in <range>." and "Show all services" |
| Counts | <n> watched / <m> changed / <k> stopped now (read out as "<n> services watched, <m> changed state in this range, <k> stopped now") |
| Status, all fine | All <n> services kept running. No change in <range>. |
| Status, stopped now | <service> is stopped now. Stopped at <time>. Stop code <x>: <short meaning>. |
| Status, stopped and back | <service> was stopped for <duration>. <from> to <to>, running again now. Stop code <x>: <short meaning>. |
| Status, many restarts | <service> restarted <n> times. <from> to <to>, <duration>. Last stop code <x>: <short meaning>. |
| Status, paused | <service> was paused for <n> minutes. <from> to <to>. A pause is not a restart. |
| Status, not installed | <service> is not installed now. Not found on this server since <time> (removed or renamed). Before that it was running. |
| Status, gap | No readings <from> to <to>, every service. State unknown in that gap, not stopped; no stop seen outside it. |
| Status action | Windows events near <time> / Open Blackbox status |
| State words | running, stopped, starting, stopping, pausing, paused, resuming, not installed, no reading, could not be read |
| State meanings (legend) | running: Windows reports it is running. stopped: Windows reports it is stopped. The stop code is what Windows recorded. starting: Windows is starting it. stopping: Windows is stopping it. resuming: It is coming back from a pause. pausing: It is being paused. paused: Someone paused it. It still runs, but takes no work. not installed: It was here earlier in this recording and is gone now. |
| Mark meanings (legend) | change: A small diamond above the bar where the state changed. Select it for the time. restart: A teal turn arrow above the bar: the service restarted. A pause and resume is not a restart. grouped: Changes too close to draw apart. The number says how many; teal when one is a restart. Select it to zoom in. no reading: No reading for this time. The state is not known, so nothing is drawn. could not be read: The recorder tried and was refused. This is not stopped. |
| Stop codes | 0: Windows recorded no error when it stopped. 1: An error. Windows only says "it failed"; the service's own log says why. 3: An error: a file or folder the service needs was not found. 1067: An error: the program ended unexpectedly, as in a crash. Other: Not 0, so it stopped on an error. |
| Notes | Added to the watch list, but not on this server: <names>. / Left out because more than 16 matched: <names>. / No reading <from> to <to> for every service. Drawn as a gap, never as stopped. |
| Help | About this chart. One bar per Windows service. The word in the bar is its state. Read every 15 seconds. A change happened between that reading and the one before. Stop code: the number Windows keeps when a service stops. 0 means Windows recorded no error. More: Restart: counted since the recorder last started. A pause and resume is not one. A very fast restart can be missed. No reading means the state is not known. It is never drawn as stopped. A very short state is drawn 3 px wide so it stays visible. Its details give the real times. To watch another service, run the recorder's own command on the server, with the exact name: `unravis-blackbox config set services.watch add <name>`. Got it |
| Zoom | Zoom to <from> to <to> / Zoomed to <from> to <to> / Back to the wider range |
| All changes | All changes (<n>); columns Time (<zone>), Service, Change, Restart, Stop code; "restarted between two readings" |
| Command line | Use it from the command line. Command line `unravis blackbox series --group services`, AI tools (MCP) `blackbox_get_series`, Code mode `unravis.blackbox_get_series`; Copy / Copied / Not copied: text selected. The same bars as numbers, plus the list of changes and the notes on services not found or left out. |
| None installed | None of the watched services is installed on this server. You can add one. How to add a service. At most 8 added names. |
| Not recorded | Not recorded on this server. The recorder here is older, or this recording is turned off. Open Blackbox status |
| Loading | Reading the recording… |
| Error | The recording could not be read. The recording itself is safe. Try again. (after a retry: Tried <n> times. ... Blackbox status shows whether the recorder is running.) Try again / Open Blackbox status |
| Keyboard | Tab reaches each service and each mark. Left and Right move between marks. Enter shows details. |
| Choose lanes | Blackbox lanes; <n> lanes shown, 10 at most; Choose lanes; Each lane is one row on the timeline. Changes apply right away. Group "Windows services": Windows services (One bar per watched service, with its state written in it.), A Windows service stopped (A mark when any watched service stopped, with its name.); Done |

The HTML holds the rest of the details text (what a mark, a row or a stop code says when it is opened).

## States
- Stopped and back
- All running
- Stopped now
- Paused
- Many restarts
- Gap and unreadable
- Not installed
- 16 services
- Long names
- None installed
- Not recorded
- Loading
- Error
- Changes list
- Command line
- Timeline lanes
- Keyboard
- 390 px

Each is a button of the prototype toolbar. Every state in dark and light, at 1440 and 390. Screenshots: `docs/prototypes/reviews/blackbox-charts-services-precheck/` (the list per state is in the contract); not copied into a `screens/` folder here, so there is one copy.

## Interactions

Range chips and "Only changed services" redraw the card. A service name, a mark, a legend item or a stop code "?" opens the Details box after it; Esc or the close button closes it and focus goes back. A grouped mark offers "Zoom to ..."; "Back to the wider range" undoes it. The zone select in the header changes every time on screen. "How to add a service" shows the server command. "Try again" retries; after a failure "Open Blackbox status" is added. Copy puts the command on the clipboard.

## Decisions

- Lane look A (25 Dec 2026, cmsg_01DwkXosespyiK2P96Piv7XHJ5tRLr5enQohmrZZdF2XET).
- BL-1008 D-1 A (default list), D-2 A (exact names, at most 8 added), D-3 A (every reading, a missing reading is a gap), D-4 A (stop code only while stopped), D-5 A (safe names only): `.forge/bl-1008-service-state-recorder/decisions.md`.
- Author choices for the lane questions ("Waits for prototype" 2 to 8), shown in the prototype's "?" note and approved with it on 27 Dec 2026: rows are stopped now first, then changed, then by name (start type is not recorded); a default service that is not installed gets no row; adding a service stays a server command.

## Simulated vs Verified

Real: the state numbers and words (`internal/blackbox/services_model.go`), the plain names and the answer shape of the series route (`internal/server/blackbox_series_services.go`: `services.<name>.state`, `services.<name>.restarts`, `serviceChanges`, `serviceNotes` with `notFound` and `leftOut`, the cover's `unread` names), the 15 s reading and the 16-row cap. Simulated: which services exist, every time, every change, the stop codes, the gap and the added names; the Blackbox list, the Investigation timeline and the Windows events part are stand-ins. No recorder with the services group has run on a Live server yet (P-12 does that).

## Acceptance tests
- Stopped and back: banner "was stopped for", stopped piece and the grouped restart mark in the gutter, nothing over the bar.
- All running: green status "All 9 services kept running.", no marks.
- Stopped now: red status, the stopped row first, stop code 0 with its "?".
- Paused: paused piece with its own look, "A pause is not a restart.", no restart mark.
- Many restarts: one grouped mark with a count at 6 hours, separate marks at Last hour.
- Gap and unreadable: hatched gap, never stopped; "could not be read" chip and the cross-hatched row.
- Not installed: "not installed" piece and the "Added to the watch list" note.
- 16 services: 16 rows with no inner scroll and the "Left out" note.
- Long names: name cut in the middle, full name in the title and the details.
- None installed: the empty status and "How to add a service".
- Not recorded: the idle status and "Open Blackbox status".
- Loading: skeleton and "Reading the recording…" announced.
- Error: "The recording could not be read." and "Try again".
- Changes list: "All changes" open with the five columns.
- Command line: the three doors with Copy.
- Timeline lanes: Blackbox lanes and Choose lanes with the Windows services group; Done returns.
- Keyboard: Tab reaches each name and mark, Left and Right move between marks, Enter opens Details, Esc returns focus.
- 390 px: no sideways scroll; the tools move into the body.

## Acceptance

The build matches the HTML in every state above, both themes, both widths, through the Step 13 fidelity gate, and the Step 10 UI flows reach it from the home screen (packet P-11 Eval).
