# External workstream 3: progress

Unclaimed backlog items taken on 19-20 Dec 2026 (owner ask). Executor `external-3`, reservations in `docs/factory/reservations.json`.

| Item | Status | Branch | Evidence | Next |
|---|---|---|---|---|
| SWP-1213-1 | built, reviewed, not live-verified | `external3/swp-1213-1` | tests listed on the backlog line; 4 fresh reviews: 3 medium fixed (folder add rights, file check, copy owned by Administrators from creation), lows fixed or noted; Windows CI found the admin-owner case | live check on a real Windows PC |
| SWP-1213-3 | built, reviewed, not live-verified | `external3/swp-1213-3` | 2,380 vs 94,204 allocations (4 h); fresh review: 1 medium fixed (read summary count), lows noted | 60 s cache and byte-budget cut remain open |

| SWP-1213-5 | built, reviewed, not live-verified | `external3/swp-1213-5` | Windows test `TestOpenCAFileOpensOnlyAFileOnALocalDisk`; fresh review: 2 medium fixed (pipe impersonation, share behind a folder link) | check with a real mapped network drive; reservation PR #1216 |

Not taken (and why) is in the pull request body.
