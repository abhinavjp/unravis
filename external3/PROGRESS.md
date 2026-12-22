# External workstream 3: progress

Unclaimed backlog items taken from 19 Dec 2026 (owner ask). Executor `external-3`, reservations in `docs/factory/reservations.json`. Every item is merged into develop with all GitHub checks green, reviewed by a fresh reviewer, not ticked, and not yet seen on a live PC.

| Item | Status | PR | Evidence | Next |
|---|---|---|---|---|
| SWP-1213-1 | built, reviewed, not live-verified | #1215 | tests listed on the backlog line; 4 fresh reviews: 3 medium fixed (folder add rights, file check, copy owned by Administrators from creation), lows fixed or noted; Windows CI found the admin-owner case | live check on a real Windows PC |
| SWP-1213-3 | built, reviewed, not live-verified | #1215 | 2,380 vs 94,204 allocations (4 h); fresh review: 1 medium fixed (read summary count), lows noted | 60 s cache and byte-budget cut remain open |
| SWP-1213-5 | built, reviewed, not live-verified | #1215 | Windows test `TestOpenCAFileOpensOnlyAFileOnALocalDisk`; fresh review: 2 medium fixed (pipe impersonation, share behind a folder link) | check with a real mapped network drive |
| BL-1189 | built, reviewed | #1280 | `TestBL1189JobWaitsAllowASlowPCButEndBeforeTheTestDeadline`; review: 1 medium fixed (budget inside the CI shard's timeout) | a prepush beside a busy CI agent on the owner's PC |
| BL-713 | built, reviewed, not live-verified | #1284 | 6 `TestBL713*` tests (3 mutation-checked); 2 reviews, no high or medium | a live recorder with the support log held open |
| SWP-1206-4 | built, reviewed, not live-verified | #1285 | `TestSWP12064*` (real `mklink /J` junctions in Windows CI); 2 security reviews: 1 medium fixed (a junction swapped in between the folder check and the file open) | a live IIS server |
| OPS-R4B-I1a | built (L1, T1, T2), reviewed; L3 and L5 closed by the owner (#1295) | #1291 | `TestOPSR4BI1a*`; one shared signer copy `internal/authenticode`; the flipped-byte test ran on the Windows CI runner | a live install on a real PC |
| BL-622 | built, reviewed | #1298 | `TestBL622*` (store and series route); review: 1 medium fixed (a throttled marker counted as a repeat) | a long live recording past 200 events |
| BL-1187 | built, reviewed, not live-verified | #1300 | `TestBL1187*`, one test runs the Coverage window route's own code; 3 review rounds, no high or medium | re-run the BL-1005 live coverage check (52 gaps in an hour) |
| BL-621 | built, reviewed, not live-verified | #1303 | `TestBL621_*` (8 tests); review: 2 medium fixed (Busy set on any lock error; Busy hid other failed checks), 3 lows fixed | two setups racing on a real PC |
| BL-623 | built, reviewed, not live-verified | #1304 | `TestBL623CloseThreadWindowsMakesNoCallbackPerCall` (every OS), Windows smoke check; review: 2 medium fixed (the callback bug never existed, so the notes now say tidy-up; unreadable windows were never cached) | one prepush on the owner's Windows PC with the watcher quiet |
| RV-DAT-4 | built, reviewed, not live-verified | #1305 | `TestRVDAT4*` (5 tests, each checks against a full GROUP BY); 1,000,000 events: recount 0.3 s, after-import update 1 to 2 ms; review with mutation checks: 1 low and 2 nits fixed | a live case |
| Setup test flake | fixed | #1299 | `TestMachineInstallWritesTheRecordTheReaderTrusts` failed now and then off Windows when the new folder reused the old folder's inode | none |
| SWP-1125-2, SWP-1125-5, RV-SUP-2 | already built before this workstream | #1282 (backlog notes only) | the fixes and tests named on each backlog line | the owner may tick them |

Owner decisions: none open. OPS-R4B-I1a L3 and L5 were closed by the owner on 22 Dec.

Other work: develop went red after #1278 (live-verify lint and hidden windows); my fix #1287 was closed because the same fix merged first in #1289.

Not taken (and why) is in the pull request bodies and the backlog lines: most remaining unclaimed items are built and wait for a live check, wait for an owner go, need a prototype, or belong to Factory, local CI or another harness.
