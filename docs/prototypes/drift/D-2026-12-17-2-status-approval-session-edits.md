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
Nothing is merged unreviewed: independent hub reviews on a different model family (jobs 109242 and 109248) read these edits. From 109242, two findings were fixed (an empty `dataExempt` path passed; `require(...)` data imports were not read) with tests; the backslash embed finding was rejected because Go does not allow backslashes in `//go:embed` patterns. Job 109248 (prototype, Go and e2e) found no defect that holds: the "duplicate spec file" came from two diffs joined in its input, `OWN_HOSTS` is defined, and a typed password kept across a host edit is the approved prototype's behaviour (a saved password is dropped; a password the person typed stays, as in the other forms), so changing it would be outside the approval. Later, the form rule that a Redis on another computer needs its password (commit 4e1440b49, BL-1198) was reviewed by job 109249: its two points do not hold (a saved far connection with no saved password is also refused by the route, so asking is right; `isFarRedis` treats localhost, 127.x and ::1 as this PC without the server's names). The fixes the first full fidelity run asked for (commit 6714b06cb: the Redis security note carries the ACL SETUSER command only, "Copied." sits by its button, the blocking chain row says it is one query, the gate covers the Coverage window and stages its answer) were reviewed by job 109360 with no findings. The packets are recorded in `docs/prototypes/fidelity/blackbox-status.packets.json` with this lapse and review jobs 109248, 109249 and 109360.
