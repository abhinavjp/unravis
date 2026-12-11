# BL-1006 Bulk add of audit sources screen: spec

> **Changed 2026-12-08 (owner, wizard round 4 answer C: no Bulk add screen, the command line is enough).** The screen requirements below are dropped and are not built: the screen, its entry point, its web library and copy, its browser tests and its prototype (P-01, P-03, P-04, P-05 are held). Still in force: the route and text mode (P-02), the file error detail (P-08), the source manager and its help, listing and evals (P-09 to P-12), the Opus review (P-06) and the live proof, now for the command line (P-07). The text below is kept unchanged for reference.

Traced to: Goal (`context.md`), decisions D-1 to D-4 (`decisions.md`; D-1 is answered CUSTOM on 2026-12-08, D-2 to D-4 assume the recommended option until the owner answers), evidence rows in `context.md`. Test names marked **exists** were found with grep at `e17e9178`; **define** means the packet that owns it writes it.

Legend for evals (run every command in Git Bash from the repository root; `$BASE` is defined in SHARED-RULES R3): `GO` is `go test <pkg> -run '^Name$' -count=1` passes; for a test a packet creates the packet counts passes with `-v 2>&1 | grep -c '^--- PASS: '`; `PW` is the Playwright test whose title starts with the given id (titles are `UIT-BL1006-NN: ...`), run with `cd tools/e2e && npx playwright test specs/bl1006-bulk-add.spec.ts` (under 90 seconds each); `NODE` is `node --test web/tests/<file>` passes. Words used here: **source** = one database and collection; **saved connection** = a saved login to a MongoDB server; **saved source** = a source kept in the list, not open yet; **RC Agent** = the AI agent that investigates Live servers (never shown on the screen; the screen says "AI agent").

Reading note: the numbers REQ-023 to REQ-029 are the findings of the first goldfish round; the tests `UIT-BL1006-01` to `UIT-BL1006-22` are contiguous.

## Requirements

### The screen and the route

**REQ-001 Reached by clicks.** A person gets to the screen by clicks from the home screen; the path is written in the PR and a spec starts at home. Trace: Goal 5, completeness gate (`docs/ci/COMPLETENESS-GATES.md` R1). Eval: PW `UIT-BL1006-01`.

**REQ-002 Check is the dry run and saves nothing.** Pressing Check sends the list to the existing route `POST /api/sources/import-list` with apply false and shows one row per entry. After Check the saved source links and saved connections are exactly as before. Trace: BL-962, Goal 1. Eval: GO `TestImportListDryRunChangesNothingAndReadsNoPassword` (exists, `internal/server/sources_import_test.go:87`); PW `UIT-BL1006-02` (the request path is `/api/sources/import-list`, body has `apply:false`).

**REQ-003 The result table.** Columns POS, NAME, STATUS, DETAIL in file order; a counts line (for example "27 would be saved, 3 refused"); the nine statuses valid, saved, already-saved, name-taken, invalid, unknown-connection, no-credentials, capacity, failed, each with a word, an icon and the server's one sentence. One bad row never stops the others. Status is never shown by colour alone. Names and labels in the table are rendered as text only (a label such as `<img src=x onerror=...>` shows as characters; no `{@html}`). Trace: BL-1006 text, review CLU-33. Eval: GO `TestImportListReportsEveryKindOfProblemAndKeepsGoing` (exists, `:141`); PW `UIT-BL1006-03` (the table and counts) and PW `UIT-BL1006-11` (a label with markup shows as characters, no element is created).

**REQ-004 Save re-checks and only saves what was checked.** Save sends `apply:true` for the same text. Save is off until a Check has run on exactly the current text; any edit turns it off again. The server re-checks every entry on Save (rows from the browser are never trusted). With D-3 A, Save is on when at least one row would be saved and its label carries the numbers ("Save 27, skip 3"). Save sets its busy state in the same frame as the click, so a double click sends one request (REQ-025). Trace: D-3. Eval: GO `TestImportListTextApplyRechecksEveryEntry` (define, P-02); PW `UIT-BL1006-04`.

**REQ-005 The same route, no new write door.** The screen calls only `/api/sources/import-list` to save, and the route keeps its single parity row `cli sources.import`. The in-process CLI path is unchanged. Trace: BL-1006 "screen calls the same route as the CLI". Eval: `grep -c "sources/import-list" internal/server/testdata/parity-routes.txt` equals 1; GO `TestBBRS3RoutesHaveParityEntry` (exists, `internal/server/parity_routes_test.go:91`) and `TestRouteTableCoversEveryRoute` (exists, `internal/server/routes_test.go:220`); GO `TestBL962BulkSourceImport` (exists, `internal/clicore/cmdtree/sources_import_test.go:292`) still passes; PW `UIT-BL1006-10` (the only requests the flow makes outside reads are `POST /api/sources/import-list`).

### Secrets: the list never holds one

**REQ-006 A password-like field refuses the whole file.** A key that looks like a password, secret, token, key, certificate, cookie, user, host, address or uses non-ASCII letters, anywhere in the text, refuses everything. No row is shown. The message is fixed text naming only the matched fixed word (for example "password"), never the key's own spelling nor any value, and says what to do ("Save the connection in Unravis first and name it in connection"). The answer also carries the line number of the first such key (a number only, never text), and the screen says "Line 12 has a field Unravis will not take (password). Nothing was saved." (REQ-027). Same rule and same code as the CLI (`sourcelist.Parse`), run on the server for pasted text. Trace: BL-1006 text, owner rule BL-962. Eval: GO `TestPasswordLikeKeyRejectsTheWholeFileAndNeverEchoesTheValue` (exists, `internal/sourcelist/sourcelist_test.go:42`), `TestLookAlikeAndWiderSecretKeysRejectTheWholeFile` (exists, `:74`), `TestAddressInTheConnectionFieldIsRefusedAndBlanked` (exists, `:97`); GO `TestImportListTextRefusesASecretFieldWholeFile` (define, P-02); PW `UIT-BL1006-05` (also asserts the line number is on the screen and the secret sentinel is nowhere).

**REQ-007 The refused text is not kept anywhere.** After a whole-file refusal the paste box is cleared, and the pasted or chosen text is never put in local or session storage, the address, the client log (`web/src/lib/clientLog`), the app log or an error message; it lives only in component memory while the screen is open and is dropped on close or navigation. Trace: owner rule "the list never holds a secret". Eval: GO `TestImportListTextNeverEchoesOrLogsASecret` (define, P-02; pattern of the exists test at `internal/server/sources_import_test.go:263`); NODE `web/tests/bulk-add.test.cjs` test "the text is dropped on close and on refusal" (define, P-03); PW `UIT-BL1006-06` (storage and log lines contain no part of the secret sentinel).

**REQ-008 Other whole-file refusals keep the CLI wording.** Not valid JSON in the documented shape, duplicate keys, empty file, more than 100 entries, more than 256 KiB: the same fixed sentences as `sourcelist.Parse`; the browser also refuses a file over 256 KiB before reading it all (REQ-026 adds the plain extra line). Trace: `internal/sourcelist/sourcelist.go:81-135`. Eval: GO `TestFileLevelRefusals` (exists, `sourcelist_test.go:199`); PW `UIT-BL1006-09`.

**REQ-009 A file may be UTF-8 or UTF-16, like the CLI.** Eval: NODE `web/tests/bulk-add.test.cjs` test "reads utf-8, utf-8 with BOM and utf-16" (define, P-03).

### The 8-open cap and the limits, in words

**REQ-010 Saved is not always open (D-1 custom, 2026-12-08).** After Save the screen says, in plain words and with the numbers from the answer (`links`, `maxLinks`, `maxOpen`): the sources are saved; Unravis opens a saved source when it is needed (when tracing starts, or when the AI agent asks to read it) and keeps at most 8 open at a time, closing the one used longest ago; the AI agent can read all of them. The words "30 saved, 8 open at a time" are NOT used as if the rest were out of reach (option A of the old D-1 is dropped). Before Save the same sentence says what will happen. The words "RC Agent", "mark" and "policy" never appear on the screen; whether the AI agent also needs an administrator allow step depends on the read path (see REQ-030) and is said only where true. The screen also says how a saved source is taken away (REQ-023). Trace: BL-1006 text "saved, opens when you start tracing", BL-962. Eval: PW `UIT-BL1006-08` (text contains "8" and "start", counts match the answer); NODE `web/tests/bulk-add.test.cjs` test "the cap sentence uses the numbers of the answer" (define, P-03).

**REQ-011 Limits are visible before they bite.** The screen shows the file limits (100 entries, 256 KiB) next to the box, and the `capacity` status says how many sources are saved of 64 and what to do. Trace: `internal/sourcelinks/sourcelinks.go:27`. Eval: GO `TestImportListStopsAtTheLinkLimitWithoutEvicting` (exists, `:185`); PW `UIT-BL1006-09`.

### Making it easy to start (real data)

**REQ-012 A starter file from the saved connections.** "Start from my saved connections" writes a valid example whose `connection` values are the saved MongoDB connections' labels (label and id are all it reads; never the address, user or password). "Download an example" gives the same shape with placeholder names. Both pass Check except for the placeholders. Where two saved connections have the same label (compared ignoring case and spaces at the ends) or a label has a character outside plain ASCII, the starter writes the connection's id in `connection` instead of the label (the server refuses a label two connections share: `matchSavedConnection`, `internal/server/sources_import.go`, "More than one saved connection has that name"). Trace: context finding 4, D-2 A, review CLU-32. Eval: NODE `web/tests/bulk-add.test.cjs` test "the starter holds names only" (asserts the output contains none of `mongodb://`, `@`, `password`, the uri or username of the fixture) and test "the starter uses the id when the label repeats or is not plain ASCII"; PW `UIT-BL1006-07`.

**REQ-013 One sentence on names.** The screen says once, near the box: the name is the stable id (3 to 48 lowercase letters, digits and single hyphens), the label is the display name, and the sign-in is the saved connection's, not the list's. Trace: context finding 3. Eval: NODE test "the help names the four fields" (define, P-03).

### Honesty and audit

**REQ-014 The server's log line names the door.** `source_list_imported` carries `actor` = `ui` for a browser call and `cli` for the in-process CLI call, and still only counts, never names or values. The actor is set on the request context by the in-process caller through the one shared helper (`audit.WithActor`, BL-1010 P-06); a request header is never read, so a page script cannot claim `cli`. The label is for the audit trail; it is not a permission check. Trace: BL-955 (every write names its actor), review ADV-21. Eval: GO `TestImportListEventNamesTheDoorAndOnlyCounts` (define, P-02: an HTTP call with the header `X-Unravis-Door: cli` logs `ui`; a call with the actor on its context logs `cli`) and GO `TestInternalPOSTCarriesTheCLIActor` (define, P-02, `internal/clisrv`).

**REQ-015 What a dry run cannot prove is said.** Near Check: "Check does not connect, so it cannot tell whether the collection exists or the saved connection works." and, once, that the saved connection's user should be read-only. Trace: CLI help `LIMITS` and `--help` text. Eval: PW `UIT-BL1006-03` asserts both sentences.

**REQ-016 Results can be kept.** "Copy results" puts the same fields as `unravis sources import-list -o json` on the clipboard: `applied`, `results`, `counts`, `links`, `maxLinks`, `maxOpen`. Eval: PW `UIT-BL1006-12` (keys equal the CLI's, `internal/clicore/cmdtree/sources_import.go` `importListOut`).

### Parity and denial

**REQ-017 MCP, Code mode, automation and the sandbox cannot save a list, and a test says so.** The written reasons are in the PR `## Parity` (exact text in `plan.md`). The matrix keeps `Auto`, `MCP` and `Sandbox` at Deny for `sources.import`; no MCP tool, Code mode function or declaration for it exists. Trace: BL-1006 Parity, BL-962. Eval: GO `TestMatrixIsTheSpecTable` (exists, `internal/clicap/matrix_test.go:277`; the `Gui` cell edit is made in both places) and `TestMCPAndSandboxNeverRunAdminOps` (exists, `:108`); GO `TestBindingToolsAreTheCatalog` (exists, `internal/mcp/bindings_test.go:16`); GO `TestSDKCatalogParity` (exists, `internal/mcp/sdk_lifecycle_test.go:432`); GO `TestBL1006NoImportInMCPOrCodeMode` (define, P-05: walks `mcp.Catalog()`, `mcp.CodeCatalog()` and the declarations from `bindings.Types()` and fails on any name or description containing `import-list`, `import_list`, `sources_import` or `sources.import`, and asserts `clicap.Gate("sources.import", s)` is false for `CLIAuto`, `MCP`, `Sandbox`); GO `TestEveryCommandIsSelfDocumenting` (exists, `internal/clicore/cmdtree/help_complete_test.go:50`) still passes; this item adds no changing command, so `git diff --name-only $BASE..HEAD -- internal/capabilities` prints nothing and `go test ./internal/capabilities -count=1` passes (the set of changing commands lives in `internal/capabilities/drift_test.go:407` and is owned by BL-1010 P-14; this item never states its size).

**REQ-018 Nothing the single add did is lost.** The single add (Connections drawer) and its limits (40 connections, 8 sources) work as before. Trace: `docs/prototypes/KNOWN-CONFUSIONS.md` 2026-12-07 row. Eval: `cd tools/e2e && npx playwright test specs/sources-limit.spec.ts specs/ui-connect-mongo.spec.ts` exits 0.

### States, keyboard, copy

**REQ-019 States.** Each has a spec step and a screenshot:

| State | Behaviour |
|---|---|
| Empty (nothing typed) | Check is off; the box shows what a list looks like; example buttons visible. |
| No saved connections | Says so and points to the single add; Start-from-saved is off. |
| Loading (Check or Save running) | The box and buttons are off in the same frame as the click (a double click sends one request), the text is kept, a status line says "Checking" or "Saving", Esc does not lose the text without asking. |
| Save sent, no answer (window closed, network lost, call aborted) | "We could not tell whether this saved. Press Check to see what is already saved." Focus goes to Check; the text is kept; Check then shows `already-saved` for what did save (REQ-024). |
| Whole-file refusal | Fixed sentence with the line number (secret-like field) or the count (too many entries) or the size (too big), box cleared, focus on the sentence. |
| Some rows refused | Counts line first, refused rows grouped or filterable, every row has its reason. |
| All valid | "N would be saved". |
| Saved | Counts, saved-not-open sentence, "Saved sources now N of 64", how a saved source is taken away (REQ-023). |
| Already saved | Shown as not an error. |
| Capacity | Names the 64 limit; nothing evicted. |
| Server errors | 503 (keeper stopped, app locked, demo), 429 (too many in a minute: "wait a minute"), network: each a plain sentence from the server or a fixed local one, with the text kept. |
| Long | 100 rows with 100-character labels: wraps, no sideways scroll at 390 and 1440. |
| Keyboard | Tab order box, file, Check, table, Save; Enter in the box adds a line, never saves; focus moves to the counts line after Check and to the saved sentence after Save; Esc closes only when nothing unsaved is typed. |

Eval: PW `UIT-BL1006-13` to `UIT-BL1006-16` (empty and no connections; loading, 503 and 429; long list of 100; keyboard order and focus), at 1440 and 390, dark and light. Footnote: states need `UIT-` style flows per `docs/prototypes/PIPELINE.md` step 10 (the "reachable" and the screenshot step, `docs/prototypes/PIPELINE.md` section "Step 11" and the step-10 row of its table).

**REQ-020 Plain words for a first-time investigator.** Rules (from `docs/prototypes/KNOWN-CONFUSIONS.md` and the pipeline): at most 120 visible words on the first screen at 1440x900; a label at most 8 words; a sentence at most 20 words; jargon (link, keeper, source id, collection) explained behind a "?" not inline; use "saved connection" for the login and "source" or "saved source" for one database and collection, never "link", "seat", "RC Agent", "mark" or "policy" (the screen says "AI agent"); one focal point; numbers over prose; the same word for the same thing everywhere ("saved", "open"). Eval: `node tools/prototypes/precheck.mjs <prototype html>` exits 0 (P-01); the built screen is compared to the approved prototype by the hard gate `node tools/prototypes/fidelity-gate.mjs --gate bl-1006-bulk-add` and `node tools/prototypes/attest.mjs --slug bl-1006-bulk-add` writes `docs/prototypes/fidelity/bl-1006-bulk-add.attest.json` (P-04); PW `UIT-BL1006-17` counts first-screen words at most 120.

**REQ-021 Accessible.** The table has real headers; each control has a name; focus is visible; no information by colour alone. Eval: PW `UIT-BL1006-18` (axe via `tools/e2e/specs/a11y.spec.ts` pattern: zero serious or critical violations on the screen).

### Real data

**REQ-022 Works on the real data path.** Check and Save run against the owner's real saved connections and real list. Nothing is ticked in `docs/BACKLOG.md` until the live proof (P-06) records PASS. The real Save needs the owner's own typed go (BL-992). Eval: P-07 LIVE reads.

### Taking a save back, an unknown outcome, double clicks, size and count messages, line numbers, starter names (first goldfish round)

**REQ-023 The screen says how a saved source is taken away.** After Save the screen says where a saved source is removed today and that Save can be repeated safely: "Start tracing so a saved source opens, then remove it with the cross in the sources list. Forgetting its saved connection removes all its sources. Saving the same list again changes nothing." "Copy results" lists the names that were saved (the `results` rows, REQ-016). A bulk "Undo this save" and a remove control for a saved source that is not open are a new write door and are NOT built here (decision D-4). Trace: review CLU-10, context finding 8. Eval: PW `UIT-BL1006-19` (the sentence is present and names both ways; with the fixture, after tracing starts the cross of a saved source is reachable in at most 3 clicks from the home screen).

**REQ-024 An unknown outcome is said plainly, and the server finishes what it began.** If a Save gets no answer, the sentence is "We could not tell whether this saved. Press Check to see what is already saved." and focus goes to Check. The server finishes the apply loop even when the client goes away (the loop reads no request context; the one context use, the open-source names, is not cancelled by the client on apply). Trace: review CLU-11. Eval: PW `UIT-BL1006-20` (abort after send, then Check shows `already-saved` rows); GO `TestImportListApplyFinishesAfterClientCancel` (define, P-02: a request whose context is cancelled in the middle saves every row and the next dry run reports them `already-saved`).

**REQ-025 One click, one Save.** Save sets its busy state in the same frame as the click, so a second click is ignored. Two windows saving the same list at once: the second shows the rows as `already-saved`, not as an error. Trace: review CLU-29. Eval: PW `UIT-BL1006-21` (a double click sends one apply request); GO `TestImportListTwoSimultaneousApplies` (define, P-02: two applies run together; saved plus already-saved equals the entries and no row is `failed`); NODE test "a second Save while one runs sends nothing" (define, P-03).

**REQ-026 Too many entries and too big a file say what to do.** Over 100 entries: "We found N entries. Split the list into lists of 100 or fewer." (N comes from the answer's `count`, a number only; the command line keeps its own sentence). Over 256 KiB: the browser says the file size and "The limit is 256 KiB. Split the list into lists of 100 or fewer." before reading it. Trace: review CLU-30 (the count part holds only for a list under 256 KiB, because a bigger one is refused by size first; so the size sentence covers the 5,000-entry case). Eval: GO `TestImportListTextTooManyCarriesTheCount` (define, P-02), `TestFileErrorCarriesTheCount` (define, P-08); NODE test "the too-many and too-big sentences say what to do" (define, P-03); PW `UIT-BL1006-22` (a 150-entry list shows "150" and "Split"; a file over 256 KiB shows its size and "Split", with no request sent).

**REQ-027 A secret-like key names its line.** The 422 answer carries `line` (the line of the first refused key, a number) and `word` (the fixed matched word); never the key's spelling and never a value. The screen says "Line 12 has a field Unravis will not take (password). Nothing was saved." The command line keeps its existing message byte for byte (the person has the file at hand). Trace: review CLU-31. Eval: GO `TestSecretFieldErrorCarriesTheLineAndWordOnly` (define, P-08), `TestImportListTextSecretRefusalCarriesTheLineNumberOnly` (define, P-02); PW `UIT-BL1006-05` asserts the line number and no secret sentinel.

### The source manager (D-1 custom, new 2026-12-08)

**REQ-030 The agent reads every saved source it may read.** A read through the audit tools (MCP, Code mode, CLI) that names a saved source which is closed opens it first. At most 8 sources are open at a time (`audit.MaxSources`, `internal/audit/models.go:13`); when a ninth is needed the open source used longest ago is closed and its saved link is kept. A read is never refused because of the cap. Two read paths exist and are different: the audit tools need the source open (this REQ); `ops_live` reads a saved MongoDB connection through the key keeper without opening a source and needs the BL-1007 allow step (UNVERIFIED how many of the 30 sources each path will use; the owner's answer covers the audit tools). Trace: owner answer D-1. Eval: Go `TestManagerOpensASavedSourceOnDemand`, `TestManagerClosesTheLeastRecentlyUsedAtTheCap` (define, P-09).

**REQ-031 The agent can see saved closed sources.** `audit_list_sources`, `unravis audit sources list` and `unravis.audit_list_sources` list saved sources with a `state` of `open`, `saved` or `cannot-open` (and a reason from a closed set). Eval: Go `TestListSourcesShowsSavedClosedSources` (define, P-10).

**REQ-032 A scoped host sees and opens only its grant.** The manager never opens, and the list never shows, a source outside the caller's grant. Eval: Go `TestManagerNeverWidensAScopedGrant`, `TestListSourcesScopedHostSeesOnlyItsGrant` (define, P-09, P-10).

**REQ-033 Help in the three doors.** The CLI, MCP and Code mode help text say in plain words: saved sources open when read; at most 8 open at a time; the least recently used closes; closed sources stay saved; a slow source waits, it does not fail; one question can name at most 8 sources. Eval: Go `TestBL1006HelpExplainsTheOpenCapInEveryDoor` (define, P-11).

**REQ-034 A slow or unopenable source never reads as "cap reached".** A slow open waits with no new time limit; an unopenable source says its own reason (`no-stored-password`, `keeper-stopped`, `unreachable`, `grant-missing`). Eval: Go `TestBL1006SlowOpenWaitsAndNeverFails`, `TestBL1006UnopenableSourceNamesItsOwnReason` (define, P-12).

**REQ-035 Rotation never deletes a saved source.** Eval: Go `TestBL1006NoSourceIsEverDeletedByRotation`, `TestManagerCloseKeepsTheSavedLink` (define, P-12, P-09).

**REQ-036 The three doors agree.** Eval: Go `TestBL1006DoorsOpenAClosedSource` (define, P-12).

## Non-goals

CSV; editing or deleting saved sources, one by one or in bulk (D-4 B is a separate item); opening sources; raising caps; MCP or Code mode twin; a scheduler or agent; showing any connection address, user or password; checking that the collection exists (needs a connection).

## Footprint

No recorder, no collector, no timer. Cost per use: one request each for Check and Save; at most 100 entries and 256 KiB; the server work is the existing `planImport` loop over memory plus the saved-connection and link store reads. Measurement: the response time of `POST /api/sources/import-list` on a 100-entry list under the existing server test (`TestImportListStopsAtTheLinkLimitWithoutEvicting` fixtures); budget: no new background work (`grep -rn "time.NewTicker\|go func" internal/server/sources_import.go` returns nothing new). No `throttled` marker is needed (not a collector).

## Plain-English copy rules

`docs/prototypes/KNOWN-CONFUSIONS.md` is read at step 0 of the prototype. Lines that apply: the 2026-11-27 "too much text" and "wall of text" rows (text budget, one in one out, jargon behind a "?"); the 2026-12-03 "one huge scrollable form" row (a short flow, not one long form); the 2026-12-04 flow-continuity row (after Save the next step is visible; count clicks); the 2026-12-07 row (the screen must not drop what the old one did). Proposed new row for the owner's list, to add when the prototype is reviewed: `link, source, connection` are three words for three things in this feature; the screen uses "saved connection" (a login) and "source" (one database and collection) and never "link".
