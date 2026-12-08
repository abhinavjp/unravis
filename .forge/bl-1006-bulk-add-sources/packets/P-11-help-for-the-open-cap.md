# P-11 help-for-the-open-cap

Item folder: `.forge/bl-1006-bulk-add-sources/` (spec.md, decisions.md, context.md). Run every Eval in Git Bash from the repository root, except lines starting `powershell`. `$BASE` is the commit this packet branched from; the builder writes `Base: <sha>` in the first commit message (SHARED-RULES R3).

Wave W1 (new, 2026-12-08), after P-10. Risk low (text, one contract bump, generated files). Touches credentials: no. Release: rc.85. Covers `spec.md` REQ-033. Lane D (SHARED-RULES R1): last packet of the rc.85 lane D, after P-10. This packet does the rc.85 contract bump (R2: items shipped later bump after rc.84, with the same relative rule: one higher than `git show origin/develop:internal/mcp/contract.go` had when the packet started).

## Outcome

The owner asked for "proper help in cli, mcp and code mode". After this packet the three doors say the same thing in plain words, for a first-time investigator and for an AI agent that has never seen Unravis:

> Unravis keeps your saved sources. At most 8 are open at a time. When you read a saved source that is closed, Unravis opens it for you and, if 8 are already open, closes the one used longest ago. Nothing is lost: closed sources stay saved. A slow source makes your read wait; it does not fail because of the 8. One question can name at most 8 sources; for more, ask in several questions.

The last sentence is the SECOND use of the number 8 (`internal/audit/query.go:11`, `rollup.go:71`, `patterns_run.go:39`: a query takes 1 to 8 source ids). The help says both clearly, because mixing them up is the confusion the owner raised.

## Write scope

UNVERIFIED names; the builder confirms each.

- `internal/mcp/schema.go` (the `audit_list_sources` tool description line, `:107`, and the `sourceIds` property descriptions of the audit tools: one added sentence each)
- `internal/mcp/protocol.go` (the `serverInstructions` string, `:17`: one added sentence)
- `internal/mcp/codetools.go` (the `serverInstructionsCode` string, `:35`: the same sentence)
- `internal/mcp/audit_help_cap_test.go` (new)
- `internal/clicore/cmdtree/audit.go` (the `Long` help of `audit sources list` and of the audit read commands that take `--source`: one paragraph)
- `internal/clicore/cmdtree/audit_help_test.go` (extend: it exists; add the cap test)
- `internal/mcp/contract.go` (`ContractVersion` only)
- `docs/mcp/CHANGELOG.md` (a new `## Contract <n>` section that folds `BL-1006-P-10`)
- `docs/mcp/contract-fragments/BL-1006-P-10.md` (deleted after folding)
- generated files, by the three commands in `.forge/bl-1009-fast-paths/plan.md` "Generated files": `internal/capdata/capabilities.json`, `internal/capdata/llms.txt`, `docs/llms.txt`, `internal/codemode/bindings/testdata/unravis.d.ts`, `internal/clicore/cmdtree/testdata/adapter-contracts.golden`, `commands.golden`, `followups.golden`

## Must not change

Any tool name, input field or output field beyond what P-10 wrote; `audit.MaxSources`; the matrix; any code under `internal/sourcemgr` or `internal/keeper`.

## Changes

1. One shared sentence set, written once in a Go constant (UNVERIFIED where it best lives; `internal/mcp` is imported by the CLI help? the builder checks `go list -deps ./internal/clicore/cmdtree | grep internal/mcp`; if not imported, two copies are allowed and one test proves they are equal).
2. MCP: the `audit_list_sources` description, the server instructions and the `sourceIds` descriptions carry it. Code mode: the same strings reach `unravis_types` through the generated `unravis.d.ts` and the Code mode server instruction.
3. CLI: `unravis audit sources list --help` and the `--source` flag help of the audit read commands carry it; the state column of P-10 is explained there.
4. Words: "open", "saved", "closed", "8"; never "keeper", "link", "seat", "LRU", "evict". A test greps all added text for those words.
5. Contract bump: `ContractVersion` one higher than at the start of the packet; fold `BL-1006-P-10` into `docs/mcp/CHANGELOG.md` and delete the fragment; regenerate.
6. Tests created here: `TestBL1006HelpExplainsTheOpenCapInEveryDoor`, `TestBL1006HelpNeverUsesInsideWords`, `TestBL1006HelpNamesTheEightSourcesPerQuestionLimit`.

## Proof

The three doors carry the same sentence set; the generated files are current; the contract has one new section.

## Depends on

P-10 (the field it explains). Lane D: after P-10, last. No prototype approval.

## Eval

1. `go test ./internal/mcp ./internal/clicore/cmdtree -run '^(TestBL1006HelpExplainsTheOpenCapInEveryDoor|TestBL1006HelpNeverUsesInsideWords|TestBL1006HelpNamesTheEightSourcesPerQuestionLimit)$' -count=1 -v 2>&1 | grep -c '^--- PASS: '` prints 3 (created here; they read the MCP tool list, the CLI help and `internal/codemode/bindings/testdata/unravis.d.ts`).
2. `grep -c 'at most 8' docs/llms.txt` is at least 1 and `grep -c 'at most 8' internal/codemode/bindings/testdata/unravis.d.ts` is at least 1.
3. `n=$(git show $BASE:internal/mcp/contract.go | grep -oE 'ContractVersion *= *[0-9]+' | grep -oE '[0-9]+$'); m=$(grep -oE 'ContractVersion *= *[0-9]+' internal/mcp/contract.go | grep -oE '[0-9]+$'); [ "$m" = "$((n+1))" ]` exits 0.
4. `ls docs/mcp/contract-fragments/BL-1006-P-10.md 2>/dev/null | wc -l` prints 0 (folded and deleted) and `grep -c '^## Contract' docs/mcp/CHANGELOG.md` is one more than at `$BASE`.
5. `go test ./internal/capabilities ./internal/codemode/bindings ./internal/mcp ./internal/clicore/cmdtree -count=1` exits 0.
6. `node tools/completeness/check.mjs --mode pr --base $BASE --head HEAD` exits 0.

## Parity

- CLI: `unravis audit sources list --help` (exists; text added).
- MCP: `audit_list_sources` description and server instructions (exist; text added).
- Code mode: `unravis_types` (`unravis.d.ts`) and the Code mode server instruction (exist; text added). Parity eval: Eval 1 names one test that reads all three and compares the cap sentence.
