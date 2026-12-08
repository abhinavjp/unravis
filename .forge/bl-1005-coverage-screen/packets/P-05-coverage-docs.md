# P-05 coverage-docs: write the rule down where the next reader looks

Item folder: `.forge/bl-1005-coverage-screen/` (spec.md, decisions.md, context.md). Run every Eval in Git Bash from the repository root. `$BASE` is the commit this packet branched from; the builder writes `Base: <sha>` in the first commit message (SHARED-RULES R3).

Wave W0, step 5 (after P-02 and P-03). Release rc.84. Risk: low. Builder: Haiku or Sonnet, low effort.

## Outcome
The stale rule, the seven types, the status words and the "first in the last 24 hours" meaning are written in the docs a reader or an AI opens, and match the code.

## Write scope
- `docs/blackbox/COVERAGE-MATRIX.md`
- `MCP.md` (only the `blackbox_get_coverage` and `ops_coverage` paragraphs)
- `docs/blackbox/LIVE-CHECK-2026-12-06.md` (append one line under Finding 1: "Fixed in BL-1005 P-02/P-03; re-check live in P-11". Do not rewrite the finding.)

## Must not change
Any code, `docs/mcp/CHANGELOG.md` and `internal/mcp/contract.go` (BL-1009 P-17 owns them; the fragments of P-02 and P-03 are not edited here), `docs/BACKLOG.md` (P-11 owns ticks, SHARED-RULES R8).

## Changes
1. In COVERAGE-MATRIX.md add a "Coverage answer" section: the seven types, the three classes, the status words and `say`, the 5 minute rule per class, rows always present, `behindHostSeconds`.
2. In MCP.md update the two tool descriptions to match `internal/mcp/blackbox_coverage.go` note text.
3. Add the one-line live-check cross reference.

## Proof
Grep checks below.

## Depends on
- P-02, P-03 merged.
- Lane C (SHARED-RULES R1): after P-03 in the lane; it edits `docs/blackbox/COVERAGE-MATRIX.md`, which lane C lists. P-06 follows it.

## Eval
1. `grep -c 'behindHostSeconds' docs/blackbox/COVERAGE-MATRIX.md` prints at least 1, and the same for `MCP.md` (both are checked one file at a time; each prints at least 1).
2. The seven kinds are added by this packet (diff lines only, because `queue` and `services` are already in the file today): `git diff $BASE..HEAD -- docs/blackbox/COVERAGE-MATRIX.md | grep -c '^+.*iis_log'` is at least 1, the same with `queue` is at least 1, and with `services` is at least 1 (SHARED-RULES R5).
3. `node tools/completeness/check.mjs --mode pr --base $BASE --head HEAD` exits 0.
4. `go test ./internal/mcp -run '^TestBL893ChangelogMatchesContract$' -count=1 -v 2>&1 | grep -c '^--- PASS: '` prints 1 (no contract file touched).
5. Only the write scope changed: `git diff --name-only $BASE..HEAD | grep -vxF -e docs/blackbox/COVERAGE-MATRIX.md -e MCP.md -e docs/blackbox/LIVE-CHECK-2026-12-06.md | wc -l` prints 0.

## Parity
- CLI: no: documentation only, no behaviour or door changes in this packet.
- MCP: no: documentation only, the tool text is edited to match the code of P-02.
- Code mode: no: documentation only, no change to `unravis.*` functions.
