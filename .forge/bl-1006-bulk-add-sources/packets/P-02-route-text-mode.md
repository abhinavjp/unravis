# P-02 route-text-mode

Wave W1. Risk **high** (credential rule). Touches credentials: YES, so review packet P-06 covers it. Targets rc.85.

## Outcome

The existing route `POST /api/sources/import-list` also accepts the raw text of a list file, runs the one `sourcelist.Parse` on the server (so the whole-file refusal on a secret-like field is the same code as the CLI's), and answers per row exactly as it does for entries. The audit line names its door. The matrix `Gui` cell for `sources.import` says Allow. The CLI path is unchanged.

## Write scope

- `internal/server/sources_import.go`
- `internal/server/sources_import_text_test.go` (new)
- `internal/clisrv/sources_import.go` (one header on the in-process POST)
- `internal/clisrv/sources_import_test.go` (append one test)
- `internal/clicap/matrix.go` (cell `sources.import`: `Gui: Allow`)
- `internal/clicap/matrix_test.go` (golden line `"sources.import": {a, a, d, d, d}`, line 295)

## Must not change

The statuses and their texts; `importListResult` and `importListAnswer` fields; the 100-entry, 256 KiB, 64-link, 40-connection and 8-open numbers; `planImport`; `AddNoEvict`; the `Auto`, `MCP` and `Sandbox` cells; the CLI's own parse (`internal/clicore/cmdtree/sources_import.go`); `internal/server/testdata/parity-routes.txt` (the route keeps its one `cli sources.import` row); `internal/sourcelist/*` (read only: the rule is reused, not edited).

## Changes

1. Request: `importListRequest` gains `Text string json:"text,omitempty"`. Exactly one of `entries` and `text` must be present; both or neither gives 400 with a fixed sentence. Unknown fields are still refused whole (`decodeJSON`).
2. With `text`: if the text is longer than `sourcelist.MaxFileBytes` answer the fixed file-level sentence; otherwise call `sourcelist.Parse([]byte(text))`. A `*sourcelist.FileError` gives **HTTP 422** with body `{"error": "<fixed message>", "code": "<secret-field|bad-file|too-many|empty>"}` and nothing from the text. A secret-like key never reaches `planImport`, the log, the error or the response.
3. With rows from `Parse`: continue as the existing loop does (rows with `Problem` become `invalid` results; the rest go to `planImport` with the same `apply` flag, the same `h.adds.allow()` rate limit for apply, the same `importMu`). The answer shape is unchanged.
4. Audit line: `source_list_imported` gets `actor`. `actor` is `cli` only when the request header `X-Unravis-Door` equals `cli` (set by `NewInternalPOST` in `internal/clisrv/sources_import.go`), otherwise `ui`. It is a label for the log, not a permission check. The line still carries counts only.
5. Matrix: `Gui: Allow` for `sources.import`, with a comment saying the window now has the screen and the cell is documentation (only the `CLIHuman` column is gated at run time, `internal/clisrv/handler.go:232`). Edit the golden table in the same commit (`matrix_test.go:295`). `Auto`, `MCP`, `Sandbox` stay Deny.
6. Write the request and answer shapes (including the 422 body) as a comment block at the top of the handler; P-03 reads it.

## Proof

New tests below; the existing server, clisrv, cmdtree and clicap tests still pass. A short note in the PR: "text mode proven over the real dashboard handler with real stores in a temp folder; not run against a real MongoDB or the installed app".

## Depends on

Prototype approval (BL-1011), for the input choice D-2. If D-2 is B (CSV), this packet is re-planned.

## Eval

1. `go test ./internal/server -run "TestImportListText" -count=1` passes, and `grep -c "^func TestImportListText" internal/server/sources_import_text_test.go` is at least 5. The tests, by name:
   - `TestImportListTextMatchesTheEntriesPath` (the same list sent as `entries` and as `text` gives identical `results`, `links`, `maxOpen`: the parity proof of the screen and the CLI);
   - `TestImportListTextRefusesASecretFieldWholeFile` (a `password`, a `Pa55word` look-alike in Cyrillic, a `uri` and a `host` key each give 422 with code `secret-field`, no `results`, nothing saved);
   - `TestImportListTextNeverEchoesOrLogsASecret` (a sentinel value in the file appears in no response body, no error and no captured log line, as `TestImportListRefusesAPasswordFieldAndNeverEchoesOrLogsASecret` at `internal/server/sources_import_test.go:263` does for entries);
   - `TestImportListTextApplyRechecksEveryEntry` (a tampered name or duplicate in the text is refused on apply, not trusted from an earlier dry run);
   - `TestImportListTextFileLevelRefusals` (not JSON, duplicate keys, empty, 101 entries, over 256 KiB, both `text` and `entries`, neither).
2. `go test ./internal/server -run "TestImportListEventNamesTheDoorAndOnlyCounts" -count=1` passes (browser call logs `actor=ui`; an in-process CLI call logs `actor=cli`; a request with `X-Unravis-Door: ui` or any other value logs `ui`; no name or value from the list is in the line).
3. `go test ./internal/server -run "TestImportList|TestBBRS3RoutesHaveParityEntry|TestRouteTableCoversEveryRoute" -count=1` passes (the earlier tests at `sources_import_test.go:87-334` still pass).
4. `go test ./internal/clisrv -run "TestSourcesImport|TestInternalPOSTAllowlist" -count=1` passes (the allow-list still refuses every other path).
5. `go test ./internal/clicap -count=1` passes, and `grep -n '"sources.import":' internal/clicap/matrix_test.go` shows `{a, a, d, d, d}`.
6. `go test ./internal/clicore/cmdtree -run "TestBL962BulkSourceImport|TestSourcesImportList" -count=1` passes unchanged (the CLI is not touched).
7. `go test ./internal/capabilities -count=1` passes. If it fails with the golden message, run `go test ./internal/capabilities -run TestUpdateGolden -update` and add the changed `internal/capdata/*` and `docs/llms.txt` to this packet's write scope (UNVERIFIED that the `Gui` cell reaches a golden file: grep of `internal/capdata/capabilities.json` for `gui` found only tool names).
8. `git diff --name-only origin/develop -- internal/sourcelist internal/clicore/cmdtree/sources_import.go internal/server/testdata/parity-routes.txt` prints nothing.
9. `node tools/completeness/check.mjs --mode pr --base origin/develop --head HEAD` exits 0 (this packet is backend of a grouped feature: the PR body says "backend of BL-1006, screen in P-04", with `Group: bulk-add-sources`).

## Parity

- CLI: `unravis sources import-list --file FILE [--yes]` (unchanged; same route).
- MCP: `no: it saves credentials-adjacent source links, an owner operation denied to MCP, Code mode and the sandbox by design (BL-962).`
- Code mode: `no: it saves credentials-adjacent source links, an owner operation denied to MCP, Code mode and the sandbox by design (BL-962).`
- Eval proving the doors agree on the new field and the denial: Eval 1 `TestImportListTextMatchesTheEntriesPath` (screen path equals CLI path), Eval 2 (the `actor` field), Eval 5 (the matrix cells for MCP and Sandbox still Deny).
