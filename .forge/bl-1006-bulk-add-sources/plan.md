# BL-1006 Bulk add of audit sources screen: plan

**Mode: detailed.** Deciding factors: it touches the credential rule (the secret refusal and the text of a list that could hold a secret), it adds one field to a route that other doors use, it is a UI item with a prototype gate, and two other items share files with it (see "Cross-item edges"). Recommended decision options D-1 A, D-2 A, D-3 A are assumed; if the owner picks otherwise, only P-03, P-04 and P-05 wording and the P-02 request shape (D-2 B) change.

Release target: **rc.85** for the build (W1), because the build waits for the owner's prototype approval (BL-1011). If the approval arrives before the rc.84 cut, the same packets may land in rc.84; no packet depends on the number. The prototype (P-01) can start now.

## Packets

| Id | Packet | Wave | Risk | Credentials or Keeper? | Depends on |
|---|---|---|---|---|---|
| P-01 | prototype-bulk-add (standalone HTML, real-data snapshot, gate, goldfish) | W0 (start now) | low | no (uses names only) | none |
| P-02 | route-text-mode (server accepts the raw list text; whole-file refusal on the server; `actor` on the audit line; matrix `Gui` cell) | W1 | **high** | **yes, touches the secret refusal** | prototype approval (D-2 shape) |
| P-03 | web-lib-and-copy (client for the route, starter-file builder, text drop, UTF-16 reading, copy file) | W1 | medium | yes, handles pasted text that could hold a secret | P-02 (contract), prototype approval |
| P-04 | screen-and-entry (the Svelte screen, its entry on the Connections page, states) | W1 | medium | yes, shows refusal and clears text | P-03, prototype approval, fidelity gate |
| P-05 | e2e-and-denial-evals (Playwright spec BL1006, Go parity and denial test) | W1 | low | no | P-04 |
| P-06 | security-review (Opus; review record) | W1 | medium | **reviews credentials** | P-02, P-03, P-04 built on the feature branch; merge to develop waits for its verdict |
| P-07 | live-proof on the owner's PC (dry run, owner-typed save, repeat) | W2 | low | no (reads names; the save is the owner's) | P-05, P-06 verdict go, owner's real list and his own typed message |

## Dependency edges (real ones only)

```
P-01 --(owner approval, BL-1011)--> P-02 --> P-03 --> P-04 --> P-05
                                      \         \       \
                                       \---------\-------\--> P-06 (review of P-02..P-04) --> merge to develop --> P-07
```

- P-03 needs the exact request and answer shape of P-02 (written in P-02 `## Changes`).
- P-04 needs P-03's functions and copy file.
- P-05 needs the screen.
- P-06 reads the branch after P-04; a "no-go" sends the findings back to P-02 to P-04 before merge.
- P-07 needs the merged build installed on the owner's PC.

### Cross-item edges (shared paths with BL-1007, `.forge/bl-1007-ai-readable-mark/plan.md`)

Two packets of the two items must never be in flight together on the same path. Run order: 

| Shared path | First | Then |
|---|---|---|
| `internal/clicap/matrix.go`, `internal/clicap/matrix_test.go` | BL-1006 P-02 (cell `sources.import` Gui) | BL-1007 P-03 (cell `sources.aireadable.list` Gui) |
| `web/src/components/sources/ConnectionsPage.svelte` | BL-1006 P-04 (one button) | BL-1007 P-05 (a chip in each MongoDB row) |
| `tools/e2e/specs/` (new files, different names) | no clash | no clash |
| `docs/BACKLOG.md` | no packet edits it; the integrator ticks or notes it after P-07 (owner rule: tick only when live) | same |

## Waves

- **W0 (now):** P-01.
- **W1 (after the owner approves the prototype):** P-02, then P-03, P-04, P-05 in edge order; P-06 on the finished branch. Two packets in the same wave never share a write path (checked in the table below).
- **W2:** P-07.

### Write-scope collision check inside W1

| Path | Packet |
|---|---|
| `internal/server/sources_import.go`, `internal/server/sources_import_text_test.go` | P-02 |
| `internal/clisrv/sources_import.go`, `internal/clisrv/sources_import_test.go` | P-02 |
| `internal/clicap/matrix.go`, `internal/clicap/matrix_test.go` | P-02 |
| `web/src/lib/bulkAdd.ts`, `web/src/lib/copy/bulkAddCopy.ts`, `web/tests/bulk-add.test.cjs` | P-03 |
| `web/src/components/sources/BulkAdd*.svelte`, `web/src/components/sources/ConnectionsPage.svelte` | P-04 |
| `tools/e2e/specs/bl1006-bulk-add.spec.ts`, `internal/clicore/cmdtree/sources_import_parity_test.go` | P-05 |
| `docs/sources/BL-1006-SECURITY-REVIEW-RESULT.md` | P-06 |

No path appears twice.

## Parity (exact text for every PR of this item's `## Parity` section)

- CLI: `unravis sources import-list --file FILE [--yes]` (exists; the screen calls the same route, `POST /api/sources/import-list`).
- MCP: `no: it saves credentials-adjacent source links, an owner operation denied to MCP, Code mode and the sandbox by design (BL-962).`
- Code mode: `no: it saves credentials-adjacent source links, an owner operation denied to MCP, Code mode and the sandbox by design (BL-962).` The backlog writes "no, same reason"; the PR template needs at least 12 characters after `no:` (`docs/ci/COMPLETENESS-GATES.md`), and "same reason" is 11, so the reason is written out in full.

Proof that the denial is enforced (all exist except the one marked define): `TestMatrixIsTheSpecTable` and `TestMCPAndSandboxNeverRunAdminOps` (`internal/clicap/matrix_test.go:277,108`), `TestBindingToolsAreTheCatalog` (`internal/mcp/bindings_test.go:16`), `TestSDKCatalogParity` (`internal/mcp/sdk_lifecycle_test.go:432`), the "commands that change something" set in `internal/capabilities/drift_test.go:407`, and new `TestBL1006NoImportInMCPOrCodeMode` (P-05). The only run-time gate is `clicap.Gate(req.Op, CLIHuman)` at `internal/clisrv/handler.go:232`; MCP and Code mode have no route to `clisrv`'s `sources.import` because no tool names it.

## Live-proof steps and who does them

| Step | Who | Needs |
|---|---|---|
| 1. Install the build locally (owner tests live data, no release yet) | builder on the owner's PC (local install rule, `docs/ops` memory: build and install, no tag) | the merged branch |
| 2. Open the screen from home; press "Start from my saved connections" | owner or builder | real saved connections |
| 3. Paste the owner's real list; Check | owner or builder | his list (about 30 entries) |
| 4. Compare Check with `unravis sources import-list --file F -o json` counts | builder | same file |
| 5. Press Save | **the owner only, after his own typed message** (BL-992: the save writes his source links) | his go |
| 6. Check again: every saved row `already-saved`, counts unchanged | owner or builder | step 5 done |
| 7. Record PASS or FAIL per step in `docs/sources/LIVE-CHECK-BL-1006.md` | builder | steps 1 to 6 |

Nothing is ticked in `docs/BACKLOG.md` before steps 3 to 6 pass. No remote write is planned.

## Opus security review packet (summary; full text in `packets/P-06-security-review.md`)

Scope: the new `text` mode of the route, the whole-file refusal, handling of pasted text in the browser, the actor label, and the matrix cell. Output: `docs/sources/BL-1006-SECURITY-REVIEW-RESULT.md`. The groomer does not do the review.
