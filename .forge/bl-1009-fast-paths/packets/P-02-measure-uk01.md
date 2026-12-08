# P-02 Measure the reads on BG-SRV-UK-01 (read-only, run by the owner or the RC Agent)

Item folder: `.forge/bl-1009-fast-paths/` (spec.md, decisions.md, context.md). Wave W0 step 1. Risk low (reads only). Release: rc.84 (a measurement note only, no code; it feeds P-04). Builder prepares the note; the owner or the RC Agent runs the commands. UK-01 is BG-SRV-UK-01, the Live web server used for proof.

## Outcome

`docs/blackbox/FASTPATHS-TIMINGS-UK01.md` holds real UK-01 numbers: the recorder's size and file count, and the wall time, answer and cap result of 1-hour, 24-hour and 7-day `unravis.blackbox` reads. It tests the hypothesis that a 7-day summary there is cut short today (about 315 MB against the 256 MiB read cap). P-04 uses it for the limits.

## Write scope

- `docs/blackbox/FASTPATHS-TIMINGS-UK01.md` (new)

## Must not change

Anything on UK-01. No update, no `config set`, no service action, no `WriteRequest`. If a step would write to the host, stop and ask the owner for his own typed message first; this packet plans none.

## Changes

Two parts. Both are reads.

**Part A (sizes), owner PC with the remote settings in `~/.unravis-remote`:**
1. `& .\tools\remote\Invoke-RemoteSalt.ps1 -Action BlackboxStatus -Target BG-SRV-UK-01` and `-Action BlackboxShow` (both listed as read-only in the tool header, `tools/remote/Invoke-RemoteSalt.ps1:8`). Record the files, bytes, samples, interval, `keep.days`, `keep.maxGB`, recorder version. What these two actions print is UNVERIFIED; copy what they show.

**Part B (timings), from the Salt master, by nachi or the RC Agent (the call the RC Agent already makes, `docs/ops/SALT-AGENT-REQUIREMENT.md:67`):**
2. Three windows ending at the same whole minute T (UTC): 1 h, 24 h, 168 h:
   `salt -t 300 BG-SRV-UK-01 unravis.blackbox from_utc=<T-w> to_utc=<T> group=cpu group=memory group=disk group=network summary=True`
   (group list syntax of the module is UNVERIFIED; follow `tools/salt/_modules/unravis.py:39-45`; the module allows at most 4 groups). Run each three times. Record per run: wall seconds as seen on the master, `ok`, the error code if any (`timeout`, `output_too_large`, `reader_busy` are data), `data.truncated`, `data.caps`, `meta.coverage`.
3. `salt -t 300 BG-SRV-UK-01 unravis.coverage`: record `retention.earliest` and `retention.limitedBy`.
4. First look: if the RC Agent has an audit source for the same window, time its audit call for a 2-hour window once (exact command and seconds). Otherwise write "not measured: no source".
5. The module appends its own audit line on the host when it runs (`_DEFAULT_LOG`, `unravis.py`): this is its normal behaviour, say so in the note.

**If the module or the ACL is not in place on UK-01** (UNVERIFIED; `docs/ops/OPS-READER-LIVE-CHECK.md:34` says deploying the module, `allow_live` and the ACL need nachi's message): write "Part B blocked: needs nachi's message to deploy the module" and stop. Do not deploy it from this packet. P-04 then uses Part A plus P-01 and marks the UK-01 timing as pending; P-19 carries it.

## Proof

The note exists, quotes each command, and every row has a number, "blocked: <reason>" or "not measured: <reason>".

## Depends on

Nothing for the note. Part B needs the module on UK-01 (see above).

## Eval

1. `test -f docs/blackbox/FASTPATHS-TIMINGS-UK01.md` exits 0.
2. `grep -c '^| ' docs/blackbox/FASTPATHS-TIMINGS-UK01.md` is at least 10.
3. `grep -ci 'TBD\|TODO\|to be filled' docs/blackbox/FASTPATHS-TIMINGS-UK01.md` is 0.
4. `grep -c 'WriteRequest\|WriteApprove\|update\.' docs/blackbox/FASTPATHS-TIMINGS-UK01.md` is 0 (no write step is recorded).
5. `grep -c 'unravis.blackbox' docs/blackbox/FASTPATHS-TIMINGS-UK01.md` is at least 3 (or the file contains the word `blocked`).
6. `git diff --name-only $BASE..HEAD | grep -vxF -e docs/blackbox/FASTPATHS-TIMINGS-UK01.md | wc -l` prints 0 (`$BASE` is the commit the branch was cut from, written in the first commit message as `Base: <sha>`; SHARED-RULES R3).
7. `node tools/completeness/check.mjs --mode pr --base origin/develop --head HEAD` exits 0.
8. `LIVE:` BG-SRV-UK-01, `unravis.blackbox` 168 h summary: the note records `ok`, `truncated` and caps from the real call (a live check is not the only eval).

## Parity

- CLI: no: a measurement note only, no tool or screen changes.
- MCP: no: a measurement note only, no tool or screen changes.
- Code mode: no: a measurement note only, no tool or screen changes.
