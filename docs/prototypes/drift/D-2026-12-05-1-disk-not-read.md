---
id: D-2026-12-05-1
date: 2026-12-05
screen: blackbox-status
cause: stub-had-value-live-did-not
status: closed
check-added: tools/prototypes/gate/consistency.mjs
---

# Strike D-2026-12-05-1: Disk space says "Not read" beside a free-space figure

**Found by:** the owner, 5 Dec 20:50 UTC, on the installed build (two screenshots, `http://127.0.0.1:54135/`). "Why disk space still shows not read?"

## What was wrong
The Disk space card and its detail showed "Not read" and "Free: Not read", while the line under the table on the same screen said "The drive has 312.6 GB free", and the recordings-use row was read (135 MB of 2 GB). One screen contradicted itself.

## Cause (honest)
1. The card and the detail take the free-space percentage only from the recorder's own status (`facts.freePercent`). The recorder sets that field only after its first housekeeping round following a start (`internal/blackbox/recorder.go`, `FreeKnown`). The owner's recorder had restarted at 20:46 UTC, so for a while its status carried no free-space reading.
2. The sentence "The drive has N GB free" and the folder step take their number from a different source, the app's own drive list (`/api/blackbox/this-pc/drives`). So the app knew the free space and still printed "Not read" on the card.
3. The gate missed it because every fixture state stubbed the status with a free-space value (63 percent, or 8 percent in the many-problems data). No state had a status without one, and no check compared a card with the rest of its screen. A screen was judged against the prototype's picture, never against itself.

## Fix
When this PC's recorder status has no free-space reading, the app fills it from its own drive list for the recordings drive (`web/src/lib/blackboxDriveFacts.ts`, used by `BlackboxPanel.svelte`). The recorder's own reading always wins when it exists.

## Gate that missed it
`tools/prototypes/fidelity-gate.mjs` before the consistency rules: structure, pixels and the personal read of pairs only.

## Check added
- `tools/prototypes/gate/consistency.mjs`: runs over the visible text of every built state and fails on a contradiction. R1: a row says "Not read" while another line of the screen states the same measure with a number. R2: a card titled Disk space says "Not read" beside a number. R3: the same measure is shown with different numbers (percent or GB).
- `tools/e2e/specs/blackbox-status-consistency.spec.ts` (FID-5): a status without a free-space reading beside a drive list that has one; opens every card; no contradiction and no "Not read" on the disk card. It fails on the build before the fix ("Disk space Not read Nothing was read yet.").

## Closing
Closed 6 Dec 2026: the gate (run 35, build 7785bc36) ran the consistency rules over every state of the final build with zero failures (7270 of 7270 states pass, 0 consistency failures), and the installed build was compared with the real status of this PC (every card matches the real values).

## Also found on the real status of this PC (5 Dec, 21:10 UTC)
Every card was compared with the real recorder status and the real drive list. Disk space, Gaps (32 gaps, longest 1.7 min), Files (169 files, 7 days), Recordings use (135 MB of 2 GB) and the recorder line all match the real values. One more mismatch: the recorder (rc.79) says it "has not reported on Redis yet" (state `unknown`), the Redis and MongoDB cards say "Not read, Nothing was read yet", but their detail screens said "Not found on this PC". Fixed: the detail now says "The recorder has not reported on Redis yet. Nothing is broken. Set it up only if you use it." unless the recorder really found the service absent (`web/src/lib/blackboxDetail.ts`, `detailSay`; test FID-5 in `web/tests/blackbox.drivefacts.test.cjs`).
