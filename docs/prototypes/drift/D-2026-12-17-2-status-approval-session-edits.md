---
id: D-2026-12-17-2
date: 2026-12-17
screen: blackbox-status
cause: session-edits-reviewed-by-hub
status: closed
check-added: tools/prototypes/attest.mjs
---

# Status screen approval of 17 Dec: edits made in the session

## What happened
For the owner approval of 17 Dec 2026 (cmsg_01VVUHoHEyyvssnDwyqE3iAc7ayETLHTU6fxk9m3UN4z9H) the screen UI was built by hub job 109215. Some edits were made in the session instead of by a hub job: the approved prototype update (in-scope parts of the proposal applied, out-of-scope parts left out), the merge of PRs 1161, 1167 and the BL-1195 backend, `redisRemoteAddress` on the this-PC answer, `tools/prototypes/check-screen-data.mjs` and its tests, the registry `serverGlobs`, gate deviation DEV-25 and the Redis server form script, the e2e spec `blackbox-status-approved-1217.spec.ts`, and test updates for the unlocked Redis server.

## Ruling
Nothing is merged unreviewed: independent hub reviews on a different model family (jobs 109242 and 109248) read these edits. From 109242, two findings were fixed (an empty `dataExempt` path passed; `require(...)` data imports were not read) with tests; the backslash embed finding was rejected because Go does not allow backslashes in `//go:embed` patterns. The packet is recorded in `docs/prototypes/fidelity/blackbox-status.packets.json` with this lapse and review job 109248.
