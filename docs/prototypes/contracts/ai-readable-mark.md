# Contract: ai-readable-mark

Prototype file: `docs/prototypes/ai-readable-mark/ai-readable-mark-PROTOTYPE.html`
Design chosen by the owner: 8 Dec 2026, "BL1007-D1-SWITCH: B" (cmsg_0154i2a1DFEjyop1DCimMhQMEFkcLHN7vAvMj4TbyZWcYx)
Gate module: `tools/prototypes/gates/ai-readable-mark/` (slug `ai-readable-mark`)

Container: a page over the current screen; each change in a modal dialog.

| Component | Widget type | Notes |
|---|---|---|
| Summary | Count, bar, next action | "?" when the choices are not known |
| Banner | Status or alert with at most one button | One per state |
| Connection | Card with a switch | "Take it away" button for a removed login |
| Filters (7 or more) | Search box and segmented buttons | |
| Change | Dialog: databases (checkboxes, collection radios), questions (checkboxes), Windows | Nothing ticked for a new allowance |
| Results | Dialog step | Nothing changed, Not saved, Not sure it was saved, done |

Key states: `fixtures()` in the gate module.
Primary buttons: Next: questions, Allow (Windows will ask), Turn off (Windows will ask), Done.

## Deviations approved by the owner

Decision round 2026-12-29-unravis-bl1007-release. Owner-Cite: cmsg_01VVUHoHEyyvssnDwyqE3iAcAdaF89P3ZhBBJCieiLcjCd. It covers these five differences only, not a release.

1. DEV-1: an added "Close" link.
2. DEV-2: a card says "N databases", not "N of M databases".
3. DEV-3: the app's own header; the marks are on the Connections saved list.
4. DEV-4: the administrator helper shows its own Yes/No list after the Windows prompt.
5. DEV-5: a change refused because things changed meanwhile says so in "Not saved".
