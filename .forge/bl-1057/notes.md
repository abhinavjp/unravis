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

## Factory state (review fix)
- The item was started with `--stage implement`, which marked prototype not-needed, although its whole deliverable is a prototype.
  Fixed with the factory tools only: `factory invalidate bl-1057 --from prototype` (prototype active again, later stages reopened, the
  old implement records archived in the history with the reason), a blocker for the owner's approval, and a handoff.
- The prepush fail recorded at a9e3754 was archived by that invalidation. The factory keeps only the verdict and the log of that run is
  not on disk, so its cause cannot be re-proved; this item adds no product code. At prototype stage prepush is not a required gate:
  sync prints why and records nothing. The gate is still run on this branch for the stacked BL-AUD-061 code (verdict in the report).
- Gates still open: goldfish-review and owner-approved (attestations, not mine to record) and fidelity-gate (needs Playwright, which this
  container cannot run).
- 24 Dec: blocker B1 closed. The owner approved the prototype on 22 Dec (decision page R3, cmsg_01DwkXosespyiK2P96Piv7XHASL5noKHKrfkpQJxG8RH96;
  commit 00ce59865, merged in PR 1297). The gates themselves are still recorded only by whoever runs them.
