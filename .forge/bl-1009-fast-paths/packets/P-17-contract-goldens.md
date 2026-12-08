# P-17 The one contract bump for rc.84 and the generated files (all items)

> **Update 2026-12-08 (replan).** BL-1010 P-02 is deferred last (the central pull has no place in the owner's new flow), so this packet no longer waits for it and no longer folds its fragment. The fixed list is 18 fragment writers: 16 required (unchanged) and 2 conditional (`BL-1002-P-04`, `BL-1003-P-03`). Read "19" and "three conditional" below as 18 and two, and Eval 14 without `BL-1010-P-02`. BL-1010 P-02 does its own contract bump later (R2: items shipped later bump after rc.84). BL-1006 P-10 and P-11 (rc.85) add their own bump after this packet.

Item folder: `.forge/bl-1009-fast-paths/` (spec.md, decisions.md, context.md). Wave W0 step 14 (the last W0 packet of rc.84 doors work, SHARED-RULES R2). Risk low. Release: rc.84. Every door packet already regenerated its own generated files and left a fragment; this packet only bumps, folds and reconciles.

## Outcome

`ContractVersion` is one higher than on develop when this packet starts (9 today), `docs/mcp/CHANGELOG.md` has one new section `## Contract <n>` that folds every fragment in `docs/mcp/contract-fragments/` (BL-1009, BL-1012 and the other items' rc.84 fragments), the fragments are deleted, and the generated files agree with the code. The drift tests pass.

## Write scope

- `internal/mcp/contract.go`
- `docs/mcp/CHANGELOG.md`
- `docs/mcp/contract-fragments/*.md` (deleted here, nothing added)
- the generated files named in `.forge/bl-1009-fast-paths/generated-set.txt` (re-run only to reconcile; the diff is expected to be small)
- `tools/release/partial-groups.txt` (only if BL-1009 gets a `Group:` field; see change 4; append-only file, SHARED-RULES R1b: add the one line, keep every other line, and on a conflict keep both sides; BL-1002 P-13 and BL-1003 P-11 add their own lines to the same file and this packet does not wait for them)

## Must not change

Older changelog sections (`CHANGELOG.md:5`: never edit an older section), tool names, any tool code (other packets).

## Changes

1. Read `ls docs/mcp/contract-fragments/` first. Set `ContractVersion` to one more than `git show origin/develop:internal/mcp/contract.go` has (`:12`; 9 today). Never write a fixed number from this plan.
2. One section `## Contract <n>` in the exact format `TestBL893ChangelogMatchesContract` reads (`Tools:` line, `Code mode adds:` line, free text below), placed where `## Contract 9` is relative to the older ones. The text folds the fragments and says why it is a bump: a call can now answer with a status object instead of data (`resultId`, `cancel`, `acceptHandle`); it lists the new optional inputs (`resolution`, `resultId`, `cancel`, `sourceNames`, `batch`, `rank`) and the new optional output fields (`resolution`, `resolutionMinutes`, `rollup`, `ranked`, `emptyReason`), says existing callers see no change, says `ops_blackbox` has no handle and why, and carries the other items' fragments unchanged in meaning. BL-1012's names alone would need no bump (`CHANGELOG.md:49`); they ride this one.
3. Delete every fragment file. Re-run the three update commands of `plan.md` ("Generated files"); read the diff: only lines that name this contract or a name from the fragments may change.
4. Release split (SHARED-RULES R6): `grep -n 'BL-1009' docs/BACKLOG.md` shows no `Group:` field today, so the feature-group gate has no partial group for this item and no line is needed. If a `Group:` field is added to BL-1009 before rc.84, add the dated line `fast-paths | per-minute summaries, still-running tickets and the batch reader are merged for rc.84; the chart screen (P-18) waits for the BL-1011 prototype approval | <expiry YYYY-MM-DD>` to `tools/release/partial-groups.txt` in this packet.

## Proof

Drift tests green; the diff contains only the new names and the fold.

## Depends on

Every fragment writer, as one FIXED list (R2A-34; it is not "for example" and not found by `ls`; this packet does not start before each of them is merged to develop). Fragment files (each is named `docs/mcp/contract-fragments/<name>.md`). Required at `$BASE` (16): `BL-1002-P-01`, `BL-1002-P-03`, `BL-1003-P-02`, `BL-1004-P-02`, `BL-1005-P-02`, `BL-1005-P-03`, `BL-1008-P-10`, `BL-1009-P-09`, `BL-1009-P-10`, `BL-1009-P-12`, `BL-1009-P-14`, `BL-1009-P-16`, `BL-1012-P-03`, `BL-1012-P-04`, `BL-1012-P-05`, `BL-1012-P-07`. Conditional (2; present at `$BASE` only in the stated case, otherwise the PR says why): `BL-1002-P-04` (dropped when BL-1002 D-1 is answered B), `BL-1003-P-03` (written only if a unit changes after the live read). (`BL-1010-P-02` was the third; it is deferred last, 2026-12-08.) All 18 packets are W0 and rc.84, and none waits for a screen or a prototype, so none can wait on P-17 or create a cycle (checked on the grooming date by reading the Wave, Release and Depends lines of each); BL-1003 P-03 is the only one with a live read upstream (its P-01 record) and is conditional for that reason (list from a grep of the packet folders on the grooming date; a writer whose own packet names a fragment not in this list is a defect to report to the coordinator, who updates the list here, never a reason to merge first). If a packet is cut from rc.84, its fragment is not on develop and its names are left out of the section; the PR names it and Eval 13 excepts it.

Lane D place (SHARED-RULES R1, final): P-17 is the LAST packet of lane D. The lane runs ... BL-1009 P-12, BL-1012 P-03, P-04, P-05, P-07, BL-1009 P-14, then this packet (BL-1010 P-02 left the lane on 2026-12-08); each fragment writer names P-17 as its successor. P-16 (batch doors, not a lane D file packet) is also merged first because it writes a fragment. The earlier text "before BL-1010 P-02" is withdrawn (R2A-33): BL-1010 P-02 would have written a fragment, but it is now deferred last, so nothing waits for it.

## Eval

1. `N0=$(git show origin/develop:internal/mcp/contract.go | grep -oE 'ContractVersion = [0-9]+' | grep -oE '[0-9]+$'); grep -cE "ContractVersion = $((N0+1))([^0-9]|$)" internal/mcp/contract.go` prints 1.
2. `[ "$(grep -c '^## Contract ' docs/mcp/CHANGELOG.md)" -eq "$(( $(git show origin/develop:docs/mcp/CHANGELOG.md | grep -c '^## Contract ') + 1 ))" ]` exits 0.
3. `go test ./internal/mcp -run '^TestBL893ChangelogMatchesContract$' -count=1 -v 2>&1 | grep -c '^--- PASS: '` prints 1 (exists, `contract_test.go:60`).
4. `go test ./internal/capabilities ./internal/clicore/... ./internal/codemode/bindings ./internal/mcp -count=1` exits 0 (whole packages: every drift test).
5. `ls docs/mcp/contract-fragments 2>/dev/null | wc -l` prints 0 (all folded and deleted).
6. In the new section (the first `## Contract` heading): `awk '/^## Contract /{n++} n==1' docs/mcp/CHANGELOG.md | grep -c 'resolution'` is at least 1, and the same awk with `resultId` is at least 1, and with `rank` is at least 1.
7. `grep -c 'resolutionMinutes' docs/llms.txt` is at least 1 and `grep -c 'emptyReason' docs/llms.txt` is at least 1 and `grep -c 'retryAfterSeconds' docs/llms.txt` is at least 1 and `grep -c 'sourceNames' docs/llms.txt` is at least 1 (all four print 0 on develop today; each token of a packet cut from rc.84 is excepted and the PR names the packet).
8. `git diff $BASE..HEAD -- docs/mcp/CHANGELOG.md | grep -c '^-[^-]'` prints 0 (nothing removed from older sections).
9. `git diff --name-only $BASE..HEAD | grep -vxF -e internal/mcp/contract.go -e docs/mcp/CHANGELOG.md -e tools/release/partial-groups.txt -f .forge/bl-1009-fast-paths/generated-set.txt | grep -vc '^docs/mcp/contract-fragments/'` prints 0 (`$BASE` is the commit the branch was cut from, written in the first commit message as `Base: <sha>`; SHARED-RULES R3).
10. `[ "$(grep 'BL-1009' docs/BACKLOG.md | grep -c 'Group:')" = 0 ] || [ "$(grep -c '^fast-paths |' tools/release/partial-groups.txt)" = 1 ]` exits 0.
11. `node tools/completeness/check.mjs --mode pr --base origin/develop --head HEAD` exits 0.
12. Every fragment present at `$BASE` is deleted and none is left or added: `[ "$(git diff --diff-filter=D --name-only $BASE..HEAD -- docs/mcp/contract-fragments | sort)" = "$(git ls-tree -r --name-only $BASE docs/mcp/contract-fragments | sort)" ]` exits 0, and `git diff --diff-filter=AM --name-only $BASE..HEAD -- docs/mcp/contract-fragments | wc -l` prints 0.
13. No required fragment writer was skipped (R2A-34): `for f in BL-1002-P-01 BL-1002-P-03 BL-1003-P-02 BL-1004-P-02 BL-1005-P-02 BL-1005-P-03 BL-1008-P-10 BL-1009-P-09 BL-1009-P-10 BL-1009-P-12 BL-1009-P-14 BL-1009-P-16 BL-1012-P-03 BL-1012-P-04 BL-1012-P-05 BL-1012-P-07; do git cat-file -e $BASE:docs/mcp/contract-fragments/$f.md 2>/dev/null || echo "MISSING $f"; done | wc -l` prints 0 (a packet cut from rc.84 shows as MISSING and is the only allowed exception, named in the PR).
14. Conditional writers: `for f in BL-1002-P-04 BL-1003-P-03; do git cat-file -e $BASE:docs/mcp/contract-fragments/$f.md 2>/dev/null || echo "MISSING $f"; done | grep -vcE "^MISSING (BL-1002-P-04|BL-1003-P-03)$"` prints 0 (only these two names may be missing, and the PR body gives the stated case for each one that is).

## Parity

- CLI: `unravis capabilities` prints the new flags (generated from the same code).
- MCP: `tools/list` and `initialize` report the new contract number (`internal/mcp/contract.go:41`).
- Code mode: `unravis_types` (its typings are generated from the tool text and carry the new inputs).
Parity eval: `TestManifestEqualsCommittedGolden` (`internal/capabilities/drift_test.go:53`), `TestBL893ChangelogMatchesContract`.
