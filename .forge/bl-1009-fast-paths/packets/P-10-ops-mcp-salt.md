# P-10 `ops_blackbox` and the Salt module take `resolution`

Wave W0-f. Risk medium. Release: rc.84.

## Outcome

The MCP tool `ops_blackbox` (and so Code mode `unravis.ops_blackbox`) and the Salt function `unravis.blackbox` accept `resolution` and pass it to the child as `--resolution`. The RC Agent can ask UK-01 for a 7-day summary at minute resolution.

## Write scope

- `internal/mcp/ops.go` (args `:260-288`, tool text and schema `:669-683`)
- `internal/mcp/ops_resolution_test.go` (new)
- `tools/salt/_modules/unravis.py` (the `blackbox` reader entry `:39-45`, `_value` kinds `:188-250`)
- `tools/salt/tests/test_unravis.py`

## Must not change

Child limits (90 s, one at a time, 12 a minute, `--max-bytes-out 98304`, Contract 9 text), the scrubbed environment, the 24 h / 168 h window rule, `internal/mcp/blackbox.go` (P-12 and 1012/P-04), `contract.go` and the goldens (P-17).

## Changes

1. MCP input `resolution`: string, enum `raw`, `auto`, `minute`, or 2 to 60 as text or integer (schema pattern checked by test). Appended to the argument list as `--resolution <value>` only when given and only with `summary` true; with rows or events anything but `raw` or `auto` is refused before the child starts.
2. Tool text: accepted values, default `auto`, whole-minute widening, a 7-day window allowed with `summary`, what a summary hides (REQ-021).
3. Salt: a new typed param `resolution` of an enum kind (`raw`, `auto`, `1` to `60`); anything else gives `bad_value`; passed as `--resolution`. No free text reaches the argument list.
4. Tests: `TestBL1009OpsMCPResolution` (args built, refusals, figures equal to the CLI's on a fixture recording), Python `test_blackbox_resolution_*` (valid values pass, `"; rm -rf"` and `61` and `0` give `bad_value`).

## Proof

`go test ./internal/mcp -run TestBL1009 -count=1` and `python -m pytest tools/salt/tests/test_unravis.py -k resolution -q`.

## Depends on

P-09.

## Eval

1. `go test ./internal/mcp -run 'TestBL1009OpsMCPResolution' -count=1` exits 0.
2. `go test ./internal/mcp -run 'TestEveryToolIsSelfDocumenting|TestReadFlagsMatchToolSchemas' -count=1` exits 0.
3. `python -m pytest tools/salt/tests/test_unravis.py -k resolution -q` exits 0.
4. `python -m pytest tools/salt/tests/test_unravis.py -q` exits 0 (whole file).
5. `grep -c 'resolution' internal/mcp/ops.go` is at least 3; `grep -c 'resolution' tools/salt/_modules/unravis.py` is at least 3.
6. `git diff --name-only origin/develop...HEAD` lists only the four files above.
7. `node tools/completeness/check.mjs --mode pr --base origin/develop --head HEAD` exits 0.

(`internal/capdata/*.json` and `docs/llms.txt` drift tests will fail until P-17 regenerates them. The builder runs the two named MCP tests only and does not regenerate; P-17 owns those files.)

## Parity

- CLI: `unravis ops blackbox --summary --resolution auto` (P-09).
- MCP: `ops_blackbox` with `resolution` (this packet).
- Code mode: `unravis.ops_blackbox` with `resolution` (this packet, same tool).
Parity eval: `TestBL1009OpsMCPResolution` compares the MCP figures with the CLI figures from P-09 on one fixture; the Python test shows the Salt function builds `--resolution`.
