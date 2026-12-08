# P-18 switch-browser-denial-and-parity-tests

Item folder: `.forge/bl-1007-ai-readable-mark/` (spec.md, decisions.md, context.md). Run every Eval in Git Bash from the repository root, except lines starting `powershell`. `$BASE` is the commit this packet branched from; the builder writes `Base: <sha>` in the first commit message (SHARED-RULES R3).

Wave W1-B (new, 2026-12-08), after P-17. Risk low (tests only). Touches credentials: no. Release: rc.85 or later. Model: Sonnet, medium effort. Replaces the held P-06 (the browser and denial tests of the A design).

## Outcome

Tests that prove the switch screen end to end with fakes, and that the AI cannot press it, in the three doors: a Playwright spec UIT-BL1007B-01 to 14 (each title starts with its id, under 90 seconds) that answers `GET /api/keeper/ai-readable` and `POST /api/keeper/ai-readable/switch` with fixtures through `page.route` (the demo build refuses the routes; the PR says MOCK; the real answers are proved in P-20), and Go tests for the denial and the parity of the three doors.

## Write scope

- `tools/e2e/specs/bl1007-ai-readable-switch.spec.ts` (new)
- `internal/clicore/cmdtree/sources_aireadable_switch_door_test.go` (new)

## Must not change

Any non-test file; `internal/clicore/cmdtree/sources_aireadable_guard_test.go` (P-15, read only).

## Changes

1. Playwright, at 1440 and 390, dark and light: UIT-BL1007B-01 reached by clicks from home; -02 each state chip (allowed, stale, orphan, none); -03 the states of the spec (no keeper, stopped, unreadable, none, 64 allowed, demo, 429); -04 the press shows the wait state, then the result; -05 the prompt cancelled leaves the row unchanged; -06 not an administrator shows its sentence; -07 take this away; -08 a bad name gives no press and its message; -09 a label of `<img src=x onerror=...>` shows as text; -10 at most 3 GETs and at most 1 POST per press in the flow; -11 keyboard order and Esc and focus return; -12 first screen at most 120 words; -13 zero serious or critical axe violations; -14 the use-settings warning for an allowed connection and no warning for an unallowed one.
2. Go: `TestBL1007BNoAIDoorCanPressTheSwitch` (walks `mcp.Catalog()`, `mcp.CodeCatalog()`, `bindings.Types()`: no name or input key matches `aireadable`, `ai_readable`, `ai-readable` or the whole words `mark` or `unmark`; "marker", "markers", "marked" pass), `TestBL1007BMatrixDeniesTheSwitchToEveryAIDoor` (the switch row is false for MCP, Sandbox and CLIAuto), `TestBL1007BSwitchRouteIsNotInTheMCPOrCodeCatalogs`, `TestBL1007BCLIAndRouteAgreeOnTheFields` (every field of the route answer is a field of the CLI list schema).
3. A mocked-keeper test of the full press: `TestBL1007BPressThroughTheRouteReachesTheKeeperOnce` (fake starter, fake keeper: one `ops.mark` per press, none for a refused value).

## Proof

All tests pass. They use fakes; the real prompt and keeper are proved in P-20.

## Depends on

P-17 (the screen). P-19 reads the result.

## Eval

1. `cd tools/e2e && npx playwright test specs/bl1007-ai-readable-switch.spec.ts` exits 0 and `grep -c "UIT-BL1007B-" specs/bl1007-ai-readable-switch.spec.ts` is at least 14 (run from `tools/e2e`; both created here).
2. `go test ./internal/clicore/cmdtree -run '^(TestBL1007BNoAIDoorCanPressTheSwitch|TestBL1007BMatrixDeniesTheSwitchToEveryAIDoor|TestBL1007BSwitchRouteIsNotInTheMCPOrCodeCatalogs|TestBL1007BCLIAndRouteAgreeOnTheFields|TestBL1007BPressThroughTheRouteReachesTheKeeperOnce)$' -count=1 -v 2>&1 | grep -c '^--- PASS: '` prints 5 (all created here; a test that cannot reach the server package from `cmdtree` may live in `internal/server`, the PR says where).
3. `grep -c 'markers' internal/clicore/cmdtree/sources_aireadable_switch_door_test.go` is at least 1 (the whole-word case).
4. `git diff --name-only $BASE..HEAD | grep -vxF -e tools/e2e/specs/bl1007-ai-readable-switch.spec.ts -e internal/clicore/cmdtree/sources_aireadable_switch_door_test.go | wc -l` prints 0.
5. `node tools/completeness/check.mjs --mode pr --base $BASE --head HEAD` exits 0.

## Parity

- CLI: `unravis sources ai-readable mark|unmark|list` (exist; Eval 2 `TestBL1007BCLIAndRouteAgreeOnTheFields`).
- MCP: `no: the switch grants an AI access, so the AI it grants must not be able to press it.` Proof: Eval 2.
- Code mode: `no: the switch grants an AI access, so the AI it grants must not be able to press it.` Proof: Eval 2.
