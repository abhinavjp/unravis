# BL-CF-05 implementation notes

## Goals and scope
Prevent lost saved-computer updates between independent tabs and wizard/scan writers on the existing GET/PUT /api/hosts route. Schema version remains 1; sealed persistence stays unchanged. No new capability, route, screen, layout or component copy. No publishing, integration, settings, AGENTS, backlog, progress, release-tool, localci or factory-report edits.

## Failure states and contracts
- Existing authentication/locked/cases-unavailable and read-only checks retain precedence. Content type, bounded JSON, name/zone/alias validation and host caps precede precondition evaluation.
- For otherwise valid writable PUT: absent/empty If-Match = 428 hosts-precondition-required; any present nonmatching, malformed, weak, wildcard, list or repeated tag = 412 hosts-stale. Exactly one opaque strong tag must match under hostsMu, held through persistence and publication.
- GET and successful PUT emit an ETag for their exact serialized response snapshot. Unchanged content has an unchanged tag. Failed persistence leaves both map and tag unchanged. No values or tags echoed in errors.
- Web snapshot contract carries entries plus its own ETag, and PUT explicitly requires that expected tag. No global last-GET revision. Shared read/modify/CAS retries only 412 hosts-stale, at most three attempts, rereading and recomputing intent each time. No retry of ambiguous network/save errors or stale whole lists. Add operations recheck name/alias ownership; zone edits refuse an already-set conflicting zone rather than overwriting it.
- Exhaustion/conflicting edits use fixed targeted reload/review/save guidance through existing CaseApiError and failure detail channels; no screen changes.

## Reuse map
- internal/server/cases.go getHosts/putHosts, hostsNow and hostsMu: preserve immutable maps, validation, saver and route security; add one serialized-snapshot tag responsibility.
- internal/hosts Map.Marshal/Load: deterministic bounded schema and validation, reused without persistence-format changes.
- web/src/lib/cases.ts send/json/CaseApiError/hostsBody: reuse authenticated bounded client and explicit snapshot/expected-tag API; shared bounded intent helper has two real users.
- wizardHosts.svelte.ts existing queue and zoneChoice name rules: retain local scheduling, recompute single/batch/zone intent; discover.confirmHost uses the same helper and matching rules.
- Existing Go case environment, web TypeScript loaders and tools/e2e launcher/API fixtures: extend tests, no new harness.

## Plan and files
1. Commit these notes before implementation. Add red regression tests to existing host backend and web test files; retain actual command output here.
2. Implement backend exact-snapshot CAS and update relevant test callers for explicit preconditions. Cover two-tab lost update, concurrent single-winner CAS, missing/malformed/weak/wildcard/repeated tags, precedence, read-only/save failures and maximum map bounds.
3. Implement explicit web snapshots and shared intent retries in cases.ts; thread through wizard and discover with coherent caller mocks. Prove revision ownership, recomputation, alias/zone preservation, conflicts and retry bounds.
4. Change HOSTFLOW-01 from stale wipe to refusal/preservation; add deterministic independent-tab and wizard/scan real-API interleavings, preserving home-start clicks. Update impacted test setup writers only as necessary.
5. Update existing Help and What's New schemas for noticeable saved-computer protection. Run Node 22 npm ci, Windows Go tests and actual CGO race with sibling toolchains. Read demo harness before isolated builds; never generate tracked dist. Run impacted browser flows (empty/loading/error/large/keyboard/themes/1440/390 remain applicable).
6. Small coherent local commits; full prepush after final product commit if practicable. Record actual pass/fail/not-run evidence; do not fix unrelated clean-develop tooling failures or assert incomplete gates passed.

## Parity and footprint
No new CLI/MCP/Code mode capability: this fixes concurrent writes on an existing route. Existing read doors include the hosts.list binding (route parity registry), MCP host listing and generated Code mode binding; existing PUT parity is planned OPS-15, not claimed implemented. No collector/matrix or entrypoint expansion. Runtime footprint: one bounded serialization/hash per snapshot, bounded map validation, one mutex-protected compare/save, at most three client GET/PUT attempts; no background retry loop, timer or new dependency. Tests assert fixed ETag size and maximum attempts rather than timing budgets.

## Evidence
Red evidence (before product changes): `CGO_ENABLED=1 go test ./internal/server -run '^TestHostsCAS' -count=1` exited 1: stale tab returned 200, 16 concurrent writes succeeded, ETags absent (`go-red.log`). Node 22 `node --test --test-name-pattern=BL-CF-05 tests/hostDefault.test.cjs` exited 1: snapshot/retry contract missing (`web-red.log`). `npm ci` succeeded (`npm-ci.log`). Pending: green tests, isolated browser build/run and final prepush results. Factory allocation already committed at 22c224e79; coordinator owns fresh review/security review/publication/integration.
