# recorder-connect: triage of goldfish round 1

Round 1 had 2 blockers, 15 majors, so round 2 runs with a new fresh agent after the fixes. Fix brief: one Sonnet builder, items A-O.

| # | Finding | Ruling |
|---|---|---|
| 1 | Drawer card gives no hint Redis/Mongo needs access | Fixed (I): chip on the card |
| 2 | Header says fine and "needs attention" together | Fixed (I): one answer naming the service |
| 3 | Blocker: where to run redis-cli / mongosh | Fixed (B) |
| 4 | `>PASTE_A_PASSWORD` unclear | Fixed (B): `CHOOSE_A_PASSWORD` and a plain note |
| 5 | Copy button copied nothing | Fixed (C): file:// fallback |
| 6, 7, 24 | Who sees the password contradicts; "no case uses it" | Fixed (D) |
| 8 | "I ran it" proves nothing | Fixed (B): renamed, step 3 tests it. The real check runs on the server |
| 9 | "abc" saves as works | Rejected: prototype simulation, the real test runs on the server |
| 10 | Clear / Remove / Keep, residue on server | Fixed (E) |
| 11, 12, 13 | Remote command: where, which machine, "remote tools" | Fixed (B, D) |
| 14 | Too-old Redis jargon and main-password contradiction | Fixed (F) |
| 15 | Unreachable: how | Fixed (H) |
| 16 | Mongo too many rights: which account | Fixed (G) |
| 17 | "Step 9" area in status pop-up | Rejected: existing approved screen |
| 18 | "Next"/"Not available yet" look like buttons | Fixed (J) |
| 19 | Two "Check again", one dead | Fixed (M) |
| 20 | Tour popover covers the target | Fixed (A) |
| 21 | Dead shell controls | Rejected: existing rule, toast says so |
| 22 | Result in three places | Fixed (L) |
| 23 | Prototype bar wall of text | Fixed (N) |
| 25 | 9-step tour for a Redis task | Rejected: the approved main tour; the local 1-step tour is the Redis one |
| 26 | 390 header eats the screen | Rejected: existing approved status pop-up header |
| 27 | Collapsed rows give no open cue | Fixed (K) |
