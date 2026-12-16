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

Red evidence (before product changes): `CGO_ENABLED=1 go test ./internal/server -run '^TestHostsCAS' -count=1` exited 1: stale tab returned 200, 16 concurrent writes succeeded, ETags absent (`go-red.log`). Node 22 `node --test --test-name-pattern=BL-CF-05 tests/hostDefault.test.cjs` exited 1: snapshot/retry contract missing (`web-red.log`). `npm ci` succeeded (`npm-ci.log`).

Green evidence on the finished change:

- `go-green.log` — the CAS tests (`-run '^TestHostsCAS'`, 0.369 s).
- `go-full.log` — the whole `internal/server` package: `ok … 272.986 s`.
- `web-green.log` — the whole web suite: 5077 tests, 5076 pass, 0 fail, 1 skipped.
- `e2e-green.log` — the seven affected Playwright spec files against a demo built from this tree: 59 passed, 1 skipped (6.1 m).
- `go-race-cas.log` — the CAS tests under `-race` (`CGO_ENABLED=1 go test -race -count=1 -trimpath -run '^TestHostsCAS' ./internal/server`): `ok … 1.509 s`.
- `go-race-whole-package.log` — the whole package under `-race`: **FAILS** on a pre-existing `checkptr: misaligned pointer conversion` at `internal/discover/winenv_windows.go:404`, a file this branch does not touch. The session path is redacted to `<session>/`; nothing else was changed.
- `web-review-fixes.log` (204 tests, 0 fail) and `go-review-fixes.log` (the hosts tests) — the run after the two reviews' fixes.

Not run: the full prepush gate (coordinator), and a whole-package `-race` run that passes (the machine cannot produce one for this package).

## State after the reviews (2026-12-17)

The delegated agent stopped at its turn limit after committing the finished change; the coordinator then ran two independent
reviews and fixed their findings. `review-adversarial.md` and `review-security.md` hold every finding and its disposition.

What the reviews changed:

- The conflict sentence is its own reason (`'conflict'`) and is shown whole; it used to be framed as "The list of computers
  refused this. … Change it and try again." The Sources screen now shows it too (`T.zoneChanged`), so the Help paragraph is true.
- A screen that only shows the list reads it without needing the `ETag` header again (`getHostEntries`, `HostsApi.getEntries`,
  `loadHosts`); only writers require the revision of exactly the response they read.
- The audit document `docs/ui/computer-flows-audit.md` no longer describes the lost update as open.
- A tag of the right length with the wrong bytes is now refused by a test (Go and HOSTFLOW-01), and `confirmHost`'s alias and
  short-name matching has its own cases.
- The race evidence is honest about what it is: the whole-package run fails on a pre-existing `checkptr` fatal in code this
  branch does not touch, and the CAS tests themselves pass under `-race`.

Still open: the full prepush gate; integration into `external/integration`. The backlog item is not ticked: no live server.
