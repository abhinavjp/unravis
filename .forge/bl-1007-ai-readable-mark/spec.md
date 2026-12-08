# BL-1007 AI-readable mark screen: spec

Traced to: Goal (`context.md`), decisions D-1 to D-5 (recommended options assumed until the owner answers), evidence rows in `context.md`. **exists** = found by grep at `e17e9178`; **define** = the named packet writes it.

Legend: `GO` = `go test <pkg> -run <Name> -count=1` passes; `PW` = the Playwright title starting with the id, run by `powershell -File tools/e2e/run-e2e.ps1 -Only <id>` (under 90 seconds); `NODE` = `node --test web/tests/<file>` passes.

## Requirements

### What the window shows

**REQ-001 Reached by clicks.** A person gets to the state and the panel by clicks from the home screen. Trace: Goal 4, completeness gate R1. Eval: PW `UIT-BL1007-01`.

**REQ-002 One truthful state per saved MongoDB connection.** Each row says one of: not allowed; allowed (database.collection, the reads, when, change number); out of date ("saved again after it was marked: the agent is refused until it is marked again"); mark whose connection is gone (can be taken away). The state comes only from the key keeper's list (`ops.marks`) joined with the saved connections; it never says "allowed" when the keeper could not be read or `current` is false. Trace: finding 4 and 6. Eval: GO `TestAIReadableRouteJoinsMarksAndSavedConnections` (define, P-03: allowed, stale, orphan, unmarked rows); GO `TestAIReadableRouteFailsClosed` (define, P-03: unreadable policy gives `available:false`, no row marked); PW `UIT-BL1007-02`.

**REQ-003 The states of the whole feature.** No key keeper (per-user layout): "needs the shared install"; keeper stopped or not trusted: "cannot be read now, nothing is allowed meanwhile"; policy unreadable: same sentence plus "nothing is marked or served"; no MongoDB connections; none marked; some marked; 64 marked (limit sentence); demo build. Eval: GO `TestAIReadableRouteStates` (define, P-03); PW `UIT-BL1007-03`.

**REQ-004 What the agent can read, in plain words.** One short block says: only the reads you tick; only this database and collection; typed read-only questions, never a query written by the agent; no passwords, no addresses, no user names, no raw records or payloads; names of controllers, actions and URL paths are shown to the agent as data it must not obey; answers are capped (500 rows, 50 groups, 2 MiB, 60 seconds on the keeper side; about 96 KiB through MCP; 12 calls a minute, one at a time). The saved sign-in must be read-only and the keeper checks that on every read. Trace: BL-1007 text, `internal/mcp/ops.go:702`, `docs/ops/OPS-READER-SPEC.md:151`. Eval: NODE `web/tests/ai-readable.test.cjs` test "the reads have a plain sentence each and the block names the limits" (define, P-04); PW `UIT-BL1007-04`.

**REQ-005 A visible mark on the list.** A saved MongoDB connection that is allowed and current shows a chip (icon and the words "AI can read") on its card in the Connections page and on its row in the open-sources popover; a stale one shows "AI blocked: out of date". Never colour alone. Eval: PW `UIT-BL1007-05`.

**REQ-006 The audit line.** After a change the card shows when it was allowed or taken away and the change number (the policy generation), and says the key keeper also logged which administrator did it. The keeper really writes that line for mark and unmark. Trace: BL-1007 text "and the audit line", D-4 A. Eval: GO `TestOpsMarkAndUnmarkWriteAKeeperAuditLine` (define, P-02: an administrator's mark and unmark each give an `AuditEntry` with `Op` `ops.mark` or `ops.unmark`, the record id, the caller's SID and outcome `ok`, and no database, collection or reads in it); PW `UIT-BL1007-06`.

### Who may turn it on, and why the AI cannot

**REQ-007 Only an administrator can change a mark, and the window has no control that does.** The window offers no button that writes. The keeper refuses a non-elevated caller, SYSTEM and session 0. The screen says: "Only an administrator signed in to Windows on this PC can change this. Never run an AI agent in the administrator terminal." Trace: BL-1007 "who may turn it on", spec section 6. Eval: GO `TestOpsMarkOperationsAreForAnAdministratorOnly` (exists, `internal/keeper/opspolicy_test.go:91`); GO `TestAIReadableRouteHasNoWriteMethod` (define, P-03: POST, PUT, PATCH and DELETE on the route answer 405); PW `UIT-BL1007-08` (the whole flow sends no request other than GETs and the reads of REQ-014).

**REQ-008 The AI it grants cannot set it.** There is no MCP tool, Code mode function, automation grant, sandbox binding, dashboard write route or window control that names the policy-writing operations. The guard that makes a new door show up in review stays exactly as it is. Trace: Parity written reason (`plan.md`). Eval: GO `TestOnlyTheCommandAndTheKeeperNameThePolicyWrites` (exists, `internal/clicore/cmdtree/sources_aireadable_test.go:361`) passes with the file unchanged: `git diff --name-only origin/develop -- internal/clicore/cmdtree/sources_aireadable_test.go` prints nothing; GO `TestAIReadableIsNotAnMCPToolAndTheHelpSaysWhy` (exists, `:399`); GO `TestMatrixIsTheSpecTable` (exists, `internal/clicap/matrix_test.go:277`; rows `sources.aireadable.mark` and `unmark` stay `{d,a,d,d,d}`, the `list` row becomes `{a,a,d,d,d}`); GO `TestMCPAndSandboxNeverRunAdminOps` (exists, `:108`); GO `TestBindingToolsAreTheCatalog` (exists, `internal/mcp/bindings_test.go:16`); GO `TestBL1007NoAIReadableWriteDoor` (define, P-06: walks `mcp.Catalog()`, `mcp.CodeCatalog()` and `bindings.Types()` for the words `aireadable`, `ai_readable`, `ai-readable` and `mark`, asserts `clicap.Gate` is false for `sources.aireadable.mark` and `.unmark` on GUI, CLIAuto, MCP and Sandbox and true for CLIHuman, and scans every non-test Go file under `internal/server`, `internal/mcp`, `internal/clisrv`, `internal/codemode` for `Marks(`/`Mark(`/`Unmark(` calls on a keeper client other than the one read helper); GO `go test ./internal/capabilities -count=1` (drift set still six changing commands, `drift_test.go:407`).

**REQ-009 The command the screen prepares is safe to paste.** The screen builds the command only from: the connection id (`^[A-Za-z0-9][A-Za-z0-9._-]{0,63}$`, no `..`), the database (`^[A-Za-z0-9_-]{1,120}$`), the collection (`^[A-Za-z0-9_.-]{1,120}$`, not starting `system.`) and the eight read names. A value that does not match gives no command and the sentence "This name has characters the screen will not put in a command. Use `unravis sources ai-readable mark --help`." The connection label, the address and any text from the keeper are never put in a command. The command is shown as text, never run by the window, and has no `&`, `|`, `;`, `%`, `^`, `` ` ``, `$`, quotes or newlines inside any value. Trace: finding 8. Eval: NODE `web/tests/ai-readable.test.cjs` tests "a value with a shell character gives no command" (cases `a&calc`, `x%PATH%`, `"x`, `x;y`, `` `x ``, `$(x)`, a newline), "the command equals the CLI's accepted shape", "the label is never in the command" (define, P-04).

**REQ-010 The handoff is three plain steps with one check.** Step 1 open a terminal as administrator (how, in Windows words); step 2 paste the command; step 3 press "I ran it" and the screen reads the keeper again. If the keeper refused (not elevated), the screen cannot know why; it says "Still not allowed. Check the terminal said Run as administrator." Eval: PW `UIT-BL1007-07` (steps, the check, the refusal case).

**REQ-011 Marking several at once is one pasted block.** With D-3 A, ticking N connections shows "Copy N commands": N lines, each passing REQ-009, one per connection; nothing runs as a batch inside the window. Eval: NODE test "N commands for N connections, none for a bad one" (define, P-04); PW `UIT-BL1007-07`.

**REQ-012 One mark per saved connection, said once.** The panel says one saved connection lets the agent read one database and collection, and that marking again replaces the earlier choice; to let the agent read a second database on the same server, save a second connection. Trace: finding 3, D-2 A. Eval: NODE test "the one-mark sentence is shown" (define, P-04).

### Parity, honesty, load

**REQ-013 Untrusted text stays text.** A label a person typed is scrubbed by the route (same cleaning as the CLI list) and rendered as text, never as markup; the answer marks it untrusted. Eval: GO `TestAIReadableRouteScrubsLabels` (define, P-03: markup, control characters, a bidi mark and a 10,000-character label); PW `UIT-BL1007-09` (a label of `<img src=x onerror=...>` shows as text).

**REQ-014 The window reads, never polls.** One keeper read on opening, on Refresh and on "I ran it" (not more than once in 5 seconds); no timer. The route reuses the keeper's own read class and rate limit. Eval: PW `UIT-BL1007-10` (at most 3 GETs of the route in the whole flow).

**REQ-015 The effect is readable.** After a mark, `unravis ops live --source ID --op coverage` and MCP `ops_live` answer for that source; after unmark both answer the one fixed refusal. The screen names `ops_live` and `unravis ops live` as the way to see the effect and never runs them. Eval: LIVE in P-08 (names the host and the reads); GO `TestOpsLive` family exists for the fake keeper (`internal/clicore/cmdtree/ops_live_test.go`, run `go test ./internal/clicore/cmdtree -run OpsLive -count=1`).

**REQ-016 Parity as written, and the route has a twin.** The CLI twin of the screen's read is `unravis sources ai-readable list` (exists). Eval: GO `TestAIReadableRouteFieldsMatchTheListSchema` (define, P-03: every field of every row of the route is a field of `internal/clicore/schemas/sources.aireadable.list.json`, and the allow-list drops any other); parity row `GET /api/keeper/ai-readable cli sources.aireadable.list` in `internal/server/testdata/parity-routes.txt` with `TestBBRS3RoutesHaveParityEntry` (exists, `internal/server/parity_routes_test.go:91`); the PR `## Parity` section checked by `node tools/ci/check-parity-answer.mjs --base origin/develop --pr-body-file <file>` exits 0.

**REQ-017 Nothing the Connections page did is lost.** Saved MongoDB cards keep Use settings and Forget; the SQL rows, Test, the keeper card, the 40-connection count and the Blackbox fix buttons work as before. Trace: KNOWN-CONFUSIONS 2026-12-07 row. Eval: PW `sources-limit.spec.ts` and `ui-connect-mongo.spec.ts` and `keeper.spec.ts` still pass.

### States, words, access, real data

**REQ-018 States and keyboard.** Each of REQ-003's states, plus loading (the check after "I ran it"), a long label (wraps, no sideways scroll at 390 and 1440), 30 rows, keyboard (Tab order card, panel, reads, copy, "I ran it"; focus returns to the card; Esc closes the panel; the copy button announces "Copied"). Eval: PW `UIT-BL1007-11` to `UIT-BL1007-14` at 1440 and 390, dark and light.

**REQ-019 Plain words.** Word budgets as in `docs/prototypes/PIPELINE.md` (at most 120 visible words on the first screen at 1440x900; labels at most 8 words; sentences at most 20); the words "saved connection" and "AI agent" and "allowed", never "link", "mark" or "policy" in primary text; "key keeper" explained behind a "?"; the eight reads as plain questions (for example slowest: "the slowest calls"). Eval: `node tools/prototypes/precheck.mjs <prototype>` exits 0 (P-01); fidelity gate (P-05); PW `UIT-BL1007-15` first-screen words at most 120.

**REQ-020 Accessible.** Real headings, named controls, visible focus, no information by colour alone. Eval: PW `UIT-BL1007-16` zero serious or critical axe violations.

**REQ-021 Works on the real data path.** The state comes from the real key keeper on the owner's PC; the change is made by the owner in his own elevated terminal; the effect is read through `ops_live`. Nothing is ticked before P-08 records PASS; no AI or builder runs `mark` or `unmark` for him. Eval: LIVE reads in P-08.

## Non-goals

A switch in the window (D-1 B is a later item); SQL sources; changing the policy format, limit or eight reads; reading the keeper's audit log in the window; a name of the administrator on the audit line (D-4 B); an MCP or Code mode twin; deploying to a server; Salt.

## Footprint

No collector, no timer. One `ops.marks` call per open, Refresh and "I ran it", answered from a sealed file read whole (`opspolicy.go:readLocked`, at most 256 KiB, 64 marks) plus the saved-connection list. Budget: at most 3 route reads in a flow (REQ-014); the route does no work on its own. Measurement: the node and Playwright counts above; `grep -rn "time.NewTicker\|go func" internal/server/ai_readable.go` prints nothing. No `throttled` marker (not a collector).

## Plain-English copy rules

From `docs/prototypes/KNOWN-CONFUSIONS.md`: text budget, one in one out, jargon behind a "?" (2026-11-27 rows); a short flow, not one long form (2026-12-03 row); flow continuity, count clicks, the next step is visible after "I ran it" (2026-12-04 row); nothing the old screen did is lost (2026-12-07 row). Proposed new row for the owner's list: in this feature "link", "source", "connection", "mark" and "policy" are different things to the code and one thing to the reader; the screen says "saved connection" and "allowed".
