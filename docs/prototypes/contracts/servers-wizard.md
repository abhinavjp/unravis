# Contract: servers-wizard

Prototype file: web/prototype/servers-wizard-copy-progress-PROTOTYPE.html (v5 wizard plus the approved copy-progress steps 6 and 7)
Approved by nachi: 2026-11-28 (copy progress, cmsg_0154i2a1DFEjyop1DCimMhQMLLt52y3aFeyHTeM8zFwnee); wizard v5 approved 2026-11-26
Drift list: docs/prototypes/drift/servers-and-blackbox-wizard.md section 1 (24 rows)

Container: page (fixed; the built drawer is a deviation and is replaced). A full-viewport page above the app with its own header, a 1100 px content column, and a footer. It keeps the real app's tokens and the Escape and focus-trap behaviour. The app header "Servers" entry opens it.
Layout regions: header (breadcrumb "Case / Servers / Get data from a server" with a Close control), 7-cell stepper bar, step heading with a purpose strip, step body (panels), footer (Back left, one primary right, total beside Copy on step 5).

| Component | Widget type | Notes |
|---|---|---|
| Breadcrumb header | breadcrumb + close button | Case part only inside a case |
| Stepper | 7-cell bar, click-back on done steps | Done cells show a tick; current has aria-current="step" |
| Purpose strip | one line under the heading, every step | Replaces the note and list on top of each step |
| Connect: will / will not | box beside the form | Plain words, see prototype |
| Route (how to reach) | 3 cards, "Straight to one server (later)" greyed | Replaces the 2 radios |
| Sign-in | 2-button toggle | Replaces the 2 radios |
| Key | file picker + passphrase (kept) | Deviation: the browser cannot read a typed path |
| Host, port, user | text, number, text | Port is a number input; Name and seed machine are kept with a one-line reason |
| Saved servers | side card with Use, Forget and the chip kept | Position matches the prototype |
| Trust | panel with host, fingerprint, tick; safety extras kept | Multi-key radios, Check again, key-changed kept |
| Commands | two copy buttons | Same as built |
| Machines | table: name, OS, state, note | sudo tick kept; show OS only when the backend gives it, else leave the column out |
| Reach | one panel per machine with 4 auto-running checks | Folder editor folded under "Change folders" |
| Purpose | "For a case / Not for a case" segmented + case list | Reads the open case |
| Window | shows "Pulled for each item: 8 hours" | Value from the real setting |
| Items | per-machine table with a size column | "all items" kept |
| Send (compression) | segmented Auto / Always / Never | Needs a backend option (BL-732); if absent, leave out and list under Deviations |
| Background fill | tick for the rest of 7 days | Needs a new collector (deferred): list under Deviations, do not build |
| Footer on step 5 | sticky bar with total and Copy | |
| Copy (step 6) | table, overall bar, "Sent as", Stop | The approved copy-progress screens already built |
| Dropped link | red panel with Resume (per-item Resume kept) | Includes the auto-resume line |
| Land (step 7) | "Blackbox view" and "Logs" panels, "Use in the timeline" sheet | |
| Land footer | "Get more" and the fill panel | Fill panel only when background fill exists |

Key states (one screenshot each, in the review folder):
1. connect: first step, nothing saved
2. trust: fingerprint shown
3. pick: machines table
4. reach: checks all pass
5. has: purpose and window lines
6. items: items table and sticky total footer
7. copy-running, copy-stopped (limit), copy-failed-file
8. land: with Blackbox view and Logs panels

Primary buttons: Connect, Next, Copy, Resume, Get more

Reuse allowed: Svelte components under web/src/components/servers/ (logic and data wiring stay; markup and container follow the prototype), existing CSS tokens, `Drawer.svelte` is NOT reused.

Deviations: listed by the builder in the PR and docs/BACKLOG.md. Expected: row 8 (file picker), rows 9, 10, 11, 13 (kept extras), rows 18 and 19 (backend or new collector).
