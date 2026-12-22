# BL-1070 (GAP-53): SQL grant scripts and access check by CLI, MCP and Code Mode

Executor: external-3. Branch `external3/bl-1070` from develop.

## Found

- The routes already existed: `GET /api/grant-scripts` (internal/server/lanes.go `grantScripts`, kinds sql, mongo, mongo-profiler; text from internal/dbhealth `SQLGrantScript`, `SQLCheckGrant`, `MongoGrantScript`, `MongoProfilerGuide`) and `POST /api/sql-connections/access` (internal/server/sql_access.go `accessSQLConnection`, which resolves a saved id through the saved SQL store or the key keeper and runs internal/sqlaccess).
- The saved-connection tools (internal/mcp/blackbox_saved.go) already resolve a saved connection by name (`bbcResolve`), check names (`bbcName`) and share the Blackbox limits (`bbAcquire`); the CLI twins live in internal/clicore/cmdtree/blackbox_connections.go and run the tool code through internal/clisrv.
- `--version` is a global flag of the command line, so the CLI's SQL version flag is `--sql-version` (it fills the `version` field of the request and the answer).

## Done

- internal/dbhealth: `GrantKinds` and `SQLEras`, the one list the route, the CLI and the MCP tool name; the route uses the kind constants.
- internal/mcp/connections_grant.go: tools `connections_grant_script` (asks GET /api/grant-scripts) and `connections_check_access` (resolves a saved SQL Server name, posts `{"savedId": ...}` only). Contract 30.
- internal/clicore/cmdtree/connections_grant.go: `unravis connections grant-script KIND` and `unravis connections access-check NAME`; ops `connections.grantscript`, `connections.access` (matrix, clisrv map, schemas, liveOps).
- Registers: parity-routes.txt (both routes now `cli`), entrypoints.json, capabilities docs (connections_ tools compacted to one line each in llms.txt to stay under 210 lines), MCP.md, CHANGELOG, contract fragment, guide routing, docs/user/sources.md.
- Goldens regenerated with their own commands: mcp outputschema and catalog digest, codemode unravis.d.ts, capabilities, cmdtree adapter-contracts, commands, followups.

## Not proven

- No real SQL Server, MongoDB or key keeper was reached: tests use the demo dashboard (saved "Demo SQL Server", canned access answer) and fake dashboards.
