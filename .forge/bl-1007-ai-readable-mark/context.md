# BL-1007 AI-readable mark screen (R4, OPS-UI of BL-990): context

Words used here (plain meaning): **RC Agent** = the AI agent that investigates the Live servers (not the release candidate number); **rc.85** = release candidate number 85 of Unravis; **saved connection** = a saved login to a MongoDB server; **allowed for the AI agent** (the code says "AI-readable mark") = a setting kept by the key keeper that says this saved connection, one database and collection, and these typed reads may be used by the AI agent; **key keeper** = the Unravis background service that holds saved passwords and decides what an AI may read; **administrator** = a Windows user who opened a terminal with "Run as administrator" (the keeper checks that the terminal has administrator rights; the code calls this an elevated token); **UAC** = the Windows prompt "Do you want to allow this app to make changes?"; **change number** (the code says "generation") = a counter the keeper adds one to at every change of its list; **the doors** = command line, MCP and Code mode.

## Goal

**Problem.** Whether the RC Agent may read a saved MongoDB audit source is decided by an "AI-readable" mark held by the key keeper. Today it can only be set by an administrator in a terminal (`unravis sources ai-readable mark | unmark | list`, OPS-R4b-5B). Nobody can see in the window which saved connections the AI may read, what it may ask, or when that was allowed. You and a first-time investigator cannot answer "can the agent read this?" without a terminal.

**Outcome.** On each saved MongoDB connection, a clear state and one place to change it: "Let the AI agent read this" with who may turn it on (an administrator, through the key keeper), what the agent can read (typed read-only questions only; no passwords, no raw records), a visible mark on the list, and the audit line (when, which change number). The mark can be seen from the window without being settable by anything the mark grants access to.

**Done when** (real data path):
1. On your PC, with the real key keeper running, the screen shows exactly what `unravis sources ai-readable list -o json` shows (marked, current, database, collection, reads, markedAt, generation).
2. Your step: open a terminal with "Run as administrator", paste the command the screen shows, then press "I ran it" (only you do this; no AI runs it). Then the screen shows the new state; then `unravis ops live --source ID --op coverage` (and MCP `ops_live`) answers for that source, and after unmark is refused with the one fixed sentence.
3. Nothing in the window, the dashboard, MCP, Code mode, automation or the sandbox can set or remove a mark; a test still proves it (see `spec.md` REQ-007, REQ-008).
4. A person reaches the screen by clicks from home, proven by a Playwright test that starts there.

**Not in scope (changed 2026-12-08).** Setting a mark from the window WAS out of scope for the A design; the owner chose B (D-1), so a UAC helper is now in scope (P-10 to P-20) with its own spec and two Opus reviews. An MCP tool or Code mode function (denied by design). SQL sources (the reader serves MongoDB only, `docs/ops/OPS-READER-SPEC.md` section 6). Changing the keeper's policy format, the 64-mark limit, the eight typed reads or the image pin. Deploying anything on a server. A new collector or agent.

## Evidence (locators)

| Fact | Where |
|---|---|
| Item text and written parity reasons | `docs/BACKLOG.md:1258` (BL-1007), `:1207` (BL-990 OPS-UI), `:1215` (BL-991), `:1217` (BL-992), `:838` (BL-956) |
| Requirement text | R4 in the developer requirements is the headless dashboard (`source/Unravis-Developer-Requirements.txt:204-210`). The backlog files this mark under "R4" because the ops reader is the headless path (`BL-990`: "OPS-R4 AI-readable policy, Keeper rule, live read"). The status table is not on this PC: `UNVERIFIED` which R number the table uses for the mark. |
| The design: mark, fingerprint, checks in order, what the policy cannot do | `docs/ops/OPS-READER-SPEC.md:74-115` (section 6, 6a), `:137-151` (parity, UI row), `:182-195` (limits) |
| UI row of the spec: "'AI-readable' toggle on a source (Sources screen), CLI twin built, no MCP tool or Code mode function on purpose, prototype pipeline first" | `docs/ops/OPS-READER-SPEC.md:145` |
| CLI verbs, the administrator rule, the fixed words, the 64 limit, the eight typed reads | `internal/clicore/cmdtree/sources_aireadable.go:30-52` (words and exits), `:171-211` (`mark`), `:219-260` (`unmark`), `:268-345` (`list`, `aiReadableMerge`) |
| Keeper operations; who may call; marks bound to the content of the saved connection (address, user, auth source, TLS) | `internal/keeper/opspolicy_ops.go:67-110` (`opsMarkCaller`: not SYSTEM, must be `Caller.Elevated`), `:112-140` (`opsMarks`: any caller except SYSTEM), `internal/keeper/opspolicy.go:46-61,78-88` (`OpsMark`, `LinkFingerprint`), `internal/keeper/proto.go:103-106` |
| The keeper test that only an administrator can mark or unmark and an ordinary person can list | `internal/keeper/opspolicy_test.go:91` (`TestOpsMarkOperationsAreForAnAdministratorOnly`) |
| Policy file: sealed, generation number, fails closed, `DisallowUnknownFields`, 64 marks, 256 KiB | `internal/keeper/opspolicy.go:22-35,95-125` |
| The keeper's audit line: who (SID), op, record id, outcome; arguments never written | `internal/keeper/auditlog.go:16-31`; the mark handler sets `c.Record = a.ID` (`opspolicy_ops.go:81`) |
| What the agent reads through the mark: eight typed reads, no user, address, browser, payload or record text, 96 KiB answer, 12 calls a minute, one at a time | `internal/mcp/ops.go:702` (`ops_live` description), `docs/ops/OPS-READER-SPEC.md:151` |
| The denial: matrix rows closed to GUI, automation, MCP and sandbox, with the comment that the window has no toggle yet | `internal/clicap/matrix.go:78-84`, golden `internal/clicap/matrix_test.go:296-298` |
| The denial: **no Go file outside the keeper and the command package may name the policy-writing operations** (`OpOpsMark`, `OpOpsUnmark`, `"ops.mark"`, `"ops.unmark"`, and by substring `OpOpsMarks`) | `internal/clicore/cmdtree/sources_aireadable_test.go:361` (`TestOnlyTheCommandAndTheKeeperNameThePolicyWrites`); the substring `OpOpsMark` also matches `OpOpsMarks`, so a dashboard route may not name the list operation either |
| The denial: no MCP tool name holding `aireadable`, `ai_readable` or `mark`; help says why | `internal/clicore/cmdtree/sources_aireadable_test.go:399` (`TestAIReadableIsNotAnMCPToolAndTheHelpSaysWhy`) |
| The denial: the commands that change something are pinned | `internal/capabilities/drift_test.go:407` |
| The window's keeper wiring: `KeeperHub{Client}`, nil in the per-user layout | `internal/server/keeper.go:51-58`, `:343-370` (`keeperStatus`), route `internal/server/routes.go:132` |
| Existing UI places: saved connection cards (MongoDB rows), the source popover with keeper states | `web/src/components/sources/ConnectionsPage.svelte:28-60,172-186`, `web/src/lib/lanes.ts:176` (`mongoRow`), `web/src/components/SourcePopover.svelte:1-30`, `web/src/components/sources/KeeperCard.svelte` |
| Route trap: `GET /api/sources/{id}` is a prefix route, and `import-list` is a reserved source name for the same reason; a new `/api/sources/ai-readable` would need the same reservation | `internal/server/routes.go:207-221` |
| Research | `docs/research/rc-agent-grooming/research/E-bulk-import-and-access-marks-primary.md` section 3 |

## Owner answer 2026-12-08 (D-1 B)

The owner chose a real switch: pressing it shows the Windows administrator prompt (UAC) and a helper with administrator rights changes the setting. Finding 1 below (a button cannot set the mark) was the reason for option A; with B it becomes the design problem of P-10 and P-11. A precedent for starting an elevated helper exists in this repository: `internal/blackbox/elevate_windows.go` (`OSElevator`: `ShellExecute` verb `runas`, no `cmd.exe`, an answer file). Whether it can be reused is UNVERIFIED (P-10). The keeper still refuses a caller without an elevated token (`internal/keeper/opspolicy_ops.go:67-73`), so the keeper stays the real gate. Release rc.85 or later, never rc.84.

## Findings that change the plan (read first)

1. **A button in the window cannot set the mark, by design and by a second guard.** The keeper refuses any caller whose token is not elevated (`opsMarkCaller`). The dashboard is a normal user process, so a dashboard route that relayed a mark would be refused by the keeper. Making it work would need an elevated dashboard (rejected: it widens every route) or a UAC helper (new code that starts an elevated process from a web request; needs its own Opus review). And `TestOnlyTheCommandAndTheKeeperNameThePolicyWrites` fails on any file outside `internal/keeper` and `internal/clicore/cmdtree` that names the write operations. The recommended design (D-1 A) keeps this property: the window shows the state and prepares the exact command; the administrator runs it.
2. **Reading is allowed and useful.** `ops.marks` answers any non-SYSTEM caller (`opspolicy_ops.go:112`). The window can show real marks. The read must be a method inside package `keeper` (for example `Client.OpsMarks`), because the guard test also matches the substring `OpOpsMarks` in other packages.
3. **One mark per saved connection.** A mark is keyed by the saved connection's id; marking again with the same id REPLACES the earlier mark (database, collection, reads) (`opspolicy.go:Mark`, `sources_aireadable.go:198`). Bulk-added sources (BL-1006) may point many entries at one saved connection with different databases, but only one database and collection per connection can be AI-readable. About 30 AI-readable sources therefore need about 30 saved connections (limit 40, `lanes.ts:22`) or a keeper change. This is decision D-2. Whether the owner's 30 sources are on separate saved connections is `UNVERIFIED` (needs his data).
4. **A mark goes stale.** The mark binds the saved connection's address, user, auth source and TLS settings. If the connection is saved again with other settings, `current` is false and the reader refuses until it is marked again (`opspolicy.go:LinkFingerprint`, `list` prints `no (mark it again)`). The screen must say this, not show "allowed".
5. **Only MongoDB, only on the shared install.** Without the key keeper (the per-user layout, `h.keeper == nil`) there is no policy, no reader and no mark. The screen says so plainly.
6. **Fail closed.** If the policy file cannot be read, nothing is marked or served (`opspolicy.go:readLocked`, wire code `unavailable`). The screen must never show a connection as allowed when the read failed.
7. **Audit.** The keeper writes its own line for every mark and unmark (SID, record id, outcome, never the arguments). The window can show what `ops.marks` carries: when it was marked and the policy generation. Who (a name) is not in the reply; adding it changes the sealed policy format and the policy decoder refuses unknown fields (`opspolicy.go:readLocked`, `DisallowUnknownFields`), which would make an older build set the file aside. This is decision D-4. Whether a test already proves the keeper writes an audit line for mark and unmark is `UNVERIFIED` (grep ran: `grep -rn "OpOpsMark\|ops.mark" internal/keeper/*_test.go` found no audit assertion); P-02 defines it.
8. **A pasted command is an injection surface.** The collection name may hold characters the shell reads (`&`, `%`, quotes) and the CLI accepts them. The screen's command must be built only from values matching a strict pattern, else it refuses to show a command. Defined as REQ-009.
9. **The CLI flag for the reads is `--ops`, not `--reads`.** `unravis sources ai-readable mark --source ID --database NAME --collection NAME --ops OP[,OP...]` and `unmark --source ID` (`internal/clicore/cmdtree/sources_aireadable.go:195,258`). The command builder (P-04) copies those flag names; the earlier text of P-04 said `--reads`, which the CLI would refuse.
10. **The new route needs an entry in `docs/ui/entrypoints.json`.** `internal/server/entrypoints_test.go:170` (`TestEntrypointsCoverEverything`) fails for a route without one. P-03 adds `GET /api/keeper/ai-readable` with the `cli` entry `sources ai-readable list`; P-05 adds its `ui` click path. Adding a line to this file is append-only (SHARED-RULES R1b), so P-03 does not wait for a screen packet; P-05 is a lane U packet through `ConnectionsPage.svelte`.
11. **"Use settings" lives in `web/src/components/ConnectionsDrawer.svelte`** (the saved-connections card button; `loadRecent` in `web/src/lib/appState.svelte.ts:1128` keeps `savedConnectionId`). A warning before saving changed settings of an allowed connection needs a small edit of that drawer, which P-05 must not touch (REQ-017). It is a separate small packet, P-09, so P-05 stays small. A keeper read on every connections list would break the read budget (REQ-014), so the warning reads the same one-read route, not a flag on `GET /api/connections/recent`.
12. **The existing `ops_live` text names the mark.** The description of `ops_live` (`internal/mcp/ops.go:702`) says "marked AI-readable". So the denial test scans tool names, Code mode function names and input-schema keys for the words, and the descriptions only for the write operations (`ops.mark`, `ops.unmark`), never for the words `mark` or `ai-readable` (review NEW-50: `mark` must match as a whole word, so "marker", "markers" and "marked" pass).
13. **The built screen of a registered prototype goes through the hard fidelity gate.** `tools/prototypes/fidelity.mjs` is "deprecated for registered prototypes"; P-05 uses `tools/prototypes/fidelity-gate.mjs`, `tools/prototypes/attest.mjs --slug` and the packets ledger (`docs/prototypes/fidelity/<slug>.packets.json`, each packet a `hubJob` id).

## What is unavailable

- A real key keeper service, an elevated terminal and a real marked source in this pass: nothing here is live-verified (`docs/ops/OPS-READER-SPEC.md:114` lists the same as unverified: item 8, "the `sources ai-readable` verbs against the real Keeper service and an elevated terminal").
- Where the keeper's audit log file is and who can read it: `UNVERIFIED` (not opened this pass; `grep -rn "auditlog" internal/keeper/*.go` finds the writer at `internal/keeper/auditlog.go:16-31`, not the file's place); the packet P-08 records it.
- Which of the eight reads the RC Agent will use: `UNVERIFIED` (the status table is not on this PC).

## Impact coverage

| Area | Effect |
|---|---|
| Actors | The owner and an administrator at the keyboard; the RC Agent (consumer of the mark through `ops_live`); a first-time investigator who only reads the state. |
| States | No keeper; keeper stopped; policy unreadable; no MongoDB connections; none marked; some marked; a stale mark; a mark whose connection was removed; 64 marks; a long label; demo build. |
| Permissions | Read: any signed-in person through the dashboard token. Write: only an administrator at an elevated prompt, enforced by the keeper. |
| Integrations | Key keeper pipe (`ops.marks`); `unravis ops live` and MCP `ops_live` (consumers); the saved MongoDB list. |
| Regressions | The guard tests (`sources_aireadable_test.go:361,399`), the matrix golden, the capability drift set, the keeper tests, the Connections page (nothing it did may be lost). |
| Footprint | No collector, no timer. One keeper read per screen open, per Refresh and per "I ran it" press. The keeper rate-limits and caps reads (`ratelimit.go`). |
| Security | Touches the Keeper and shows a security policy: needs the Opus security review packet P-07. |

## Open human decisions

D-1 How the switch works. D-2 Several databases on one saved connection. D-3 Allowing many connections at once. D-4 What the audit line shows. D-5 Default reads. See `decisions.md`.
