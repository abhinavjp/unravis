# P-06 coverage-services-type: prove the service state row works, without waiting for BL-1008

Item folder: `.forge/bl-1005-coverage-screen/` (spec.md, decisions.md, context.md). Run every Eval in Git Bash from the repository root. `$BASE` is the commit this packet branched from; the builder writes `Base: <sha>` in the first commit message (SHARED-RULES R3).

Wave W0, step 6 (after P-05; serial in lane C). Release rc.84. Risk: low. Builder: Haiku or Sonnet, low effort. Not blocked by BL-1008 (SHARED-RULES R5): BL-1005 already owns the seven-kinds list and the `services` row (P-01 maps the group name `services`, P-02 always lists the row, "Not recorded" until data exists). BL-1008 P-06 adds only the data side (the group in `groupPresent` and the recorder samples) and starts after this packet.

## Outcome
Tests prove that, as soon as any sample of a group named `services` exists, the `services` row in the MCP, CLI and Code mode answer and in the ops reader shows real first, last, gaps and a status, and that with none it reads "Not recorded". No product code changes here; if a test needs a code change, the packet that owns that code (P-01 to P-03) is reopened.

## Write scope
- `internal/mcp/blackbox_coverage_services_test.go` (new)
- `internal/clicore/cmdtree/ops_coverage_services_test.go` (new)

## Must not change
Everything else: the BL-1008 recorder, collector catalogue and series code, `internal/blackbox/coverage/*` (P-01), `internal/clioffline/blackbox_window.go` (the `groupPresent` entry is BL-1008 P-06's).

## Changes
1. MCP test `TestBL1005CoverageServicesRowWithData`: a fixture series with lines of group `services` gives a `services` row with `recorded: true`, first and last, status `recording`; with the group stopped for 400 s while the host is fresh it gives `behind`; with no lines it gives `recorded: false`, status `not-recorded`.
2. Ops test `TestBL1005OpsCoverageServicesRowWithData`: the same three cases through the ops reader (the fixture adds the group name to the samples the reader is given; if the reader drops a group missing from `groupPresent`, the test sets it through the test seam the existing tests use, and says so in the PR).
3. After BL-1008 P-06 merges, nothing in this packet changes; P-11 step 5 checks the real group name against `coverage.TypeOfGroup`.

## Proof
Fixture only. The live check on a real service round is P-11, and only once BL-1008's collector is live.

## Depends on
- P-05 merged (lane C order). P-02 and P-03 (the doors under test).
- Lane C (SHARED-RULES R1): after BL-1005 P-05; BL-1008 P-06 starts after this packet is merged. Lane D lists this packet after P-03: it edits no lane D file (test files only), so it only keeps the order.

## Eval
1. `go test ./internal/mcp -run '^TestBL1005CoverageServicesRowWithData$' -count=1 -v 2>&1 | grep -c '^    --- PASS: '` prints 3 (three `t.Run` cases), and `go test ./internal/mcp -run '^TestBL1005CoverageServicesRowWithData$' -count=1 -v 2>&1 | grep -c '^--- PASS: '` prints 1.
2. `go test ./internal/clicore/cmdtree -run '^TestBL1005OpsCoverageServicesRowWithData$' -count=1 -v 2>&1 | grep -c '^    --- PASS: '` prints 3, and the same command with `'^--- PASS: '` prints 1.
3. `go test ./internal/blackbox/coverage -run '^TestBL1005GroupMapIsComplete$' -count=1 -v 2>&1 | grep -c '^--- PASS: '` prints 1 (P-01's test, the table names `services`).
4. `grep -c 'services' internal/blackbox/coverage/types.go` is at least 2 (already true after P-01; this packet must not lower it).
5. Only the write scope changed: `git diff --name-only $BASE..HEAD | grep -vxF -e internal/mcp/blackbox_coverage_services_test.go -e internal/clicore/cmdtree/ops_coverage_services_test.go | wc -l` prints 0.

## Parity
- CLI: `unravis blackbox coverage --host web` (type `services` appears as a row; BL-1008 text names this row).
- MCP: `blackbox_get_coverage` and `ops_coverage` (tests only, no output change here).
- Code mode: `unravis.blackbox_get_coverage` and `unravis.ops_coverage` (same functions).
Eval 1 and 2 prove the same row through the MCP code (and so CLI and Code mode) and through the ops reader.
