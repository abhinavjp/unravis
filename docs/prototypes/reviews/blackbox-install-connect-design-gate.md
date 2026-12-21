# blackbox-install-connect design gate (BL-AUD-009)

## Run 1 and 2 (build, then after fixes)
- precheck.mjs: first-screen 109 words (budget 120). FAIL overflow-390 only: desktop-only prototype (owner rule, memory "desktop only"), rejected with that reason. Dead clicks on Back and Redis Test: fixed (Back removed on first step, Redis result added).
- Impeccable read-through: one primary action per screen, outlined secondary buttons, status as word plus shape, one source open by default, jargon behind "?". No open items.
- AI slop (audit-ai-design-slop) read-through: no gradients, glass, emoji or generic card grids; open items none (P0/P1).
- Self-check UX-CHECKLIST (non-auto boxes): next step after save is named ("Next: what to record"); the old status flow loses nothing (this step is added before Record, nothing removed).

## Run 3 (owner answer: both entry ways first-class)
- Both ways are now a visible switch inside the SQL and Mongo cards: "Type the details" / "Paste a connection string". Same secret rules: the password is never copied from the string.
- precheck: only FAIL overflow-390 (desktop only, rejected). Console clean.
- Goldfish (fresh, review file below): fixed read confirmation and bad-string error, Login-refused wording by sign-in type. Rejected: Sign-in dropdown default (existing app behaviour), jargon (existing copy behind "?"), 390px.

## Run 4 (all real fields)
Fields per code: SQL server (host or host\instance), port (this PC only), Windows or SQL login, encrypt, trust-certificate (SQL login, this PC), pin PEM or CA PEM plus certificate name (exclusive); no database field (whole server; Database= is read and shown as ignored). Mongo: address, sign-in database (admin), user, password, TLS off/system/custom/insecure, CA file, accept-remote, test-only. precheck: only desktop-only 390px FAIL. Goldfish r4 triaged in blackbox-install-connect-r4.md.

## Run 5 (spec v1, full rebuild)
precheck: first screen 112 words; only FAIL overflow-390 (desktop only). Console clean. Pasted-string and state behaviour verified in a browser run (screens/ 17 states). Impeccable and slop read-through: tokens from web/src/brand/tokens.css, one accent action per screen, no decorative gradients. Three persona reviews triaged in blackbox-install-connect-spec-v1-personas.md.

## Run 6 (spec v1.1, rebuilt on the real wizard CSS)
precheck: first screen counts 150 words including about 28 words of the yellow sample bar and the stand-in app header (prototype scaffolding); FAIL accepted for that reason. overflow-390 rejected (desktop only). Close button now opens the real Leave question (dead-click fixed). Console clean. 18 screens rendered at 1440x900, dark. Light theme: same tokens, to be rendered in the build acceptance. Fidelity reviewer: blackbox-install-connect-spec-v1-1-compare.md.
