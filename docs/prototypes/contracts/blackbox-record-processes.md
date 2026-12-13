# Contract: blackbox-record-processes (level picker under Process list)

Prototype file: `web/prototype/blackbox-record-processes-PROTOTYPE.html`
Approved by nachi: 9 Dec 2026 19:46 UTC (cmsg_0154i2a1DFEjyop1DCimMhQM65xyMd4A6JcDC3SjAhZJAA; RC87-LEVELS-DRAWN LEVELS-AS-DRAWN, RC87-LEVELS-DEFAULT DEFAULT-TOP10)
Design and reviews: `docs/prototypes/reviews/blackbox-record-processes-design-gate.md`, `blackbox-record-levels-r1.md`; wizard `.forge/rc87-record-all-ui/decisions/R2.round.json`. Desktop only for the owner; the built screen must still work at 390 wide.

Container: the existing Blackbox Open status pop-up, Recorder area, "What to record" list (the same pop-up, Save and Discard bar and close question the screen already has). The picker is NOT a new screen: it is one group inside the Process list row.

Layout regions (top to bottom inside the Process list row): the row's checkbox and one-line description; "Saved now: <level>." line; legend "How many programs to record, and disk used a day"; six radios, each with its cost on the right; one reason line for the chosen level (hidden for Top levels); a pending message ("Not saved yet..."); a collapsed "Cost and history details" fold with a cost table and the terminal command.

| Component | Widget type | Notes |
|---|---|---|
| Level picker | Fieldset with legend and six radios (Top 5, Top 10 (default), Top 20, Top 50, Top 100, Every program (safety limit 600)) | One cost per radio: 7, 14, 26, 61, 117, 490 MB a day. Every program cost in the warning colour, never colour alone. Radios disabled with no selection while Process list is off, or the recorder is too old. |
| Saved line | Plain text "Saved now: Top 10." | Above the radios. Hidden while Process list is off. |
| Reason line | Plain text | Every program: "Every running program, up to 600. Keeps about 4 days, not 7." Needs Process list: "Nothing is recorded while Process list is off. Turn it on to choose." Old recorder: "This recorder is too old for this. Update the recorder first." plus an Update the recorder button. |
| Pending message | Status line with a left rule | Level chosen: "Not saved yet. Press Save to record the Top 50, about 61 MB a day." Every program: "Not saved yet. This lists every running program each time it records, about 490 MB a day. Press Save to confirm." Back to Top 10: "... go back to the Top 10, about 14 MB a day." |
| Save bar | Existing sticky Save and Discard bar | "Changed: How many programs to record, Top 10 (14 MB a day) to Top 50 (61 MB a day)." |
| Saved result | Existing green result strip | Every program: "Saved. Every program is now recorded, about 490 MB of disk a day. To go back, pick <previous level> and press Save." Other levels: "Saved. Now recording the Top 50, about 61 MB a day." Process list turned off and saved: "Saved. Process list is now off. No programs are recorded." |
| Cost and history details | Existing disclosure (summary "Cost and history details", open: "Less detail") | Table: Level, Rows each time, Disk a day, History kept; then the paragraphs and the command `unravis blackbox record set --area recorder --process-scope top50`. |

Rules: unticking Process list while a level other than Top 10 is chosen resets the choice to Top 10 and says "Process list is off, so your pick went back to Top 10."; ticking it again does not bring the old pick back and says "Programs recorded is back at Top 10. Pick a higher level again if you want it." The recorder needs the capability `record.processScope` for any level other than Top 10 (otherwise the old-recorder state). Top 10 is never written to the settings file.

Key states (prototype state buttons `[data-state]`; screenshots 1440x900, dark and light):

| State | Selector |
|---|---|
| default | `[data-state="default-off"]` |
| top50-draft | `[data-state="draft-on"]` |
| every-program-draft | `[data-state="draft-all"]` |
| every-program-saved | `[data-state="saved-on"]` |
| back-to-top10-draft | `[data-state="draft-off-again"]` |
| needs-process-list | `[data-state="needs-process-list"]` |
| old-recorder | `[data-state="old-recorder"]` |
| details-open | `#more > summary` |

Primary buttons: Save, Discard, Update the recorder (old recorder only).

## Parity
CLI `unravis blackbox record set --area recorder --process-scope <level>`; MCP `blackbox_set_record` (`processScope`); Code mode `blackbox.record.plan`. All built and merged in BL-1018 (backend PR) before this screen.
