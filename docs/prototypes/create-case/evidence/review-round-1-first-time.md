# first-time user (fresh Sonnet subagent, 1366x768, dark and light)
Reviewer: first-time user (fresh Sonnet subagent, 1366x768, dark and light)
Date: 2026-12-21
Findings: 11
Status: open items
html-sha256: 902055b22f10e88128a170fdbef00b73bc1272810f984b899ba8d11d67888ab5

Reviewer did not see SPEC or BASELINE. Interacted with the page by Playwright. Triage per finding.

- [x] Nested scroll box small at 1366x768. Fixed: chrome hidden while a form is open, sticky form actions; scroller itself is the owner-approved bounded card (D1).
- [x] Footer contradicted the header on saving. Fixed: "Your case is saved only at the end. A Blackbox you add here is saved at once and stays if you cancel."
- [ ] Bad server and wrong password sound alike on MongoDB and Redis. Accepted residual: deferred-with-reason, SQL Server already differs; Mongo and Redis wording follows the real app errors and needs the real handler bodies (BASELINE Unverified).
- [x] Counts line jargon (portals, APIs, shared sources). Fixed: "N environments and N sources".
- [x] Environments label unclear. Fixed: hint "Such as Live or Test. Use commas." (term kept, it is the real app term).
- [x] History wording and tick sentence on Review. Fixed: "How much history to read from this computer", "Older lines are not copied. You can add more later.", "I understand Unravis keeps a copy of what it reads inside this case."
- [x] "Pick a kind above" with tiles below. Fixed: "Pick a kind below."
- [x] Own key help did not say what it does. Fixed: "Off. A key locks this case."
- [x] Odd labels. Fixed: Fill the boxes, Some rows skipped, Fix the source marked Not read, then try again. Kept: Test and list databases (real wording, says what it does).
- [ ] Resumed banner and a stray key alert seen out of context via the jump bar. Accepted residual: deferred-with-reason, both appear only through the prototype jump bar, not in the real journey; real flow checked.
- [x] No hint that skipping Sources is fine. Fixed by the existing empty note and the "Create empty case" button on Review.
