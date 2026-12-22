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
| OPS-R4B-I1a | part built (L1, T1, T2), reviewed | #1291 | `TestOPSR4BI1a*`; one shared signer copy `internal/authenticode`; the flipped-byte test ran on the Windows CI runner | L3 needs an owner decision; L5 suggested to close (uninstall is not journalled by design) |
| SWP-1125-2, SWP-1125-5, RV-SUP-2 | already built before this workstream | #1282 (backlog notes only) | the fixes and tests named on each backlog line | the owner may tick them |

Owner decisions these items raise (not blocking anything else):
- OPS-R4B-I1a L3: should setup trust only a built-in list of release signers, and which?
- OPS-R4B-I1a L5: close it, since uninstall is not journalled by design?

Other work: develop went red after #1278 (live-verify lint and hidden windows); my fix #1287 was closed because the same fix merged first in #1289.

Not taken (and why) is in the pull request bodies and the backlog lines: most remaining unclaimed items are built and wait for a live check, wait for an owner go, need a prototype, or belong to Factory, local CI or another harness.
