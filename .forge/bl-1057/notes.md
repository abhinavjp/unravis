# BL-1057: Operation view and "slower than reference" scope; remaining part: Operation table tooltips name the twin

## Goal
The Operation table's column tooltips say which command line sort and which AI client tool give the same list, so a person who sees
the table can repeat it from a script or an AI client (gap audit GAP-20, "Done, beyond the standard list").

## Current behaviour
- Built (contract 19): MCP tool audit_get_operations (sort events, traffic, p95, client, server, completion; state slower), CLI
  `unravis audit operations --result-id ID [--sort ...] [--state slower]`, Code mode `unravis.audit_get_operations`, and
  `audit groups --state slower|unavailable`. Re-checked here: `go test ./internal/mcp -run Operation` passes (4 tests).
- web/src/components/OperationTable.svelte header tooltips (title=) explain each column and name no twin.

## Acceptance criteria
1. Each sortable column header's tooltip ends with one sentence naming its CLI sort and the MCP tool.
2. Today's tooltip text is kept unchanged before the new sentence.
3. No screen change ships without an approved prototype: there is no approved prototype for the Operation table in
   docs/prototypes/registry.json, so the change is a prototype marked "waiting for approval"
   (docs/prototypes/operation-table-twin/operation-table-twin-PROTOTYPE.html) and web/src is not touched.

## Failure states
- The command needs --result-id, which the screen does not show; a tooltip that names it can point to a value the person cannot see.
  Decision for nachi (see report).

## Reuse map
- Tooltip wording: the existing title= strings of OperationTable.svelte, unchanged.
- Sort names: the CLI --sort values and the MCP sort enum (internal/clicore/cmdtree/audit_p4_reads.go, internal/mcp).
- Prototype style: the standalone prototypes in docs/prototypes/keeper-handover and docs/prototypes/mongo-version-offer.

## Test-first record
Not applicable to the prototype (no product code). When approved, a vitest on OperationTable's header titles and a Playwright check of
one tooltip go with the build.
