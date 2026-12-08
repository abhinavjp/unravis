# P-17 Contract 10 and the generated files (both items)

Wave W0-i (the last W0 packet). Risk low. Release: the same rc as the packets it covers. This packet owns every shared generated file so no other packet writes them.

## Outcome

One new contract section, `ContractVersion` 10, and the regenerated capability files, for `resolution`, the "still running" status, `sourceNames`/`batch` (BL-1009) and `rank`/`ranked` (BL-1012). The drift tests pass again.

## Write scope

- `internal/mcp/contract.go`
- `docs/mcp/CHANGELOG.md`
- `internal/capdata/capabilities.json`
- `internal/capdata/llms.txt`
- `docs/llms.txt`
- `internal/capabilities/docs.go` (only if the generator needs a curated entry; the drift test says)

## Must not change

Older changelog sections (`CHANGELOG.md:5`: never edit an older section), tool names, any tool code (other packets).

## Changes

1. `ContractVersion` 9 to 10 (`internal/mcp/contract.go:12`). One section `## Contract 10` in the exact format `TestBL893ChangelogMatchesContract` reads (`Tools:` line, `Code mode adds:` line). The text says why it is a bump: a call can now answer with a status instead of data; lists the new optional inputs (`resolution`, `resultId`, `sourceNames`, `batch`, `rank`) and the new optional output fields (`resolution`, `resolutionMinutes`, `rollup`, `ranked`); says existing callers see no change; says `ops_blackbox` has no handle and why.
2. Regenerate with the command the drift test prints (`internal/capabilities/drift_test.go:28`): `go test ./internal/capabilities -run TestUpdateGolden -update` and `UPDATE_GOLDEN=1 go test ./internal/clicore/cmdtree -run ParityCompareAndFollowUps`.
3. Read the diff of the three generated files: only lines naming the new inputs and fields change.

## Proof

Drift tests green; the diff contains only the new names.

## Depends on

BL-1009 P-10, P-12, P-14, P-16; BL-1012 P-04, P-05, P-06, P-07. (If a packet is cut from the release, its names are left out of the section.)

## Eval

1. `go test ./internal/capabilities -count=1` exits 0.
2. `go test ./internal/mcp -run 'TestBL893ChangelogMatchesContract' -count=1` exits 0.
3. `grep -c '^## Contract 10' docs/mcp/CHANGELOG.md` is 1; `grep -c 'ContractVersion = 10' internal/mcp/contract.go` is 1.
4. `grep -c 'resolution' docs/llms.txt` is at least 3; `grep -c 'rank' docs/llms.txt` is at least 3; `grep -c 'resultId' docs/llms.txt` is at least 2.
5. `git diff origin/develop...HEAD --stat -- docs/mcp/CHANGELOG.md | tail -1` shows no deleted lines (`grep -c '^-[^-]'` on the diff of that file is 0).
6. `git diff --name-only origin/develop...HEAD` lists only files of the write scope.
7. `node tools/completeness/check.mjs --mode pr --base origin/develop --head HEAD` exits 0.

## Parity

- CLI: `unravis capabilities` prints the new flags (generated from the same code).
- MCP: `tools/list` and `initialize` report contract 10 (`internal/mcp/contract.go:41`).
- Code mode: the typings of `unravis_types` are generated from the tool text and carry the new inputs.
Parity eval: `TestManifestEqualsCommittedGolden`, `TestBL893ChangelogMatchesContract`.
