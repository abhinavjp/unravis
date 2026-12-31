# P-16 Audit batch reader in the MCP tool, Code mode and the CLI

**Replaced 2026-12-26 by the owner's answer to D-5 (plan, do not run).** What is built is REQ-024 in `spec.md`; the text below is kept for reference.

Item folder: `.forge/bl-1009-fast-paths/` (spec.md, decisions.md, context.md). Wave W0 step 13. Risk medium (touches audit tools; live audit sources are not queried by the tests). Release: rc.84 (cut line: see `plan.md`). Not in a merge lane, but it regenerates the generated files, so it merges after P-14 and before BL-1010 P-02; rebase on develop first and re-run the generators (SHARED-RULES R2).

## Outcome

`audit_compare` and `unravis audit compare` take a list of source names. Unravis plans batches of 8, runs one batch at a time, and the answer lists each batch with its status and its own result id. Batches are not merged. The packet regenerates the generated files its new inputs move and leaves a contract fragment.

## Write scope

- `internal/mcp/schema.go` (input `sourceNames` and `batch` next to `sourceIds`, `:77,108`)
- `internal/mcp/bindings.go` (the `audit_compare` case, `:114`; UNVERIFIED whether the call itself is in `bindings.go` or `tools.go`: `grep -n 'audit_compare' internal/mcp/tools.go internal/mcp/bindings.go`; if it is in `tools.go`, edit that file instead and say so in the PR)
- `internal/mcp/audit_batch_test.go` (new)
- `internal/clicore/cmdtree/audit.go` (flag, `:17-300`)
- `internal/clicore/cmdtree/audit_batch_test.go` (new)
- `docs/mcp/contract-fragments/BL-1009-P-16.md` (new; SHARED-RULES R2)
- the generated files this change moves, named in `.forge/bl-1009-fast-paths/generated-set.txt`, made by the three commands in `plan.md` "Generated files"

## Must not change

One audit comparison at a time (`OWNER_BUSY`, `internal/clicore/attach.go:106`), the 8-source limit of each query, existing `sourceIds` behaviour, `internal/audit/*` (P-15), the single result slot (batches use the handle pattern of P-13 only if D-3 A is accepted; otherwise each batch call returns its own `resultId` as today), `ContractVersion` (P-17).

## Changes

1. Input `sourceNames` (1 to 40 strings), exclusive with `sourceIds` (refuse both). The tool plans with `audit.PlanBatches` (P-15), runs batch 1 at once, and returns `batches: [{index, names, status, resultId?}]` with statuses `ready`, `queued`, `failed`; batch k is run by repeating the call with `batch: k` (an additive integer input). Nothing runs two at a time. A list of 0 or more than 40 names is refused with the sentence of REQ-034.
2. A plain note: "Each batch is its own comparison. Rates and ratios are not added across batches."
3. CLI `unravis audit compare --source-name NAME` (repeatable) and `--batch N`.
4. Fragment and generated files: write the fragment (new optional inputs `sourceNames` and `batch` on `audit_compare`; why additive); run the three update commands of `plan.md` and keep only the diff that names the new inputs.
5. Tests: `TestBL1009BatchSequential` (a fake bridge counts concurrent calls: max 1), `TestBL1009BatchUnknownName` (both in `internal/mcp`), `TestBL1009BatchDoorsEqual` (in `cmdtree`: the MCP tool and the CLI return the same batch list for one fake source set).

## Proof

Fake sources only; no live audit database is queried by any test.

## Depends on

P-15, P-13 (pattern), P-14 (order of the generated files), and the answer to D-5. No other packet edits `internal/mcp/schema.go` in the same step. Successor: BL-1009 P-17 folds this packet's fragment `docs/mcp/contract-fragments/BL-1009-P-16.md` into the one contract section and deletes it; P-17 is the last packet of lane D and does not merge before this packet (SHARED-RULES R1, R2).

## Eval

1. `go test ./internal/mcp -run '^(TestBL1009BatchSequential|TestBL1009BatchUnknownName)$' -count=1 -v 2>&1 | grep -c '^--- PASS: '` prints 2 (created here).
2. `go test ./internal/clicore/cmdtree -run '^TestBL1009BatchDoorsEqual$' -count=1 -v 2>&1 | grep -c '^--- PASS: '` prints 1 (created here), and `go test ./internal/clicore/cmdtree -run '^TestFlagsMatchToolSchemas$' -count=1` exits 0 (`online_test.go:395`).
3. `go test ./internal/mcp -run '^TestEveryToolIsSelfDocumenting$' -count=1` exits 0.
4. `go test ./internal/capabilities ./internal/clicore/... ./internal/codemode/bindings ./internal/mcp -count=1` exits 0 (whole packages, drift tests included: regenerated here, not later).
5. `grep -c 'sourceNames' internal/mcp/schema.go` is at least 2; `grep -c 'source-name' internal/clicore/cmdtree/audit.go` is at least 2.
6. `test -f docs/mcp/contract-fragments/BL-1009-P-16.md` exits 0.
7. `git diff --name-only $BASE..HEAD | grep -vxF -e internal/mcp/schema.go -e internal/mcp/bindings.go -e internal/mcp/audit_batch_test.go -e internal/clicore/cmdtree/audit.go -e internal/clicore/cmdtree/audit_batch_test.go -e docs/mcp/contract-fragments/BL-1009-P-16.md -f .forge/bl-1009-fast-paths/generated-set.txt | wc -l` prints 0 (`$BASE` is the commit the branch was cut from, written in the first commit message as `Base: <sha>`; SHARED-RULES R3; if the call lived in `tools.go`, that path replaces `bindings.go` in this line).
8. `node tools/completeness/check.mjs --mode pr --base origin/develop --head HEAD` exits 0.

## Parity

- CLI: `unravis audit compare --source-name NAME --batch 1` (this packet).
- MCP: `audit_compare` with `sourceNames` and `batch` (this packet).
- Code mode: `unravis.audit_compare` with `sourceNames` and `batch` (same tool).
Parity eval: `TestBL1009BatchDoorsEqual`.
