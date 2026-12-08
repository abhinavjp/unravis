# P-12 evals-closed-source-read

Item folder: `.forge/bl-1006-bulk-add-sources/` (spec.md, decisions.md, context.md). Run every Eval in Git Bash from the repository root, except lines starting `powershell`. `$BASE` is the commit this packet branched from; the builder writes `Base: <sha>` in the first commit message (SHARED-RULES R3).

Wave W1 (new, 2026-12-08), after P-11. Risk low (tests only, no product code). Touches credentials: no. Release: rc.85. Covers `spec.md` REQ-034 to REQ-036. Not in a merge lane (new test files only).

## Outcome

Tests that prove the owner's answer, end to end, with fakes, through every door: an agent read of a CLOSED saved source opens it; with 8 already open the least recently used one is closed and the new one is opened; a slow open makes the read wait and never fails it; a source that cannot be opened says why for that source; a scoped host cannot reach a source outside its grant; and the three doors return the same ids and states.

## Write scope

- `internal/capabilities/source_manager_parity_test.go` (new; `internal/capabilities` already imports the server, mcp and clicore packages in `rank_parity_test.go`-style tests, UNVERIFIED: `go list -deps ./internal/capabilities | grep -c 'internal/\(server\|mcp\|clicore/cmdtree\)'` is at least 3)
- `internal/capabilities/testdata/source_manager_fixture.json` (new: 12 saved sources, 8 open, a fake clock and fake opens)
- `internal/mcp/audit_closed_source_read_test.go` (new)
- `internal/clicore/cmdtree/audit_closed_source_read_test.go` (new)

## Must not change

Any non-test file.

## Changes

1. Fixture: 12 saved sources `s01` to `s12`, `s01` to `s08` open (used in that order), `s09` to `s12` closed; a fake opener that records opens and closes and can delay or fail one id.
2. `TestBL1006ReadOfAClosedSourceOpensIt`: a read naming `s09` opens it, and the answer is the normal answer.
3. `TestBL1006OpenRotatesTheLeastRecentlyUsed`: after the read of `s09`, `s01` (oldest use) is closed, `s02` to `s09` are open, the saved list still holds 12.
4. `TestBL1006SlowOpenWaitsAndNeverFails`: the fake opener delays `s10` for 3 fake minutes; the read waits (no error, no timeout) and succeeds; two reads for two different closed sources queue in order.
5. `TestBL1006UnopenableSourceNamesItsOwnReason`: `s11` has no stored password: the read of `s11` says `no-stored-password` and the other 11 are unaffected; no message says "cap" or "limit".
6. `TestBL1006ScopedHostCannotOpenOutsideItsGrant`: a host granted `s01`, `s02` asks for `s09`: the fixed scope refusal; nothing is opened.
7. `TestBL1006DoorsOpenAClosedSource`: the CLI path, the MCP bridge and the Code mode binding list the same 12 ids with the same states before and after the read.
8. `TestBL1006NoSourceIsEverDeletedByRotation`: the link store is identical before and after 20 rotating reads.

## Proof

All eight tests pass. They use fakes; the real data path is P-07 step 7.

## Depends on

P-11 (and through it P-09 and P-10).

## Eval

1. `go test ./internal/capabilities ./internal/mcp ./internal/clicore/cmdtree -run '^TestBL1006' -count=1 -v 2>&1 | grep -c '^--- PASS: '` prints at least 8 (all created here: `grep -c '^func TestBL1006' internal/capabilities/source_manager_parity_test.go internal/mcp/audit_closed_source_read_test.go internal/clicore/cmdtree/audit_closed_source_read_test.go` sums to at least 8) and the same command with `grep -c '^--- FAIL'` prints 0.
2. `grep -rn "time.Sleep" internal/capabilities/source_manager_parity_test.go internal/mcp/audit_closed_source_read_test.go internal/clicore/cmdtree/audit_closed_source_read_test.go | wc -l` prints 0 (a fake clock, no real waits).
3. `git diff --name-only $BASE..HEAD | grep -vxF -e internal/capabilities/source_manager_parity_test.go -e internal/capabilities/testdata/source_manager_fixture.json -e internal/mcp/audit_closed_source_read_test.go -e internal/clicore/cmdtree/audit_closed_source_read_test.go | wc -l` prints 0.
4. `node tools/completeness/check.mjs --mode pr --base $BASE --head HEAD` exits 0.

## Parity

- CLI: `unravis audit sources list` (exists; Eval 1 `TestBL1006DoorsOpenAClosedSource`).
- MCP: `audit_list_sources` and the audit read tools (exist; same test).
- Code mode: `unravis.audit_list_sources` (exists; same test).
