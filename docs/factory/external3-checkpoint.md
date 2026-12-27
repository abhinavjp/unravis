# Workstream external-3: checkpoint

Owner assignment of 22 Dec 2026 (continuation). Executor `external-3`; reservations h3-1 to h3-20 in `docs/factory/reservations.json` (h3-1 and h3-2 until 2026-12-29, h3-3 until 2026-12-30, h3-4 until 2027-01-01, h3-5 to h3-20 until 2027-01-05; check the file). A new session resumes from this file. Status words: merged, live-verified, parked (gate), blocked (reason).

Updated 2026-12-23 08:55 UTC.

| ID | Packet | Branch | PR | State | Next step |
|---|---|---|---|---|---|
| SWP-1213-1, -3, -5, BL-1189, BL-713, SWP-1206-4, OPS-R4B-I1a, BL-622, BL-1187, BL-621, BL-623, RV-DAT-4 | all | (merged) | #1215 #1280 #1284 #1285 #1291 #1298 #1300 #1303 #1304 #1305, help #1318 | merged, not live-verified | live checks on a real PC (see external3/PROGRESS.md) |
| SWP-1213-3 | 60 s facts cache, byte budget | external3/swp-1213-3b | #1338 | merged, not live-verified | live check: repeated facts reads on a busy recording |
| SWP-1126-2 | server end of this connection | external3/swp-1126-2 | #1329 | merged, not live-verified | live Redis or Memurai host |
| SWP-1213-4 | release build-tag check | external3/swp-1213-4 | #1330 | merged | first release run on the Windows runner |
| BL-1070 | grant-script, access-check doors | external3/bl-1070 | #1332 | merged, not live-verified | live check of a grant script on a real SQL Server |
| BL-1012 | P-01 ranker core | external3/bl-1012-p01 | #1334 | merged | P-02 onward moved on 26 Dec to the collectors thread (claude/project-thread-i6i24r): do not build it here |
| BL-1003 | P-02 pool labels and order | external3/bl-1003-p02 | #1336 | merged | P-03 parked (UK-01 live read, P-01); P-04 doors next |
| BL-1004 | P-03 object-name design note | external3/bl-1004-p03 | #1335 | merged | D-1 answered: record procedure ids, names to every door (a new read; measured on UK-01 first) |
| BL-1004 | P-01 series fields | external3/bl-1004-p01 | #1341, race fix #1348 | merged, not live-verified | live proof is P-08 (UK-01 read-only checks first, D-3 answered A) |
| BL-1004 | P-02 doors and contracts | external3/bl-1004-p02 | #1343 | merged, not live-verified | P-05 to P-07 wait for the prototype approval; P-04 can be built (D-5 answered: split list, measured in the UK-01 read-only checks before use) |
| BL-1008 | P-01 model and settings | external3/bl-1008-p01 | #1342 | merged | D-2 to D-5 answered A (D-2: exact short names only, at most 8 added) |
| BL-1008 | P-02 onward | - | - | blocked | P-02 edits internal/blackbox/catalogue.go, which the original workstream brief gives to the harness workstream: needs the owner's go; P-04 can start (BL-1004 P-01 and BL-1008 P-01 merged) |
| BL-1009 | P-04 onward | - | #1520, #1532 | taken over on 26 Dec | Built by the Blackbox threads (charts in #1548): do not build it here |
| BL-1004 | P-05 to P-07 screens | - | - | parked (prototype approval; round 3 mock-ups held: no browser here for the prototype pipeline) | round 3 page |

Decision pages: round 1 https://claude.ai/artifact/NsXDB9KVXFBkHaSpL22zpy, round 2 https://claude.ai/artifact/MQQYmNF1dmZ39MQfFRBefL, round 4 https://claude.ai/artifact/5n6cfdjTm8KnH1FAzSVSFv; answers start with APPROVE. Rounds are kept in the channel's decisions folder (ws3-r1, ws3-r2, ws3-r3 held, ws3-r4).

For a successor: open PRs merge one at a time, because each one that regenerates `unravis.d.ts` or `catalog.sha256` makes the others conflict; merge develop, take develop's generated files, regenerate with each package's update command, run prepush, push.

Decisions: rounds 1, 2 and 4 answered by the owner on 23 Dec and recorded in each item's decisions.md (#1373, #1376) and in the channel ledger. Still open: the BL-1004 prototype approval and BL-1009 D-1b (needs the measurement). Round 3 (screens) is held: the prototype pipeline's browser checks cannot run in this container.
