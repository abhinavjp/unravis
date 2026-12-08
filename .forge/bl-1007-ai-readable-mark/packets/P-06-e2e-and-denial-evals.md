# P-06 e2e-and-denial-evals

Wave W1, after P-05. Risk low. Tests only; no product code. Proves the screen by clicks from home and proves the denial is still enforced.

## Outcome

A Playwright spec that starts at home and walks the whole flow with a fake keeper, plus a Go test that fails if any door that could write the mark appears.

## Write scope

- `tools/e2e/specs/bl1007-ai-readable.spec.ts` (new; titles start `UIT-BL1007-01` to `UIT-BL1007-16`)
- `internal/clicore/cmdtree/sources_aireadable_door_test.go` (new; `TestBL1007NoAIReadableWriteDoor`)

## Must not change

`internal/clicore/cmdtree/sources_aireadable_test.go` (the guard stays untouched), product code, other specs.

## Changes

1. Playwright, each test starting at home and using only clicks (REQ-001):
   - `UIT-BL1007-01` reaches the card and the panel by clicks.
   - `UIT-BL1007-02` states: not allowed, allowed (database.collection, reads, date, change number), stale, orphan.
   - `UIT-BL1007-03` no keeper, keeper stopped, unreadable, no connections, none marked, 64 marked.
   - `UIT-BL1007-04` the "what the agent can read" block and its limits.
   - `UIT-BL1007-05` the chip with icon and words on the card and in the popover.
   - `UIT-BL1007-06` the audit line sentence after a change.
   - `UIT-BL1007-07` three steps, copy, "I ran it", "Still not allowed", "Copy N commands".
   - `UIT-BL1007-08` the whole flow sends no request other than GETs (assert from the recorded requests).
   - `UIT-BL1007-09` a label of `<img src=x onerror=...>` shows as text.
   - `UIT-BL1007-10` at most 3 GETs of `/api/keeper/ai-readable` in the flow.
   - `UIT-BL1007-11` to `-14` states, 30 rows, long label, keyboard, Esc, focus return, at 1440 and 390, dark and light.
   - `UIT-BL1007-15` first-screen words at most 120.
   - `UIT-BL1007-16` zero serious or critical axe violations.
   The spec fakes the route with fixtures built from the approved prototype's snapshot; no real keeper, no customer data, no secret.
2. `TestBL1007NoAIReadableWriteDoor` (package cmdtree, which the guard allows to name the operations): walks `mcp.Catalog()`, `mcp.CodeCatalog()` and `bindings.Types()` for the words `aireadable`, `ai_readable`, `ai-readable` and `mark` and fails on any hit; asserts `clicap.Gate` is false for `sources.aireadable.mark` and `sources.aireadable.unmark` on GUI, CLIAuto, MCP and Sandbox and true for CLIHuman; scans every non-test Go file under `internal/server`, `internal/mcp`, `internal/clisrv`, `internal/codemode` for calls named `Mark(` or `Unmark(` on a keeper client and fails on any (the one read helper `OpsMarks(` is allowed by exact name).
   Names found by grep: `mcp.Catalog()` (`internal/mcp/schema.go:41`), `mcp.CodeCatalog()` (`internal/mcp/codetools.go:55`), and `bindings.Types()` returning `(tsgen.Result, error)` (`internal/codemode/bindings/bindings.go:63`), so the test searches the generated type text in the result. UNVERIFIED: the field of `tsgen.Result` that holds the text (`grep -n "type Result" internal/codemode/tsgen` before writing).

## Proof

The spec passes on the fixtures; the Go test passes and fails when a deliberately added `Mark(` call is put in a scratch copy (the packet's builder shows that red run once in the PR, then removes it).

## Depends on

P-05 built.

## Eval

1. `powershell -File tools/e2e/run-e2e.ps1 -Only UIT-BL1007` exits 0 (all sixteen tests; each under 90 seconds).
2. `go test ./internal/clicore/cmdtree -run "TestBL1007NoAIReadableWriteDoor|TestOnlyTheCommandAndTheKeeperNameThePolicyWrites|TestAIReadableIsNotAnMCPToolAndTheHelpSaysWhy" -count=1` exits 0.
3. `go test ./internal/clicap ./internal/mcp ./internal/capabilities -count=1` exits 0 (`TestMatrixIsTheSpecTable`, `TestMCPAndSandboxNeverRunAdminOps`, `TestBindingToolsAreTheCatalog`, and the drift set of six changing commands at `drift_test.go:407`).
4. `grep -c "^test(.*UIT-BL1007-" tools/e2e/specs/bl1007-ai-readable.spec.ts` prints at least 16 (UNVERIFIED: the spec files' `test(` style; grep one existing spec and match it).
5. `git diff --name-only origin/develop -- internal/clicore/cmdtree/sources_aireadable_test.go` prints nothing.
6. `go test ./internal/server -run "TestAIReadableRouteHasNoWriteMethod" -count=1` exits 0 (the route denies writes).

## Parity

- CLI: `unravis sources ai-readable <verb>` (exists).
- MCP: `no: the mark grants an AI access, so the AI it grants must not be able to set it.`
- Code mode: `no: the mark grants an AI access, so the AI it grants must not be able to set it.`
- Eval: item 2 is the proof the denial is enforced: `TestBL1007NoAIReadableWriteDoor` and the existing guards.
