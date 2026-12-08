# P-04 MCP `rank` on `blackbox_get_series` and `ops_blackbox`

Wave W0-g. Risk medium. Release: rc.84.

## Outcome

Both MCP tools accept an optional `rank` boolean, pass it to their route or child, and return `ranked` untouched inside the normal result (REQ-010, REQ-011, REQ-014). The tool text says what it is and what it is not (REQ-013).

## Write scope

- `internal/mcp/blackbox.go` (input schema, pass-through)
- `internal/mcp/ops.go` (input schema, `--rank` argument)
- `internal/mcp/blackbox_record.go` (only a kind check or an added accepted kind; see change 3)
- `internal/mcp/blackbox_rank_test.go` (new)

## Must not change

`internal/mcp/contract.go`, `tools.go`, `schema.go` (those are P-17 and BL-1009 P-16), generated files, the 90 s MCP child limit that exists today, result size caps.

## Changes

1. `blackbox_get_series`: optional `rank` (boolean) in the input schema; description text: "Set rank to also get a short list of which figures changed first. It shows order and size, not cause." Pass `rank` in the body to the dashboard route (P-02).
2. `ops_blackbox`: optional `rank`; the argument list built for the child adds `--rank` only when true; nothing else changes (typed values only, no free text).
3. `blackbox_get_record` kind check (REQ-009): run `grep -n 'kind\|"line"' internal/mcp/blackbox_record.go` and use the accepted kind. If a ranked item's `recordId` is not accepted, add the line kind to the accepted list here and nothing else.
4. Tests (`TestBL1012MCP...`): input schema holds `rank` in both tools (`grep -c '"rank"'` at least 2 across `blackbox.go` and `ops.go`); `rank` false adds no argument; a hostile value is refused by the schema; a fixture `ranked` passes through byte-equal; the record id of an item resolves through `blackbox_get_record`.

## Proof

New tests pass; the existing MCP blackbox tests pass with no edit; P-17 later regenerates the capability data.

## Depends on

P-02, P-03 (this item). BL-1009 P-10, P-12.

## Eval

1. `go test ./internal/mcp -run 'TestBL1012MCP' -count=1` exits 0.
2. `go test ./internal/mcp -run 'Blackbox|Ops' -count=1` exits 0.
3. `grep -c '"rank"' internal/mcp/blackbox.go internal/mcp/ops.go` shows at least 1 in each file.
4. `grep -ci 'caused by\|root cause' internal/mcp/blackbox.go internal/mcp/ops.go` adds no new line against `origin/develop` (`git diff origin/develop...HEAD -- internal/mcp | grep -ci '^+.*\(caused by\|root cause\)'` is 0).
5. `git diff --name-only origin/develop...HEAD` lists only the files above.
6. `go test ./internal/mcp -count=1` exits 0. The generated-file drift tests of `internal/capabilities` fail until P-17 regenerates them; the builder does not regenerate (P-17 owns those files), so this packet and P-17 are merged as one stacked group into the integration branch before master.

## Parity

- CLI: yes: P-05 (`blackbox series --rank`) and P-03 (`ops blackbox --rank`).
- MCP: yes: this packet.
- Code mode: yes: Code mode reaches both tools by name; the schema lines of P-17 prove it.
Parity eval: P-06 `TestBL1012DoorsEqual`, and the `## Parity` section of the PR.
