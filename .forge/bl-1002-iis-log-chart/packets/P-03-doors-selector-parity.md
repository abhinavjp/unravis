# P-03 Doors: site selector, texts and the three-place key test

Item folder: `.forge/bl-1002-iis-log-chart/` (context.md, decisions.md, spec.md, plan.md).

Wave W0 step 2. Release rc.84. Risk medium. This packet owns `internal/mcp/blackbox.go`, `internal/clicore/cmdtree/blackbox_reads.go` and the Code mode declaration for BOTH BL-1002 and BL-1003 door text.

## Outcome
Anyone calling the CLI, MCP tool or Code mode for `iisLog` gets every key of the fixture, can ask for one site's lines (REQ-007), gets one plain refusal for a site that is not there (REQ-026), and the help says what the group holds (including exact 5xx, flags and counts per reading). One test proves the screen's key list, the server answer and the tool agree.

## Write scope
- `internal/mcp/blackbox.go`
- `internal/mcp/blackbox_iislog_parity_test.go` (new)
- `internal/clicore/cmdtree/blackbox_reads.go`
- `internal/clicore/cmdtree/blackbox_iislog_help_test.go` (new)
- `internal/clicore/schemas/blackbox.series.json` (the `groups.items` enum becomes the same `anyOf` as the tool, see Changes 1)
- `docs/mcp/contract-fragments/BL-1002-P-03.md` (new; SHARED-RULES R2)
- Generated, rewritten by the named command and never hand-edited (SHARED-RULES R2): `internal/codemode/bindings/testdata/unravis.d.ts` (`go test ./internal/codemode/bindings -update`); `internal/capdata/capabilities.json`, `internal/capdata/llms.txt` and `docs/llms.txt` (`go test ./internal/capabilities -run TestUpdateGolden -update`); and any golden in `internal/clicore/cmdtree/testdata/` that `UPDATE_GOLDEN=1 go test ./internal/clicore/cmdtree -run ParityCompareAndFollowUps` changes.

## Must not change
- `internal/server/*` (P-01); the 40-line and 4-group limits (`blackbox.go:32-34`); every other group's selector; the `sqlDmv.health` and `sqlDmv.qhash` selectors; `internal/mcp/contract.go` and `docs/mcp/CHANGELOG.md` (SHARED-RULES R2).

## Changes
1. Accept the selector `iisLog.W3SVC<digits>` (up to 9 digits) beside `iisLog`. The tool's `groups` items are a closed `enum` built from `bbSeriesSelectors` (`blackbox.go:53`, schema built at `:766-784`, checked by `slices.Contains` at `:443`), and a pattern cannot live in an enum. So the schema builder writes `anyOf: [{"enum": [...]}, {"type":"string","pattern":"^iisLog\\..{1,64}$"}]` (the loose pattern is on purpose: the handler, not the schema, explains a wrong selector in plain words, REQ-026), and `bbGroupSet` (`blackbox.go:437`) accepts a text that matches `^iisLog\.W3SVC[0-9]{1,9}$`, keeping up to 4 selectors in all. The code-mode type generator renders `anyOf` as a union (`internal/codemode/tsgen/tsgen.go:322`), so the regenerated `groups` type is the old literals plus `string`; read the regenerated line and say so in the PR.
2. Select lines like `sqlSelected` does (`blackbox.go:~631`): for selector `iisLog.W3SVC<n>` keep a line of group `iisLog` when its key starts with `iisLog.W3SVC<n>.` or when it is a group line (a key with no `W3SVC` part: `coverSec`, `omitted`, and after BL-1002 P-04 the `leftOut*` lines). Keep the group's cover entry (`blackbox.go:~652`) when any `iisLog` selector is given. One site has at most 25 site lines plus the group lines, so it fits in 40.
3. Refusals (REQ-026), one plain sentence, same text on all doors (the CLI runs this tool): a text after `iisLog.` that is not `W3SVC<digits>` (for example a site name) is refused before any read with "Give a site as its W3SVC folder number, for example iisLog.W3SVC1. Site names are not accepted."; a site that has no line in the answer for the window is refused after the read with "No site W3SVC9 has readings in this window. Sites with readings: W3SVC1, W3SVC2." (ids only, at most 32, taken from the keys of the `iisLog` lines the tool already holds; never names, because names are written by the monitored host and are untrusted text).
4. Update the tool description (`blackbox.go:784`), the group argument description, the CLI long help and the `--group` flag hint (`blackbox_reads.go:55-56,68`) for `iisLog` (counts, exact 500/502/503/504, flags as lines named `flag...` where a point means it happened, the selector and the refusal) and one sentence for `http` ("one set of lines per app pool, named by the pool"). BL-1003's door text is part of this packet.
5. Tests created here, in `internal/mcp/blackbox_iislog_parity_test.go` (they start the real server handler with the demo recording (P-02) or a recording seeded from the fixture, never `bbFake`): `TestBBIISLogKeysThroughTheTool` calls `blackbox_get_series` with `["iisLog.W3SVC1"]` and `["iisLog"]` and asserts (a) every `siteKeys` entry of the fixture is returned for the one site, (b) every `flagKeys` entry is returned for the site that carried the flag, (c) with three sites and `["iisLog"]` the answer has 40 lines and `truncated` true, (d) the keys equal what `buildBBSeries` returns for the same samples, (e) every `groupKeys` entry of the fixture is returned when its line has a point (the three `leftOut*` keys are added by P-04, which runs this test again); `TestBBIISLogSelectorSchema` asserts the tool's input schema accepts `["iisLog.W3SVC1"]` and refuses a text that does not start with a listed group or `iisLog.` (use the validator helper that `TestBlackboxAnswersValidateAgainstNarrowedSchemas` at `blackbox_test.go:609` uses); `TestBBIISLogUnknownSiteRefused` asserts both refusals of Changes 3, that the second lists only ids, and that a site that exists but has no point in the window is NOT refused (its lines come back with gaps).
6. Tests created in `internal/clicore/cmdtree/blackbox_iislog_help_test.go`: `TestBlackboxSeriesCLIRunsTheTool` (`blackbox.series` maps to tool `blackbox_get_series` and passes the group text unchanged; read the op table; extends the style of `internal/clisrv/handler_test.go:99`) and `TestBlackboxIISLogHelp` (the long help names the selector, the flag lines and exact 5xx).
7. No new Code mode test: the golden test `go test ./internal/codemode/bindings` pins the declaration (it fails until `-update` is run).
8. Fragment `docs/mcp/contract-fragments/BL-1002-P-03.md`: "blackbox_get_series and CLI blackbox series accept groups `iisLog.W3SVC<id>`; one refusal sentence for an unknown site; descriptions of iisLog and http updated; additive, no new tool."

## Proof
Go tests with the real server handler (not `bbFake`). Live: P-05.

## Depends on
P-01 (the fixture and the keys). P-02 for the seeded recording, or the builder seeds with `iisLogSample` style helpers. Lane D (SHARED-RULES R1): place 1 in the lane order; BL-1004 P-02 and later packets of the lane follow it. Successor: BL-1009 P-17 folds this packet's contract fragment and merges after this packet (SHARED-RULES R2). Lane S: this packet edits `internal/clicore/schemas/blackbox.series.json`, so its place is after P-01 and before P-04 (P-04 depends on it).

## Eval
1. `go test ./internal/mcp -run 'TestBBIISLogKeysThroughTheTool|TestBBIISLogSelectorSchema|TestBBIISLogUnknownSiteRefused' -count=1 -v 2>&1 | grep -c '^--- PASS: '` prints 3 (created here).
2. `go test ./internal/mcp -run 'TestBBGroupsAreTheRealSeriesGroups|TestBlackboxAnswersValidateAgainstNarrowedSchemas|TestBlackboxToolsAreReadOnlyAndStrict' -count=1 -v 2>&1 | grep -c '^--- PASS: '` prints 3 (existing, `blackbox_test.go:403,609,632`).
3. `go test ./internal/clicore/cmdtree -run 'TestBlackboxSeriesCLIRunsTheTool|TestBlackboxIISLogHelp' -count=1 -v 2>&1 | grep -c '^--- PASS: '` prints 2 (created here).
4. `go test ./internal/capabilities ./internal/codemode/... ./internal/clicore/... -count=1` exits 0 (drift, declaration and schema tests, after the three regeneration commands of the Write scope).
5. `grep -c "iisLog.W3SVC" internal/mcp/blackbox.go` is at least 2 (it is 0 before this packet).
6. `grep -c "iisLog" internal/codemode/bindings/testdata/unravis.d.ts` is at least 1 more than before the packet (record both counts in the PR).
7. `git diff --name-only $BASE..HEAD` lists only paths from `## Write scope` (`$BASE` is the commit the builder branched from, written as `Base: <sha>` in the first commit message; SHARED-RULES R3).
8. `node tools/completeness/check.mjs --mode pr --base origin/develop --head HEAD` exits 0.

## Parity
- CLI: `unravis blackbox series --group iisLog.W3SVC1` (new selector) and `--group iisLog`
- MCP: `blackbox_get_series` (groups `iisLog.W3SVC<id>`, `iisLog`)
- Code mode: `unravis.blackbox_get_series`
Eval: Evals 1 and 3 are the door-equals-screen proof (same fixture as P-01).
