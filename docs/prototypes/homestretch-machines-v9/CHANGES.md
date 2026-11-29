# Homestretch v11 prototype: Machines page redone (pause, slots, rules, alignment)

Based on v10 (everything else in v8 stays). Real data captured 2026-11-28 from the live app. The dark box at the bottom left switches the pretend state: release running, running with both slots busy, a slot free, pausing, paused with the build on hold, paused by you, offline. Buttons change that state in memory only. (Folder name is still `homestretch-machines-v9`; the file is `homestretch-machines-v11-prototype.html`.)

## Why

nachi reviewed v10 (2026-11-29): "local" floated away from its icon, the project dropdown ran name, repo and description together, "Waiting for this machine" looked pointless, slot changing looked bad, there was no pause for a whole machine, the drawer said Paused when the machine was only running with both slots busy, and Rules and Drain should be popups, not a drawer.

## Changes

| Where | Before (v10) | Now (v11) |
|---|---|---|
| Machine card head | `space-between` pushed "local" far from its icon | Icon, name, chips and buttons in one wrapping row, buttons on the right. Name is plain text on the Machines page (a link to the page you are on did nothing). |
| Project dropdown | Name, repo and description in inline spans, running together | Name, repo and description each on their own line with spacing. |
| "Waiting for this machine" | A section with its own list | One line: count plus a link to the Queue, which already shows which jobs and why. Shown only when something waits. |
| Pause the machine | None (only a queue pause) | "Pause…" opens a dialog with three choices: hold the build after its current step (new jobs stop, the running build stops after the step it is on, you decide later), let running jobs finish, or stop after all running jobs. "Resume" brings the machine back and continues a held build. |
| States | "Paused" shown for a release pause with both slots full | One state from the cause: Running, Ready, Pausing, Paused (build on hold), Paused by you, Offline. A release pause with full slots reads "Running". |
| Slots | Inline box in the card, big empty gaps | "Slots…" opens a dialog: number box with minus and plus, "Recommended 3 · Use 3", a live line on what happens, and "Why 3" with the inputs. Lowering never cancels running jobs. |
| Rules and Drain | Drawer | Two dialogs: Rules (who may build what, table) and Pause or stop. Esc, Cancel and clicking outside close them, Tab stays inside, focus returns to the button. |
| Overview summary | Release pause plus full slots read "paused" | Reads "running". |
| Held build | n/a | Held jobs show "On hold" or "Finishing step" in the Queue, the machine card and chips; the top bar reads "N running · M on hold · K waiting". |
| Starting the agent | Page stayed Offline with a live button | Disabled "Starting…" for 90 s, and says jobs wait in the queue. |
| Wait text | Long repeated explanations | One short sentence per cause; no waiting line when a slot is free. |
| "Why 3" | Cores, widest check, memory notes | Three plain lines in everyday words. |
| Machine card | Single column, empty space on the right | Two columns at 1000 px and wider. |
| Release pause | Said nothing about the release | Says the release carries on and is not held. |

## Why the sweeps missed it

The precheck never opened the Machines page, never opened dropdowns or dialogs, and had no checks for text collision, icon distance, empty gaps or alignment. Now `precheck.mjs --route "#/machines"` does all of this at 390 and 1440. Run against the v10 file it FAILs 12 (the project dropdown collision twice, "local" icon-far three times, first screen 160 words, several dead clicks and gaps); against v11 it FAILs 1 (first screen 160 words, an approved v8 trait). See PIPELINE.md step 3 and UX-CHECKLIST "Layout and states" and "Section review".

## UX review of each section (relevant here, must it show, right form)

- Status chips and one line saying what to do: relevant, always shown, a chip plus one sentence.
- Slots row (squares plus "2 of 3 slots busy" plus Recommended): relevant, always shown, squares scan faster than numbers.
- Jobs on this machine: relevant, collapses when empty.
- Waiting jobs: duplicate of the Queue, so one line with a link, only when non-zero.
- Machine stats (cores, RAM, disk): reference, folded.
- Who may build what (per project and machine): the page-level matrix stays for a quick overview; editing the rules goes through the Rules dialog, so there is one editing place.
- Pause, Slots, Rules: dialogs, because each is a choice with consequences that should be read and confirmed, and none needs the page behind it.

## Needs a build (not in the prototype data)

- `pausedBy` (`file` or `release`) and `buildHold` (`none`, `pausing`, `held`) on machines. A HOLD flag the runner checks between steps.
- Decide at build time: a running release carries on and is not held (the prototype says so).
- `machines.pause` (with `holdRunning`), `machines.resume`, `machines.slots`, `machines.start`.
- `agents/<name>.slots` override file (raising applies at once, lowering only stops new starts) and `agents/<name>.start` (the flags the agent last ran with).
- `specs` and `advice` on machines. Remote machines need cores and RAM in the heartbeat; until then "not reported yet", no number.
- CLI `machines slots|start|pause|resume`.
- Same CSS fixes in `cmd/unravis-releases/ui/components.css` and `app.js` (the two alignment bugs exist in the live UI).

## The recommendation (real data only)

slots = clamp(floor(logical cores / most jobs one check runs at once), 1, cores). nachi's PC: 32 cores, ci.yml runs 10 jobs at once, so 3. About one core per running job is the assumption. RAM per run is not measured, shown as a fact only.

## Checks

- `precheck.mjs --route "#/machines" --route "#/queue"`: 113 clicks, 0 inert, 0 console errors, layout PASS, FAIL 1 (first screen 160 words, same on v10, approved in v8), WARN 1 (axe-core not installed).
- Keyboard and flow script: Esc closes each dialog, Tab and Shift+Tab stay inside, focus returns to the opener, scrim click closes, Save is disabled while unchanged and for 99, saving 3 updates the card, pause with hold goes Pausing then Paused (build on hold), Resume goes Running, offline then "Start the agent" goes to Running. All pass.
- Screenshots in `screenshots/`.

## Review

Round 1 (Codex goldfish): `../reviews/homestretch-machines-v11-r1.md`, triage `../reviews/homestretch-machines-v11-triage-r1.md`.
