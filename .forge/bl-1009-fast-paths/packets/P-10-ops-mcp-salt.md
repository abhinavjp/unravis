# P-10 `ops_blackbox` and the Salt module take `resolution`

Item folder: `.forge/bl-1009-fast-paths/` (spec.md, decisions.md, context.md). Wave W0 step 6. Risk medium. Release: rc.84. Lane D: after P-09, before P-12 (SHARED-RULES R1); rebase on develop first.

## Outcome

The MCP tool `ops_blackbox` (and so Code mode `unravis.ops_blackbox`) and the Salt function `unravis.blackbox` accept `resolution` and pass it to the child as `--resolution`. The RC Agent can ask UK-01 (BG-SRV-UK-01, the Live web server used for proof) for a 7-day summary at minute resolution. The packet regenerates the generated files its new input moves and leaves a contract fragment.

## Write scope

- `internal/mcp/ops.go` (args `:260-288`, tool text and schema `:669-683`)
- `internal/mcp/ops_resolution_test.go` (new)
- `tools/salt/_modules/unravis.py` (the `blackbox` reader entry `:39-45`, `_value` kinds `:188-250`)
- `tools/salt/tests/test_unravis.py`
- `docs/mcp/contract-fragments/BL-1009-P-10.md` (new; SHARED-RULES R2)
- the generated files this change moves, named in `.forge/bl-1009-fast-paths/generated-set.txt`, made by the three commands in `plan.md` "Generated files"

## Must not change

Child limits (90 s, one at a time, 12 a minute, `--max-bytes-out 98304`, Contract 9 text), the scrubbed environment, the 24 h / 168 h window rule, `internal/mcp/blackbox.go` (P-12 and BL-1012 P-04), `ContractVersion` (P-17).

## Changes

1. MCP input `resolution`: string, accepted values from `blackbox.ParseResolution` (P-08): `raw`, `auto`, `minute`, or 1 to 60 as text or integer (schema pattern checked by test). Appended to the argument list as `--resolution <value>` only when given and only with `summary` true; with rows or events anything but `raw` or `auto` is refused before the child starts, with the shared sentence (REQ-035).
2. Tool text: accepted values, default `auto`, whole-minute widening, a 7-day window allowed with `summary`, what a summary hides, and the names of the answer fields `resolution`, `resolutionMinutes` and `rollup` (REQ-021).
3. Salt: a new typed param `resolution` of an enum kind (`raw`, `auto`, `minute`, `1` to `60`); anything else gives `bad_value`; passed as `--resolution`. No free text reaches the argument list.
4. Fragment and generated files: write the fragment (new optional input `resolution` on `ops_blackbox`, `unravis.ops_blackbox` and the Salt function; why it is additive); run the three update commands of `plan.md` and keep only the diff that names the new input.
5. Tests: `TestBL1009OpsMCPResolution` (args built, refusals, figures equal to the CLI's on a fixture recording), Python `test_blackbox_resolution_valid`, `test_blackbox_resolution_refused` (`"; rm -rf"`, `61`, `0`, `5m` give `bad_value`), `test_blackbox_resolution_argument_list` (the argument list is separate strings, no shell string).

## Proof

`go test ./internal/mcp -run TestBL1009 -count=1` and `python -m pytest tools/salt/tests/test_unravis.py -k resolution -q`.

## Depends on

P-09. Lane D place: after P-09, before P-12. Owner decision D-2 (see `decisions.md` `Status:`). Successor: BL-1009 P-17 folds this packet's fragment `docs/mcp/contract-fragments/BL-1009-P-10.md` into the one contract section and deletes it; P-17 is the last packet of lane D and does not merge before this packet (SHARED-RULES R1, R2).

## Eval

1. `go test ./internal/mcp -run '^TestBL1009OpsMCPResolution$' -count=1 -v 2>&1 | grep -c '^--- PASS: '` prints 1 (created here).
2. `go test ./internal/mcp -run '^TestEveryToolIsSelfDocumenting$' -count=1` exits 0 (`describe_complete_test.go:37`), and `go test ./internal/clicore/cmdtree -run '^TestReadFlagsMatchToolSchemas$' -count=1` exits 0 (`audit_reads_test.go:184`; this test lives in `cmdtree`, not in `mcp`).
3. `python -m pytest tools/salt/tests/test_unravis.py --collect-only -q -k resolution 2>&1 | grep -c 'test_blackbox_resolution_'` prints 3 (created here), and `python -m pytest tools/salt/tests/test_unravis.py -k resolution -q` exits 0.
4. `python -m pytest tools/salt/tests/test_unravis.py -q` exits 0 (whole file).
5. `go test ./internal/capabilities ./internal/clicore/... ./internal/codemode/bindings ./internal/mcp -count=1` exits 0 (whole packages, drift tests included: regenerated here, not later).
6. `grep -c 'resolution' internal/mcp/ops.go` is at least 3; `grep -c 'resolution' tools/salt/_modules/unravis.py` is at least 3.
7. `test -f docs/mcp/contract-fragments/BL-1009-P-10.md` exits 0.
8. `git diff --name-only $BASE..HEAD | grep -vxF -e internal/mcp/ops.go -e internal/mcp/ops_resolution_test.go -e tools/salt/_modules/unravis.py -e tools/salt/tests/test_unravis.py -e docs/mcp/contract-fragments/BL-1009-P-10.md -f .forge/bl-1009-fast-paths/generated-set.txt | wc -l` prints 0 (`$BASE` is the commit the branch was cut from, written in the first commit message as `Base: <sha>`; SHARED-RULES R3).
9. `node tools/completeness/check.mjs --mode pr --base origin/develop --head HEAD` exits 0.

## Parity

- CLI: `unravis ops blackbox --summary --resolution auto` (P-09).
- MCP: `ops_blackbox` with `resolution` (this packet).
- Code mode: `unravis.ops_blackbox` with `resolution` (this packet, same tool).
Parity eval: `TestBL1009OpsMCPResolution` compares the MCP figures with the CLI figures from P-09 on one fixture; the Python test shows the Salt function builds `--resolution`.
