# BL-1006 Bulk add of audit sources screen: spec

Traced to: Goal (`context.md`), decisions D-1 to D-3 (`decisions.md`, recommended options assumed until the owner answers), evidence rows in `context.md`. Test names marked **exists** were found with grep at `e17e9178`; **define** means the packet that owns it writes it.

Legend for evals: `GO` is `go test <pkg> -run <Name> -count=1` passes; `PW` is the Playwright title starting with the given id, run with `powershell -File tools/e2e/run-e2e.ps1 -Only <id>` (under 90 seconds, titles carry `BL1006`); `NODE` is `node --test web/tests/<file>` passes.

## Requirements

### The screen and the route

**REQ-001 Reached by clicks.** A person gets to the screen by clicks from the home screen; the path is written in the PR and a spec starts at home. Trace: Goal 5, completeness gate (`docs/ci/COMPLETENESS-GATES.md` R1). Eval: PW `UIT-BL1006-01`.

**REQ-002 Check is the dry run and saves nothing.** Pressing Check sends the list to the existing route `POST /api/sources/import-list` with apply false and shows one row per entry. After Check the saved source links and saved connections are exactly as before. Trace: BL-962, Goal 1. Eval: GO `TestImportListDryRunChangesNothingAndReadsNoPassword` (exists, `internal/server/sources_import_test.go:87`); PW `UIT-BL1006-02` (the request path is `/api/sources/import-list`, body has `apply:false`).

**REQ-003 The result table.** Columns POS, NAME, STATUS, DETAIL in file order; a counts line (for example "27 would be saved, 3 refused"); the nine statuses valid, saved, already-saved, name-taken, invalid, unknown-connection, no-credentials, capacity, failed, each with a word, an icon and the server's one sentence. One bad row never stops the others. Status is never shown by colour alone. Trace: BL-1006 text. Eval: GO `TestImportListReportsEveryKindOfProblemAndKeepsGoing` (exists, `:141`); PW `UIT-BL1006-03`.

**REQ-004 Save re-checks and only saves what was checked.** Save sends `apply:true` for the same text. Save is off until a Check has run on exactly the current text; any edit turns it off again. The server re-checks every entry on Save (rows from the browser are never trusted). With D-3 A, Save is on when at least one row would be saved and its label carries the numbers ("Save 27, skip 3"). Trace: D-3. Eval: GO `TestImportListTextApplyRechecksEveryEntry` (define, P-02); PW `UIT-BL1006-04`.

**REQ-005 The same route, no new write door.** The screen calls only `/api/sources/import-list` to save, and the route keeps its single parity row `cli sources.import`. The in-process CLI path is unchanged. Trace: BL-1006 "screen calls the same route as the CLI". Eval: `grep -c "sources/import-list" internal/server/testdata/parity-routes.txt` equals 1; GO `TestBBRS3RoutesHaveParityEntry` (exists, `internal/server/parity_routes_test.go:91`) and `TestRouteTableCoversEveryRoute` (exists, `internal/server/routes_test.go:220`); GO `TestBL962BulkSourceImport` (exists, `internal/clicore/cmdtree/sources_import_test.go:292`) still passes; PW `UIT-BL1006-10` (the only requests the flow makes outside reads are `POST /api/sources/import-list`).

### Secrets: the list never holds one

**REQ-006 A password-like field refuses the whole file.** A key that looks like a password, secret, token, key, certificate, cookie, user, host, address or uses non-ASCII letters, anywhere in the text, refuses everything. No row is shown. The message is fixed text naming only the matched fixed word (for example "password"), never the key's own spelling nor any value, and says what to do ("Save the connection in Unravis first and name it in connection"). Same rule and same code as the CLI (`sourcelist.Parse`), run on the server for pasted text. Trace: BL-1006 text, owner rule BL-962. Eval: GO `TestPasswordLikeKeyRejectsTheWholeFileAndNeverEchoesTheValue` (exists, `internal/sourcelist/sourcelist_test.go:42`), `TestLookAlikeAndWiderSecretKeysRejectTheWholeFile` (exists, `:74`), `TestAddressInTheConnectionFieldIsRefusedAndBlanked` (exists, `:97`); GO `TestImportListTextRefusesASecretFieldWholeFile` (define, P-02); PW `UIT-BL1006-05`.

**REQ-007 The refused text is not kept anywhere.** After a whole-file refusal the paste box is cleared, and the pasted or chosen text is never put in local or session storage, the address, the client log (`web/src/lib/clientLog`), the app log or an error message; it lives only in component memory while the screen is open and is dropped on close or navigation. Trace: owner rule "the list never holds a secret". Eval: GO `TestImportListTextNeverEchoesOrLogsASecret` (define, P-02; pattern of the exists test at `internal/server/sources_import_test.go:263`); NODE `web/tests/bulk-add.test.cjs` test "the text is dropped on close and on refusal" (define, P-03); PW `UIT-BL1006-06` (storage and log lines contain no part of the secret sentinel).

**REQ-008 Other whole-file refusals keep the CLI wording.** Not valid JSON in the documented shape, duplicate keys, empty file, more than 100 entries, more than 256 KiB: the same fixed sentences as `sourcelist.Parse`; the browser also refuses a file over 256 KiB before reading it all. Trace: `internal/sourcelist/sourcelist.go:81-135`. Eval: GO `TestFileLevelRefusals` (exists, `sourcelist_test.go:199`); PW `UIT-BL1006-09`.

**REQ-009 A file may be UTF-8 or UTF-16, like the CLI.** Eval: NODE `web/tests/bulk-add.test.cjs` test "reads utf-8, utf-8 with BOM and utf-16" (define, P-03).

### The 8-open cap and the limits, in words

**REQ-010 Saved is not open.** After Save the screen says, in plain words and with the numbers from the answer (`links`, `maxLinks`, `maxOpen`): the sources are saved; they open the next time Unravis starts or when tracing starts; at most 8 are open at once; the rest stay saved. Before Save the same sentence says what will happen. With D-1 A it also says that the RC Agent reaches saved sources through AI-readable marks (only if BL-1007 is built; otherwise the clause is left out). Trace: BL-1006 text "saved, opens when you start tracing", BL-962. Eval: PW `UIT-BL1006-08` (text contains "8" and "start", counts match the answer); NODE `web/tests/bulk-add.test.cjs` test "the cap sentence uses the numbers of the answer" (define, P-03).

**REQ-011 Limits are visible before they bite.** The screen shows the file limits (100 entries, 256 KiB) next to the box, and the `capacity` status says how many links are saved of 64 and what to do. Trace: `internal/sourcelinks/sourcelinks.go:27`. Eval: GO `TestImportListStopsAtTheLinkLimitWithoutEvicting` (exists, `:185`); PW `UIT-BL1006-09`.

### Making it easy to start (real data)

**REQ-012 A starter file from the saved connections.** "Start from my saved connections" writes a valid example whose `connection` values are the saved MongoDB connections' labels (label and id are all it reads; never the address, user or password). "Download an example" gives the same shape with placeholder names. Both pass Check except for the placeholders. Trace: context finding 4, D-2 A. Eval: NODE `web/tests/bulk-add.test.cjs` test "the starter holds names only" (asserts the output contains none of `mongodb://`, `@`, `password`, the uri or username of the fixture); PW `UIT-BL1006-07`.

**REQ-013 One sentence on names.** The screen says once, near the box: the name is the stable id (3 to 48 lowercase letters, digits and single hyphens), the label is the display name, and the sign-in is the saved connection's, not the list's. Trace: context finding 3. Eval: NODE test "the help names the four fields" (define, P-03).

### Honesty and audit

**REQ-014 The server's log line names the door.** `source_list_imported` carries `actor` = `ui` for a browser call and `cli` for the in-process CLI call, and still only counts, never names or values. The label is for the audit trail; it is not a permission check. Trace: BL-955 (every write names its actor). Eval: GO `TestImportListEventNamesTheDoorAndOnlyCounts` (define, P-02).

**REQ-015 What a dry run cannot prove is said.** Near Check: "Check does not connect, so it cannot tell whether the collection exists or the saved connection works." and, once, that the saved connection's user should be read-only. Trace: CLI help `LIMITS` and `--help` text. Eval: PW `UIT-BL1006-03` asserts both sentences.

**REQ-016 Results can be kept.** "Copy results" puts the same fields as `unravis sources import-list -o json` on the clipboard: `applied`, `results`, `counts`, `links`, `maxLinks`, `maxOpen`. Eval: PW `UIT-BL1006-12` (keys equal the CLI's, `internal/clicore/cmdtree/sources_import.go` `importListOut`).

### Parity and denial

**REQ-017 MCP, Code mode, automation and the sandbox cannot save a list, and a test says so.** The written reasons are in the PR `## Parity` (exact text in `plan.md`). The matrix keeps `Auto`, `MCP` and `Sandbox` at Deny for `sources.import`; no MCP tool, Code mode function or declaration for it exists. Trace: BL-1006 Parity, BL-962. Eval: GO `TestMatrixIsTheSpecTable` (exists, `internal/clicap/matrix_test.go:277`; the `Gui` cell edit is made in both places) and `TestMCPAndSandboxNeverRunAdminOps` (exists, `:108`); GO `TestBindingToolsAreTheCatalog` (exists, `internal/mcp/bindings_test.go:16`); GO `TestSDKCatalogParity` (exists, `internal/mcp/sdk_lifecycle_test.go:432`); GO `TestBL1006NoImportInMCPOrCodeMode` (define, P-05: walks `mcp.Catalog()`, `mcp.CodeCatalog()` and the declarations from `bindings.Types()` and fails on any name or description containing `import-list`, `import_list`, `sources_import` or `sources.import`, and asserts `clicap.Gate("sources.import", s)` is false for `CLIAuto`, `MCP`, `Sandbox`); GO `TestEveryCommandIsSelfDocumenting` (exists, `internal/clicore/cmdtree`) still passes.

**REQ-018 Nothing the single add did is lost.** The single add (Connections drawer) and its limits (40 connections, 8 sources) work as before. Trace: `docs/prototypes/KNOWN-CONFUSIONS.md` 2026-12-07 row. Eval: PW `sources-limit.spec.ts` and `ui-connect-mongo.spec.ts` still pass (`-Only SRC-09` and the file's ids).

### States, keyboard, copy

**REQ-019 States.** Each has a spec step and a screenshot:

| State | Behaviour |
|---|---|
| Empty (nothing typed) | Check is off; the box shows what a list looks like; example buttons visible. |
| No saved connections | Says so and points to the single add; Start-from-saved is off. |
| Loading (Check or Save running) | The box and buttons are off, the text is kept, a status line says "Checking" or "Saving", Esc does not lose the text without asking. |
| Whole-file refusal | Fixed sentence, box cleared, focus on the sentence. |
| Some rows refused | Counts line first, refused rows grouped or filterable, every row has its reason. |
| All valid | "N would be saved". |
| Saved | Counts, saved-not-open sentence, "Saved links now N of 64". |
| Already saved | Shown as not an error. |
| Capacity | Names the 64 limit; nothing evicted. |
| Server errors | 503 (keeper stopped, app locked, demo), 429 (too many in a minute: "wait a minute"), network: each a plain sentence from the server or a fixed local one, with the text kept. |
| Long | 100 rows with 100-character labels: wraps, no sideways scroll at 390 and 1440. |
| Keyboard | Tab order box, file, Check, table, Save; Enter in the box adds a line, never saves; focus moves to the counts line after Check and to the saved sentence after Save; Esc closes only when nothing unsaved is typed. |

Eval: PW `UIT-BL1006-13` to `UIT-BL1006-16` (empty/no connections, loading, refusal, long and keyboard), at 1440 and 390, dark and light. Footnote: states need `UIT-` style flows per `docs/prototypes/PIPELINE.md` step 10.

**REQ-020 Plain words for a first-time investigator.** Rules (from `docs/prototypes/KNOWN-CONFUSIONS.md` and the pipeline): at most 120 visible words on the first screen at 1440x900; a label at most 8 words; a sentence at most 20 words; jargon (link, keeper, source id, collection) explained behind a "?" not inline; use "saved connection", never "link" or "seat"; one focal point; numbers over prose; the same word for the same thing everywhere ("saved", "open"). Eval: `node tools/prototypes/precheck.mjs <prototype html>` exits 0 (P-01); the built screen is compared to the approved prototype by `node tools/prototypes/fidelity.mjs` (P-04 packet states the exact flags) and the builder writes `docs/prototypes/fidelity/bl-1006-bulk-add.attest.json`; PW `UIT-BL1006-17` counts first-screen words at most 120.

**REQ-021 Accessible.** The table has real headers; each control has a name; focus is visible; no information by colour alone. Eval: PW `UIT-BL1006-18` (axe via `tools/e2e/specs/a11y.spec.ts` pattern: zero serious or critical violations on the screen).

### Real data

**REQ-022 Works on the real data path.** Check and Save run against the owner's real saved connections and real list. Nothing is ticked in `docs/BACKLOG.md` until the live proof (P-06) records PASS. The real Save needs the owner's own typed go (BL-992). Eval: P-06 LIVE reads.

## Non-goals

CSV; editing or deleting links in bulk; opening sources; raising caps; MCP or Code mode twin; a scheduler or agent; showing any connection address, user or password; checking that the collection exists (needs a connection).

## Footprint

No recorder, no collector, no timer. Cost per use: one request each for Check and Save; at most 100 entries and 256 KiB; the server work is the existing `planImport` loop over memory plus the saved-connection and link store reads. Measurement: the response time of `POST /api/sources/import-list` on a 100-entry list under the existing server test (`TestImportListStopsAtTheLinkLimitWithoutEvicting` fixtures); budget: no new background work (`grep -rn "time.NewTicker\|go func" internal/server/sources_import.go` returns nothing new). No `throttled` marker is needed (not a collector).

## Plain-English copy rules

`docs/prototypes/KNOWN-CONFUSIONS.md` is read at step 0 of the prototype. Lines that apply: the 2026-11-27 "too much text" and "wall of text" rows (text budget, one in one out, jargon behind a "?"); the 2026-12-03 "one huge scrollable form" row (a short flow, not one long form); the 2026-12-04 flow-continuity row (after Save the next step is visible; count clicks); the 2026-12-07 row (the screen must not drop what the old one did). Proposed new row for the owner's list, to add when the prototype is reviewed: `link, source, connection` are three words for three things in this feature; the screen uses "saved connection" (a login) and "source" (one database and collection) and never "link".
