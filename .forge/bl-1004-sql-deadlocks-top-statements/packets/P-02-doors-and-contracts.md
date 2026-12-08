# P-02 The three doors: MCP, CLI and Code mode return the same new fields

Item folder: `.forge/bl-1004-sql-deadlocks-top-statements/` (spec.md, decisions.md, context.md). Run every Eval in Git Bash from the repository root (lines starting `pwsh` excepted). `$BASE` is the commit this packet branched from; the builder writes `Base: <sha>` in the first commit message (SHARED-RULES R3).

Wave W0 step 2 (starts when P-01 is merged to develop). Release: rc.84. Risk: medium (contract files and golden files; many tests compare them).

## Outcome

`blackbox_get_series` (MCP and Code mode) returns a `sql` object with `topStatements`, `topStatementsState`, `deadlocksState`, `deadlocksCut`, `deadlocksTotal`. `unravis blackbox series` prints a TOP STATEMENTS table and a DEADLOCKS line, and `-o json` prints the same data as the MCP tool. `blackbox_get_events` and `unravis blackbox events` list the `deadlock` and `deadlock-seen` markers (kind and time; the MCP marker carries no detail field). Help text, the CLI schema, the capabilities list and the Code mode type file describe them. A test per door reads the golden answer made by P-01 and asserts the same numbers.

## Write scope

- `internal/mcp/blackbox.go`: decode `sql` into `bbSeriesIn` (struct at line 357), write it into the series output map (line 660), clean every string with `cleanText`, cap rows at 20 and plans at 8, update the two tool description strings (series at `blackboxTools`, events at line 785) to name the new fields, the marker kinds and what `deadlocksCut` and `deadlocksTotal` mean.
- `internal/mcp/blackbox_test.go`: let the existing fake serve a raw series reply (add one field, for example `rawSeries []byte`, read by the fake route; read `newBBFake` first).
- `internal/mcp/blackbox_bl1004_test.go` (new).
- `internal/clicore/cmdtree/blackbox_reads.go`: print the table and lines in `blackboxSeriesTable` (line 305), update the `long` help of `blackboxSeriesSpec` (line ~55) and `blackboxEventsSpec` (line 71-79).
- `internal/clicore/cmdtree/blackbox_bl1004_test.go` (new).
- `internal/clicore/schemas/blackbox.series.json`, `internal/clicore/schemas/blackbox.events.json`.
- `internal/capdata/capabilities.json` (series and events entries; line ~657 and its CLI twin at ~2632), `internal/capdata/llms.txt`, `docs/llms.txt` (regenerated with the generator the failing drift test names, never merged by hand).
- `internal/clicore/cmdtree/testdata/adapter-contracts.golden`, `internal/codemode/bindings/testdata/unravis.d.ts`.
- `docs/mcp/contract-fragments/BL-1004-P-02.md` (new, plain text: what changed and why; SHARED-RULES R2).

## Must not change

The 40-line cap, the line selectors (`sqlDmv.health`, `sqlDmv.qhash`), `bbMaxMarkers` (100), `internal/server/**` (P-01's fields are used as they come; if a field is wrong, send it back to P-01), any `web/` file, the read limits (6 calls a minute), `ContractVersion` in `internal/mcp/contract.go` and `docs/mcp/CHANGELOG.md` (only BL-1009 P-17 edits them, SHARED-RULES R2).

## Changes

1. Decode and pass through, do not recompute: ranks, sums, `planSeen` come from the server unchanged. Strings are run through `cleanText`; hashes are re-checked against `^0x[0-9A-Fa-f]{16}$` and a row that fails is dropped and counted in `sql.droppedRows` (a bad server never puts free text into a tool answer).
2. Markers: no code change is needed to pass the kinds (`markers[i].Kind` is already cleaned and passed), only the description text and the schema enum/notes. Keep the 100 cap; the server already limits deadlock markers to 50.
3. CLI table: columns RANK, STATEMENT (the hash), CPU TIME (ms, from `cpuUs`), TOTAL TIME (ms), DISK READS, TIMES RUN, PLANS SEEN (count and the first fingerprint), NEW PLAN (`yes` and the time, or `-`), followed by a line for each non-`rows` state in plain words. DEADLOCKS line: count of `deadlock` markers, count of `deadlock-seen`, state, and when `deadlocksCut` is above 0 the sentence "Showing the newest 50 of N deadlocks" with N from `deadlocksTotal` (REQ-045). Sentences are the same words the web will use (REQ-042); wording for "new plan seen" is fixed here and in the spec.
4. Run the contract tests and regenerate only what fails, with the repo's own commands: `go test ./internal/codemode/bindings -update` (the flag is documented in `internal/codemode/bindings/bindings_test.go:22`), `UPDATE_GOLDEN=1 go test ./internal/clicore/cmdtree -run <the failing test>`, and the generator that the failing `go test ./internal/capabilities ./internal/capdata` names for `capabilities.json` and the two `llms.txt`; read each diff and keep only lines about these fields.
5. Fragment `docs/mcp/contract-fragments/BL-1004-P-02.md`: "`blackbox_get_series` output gains `sql` (`topStatements`, `topStatementsState`, `deadlocksState`, `deadlocksCut`, `deadlocksTotal`); `blackbox_get_events` lists markers of kind `deadlock` and `deadlock-seen`. Additive output fields, no tool added." P-17 of BL-1009 decides how it is worded in the changelog.
6. Tests (names carry BL1004, all created here): MCP `TestBL1004MCPSeriesKeepsServerNumbers` reads `../server/testdata/bl1004-series.golden.json` through the fake and asserts the output `sql.topStatements[0].qHash`, `cpuUs`, `planSeen`, `deadlocksTotal` and the marker list equal the golden; `TestBL1004MCPEventsListsDeadlockMarkers`; `TestBL1004MCPDropsMalformedRows` (a hash with spaces, a text field). CLI `TestBL1004CLISeriesPrintsServerNumbers` (the table row for rank 1 holds the golden hash and CPU; `-o json` bytes for `sql` equal the MCP tool's), `TestBL1004CLIEventsPrintsDeadlockMarkers`, `TestBL1004CLIDeadlocksCutSentence` (an answer with `deadlocksCut` 23 and `deadlocksTotal` 73 prints "Showing the newest 50 of 73 deadlocks").

## Proof

Fake-row and golden tests only. The live read of the same fields is P-08.

## Depends on

- P-01 merged (fields and golden file). Decision D-4 A (no text anywhere) and D-1 A (no object name column).
- Lane D (SHARED-RULES R1): after BL-1002 P-03 is merged to develop; BL-1005 P-02 starts after this packet is merged. It edits `internal/mcp/blackbox.go` and `internal/clicore/cmdtree/blackbox_reads.go`.
- Lane S, one file: it also edits `internal/clicore/schemas/blackbox.series.json`, which lane S lists without a BL-1004 P-02 slot. This packet takes the slot right after BL-1004 P-01 and must be merged before BL-1008 P-01 starts (written in the triage as MOVED to the coordinator).
- Successor: BL-1009 P-17 folds this packet's contract fragment (`docs/mcp/contract-fragments/BL-1004-P-02.md`) and merges after this packet (SHARED-RULES R1 lane D and R2).

## Eval

1. `go test ./internal/mcp -run '^(TestBL1004MCPSeriesKeepsServerNumbers|TestBL1004MCPEventsListsDeadlockMarkers|TestBL1004MCPDropsMalformedRows)$' -count=1 -v 2>&1 | grep -c '^--- PASS: '` prints 3, and `grep -c '^func TestBL1004' internal/mcp/blackbox_bl1004_test.go` prints 3.
2. `go test ./internal/clicore/cmdtree -run '^(TestBL1004CLISeriesPrintsServerNumbers|TestBL1004CLIEventsPrintsDeadlockMarkers|TestBL1004CLIDeadlocksCutSentence)$' -count=1 -v 2>&1 | grep -c '^--- PASS: '` prints 3, and `grep -c '^func TestBL1004' internal/clicore/cmdtree/blackbox_bl1004_test.go` prints 3.
3. `go test ./internal/mcp ./internal/clicore/... ./internal/capdata ./internal/capabilities ./internal/codemode/... -count=1` exits 0 (all goldens, drift and contract tests pass).
4. `grep -c "topStatements" internal/codemode/bindings/testdata/unravis.d.ts` prints at least 1; `grep -c "deadlock-seen" internal/clicore/schemas/blackbox.events.json` prints at least 1; `grep -c "topStatements" internal/clicore/schemas/blackbox.series.json` prints at least 1; `grep -c "deadlocksTotal" internal/capdata/capabilities.json` prints at least 1. (Counted on files that do not hold these words before this packet; the builder records the before-counts, all 0, in the PR.)
5. `grep -c "topStatements" internal/mcp/blackbox.go` is at least 2 (decode and description) and `grep -c "deadlock" internal/clicore/cmdtree/blackbox_reads.go` is at least 2.
6. Same numbers across doors: `go test ./internal/server ./internal/mcp ./internal/clicore/cmdtree -run '^(TestBL1004GoldenAnswer|TestBL1004MCPSeriesKeepsServerNumbers|TestBL1004CLISeriesPrintsServerNumbers)$' -count=1 -v 2>&1 | grep -c '^--- PASS: '` prints 3 (all three read `internal/server/testdata/bl1004-series.golden.json`).
7. Contract: `test -f docs/mcp/contract-fragments/BL-1004-P-02.md` exits 0; `git diff --name-only $BASE..HEAD | grep -cE '^(internal/mcp/contract.go|docs/mcp/CHANGELOG.md)$'` prints 0; `go test ./internal/mcp -run '^TestBL893ChangelogMatchesContract$' -count=1 -v 2>&1 | grep -c '^--- PASS: '` prints 1.
8. Only the write scope changed or was regenerated by the named commands: `git diff --name-only $BASE..HEAD | grep -vxF -e internal/mcp/blackbox.go -e internal/mcp/blackbox_test.go -e internal/mcp/blackbox_bl1004_test.go -e internal/clicore/cmdtree/blackbox_reads.go -e internal/clicore/cmdtree/blackbox_bl1004_test.go -e internal/clicore/schemas/blackbox.series.json -e internal/clicore/schemas/blackbox.events.json -e internal/capdata/capabilities.json -e internal/capdata/llms.txt -e docs/llms.txt -e internal/clicore/cmdtree/testdata/adapter-contracts.golden -e internal/codemode/bindings/testdata/unravis.d.ts -e docs/mcp/contract-fragments/BL-1004-P-02.md | wc -l` prints 0. And nothing under `internal/server`, `internal/bbsql`, `internal/blackbox` or `web` changed: `git diff --name-only $BASE..HEAD | grep -cE '^(internal/server|internal/bbsql|internal/blackbox|web)/'` prints 0.
9. `node tools/completeness/check.mjs --mode pr --base $BASE --head HEAD` exits 0.

## Parity

- CLI: `unravis blackbox series --group sqlDmv.qhash` (adds the TOP STATEMENTS table and DEADLOCKS line) and `unravis blackbox events` (lists the deadlock markers)
- MCP: `blackbox_get_series` (adds `sql`) and `blackbox_get_events` (lists the deadlock markers)
- Code mode: `blackbox_get_series` and `blackbox_get_events` (same tools; `unravis.d.ts` golden updated in this packet)

Proof of equal numbers: Eval 6 (one golden file, three readers).
