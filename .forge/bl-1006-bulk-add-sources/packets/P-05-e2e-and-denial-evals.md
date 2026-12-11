# P-05 e2e-and-denial-evals

> **HELD (owner, 2026-12-08, wizard round 4 answer C): the Bulk add screen is dropped. Do not build.**

> **Update 2026-12-08 (owner decision BL-1006 D-1, custom).** The screen must NOT say "30 saved, 8 open at a time" as if the rest were out of reach. It says: saved sources open when they are needed (tracing starts, or the AI agent asks); at most 8 are open at a time; Unravis closes the one used longest ago; the AI agent can read all of them (spec REQ-010). Where this packet says "at most 8 at once" or "8 open", use that sentence.

Item folder: `.forge/bl-1006-bulk-add-sources/` (spec.md, decisions.md, context.md). Run every Eval in Git Bash from the repository root, except lines starting `powershell`.

Wave W1 (after P-04). Risk low. Touches credentials: no (uses sentinel strings, never real secrets). Release: rc.85. Covers `spec.md` REQ-001 to REQ-005, REQ-007 to REQ-012, REQ-015 to REQ-021, REQ-023 to REQ-027.

## Outcome

The named proofs: a Playwright spec that starts at the home screen and walks every state of `spec.md`, and a Go test that proves MCP, Code mode, automation and the sandbox still cannot save a list.

## Write scope

- `tools/e2e/specs/bl1006-bulk-add.spec.ts`
- `internal/clicore/cmdtree/sources_import_parity_test.go` (new)

## Must not change

Any other spec, `tools/e2e/support/*`, `tools/e2e/known-defects.json`, any non-test Go file.

## Changes

1. Spec titles start with `UIT-BL1006-NN:` (pipeline step 10 ids carry the BL id). The demo build refuses the route (`TestImportListDemoIsRefused`, `internal/server/sources_import_test.go:334`), so each test answers `POST /api/sources/import-list` and `GET /api/connections/recent` with fixtures through `page.route` (as `tools/e2e/specs/bb-charts.spec.ts` does for its routes) and the PR says MOCK; the real answers are proved in P-07. Each test is under 90 seconds:
   - `UIT-BL1006-01` from home by clicks to the screen (the click path of the PR);
   - `UIT-BL1006-02` Check sends `POST /api/sources/import-list` with `apply:false`, the saved list is unchanged afterwards (the fixture's saved list is read back through the same fixture);
   - `UIT-BL1006-03` a list with one of each status shows the table, the counts line and the dry-run limits sentence; one bad row does not stop the others;
   - `UIT-BL1006-04` Save is off after an edit until Check; Save says "Save N, skip M"; Save then Check again shows `already-saved` for all saved rows;
   - `UIT-BL1006-05` a file with a `password` key (sentinel value) is refused whole: fixed sentence with its line number, box cleared, no row shown, the sentinel nowhere;
   - `UIT-BL1006-06` after the refusal the sentinel is in no storage, no console line, no request log, no DOM text;
   - `UIT-BL1006-07` "Start from my saved connections" gives a file with names only that passes Check; two fixture connections with the same label get their ids in the file;
   - `UIT-BL1006-08` the saved-not-open sentence carries the numbers of the answer (8 open, N of 64) and says "AI agent", never "RC Agent";
   - `UIT-BL1006-09` not JSON, empty and duplicate keys are refused whole with the command line's sentences; the capacity status names the 64 limit;
   - `UIT-BL1006-10` the only mutating request of the whole flow is `POST /api/sources/import-list`;
   - `UIT-BL1006-11` a label of `<img src=x onerror=...>` in a row shows as characters and creates no element;
   - `UIT-BL1006-12` "Copy results" holds the command line's keys;
   - `UIT-BL1006-13` empty list and no saved connections;
   - `UIT-BL1006-14` loading (buttons off, text kept), 503 and 429 sentences;
   - `UIT-BL1006-15` a long list of 100 rows with 100-character labels: no sideways scroll;
   - `UIT-BL1006-16` keyboard order and focus;
   (13 to 16 run at 1440 and 390, dark and light);
   - `UIT-BL1006-17` first screen has at most 120 visible words;
   - `UIT-BL1006-18` zero serious or critical axe violations (the pattern of `tools/e2e/specs/a11y.spec.ts`);
   - `UIT-BL1006-19` the saved sentence names how a saved source is taken away (start tracing, the cross; forgetting its saved connection) and that Save can be repeated; with the fixture, after tracing starts the cross of a saved source is reachable in at most 3 clicks from home;
   - `UIT-BL1006-20` a Save aborted after it was sent shows "We could not tell whether this saved", focus is on Check, and Check then shows `already-saved` rows;
   - `UIT-BL1006-21` a double click on Save sends one apply request;
   - `UIT-BL1006-22` a 150-entry list shows "150" and "Split"; a file over 256 KiB shows its size and "Split" and sends no request.
   Screenshots go to `tools/e2e/report/ui-shots/` (pipeline step 10); a fresh reviewer reads them and writes `docs/prototypes/reviews/bl-1006-ui-r1.md` (not part of this packet's scope, named for the PR).
2. `sources_import_parity_test.go`: `TestBL1006NoImportInMCPOrCodeMode` (created here) walks `mcp.Catalog()`, `mcp.CodeCatalog()` and the declarations from `bindings.Types()` (`internal/codemode/bindings/bindings.go:63`) and fails when any tool or function name, any input key or any description contains `import-list`, `import_list`, `sources_import` or `sources.import`; asserts `clicap.Gate("sources.import", s)` is not allowed for `CLIAuto`, `MCP` and `Sandbox`; asserts `clicap.Gate("sources.import", CLIHuman)` allows without a grant. If importing `bindings` from `cmdtree` makes an import cycle, put the Code mode half in `internal/codemode/bindings/sources_import_denied_test.go` and add that path to this packet.

## Proof

Playwright JSON report path and the `go test` line in the PR; "Mock versus live data" says MOCK for these routes.

## Depends on

- P-04.
- Lane place (SHARED-RULES R1): none of its files is in a lane.

## Eval

1. `cd tools/e2e && npx playwright test specs/bl1006-bulk-add.spec.ts` exits 0.
2. `grep -c "^test('UIT-BL1006-" tools/e2e/specs/bl1006-bulk-add.spec.ts` prints 22 (one test per id from 01 to 22, no gap).
3. `node -e "let m=0,n=0;(function w(s){for(const x of s.suites||[])w(x);for(const sp of s.specs||[])for(const t of sp.tests)for(const r of t.results){n++;m=Math.max(m,r.duration)}})(require('./tools/e2e/report/results.json'));process.exit(n>=22&&m<90000?0:1)"` exits 0 (run after Eval 1: at least 22 results, the longest under 90 seconds).
4. `go test ./internal/clicore/cmdtree -run '^TestBL1006NoImportInMCPOrCodeMode$' -count=1 -v 2>&1 | grep -c '^--- PASS: '` prints 1, and `go test ./internal/clicore/cmdtree -run '^TestBL962BulkSourceImport$' -count=1` exits 0.
5. `go test ./internal/clicap -run '^(TestMatrixIsTheSpecTable|TestMCPAndSandboxNeverRunAdminOps)$' -count=1 -v 2>&1 | grep -c '^--- PASS: '` prints 2.
6. `go test ./internal/mcp -run '^(TestBindingToolsAreTheCatalog|TestSDKCatalogParity)$' -count=1 -v 2>&1 | grep -c '^--- PASS: '` prints 2.
7. `go test ./internal/capabilities -count=1` exits 0, and `git diff --name-only $BASE..HEAD -- internal/capabilities internal/clicap` prints nothing (this item adds no changing command; the `Gui` edit of the matrix was P-02's).
8. `node tools/ci/windows-risk.mjs` is clean for the new Go test (it is Windows-safe: no path separators, no shell).
9. `git diff --name-only $BASE..HEAD | grep -vxF -e tools/e2e/specs/bl1006-bulk-add.spec.ts -e internal/clicore/cmdtree/sources_import_parity_test.go | wc -l` prints 0 (`$BASE` = the `Base: <sha>` line of this packet's first commit, P-04's tip: SHARED-RULES R3).

## Parity

- CLI: `unravis sources import-list --file FILE [--yes]`.
- MCP: `no: it saves credentials-adjacent source links, an owner operation denied to MCP, Code mode and the sandbox by design (BL-962).`
- Code mode: `no: it saves credentials-adjacent source links, an owner operation denied to MCP, Code mode and the sandbox by design (BL-962).`
- Eval: Eval 4 is the proof that the denial is still enforced, with Eval 5 and 6 as the matrix and catalog pins.
