# Workstream external-3: checkpoint

Owner assignment of 22 Dec 2026 (continuation). Executor `external-3`; reservations h3-1 to h3-20 in `docs/factory/reservations.json` (h3-1 and h3-2 until 2026-12-29, h3-3 until 2026-12-30, h3-4 until 2027-01-01, h3-13 to h3-20 until 2027-01-05; check the file). A new session resumes from this file. Status words: merged, live-verified, parked (gate), blocked (reason).

Updated 2026-12-22 22:00 UTC.

| ID | Packet | Branch | PR | State | Next step |
|---|---|---|---|---|---|
| SWP-1213-1, -3, -5, BL-1189, BL-713, SWP-1206-4, OPS-R4B-I1a, BL-622, BL-1187, BL-621, BL-623, RV-DAT-4 | all | (merged) | #1215 #1280 #1284 #1285 #1291 #1298 #1300 #1303 #1304 #1305, help #1318 | merged, not live-verified | live checks on a real PC (see external3/PROGRESS.md) |
| SWP-1213-3 | 60 s facts cache, byte budget | external3/swp-1213-3b | #1338 | merged, not live-verified | live check: repeated facts reads on a busy recording |
| SWP-1126-2 | server end of this connection | external3/swp-1126-2 | #1329 | merged, not live-verified | live Redis or Memurai host |
| SWP-1213-4 | release build-tag check | external3/swp-1213-4 | #1330 | merged | first release run on the Windows runner |
| BL-1070 | grant-script, access-check doors | external3/bl-1070 | #1332 | in CI | merge on green |
| BL-1012 | P-01 ranker core | external3/bl-1012-p01 | #1334 | merged | P-02 waits for BL-1009 P-11 (parked) |
| BL-1003 | P-02 pool labels and order | external3/bl-1003-p02 | #1336 | merged | P-03 parked (UK-01 live read, P-01); P-04 doors next |
| BL-1004 | P-03 object-name design note | external3/bl-1004-p03 | #1335 | merged | owner decision D-1 (object names) on the round 2 page |
| BL-1004 | P-01 series fields | external3/bl-1004-p01 | (PR next) | built, reviewed, findings fixed, prepush passed | PR, merge; then P-02 (branch external3/bl-1004-p02, reviewed, findings fixed, local only) |
| BL-1008 | P-01 onward | - | - | not started | starts after BL-1004 P-01 and P-02 merge |
| BL-1009 | P-04 onward | - | - | parked (owner's PC, Part A measurement) | P-05 to P-08 also wait for D-1b |
| BL-1004 | P-05 to P-07 screens | - | - | parked (prototype approval; round 3 mock-ups held: no browser here for the prototype pipeline) | round 3 page |

Decisions: round 1 https://claude.ai/artifact/NsXDB9KVXFBkHaSpL22zpy and round 2 https://claude.ai/artifact/MQQYmNF1dmZ39MQfFRBefL sent; answers start with APPROVE. Rounds are kept in the channel's decisions folder (ws3-r1, ws3-r2, ws3-r3).
