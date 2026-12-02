# Connect step of the tour, screenshot review round 1

Reviewer: one fresh read-only Sonnet agent. Shots: `ctour-01-redis-connect` and `ctour-04-mongo-connect`, 1440 and 390, dark and light (demo app, mocked "this PC" answers). Answer saved as given.

Files opened: all 1440 shots (4). At 390 the full-height light shots for both and the dark tiles (p1, p2). Not the full-height 390 dark PNGs.

Answers: (1) Yes, the ring sits tight on Connect and the tip is directly under it at every size and theme. (2) Text readable; the tip does not cover its target, only neighbouring content not needed. (3) Mostly clean.

1. MAJOR. The Redis card text says `Press "Make the read-only user" below.` while the tip says "Press Connect". Mongo's card says "Press Connect, then 'Make the read-only user'". Fix: change the Redis card line to the Mongo wording.
2. MAJOR. The filled green "Done" is the most prominent control in the tip, the real target Connect is only outlined. A first-timer may press Done first. Fix: make Done outlined or quiet, or rename "Got it".
3. MINOR. A one-step tip shows "1 of 1" and a dead Back button, enabled-looking in dark. Fix: hide both for one step.
4. MINOR. At 1440 (Redis) the tip's right edge is past the modal's right edge. Fix: clamp.
5. MINOR. At 1440 and 390 (Mongo) the tip covers the administrator-approval line and the Stop / Apply row; stray letters peek out at its edges. At 390 on Redis it hides the whole Mongo card. Fix: gap and opaque background, or leave.
6. MINOR. At 390 the sticky Close footer cuts "Read key" off below the tip. Existing behaviour.
7. MINOR (by eye). In light the ring on the white Connect button is a thin dark line, a little stronger than the outlined Stop / Apply. Fix: 3px halo.
8. MINOR. Wording: card badge "Mongo", tip "MongoDB"; "recorder" unexplained; "Start the tutorial" vs "Skip tour"; nothing says what Connect does. Suggested: "Press Connect. Windows will ask you to approve it."
9. MINOR. No pointer arrow from the tip to the ring; at 390 the gap is about 8px.

Could not judge: exact contrast; focus order, keyboard, scroll; short screens; whether Done closes the tip.
Counts: blocker 0, major 2, minor 7.

# Triage

| # | Decision | Reason |
|---|---|---|
| 1 | Not fixed here, logged as CTOUR-1 | The card sentence is shipped, approved copy used by the card, the popup and four test files; the tip uses the card button's real label. A copy pass for both cards belongs in one place. |
| 2 | Rejected | Done is the shared tour card's primary, the approved look for every tour. Changing it is a design change (UIG-8 group, after PR 575 merges). |
| 3 | Rejected | Same shared tour card: "1 of 1" and Back are the approved card. The prototype contract lists count and Back. Logged under CTOUR-1. |
| 4, 5, 9 | Rejected | The tip is placed by the shared tour code next to its target; the covered rows are not needed for this step. A pointer arrow is a design change. |
| 6 | Rejected | Existing popup behaviour, not caused by the tip. |
| 7 | Rejected | The ring is the shared tour ring, approved. |
| 8 | Partly logged | "Mongo" vs "MongoDB" and explaining "recorder" go to CTOUR-1. The tip text uses the real button labels on purpose (approved: "Press Connect."). |

Not covered: contrast by eye only; keyboard and focus are covered by the Playwright spec UIT-CTOUR-01..07, not by this review.
