# P-01 Measure the reads on this PC (read-only)

Item folder: `.forge/bl-1009-fast-paths/` (spec.md, decisions.md, context.md). Wave W0 step 1. Risk low. Release: rc.84 (a measurement note only, no code; it feeds P-04). Builder: any; one sitting.

## Outcome

`docs/blackbox/FASTPATHS-TIMINGS-LOCAL.md` holds real numbers from this PC's recorder: sizes, number of numeric figures per sample, and the time, bytes and result of 1-hour, 24-hour and 7-day reads. P-04 uses them to set the roll-up size limits. Nothing is built.

## Write scope

- `docs/blackbox/FASTPATHS-TIMINGS-LOCAL.md` (new)

## Must not change

Any code, any setting of the recorder (`config set`, restart, stop), the recordings folder (read only), `docs/BACKLOG.md`.

## Changes

Run these on this PC, read-only. The `--host <name>` form needs a saved Blackbox named exactly like that host: check with `unravis blackbox status -o json`; if none, use `--id <id>` from that list. Folder name `D:\UnravisBlackbox` comes from `docs/ops/OPS-READER-FOOTPRINT.md` (UNVERIFIED on this machine: confirm with `unravis blackbox status` first). Use whole-minute times in UTC.

1. Sizes: `Get-ChildItem D:\UnravisBlackbox -Filter 'bb-*.ndjson' | Measure-Object Length -Sum -Average -Maximum` (file pattern from `OPS-READER-FOOTPRINT.md`; UNVERIFIED, adjust and say so). Record file count, total bytes, mean and largest hour, the bytes of the newest full hour.
2. Figures per sample: `unravis blackbox series --host <name> --start <T-1h> --end <T> --group host --group http --group iis --group diskCpu --group sqlHost --group events --group tcp --group aspnet --group memPressure -o json` is limited to 4 groups and 40 lines; so instead count numeric leaves in one real sample line: `Get-Content <newest file> -Tail 1 | node -e "let s=JSON.parse(require('fs').readFileSync(0,'utf8')); let n=0; (function w(v){ if(typeof v==='number') n++; else if(v&&typeof v==='object') for(const k in v) w(v[k]); })(s); console.log(n)"`. Record the count for 5 different samples and the bytes of each line. Compute bytes per numeric figure.
3. Summaries, three runs each, wall time with `Measure-Command`, window ending now rounded down to the minute: for 1 h, 24 h and 7 d (168 h):
   `unravis ops blackbox --from <T-w> --to <T> --group cpu --group memory --group disk --group network --summary --json`
   Record per run: wall seconds, exit code, `meta.coverage`, `meta.truncated`, caps hit (`data.caps`), `data.truncated`, printed bytes, and bytes read if `meta` shows it (field name UNVERIFIED: copy what the answer shows).
4. Series: `unravis blackbox series --host <name> --start <T-1h> --end <T> --group host --points 120 -o json` and the same for 24 h. Record wall seconds, answer bytes, `read.files`, `read.samples` (names from `bbReadSummary`, `internal/server/blackbox.go:1821`), `truncated`.
5. Audit half of the first look, only if an audit source is connected on this PC: run the compare or timeline read that an agent would use for a 2-hour window (`unravis audit compare ...`, exact flags from `unravis audit compare --help`) once, record wall seconds and the exact command. If no source is connected write "not measured: no source" (not a guess).
6. Fill the tables. Add one line "UK-01 estimate": 45 MB a day times 7 days equals 315 MB, against 256 MiB (268 MB) of `ops` read cap, labelled "derived from RETENTION-LIVE.md, not measured".

## Proof

The note exists, every table row has a number or "not measured: <reason>", and each command line is quoted exactly as run.

## Depends on

Nothing (no merge lane; it touches only a new note). Needs a running recorder on this PC with at least 7 days of recording (RETENTION-LIVE.md says 7 days are kept).

## Eval

1. `test -f docs/blackbox/FASTPATHS-TIMINGS-LOCAL.md` exits 0.
2. `grep -c '^| ' docs/blackbox/FASTPATHS-TIMINGS-LOCAL.md` is at least 14.
3. `grep -ci 'TBD\|TODO\|to be filled' docs/blackbox/FASTPATHS-TIMINGS-LOCAL.md` is 0.
4. `grep -c 'Measure-Command' docs/blackbox/FASTPATHS-TIMINGS-LOCAL.md` is at least 3 (the three window sizes).
5. `grep -c 'exit' docs/blackbox/FASTPATHS-TIMINGS-LOCAL.md` is at least 3.
6. `git diff --name-only $BASE..HEAD | grep -vxF -e docs/blackbox/FASTPATHS-TIMINGS-LOCAL.md | wc -l` prints 0 (`$BASE` is the commit the branch was cut from, written in the first commit message as `Base: <sha>`; SHARED-RULES R3).
7. `node tools/completeness/check.mjs --mode pr --base origin/develop --head HEAD` exits 0.

## Parity

- CLI: no: a measurement note only, no tool or screen changes.
- MCP: no: a measurement note only, no tool or screen changes.
- Code mode: no: a measurement note only, no tool or screen changes.
Parity eval: not applicable, no `web/src` change; the PR body carries these three `no:` lines (`.github/PULL_REQUEST_TEMPLATE.md`).
