# T5 CLI, MCP, Code Mode
risk: high

## Outcome
Any length; one bounded part per call plus coveredFrom and how to get the rest.

## Write scope
internal/mcp/blackbox.go, bindings.go, clicore/cmdtree/blackbox_reads.go, clicore/schemas/blackbox.series.json, codemode bindings testdata, goldens.

## Must not change
Other Blackbox tools' 24 h window; 6 calls a minute; point and line caps.

## Changes
Series-only window rule; new output fields and warning; help text; next call = same start, end=coveredFrom. Rebase on bl1067-happened if it has merged.

## Proof
go test ./internal/mcp ./internal/clicore/... ./internal/codemode/...; two calls cover a range exactly.

## Depends on
T2
