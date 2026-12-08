# P-02 Pull state in MCP, CLI and Code mode

Wave: W0 (read-only plumbing). Risk: low. Release: rc.84. Covers REQ-054, REQ-056.

## Outcome

`servers_list` (MCP), `unravis servers list` (CLI, table and `-o json`) and `unravis.servers_list` (Code mode) show `pullState` per machine with the same fields as the route, with `keepCurrent` shown as absent until P-09 lands. The contract is bumped and documented.

## Write scope

- `internal/mcp/servers.go`
- `internal/mcp/servers_test.go`
- `internal/mcp/outputschema.go`
- `internal/mcp/testdata/outputschema/servers_list.json`
- `internal/mcp/contract.go`
- `docs/mcp/CHANGELOG.md`
- `internal/clicore/cmdtree/servers_reads.go`
- `internal/clicore/cmdtree/servers_reads_test.go`
- `internal/clicore/cmdtree/servers_reads_help_test.go`
- `internal/clicore/schemas/servers.list.json`
- `internal/capabilities/docs.go` (only the `servers.list` row text)
- `internal/capdata/capabilities.json` (only if the drift test says it is hand-edited; otherwise regenerate it with the generator that `internal/capabilities/drift_test.go` names)
- `internal/codemode/bindings/testdata/unravis.d.ts`

## Must not change

- Any file outside `## Write scope`.
- The sealed secret path: no secret, key or password may enter a new answer, log line, audit line or error (REQ-070).
- Any remote write: this packet only reads servers (REQ-072).
- The three existing tools' limits: 6 calls a minute, one at a time, scoped-bridge refusal (`internal/mcp/servers.go`).
- `servers_browse` and `servers_plan` answers.

## Changes

1. Add `pullState[]` to the MCP decode struct with an allow-list of fields only: `machine, kind, dir, state, lastPullAt, lastOkAt, files, bytes, resume{done,total}, skipped, blackboxId, blackboxName`. No path, no job id, no server-supplied text other than `machine` (checked by the existing id grammar).
2. Add the same fields to the CLI table (a PULLED column group: STATE, LAST PULLED UTC, FILES, BYTES) and to `-o json`; update the `--help` text of `servers list` so a test that checks every column is explained still passes.
3. Bump `ContractVersion` and add a `## Contract N` section (next free number at merge time; today the file is at 9, `internal/mcp/contract.go:12`) with a `Tools:` line and a `Code mode adds:` line in the order the test reads.
4. Regenerate the Code mode type file `unravis.d.ts` and the output-schema golden.
5. Update the capability row text for `servers.list`.

## Proof

- Real data path: run against a fake dashboard (as BL-952 did) and, in W2, against the live app (P-21 step 3).
- Say plainly in the PR: built on fakes, not live-verified.

## Depends on

P-01 (the route must carry the field first).

## Eval

1. `go test ./internal/mcp -run 'TestServers' -count=1` passes.
2. `go test ./internal/clicore/cmdtree -run 'TestServers' -count=1` passes.
3. `go test ./internal/server ./internal/mcp ./internal/clicore/... -run 'TestServersListPullStateSharedWithMCP' -count=1` passes; the test decodes one fixture through the route struct, the MCP struct and the CLI table code and asserts the same set of field names.
4. `go test ./internal/capabilities -count=1` passes (drift test).
5. `grep -c 'pullState' internal/mcp/testdata/outputschema/servers_list.json` is at least 1 and `grep -c 'pullState' internal/codemode/bindings/testdata/unravis.d.ts` is at least 1.
6. `grep -c '^## Contract' docs/mcp/CHANGELOG.md` is one more than on `origin/develop`.
7. `node tools/completeness/check.mjs --mode pr --base origin/develop --head HEAD` exits 0
8. `bash tools/ci/prepush.sh` ends with the line `ready to push` (exit 0)

## Parity

- CLI: `unravis servers list` (exists, extended here).
- MCP: `servers_list` (exists, extended here).
- Code mode: `unravis.servers_list` (exists, extended here).
- Eval that proves the doors return the same field: eval 3 above.
