# P-13 keeper-read-helper-and-read-route

Item folder: `.forge/bl-1007-ai-readable-mark/` (spec.md, decisions.md, context.md). Run every Eval in Git Bash from the repository root, except lines starting `powershell`. `$BASE` is the commit this packet branched from; the builder writes `Base: <sha>` in the first commit message (SHARED-RULES R3).

Wave W1-B (new, 2026-12-08), after the P-11 verdict. Risk **high**. **Touches the Keeper** (the window asks it for the list) and shows a security policy. Release: rc.85 or later. Model: Sonnet, high effort. This packet is the held P-02 and P-03 (read helper and read route) carried over, because the switch screen still needs the same honest state. The held files `P-02-keeper-read-helper.md` and `P-03-dashboard-read-route.md` hold the long text of each change; where this packet says "as held P-02" or "as held P-03", read that change there and apply it unchanged unless a line below says otherwise.

## Outcome

1. `Client.OpsMarks` inside package `keeper` (a method, because the guard test also matches the text `OpOpsMark` in other packages): reads the keeper's list, fails closed (as held P-02 changes 1 to 3), and the test that the keeper writes an audit line for `ops.mark` and `ops.unmark` (as held P-02 change 4; `TestOpsMarkAndUnmarkWriteAKeeperAuditLine`).
2. `GET /api/keeper/ai-readable` answers the saved MongoDB connections joined with the keeper's marks, allow-listed fields, scrubbed labels, `available` and `state`, fails closed, 429 rule, GET only (as held P-03 changes 1 to 5 and 7). New field: `canSwitch` (true only when this PC's layout can start the helper of P-14; false with a plain reason when it cannot, for example "no key keeper", "not Windows", "helper missing"; UNVERIFIED how P-14 reports it: P-13 defines the field as a boolean and a reason code from a closed set, P-14 fills it through one function `SwitchAvailable()` that P-13 declares and stubs to false).
3. The matrix cell `sources.aireadable.list` opens to the window (as held P-03 change 6). The `mark` and `unmark` cells are NOT touched here (P-15 decides them, after the design review).

## Write scope

- `internal/keeper/opspolicy_client.go`, `internal/keeper/opspolicy_client_test.go` (new, as held P-02)
- `internal/server/ai_readable.go`, `internal/server/ai_readable_test.go` (new, as held P-03)
- `internal/server/routes.go`, `internal/server/routes_test.go` (one line each; the route is `/api/keeper/ai-readable`, not under `/api/sources/`, because of the prefix route trap at `routes.go:207-221`)
- `internal/server/testdata/parity-routes.txt` (one added row; append-only, SHARED-RULES R1b)
- `internal/clicap/matrix.go`, `internal/clicap/matrix_test.go` (the `list` row only; lane K)
- `docs/ui/entrypoints.json` (one added line with `cli`; append-only, R1b)

## Must not change

`internal/clicore/cmdtree/sources_aireadable_test.go` (P-15 replaces its meaning with a new test and says how; until then it passes unchanged), `internal/keeper/opspolicy.go`, `opspolicy_ops.go`, `proto.go`, `auditlog.go`, the `mark` and `unmark` matrix cells, `internal/server/keeper.go` beyond a read of `h.keeper`.

## Changes

1. As held P-02 and P-03, with the field `canSwitch` and its reason code added to the route answer and to its test `TestAIReadableRouteStates`.
2. The doors for the read: the matrix row `sources.aireadable.list` keeps `MCP`, `Sandbox` and `Auto` at Deny (labels are text a person typed; the AI agent already learns its limits from the `ops_live` refusal).
3. Tests created here: `TestOpsMarksClientReadsTheList`, `TestOpsMarksClientFailsClosed`, `TestOpsMarkAndUnmarkWriteAKeeperAuditLine`, `TestAIReadableRouteJoinsMarksAndSavedConnections`, `TestAIReadableRouteFailsClosed`, `TestAIReadableRouteStates`, `TestAIReadableRouteHasNoWriteMethod`, `TestAIReadableRouteScrubsLabels`, `TestAIReadableRouteFieldsMatchTheListSchema`, `TestAIReadableRouteRateLimitAnswers429`. Note: `TestAIReadableRouteHasNoWriteMethod` is about THIS read route only; the switch is a separate route (P-15).

## Proof

Go tests with a fake keeper. Live proof in P-20 (the route shows what `unravis sources ai-readable list -o json` shows).

## Depends on

P-11 (the design verdict). Lane K (SHARED-RULES R1): `internal/clicap/matrix.go` and `matrix_test.go` go BL-1006 P-02, then this packet, then P-15, then BL-1010 P-14 and P-22 (the last two are deferred last); it starts when BL-1006 P-02 is merged and rebases first. `parity-routes.txt` and `entrypoints.json` lines are append-only. No prototype approval needed (backend only).

## Eval

1. `go test ./internal/keeper -run '^(TestOpsMarksClientReadsTheList|TestOpsMarksClientFailsClosed|TestOpsMarkAndUnmarkWriteAKeeperAuditLine)$' -count=1 -v 2>&1 | grep -c '^--- PASS: '` prints 3 (all created here).
2. `go test ./internal/server -run '^(TestAIReadableRouteJoinsMarksAndSavedConnections|TestAIReadableRouteFailsClosed|TestAIReadableRouteStates|TestAIReadableRouteHasNoWriteMethod|TestAIReadableRouteScrubsLabels|TestAIReadableRouteFieldsMatchTheListSchema|TestAIReadableRouteRateLimitAnswers429)$' -count=1 -v 2>&1 | grep -c '^--- PASS: '` prints 7 (all created here).
3. `go test ./internal/server -run '^(TestRouteTableCoversEveryRoute|TestBBRS3RoutesHaveParityEntry|TestEntrypointsCoverEverything)$' -count=1 -v 2>&1 | grep -c '^--- PASS: '` prints 3 (exist).
4. `go test ./internal/clicap ./internal/capabilities -count=1` exits 0 (`list` row `{a,a,d,d,d}`; `mark` and `unmark` rows unchanged).
5. `go test ./internal/clicore/cmdtree -run '^(TestOnlyTheCommandAndTheKeeperNameThePolicyWrites|TestAIReadableIsNotAnMCPToolAndTheHelpSaysWhy)$' -count=1 -v 2>&1 | grep -c '^--- PASS: '` prints 2, and `git diff --name-only $BASE..HEAD -- internal/clicore/cmdtree/sources_aireadable_test.go` prints nothing.
6. `grep -rn "OpOpsMark\|OpOpsUnmark\|\"ops.mark\"\|\"ops.unmark\"" internal/server` prints nothing.
7. `grep -c "time.NewTicker\|go func" internal/server/ai_readable.go` prints 0.
8. `git diff --name-only $BASE..HEAD | grep -vxF -e internal/keeper/opspolicy_client.go -e internal/keeper/opspolicy_client_test.go -e internal/server/ai_readable.go -e internal/server/ai_readable_test.go -e internal/server/routes.go -e internal/server/routes_test.go -e internal/server/testdata/parity-routes.txt -e internal/clicap/matrix.go -e internal/clicap/matrix_test.go -e docs/ui/entrypoints.json | wc -l` prints 0.
9. `node tools/completeness/check.mjs --mode pr --base $BASE --head HEAD` exits 0.

## Parity

- CLI: `unravis sources ai-readable list` (exists; the route's fields are a subset of its schema, Eval 2).
- MCP: `no: the list shows labels a person typed and the AI agent already learns what it may read from the ops_live refusal.`
- Code mode: `no: the list shows labels a person typed and the AI agent already learns what it may read from the ops_live refusal.`
