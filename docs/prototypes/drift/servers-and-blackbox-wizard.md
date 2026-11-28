# Drift: approved prototype vs built screen (Servers, Blackbox wizard)

Written 2026-11-27. Facts from source and the prototype files; the built screens were NOT rendered (not verified visually, so each "No" below is read from code). Servers prototype: `web/prototype/servers-PROTOTYPE.html` v5 (5784cabf, 2026-11-26). Built: e3adb8d5 (2026-11-27 09:59), branch in `D:\Scratch\servers-live2`.

Correction: the Servers prototype is a **full page** (breadcrumb "Case / Servers / Get data from a server", 1100 px column, Back/Next footer); its only overlay is a right sheet "Use in the timeline". The built screen is a **modal right drawer** (`Drawer.svelte`, 720 px). The wizard is PR 438 (PR 441 is the timeline lane picker).

## 1. Servers: prototype vs built (24 rows; 23 differ)

| # | Where | Prototype | Built | Fix |
|---|---|---|---|---|
| 1 | Container | Full page, own header | Modal drawer | Nachi decides: page or keep drawer; drives 2, 3, 5 |
| 2 | Header | Breadcrumb | Drawer title | Match if 1 becomes a page |
| 3 | Purpose/promise | Strip on each step; "will / will not" box beside Connect | Note and list on top of every step | Match |
| 4 | Stepper | 7-cell bar | Wrapped chips | Match; keep click-back |
| 5 | Navigation | Footer Back + one primary | No Back; primary inside step | Match |
| 6 | Route | 3 cards, "Straight to one server (later)" greyed | 2 radios | Match |
| 7 | Sign-in | 2-button toggle | 2 radios | Match |
| 8 | Key | Path text box | File picker + passphrase | Keep (browser cannot read a typed path); nachi to accept |
| 9 | Extra fields | Host, port, user | Adds Name, seed machine; port text box | Keep, say why on screen; port as number |
| 10 | Saved servers | Side card, "Use" | List above form, chips, Forget | Keep Forget and chip; match position |
| 11 | Trust | Host, fingerprint, tick | Adds multi-key radios, "Check again", key-changed | Keep (safety); match the rest |
| 12 | Commands | 2 copy buttons | Same | none (same) |
| 13 | Machines | Table with OS, state, note | List, no OS, sudo tick | Match; keep sudo; OS from Salt not verified |
| 14 | Reach | Auto-running 4 checks per machine | Folder editor + manual Check | Match; fold folder editor under "Change folders" |
| 15 | Purpose | "For a case / Not for a case" + case list | Reads open case | Match |
| 16 | Window | Shows "Pulled for each item: 8 hours" | No such line | Match |
| 17 | Items | Per-machine table, size column | List rows, adds "all items" | Match; keep "all items" |
| 18 | Send | Compression Auto/Always/Never | Not built (BL-732) | Build; needs backend option |
| 19 | Background fill | Tick for the rest of 7 days | Not built | Build or move to backlog |
| 20 | Total | Sticky footer with total and Copy | Line in step | Match |
| 21 | Copy | Table, overall bar, "Sent as", Stop | Thin bars per item | Match |
| 22 | Dropped link | Red panel, Resume | Per-item text, Resume | Match text/layout; keep per-item Resume |
| 23 | Land | "Blackbox view" and "Logs" panels, timeline sheet | Rows, hashes, Download (BL-731 not built) | Match after BL-731 |
| 24 | Land footer | "Get more", fill panel | "Pull more", "Done" | Match |

## 2. Blackbox Place wizard (8 rows; 2 differ, 3 not verified)

Compared `web/prototype/blackbox-wizard-popup.html` (variant A, 2026-11-24) with `BlackboxPlaceWizard.svelte`. PR 438 names another prototype (`/mnt/project-files/blackbox-everything/prototype.html`, BL-698) that is not on this PC, so Redis, SQL starting point and Record rows are NOT compared.

| # | Where | Verdict | Fix |
|---|---|---|---|
| W1 | Container (pop-up card, top rail) | Same | none |
| W2 | Rail (adds Redis step) | Partly | Check skipped-step display (not verified) |
| W3 | Where/Watch/deeper SQL radio cards; starting point/interval segmented | Same | none |
| W4 | SQL step (counters, deeper checks, script box vs starting point + query tick) | No | Compare with BL-698 prototype; keep until then |
| W5 | Redis step | Not verified | Copy approved prototype into repo, then diff |
| W6 | Record step (adds collector rows, 2 text areas) | Not verified | Same |
| W7 | Fine detail | 14 differences fixed on Nov 17 (`.forge/blackbox-wizard-parity/plan.md`); later state not verified | Re-run fidelity.mjs |

The container did not drift. The earlier thread noted nachi "has twice found matches claims wrong".

## Script run on the built Servers screen (2026-11-27)

`fidelity.mjs` ran on `servers-PROTOTYPE.html` against the real built app (demo data, `go build ./cmd/audit-explorer`, `--demo`) at 1440 and 390, three states. The side-by-side PNG shows a full page on the left and a right drawer over the app on the right, radios where the prototype has cards and a toggle. Result: exit 1, `FAIL container kind - page | drawer`, `FAIL radio 0|4`, `WARN button labels`. Only the Connect step could be reached (steps 2 to 7 are disabled in demo), so rows 11 to 24 above stay "read from source". First run also counted the dimmed app behind the drawer; the script now counts only inside the open drawer or dialog.

## 3. Root causes, ranked

1. **No written contract.** `SERVERS-DESIGN.md` and `SERVERS-FLOW.md` describe the flow in words and name no container, control type or layout. The prototype held all of that.
2. **Existing component reused, no deviation report.** `ServersPanel.svelte` wraps `Drawer`; `AppHeader` adds `servers` to `openSidePanel`; the commit body of e3adb8d5 is empty. `Drawer.svelte`'s own comment lists Glossary, Patterns, Export as its use.
3. **Nothing ties the build to the prototype, and nobody compared.** No built Servers file mentions the prototype (`CodeModePopup.svelte` does cite its own). Tests cover text and logic (`web/tests/servers.test.cjs`); no screenshot or UI audit exists for Servers.
4. Unbuilt features (rows 18, 19, 23) are missing without a note on screen.
5. Wizard: the approved prototype sits at a path outside the repo, so a local reviewer cannot open it.

Ruled out: CSP (pop-ups and pages already exist). Not verified: whether the builder got the prototype file or only a text summary (the brief is not on disk).
