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
