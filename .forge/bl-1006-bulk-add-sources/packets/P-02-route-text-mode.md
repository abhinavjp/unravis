# P-02 route-text-mode

> **Update 2026-12-08 (owner chose BL-1007 D-1 B).** Wherever this file says BL-1007 P-03, read BL-1007 P-13 then BL-1007 P-15 (the old P-03 is held); BL-1007 P-05 is now BL-1007 P-17 (lane U); BL-1007 P-07 is now BL-1007 P-19 (the Opus code review). The lane order is in `docs/research/rc-agent-grooming/SHARED-RULES.md` R1.

> **Update 2026-12-08.** (1) Owner decision D-1 (custom): the answer's `maxOpen` number stays; the sentence built from it follows spec REQ-010 (see the note on P-03). (2) BL-1010 P-01 is deferred last; this packet waits only for BL-1010 P-06 (the audit actor helper, which stays in rc.85) and P-08. Read "BL-1010 P-01 and P-06" below as "BL-1010 P-06".

Item folder: `.forge/bl-1006-bulk-add-sources/` (spec.md, decisions.md, context.md). Run every Eval in Git Bash from the repository root, except lines starting `powershell`.

Wave W1 (after P-08, BL-1010 P-01 and BL-1010 P-06). Risk **high** (credential rule). Touches credentials: YES, so review packet P-06 covers it. Release: rc.85. Covers `spec.md` REQ-002, REQ-004 to REQ-008, REQ-014, REQ-017, REQ-024 to REQ-027.

## Outcome

The existing route `POST /api/sources/import-list` also accepts the raw text of a list file, runs the one `sourcelist.Parse` on the server (so the whole-file refusal on a secret-like field is the same code as the command line's), and answers per row exactly as it does for entries. A whole-file refusal carries the line number or the count (numbers only). The audit line names its door through the shared in-process actor, never a header. The matrix `Gui` cell for `sources.import` says Allow. The command line path is unchanged. A Save started by a client that goes away is finished by the server.

## Write scope

- `internal/server/sources_import.go`
- `internal/server/sources_import_text_test.go` (new)
- `internal/clisrv/sources_import.go` (one line: put the CLI actor on the request context)
- `internal/clisrv/sources_import_test.go` (append one test)
- `internal/clicap/matrix.go` (cell `sources.import`: `Gui: Allow`)
- `internal/clicap/matrix_test.go` (golden line `"sources.import": {a, a, d, d, d}`, line 295)

## Must not change

The statuses and their texts; `importListResult` and `importListAnswer` fields; the 100-entry, 256 KiB, 64-link, 40-connection and 8-open numbers; `planImport`; `AddNoEvict`; the `Auto`, `MCP` and `Sandbox` cells; the command line's own parse (`internal/clicore/cmdtree/sources_import.go`); `internal/server/testdata/parity-routes.txt` (the route keeps its one `cli sources.import` row); `internal/sourcelist/*` (P-08 changes it; this packet only reads the new fields); `internal/capabilities/*` and the generated files (`internal/capdata/*`, `docs/llms.txt`): grep of `internal/capdata` and `internal/capabilities` for `Gui` found nothing, so the `Gui` cell is in no golden file.

## Changes

1. Request: `importListRequest` gains `Text string json:"text,omitempty"`. Exactly one of `entries` and `text` must be present; both or neither gives 400 with a fixed sentence. Unknown fields are still refused whole (`decodeJSON`).
2. With `text`: if the text is longer than `sourcelist.MaxFileBytes` answer the fixed file-level sentence; otherwise call `sourcelist.Parse([]byte(text))`. A `*sourcelist.FileError` gives **HTTP 422** with body `{"error": "<fixed message>", "code": "<secret-field|bad-file|too-many|empty>", "line": N, "word": "<fixed word>", "count": N}` where `line` and `word` are present only for `secret-field` and `count` only for `too-many` (the fields P-08 adds; numbers and a fixed word, never the key's spelling or any value). A secret-like key never reaches `planImport`, the log, the error or the response beyond those.
3. With rows from `Parse`: continue as the existing loop does (rows with `Problem` become `invalid` results; the rest go to `planImport` with the same `apply` flag, the same `h.adds.allow()` rate limit for apply, the same `importMu`). The answer shape is unchanged.
4. Audit line: `source_list_imported` gets `actor`. `actor` is `raudit.ActorFrom(r.Context())` where `raudit` is `api-audit-explorer/internal/remote/audit` (an import alias, because `audit` already names `internal/audit` in this file) and the value is `ui` unless the in-process caller put `cli` on the context. `internal/clisrv/sources_import.go` does that in `NewInternalPOST`: `ctx = raudit.WithActor(ctx, raudit.ActorCLI)` before `http.NewRequestWithContext`. No request header is read or written for the actor (a browser or script could send any header). The helper is the one BL-1010 P-06 writes (`.forge/bl-1010-central-pull/packets/P-06-audit-actor.md` Changes 4); this packet adds no second helper. It is a label for the log, not a permission check. The line still carries counts only.
5. Matrix: `Gui: Allow` for `sources.import`, with a comment saying the window now has the screen and the cell is documentation (only the `CLIHuman` column is gated at run time, `internal/clisrv/handler.go:232`). Edit the golden table in the same commit (`matrix_test.go:295`). `Auto`, `MCP`, `Sandbox` stay Deny.
6. The apply path finishes when the client goes away: the apply loop reads no request context, and `openSourceNames` is called with `context.WithoutCancel(r.Context())` when `in.Apply` is true (so a cancelled request cannot skip the "a source with this name is open now" check). A dry run keeps `r.Context()`.
7. Write the request and answer shapes (including the 422 body) as a comment block at the top of the handler; P-03 reads it.

## Proof

New tests below; the existing server, clisrv, cmdtree and clicap tests still pass. A short note in the PR: "text mode proven over the real dashboard handler with real stores in a temp folder; not run against a real MongoDB or the installed app".

## Depends on

- P-08 (the `Line`, `Word` and `Count` fields).
- BL-1010 P-06 (`audit.WithActor` and `audit.ActorFrom` in `internal/remote/audit`; the only definition of the helper. Cross-item edge: BL-1010 P-06 edits `internal/server/servers.go` after BL-1010 P-01 (BL-1010 `plan.md`), so this packet waits for BL-1010 P-01 and then P-06, both merged to develop).
- Prototype approval (BL-1011), for the input choice D-2: `docs/prototypes/contracts/bl-1006-bulk-add.md` exists and the factory gate `owner-approved` for the prototype stage of `bl-1006-bulk-add-sources` is `pass` in `.forge/bl-1006-bulk-add-sources/state.json`. If D-2 is B (CSV), this packet is re-planned.
- Lane place (SHARED-RULES R1, lane K): this packet writes `internal/clicap/matrix.go`, `internal/clicap/matrix_test.go` and `internal/clisrv/sources_import.go`. R1 puts no lane K packet before it. Behind it: `matrix.go` and `matrix_test.go` go to BL-1007 P-03, then BL-1010 P-14 and P-22; `sources_import.go` goes to BL-1010 P-13. It rebases on develop before it starts and is merged before they start. It edits `parity-routes.txt` and `drift_test.go` not at all (append-only files are not lanes, R1b).

## Eval

Tests created here (in `internal/server/sources_import_text_test.go` unless said): `TestImportListTextMatchesTheEntriesPath`, `TestImportListTextRefusesASecretFieldWholeFile`, `TestImportListTextNeverEchoesOrLogsASecret`, `TestImportListTextApplyRechecksEveryEntry`, `TestImportListTextFileLevelRefusals`, `TestImportListTextSecretRefusalCarriesTheLineNumberOnly`, `TestImportListTextTooManyCarriesTheCount`, `TestImportListApplyFinishesAfterClientCancel`, `TestImportListTwoSimultaneousApplies`, `TestImportListEventNamesTheDoorAndOnlyCounts`, and in `internal/clisrv/sources_import_test.go` `TestInternalPOSTCarriesTheCLIActor`.

1. `go test ./internal/server -run '^(TestImportListTextMatchesTheEntriesPath|TestImportListTextRefusesASecretFieldWholeFile|TestImportListTextNeverEchoesOrLogsASecret|TestImportListTextApplyRechecksEveryEntry|TestImportListTextFileLevelRefusals|TestImportListTextSecretRefusalCarriesTheLineNumberOnly|TestImportListTextTooManyCarriesTheCount|TestImportListApplyFinishesAfterClientCancel|TestImportListTwoSimultaneousApplies|TestImportListEventNamesTheDoorAndOnlyCounts)$' -count=1 -v 2>&1 | grep -c '^--- PASS: '` prints 10. The tests, by name:
   - `TestImportListTextMatchesTheEntriesPath` (the same list sent as `entries` and as `text` gives identical `results`, `links`, `maxOpen`: the parity proof of the screen and the command line);
   - `TestImportListTextRefusesASecretFieldWholeFile` (a `password`, a `Pa55word` look-alike in Cyrillic, a `uri` and a `host` key each give 422 with code `secret-field`, no `results`, nothing saved);
   - `TestImportListTextNeverEchoesOrLogsASecret` (a sentinel value and a sentinel key spelling in the file appear in no response body, no error and no captured log line, as `TestImportListRefusesAPasswordFieldAndNeverEchoesOrLogsASecret` at `internal/server/sources_import_test.go:263` does for entries);
   - `TestImportListTextApplyRechecksEveryEntry` (a tampered name or duplicate in the text is refused on apply, not trusted from an earlier dry run);
   - `TestImportListTextFileLevelRefusals` (not JSON, duplicate keys, empty, 101 entries, over 256 KiB, both `text` and `entries`, neither);
   - `TestImportListTextSecretRefusalCarriesTheLineNumberOnly` (a file with the key on line 4 gives `line` 4 and the fixed `word`; the body has no other field from the file, and the sentinel key spelling is absent);
   - `TestImportListTextTooManyCarriesTheCount` (150 entries under 256 KiB give 422, code `too-many`, `count` 150);
   - `TestImportListApplyFinishesAfterClientCancel` (an apply request whose context is cancelled after the first row still saves every valid row; the next dry run reports them `already-saved`);
   - `TestImportListTwoSimultaneousApplies` (two applies of one list started together: saved plus already-saved equals the entries, no row is `failed`, links equal the entries);
   - `TestImportListEventNamesTheDoorAndOnlyCounts` (a browser call logs `actor=ui`; a call whose context carries the CLI actor logs `actor=cli`; a call with the header `X-Unravis-Door: cli` and no context actor logs `ui`; no name or value from the list is in the line).
2. `go test ./internal/clisrv -run '^(TestInternalPOSTCarriesTheCLIActor|TestInternalPOSTAllowlist)$' -count=1 -v 2>&1 | grep -c '^--- PASS: '` prints 2 (`TestInternalPOSTAllowlist` exists, `internal/clisrv/sources_import_test.go:203`: the allow-list still refuses every other path), and `go test ./internal/clisrv -run 'TestSourcesImport' -count=1` exits 0 (the five existing tests at `:30,81,106,125,145`).
3. `go test ./internal/server -run '^(TestImportListDryRunChangesNothingAndReadsNoPassword|TestImportListApplySavesLinksOpensNothingAndIsIdempotent|TestImportListReportsEveryKindOfProblemAndKeepsGoing|TestImportListStopsAtTheLinkLimitWithoutEvicting|TestImportListRefusesAPasswordFieldAndNeverEchoesOrLogsASecret|TestImportListDemoIsRefused|TestBBRS3RoutesHaveParityEntry|TestRouteTableCoversEveryRoute)$' -count=1 -v 2>&1 | grep -c '^--- PASS: '` prints 8 (all exist; the earlier tests at `sources_import_test.go:87-334` still pass).
4. `go test ./internal/clicap -count=1` exits 0, and `grep -cE '"sources.import":[[:space:]]+\{a, a, d, d, d\}' internal/clicap/matrix_test.go` prints 1.
5. `go test ./internal/clicore/cmdtree -run '^(TestBL962BulkSourceImport|TestSourcesImportListDryRunApplyAndRepeat|TestSourcesImportListOneBadEntryDoesNotStopTheRest|TestSourcesImportListRefusesSecretsAndNeverEchoes)$' -count=1` exits 0 unchanged (the command line is not touched).
6. `go test ./internal/capabilities -count=1` exits 0, and `git diff --name-only $BASE..HEAD -- internal/capabilities internal/capdata docs/llms.txt` prints nothing.
7. `git diff --name-only $BASE..HEAD -- internal/sourcelist internal/clicore/cmdtree/sources_import.go internal/server/testdata/parity-routes.txt` prints nothing.
8. `git diff --name-only $BASE..HEAD | grep -vxF -e internal/server/sources_import.go -e internal/server/sources_import_text_test.go -e internal/clisrv/sources_import.go -e internal/clisrv/sources_import_test.go -e internal/clicap/matrix.go -e internal/clicap/matrix_test.go | wc -l` prints 0 (`$BASE` = the `Base: <sha>` line of this packet's first commit, SHARED-RULES R3).
9. `grep -rn "X-Unravis-Door" internal --include=*.go | grep -v "_test.go" | wc -l` prints 0 (no non-test code reads or sets the header), and `grep -rn "func WithActor\|func ActorFrom" internal --include=*.go | wc -l` prints 2 (the one helper pair of BL-1010 P-06; if it prints 0, BL-1010 P-06 is not merged and this packet stops).
10. `node tools/completeness/check.mjs --mode pr --base $BASE --head HEAD` exits 0 (this packet is backend of a grouped feature: the PR body says "backend of BL-1006, screen in P-04", with `Group: bulk-add-sources`).

## Parity

- CLI: `unravis sources import-list --file FILE [--yes]` (unchanged; same route).
- MCP: `no: it saves credentials-adjacent source links, an owner operation denied to MCP, Code mode and the sandbox by design (BL-962).`
- Code mode: `no: it saves credentials-adjacent source links, an owner operation denied to MCP, Code mode and the sandbox by design (BL-962).`
- Eval proving the doors agree on the new field and the denial: Eval 1 `TestImportListTextMatchesTheEntriesPath` (screen path equals command line path), Eval 1 `TestImportListEventNamesTheDoorAndOnlyCounts` and Eval 2 (the `actor` field), Eval 4 (the matrix cells for MCP and Sandbox still Deny).
