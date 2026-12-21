Reviewer: adversarial interaction and responsiveness (fresh agent)
Date: 2026-12-21
Findings: 7
Status: open items
html-sha256: afb6185192d459bbae0daa3e8b731f4ca396645caa09ca932e35a585b42332c4

Method: Playwright (outside repo) on the real DOM, 1920x1080, 1536x864, 1366x768, 1280x720, dark and light. All behaviour is simulated (no server); layout, focus and data results are measured.

## Open findings (most severe first)

1. HIGH - Review still hides typed MongoDB (previous #1 NOT fixed). Open MongoDB, type `dbhost:27017` and user `usr`, Next to Review: MongoDB says "No connection added." Cause: review() line ~1559 overwrites rvmongo with the S.mOk branch; the typed-value line above it is dead code.
2. HIGH - Keyboard focus still lost (previous #3 NOT fixed). Focus Next, press Enter: activeElement is BODY at every step, including after Place. Repeated Enter then does nothing; Tab restarts at the yellow bar.
3. MED - Leave dialog (previous #4 NOT fixed). Open with X: Keep going, Tab to Leave, Tab again goes to BODY and the background. After Place, X still says "Leave without placing it? Nothing has been saved yet."
4. MED - 2000-character pasted host (previous #7 NOT fixed). SQL paste `Server=aaaa...(2000)` then Read: .shell-body scrollWidth 13,964 vs 678 (overflow-x auto, sideways scroll). Same for MongoDB paste (15,202). Typed 2000-character server is fine.
5. MED - Skip warning is still one-time (previous #8 NOT fixed). Next on untested `one` warns; Next passes. Go back, change to `two` (hint says another computer), Next: no warning.
6. LOW/MED - Malformed MongoDB URI `mongodb://u%zz@h:1`: no crash now (previous #6 mostly fixed), but the error shows with the address half-filled (`h:1`).
7. LOW - Sections move while typing: with SQL and MongoDB both open, typing in the MongoDB user box collapses SQL (layout shift).

## Verified fixed

- Stale "Works": user, password, port, Where, auth, certificate mode, PEM and input mode all reset chip to "Not tested" (previous #2).
- Script injection in paste (img onerror): PWN not set (previous #5).
- 40-line paste: no overflow. Typed 2000-character server and user: no overflow, Review no overflow.
- Primary actions (Back, Next, Place) inside the viewport at all four sizes, both themes, both sections open; one scroller only (.shell-body); no console errors; no page-level sideways scroll.
- Resize 1920 to 1280 to 1366 to 1536 and back mid-flow: values, open sections and step kept.
- Double-click Check and Next safe (Next lands on Place once); Next, Back during a test: no errors, result kept. Escape closes the Leave dialog and returns focus to X.

VERDICT: FAIL
