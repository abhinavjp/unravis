# Contract: blackbox-status

Prototype file: `web/prototype/blackbox-status-PROTOTYPE.html`  
Approved by nachi: 4 Dec 2026 13:04 UTC  
Design and reviews: `docs/research/blackbox-sql-check-picker-design.md`, `docs/prototypes/reviews/blackbox-status-triage-r5.md` and `blackbox-status-triage-r6.md`

Container: centred modal with a scrim, opened by **Blackbox → Open status** from the drawer. The modal has a header, scrolling body and action footer. Close returns to the drawer. Back returns to the previous screen. Check and save keep the user in the status flow.

Layout regions: server and scope in the header, status headline above the card grid, area details and forms in the body, and Back, Close and the next action in the footer.

| Component | Widget type | Notes |
|---|---|---|
| Overview | Status headline and eight card buttons | Recorder, SQL Server, Redis, MongoDB, Disk space, Gaps, Files, Time zone. Problem cards show their state. |
| Area details | Status chip, facts and action buttons | Failed database cards offer a targeted fix and Change the whole connection. Another server offers an admin note and setup guidance. |
| What to record | Disclosure, starting-point radios, grouped checkboxes | SQL counters use a mixed-state parent checkbox and an expandable checklist. Other areas list their checks. |
| Picker feedback | Current-choice chip, draft summary and Save/Discard buttons | Show what changed. Confirm before leaving a draft. |
| Whole connection | Saved-connection select, address/sign-in inputs and password reveal | SQL offers Windows or SQL sign-in. BUILT (BL-1089; approved by nachi 13 Dec 2026 18:39 UTC, cmsg_0154i2a1DFEjyop1DCimMhQMWBXs3Ew6LPLY858AwZmp2J, SQL-OTHER A; earlier ask 11 Dec 09:25 UTC, cmsg_0154i2a1DFEjyop1DCimMhQM3LjZAtYKbXUURzTNitiPRC): on This PC the form starts on the recorder's own Windows account with the read-only grant script shown, and "use my own login" is the opt-in; on any other server the form starts on a SQL login and a Windows account is offered. Each connection can be saved for next time (the password is stored sealed, never shown again). Skipping the certificate check ("Trust server certificate (this PC only)") is offered and accepted only for SQL Server on this PC (BL-AUD-066). Redis takes any server name; a Redis that is not on this PC (or this server) shows a warning, see the 17 Dec 2026 amendment below (cmsg_01VVUHoHEyyvssnDwyqE3iAc7ayETLHTU6fxk9m3UN4z9H). Test and save outcomes appear in the modal. |
| After Save and check | Result banner, recording choice, Change and Done | Show the current or recommended selection immediately. |
| Guided repair | Step-by-step help, read-only script, Copy and recheck | Shown for a relevant failure. Keep the person in the repair flow if the recheck fails. |

Key states (one prototype selector per state. Fidelity screenshots at 1440×900 and 390×844 are in the fidelity output):

| State | Selector |
|---|---|
| local-ok | `[data-act="open-status"]` |
| local-failed | `[data-act="open-status"]` |
| local-many | `[data-act="open-status"]` |
| other-server | `[data-act="open-status"]` |
| sql-picker | `[data-cap="sql"] > summary` |
| redis-picker | `[data-cap="redis"] > summary` |
| mongo-picker | `[data-cap="mongo"] > summary` |
| recorder-picker | `[data-cap="recorder"] > summary` |
| sql-whole | `[data-key="whole"][data-id="sql"]` |
| redis-whole | `[data-key="whole"][data-id="redis"]` |
| mongo-whole | `[data-key="whole"][data-id="mongo"]` |
| sql-guided-script | `[data-key="sub:sql-grant"]` |
| sql-saved | `[data-key="save"]` |

Primary buttons: Open status, Check connection, Change the whole connection, Save and check, Save anyway, Copy the fix, Done, Back, Close.

Recorder rows off until switched on (26 Dec 2026, under the owner's standing authority for small reversible UI additions, cmsg_01VVUHoHEyyvssnDwyqE3iAcFv6zjSs96dWFW5QLkGHn2L): after the file paths row come IIS requests by page pattern (needs IIS request logs), outgoing port use, and four automatic snapshot triggers. None is in Recommended or Light. Saving one of them on a recorder that does not know it is refused with a plain sentence.

Data: status, settings and available fixes come from the recorder. The prototype's switches set up the equivalent browser fixtures for comparison.

Amendments approved by nachi 13 Dec 2026 (the prototype now matches the built app):

- Encryption rows: on a phone the Encryption option rows are at least 44 px tall, so the two single-line rows ("On, with my company's certificate file (CA file)" and the skip-the-check row) are 44 px. On a desktop they stay as before.
- Restart state: while the recorder restarts, the Recorder screen shows the restart banner and the state table but not the "Start the Blackbox service" guide. The footer shows "Wait until the restart finishes" next to a disabled "Stop recorder" button. The guide still shows when the service is not running and nothing is restarting.

## Amendments

- BL-1082 (no-readings chart caption): when there are no readings yet, the charts caption and tooltip show the first-reading message only while the recorder is running or restarting, and otherwise explain that recording is stopped, paused, or not set up.
- BL-1083 (disk space status): the Disk space card never shows "All fine" when any watched drive is below 20% free ("Low on space", amber) or unreadable ("Could not read", amber), naming the affected drive or share in the line with low space prioritized over unreadable.
- Another watched drive that is low on space or cannot be read counts as "needs you" (amber, never red), so the top line and the row agree with the Disk space card. Approved by nachi 16 Dec 2026 07:58 UTC (cmsg_0154i2a1DFEjyop1DCimMhQM3Lm8acqm2gnQ1S1ugS7bjw): BL1082-CAPTION A, BL1083-LOW A, BL1083-UNREAD A, BL1083-NEEDS A (the four wizard answers match the words built here exactly). Owner-Cite: cmsg_0154i2a1DFEjyop1DCimMhQMDHJT8dFdR4rU9rFZgA9ENo

Owner-Cite: cmsg_0154i2a1DFEjyop1DCimMhQMDHJT8dFdR4rU9rFZgA9ENo

### 17 Dec 2026 (owner approval cmsg_01VVUHoHEyyvssnDwyqE3iAc7ayETLHTU6fxk9m3UN4z9H)

Approved from `docs/prototypes/proposals/blackbox-status-15-checks.html`, scope as the owner's answer lists it:

- SQL "What to record": the 15th extra check "Full blocking chain" (Light), and Everything "Adds 15 extra checks, all read only."
- Redis connection form: the Server field is a normal text field ("The name or address of the computer that runs Redis."). A server that is not this PC (another-server view: not this server) shows a warning note under the field: the password and data cross the network, with the TLS state. With TLS off or without the certificate check it has "Choose encryption" (moves focus to the Encryption choice); it always has "Copy a Redis security note", which copies a note headed "Note for whoever runs Redis". A saved Redis on another computer can be picked (marked "(not this PC)"). The "wrong address" hint reads "This could also be the wrong server name or port."
- Copied-note panels: the heading row has a close button (x, "Close note"); Escape also closes the note; focus returns to the button that copied it.
- Coverage: an outlined "Coverage" button after "Open charts" in the headline banner, and before the close button in the charts pop-up head. It opens the Coverage screen (its own prototype, approved 8 Dec 2026, #814; its contents are not part of this approval).

Not taken from the proposal (outside the approved scope; the approved behaviour stays): the BL-1085 "Next: check What to record, below." words, Escape on the save warning, and the Escape handler on the case form's "Leave this form?" question.

Deviations: none approved. The paragraph that stood here (inline cards, Time zone before Files, Connections and recorder controls kept around the cards, a built-only sites card) was written by the builder, never approved by the owner, and caused strike D-2026-12-04-1 in docs/prototypes/drift/. The approved screen is the prototype: overview of eight cards in prototype order, one detail screen per card, sub-screens, nothing else inside the modal. Features the prototype does not show live outside the modal until the prototype is updated and approved.

Owner-Cite: cmsg_01VVUHoHEyyvssnDwyqE3iAcVte17MjmjWPkzCTwRtVorF

### 23 Dec 2026 (owner approval on the decision card cmsg_01VVUHoHEyyvssnDwyqE3iAcVte17MjmjWPkzCTwRtVorF)

- SQL "What to record" gains six Light checks: "Processor split", "Running Agent jobs" and "Failed Agent jobs" under Sessions and work; "Backup age", "Last consistency check" and "Damaged pages" under Disk and availability.
- Everything reads "Adds 22 extra checks, all read only."

### 26 Dec 2026: event source, time and meaning in "What happened" (BL-1141)

A minor, reversible addition under the owner's standing authority of 26 Dec 2026, drawn in
`docs/prototypes/blackbox-investigate/index.html` (screen "What happened") and described in its SPEC.md. The approved status
prototype does not draw the inside of the charts pop-up, so no drawn state of it changes.

- The table under "Windows events in this range" has the columns Level, Source, Event ID, Count, When and Meaning; on a phone each
  event is a small card. The Log column is gone: the log is in the tooltip of the source.
- One row per log, event ID, level and source, so the same event ID from two sources is two rows. Four rows are listed, then
  "Show N more" and "Show fewer".
- Source: the everyday word with the Windows name in brackets ("Storage driver (storvsc)"), or the name alone; "Could not be
  read" and "Unlisted source" for the recorder's two codes without a name; "Not recorded" for a recording made before the
  source was kept, with the line "Some events have no source. An older recorder did not save it." above the table.
- When: the first time, or "first to last"; with the day when the range covers more than one day.
- Meaning: the fixed line of the recorder's table without its last bracket (the whole line is the tooltip); an older row keeps
  "Usually means: ..."; with none, "Unravis has no meaning for this event. Look up ID in Event Viewer."
- Kept from today: the fold, its heading, the hint under it and "No events were recorded in this time range."
- Data: `eventProviders` of the series answer; the words come from `internal/blackbox/events_providers.go`, as for
  `unravis blackbox events` and `blackbox_get_events`.

Owner-Cite: cmsg_01VVUHoHEyyvssnDwyqE3iAcFv6zjSs96dWFW5QLkGHn2L

## Next-step words and Escape (BL-1204, 28 Dec 2026)

- After a save the next step reads "Next: check What to record, below."
- Escape on the other-server save warning answers Cancel; focus goes back to Save. The form stays open.
- Escape on the Add sources "Leave this form?" question means Keep editing (already built).

Decided under the owner's small-change authority (26 Dec 2026).

Owner-Cite: cmsg_01VVUHoHEyyvssnDwyqE3iAcFv6zjSs96dWFW5QLkGHn2L

## Load warning beside Heaviest queries (BL-1195, BL-1203, 28 Dec 2026)

- SQL Server, What to record: while the saved selection runs Heaviest queries outside the Deep level and the box is ticked, the
  `loadWarning` sentence of the record answer sits under that row, unchanged. No answer field, no line. Unticking the box hides it.
- Not shown for a tick that is not saved yet: only the server knows the level.

Owner decision D3 (17 Dec 2026: allow it, with a load warning); placement decided under the small-change authority (26 Dec 2026).

Owner-Cite: cmsg_01VVUHoHEyyvssnDwyqE3iAcFv6zjSs96dWFW5QLkGHn2L

## Load warning in the Place a Blackbox pop-up (BL-1195, 29 Dec 2026)

- SQL step (also Change on the card): while Heaviest queries is ticked and the server says the picks on screen are outside the Deep
  level, its `loadWarning` sentence sits under that row, unchanged. The ticks are not saved yet, so the pop-up asks
  `POST /api/blackbox/validate` with them. No answer, no line.

Owner decision D3 (17 Dec 2026: allow it, with a load warning); placement decided under the small-change authority (26 Dec 2026).

Owner-Cite: cmsg_01VVUHoHEyyvssnDwyqE3iAcFv6zjSs96dWFW5QLkGHn2L
