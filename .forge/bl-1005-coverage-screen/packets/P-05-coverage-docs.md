# P-05 coverage-docs: write the rule down where the next reader looks

Wave W0, step 5 (after P-02 and P-03). Release rc.84. Risk: low. Builder: Haiku or Sonnet, low effort.

## Outcome
The stale rule, the seven types, the status words and the "first in the last 24 hours" meaning are written in the docs a reader or an AI opens, and match the code.

## Write scope
- `docs/blackbox/COVERAGE-MATRIX.md`
- `MCP.md` (only the `blackbox_get_coverage` and `ops_coverage` paragraphs)
- `docs/blackbox/LIVE-CHECK-2026-12-06.md` (append one line under Finding 1: "Fixed in BL-1005 P-02/P-03; re-check live in P-11". Do not rewrite the finding.)

## Must not change
Any code, `docs/mcp/CHANGELOG.md` (P-02 owns it), `docs/BACKLOG.md` (P-11 owns ticks).

## Changes
1. In COVERAGE-MATRIX.md add a "Coverage answer" section: the seven types, the three classes, the status words and `say`, the 5 minute rule per class, rows always present, `behindHostSeconds`.
2. In MCP.md update the two tool descriptions to match `internal/mcp/blackbox_coverage.go` note text.
3. Add the one-line live-check cross reference.

## Proof
Grep checks below.

## Depends on
P-02, P-03.

## Eval
1. `grep -c "behindHostSeconds" docs/blackbox/COVERAGE-MATRIX.md MCP.md` prints at least 1 for each file.
2. `grep -c "iis_log" docs/blackbox/COVERAGE-MATRIX.md` is at least 1 and `grep -c "queue" docs/blackbox/COVERAGE-MATRIX.md` is at least 1.
3. `node tools/completeness/check.mjs --mode pr --base origin/develop --head HEAD` exits 0.
4. `go test ./internal/mcp -run "TestBL893ChangelogMatchesContract" -count=1` exits 0 (docs untouched in the contract file).

## Parity
- CLI: no: documentation only, no behaviour or door changes in this packet.
- MCP: no: documentation only, the tool text is edited to match the code of P-02.
- Code mode: no: documentation only, no change to `unravis.*` functions.
