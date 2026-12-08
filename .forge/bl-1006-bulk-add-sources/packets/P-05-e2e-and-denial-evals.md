# P-05 e2e-and-denial-evals

Wave W1 (after P-04). Risk low. Touches credentials: no (uses sentinel strings, never real secrets). Targets rc.85.

## Outcome

The named proofs: a Playwright spec that starts at the home screen and walks every state of `spec.md`, and a Go test that proves MCP, Code mode, automation and the sandbox still cannot save a list.

## Write scope

- `tools/e2e/specs/bl1006-bulk-add.spec.ts`
- `internal/clicore/cmdtree/sources_import_parity_test.go` (new)

## Must not change

Any other spec, `tools/e2e/support/*`, `tools/e2e/known-defects.json`, any non-test Go file.

## Changes

1. Spec titles start with `UIT-BL1006-NN:` (pipeline step 10 ids, and the BL id as the brief asks). Tests, each under 90 seconds against the demo exe with a fixture of saved connections:
   - `UIT-BL1006-01` from home by clicks to the screen (the click path of the PR);
   - `UIT-BL1006-02` Check sends `POST /api/sources/import-list` with `apply:false`, the saved list is unchanged afterwards (read through the existing routes);
   - `UIT-BL1006-03` a list with one of each status shows the table, the counts line and the dry-run limits sentence; one bad row does not stop the others;
   - `UIT-BL1006-04` Save is off after an edit until Check; Save says "Save N, skip M"; Save then Check again shows `already-saved` for all saved rows;
   - `UIT-BL1006-05` a file with a `password` key (sentinel value) is refused whole: fixed sentence, box cleared, no row shown;
   - `UIT-BL1006-06` after the refusal the sentinel is in no storage, no console line, no request log, no DOM text;
   - `UIT-BL1006-07` "Start from my saved connections" gives a file with names only that passes Check;
   - `UIT-BL1006-08` the saved-not-open sentence carries the numbers of the answer (8 open, N of 64);
   - `UIT-BL1006-09` over 100 entries and over 256 KiB refused whole with a plain sentence; capacity status names the 64 limit;
   - `UIT-BL1006-10` the only mutating request of the whole flow is `POST /api/sources/import-list`;
   - `UIT-BL1006-12` "Copy results" holds the CLI's keys;
   - `UIT-BL1006-13` to `-16` empty and no-connections, loading, 503 and 429, long list of 100, keyboard order and focus, at 1440 and 390, dark and light;
   - `UIT-BL1006-17` first screen has at most 120 visible words;
   - `UIT-BL1006-18` zero serious or critical axe violations.
   Screenshots go to `tools/e2e/report/ui-shots/` (pipeline step 10); a fresh reviewer reads them and writes `docs/prototypes/reviews/bl-1006-ui-r1.md` (not part of this packet's scope, named for the PR).
2. `sources_import_parity_test.go`: `TestBL1006NoImportInMCPOrCodeMode` walks `mcp.Catalog()`, `mcp.CodeCatalog()` and the declarations from `bindings.Types()` (`internal/codemode/bindings/bindings.go:63`) and fails when any name or description contains `import-list`, `import_list`, `sources_import` or `sources.import`; asserts `clicap.Gate("sources.import", s)` is not allowed for `CLIAuto`, `MCP` and `Sandbox`; asserts `clicap.Gate("sources.import", CLIHuman)` allows without a grant. If importing `bindings` from `cmdtree` makes an import cycle, put the Code mode half in `internal/codemode/bindings/sources_import_denied_test.go` and add that path to this packet.

## Proof

Playwright JSON report path and the `go test` line in the PR; "Mock versus live data" says MOCK for these routes where the demo answers them.

## Depends on

P-04.

## Eval

1. `powershell -File tools/e2e/run-e2e.ps1 -Only UIT-BL1006` exits 0; `grep -c "UIT-BL1006-" tools/e2e/specs/bl1006-bulk-add.spec.ts` is at least 16; each test is under 90 seconds in `tools/e2e/report/results.json`.
2. `go test ./internal/clicore/cmdtree -run "TestBL1006NoImportInMCPOrCodeMode|TestBL962BulkSourceImport" -count=1` passes.
3. `go test ./internal/clicap -run "TestMatrixIsTheSpecTable|TestMCPAndSandboxNeverRunAdminOps" -count=1` passes.
4. `go test ./internal/mcp -run "TestBindingToolsAreTheCatalog|TestSDKCatalogParity" -count=1` passes (still 33 tools).
5. `go test ./internal/capabilities -run "TestCommandsThatChangeSomething|Drift" -count=1` passes (UNVERIFIED test name: the set check is at `internal/capabilities/drift_test.go:407`; run the whole package `go test ./internal/capabilities -count=1` if the name does not match).
6. `node tools/ci/windows-risk.mjs` is clean for the new Go test (it is Windows-safe: no path separators, no shell).
7. `git diff --name-only origin/develop -- internal/clicap/matrix.go` shows the one `Gui` edit of P-02 and no other change.

## Parity

- CLI: `unravis sources import-list --file FILE [--yes]`.
- MCP: `no: it saves credentials-adjacent source links, an owner operation denied to MCP, Code mode and the sandbox by design (BL-962).`
- Code mode: `no: it saves credentials-adjacent source links, an owner operation denied to MCP, Code mode and the sandbox by design (BL-962).`
- Eval: Eval 2 is the proof that the denial is still enforced, with Eval 3 and 4 as the matrix and catalog pins.
