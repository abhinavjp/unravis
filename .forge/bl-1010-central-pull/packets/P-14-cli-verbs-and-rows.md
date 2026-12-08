# P-14 CLI verbs: `servers pull`, `servers keep-current`, `servers pull-status`

Wave: W1.5. Risk: medium. Release: rc.85. Covers REQ-050, REQ-051, REQ-052, REQ-054 (write half), REQ-056, REQ-071.

## Outcome

Three commands with help an AI can use alone, table and `-o json` output, dry run by default, exit 6 until `--yes`, capability rows that deny MCP, Code mode, automation and the sandbox, schemas, and parity-route rows.

## Write scope

- `internal/clicore/cmdtree/servers_pull.go` (new)
- `internal/clicore/cmdtree/servers_pull_test.go` (new)
- `internal/clicore/cmdtree/servers_pull_help_test.go` (new)
- `internal/clicore/cmdtree/run.go` (only the registration line; UNVERIFIED which file registers verbs: run `grep -n 'serversReadSpecs\|sourcesImport' internal/clicore/cmdtree/*.go` and edit that file)
- `internal/clicore/schemas/servers.pull.json` (new)
- `internal/clicore/schemas/servers.keepCurrent.json` (new)
- `internal/clicore/schemas/servers.pullStatus.json` (new)
- `internal/clicap/matrix.go`
- `internal/clicap/matrix_test.go`
- `internal/capabilities/docs.go` (three new rows)
- `internal/capdata/capabilities.json` (regenerate if generated, else hand-edit three rows)
- `internal/server/testdata/parity-routes.txt` (change `POST /api/servers/{id}/pulls` from `ui-only` to `cli`; the keep-current row exists from P-09)

## Must not change

- Any file outside `## Write scope`.
- The sealed secret path: no secret, key or password may enter a new answer, log line, audit line or error (REQ-070).
- Any remote write: this packet only reads servers (REQ-072).
- `servers list|browse|plan` behavior and help (P-02 changed `list`).
- Exit code numbers: 6 means needs `--yes` (the BL-962 pattern), unchanged.

## Changes

1. `unravis servers pull --id ID --kind KIND --dir PATH [--machine NAME] [--since-hours N] [--fresh] [--yes] [--wait]`: without `--yes` it runs the plan and prints what would be copied (files, bytes, `fits`) then exits 6 with the sentence "Nothing was copied. Run it again with --yes to start the pull." With `--yes` it starts the job, prints the job id, exits 0. `--wait` polls `servers.pullStatus` every 5 seconds with NO overall deadline and prints progress lines until the job is done, stopped or failed (exit 0, 6 stopped, 1 failed with the plain reason).
2. `unravis servers keep-current --id ID --machine NAME --kind KIND --dir PATH (--on | --off) [--interval-minutes M] [--window-days N] [--cap-gib G] [--rate-mib R] [--yes]`: without `--yes` it prints the change and exits 6.
3. `unravis servers pull-status --id ID --job JOB`: reads the job view (exit 0).
4. Help: a Short line, one example each, flag usage, an `Exit codes:` paragraph and the sentence "This copies files from the server to this PC. It never changes the server." Every column of every table is explained (the `servers_reads_help_test.go` rule).
5. Capability rows: `servers.pull`, `servers.keepCurrent`, `servers.pullStatus` with `Gui` Deny, `Human` Allow, `Auto` Deny, `MCP` Deny, `Sandbox` Deny, exactly like `sources.import` (`internal/clicap/matrix.go:77`).
6. Parity routes: `POST /api/servers/{id}/pulls` `cli servers.pull`; `GET /api/servers/{id}/pulls/{job}` `cli servers.pullStatus`.

## Proof

- Real data path: tests use the fake owner; live P-21 step 3 runs `servers pull --yes` on the owner's PC against UK-01 after the ACL, with the owner's own typed go in chat.

## Depends on

P-13, P-02 (docs.go and capdata ordering), P-09.

## Eval

1. `go test ./internal/clicore/cmdtree -run 'TestServersPull|TestServersKeepCurrent' -count=1` passes: dry run exits 6 and sends `apply` false; `--yes` sends `apply` true; `--wait` has no deadline (asserted by reading the flag default and the poll loop with a fake clock).
2. `go test ./internal/clicore/cmdtree -run 'TestServersPullHelp' -count=1` passes (every flag and column explained, examples present).
3. `go test ./internal/clicap ./internal/capabilities -count=1` passes; `grep -c 'servers.pull\|servers.keepCurrent\|servers.pullStatus' internal/clicap/matrix.go` is 3 and each row has `MCP: Deny`.
4. `go test ./internal/server -run 'TestParityRoutes' -count=1` passes; `grep -c 'cli.*servers.pull' internal/server/testdata/parity-routes.txt` is at least 1.
5. `go test ./internal/clicore/cmdtree -run 'TestServersWriteMatchesRoute' -count=1` passes: the JSON the CLI prints for `servers keep-current --yes` equals the route's `PUT /keep-current` answer for the same fake (the same-field proof for P-09).
6. `go test ./internal/mcp -run 'TestToolsList' -count=1` passes and `grep -c 'servers_pull\|servers_keep' internal/mcp/tools.go` is 0 (no MCP tool was added).
7. `node tools/completeness/check.mjs --mode pr --base origin/develop --head HEAD` exits 0
8. `bash tools/ci/prepush.sh` ends with the line `ready to push` (exit 0)

## Parity

- CLI: `unravis servers pull`, `unravis servers keep-current`, `unravis servers pull-status` (added here).
- MCP: `later: BL-955`, reason: a pull copies files and needs the BL-956 security decision. Reads of the result: `servers_list` (exists).
- Code mode: `later: BL-955`, same reason. Reads: `unravis.servers_list` (exists).
- Eval: eval 5 (CLI equals route) and eval 6 (no MCP tool).
