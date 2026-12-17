---
id: D-2026-12-17-1
date: 2026-12-17
screen: blackbox-status
cause: screen-data-outside-built-globs
status: closed
check-added: tools/prototypes/check-screen-data.mjs
---

# Blackbox status shows 15 SQL extra checks, the approved prototype shows 14

Rule (docs/prototypes/drift/README.md): every screen shown to the owner that differs from its approved prototype is a strike.

## What differs
- BL-1172 (commit 5adabf5fd) added the check "Full blocking chain" to `internal/blackbox/items/catalog.json`. The status screen builds its "What to record" list from that file, so it shows the row and says "15 extra checks".
- The approved prototype `web/prototype/blackbox-status-charts-PROTOTYPE.html` says "Adds 14 extra checks" and has no such row.
- Shipped in v0.1.0-rc.93 and v0.1.0-rc.94.
- Checked on 17 Dec 2026: no prototype, contract (`blackbox-status.md`, `blackbox-status-charts.md`) or waiver covers the row. The only waiver for this screen (D-2026-12-12-2, PR 977) is older than the row.

## Why nothing caught it
`catalog.json` was not in the screen's `builtGlobs` in `docs/prototypes/registry.json`, so the attestation hash did not change. It is in the list now, so the current attestation is stale.

## To close
1. The owner approves or rejects the proposed prototype `docs/prototypes/proposals/blackbox-status-15-checks.html`.
2. The screen is re-attested against the approved prototype (BL-1182).
3. `check-added` then points to a check that fails when the built screen's data comes from a file outside `builtGlobs`, or to the PR that adds it.

## Closed (17 Dec 2026)
1. The owner approved the proposal on 17 Dec 2026 (cmsg_01VVUHoHEyyvssnDwyqE3iAc7ayETLHTU6fxk9m3UN4z9H); its approved scope is in `web/prototype/blackbox-status-charts-PROTOTYPE.html`.
2. The screen is re-attested against it in the same change (`docs/prototypes/fidelity/blackbox-status.attest.json`).
3. `tools/prototypes/check-screen-data.mjs` (CI tool list and `prepush.sh`) fails when a file embedded by a Go package that the screen's server code imports (`serverGlobs`), or a data file the built web files import, is outside `builtGlobs` and not exempted with a reason. Its self-test `tools/prototypes/test-check-screen-data.mjs` removes `catalog.json` from the real registry entry and expects the failure.
