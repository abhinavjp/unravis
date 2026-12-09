# BL-1006 Bulk add of audit sources screen: plan

> **Changed 2026-12-08 (owner, wizard round 4 answer C: no Bulk add screen, the command line is enough).** The screen requirements below are dropped and are not built: the screen, its entry point, its web library and copy, its browser tests and its prototype (P-01, P-03, P-04, P-05 are held). Still in force: the route and text mode (P-02), the file error detail (P-08), the source manager and its help, listing and evals (P-09 to P-12), the Opus review (P-06) and the live proof, now for the command line (P-07). The text below is kept unchanged for reference.

**Mode: detailed.** Deciding factors: it touches the credential rule (the secret refusal and the text of a list that could hold a secret), it adds one field to a route that other doors use, it is a UI item with a prototype gate, and other items share files with it (see "Lane places and cross-item edges"). D-1 is answered CUSTOM (2026-12-08: the agent reads all saved sources; Unravis manages the 8-open cap; packets P-09 to P-12). D-2 A, D-3 A, D-4 A are assumed while `decisions.md` shows `Status: open`; if the owner picks otherwise, only P-03, P-04 and P-05 wording and the P-02 request shape (D-2 B) change. You answer in chat; Forge clarify writes the answer on the `Your answer` line of the decision in `decisions.md` and sets `Status: answered`.

Run every Eval in Git Bash from the repository root, except lines starting `powershell`. `$BASE` in an Eval is the `Base: <sha>` line of the packet's first commit (SHARED-RULES R3; a stacked packet uses its parent's tip).

Release target (SHARED-RULES R6, final): P-01 (docs and a standalone prototype for the BL-1011 round) is **rc.84**; every other packet, the build, its two security-review and live-proof packets, is **rc.85**, because the build waits for the owner's prototype approval (BL-1011) and the Opus review. No packet depends on the number.

Assumption about owner go: the brief names the owner's go for BL-1008, BL-1009, BL-1012 and the BL-1004 review record only. BL-1006 is not named. Only P-01 (docs and one standalone HTML file, no product code) starts under the BL-1001 order for the BL-1011 prototype round; no product code starts before the owner approves the prototype. Confirm with the owner.

## Packets (12)

| Id | Packet | Wave | Release | Risk | Credentials or Keeper? | Depends on |
|---|---|---|---|---|---|---|
| P-01 | prototype-bulk-add (standalone HTML, real-data snapshot, gate, goldfish; the contract after approval) | W0 (start now) | rc.84 | low | no (uses names only) | none |
| P-08 | sourcelist-file-error-detail (`Line`, `Word`, `Count` on `FileError`; CLI text unchanged) | W1 | rc.85 | **high** | **yes, edits the secret parser** | none (backend only, built for D-2 A; it is scheduled with W1 because its only user is P-02) |
| P-02 | route-text-mode (server accepts the raw list text; whole-file refusal on the server with line or count; `actor` on the audit line through the shared helper; matrix `Gui` cell; apply finishes after a client cancel) | W1 | rc.85 | **high** | **yes, touches the secret refusal** | P-08; BL-1010 P-01 and P-06; prototype approval (D-2 shape); lane K place as SHARED-RULES R1 lists it |
| P-03 | web-lib-and-copy (client for the route, starter-file builder, text drop, UTF-16 reading, one-Save guard, copy file) | W1 | rc.85 | medium | yes, handles pasted text that could hold a secret | P-02 (contract), prototype approval |
| P-04 | screen-and-entry (the Svelte screen, its entry on the Connections page, states, `entrypoints.json` row, hard fidelity gate and attestation) | W1 | rc.85 | medium | yes, shows refusal and clears text | P-03, prototype approval, fidelity gate; lane U |
| P-05 | e2e-and-denial-evals (Playwright spec UIT-BL1006-01 to 22, Go denial test) | W1 | rc.85 | low | no | P-04 |
| P-06 | security-review (Opus; review record) | W1 | rc.85 | medium | **reviews credentials** | P-08, P-02, P-03, P-04, P-09, P-10, P-11, P-12 built on the feature branch; merge to develop waits for its verdict |
| P-09 | source-manager (open a saved source when the agent asks, close the least recently used at the cap, queue a slow read, never fail because of the cap; closing keeps the saved link; scoped hosts only inside their grant) | W1 (new 2026-12-08) | rc.85 | **high** | **yes, opens connections with saved passwords through the key keeper** | none to start; reviewed in P-06 |
| P-10 | agent-lists-saved-sources (`audit_list_sources` and `unravis audit sources list` show saved closed sources with a `state`) | W1 (new) | rc.85 | medium | no | P-09; lane D after BL-1009 P-17 |
| P-11 | help-for-the-open-cap (the same plain help in the CLI, MCP and Code mode; the rc.85 contract bump) | W1 (new) | rc.85 | low | no | P-10; lane D last |
| P-12 | evals-closed-source-read (a read of a closed source opens it and rotates; slow, unopenable, scoped; the three doors agree) | W1 (new) | rc.85 | low | no | P-11 |
| P-07 | live-proof on the owner's PC (dry run, owner-typed save, repeat) and the BACKLOG tick PR | W2 | rc.85 | low | no (reads names; the save is the owner's) | P-05, P-06 verdict go, owner's real list and his own typed message |

## Dependency edges (real ones only)

```
P-08 --> P-02 --> P-03 --> P-04 --> P-05
P-01 --(owner approval, BL-1011)--> P-02, P-03, P-04
BL-1010 P-01 --> BL-1010 P-06 --> P-02     (the one audit actor helper; P-06 edits `servers.go` after P-01, so P-02 waits for both)
P-08, P-02, P-03, P-04 --> P-06 (review) --> merge to develop --> P-07
P-09 --> P-10 --> P-11 --> P-12 --> P-06, P-07     (the source manager, new 2026-12-08)
BL-1009 P-17 --> P-10     (lane D, outputschema.go)
```

- P-02 needs P-08's fields (`Line`, `Word`, `Count`) and BL-1010 P-06's `audit.WithActor` / `audit.ActorFrom` (P-06 itself follows BL-1010 P-01 on `internal/server/servers.go`, so BL-1010 P-01 is merged first).
- P-03 needs the exact request and answer shape of P-02 (written in P-02 `## Changes`).
- P-04 needs P-03's functions and copy file.
- P-05 needs the screen.
- P-06 reads the branch after P-04; a "no-go" sends the findings back to P-08 and P-02 to P-04 before merge.
- P-07 needs the merged build installed on the owner's PC.

### Lane places and cross-item edges (SHARED-RULES R1)

A packet starts only when the packet before it in its lane is merged to develop; it rebases on develop first. The lane order is final (`SHARED-RULES.md`).

| Lane and shared path | Place of this item | Before it | After it |
|---|---|---|---|
| K: `internal/clicap/matrix.go`, `internal/clicap/matrix_test.go` (SHARED-RULES R1 order: BL-1006 P-02, BL-1007 P-03, BL-1010 P-14, BL-1010 P-22) | P-02 (cell `sources.import` Gui). No lane K packet comes before it; it only waits for BL-1010 P-01 and P-06 (the actor helper, no lane K file) | no lane K packet | BL-1007 P-03, then BL-1010 P-14, P-22 |
| K: `internal/clisrv/sources_import.go` and its test (R1 order: BL-1006 P-02, BL-1010 P-13) | P-02 (one line in `NewInternalPOST`) | no lane K packet | BL-1010 P-13 |
| `internal/server/testdata/parity-routes.txt` (append-only, SHARED-RULES R1b), `internal/capabilities/drift_test.go` (lane K: BL-1010 P-14, P-22) | this item edits neither (no new route, no changing command) | | other items add their own lines without waiting |
| U: `web/src/components/sources/ConnectionsPage.svelte`, and the existing `import-list` line of `docs/ui/entrypoints.json` (a line edit, so lane U); `docs/prototypes/registry.json` is append-only (R1b) and only read here | P-04 (one button; one `ui` text for the import route) | BL-1002 to BL-1005 lane-U packets (the last of BL-1005 is its P-10) | BL-1007 P-05 (a chip in each MongoDB row); BL-1007 P-03 does not wait for P-04, because it only adds its own line |
| `internal/remote/audit` helper `WithActor` / `ActorFrom` | BL-1006 P-02 only USES it | BL-1010 P-06 (the one definition) | BL-1010 P-13 |
| `internal/sourcelist/sourcelist.go` and its test | P-08 only (grep of every packet found no other writer) | | |
| `tools/e2e/specs/` (new files, different names) | no clash | | |
| `docs/BACKLOG.md` | only the tick PR after P-07 | | |

## Waves

- **W0 (now):** P-01.
- **W1 (after the owner approves the prototype):** P-08 first, then P-02, P-03, P-04, P-05 in edge order; P-06 on the finished branch. Two packets in the same wave never share a write path (checked in the table below).
- **W2:** P-07 and the separate BACKLOG tick PR.

### Write-scope collision check inside W1

| Path | Packet |
|---|---|
| `internal/sourcelist/sourcelist.go`, `internal/sourcelist/sourcelist_test.go` | P-08 |
| `internal/server/sources_import.go`, `internal/server/sources_import_text_test.go` | P-02 |
| `internal/clisrv/sources_import.go`, `internal/clisrv/sources_import_test.go` | P-02 |
| `internal/clicap/matrix.go`, `internal/clicap/matrix_test.go` | P-02 |
| `web/src/lib/bulkAdd.ts`, `web/src/lib/copy/bulkAddCopy.ts`, `web/tests/bulk-add.test.cjs` | P-03 |
| `web/src/components/sources/BulkAdd*.svelte`, `web/src/components/sources/ConnectionsPage.svelte`, `docs/ui/entrypoints.json`, `docs/prototypes/fidelity/bl-1006-bulk-add.packets.json`, `docs/prototypes/fidelity/bl-1006-bulk-add.attest.json` | P-04 |
| `tools/e2e/specs/bl1006-bulk-add.spec.ts`, `internal/clicore/cmdtree/sources_import_parity_test.go` | P-05 |
| `docs/sources/BL-1006-SECURITY-REVIEW-RESULT.md` | P-06 |
| `docs/sources/LIVE-CHECK-BL-1006.md`; `docs/BACKLOG.md` (separate PR) | P-07 |
| `docs/prototypes/bulk-add-sources-PROTOTYPE.html`, `docs/prototypes/research/bulk-add-screen.md`, `docs/prototypes/reviews/bl-1006-*`, `docs/prototypes/contracts/bl-1006-bulk-add.md` | P-01 (W0; the contract in its second run after approval) |

No path appears twice.

## Parity (exact text for every PR of this item's `## Parity` section)

- CLI: `unravis sources import-list --file FILE [--yes]` (exists; the screen calls the same route, `POST /api/sources/import-list`).
- MCP: `no: it saves credentials-adjacent source links, an owner operation denied to MCP, Code mode and the sandbox by design (BL-962).`
- Code mode: `no: it saves credentials-adjacent source links, an owner operation denied to MCP, Code mode and the sandbox by design (BL-962).` The backlog writes "no, same reason"; the PR template needs at least 12 characters after `no:` (`docs/ci/COMPLETENESS-GATES.md`), and "same reason" is 11, so the reason is written out in full.

Proof that the denial is enforced (all exist except the one marked created): `TestMatrixIsTheSpecTable` and `TestMCPAndSandboxNeverRunAdminOps` (`internal/clicap/matrix_test.go:277,108`), `TestBindingToolsAreTheCatalog` (`internal/mcp/bindings_test.go:16`), `TestSDKCatalogParity` (`internal/mcp/sdk_lifecycle_test.go:432`), and new `TestBL1006NoImportInMCPOrCodeMode` (P-05, created). This item adds no changing command, so it never edits the set at `internal/capabilities/drift_test.go:407` and never states how many commands change something (BL-1010 P-14 owns that number). The only run-time gate is `clicap.Gate(req.Op, CLIHuman)` at `internal/clisrv/handler.go:232`; MCP and Code mode have no route to `clisrv`'s `sources.import` because no tool names it.

## Live-proof steps and who does them

| Step | Who | Needs |
|---|---|---|
| 1. Install the build locally (owner tests live data, no release yet) | builder on the owner's PC (local install rule: build and install, no tag) | the merged branch |
| 2. Open the screen from home; press "Start from my saved connections" | owner or builder | real saved connections |
| 3. Paste the owner's real list; Check | owner or builder | his list (about 30 entries) |
| 4. Compare Check with `unravis sources import-list --file F -o json` counts | builder | same file |
| 5. Press Save | **the owner only, after his own typed message** (BL-992: the save writes his source links) | his go |
| 6. Check again: every saved row `already-saved`, counts unchanged | owner or builder | step 5 done |
| 7. Restart, start tracing: saved sources open (up to 8) | owner or builder | step 5 done; may be SKIPPED |
| 8. Scrub and write PASS, FAIL or SKIPPED per step in `docs/sources/LIVE-CHECK-BL-1006.md` (ids and counts only) | builder | steps 1 to 7 |

The BACKLOG tick is a small separate PR after the record is merged, for what steps 1 to 6 proved (SHARED-RULES R8). Nothing is ticked before steps 3 to 6 pass. No remote write is planned.

## Opus security review packet (summary; full text in `packets/P-06-security-review.md`)

Scope: the `FileError` change (P-08), the new `text` mode of the route, the whole-file refusal and its line and count numbers, the apply-after-cancel rule, handling of pasted text in the browser, the actor label (context value, never a header), and the matrix cell. Output: `docs/sources/BL-1006-SECURITY-REVIEW-RESULT.md`. The groomer does not do the review.

## Owner answer 2026-12-08 (D-1 custom)

New packets P-09 (source manager, high), P-10 (the agent lists saved closed sources), P-11 (help in the three doors and the rc.85 contract bump), P-12 (Evals). Changed: P-01 (the prototype wording), P-02 to P-04 and P-05 (the sentence about the 8), P-06 (its scope now includes the manager and the audit actor helper BL-1010 P-06), P-07 (step 7 now proves the manager on live data). New lane D tail: BL-1009 P-17 (rc.84) -> P-10 -> P-11. The BL-1006 and BL-1007 bulk-add and AI-readable work assume ONE Unravis holding saved connections; with the new main flow the owner may want them moved too (flag only; see the replan note).


## Cross-reference update 2026-12-08

**Update 2026-12-08 (owner chose BL-1007 D-1 B).** Wherever this file says BL-1007 P-03, read BL-1007 P-13 then BL-1007 P-15 (the old P-03 is held); BL-1007 P-05 is now BL-1007 P-17 (lane U); BL-1007 P-07 is now BL-1007 P-19 (the Opus code review). The lane order is in `docs/research/rc-agent-grooming/SHARED-RULES.md` R1.

