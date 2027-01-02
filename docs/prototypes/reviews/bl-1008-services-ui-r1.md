# BL-1008 P-11 Windows services lane: fresh review, round 1

Prototype: `web/prototype/blackbox-charts-services-PROTOTYPE.html` (approved at a50ca50de). Contract:
`docs/prototypes/contracts/blackbox-charts-services.md`. Pull request #1637, branch `external3/bl-1008-p11`.
Reviewer: a fresh reviewer with no build context, on the pull request at 0470c152b. This file records its findings and what was done
for each one. The fixes were made by the builder; the evidence column is what proves each fix. No verdict and no attestation is written
here: the gate's state verdicts are the owner's (or the hub reviewer's) to write after opening the pairs.

Findings: 9. Status: all fixed or turned into a listed deviation.

## Findings and fixes

| # | Finding | Fix | Evidence |
|---|---|---|---|
| 1 | Marks were grouped on `markWidth()` (the prototype's estimated bar width), not the real bar, so at mid widths two 24 px mark buttons overlapped. | `clusters()` and `marks()` space marks on `spacingPx(ctx)` = `min(markPx, barPx)` (`web/src/lib/blackboxServices.ts`): never wider than the bar really is. | `web/tests/blackboxServices.test.cjs` BL-1008-16: at a 300 px bar with a 900 px estimate the two changes are one grouped mark, and at every bar width from 240 to 900 px any two marks left are at least 24 px apart. Fails on the old code. |
| 2 | `serviceChangesTruncated` was ignored: past 100 changes "All changes (100)", "restarted N times" and the help ("lists every change") undercounted. | The model keeps `truncated`; a note says "Showing the newest N changes. Older changes in this range are not listed: zoom in to a shorter range to see them." (the CLI's own advice); "All changes (newest N)"; the counts made from the list say "at least" (status line, row details, the changed chip). Help sentence in `docs/user/blackbox.md` corrected. New deviation DEV-11 (the prototype has no cut state). | BL-1008-19 (unit) and BL-1008-09 (Playwright, 1440 and 390). |
| 3 | The error state showed two errors and two "Try again" buttons (the pop-up's error line and the lane's card). | In What happened the pop-up's own error line is not shown (`BlackboxCharts.svelte`, as the busy note already was); the reason the pop-up gave for the failed read (`problemText`, which was its error line) is written in the lane's error card. One error, one "Try again". New deviation DEV-10 (the reason line). | Playwright BL-1008-08 (1440 and 390): one alert, one "Try again", the reason shown, and Try again reads the recording. Gate error states: PASS, DEV-10 only. |
| 4 | Fidelity gate: DEV-9's container-type pattern matched every state, so the picture check was skipped for all 1315 states. | The prototype's `section.cp` is named a dialog in the gate's `setupPrototype` (both sides read as a dialog); DEV-9 is a note only. `covers` for both tool rows at 390. Two more gate faults found and fixed on the way: the picture region was the container itself (a region is looked for inside it, so every state said "no region": no picture was ever compared), now the card, the keyboard note and the command line fold; and the prototype's panel scrolls inside the window while the pop-up scrolls its own body, so the same card was cut at different places: both sides are now drawn 1600 px high at the viewport's own width. A sub-pixel offset of the lane in the pop-up is removed, and in the Keyboard fixture both sides press with the keyboard. | Full gate: 1315 states, PASS 1315, FAIL 0; picture compared in 673 states, `picture.changed` 0 blocks in all 673. The 642 not compared are DEV-2 at 390 (630), DEV-10 (8) and DEV-12 (4). The 390 states were also compared with DEV-2 switched off, in a scratch copy of the gate that was deleted afterwards: 636 compared, 502 with 0 changed blocks; the 134 others all trace to the prototype's panel, not the lane (73: its "Close charts" footer covers the bottom of a card taller than the window; 61: one side was scrolled, so the panel's header covers the card's top on that side). |
| 4b | (from the picture check) The lane's details shadow was the app's `--shadow-pop`, darker than the prototype's in the light theme; the summary focus ring was rounded. | New token `--shadow-tip` (both themes); square summary ring. | Light-theme pictures went from 20 FAIL to 0 changed blocks. |
| 4c | (from the picture check) "At most 8 added names." is drawn bolder in the build. | Not a lane fault: the prototype file embeds IBM Plex Sans 400 and 600 only, so its weight 500 is drawn at 400. Listed as DEV-12 (unavoidable now); both sides compute 500. | 4 states (empty, How to add a service). |
| 5 | `tools/prototypes/gate/driver.mjs` gained a `resolveStep` hook with no test, and changing the driver changes every gate's code hash. | Kept in the driver: the driver waits for a control by its exact name on the built side before any gate hook runs (aliases are fixed words, the click hook comes after the wait), so a name that depends on the width (marks that join, a cut name, a zoom's times) cannot be found from the gate module alone. A test is added. | `tools/prototypes/test-fidelity-gate.mjs` "resolveStep: a gate-found control is pressed on both sides, and the name lookup stays the default": fails without the hook. Every gate's next run is a full one (once). |
| 6 | Go sends `restart: false` and no `from` when the state did not change, so the lane read "running → running"; a hole shorter than a gap at the start of the window was drawn blank. | Such a change reads "left running and came back between two readings" (row, table, details: "with no restart counted"); a short hole at the start (and at the end) of the window is drawn with the state next to it. DEV-5 lists the new words. | BL-1008-17 and BL-1008-18 (unit), both fail on the old code. |
| 7 | No backlog items for DEV-1 and DEV-4 (PIPELINE Step 9, item 3.5). | `docs/BACKLOG.md` BL-1008e (case import of the services series and its two timeline lanes) and BL-1008f (the series route says why the services group is quiet). | The deviation notes name them. |
| 8 | Deviations that are cheap to build as drawn. | DEV-6 removed: the prototype's blue and orange are tokens `--state-rising` and `--state-falling` (dark #6cb6ff / #ff9e6b, light #1f5fbf / #b4501f; contrast against the background 9.4 / 9.9 dark, 5.6 / 4.7 light, at least 4.4 on every surface). DEV-2: at 390 "Only changed services" is in the lane's body as drawn; only the range and zoom stay in the pop-up's row. DEV-3 is a note on the contract's allowed reuse. | No state uses DEV-6; DEV-2 covers only the range chips, the zoom words and the tool row's size (630 states, all at 390); DEV-2-KNOCK-ON 28 states (zoomed ranges at 390). |
| 9 | The reviewer's report file was missing. | This file. | |

## How the pairs were looked at

`node tools/prototypes/gate/triage.mjs` on the full run: 1315 states, 1300 distinct pairs, 668 clean, 632 to look at in 632 groups. The
groups are the 390 px states DEV-2 excuses (pictures not compared) and the DEV-10 and DEV-12 states. The builder opened all 12 DEV-10 and
DEV-12 pairs and one pair of each of the 14 fixtures at 390 px; the other 390 px pairs were compared by the scratch picture check above,
not each opened by eye. One capture fault seen while looking: in the 390 px dark root state of "Stopped and back" the built side shows
the charts' tour over the lane (the gate skips the tour only when it shows within 1.5 s); the structure is read under it and passes, and
pictures are not compared at 390 px, so no result depends on it. It is listed for the PC run.

## Left for the owner

- Approve or refuse DEV-1 to DEV-12 (none is approved).
- Open the look-group pairs and write the 1315 state verdicts; then the attestation can be written.
- The error card's reason is the app's own wording for a failed request ("Something went wrong and the Blackbox was left as it
  was. ..."), which mentions a Check again button that this screen does not have. It is shown because finding 3 asked for the
  server's reason in the card; a better sentence for a failed read is the owner's call.
