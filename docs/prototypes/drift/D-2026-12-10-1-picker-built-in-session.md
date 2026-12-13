---
id: D-2026-12-10-1
date: 2026-12-10
screen: blackbox-status
cause: hub-patch-rejected-built-in-session
status: closed
check-added: tools/prototypes/attest.mjs
---

# Level picker screen built in the session after the hub patch was rejected

## What happened
The Recorder level picker (BL-1018 screen) was first sent to the hub as implementation job 106398. Its patch was incomplete and off the approved contract (no save integration, words and states that differ from `docs/prototypes/contracts/blackbox-record-processes.md`), so it was reverted unread-for-merge and not used. The screen was then written in the session (`blackboxLevels.ts`, the Rows, Picker and RecordPick components, tests).

## Ruling
Nothing is merged unreviewed: an independent hub review (job 106406, a different model family from the implementer lane) read the committed diff against the contract. Its four findings were verified, three fixed (wrong saved message when Process list is turned off from a higher level, lost update note and keyboard focus after Update the recorder, an empty bordered box), and the fourth (test gaps) closed with three more browser tests. The packet is recorded in `docs/prototypes/fidelity/blackbox-status.packets.json` with this lapse and the review job.
