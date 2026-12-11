# P-10 agent-lists-saved-sources

Item folder: `.forge/bl-1006-bulk-add-sources/` (spec.md, decisions.md, context.md). Run every Eval in Git Bash from the repository root, except lines starting `powershell`. `$BASE` is the commit this packet branched from; the builder writes `Base: <sha>` in the first commit message (SHARED-RULES R3).

Wave W1 (new, 2026-12-08), after P-09. Risk medium. Touches credentials: no (ids, labels and a state word; no address, no password). Release: rc.85. Covers `spec.md` REQ-031 and REQ-032. Lane D (SHARED-RULES R1): this packet edits `internal/mcp/outputschema.go`, so it comes after BL-1009 P-17 (the rc.84 contract bump) and before P-11, which does the rc.85 bump (R2).

## Outcome

The agent can SEE the saved sources it may read, not only the open ones. Today `audit_list_sources` calls `/api/sources` and says "Only currently connected sources are available" (`internal/mcp/tools.go:118-139`); a saved source that is closed is invisible, so the agent cannot name it. After this packet the answer of `audit_list_sources` (MCP and Code mode) and `unravis audit sources list` (CLI; `internal/clicore/cmdtree/audit.go:332-334`) lists every saved source the caller may read, each with a `state`: `open` (ready now), `saved` (closed; Unravis opens it when read) or `cannot-open` (with a fixed plain reason code). The note text says "Saved sources open when you read them; at most 8 are open at a time" in place of "Only currently connected sources are available". A scoped AI host still sees only the sources of its grant (`internal/mcp/tools.go:127-136`).

## Write scope

UNVERIFIED names; the builder confirms each (`grep -rn "audit_list_sources" internal`, `grep -rn '"/api/sources"' internal/server/routes.go`).

- `internal/server/sources_saved.go` (new: the answer of the sources route gains the saved-closed rows with `state`; or a new read-only route if the old answer must stay byte-equal for the window. The builder chooses, writes the choice in the PR and keeps the old fields unchanged)
- `internal/server/sources_saved_test.go` (new)
- `internal/mcp/tools.go` (only the `audit_list_sources` case: pass the state, change the `note`)
- `internal/mcp/outputschema.go` (the `audit_list_sources` schema gains the optional `state` per source)
- `internal/mcp/testdata/outputschema/audit_list_sources.json` (generated or edited: UNVERIFIED whether this file exists; `ls internal/mcp/testdata/outputschema`)
- `internal/mcp/audit_list_sources_saved_test.go` (new)
- `internal/clicore/cmdtree/audit.go` (only the `sources list` command: a STATE column and the note)
- `internal/clicore/cmdtree/audit_sources_state_test.go` (new)
- `docs/mcp/contract-fragments/BL-1006-P-10.md` (new; folded by P-11)
- generated files this change moves, by the three commands in `.forge/bl-1009-fast-paths/plan.md` "Generated files": `internal/capdata/capabilities.json`, `internal/capdata/llms.txt`, `docs/llms.txt`, `internal/capabilities/docs.go` (only the `sources.list` row text), `internal/codemode/bindings/testdata/unravis.d.ts`, `internal/clicore/cmdtree/testdata/adapter-contracts.golden`, `commands.golden`, `followups.golden`

## Must not change

The fields of `audit.Source` that exist today and their meaning, `internal/clicap/matrix.go` (the row `sources.list` already allows the window, the human, scoped MCP; it does not change: `internal/clicap/matrix.go:65`), `ContractVersion` (P-11 owns the bump), the scope check of the scoped bridge, any manager code (P-09).

## Changes

1. The sources answer gains the saved-but-closed rows (id, label as the person saved it, `state`). The id is the one the agent must use in a query; it is the source name (3 to 48 lowercase letters, digits and hyphens; context finding 3).
2. `state` is `open`, `saved` or `cannot-open`; `cannot-open` carries `reason` from a closed set (`no-stored-password`, `keeper-stopped`, `unreachable`, `grant-missing`). The set holds no free text.
3. The MCP tool text and the CLI `Long` help say, in plain words: "This lists every saved source you may read. Open ones answer at once. A saved one is opened when you read it; Unravis keeps at most 8 open and closes the one used longest ago." (P-11 finishes the help text; this packet writes the field and the note.)
4. A scoped host: the list is cut to its grant before the states are added.
5. Fragment: new optional field `state` (and `reason`) on `audit_list_sources`; additive. Run the three update commands and keep only the diff that names the new field.
6. Tests created here: `TestListSourcesShowsSavedClosedSources`, `TestListSourcesScopedHostSeesOnlyItsGrant`, `TestListSourcesStateWordsAreAClosedSet`, `TestCLISourcesListShowsState`.

## Proof

Fake-repository tests pass for the shared code and for each door. Live data: P-07 step 7.

## Depends on

P-09 (the manager knows open, saved and cannot-open). BL-1009 P-17 (lane D, rc.84 bump merged first). No prototype approval (no screen). Successor in lane D: P-11.

## Eval

1. `go test ./internal/server ./internal/mcp ./internal/clicore/cmdtree -run '^(TestListSourcesShowsSavedClosedSources|TestListSourcesScopedHostSeesOnlyItsGrant|TestListSourcesStateWordsAreAClosedSet|TestCLISourcesListShowsState)$' -count=1 -v 2>&1 | grep -c '^--- PASS: '` prints 4 (all created here).
2. `grep -c 'Only currently connected sources are available' internal/mcp/tools.go` prints 0.
3. `grep -c '"state"' internal/mcp/outputschema.go` is at least 1.
4. The generated files are current: `go test ./internal/capabilities -count=1` and `go test ./internal/codemode/bindings -count=1` exit 0.
5. `git diff --name-only $BASE..HEAD | grep -vxF -e internal/server/sources_saved.go -e internal/server/sources_saved_test.go -e internal/mcp/tools.go -e internal/mcp/outputschema.go -e internal/mcp/audit_list_sources_saved_test.go -e internal/clicore/cmdtree/audit.go -e internal/clicore/cmdtree/audit_sources_state_test.go -e docs/mcp/contract-fragments/BL-1006-P-10.md -f .forge/bl-1012-ranked-answers/generated-set.txt | grep -vc '^internal/mcp/testdata/outputschema/'` prints 0.
6. `node tools/completeness/check.mjs --mode pr --base $BASE --head HEAD` exits 0.

## Parity

- CLI: `unravis audit sources list` (exists; this packet adds the STATE column and the note).
- MCP: `audit_list_sources` (exists; this packet adds `state`).
- Code mode: `unravis.audit_list_sources` (exists; same bridge code). Parity eval: Eval 1 names a test in each package; P-12 `TestBL1006DoorsOpenAClosedSource` proves the three doors return the same ids and states from the shared code.
