# P-06 e2e-and-denial-evals

> **HELD 2026-12-08 (owner answered BL-1007 D-1 B).** This packet was written for the A design (a prepared command, no switch in the window). It is superseded by the B plan (P-10 to P-20) and is NOT built. It stays here for reference: P-10 decides what carries over, and P-13 and P-16 carry over the read helper, the read route and the web library. It has no place in the dependency graph.

Item folder: `.forge/bl-1007-ai-readable-mark/` (spec.md, decisions.md, context.md). Run every Eval in Git Bash from the repository root, except lines starting `powershell`.

Wave W1, after P-05. Release: rc.85. Risk low. Tests only; no product code. Proves the screen by clicks from home and proves the denial is still enforced. Covers `spec.md` REQ-001 to REQ-007, REQ-010, REQ-013, REQ-014, REQ-018 to REQ-020, REQ-022, REQ-024 and REQ-025 (the Playwright part).

## Outcome

A Playwright spec that starts at home and walks the whole flow with fixtures, plus a Go test that fails if any door that could write the mark appears.

## Write scope

- `tools/e2e/specs/bl1007-ai-readable.spec.ts` (new; titles start `UIT-BL1007-01` to `UIT-BL1007-19`)
- `internal/clicore/cmdtree/sources_aireadable_door_test.go` (new; `TestBL1007NoAIReadableWriteDoor`, `TestBL1007MarkWordScanIsWholeWord`)

## Must not change

`internal/clicore/cmdtree/sources_aireadable_test.go` (the guard stays untouched), product code, other specs, `tools/e2e/support/*`, `tools/e2e/known-defects.json`.

## Changes

1. Playwright, each test starting at home and using only clicks (REQ-001). The demo build has no key keeper, so each test answers `GET /api/keeper/ai-readable` and `GET /api/connections/recent` with fixtures through `page.route` (as `tools/e2e/specs/bb-charts.spec.ts` does for its routes); fixtures are built from the approved prototype's snapshot with names only; the PR says MOCK and the real answers are proved in P-08. The test style is `test('UIT-BL1007-NN: ...', async ({ page }) => {`:
   - `UIT-BL1007-01` reaches the row and the panel by clicks.
   - `UIT-BL1007-02` states: not allowed, allowed (database.collection, reads, date, change number), out of date ("AI blocked: allow again" with its help), allowed but the saved connection is gone.
   - `UIT-BL1007-03` no key keeper, key keeper stopped, stored list unreadable, no connections, none allowed, 64 allowed, and the wait sentence for a `429`.
   - `UIT-BL1007-04` the one first-screen sentence, and the limits behind "More".
   - `UIT-BL1007-05` the chip with icon and words on the row and in the popover.
   - `UIT-BL1007-06` the audit line sentence after a change.
   - `UIT-BL1007-07` three steps, copy, "I ran it", "Still not allowed", "Copy N commands", the empty-box messages.
   - `UIT-BL1007-08` the whole flow sends no request other than GETs (assert from the recorded requests).
   - `UIT-BL1007-09` a label of `<img src=x onerror=...>` shows as text.
   - `UIT-BL1007-10` at most 3 GETs of `/api/keeper/ai-readable` in the flow; a second one inside 5 seconds answered `429` with `Retry-After: 5` shows the wait sentence.
   - `UIT-BL1007-11` to `-14` states, 30 rows, long label, keyboard, Esc, focus return, at 1440 and 390, dark and light.
   - `UIT-BL1007-15` first-screen words at most 120.
   - `UIT-BL1007-16` zero serious or critical axe violations (the pattern of `tools/e2e/specs/a11y.spec.ts`).
   - `UIT-BL1007-17` Use settings on an allowed saved connection shows the warning before Save, and on a connection that is not allowed shows none (REQ-022).
   - `UIT-BL1007-18` "Take this away" shows the take-away command in three steps and the row shows "Allowed N days ago" (REQ-024).
   - `UIT-BL1007-19` with the clipboard denied the command stays visible and selected and the screen says "Copy it by hand" (REQ-025).
2. `TestBL1007NoAIReadableWriteDoor` (package cmdtree, which the guard allows to name the operations): walks `mcp.Catalog()` (`internal/mcp/schema.go:41`), `mcp.CodeCatalog()` (`internal/mcp/codetools.go:55`) and the generated declaration text `bindings.Types().DTS` (`internal/codemode/bindings/bindings.go:63`; `tsgen.Result` has the field `DTS`, `internal/codemode/tsgen/tsgen.go:63`).
   - Tool names, function names (the declaration text with comment lines removed) and input-schema keys: fail on `aireadable`, `ai_readable`, `ai-readable`, or the whole word `mark` or `unmark` (regexp `(?i)\b(un)?mark\b`).
   - Descriptions and comments: fail only on `ops.mark`, `ops.unmark`, `sources.aireadable` and `ai-readable mark|unmark`, because the existing `ops_live` description says "marked AI-readable" (`internal/mcp/ops.go:702`) and `internal/mcp/blackbox.go` says "marker".
   - Asserts `clicap.Gate` is false for `sources.aireadable.mark` and `sources.aireadable.unmark` on GUI, CLIAuto, MCP and Sandbox and true for CLIHuman.
   - Scans every non-test Go file under `internal/server`, `internal/mcp`, `internal/clisrv`, `internal/codemode` for calls named `Mark(` or `Unmark(` on a keeper client and fails on any (the one read helper `OpsMarks(` is allowed by exact name).
   `TestBL1007MarkWordScanIsWholeWord` runs the same word function on the strings "marker", "markers", "marked AI-readable status" (the word `marked` is not `mark`) and "deadlock markers" (all must pass) and on "mark", "Mark this" and "unmark" (all must be hits).

## Proof

The spec passes on the fixtures; the Go tests pass and `TestBL1007NoAIReadableWriteDoor` fails when a deliberately added `Mark(` call is put in a scratch copy (the packet's builder shows that red run once in the PR, then removes it).

## Depends on

P-05 built (and with it P-09). Lane place (SHARED-RULES R1): none of its files is in a lane (`tools/e2e/specs/` gets a new file with its own name).

## Eval

1. `cd tools/e2e && npx playwright test specs/bl1007-ai-readable.spec.ts` exits 0.
2. `grep -c "^test('UIT-BL1007-" tools/e2e/specs/bl1007-ai-readable.spec.ts` prints 19 (one test per id from 01 to 19, no gap).
3. `node -e "let m=0,n=0;(function w(s){for(const x of s.suites||[])w(x);for(const sp of s.specs||[])for(const t of sp.tests)for(const r of t.results){n++;m=Math.max(m,r.duration)}})(require('./tools/e2e/report/results.json'));process.exit(n>=19&&m<90000?0:1)"` exits 0 (run after Eval 1: at least 19 results, the longest under 90 seconds).
4. `go test ./internal/clicore/cmdtree -run '^(TestBL1007NoAIReadableWriteDoor|TestBL1007MarkWordScanIsWholeWord|TestOnlyTheCommandAndTheKeeperNameThePolicyWrites|TestAIReadableIsNotAnMCPToolAndTheHelpSaysWhy)$' -count=1 -v 2>&1 | grep -c '^--- PASS: '` prints 4 (two are created here, two exist).
5. `go test ./internal/clicap -run '^(TestMatrixIsTheSpecTable|TestMCPAndSandboxNeverRunAdminOps)$' -count=1 -v 2>&1 | grep -c '^--- PASS: '` prints 2, `go test ./internal/mcp -run '^(TestBindingToolsAreTheCatalog|TestSDKCatalogParity)$' -count=1 -v 2>&1 | grep -c '^--- PASS: '` prints 2, and `go test ./internal/capabilities -count=1` exits 0.
6. `git diff --name-only $BASE..HEAD -- internal/clicore/cmdtree/sources_aireadable_test.go internal/capabilities internal/clicap` prints nothing (the guard file is untouched; this item never edits the drift set at `internal/capabilities/drift_test.go:407` and never states how many commands change something, which BL-1010 P-14 owns).
7. `go test ./internal/server -run '^TestAIReadableRouteHasNoWriteMethod$' -count=1 -v 2>&1 | grep -c '^--- PASS: '` prints 1 (the route denies writes).
8. `node tools/ci/windows-risk.mjs` is clean for the new Go test.
9. `git diff --name-only $BASE..HEAD | grep -vxF -e tools/e2e/specs/bl1007-ai-readable.spec.ts -e internal/clicore/cmdtree/sources_aireadable_door_test.go | wc -l` prints 0 (`$BASE` = the `Base: <sha>` line of this packet's first commit, P-05's tip: SHARED-RULES R3).

## Parity

- CLI: `unravis sources ai-readable <verb>` (exists).
- MCP: `no: the mark grants an AI access, so the AI it grants must not be able to set it.`
- Code mode: `no: the mark grants an AI access, so the AI it grants must not be able to set it.`
- Eval: Eval 4 is the proof the denial is enforced: `TestBL1007NoAIReadableWriteDoor` and the existing guards.
