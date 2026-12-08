# BL-1007 AI-readable mark screen: plan

**Mode: detailed.** Deciding factors: it touches the key keeper and a security policy, it has a prototype gate, it needs an Opus security review before merge, and it shares files with BL-1006 (see "Cross-item edges"). Recommended options D-1 A, D-2 A, D-3 A, D-4 A, D-5 A are assumed. If the owner picks D-1 B (a UAC switch), this plan is replaced, not edited: that design needs its own spec and review.

Release target: **rc.85** (the build waits for the owner's approval of the prototype, BL-1011). The prototype P-01 can start now. rc.84 only if the approval arrives before its cut.

## Packets

| Id | Packet | Wave | Risk | Credentials or Keeper? | Depends on |
|---|---|---|---|---|---|
| P-01 | prototype-ai-readable (standalone HTML, real-data snapshot, gate, goldfish) | W0 (start now) | low | no | none |
| P-02 | keeper-read-helper (`Client.OpsMarks` inside package keeper; the audit-line test for mark and unmark) | W1 | **high** | **Keeper: yes** | prototype approval |
| P-03 | dashboard-read-route (`GET /api/keeper/ai-readable`, read only, allow-listed fields, scrubbed labels, parity row, matrix `list` cell) | W1 | **high** | **Keeper: yes** | P-02; BL-1006 P-02 (shared matrix files) |
| P-04 | web-lib-and-copy (client, command builder with strict patterns, copy, node tests) | W1 | medium | handles a security policy; builds a pasted command | P-03 (shape), prototype approval |
| P-05 | screen (chip on the cards and popover, panel, three steps, states) | W1 | medium | shows a security policy | P-04; BL-1006 P-04 (shared `ConnectionsPage.svelte`); fidelity gate |
| P-06 | e2e-and-denial-evals (Playwright spec, Go no-write-door test) | W1 | low | no | P-05 |
| P-07 | security-review (Opus; review record) | W1 | medium | **reviews the Keeper and the policy** | P-02, P-03, P-04, P-05 built on the branch; merge waits for it |
| P-08 | live-proof on the owner's PC with the real keeper (owner's own elevated terminal) | W2 | low | owner's own admin action | P-06, P-07 verdict GO, installed build |

## Dependency edges (real ones only)

```
P-01 --(owner approval, BL-1011)--> P-02 --> P-03 --> P-04 --> P-05 --> P-06
                                      \        \        \        \
                                       \--------\--------\--------\--> P-07 (Opus review of P-02..P-05) --> merge --> P-08
BL-1006 P-02 --> P-03     (matrix.go, matrix_test.go)
BL-1006 P-04 --> P-05     (ConnectionsPage.svelte)
```

### Cross-item edges (shared paths with BL-1006, `.forge/bl-1006-bulk-add-sources/plan.md`)

| Shared path | First | Then |
|---|---|---|
| `internal/clicap/matrix.go`, `internal/clicap/matrix_test.go` | BL-1006 P-02 (cell `sources.import`) | BL-1007 P-03 (cell `sources.aireadable.list`; the `mark` and `unmark` cells must not change) |
| `web/src/components/sources/ConnectionsPage.svelte` | BL-1006 P-04 (one button) | BL-1007 P-05 (a chip and a panel hook in each MongoDB row) |
| `internal/server/testdata/parity-routes.txt` | BL-1006 does not edit it | BL-1007 P-03 adds one row |
| `internal/server/routes.go`, `internal/server/routes_test.go` | BL-1006 does not edit them | BL-1007 P-03 adds the route and its table line |
| `docs/BACKLOG.md` | no packet edits it; the integrator ticks it after P-08 | same |

## Waves and write-scope collision check

- **W0:** P-01.
- **W1:** P-02, P-03, P-04, P-05, P-06 in edge order; P-07 on the finished branch.
- **W2:** P-08.

| Path | Packet |
|---|---|
| `internal/keeper/opspolicy_client.go`, `internal/keeper/opspolicy_client_test.go` | P-02 |
| `internal/server/ai_readable.go`, `internal/server/ai_readable_test.go`, `internal/server/routes.go`, `internal/server/routes_test.go`, `internal/server/testdata/parity-routes.txt`, `internal/clicap/matrix.go`, `internal/clicap/matrix_test.go` | P-03 |
| `web/src/lib/aiReadable.ts`, `web/src/lib/copy/aiReadableCopy.ts`, `web/tests/ai-readable.test.cjs` | P-04 |
| `web/src/components/sources/AiReadable*.svelte`, `web/src/components/sources/ConnectionsPage.svelte`, `web/src/components/SourcePopover.svelte` | P-05 |
| `tools/e2e/specs/bl1007-ai-readable.spec.ts`, `internal/clicore/cmdtree/sources_aireadable_door_test.go` | P-06 |
| `docs/ops/BL-1007-SECURITY-REVIEW-RESULT.md` | P-07 |

No path appears twice within BL-1007. `internal/clicore/cmdtree/sources_aireadable_test.go` is in nobody's scope (the guard test must stay untouched).

## Parity (exact text for every PR of this item's `## Parity` section)

- CLI: `unravis sources ai-readable <verb>` (exists; a person's command, run as administrator; the screen's read is its `list` verb's twin).
- MCP: `no: the mark grants an AI access, so the AI it grants must not be able to set it.`
- Code mode: `no: the mark grants an AI access, so the AI it grants must not be able to set it.` The backlog writes "no, same reason"; "same reason" is 11 characters and the PR check wants 12 or more after `no:`, so the reason is written out.
- The effect is readable through `ops_live` and `unravis ops live` (both exist; MCP and Code mode read, they never mark).

Proof the denial is enforced (exists unless marked define): the guard `TestOnlyTheCommandAndTheKeeperNameThePolicyWrites` (`internal/clicore/cmdtree/sources_aireadable_test.go:361`, must pass with the file unchanged), `TestAIReadableIsNotAnMCPToolAndTheHelpSaysWhy` (`:399`), `TestMatrixIsTheSpecTable` (`internal/clicap/matrix_test.go:277`), `TestMCPAndSandboxNeverRunAdminOps` (`:108`), `TestBindingToolsAreTheCatalog` (`internal/mcp/bindings_test.go:16`), the keeper's own `TestOpsMarkOperationsAreForAnAdministratorOnly` (`internal/keeper/opspolicy_test.go:91`), and new `TestBL1007NoAIReadableWriteDoor` (P-06) and `TestAIReadableRouteHasNoWriteMethod` (P-03). The run-time gates are two: the keeper's `opsMarkCaller` (`internal/keeper/opspolicy_ops.go:69`) and `clicap.Gate(req.Op, CLIHuman)` (`internal/clisrv/handler.go:232`).

## Live-proof steps and who does them

| Step | Who | Needs |
|---|---|---|
| 1. Install the merged build locally; the shared install with the key keeper running | builder on the owner's PC | merged branch; no tag, no release |
| 2. Open the card state from home; it must equal `unravis sources ai-readable list -o json` | owner or builder (read only) | real saved MongoDB connections |
| 3. Choose a source, database, collection and reads; copy the command | owner | his decision which source |
| 4. Open a terminal as administrator and run the command | **the owner only, in his own elevated terminal, after his own typed message** (the keeper requires it; no AI runs `mark`) | his go |
| 5. Press "I ran it"; the card shows allowed with date and change number | owner | step 4 |
| 6. Read through the agent door: `unravis ops live --source ID --op coverage -o json` answers (read only); MCP `ops_live` answers | builder | the owner's source |
| 7. Take the mark away with the same screen's `unmark` command, in his own elevated terminal | **the owner** | his go |
| 8. `unravis ops live ...` is refused with the one fixed sentence | builder | step 7 |
| 9. Record where the keeper's audit line is and that it names the SID for steps 4 and 7 (settles `UNVERIFIED` of context finding 7) | builder with the owner | read access to the keeper's log |

Everything on a real server and through Salt stays out (BL-990 and BL-991 own that, and need the owner's own message). Nothing is ticked before steps 2 to 8 pass.

## Opus security review packet (summary; full text in `packets/P-07-security-review.md`)

Scope: `Client.OpsMarks`, the new route, its allow-list and fail-closed behaviour, the handoff command builder, the guard tests staying intact, the claim that no AI door can set the mark, and what the screen says about the limits. Output: `docs/ops/BL-1007-SECURITY-REVIEW-RESULT.md`. The groomer does not do the review.
