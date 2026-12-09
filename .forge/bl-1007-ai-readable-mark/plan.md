# BL-1007 AI-readable mark screen: plan

> **Replanned 2026-12-08 (owner answer BL-1007 D-1 B).** Packets P-01 to P-09 below are HELD (superseded, not built, kept for reference; they carry no edge). The build is P-10 to P-20 (section "Plan for D-1 B" at the end). Release: rc.85 or later, never rc.84; the A prototype P-01 no longer ships in rc.84.

**Mode: detailed.** Deciding factors: it touches the key keeper and a security policy, it has a prototype gate, it needs an Opus security review before merge, and it shares files with BL-1006 and BL-1010 (see "Lane places and cross-item edges"). Recommended options D-1 A, D-2 A, D-3 A, D-4 A, D-5 A are assumed while `decisions.md` shows `Status: open`. The owner picked D-1 B on 2026-12-08: this plan is replaced, not edited (see the section at the end); the text below is the held A plan. You answer in chat; Forge clarify writes the answer on the `Your answer` line of the decision in `decisions.md` and sets `Status: answered`.

Run every Eval in Git Bash from the repository root, except lines starting `powershell`. `$BASE` in an Eval is the `Base: <sha>` line of the packet's first commit (SHARED-RULES R3; a stacked packet uses its parent's tip).

Release target (SHARED-RULES R6, final): P-01 (docs and a standalone prototype for the BL-1011 round) is **rc.84**; every other packet is **rc.85**, because the build waits for the owner's prototype approval (BL-1011) and the Opus review. No packet depends on the number.

Assumption about owner go: the brief names the owner's go for BL-1008, BL-1009, BL-1012 and the BL-1004 review record only. BL-1007 is not named. Only P-01 (docs and one standalone HTML file, no product code) starts under the BL-1001 order for the BL-1011 prototype round; no product code starts before the owner approves the prototype. Confirm with the owner.

## Packets (9)

| Id | Packet | Wave | Release | Risk | Credentials or Keeper? | Depends on |
|---|---|---|---|---|---|---|
| P-01 | prototype-ai-readable (standalone HTML, real-data snapshot, gate, goldfish; the contract after approval) | W0 (start now) | rc.84 | low | no | none |
| P-02 | keeper-read-helper (`Client.OpsMarks` inside package keeper; the audit-line test for mark and unmark) | W1 | rc.85 | **high** | **Keeper: yes** | prototype approval |
| P-03 | dashboard-read-route (`GET /api/keeper/ai-readable`, read only, allow-listed fields, scrubbed labels, 429 rule, parity row, `entrypoints.json` row, matrix `list` cell) | W1 | rc.85 | **high** | **Keeper: yes** | P-02; prototype approval; lane K (`matrix.go`, `matrix_test.go`) after BL-1006 P-02; no wait for any screen packet (its `entrypoints.json` and `parity-routes.txt` lines are additions, SHARED-RULES R1b) |
| P-04 | web-lib-and-copy (client, command builders with strict patterns, empty-box messages, age words, use-settings sentence, copy, node tests) | W1 | rc.85 | medium | handles a security policy; builds a pasted command | P-03 (shape), prototype approval |
| P-09 | use-settings-warning (the warning before saving changed settings of an allowed connection; `ConnectionsDrawer.svelte` only) | W1 | rc.85 | low | shows a security policy state | P-04, prototype approval |
| P-05 | screen (chip on the rows and popover, panel, three steps, take-away, states, `entrypoints.json` `ui` text, hard fidelity gate) | W1 | rc.85 | medium | shows a security policy | P-04, P-09, prototype approval; lane U after BL-1006 P-04 |
| P-06 | e2e-and-denial-evals (Playwright spec UIT-BL1007-01 to 19, Go no-write-door test) | W1 | rc.85 | low | no | P-05 |
| P-07 | security-review (Opus; review record) | W1 | rc.85 | medium | **reviews the Keeper and the policy** | P-02, P-03, P-04, P-09, P-05, P-06 built on the branch; merge waits for it |
| P-08 | live-proof on the owner's PC with the real keeper (owner's own administrator terminal) and the BACKLOG tick PR | W2 | rc.85 | low | owner's own admin action | P-06, P-07 verdict GO, installed build |

P-09 is the one new packet added after the first review (CLU-12, a warning before Use settings is saved); it carries the next free number and is ordered before P-05 so one fidelity gate run sees every state.

## Dependency edges (real ones only)

```
P-01 --(owner approval, BL-1011)--> P-02 --> P-03 --> P-04 --> P-09 --> P-05 --> P-06
                                      \        \        \        \        \        \
                                       \--------\--------\--------\--------\--------\--> P-07 (Opus review of P-02..P-06) --> merge --> P-08
BL-1006 P-02 --> P-03     (matrix.go, matrix_test.go, lane K)
BL-1006 P-04 --> P-05     (ConnectionsPage.svelte, lane U)
P-03 --> BL-1010 P-14     (matrix.go, matrix_test.go, lane K successor; BL-1010 P-13 follows BL-1006 P-02 on `sources_import.go`, not this item)
```

- P-03 needs `OpsMarks` of P-02; P-04 needs the exact answer shape of P-03; P-09 and P-05 need P-04's functions and copy; P-06 needs the screen; P-07 reads the branch after P-06; P-08 needs the merged build installed.

### Lane places and cross-item edges (SHARED-RULES R1)

A packet starts only when the packet before it in its lane is merged to develop; it rebases on develop first. The lane order is final (`SHARED-RULES.md`).

| Lane and shared path | Place of this item | Before it | After it |
|---|---|---|---|
| K: `internal/clicap/matrix.go`, `internal/clicap/matrix_test.go` (SHARED-RULES R1 order: BL-1006 P-02, BL-1007 P-03, BL-1010 P-14, BL-1010 P-22) | P-03 (cell `sources.aireadable.list` Gui; the `mark` and `unmark` cells do not change) | BL-1006 P-02 | BL-1010 P-14, P-22 |
| `internal/server/testdata/parity-routes.txt` (append-only, SHARED-RULES R1b) | P-03 adds one row; it waits for nobody, rebases on develop and keeps both sides on a conflict | | |
| K: `internal/capabilities/drift_test.go` | this item does not edit it (no changing command is added) and never states how many commands change something (BL-1010 P-14 owns that number) | | BL-1010 P-14, P-22 |
| `docs/ui/entrypoints.json` | P-03 adds one line with `cli` (append-only, SHARED-RULES R1b; no wait for BL-1006 P-04); P-05 then adds the `ui` text to that line (P-05 is a lane U packet through `ConnectionsPage.svelte`) | P-05 after P-03 | later lane-U packets |
| U: `web/src/components/sources/ConnectionsPage.svelte` (`docs/prototypes/registry.json` is append-only, only read) | P-05 (a chip and a button in each MongoDB row) | BL-1006 P-04 | later lane-U packets |
| `web/src/components/ConnectionsDrawer.svelte` | P-09 only (in no lane: grep of every packet found no other writer) | | |
| `web/src/components/SourcePopover.svelte` | P-05 only | | |
| `internal/server/routes.go`, `internal/server/routes_test.go` | P-03 (one line each) | | |
| `internal/keeper/opspolicy_client*.go` | P-02 only | | |
| `docs/BACKLOG.md` | only the tick PR after P-08 | | |

## Waves and write-scope collision check

- **W0:** P-01.
- **W1 (after the owner approves the prototype):** P-02, P-03, P-04, P-09, P-05, P-06 in edge order; P-07 on the finished branch. Two packets in the same wave never share a write path (checked below).
- **W2:** P-08 and the separate BACKLOG tick PR.

| Path | Packet |
|---|---|
| `internal/keeper/opspolicy_client.go`, `internal/keeper/opspolicy_client_test.go` | P-02 |
| `internal/server/ai_readable.go`, `internal/server/ai_readable_test.go`, `internal/server/routes.go`, `internal/server/routes_test.go`, `internal/server/testdata/parity-routes.txt`, `internal/clicap/matrix.go`, `internal/clicap/matrix_test.go`, `docs/ui/entrypoints.json` (the `cli` line) | P-03 |
| `web/src/lib/aiReadable.ts`, `web/src/lib/copy/aiReadableCopy.ts`, `web/tests/ai-readable.test.cjs` | P-04 |
| `web/src/components/ConnectionsDrawer.svelte` | P-09 |
| `web/src/components/sources/AiReadable*.svelte`, `web/src/components/sources/ConnectionsPage.svelte`, `web/src/components/SourcePopover.svelte`, `docs/ui/entrypoints.json` (the `ui` text), `docs/prototypes/fidelity/bl-1007-ai-readable.packets.json`, `docs/prototypes/fidelity/bl-1007-ai-readable.attest.json` | P-05 |
| `tools/e2e/specs/bl1007-ai-readable.spec.ts`, `internal/clicore/cmdtree/sources_aireadable_door_test.go` | P-06 |
| `docs/ops/BL-1007-SECURITY-REVIEW-RESULT.md` | P-07 |
| `docs/ops/LIVE-CHECK-BL-1007.md`; `docs/BACKLOG.md` (separate PR) | P-08 |
| `docs/prototypes/ai-readable-PROTOTYPE.html`, `docs/prototypes/research/ai-readable-screen.md`, `docs/prototypes/reviews/bl-1007-*`, `docs/prototypes/contracts/bl-1007-ai-readable.md` | P-01 (W0; the contract in its second run after approval) |

`docs/ui/entrypoints.json` is written by P-03 and then by P-05, never at the same time (P-05 starts after P-03 is merged). No other path appears twice within BL-1007. `internal/clicore/cmdtree/sources_aireadable_test.go` is in nobody's scope (the guard test must stay untouched).

## Parity (exact text for every PR of this item's `## Parity` section)

- CLI: `unravis sources ai-readable <verb>` (exists; a person's command, run as administrator; the screen's read is its `list` verb's twin).
- MCP: `no: the mark grants an AI access, so the AI it grants must not be able to set it.` For the read route (P-03): `no: the list shows labels a person typed and the AI agent already learns what it may read from the ops_live refusal.`
- Code mode: `no: the mark grants an AI access, so the AI it grants must not be able to set it.` For the read route (P-03): `no: the list shows labels a person typed and the AI agent already learns what it may read from the ops_live refusal.` The backlog writes "no, same reason"; "same reason" is 11 characters and the PR check wants 12 or more after `no:`, so the reason is written out.
- The effect is readable through `ops_live` and `unravis ops live` (both exist; MCP and Code mode read, they never mark).

Proof the denial is enforced (exists unless marked define): the guard `TestOnlyTheCommandAndTheKeeperNameThePolicyWrites` (`internal/clicore/cmdtree/sources_aireadable_test.go:361`, must pass with the file unchanged), `TestAIReadableIsNotAnMCPToolAndTheHelpSaysWhy` (`:399`), `TestMatrixIsTheSpecTable` (`internal/clicap/matrix_test.go:277`), `TestMCPAndSandboxNeverRunAdminOps` (`:108`), `TestBindingToolsAreTheCatalog` (`internal/mcp/bindings_test.go:16`), the keeper's own `TestOpsMarkOperationsAreForAnAdministratorOnly` (`internal/keeper/opspolicy_test.go:91`), and new `TestBL1007NoAIReadableWriteDoor` and `TestBL1007MarkWordScanIsWholeWord` (P-06) and `TestAIReadableRouteHasNoWriteMethod` (P-03). The run-time gates are two: the keeper's `opsMarkCaller` (`internal/keeper/opspolicy_ops.go:69`) and `clicap.Gate(req.Op, CLIHuman)` (`internal/clisrv/handler.go:232`).

## Live-proof steps and who does them

| Step | Who | Needs |
|---|---|---|
| 1. Install the merged build locally; the shared install with the key keeper running | builder on the owner's PC | merged branch; no tag, no release |
| 2. Open the state from home; it must equal `unravis sources ai-readable list -o json` | owner or builder (read only) | real saved MongoDB connections |
| 3. Choose a source, database, collection and reads; copy the command | owner | his decision which source |
| 4. Open a terminal as administrator and run the command | **the owner only, in his own terminal opened as administrator, after his own typed message** (the keeper requires it; no AI runs `mark`) | his go |
| 5. Press "I ran it"; the card shows allowed with date and change number | owner | step 4 |
| 6. Read through the agent door: `unravis ops live --source ID --op coverage -o json` answers (read only); MCP `ops_live` answers | builder | the owner's source |
| 7. Take the setting away with the screen's take-away command, in his own terminal opened as administrator | **the owner** after his own typed message | his go |
| 8. `unravis ops live ...` is refused with the one fixed sentence | builder | step 7 |
| 9. Record where the keeper's audit line is and that it names the administrator's id for steps 4 and 7 (settles `UNVERIFIED` of context finding 7) | builder with the owner | read access to the keeper's log; may be SKIPPED |
| 10. Scrub and write PASS, FAIL or SKIPPED per step in `docs/ops/LIVE-CHECK-BL-1007.md` (ids and counts only) | builder | steps 1 to 9 |

The BACKLOG tick is a small separate PR after the record is merged (SHARED-RULES R8). Nothing is ticked before steps 2 to 8 pass. Everything on a real server and through Salt stays out (BL-990 and BL-991 own that, and need the owner's own message).

## Opus security review packet (summary; full text in `packets/P-07-security-review.md`)

Scope: `Client.OpsMarks`, the new route, its allow-list, fail-closed behaviour and 429 rule, the handoff command builders (`--ops`), the guard tests staying intact and the whole-word scan, the Use settings warning, the claim that no AI door can set the mark, and what the screen says about the limits. Output: `docs/ops/BL-1007-SECURITY-REVIEW-RESULT.md`. The groomer does not do the review.


## Plan for D-1 B (new 2026-12-08; this replaces the held A packets above)

The owner answered D-1 B: a real switch through the Windows administrator prompt and a helper with administrator rights. Because that is a new path with administrator rights started from a web request, the order is design first, review, then build, then review again, then prove on live data.

| Id | Packet | Wave | Release | Risk | Keeper or credentials? | Depends on |
|---|---|---|---|---|---|---|
| P-10 | switch-spec-and-helper-design (`docs/ops/BL-1007-SWITCH-SPEC.md`; Opus, high) | W0-B | rc.85 | **high** | designs a path that changes a security policy | none |
| P-11 | opus-review-of-switch-design (verdict GO or changes; `docs/ops/BL-1007-SWITCH-DESIGN-REVIEW.md`) | W0-B | rc.85 | **high** | reviews the helper design | P-10 |
| P-12 | switch-prototype (standalone HTML, real-data snapshot, goldfish review; replaces held P-01) | W0-B | rc.85 | low | no | P-10; owner gate "OWNER BL-1007 B prototype approval" |
| P-13 | keeper-read-helper-and-read-route (held P-02 + P-03 carried over; adds `canSwitch`) | W1-B | rc.85 | **high** | **Keeper: yes** | P-11; lane K after BL-1006 P-02 |
| P-14 | administrator-helper (validated mark and unmark through `runas`; `internal/aireadable`) | W1-B | rc.85 | **high** | **Keeper: yes, runs with administrator rights** | P-11 |
| P-15 | switch-route-and-guard-rewrite (POST route; the guard test replaced by a stricter one) | W1-B | rc.85 | **high** | **Keeper policy path** | P-13, P-14; lane K |
| P-16 | switch-web-library-and-copy (replaces held P-04) | W1-B | rc.85 | medium | shows a policy | P-13, P-15; owner approval of the B prototype |
| P-17 | switch-screen (replaces held P-05 and carries held P-09; hard fidelity gate) | W1-B | rc.85 | medium | shows a policy | P-16; owner approval; lane U after BL-1006 P-04 |
| P-18 | switch-browser-denial-and-parity-tests (replaces held P-06) | W1-B | rc.85 | low | no | P-17 |
| P-19 | opus-review-of-switch-code (replaces held P-07; the merge of P-13 to P-18 waits for it) | W1-B | rc.85 | **high** | reviews the Keeper path and the helper | P-13 to P-18 built on the branch |
| P-20 | switch-live-proof (the owner presses the switch himself after his own typed message; BACKLOG tick PR) | W2-B | rc.85 | medium | owner's own admin action | P-18, P-19 GO, owner typed message |

```
P-10 --> P-11 --> P-13, P-14, P-15          (no build before the design review verdict)
P-10 --> P-12 --(owner approval)--> P-16, P-17
P-13, P-14 --> P-15 --> P-16 --> P-17 --> P-18
P-13 ... P-18 --> P-19 (Opus code review) --> merge --> P-20
BL-1006 P-02 --> P-13 --> P-15 --> BL-1010 P-14 --> BL-1010 P-22     (lane K; the last two are deferred last)
BL-1006 P-06 --> P-13     (assumption A1: BL-1006 P-02 merges after its review)
BL-1006 P-04 --> P-17     (lane U)
```

Two things the new plan does not decide (open, in `docs/research/rc-agent-grooming/REPLAN-2026-12-08.md`): whether the helper is the existing command run elevated or a new program (P-10 and P-11 decide), and whether BL-1007 should move to the end together with bulk add, because both assume one Unravis that holds saved connections. The owner's new main flow is the RC agent through the Salt master and minion to each server's own Unravis; there the mark would be set on each server's own Unravis, not on one PC. That is a question for the owner, not decided here.

Lane places: P-13 and P-15 are lane K after BL-1006 P-02 (`matrix.go`, `matrix_test.go`); P-17 is lane U after BL-1006 P-04 (`ConnectionsPage.svelte`); `parity-routes.txt` and `entrypoints.json` lines are append-only (R1b). Write scopes of P-13 to P-18 do not overlap each other (each lists its own paths), except `internal/server/routes.go`, `routes_test.go`, `parity-routes.txt` and `docs/ui/entrypoints.json`, which P-13 and P-15 both add one line to: they are in edge order (P-13 then P-15), and P-17 later adds the `ui` text to the same entrypoints line.

