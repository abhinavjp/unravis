# Common rules for every packet (nachi 15 Dec 13:36 UTC, msg cmsg_0154i2a1DFEjyop1DCimMhQMPcj5NP9mUAXDrHrohgUa8p)

Applies to PHASE1, PHASE2 and PHASE3 packets. Confirmed by nachi: no SQL statement text to any external interface (RC Agent, ops reader, Salt, MCP, Code Mode), and none in exports or logs; the local scrubbed-text capability is opt-in and off by default. Salt trust = internal-CA Authenticode permanent, hash pin interim.

## 1. Reuse discovery (step zero of every item, before code)
Write a "Reuse map" in the PR body: 3 to 6 lines, what already does this job (file and function), reuse or why not, and what you made reusable. A PR without it is not ready. Start from these known candidates, verify each in code:
- SQL connection form, validation and sign-in: Doctor (`internal/blackbox/doctor`), Blackbox setup and wizard, Settings, saved connections (`internal/bbsaved`, `internal/bbsql/loginstore.go`, `login.go`), `cmd/unravis-blackbox` grant and enable-sql. One form component and one validation path; contextual differences only in props.
- Group and collection names: the recorder registry and catalogue are the one authority; doors derive their lists from the matrix, never keep a literal list.
- State words and their text: one state package (Phase 1 item 1); Doctor, coverage, MCP, CLI, Code Mode, UI call it.
- Scrub and untrusted marking: `internal/querytext`, `internal/secretscrub`, `internal/ops/scrub`; audit: `internal/ops/auditlog`, `mcpaudit`; help and parity gates; ceilings and budgets in `bbsql`.
- Also look at in-flight work: `gh pr list`, branches `claude/rc92-status-proto`, open PRs touching the same files, the Backlog and CI threads (ask the coordinator).
Reuse means one implementation per responsibility. Do not add an abstraction without a second real user. Keep security boundaries (for example Keeper, admin-only SQL files) even when code is shared.

## 2. Complete capability, not a slice
Each parent requirement gets one backlog item with a child list (each child PR). The parent stays `[ ]` until the matrix row for that collection computes `investigation-ready` and its journey test passes. A merged child PR is a milestone, and early verified increments may ship, but never mark the parent done on a child. Before building, list the failure states (disabled, no permission, service down, stale, empty but healthy, clumsy input, first-time user) and the screens, doors and consumers touched; build or schedule each in the same parent.

## 3. Enforceable mechanisms (add to the matrix check, deterministic, seconds)
- No door keeps its own literal list of group or collection names outside the registry or the generated matrix (lint over `internal/` and `tools/salt`).
- State words exist only in the state package (lint for the eight words and the old coverage words as string literals elsewhere).
- A change to a collector, group, kind, door or doctor check must change its matrix row or the check fails.
- Statement-text sentinel test: run a fixture with query text ON and a sentinel statement through every writer and reader: app log, diagnostics log, ops audit, MCP audit, case export, snapshot, support bundle, pull plan, Salt output, ops reader, MCP, Code Mode, charts. The sentinel and its hash pairing must appear in none (local opt-in reveal excepted, and itself tested for audit without text).
- Reuse map present in the PR body (check-parity-answer style) for product-code PRs of this program.
Wire these through the factory loop thread via the coordinator; do not redesign the factory, add checks to the existing gate and release check.

## 4. Review and evidence
Fresh-context adversarial Goldfish reviewer per material PR, with the brief "what SHOULD exist here that is missing", not only "what was built". Verify rendered journeys (Playwright on real screens, newbie and clumsy-user perspectives for UI), CLI contract tests, MCP and Code Mode tests. Separate verified facts from assumptions in the PR. Reuse evidence when inputs hash-match. No new heavy process.

## 5. Persistence
Add the rules of sections 1 to 3 to CLAUDE.md (one short bullet each, with owner id) and to the factory done checklist in the same PR as item 7 of Phase 2, so future work inherits them.
