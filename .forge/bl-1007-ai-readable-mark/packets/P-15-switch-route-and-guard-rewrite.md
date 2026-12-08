# P-15 switch-route-and-guard-rewrite

Item folder: `.forge/bl-1007-ai-readable-mark/` (spec.md, decisions.md, context.md). Run every Eval in Git Bash from the repository root, except lines starting `powershell`. `$BASE` is the commit this packet branched from; the builder writes `Base: <sha>` in the first commit message (SHARED-RULES R3).

Wave W1-B (new, 2026-12-08), after P-13 and P-14. Risk **high**. **Touches the Keeper policy path** and replaces a guard test. Release: rc.85 or later. Model: Sonnet, high effort; every line of the guard rewrite is read by the Opus code review P-19.

## Outcome

1. A window route that presses the switch: `POST /api/keeper/ai-readable/switch` (UNVERIFIED name; P-10 fixes it), body `{id, action: "allow"|"take-away", database, collection, reads[]}`. It validates with `aireadable.Validate` (P-14), refuses a second press while one is running (409, fixed body), starts the helper through P-14's starter, waits for the answer, and answers one outcome word from the closed set of P-14 plus the new change number. It is behind the dashboard session token like every route, and answers 405 to any other method.
2. The guard test that today forbids any door in the window (`TestOnlyTheCommandAndTheKeeperNameThePolicyWrites`, `internal/clicore/cmdtree/sources_aireadable_test.go:361`) is REPLACED, not deleted, by a stricter one that still fails when a new door appears: exactly one file (the switch route) may reach the helper starter; no MCP tool, Code mode function, automation grant or sandbox binding may; and the keeper operation names still appear only in the keeper, the command package and the helper's own package. The old test file's other test (`TestAIReadableIsNotAnMCPToolAndTheHelpSaysWhy`, `:399`) stays unchanged.
3. The matrix: the cells of `sources.aireadable.mark` and `unmark` get the window (`Gui`) cell opened ONLY if P-10 and P-11 say the window is a legal caller of the helper; otherwise a new row `sources.aireadable.switch` is added with `Gui` allow and everything else deny, and the `mark` and `unmark` rows stay `{d,a,d,d,d}`. The builder follows the spec; the golden `TestMatrixIsTheSpecTable` (`internal/clicap/matrix_test.go:277`) is changed by exactly the rows the spec names.

## Write scope

- `internal/server/ai_readable_switch.go`, `internal/server/ai_readable_switch_test.go` (new)
- `internal/server/routes.go`, `internal/server/routes_test.go` (one line each)
- `internal/server/testdata/parity-routes.txt` (one added row; append-only, R1b)
- `docs/ui/entrypoints.json` (one added line; append-only, R1b)
- `internal/clicap/matrix.go`, `internal/clicap/matrix_test.go` (lane K; only the rows the spec names)
- `internal/clicore/cmdtree/sources_aireadable_guard_test.go` (new: the replacement guard)
- `internal/clicore/cmdtree/sources_aireadable_test.go` (ONLY the one test function `TestOnlyTheCommandAndTheKeeperNameThePolicyWrites` is removed from here, in the same commit that adds the new guard; every other line stays; the Opus review reads this diff first)

## Must not change

`TestAIReadableIsNotAnMCPToolAndTheHelpSaysWhy`, `internal/keeper/*`, `internal/aireadable/*` (read only), `internal/mcp/*` (no tool is added), `internal/codemode/*`.

## Changes

1. The route handler: validates; checks `SwitchAvailable()`; a package-level one-at-a-time lock; calls the starter with the validated values; maps the outcome; never returns the keeper's text; never logs a database, collection or read name. The press is rate-limited like the read route (one per 5 seconds from the same window; a test uses a fake clock, no sleeps).
2. Replay: if P-10 chose a one-time token, the route issues it on the read route's answer and checks it here; otherwise this item is empty and the Eval says "no token" (decided by P-10; UNVERIFIED).
3. The replacement guard `TestSwitchHasExactlyOneWindowDoor`: walks Go files under `internal` and `cmd`; fails if any file other than `internal/server/ai_readable_switch.go` and `internal/aireadable/` imports `internal/aireadable` or names the starter; fails if `mcp.Catalog()`, `mcp.CodeCatalog()` or `bindings.Types()` holds a name matching `aireadable`, `ai_readable`, `ai-readable` or the whole words `mark` or `unmark` (as the held `TestBL1007NoAIReadableWriteDoor`); asserts `clicap.Gate` is false for the switch row on MCP, Sandbox and CLIAuto; a scanned-file floor of 200, and a case string `markers` that must pass.
4. Tests created here: `TestSwitchRouteAcceptsPostOnly`, `TestSwitchRouteRefusesBadValuesBeforeStarting`, `TestSwitchRouteRefusesASecondPressWhileOneRuns`, `TestSwitchRouteMapsEveryOutcomeToAFixedAnswer`, `TestSwitchRouteNeverReturnsKeeperText`, `TestSwitchRouteIsRateLimited`, `TestSwitchHasExactlyOneWindowDoor`, `TestSwitchGuardFailsWhenAnotherFileStartsTheHelper` (writes a temp file in a copy of the tree and expects the guard to fail), and the changed matrix golden.

## Proof

Go tests with a fake starter. The real press is P-20.

## Depends on

P-13 (the route shape and `canSwitch`; lane K after it) and P-14 (the starter). P-11 (via both). Lane K: BL-1006 P-02, P-13, then this packet, then BL-1010 P-14 and P-22 (deferred last). `parity-routes.txt` and `entrypoints.json` lines are append-only.

## Eval

1. `go test ./internal/server -run '^(TestSwitchRouteAcceptsPostOnly|TestSwitchRouteRefusesBadValuesBeforeStarting|TestSwitchRouteRefusesASecondPressWhileOneRuns|TestSwitchRouteMapsEveryOutcomeToAFixedAnswer|TestSwitchRouteNeverReturnsKeeperText|TestSwitchRouteIsRateLimited)$' -count=1 -v 2>&1 | grep -c '^--- PASS: '` prints 6 (all created here).
2. `go test ./internal/clicore/cmdtree -run '^(TestSwitchHasExactlyOneWindowDoor|TestSwitchGuardFailsWhenAnotherFileStartsTheHelper|TestAIReadableIsNotAnMCPToolAndTheHelpSaysWhy)$' -count=1 -v 2>&1 | grep -c '^--- PASS: '` prints 3 (two created here, one exists unchanged).
3. `grep -c 'func TestOnlyTheCommandAndTheKeeperNameThePolicyWrites' internal/clicore/cmdtree/sources_aireadable_test.go` prints 0 and `git diff $BASE..HEAD -- internal/clicore/cmdtree/sources_aireadable_test.go | grep -c '^[-+][^-+]'` is at most the length of that one function (the Opus review confirms nothing else changed).
4. `go test ./internal/clicap ./internal/capabilities -count=1` exits 0 (the golden changes by exactly the spec's rows).
5. `go test ./internal/server -run '^(TestRouteTableCoversEveryRoute|TestBBRS3RoutesHaveParityEntry|TestEntrypointsCoverEverything)$' -count=1 -v 2>&1 | grep -c '^--- PASS: '` prints 3.
6. `go test ./internal/mcp -run 'TestBindingToolsAreTheCatalog|TestMCPAndSandboxNeverRunAdminOps' -count=1 -v 2>&1 | grep -c '^--- PASS: '` prints 2 (exist).
7. `git diff --name-only $BASE..HEAD | grep -vxF -e internal/server/ai_readable_switch.go -e internal/server/ai_readable_switch_test.go -e internal/server/routes.go -e internal/server/routes_test.go -e internal/server/testdata/parity-routes.txt -e docs/ui/entrypoints.json -e internal/clicap/matrix.go -e internal/clicap/matrix_test.go -e internal/clicore/cmdtree/sources_aireadable_guard_test.go -e internal/clicore/cmdtree/sources_aireadable_test.go | wc -l` prints 0.
8. `node tools/ci/check-parity-answer.mjs --base $BASE --pr-body-file <the PR body file>` exits 0.
9. `node tools/completeness/check.mjs --mode pr --base $BASE --head HEAD` exits 0.

## Parity

- CLI: `unravis sources ai-readable mark|unmark` (exist; the route runs the helper that makes the same keeper call).
- MCP: `no: the switch grants an AI access, so the AI it grants must not be able to press it.`
- Code mode: `no: the switch grants an AI access, so the AI it grants must not be able to press it.`
- Proof the denial is enforced: Eval 2 (`TestSwitchHasExactlyOneWindowDoor`), Eval 6 and the matrix golden in Eval 4.
