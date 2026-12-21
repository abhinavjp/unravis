# Spec v1 reviews (fresh Sonnet, medium), two personas
Cost: first-time user about 132k tokens, 7 min; operator and error-prone user about 115k tokens, 6 min. Condensed copies with triage.

## Blockers and majors found, and what was done
- Test always said Connected (wrong server or password): FIXED, prototype now has three failure states with stated rules (SPEC section 4).
- AD authentication silently became Windows: FIXED, sign-in is not changed and the readout says so.
- Drawer hid stepper and Next: FIXED, drawer sits between them; Esc closes.
- Added untested database showed Ready: FIXED, row says Not tested.
- Multi-host MongoDB address rejected: FIXED, parser accepts host lists; +srv refused with a reason.
- Password and user echoed in Connected message: FIXED, hosts only.
- Stale "earlier answers" banner while creating: FIXED.
- Ignored line was one long sentence: FIXED, one row per item, security items first with action words.
- Second paste kept old values: FIXED, fields reset before reading.
- tlsCAFile and certificate option: FIXED, details no longer collapses; file box shows; string value named as not copied.
- Escape and Enter: FIXED.
- Review row for databases lacked sign-in and scope: FIXED.
- Failed state had no reason: FIXED (folder not writable, what to do).
- Three different button words: FIXED, "Add to case".
- Password memory differs per engine: NOT CHANGED (existing behaviour), decision D3.
- Unsupported driver options: NOT CHANGED, named in the readout, decision D2.
- Redis has no TLS or database number; SQL has no port or instance box: REJECTED for this spec (not supported by the real forms; hint explains host,port and host\instance); noted for backlog.
- Source chip wording, jargon (environment, timeline), where copies are stored and how big: existing app copy, left for the copy pass; sizes are not known before the scan.
Reviewers' note: prototype jump bar looks like product (labelled Prototype only, collapsed).

## Update 21 Dec 14:00Z (D3 tick, fidelity pass)
Fresh reviewer on D3: MongoDB Add stayed disabled after a failed test with no visible reason: FIXED (hint line: Test first, then tick the databases to add; real app needs the database list for ticks). MongoDB wrong-password message now names the sign-in; review lines carry the same facts; Remember password shows its state in the review row.
Fresh fidelity reviewer (real p1-create-1 vs screens): real screenshot stale on type and header (recorded in SPEC 1c); counter wrap FIXED; Explain simply added to the header; drawer overlays the left column by design (rejected); clipped-looking screens are scrolled cards with fade cue (kept; build to show a scrollbar per tokens); Name step right column kept (owner D1 layout).

## Update 21 Dec (verification against develop 7dea3676b, 6 real/prototype pairs)
Fresh reviewer compared real renders with prototype screens. FIXED: N sources chosen shown on every step; Environments label fully bold; duplicate Mongo intro removed; Find on this PC button reads Look on this PC until a scan has finished; Also recorded by a Blackbox line on MongoDB and Redis tiles; inputs 44 px, tick boxes 20 px. KEPT as approved or justified (SPEC 1c, 1d): connected trail, two-column Name step, ? beside the title, shortened hints, no demo status chip, Add to case wording. NOT COMPARABLE: real found list, progress and result screens have no render; real SQL and Mongo renders were scrolled, field set checked against the form code instead.
Earlier-run mistake recorded: the first version of the Sources step was built from SourceGallery.svelte, which is not on the live path (SourceStep.svelte is). Rebuilt in v1.2.
