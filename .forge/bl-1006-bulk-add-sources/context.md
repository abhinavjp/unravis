# BL-1006 Bulk add of audit sources screen (R6): context

Words used here (plain meaning): **RC Agent** = the AI agent that investigates the Live servers (not the release candidate number); **rc.85** = release candidate number 85 of Unravis; **source** = one database and collection that Unravis reads; **saved connection** = the saved login to a MongoDB server (a person saves it once in the Connections drawer; limit 40); **saved source** = a source that is saved in the list but not open yet (limit 64; at most 8 open at once); **key keeper** = the Unravis service that holds saved passwords; **the doors** = the command line, MCP and Code mode; **JSON** = a plain text file with braces and quotes, the only list format the command line reads.

## Goal

**Problem.** About 30 live audit databases must be connected for the RC Agent (requirement R6). Today that is possible only from a terminal: `unravis sources import-list --file FILE [--yes]` (BL-962). You and a first-time investigator work in the window. There is no screen, so the 30-source job is one by one in the window, which "does not scale" (R6 Why).

**Outcome.** A screen where a person pastes a list or chooses a file, presses Check, reads a result table (POS, name, status, detail; one bad row never stops the others), and presses Save. The screen says in plain words that saved sources open when tracing starts and that at most 8 are open at once. The list never holds a secret; a password-like field refuses the whole file, exactly as the CLI does. The screen calls the same route as the CLI (`POST /api/sources/import-list`).

**Done when** (all on the real data path, owner rule 2026-11-12):
1. On your PC, with your real saved connections, Check on your real list gives the same per-row statuses and counts as `unravis sources import-list --file F -o json`.
2. Your step: type "go save the list" in chat before the first real Save (the command line has the same rule, owed under BL-992). Then Save writes the links; running Check again shows `already-saved` for every saved row and the counts unchanged.
3. A file with a password-like field is refused whole on the screen, nothing from it is shown, kept, logged or sent on.
4. MCP and Code mode have no way to save a list (denied by design), and a test still proves it.
5. A person reaches the screen by clicks from home, proven by a Playwright test that starts at home.

**Not in scope.** A new collector or agent. CSV or other list formats (JSON only, same as the CLI). Saving a connection's password (that stays the single add in the Connections drawer). Raising the 8-open cap itself (D-1: the cap stays; Unravis manages it). Since 2026-12-08, opening saved sources on demand IS in scope (P-09 to P-12). An MCP or Code mode twin (denied by design). Editing or removing saved links in bulk.

## Evidence (locators)

| Fact | Where |
|---|---|
| Item text, parity text, "live save owed (BL-992)" | `docs/BACKLOG.md:1257` (BL-1006), `:1157` (BL-962), `:1217` (BL-992), `:1262` (BL-1011) |
| Requirement R6 and its Done-when ("audit_list_sources returns every Live environment") | `docs/research/rc-agent-grooming/source/Unravis-Developer-Requirements.txt:222-228` |
| The route exists, one POST, reserved name `import-list` | `internal/server/routes.go:207-208`; parity row `POST /api/sources/import-list cli sources.import` at `internal/server/testdata/parity-routes.txt:177` |
| Handler: dry run unless `apply`; one import at a time; 429 on too many applies; every entry re-checked; no connection opened; only counts logged | `internal/server/sources_import.go:66-117` (`importSourceList`), `:79` rate limit, `:85` `importMu`, `:110` `sourcelist.Check`, `:150` `planImport` |
| Statuses: valid, saved, already-saved, name-taken, invalid, unknown-connection, no-credentials, capacity, failed | `internal/server/sources_import.go:24-34` |
| Answer: `applied`, `results[]`, `links`, `maxLinks`, `maxOpen` | `internal/server/sources_import.go:49-63` |
| The request has NO `text` field; unknown fields give 400 "Request body has a field this server does not know" | `internal/server/sources_import.go:42-47`, `internal/server/server.go:1029-1055` (`decodeJSON`) |
| Whole-file refusal (secret-like key, bad JSON, empty, over 100 entries, over 256 KiB) is done only by `sourcelist.Parse`, which only the CLI calls | `internal/sourcelist/sourcelist.go:81` (`Parse`), `:135` (`SecretFieldError`); `internal/sourcelist/secrets.go` (`SecretWord`, `LooksLikeAddress`); CLI call at `internal/clicore/cmdtree/sources_import.go:139` |
| File shape, limits: 100 entries, 256 KiB, fields name, kind, connection, database, collection, label | `internal/sourcelist/sourcelist.go:25-27,59-65` |
| CLI output: POS, NAME, STATUS, DETAIL, counts, links, maxLinks 64, maxOpen 8; exit 6 (dry run would save), 7 (an entry refused), 2 (usage or secret), 3 (app not running) | `internal/clicore/cmdtree/sources_import.go:148-215`, help text `:34-62` |
| The CLI reaches the route through an allow-listed in-process POST with the dashboard's own token | `internal/clisrv/sources_import.go:19-62` (`importPath`, `NewInternalPOST`), `internal/clisrv/handler.go:232,291` |
| Denial for MCP, Code mode, automation, sandbox | `internal/clicap/matrix.go:75-77` (row `sources.import`: `Gui: Deny, Human: Allow, Auto: Deny, MCP: Deny, Sandbox: Deny`), pinned by `internal/clicap/matrix_test.go:277-298` (`TestMatrixIsTheSpecTable`), `:108` (`TestMCPAndSandboxNeverRunAdminOps`); no import tool exists in the 33-tool catalog (`internal/mcp/bindings_test.go:16`, `TestBindingToolsAreTheCatalog`); the commands that change something are pinned as a set in `internal/capabilities/drift_test.go:407` (`sameSet`, inside `TestCommandExamplesUseRealCommandsAndOptions`, which starts at line 345); this item adds no changing command, so it never edits that file (BL-1010 P-14 owns the set) |
| `Gui` cell is documentation, not enforced at run time: only the `CLIHuman` column is checked | `internal/clisrv/handler.go:232` (the only `clicap.Gate` call in non-test code) |
| 8-open cap: at most 8 sources are held open; the keeper refuses the 9th | `internal/audit/models.go:13` (`MaxSources = 8`), `internal/keeper/auditrepo.go:219-222`, `web/src/lib/appState.svelte.ts:291-292,1465` |
| 64 links, 40 connections, no eviction on bulk import | `internal/sourcelinks/sourcelinks.go:23-27`, `web/src/lib/lanes.ts:22` (`CONNECTION_LIMIT = 40`) |
| Existing place for saved connections: `ConnectionsPage` (SQL and MongoDB rows, "+ MongoDB" button) | `web/src/components/sources/ConnectionsPage.svelte:28,172-186`; hosted in `web/src/components/sources/SourcesHub.svelte:46` (tab list); also the global `web/src/components/ConnectionsDrawer.svelte` |
| Existing 3-step pattern (Choose, Check, Result) to match | `.forge/import-popup/plan.md` (the case-file Import popup); do not copy its code |
| Tests that already prove the backend | `internal/server/sources_import_test.go:87,104,141,185,232,263,306,334`; `internal/clisrv/sources_import_test.go:30,81,106,145,203`; `internal/clicore/cmdtree/sources_import_test.go:94,134,178,292`; `internal/sourcelist/sourcelist_test.go:42,74,97` |
| Dashboard log line `source_list_imported` carries counts only and no actor | `internal/server/sources_import.go:118-119` (`h.event`); actor naming is BL-955 (`docs/BACKLOG.md:837`) |
| Research: primary-source pass | `docs/research/rc-agent-grooming/research/E-bulk-import-and-access-marks-primary.md` |

## Findings that change the plan (read first)

1. **The screen cannot reuse the CLI's whole-file check as it is.** `Parse` runs in the CLI, then the CLI sends already-parsed entries. A browser that sends entries would have to parse the file itself (a second copy of the secret-word rule in TypeScript, which can drift). Plan: the same route also accepts the raw file text (`text`), so the server runs the one `sourcelist.Parse`. This keeps one rule in one place and still "calls the same route".
2. **(Answered 2026-12-08, D-1 custom: see decisions.md and packets P-09 to P-12.) R6's Done-when cannot be met for ~30 sources through `audit_list_sources` as it is today.** Only 8 sources are open at once (keeper `auditrepo.go:219`), and a bulk save opens nothing (`sources_import.go:20-23` comment, help text). `audit_list_sources` is the open-source list; whether it also lists saved-but-closed links is `UNVERIFIED` (grep ran: `grep -rn "audit_list_sources" internal/mcp` shows the tool reads the repository's open `Sources`; it was not opened in this pass). The RC Agent's real path for 30 sources is the AI-readable mark plus `ops_live` (BL-1007), which reads a saved MongoDB connection through the Keeper without opening it. This is owner decision D-1.
3. **Requirement R6 asks for `host` in the list; the CLI design refuses any address** (secret-like key `host`, `uri`; `secrets.go`). The password and address live in the saved connection; the list names it. The environment name `Norfolk_Live` becomes the stable name `norfolk-live` (3-48 lowercase letters, digits, hyphens) with `label` keeping `Norfolk_Live` for display. The screen's help must say this once.
4. **The saved connection must exist first.** `unknown-connection` and `no-credentials` are the common first-run failures. So the screen offers "Start from my saved connections": it fills the `connection` column of an example file from the saved connection names (label and id only, from `GET /api/connections/recent`, never address or password).
5. **Only the command line is gated at run time.** The matrix `Gui` cell is not enforced (`handler.go:232`), so flipping `sources.import` `Gui` from Deny to Allow is documentation plus a golden test edit (`matrix_test.go:295`), not a new door. The door the screen uses is the existing route behind the dashboard session token, the same one the single add uses.
6. **No actor on the audit line.** The server event does not say who called. Add `actor` (`ui` for a browser call, `cli` for the in-process call) so the audit line names its door (BL-955 wants this for every write). The actor is NEVER read from a request header (any page script holding the token could claim `cli`). It is a value that only the in-process caller can put on the request context, through the one helper `audit.WithActor` / `audit.ActorFrom` that BL-1010 P-06 writes in `internal/remote/audit` (`.forge/bl-1010-central-pull/packets/P-06-audit-actor.md` Changes 4; the default is `ui`). BL-1006 P-02 therefore depends on BL-1010 P-06 and must not define a second helper (review ADV-21).
7. **Two refusals need numbers the parser does not give today.** `sourcelist.Parse` stops at the first secret-like key and knows neither its line nor the count of a too-long list (`internal/sourcelist/sourcelist.go:81-135`: `FileError` holds only `Code` and `Message`). A plain screen sentence ("Line 12 has a field Unravis will not take", "We found 150 entries") needs them. New packet P-08 adds `Line`, `Word` (the fixed matched word, never the key text) and `Count` to `FileError`; the CLI messages stay byte for byte.
8. **A saved source that is not open has no remove control today.** `DELETE /api/sources/{id}` drops a link only for a source that is open now (`internal/server/reconnect.go:431-452`, `dropLinkOfSource` does nothing when the source is not open and `repo.DeleteSource` then answers not found); the only other way a link goes is forgetting its saved connection (`internal/server/server.go:674-686`, `links.Forget`). So after a wrong Save the plain way back is: start tracing so the source opens (at most 8 at once), then remove it with the cross in the sources list, or forget the saved connection (that removes all its sources). A per-source "remove a saved source" is a new write door: owner decision D-4.
9. **A built screen of a registered prototype goes through the hard fidelity gate, not the sampled check.** `tools/prototypes/fidelity.mjs` says "Deprecated for registered prototypes. Use fidelity-gate.mjs"; the gate, `tools/prototypes/attest.mjs --slug`, the packets ledger `docs/prototypes/fidelity/<slug>.packets.json` (each packet a `hubJob` id) and `docs/ui/entrypoints.json` (every route needs one entry; `internal/server/entrypoints_test.go` fails without it) are in P-04.
10. **The demo build refuses the route** (`TestImportListDemoIsRefused`, `internal/server/sources_import_test.go:334`), so the Playwright spec answers `POST /api/sources/import-list` and `GET /api/connections/recent` with fixtures through `page.route` (other specs do the same, for example `tools/e2e/specs/bb-charts.spec.ts`). It says MOCK; the real answer is proved in P-07.

## What is unavailable

- A real MongoDB, the installed app and the owner's real list: this pass is read-only and on a freshly cut worktree. Nothing here is live-verified.
- How to list saved source links read-only without the screen: `UNVERIFIED` (`grep -rn "links.List" internal/server` shows only internal uses; no GET route lists links).
- The owner's real list of about 30 names and which saved connection each uses: needed at live proof (P-07).
- `audit_list_sources` behaviour with saved but closed links: see finding 2.

## Impact coverage

| Area | Effect |
|---|---|
| Actors | The person at the window (owner, investigator). The RC Agent and any AI host get nothing new. |
| States | No saved connections; keeper stopped (a saved connection's password is in the keeper, `importFailure` 503); app locked; demo build (503 "not available"); empty text; file refused whole; some rows refused; all rows valid; saved; already saved; capacity (64); apply rate limit (429). |
| Permissions | Same as the single add: the dashboard session token. Not available to MCP, Code mode, automation or the sandbox. |
| Integrations | Saved connections store (reads names and ids only), source-link store (`AddNoEvict`), reconnect pass opens saved links later (`internal/server/reconnect.go:511`). |
| Regressions | The CLI path must stay byte-for-byte the same (`TestBL962BulkSourceImport`, `internal/clicore/cmdtree/sources_import_test.go:292`); the 8-open cap and the no-eviction rule must not move; route table and parity file must stay in step (`internal/server/parity_routes_test.go`); the capability golden files (`internal/capdata`, `docs/llms.txt`) do not change when the matrix `Gui` cell flips (grep of `internal/capdata` and `internal/capabilities` for `Gui` found nothing), so no generated file is in any write scope. |
| Footprint | No collector, no timer, no polling. One POST per Check or Save, bounded by 100 entries and 256 KiB (1 MiB request cap, `server.go:1035`). Applies are rate limited (`h.adds.allow`). |
| Security | The secret-refusal path and the file text handling touch the credential rule: needs the Opus security review packet P-06 (see plan). |

## Open human decisions

D-1 What "done" means for R6 given the 8-open cap. D-2 List format and where the list comes from (JSON only vs also CSV). D-3 Save when some rows are refused. D-4 Taking a whole Save back (a new remove door, or not). Layout, wording and placement wait for the prototype. See `decisions.md`.

## Owner answer 2026-12-08 (D-1, custom)

The RC Agent must read ALL the saved sources it needs; Unravis manages the 8-open cap (open on demand, close the least recently used, queue a slow read, never fail because of the cap) and the CLI, MCP and Code mode help explains it. Verified in code today: `audit_list_sources` lists only open sources (`internal/mcp/tools.go:118-139`, note "Only currently connected sources are available"); the cap is `audit.MaxSources = 8` (`internal/audit/models.go:13`) enforced at `internal/keeper/auditrepo.go:219-222`; the same number also limits how many sources ONE query may name (`internal/audit/query.go:11`). Not verified: why 8 was chosen (no comment or document found); what exactly the cap protects (see the questions in `docs/research/rc-agent-grooming/REPLAN-2026-12-08.md`).

