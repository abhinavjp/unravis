# Cloud proof 2026-12-23: built, unticked backlog items

Proof work in a Linux cloud session against real database engines in containers: SQL Server 2022, MongoDB 3.4, 4.4 and 7, and Redis.
The rows in them are generated, so nothing here is live data and nothing is called live-verified.

## Claimed (another thread need not prove these)

- SQL Server, MongoDB and Redis behaviour: BL-016, BL-033, BL-039, BL-1070, BBSC-1, and the recorder's T-SQL (BL-815, BL-816, BL-819; evidence only, no tick).
- Command line, MCP and Code Mode reads of an audit source: BL-951, BL-953, BL-1047, BL-1050, BL-1052, BL-1053, BL-1054, BL-1057, BL-1058, BL-1063, BL-1065, BL-1075.
- Logic fixes waiting only for a check: BL-036, BL-042, BL-044, BL-046, BL-143, BL-146, RV-SRV-1, RV-SRV-4, RV-DAT-2, RV-DAT-4, RV-DAT-5.

## Not claimed

Everything in PR #1364 (the check on the owner's PC), and anything that needs the Windows recorder, an installer, a UAC prompt or a server.

## Result of the first batch

Ticked (CI, test and guard items only; the proof for each is on its backlog line): BL-441a, BL-441b, BL-957, BL-958, BL-CMPL-3, BL-974, RV-CI-2, BL-719, BBCK-13, FID-1, FID-2, FID-3.

FID-2 was first left open in the belief that no pull request workflow ran the sign-off check. That was wrong: ci-tools runs it through tools/ci/pr-text.mjs. The real gap, only two registered screens, is BL-1290.

BL-441a, BL-441b, BL-CMPL-3, BL-974, RV-CI-2 and BL-719 gained the `guard` tag: each is a test or CI check, not shipped product.

## Looked at and left open

- Cases and saved connections are unavailable in a Linux build, so items that need them (for example RV-SRV-1, RV-SRV-4, RV-DAT-4, RV-DAT-5) cannot be run through the product here.
- BL-033: the field probe removes the four payload and header fields on the server, but other values and copies of header maps still reach the app, so the item's "nothing leaves the server" is not fully met.
- BBMX-2: its own text says it stays open until the allow list is empty; it has 16 entries.
- Develop CI: two of the last 100 push runs (51253783560, 51215238382) were cancelled inside Go test shard 1.
