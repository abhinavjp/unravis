# P-07 Salt module passes `rank` to `unravis ops blackbox`

Wave W0-g. Risk low. Release: rc.84. A deploy of the module to BG-SRV-UK-01 is a remote write: only with nachi's own typed message in chat, never from this packet.

## Outcome

`unravis.blackbox` (Salt execution module) accepts `rank=True`, builds `--rank` from the typed value and refuses any other value. Without `rank` the argument list is unchanged.

## Write scope

- `tools/salt/_modules/unravis.py` (the `blackbox` function and its argument table)
- `tools/salt/tests/test_unravis.py` (new cases)

## Must not change

The ACL, the allow list of commands, the timeout settings (120 to 300 s today, left in place), other functions of the module, `tools/remote/*` (the repo remote tool has no `rank` use; UNVERIFIED: `grep -n 'blackbox' tools/remote/RemoteSalt.Lib.ps1` before assuming).

## Changes

1. `rank` is a flag kind: only `True` or `False` accepted; anything else returns `bad_value` (as the other flag kinds do).
2. `rank=True` adds `--rank` to the child arguments; `rank=False` or absent adds nothing.
3. Tests: `rank=True` gives `--rank`; `rank=False` gives nothing; `rank="; rm"`, `rank="true"`, `rank=1` give `bad_value`; the argument list is a list of separate strings (no shell string).

## Proof

`python -m pytest tools/salt/tests/test_unravis.py -q` passes, new and old.

## Depends on

BL-1009 P-10 (same two files, earlier wave).

## Eval

1. `python -m pytest tools/salt/tests/test_unravis.py -k rank -q` exits 0.
2. `python -m pytest tools/salt/tests/test_unravis.py -q` exits 0.
3. `grep -c 'rank' tools/salt/_modules/unravis.py` is at least 3.
4. `grep -n 'shell=True\|os.system' tools/salt/_modules/unravis.py | wc -l` is 0.
5. `git diff --name-only origin/develop...HEAD` lists only the two files above.
6. `node tools/completeness/check.mjs --mode pr --base origin/develop --head HEAD` exits 0.

## Parity

- CLI: yes: `unravis ops blackbox --rank` (P-03) is what the module calls.
- MCP: yes: `ops_blackbox` (P-04) reaches the same child.
- Code mode: no: the Salt module is a remote-host door used by the RC Agent and the owner, not by Code mode.
Parity eval: P-06 `TestBL1012RankInputEverywhere` reads the module text.
