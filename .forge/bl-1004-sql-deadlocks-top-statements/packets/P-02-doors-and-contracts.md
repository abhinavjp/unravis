# P-02 The three doors: MCP, CLI and Code mode return the same new fields

Wave W0.2 (starts when P-01 is merged to the working branch; adjacent to P-01 in the same wave). Release: rc.84. Risk: medium (contract files and golden files; many tests compare them).

## Outcome

`blackbox_get_series` (MCP and Code mode) returns a `sql` object with `topStatements`, `topStatementsState`, `deadlocksState`, `deadlocksCut`. `unravis blackbox series` prints a TOP STATEMENTS table and a DEADLOCKS line, and `-o json` prints the same data as the MCP tool. `blackbox_get_events` and `unravis blackbox events` list the `deadlock` and `deadlock-seen` markers (kind and time; the MCP marker carries no detail field). Help text, the CLI schema, the capabilities list and the Code mode type file describe them. A test per door reads the golden answer made by P-01 and asserts the same numbers.

## Write scope

- `internal/mcp/blackbox.go`: decode `sql` into `bbSeriesIn` (struct at line 357), write it into the series output map (line 660), clean every string with `cleanText`, cap rows at 20 and plans at 8, update the two tool description strings (series at `blackboxTools`, events at line 785) to name the new fields and marker kinds.
- `internal/mcp/blackbox_test.go`: let the existing fake serve a raw series reply (add one field, for example `rawSeries []byte`, read by the fake route; read `newBBFake` first).
- `internal/mcp/blackbox_bl1004_test.go` (new).
- `internal/clicore/cmdtree/blackbox_reads.go`: print the table and line in `blackboxSeriesTable` (line 305), update the `long` help of `blackboxSeriesSpec` (line ~55) and `blackboxEventsSpec` (line 71-79).
- `internal/clicore/cmdtree/blackbox_bl1004_test.go` (new).
- `internal/clicore/schemas/blackbox.series.json`, `internal/clicore/schemas/blackbox.events.json`.
- `internal/capdata/capabilities.json` (series and events entries; line ~657 and its CLI twin at ~2632).
- `internal/clicore/cmdtree/testdata/adapter-contracts.golden`, `internal/codemode/bindings/testdata/unravis.d.ts`.
- If a test names it (UNVERIFIED: grep for a test that compares `internal/capdata/llms.txt`): that file too.

## Must not change

The 40-line cap, the line selectors (`sqlDmv.health`, `sqlDmv.qhash`), `bbMaxMarkers` (100), `internal/server/**` (P-01's fields are used as they come; if a field is wrong, send it back to P-01), any `web/` file, the read limits (6 calls a minute).

## Changes

1. Decode and pass through, do not recompute: ranks, sums, `planSeen` come from the server unchanged. Strings are run through `cleanText`; hashes are re-checked against `^0x[0-9A-Fa-f]{16}$` and a row that fails is dropped and counted in `sql.droppedRows` (a bad server never puts free text into a tool answer).
2. Markers: no code change is needed to pass the kinds (`markers[i].Kind` is already cleaned and passed), only the description text and the schema enum/notes. Keep the 100 cap; the server already limits deadlock markers to 50.
3. CLI table: columns RANK, HASH, CPU (ms, from `cpuUs`), TIME (ms), READS, RUNS, PLANS (count and the first fingerprint), NEW PLAN (`yes` and the time, or `-`), followed by a line for each non-`rows` state in plain words. DEADLOCKS line: count of `deadlock` markers, count of `deadlock-seen`, state. Sentences are the same words the web will use (REQ-042); wording for "new plan seen" is fixed here and in the spec.
4. Run the contract tests and regenerate only what fails, with the repo's own commands: `go test ./internal/codemode/bindings -update` (the flag is documented in `internal/codemode/bindings/bindings_test.go:22`), `UPDATE_GOLDEN=1 go test ./internal/clicore/cmdtree -run <the failing test>`; read each diff and keep only lines about these fields.
5. Tests (names carry BL1004): MCP `TestBL1004MCPSeriesKeepsServerNumbers` reads `../server/testdata/bl1004-series.golden.json` through the fake and asserts the output `sql.topStatements[0].qHash`, `cpuUs`, `planSeen` and the marker list equal the golden; `TestBL1004MCPEventsListsDeadlockMarkers`; `TestBL1004MCPDropsMalformedRows` (a hash with spaces, a text field). CLI `TestBL1004CLISeriesPrintsServerNumbers` (the table row for rank 1 holds the golden hash and CPU; `-o json` bytes for `sql` equal the MCP tool's), `TestBL1004CLIEventsPrintsDeadlockMarkers`.

## Proof

Fake-row and golden tests only. The live read of the same fields is P-08.

## Depends on

P-01 merged (fields and golden file). Decision D-4 A (no text anywhere) and D-1 A (no object name column).

## Eval

1. `go test ./internal/mcp -run 'TestBL1004' -count=1 -v 2>&1 | grep -c '^--- PASS: TestBL1004'` prints 3 and `grep -c '^--- FAIL'` prints 0.
2. `go test ./internal/clicore/cmdtree -run 'TestBL1004' -count=1 -v 2>&1 | grep -c '^--- PASS: TestBL1004'` prints 2 and `grep -c '^--- FAIL'` prints 0.
3. `go test ./internal/mcp ./internal/clicore/... ./internal/capdata ./internal/codemode/... -count=1` exits 0 (all goldens and contract tests pass).
4. `grep -c "topStatements" internal/codemode/bindings/testdata/unravis.d.ts` prints at least 1; `grep -c "deadlock-seen" internal/clicore/schemas/blackbox.events.json` prints at least 1; `grep -c "topStatements" internal/clicore/schemas/blackbox.series.json` prints at least 1; `grep -c "topStatements" internal/capdata/capabilities.json` prints at least 1.
5. `grep -c "topStatements" internal/mcp/blackbox.go` is at least 2 (decode and description) and `grep -c "deadlock" internal/clicore/cmdtree/blackbox_reads.go` is at least 2.
6. Same numbers across doors: `go test ./internal/server ./internal/mcp ./internal/clicore/cmdtree -run 'TestBL1004GoldenAnswer|TestBL1004MCPSeriesKeepsServerNumbers|TestBL1004CLISeriesPrintsServerNumbers' -count=1` exits 0 (all three read `internal/server/testdata/bl1004-series.golden.json`).
7. `git diff --name-only <BASE>..HEAD | grep -E '^(internal/server|internal/bbsql|internal/blackbox|web)/' | wc -l` prints 0, where `<BASE>` is the commit this packet started from (the merge of P-01).
8. `node tools/completeness/check.mjs --mode pr --base origin/develop --head HEAD` exits 0.

## Parity

- CLI: `unravis blackbox series --group sqlDmv.qhash` (adds the TOP STATEMENTS table and DEADLOCKS line) and `unravis blackbox events` (lists the deadlock markers)
- MCP: `blackbox_get_series` (adds `sql`) and `blackbox_get_events` (lists the deadlock markers)
- Code mode: `blackbox_get_series` and `blackbox_get_events` (same tools; `unravis.d.ts` golden updated in this packet)
