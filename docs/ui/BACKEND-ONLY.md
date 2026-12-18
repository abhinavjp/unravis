# Built, but nobody can reach it yet

Owner rule, 2026-12-02: a backend slice and its UI are one feature and must reach a release candidate together. This page lists what is on the server today with no way in for a person, found by walking every route, MCP tool, command and collector against `docs/ui/entrypoints.json`.

The list is checked by `internal/server/entrypoints_test.go`: every `backendOnly` entry in `docs/ui/entrypoints.json` must be open in `docs/BACKLOG.md` and named here (`TestBackendOnlyDocListsEveryGap`). When the UI ships, the entry becomes a `ui` click path and the row leaves this page.

How rc.78 ended up half-shipped: PR #615 merged only the read-only `POST /api/blackbox/check-connection` endpoint and a standalone prototype; the real UI (BBCHK-3) was deferred until the owner approved the prototype, yet the release notes listed "Check connection" as a feature, and no gate asked "where does the person click?".

| Id | What is missing | Click path it should have | Reach item |
|---|---|---|---|
| BBCHK-3 | The Blackbox panel has no "Check connection" button for a saved SQL, Redis or Mongo source. The endpoint (BBCHK-1) shipped in rc.78 and answers, but only a script can call it. Prototype `web/prototype/blackbox-check.html` is waiting for the owner. | Home > More > Blackbox > Check connection | REACH-10 |
| BL-349 | Opaque AI evidence aliases: the server resolves an alias to a source and record (`GET /api/mcp/evidence/{alias}`), but the app has no field to paste an alias and open the row, and the ledger has no links to it. | Home > More > AI access > Open evidence | REACH-11 |
| BL-834 | The remote-server audit log is hash-chained and `GET /api/servers/audit/verify` checks the chain, but there is no button that runs it and says "intact" or "broken at entry N". | Home > More > Servers > Audit log > Check | REACH-12 |
| BL-698 | `GET /api/servers/{id}/blackbox/config-history` returns a remote Blackbox's settings history; the "Settings changes" tab of the Blackbox page is not built. The prototype was approved 2026-11-27, so no new prototype is needed. | Home > More > Blackbox > (a remote Blackbox) > Settings changes | REACH-13 |
| BBRS-1 | Saved Redis connections have a store and routes (`/api/redis-connections`), but no screen reads or saves them yet: the Redis dropdown in the Blackbox wizard and the case create and edit form still have no saved list. The screens wait for the owner to approve the Open status prototype. | Home > More > Blackbox > Place a Blackbox > Redis | BBRS-1 |
| BL-1040 | The MongoDB Test only check (`POST /api/blackbox/this-pc/mongo/test`) has no button yet: the connection dialog arrives with the status screen (rc.90). The same check is reachable today by `unravis-blackbox set-mongo-credentials` with the Encryption flags. | Home > More > Blackbox > Open status > MongoDB > Change the whole connection > Test only | BL-1040 |
| BL-1211 | The history.v1 read (`POST /api/blackbox/history`) answers for one or several saved Blackboxes and an absolute UTC range, with coverage per collector, but no screen, command, MCP tool or Code Mode function calls it yet (packets H6 to H9). | Home > More > Blackbox > History | BL-1211 |

## Gate decision for the check-connection endpoint

The endpoint is not switched off. There is no general off-by-default flag mechanism in the app (only per-feature environment variables such as `UNRAVIS_RECOVER_NOTICE`), and a new switch on an endpoint that is already released would change what rc.78 users have. The endpoint is read-only, needs the session token and takes one place in the connection-test limit. What stops it being announced is the release gate: `tools/release/check-feature-groups.mjs` refuses a promote while group `blackbox-check` is half merged and no What's new note may mention it. The seeded allowance in `tools/release/partial-groups.txt` ends on 2026-12-09, so the gap cannot sit open for more than a week.

## Not backend-only, but unreached from the command line and MCP

Seven Blackbox routes have a UI but no command or MCP tool yet; they are tracked as "gap N" in `internal/clicore/cmdtree/blackbox_routes_parity_test.go` (`blackboxRouteMap`). The four MCP tools (`blackbox_get_status`, `blackbox_get_series`, `blackbox_get_events`, `blackbox_get_coverage`) have the command-line twins `unravis blackbox status`, `series`, `events` and `coverage` (BL-961, BL-963). These are parity gaps, not missing UI, so they stay out of this list.

## Split features waiting on a part

These groups have a shipped part merged and another part open, and are allowed to stay half merged until 2026-12-09 (`tools/release/partial-groups.txt`): `blackbox-check` (above) and `import-zone-fix` (IMPZ-1, IMPZ-2, IMPZ-3, IMPZ-5: the Add files zone and Read again screens). `connect-ai` (BL-CONNAI-3, the in-app Connect an AI guide) has only documents merged so far, which are not shipped product, so it does not count as half merged; its allowance line is kept until it expires. A merged prototype or document never makes a group half merged.
