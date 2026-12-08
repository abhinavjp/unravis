# P-16 Audit batch reader in the MCP tool, Code mode and the CLI

Wave W0-h. Risk medium (touches audit tools; live audit sources are not queried by the tests). Release: rc.85.

## Outcome

`audit_compare` and `unravis audit compare` take a list of source names. Unravis plans batches of 8, runs one batch at a time, and the answer lists each batch with its status and its own result id. Batches are not merged.

## Write scope

- `internal/mcp/tools.go` (the `audit_compare` call, UNVERIFIED location: `grep -n '"audit_compare"' internal/mcp/tools.go internal/mcp/bridge.go`)
- `internal/mcp/schema.go` (input `sourceNames`, `:77,108`)
- `internal/mcp/audit_batch_test.go` (new)
- `internal/clicore/cmdtree/audit.go` (flag, `:17-300`)
- `internal/clicore/cmdtree/audit_batch_test.go` (new)

## Must not change

One audit comparison at a time (`OWNER_BUSY`, `internal/clicore/attach.go:106`), the 8-source limit of each query, existing `sourceIds` behaviour, `internal/audit/*` (P-15), the single result slot (batches use the handle of P-13's pattern only if D-3 A is accepted; otherwise each batch call returns its own `resultId` as today).

## Changes

1. Input `sourceNames` (1 to 40 strings), exclusive with `sourceIds` (refuse both). The tool plans with `audit.PlanBatches` (P-15), runs batch 1 at once, and returns `batches: [{index, names, status, resultId?}]` with statuses `ready`, `queued`, `failed`; batch k is run by repeating the call with `batch: k` (an additive integer input). Nothing runs two at a time.
2. A plain note: "Each batch is its own comparison. Rates and ratios are not added across batches."
3. CLI `unravis audit compare --source-name NAME` (repeatable) and `--batch N`.
4. Tests: `TestBL1009BatchSequential` (a fake bridge counts concurrent calls: max 1), `TestBL1009BatchDoorsEqual` (the MCP tool and the CLI return the same batch list for one fake source set), `TestBL1009BatchUnknownName`.

## Proof

Fake sources only; no live audit database is queried by any test.

## Depends on

P-15, P-13 (pattern), and the answer to D-5. Same wave as nothing else that edits `internal/mcp/schema.go`.

## Eval

1. `go test ./internal/mcp -run 'TestBL1009Batch' -count=1` exits 0.
2. `go test ./internal/clicore/cmdtree -run 'TestBL1009Batch|TestFlagsMatchToolSchemas' -count=1` exits 0.
3. `go test ./internal/mcp -run 'TestEveryToolIsSelfDocumenting' -count=1` exits 0.
4. `grep -c 'sourceNames' internal/mcp/schema.go` is at least 2; `grep -c 'source-name' internal/clicore/cmdtree/audit.go` is at least 2.
5. `go test ./internal/mcp ./internal/clicore/cmdtree -count=1` exits 0 apart from generated-file drift (P-17).
6. `git diff --name-only origin/develop...HEAD` lists only files of the write scope.
7. `node tools/completeness/check.mjs --mode pr --base origin/develop --head HEAD` exits 0.

## Parity

- CLI: `unravis audit compare --source-name NAME --batch 1` (this packet).
- MCP: `audit_compare` with `sourceNames` and `batch` (this packet).
- Code mode: `unravis.audit_compare` with `sourceNames` and `batch` (same tool).
Parity eval: `TestBL1009BatchDoorsEqual`.
