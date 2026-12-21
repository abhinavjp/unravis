# Autonomy re-verification (21 Dec 2026)

Finding, from `node tools/factory/conduct/autonomy.mjs show` on a clean checkout of develop:
`autonomy.json` requests level 2, the effective level is **0**, reason `L1: evidence stale: tools/factory/lib`.

- Level 1 is bound to the git tree hashes of `tools/factory/lib` and `tools/factory/conduct`; level 2 adds `dispatch` and `attest`.
  The committed evidence (`docs/factory/vision/evidence/autonomy-l1.json`, `-l2.json`, collected 10-12 Dec) names older trees; both
  `lib` and `conduct` (and `dispatch`) have changed since. Level 1 fails first, so level 2 is not even reached.
- Approval is not the gap: round R2 (`.forge/factory-complete/decisions/R2`) is the committed FAC-L1 approval the evidence names.
- The evidence tools (`conduct/pack.mjs`, `derive.mjs`) refuse to overwrite a final evidence file, by design. Re-collecting means
  superseding the old files (git rm, then `pack --level 1 --rule replay-24h`, `pack --level 2`, `pack --finalize --round <R>`), and the
  FAC-L1 approval is owner judgment on code that has since changed. That step is left to the owner; nothing was hand-edited.
- Read-only check at this tree: the dispatcher suite passes (159 tests, 0 failures), so the level 2 evidence can be regenerated as is.
- Level 1 and 2 evidence is invalidated by any later change under those four trees, so collect it immediately before enabling.

Usage reserve: `conduct/replenish.mjs` now starts a packet only with a usage reading under ten minutes old and weekly and 5-hour use
under the reserve in `continuity.json` (`replenish.usageReserve`, defaults 90 and 85, configurable only downwards). On this PC the
hub reading is currently unverified for both windows, so replenishment would not start anything until a verified reading exists.
