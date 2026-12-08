# P-06 coverage-services-type: the service state row, once BL-1008 has a group

Wave W0, step 5 or later (serial after P-03: it shares `types.go` and `groups_test.go` with P-01 and `blackbox_window.go` with P-03): starts when the BL-1008 recorder packet that adds the service state group has merged. If BL-1008 slips past rc.84, this packet ships in rc.85; the screen then shows "Not recorded" for service state (D-2 A), which is the honest state. Release rc.84 or rc.85. Risk: low. Builder: Haiku or Sonnet, low effort.

## Outcome
Every door lists `services` with real first, last, gaps and status from the BL-1008 group, in the MCP/CLI/Code mode answer and in the ops reader.

## Write scope
- `internal/blackbox/coverage/groups_test.go` (the group name line)
- `internal/blackbox/coverage/types.go` (only the mapping entry, if BL-1008's group name differs from `services`)
- `internal/clioffline/blackbox_window.go` (only if BL-1008 did not add its group to `groupPresent`; check first)
- `internal/mcp/blackbox_coverage_services_test.go` (new)
- `internal/clicore/cmdtree/ops_coverage_services_test.go` (new)

## Must not change
The BL-1008 recorder, collector catalogue and series code.

## Changes
1. Read the group name BL-1008 shipped: `grep -n "services\|Services" internal/blackbox/sample.go internal/blackbox/groups_types.go internal/mcp/blackbox.go`. UNVERIFIED today (no such group at the groom date).
2. Make the P-01 mapping table match it (one line), add the group to `groupPresent` if missing.
3. Add the two tests: a fixture with service state samples gives a `services` row with `recorded: true`, first and last, status `recording`; a fixture with the group stopped for 400 s while the host is fresh gives `behind`.

## Proof
Live on a real service round only after BL-1008 is live (P-11).

## Depends on
P-02, P-03, and the BL-1008 recorder packet (cross-item edge).

## Eval
1. `go test ./internal/mcp -run TestBL1005CoverageServicesRow -count=1` exits 0.
2. `go test ./internal/clicore/cmdtree -run TestBL1005OpsCoverageServicesRow -count=1` exits 0.
3. `go test ./internal/blackbox/coverage -run TestBL1005GroupMapIsComplete -count=1` exits 0 and the test file names the BL-1008 group.
4. `grep -c "services" internal/blackbox/coverage/types.go` is at least 2.

## Parity
- CLI: `unravis blackbox coverage` (type `services` appears; BL-1008 text names this row).
- MCP: `blackbox_get_coverage` and `ops_coverage`.
- Code mode: `unravis.blackbox_get_coverage` and `unravis.ops_coverage`.
Eval 1 and 2 prove the same row through the MCP code (and so CLI and Code mode) and through the ops reader.
