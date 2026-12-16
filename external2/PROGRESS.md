# External workstream 2: progress board

Executor: `external-2`. Integration branch: `external2/integration` (from `origin/develop`). Draft PR into `develop`: "External workstream 2".
Brief: owner allocation in `docs/backlog/groom/allocation.json` (reservations `h2-*` in `docs/factory/reservations.json`). Due Monday 21 December 2026.

## Environment (read this before trusting any evidence below)
- Built and tested in a **Linux cloud container**, not Windows. Every Windows-only check is "not run" here; Windows items stay open, each with the command nachi can run on a real PC.
- No Playwright browser can be downloaded in this container (`PLAYWRIGHT_DOWNLOAD_HOST` is blocked, `/opt/pw-browsers` is empty), so Playwright specs are written but **not run** here unless a later line says otherwise.
- `gh` reaches GitHub through REST only (GraphQL is refused); `docs/backlog/groom/pick.mjs` was run through a local shim that maps `gh pr list` to the REST pulls list.

## Reservation gate
`node tools/factory/factory.mjs reserve list` on `origin/develop` a0869d6 (16 Dec 2026, after PR #1155 merged) lists all 17 ids as `external-2`: passed.

## Baseline
`bash tools/ci/prepush.sh` on the first commit of this branch (this file only): see the PR body.

## Items
| ID | Package | Status | Branch | Last commit | Evidence | Next step |
|---|---|---|---|---|---|---|
| BL-AUD-076 | 1 IIS charts | not started | external2/bl-aud-076 | | | understand |
| BL-AUD-077 | 1 IIS charts | not started (after 076) | external2/bl-aud-077 | | | |
| BL-AUD-078 | 2 Recorder setup | not started | external2/bl-aud-078 | | | understand |
| BL-AUD-080 | 2 Recorder setup | not started | external2/bl-aud-080 | | | |
| BL-AUD-081 | 2 Recorder setup | not started | external2/bl-aud-081 | | | |
| BL-AUD-083 | 3 Servers | not started | external2/bl-aud-083 | | | understand |
| BL-AUD-084 | 3 Servers | not started | external2/bl-aud-084 | | | |
| BL-830 | 3 Servers | not started | external2/bl-830 | | | |
| SWP-1129-3 | 4 Data safety | not started | external2/swp-1129-3 | | | understand |
| FID-24 | 4 Data safety | not started | external2/fid-24 | | | |
| BL-700 | 4 Data safety | not started | external2/bl-700 | | | |
| BL-AUD-061 | 5 Compat and parity | not started | external2/bl-aud-061 | | | understand |
| BL-1057 | 5 Compat and parity | not started | external2/bl-1057 | | | |
| REACH-8 | Reserve 1 | not started | external2/reach-8 | | | after primaries |
| BL-AUD-086 | Reserve 2 | not started | external2/bl-aud-086 | | | after primaries |
| BBMX-2 | Reserve 3 | not started | external2/bbmx-2 | | | last |
