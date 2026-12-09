# P-07 Salt module passes `rank` to `unravis ops blackbox`

Item folder: `.forge/bl-1012-ranked-answers/` (spec.md, decisions.md, context.md). Wave W0 step 11. Risk low. Release: rc.84. Lane D: after P-05, before BL-1009 P-14 (SHARED-RULES R1); rebase on develop first. A deploy of the module to BG-SRV-UK-01 (the Live web server used for proof) is a remote write: only with nachi's own typed message in chat, never from this packet.

## Outcome

`unravis.blackbox` (Salt execution module) accepts `rank=True`, builds `--rank` from the typed value and refuses any other value. Without `rank` the argument list is unchanged.

## Write scope

- `tools/salt/_modules/unravis.py` (the `blackbox` function and its argument table)
- `tools/salt/tests/test_unravis.py` (new cases)
- `docs/mcp/contract-fragments/BL-1012-P-07.md` (new; SHARED-RULES R1 lists this packet among the fragment writers that BL-1009 P-17 folds)

## Must not change

The ACL, the allow list of commands, the timeout settings (120 to 300 s today, left in place), other functions of the module, `tools/remote/*` (the repo remote tool has no `rank` use; UNVERIFIED: `grep -n 'blackbox' tools/remote/RemoteSalt.Lib.ps1` before assuming).

## Changes

1. `rank` is a flag kind: only `True` or `False` accepted; anything else returns `bad_value` (as the other flag kinds do).
2. `rank=True` adds `--rank` to the child arguments; `rank=False` or absent adds nothing.
3. Fragment `docs/mcp/contract-fragments/BL-1012-P-07.md` (plain text, SHARED-RULES R2): "The Salt module `unravis.blackbox` accepts an optional `rank` argument (True or False) that adds `--rank` to `unravis ops blackbox`. Additive; the Salt module is not an MCP tool and no manifest entry changes." It does not edit `contract.go` or `CHANGELOG.md`.
4. Tests: `test_blackbox_rank_true` (`rank=True` gives `--rank`), `test_blackbox_rank_false` (`rank=False` and absent give nothing), `test_blackbox_rank_hostile` (`rank="; rm"`, `rank="true"`, `rank=1` give `bad_value`), `test_blackbox_rank_list_args` (the argument list is a list of separate strings, no shell string).

## Proof

`python -m pytest tools/salt/tests/test_unravis.py -q` passes, new and old.

## Depends on

P-03, P-05 (this item), BL-1009 P-10 (same two files, earlier). Lane D place: after P-05, before BL-1009 P-14. Successor: BL-1009 P-17 folds this packet's fragment `docs/mcp/contract-fragments/BL-1012-P-07.md` into the one contract section and deletes it; P-17 is the last packet of lane D and does not merge before this packet (SHARED-RULES R1, R2). The Salt module is not an MCP tool, so the fragment is one plain sentence and no generated file changes.

## Eval

1. `python -m pytest tools/salt/tests/test_unravis.py --collect-only -q -k rank 2>&1 | grep -c 'test_blackbox_rank_'` prints 4 (created here), and `python -m pytest tools/salt/tests/test_unravis.py -k rank -q` exits 0.
2. `python -m pytest tools/salt/tests/test_unravis.py -q` exits 0 (whole file).
3. `grep -c 'rank' tools/salt/_modules/unravis.py` is at least 3.
4. `grep -n 'shell=True\|os.system' tools/salt/_modules/unravis.py | wc -l` prints 0.
5. `git diff --name-only $BASE..HEAD | grep -vxF -e tools/salt/_modules/unravis.py -e tools/salt/tests/test_unravis.py -e docs/mcp/contract-fragments/BL-1012-P-07.md | wc -l` prints 0 (`$BASE` is the commit the branch was cut from, written in the first commit message as `Base: <sha>`; SHARED-RULES R3).
6. `node tools/completeness/check.mjs --mode pr --base origin/develop --head HEAD` exits 0.
7. `test -s docs/mcp/contract-fragments/BL-1012-P-07.md && grep -c 'rank' docs/mcp/contract-fragments/BL-1012-P-07.md` prints at least 1, and `git diff --name-only $BASE..HEAD -- internal/mcp/contract.go docs/mcp/CHANGELOG.md | wc -l` prints 0.

## Parity

- CLI: `unravis ops blackbox --rank` (P-03) is what the module calls.
- MCP: `ops_blackbox` with `rank` (P-04) reaches the same child.
- Code mode: no: the Salt module is a remote-host door used by the RC Agent and the owner, not by Code mode.
Parity eval: P-06 `TestBL1012RankInputEverywhere` reads the module text.
