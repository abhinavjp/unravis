# P-05 Read-only look at what UK-01 records for IIS logs

Item folder: `.forge/bl-1002-iis-log-chart/` (context.md, decisions.md, spec.md, plan.md).

Wave W0 step 1 (docs only). Release rc.84 (a record, not code). Risk low. Needs the owner only if the read shows the group is missing (decision D-3).

## Outcome
A short record of what BG-SRV-UK-01 (UK-01, the Live web server used for proof) actually has: whether its recorder carries the `iisLog` group, which sites and log formats exist, the real numbers of one site for one hour (ids only, no names, no URLs), and a comparison of that hour with the site's own log file. Plus a scrubbed snapshot file the prototype P-06 reads.

## Write scope
- `docs/blackbox/LIVE-CHECK-IISLOG-2026-12.md` (new)
- `docs/prototypes/research/bl1002-iislog-uk01-snapshot.json` (new; series answer for `iisLog`, site names replaced by ids)

## Must not change
- Every product file. No remote write, no recorder update, no setting change: if the group is missing on UK-01, stop and write "owner action needed" in the record and the plan's blocker list.

## Changes
0. Before the read: `unravis blackbox status -o json` must list a saved Blackbox whose name is exactly `BG-SRV-UK-01` (matched ignoring case, `internal/mcp/blackbox_host.go:87`). If none, use `--id <id>` of the pulled copy instead of `--host`, or stop and ask the owner to save it; write which in the record.
1. Read the saved Blackbox for BG-SRV-UK-01: `unravis blackbox series --host BG-SRV-UK-01 --start <T> --end <T+1h> --group iisLog -o json`, where T is the start of the last full UTC hour (now rounded down to the hour, minus one hour); if no `iisLog` line has a point in that hour, widen to the last 24 hours and write the window used. Record: recorder build (`unravis blackbox status --host BG-SRV-UK-01`), whether `iisLog` lines exist, `groups[]` cover counts (read, missing).
2. If lines exist: read the site's IIS log for the same minutes with the read-only remote tool (`tools/remote/Invoke-RemoteSalt.ps1`, `Get-Content -Tail` or `-TotalCount` inside the allowed log path `REMOTE_LOG_PATHS`, see `docs/ops/REMOTE-SALT.md`), count lines and status codes locally, never copy the file into the repo, and compare with the series (REQ-024). If the remote grammar refuses the read, ask the owner to run one count on the server and paste the numbers; write "record: UNVERIFIED, owner did not run" if he does not.
3. Scrub: replace site names by ids, drop anything not a number or an id, then save the snapshot as `{"host": "BG-SRV-UK-01", "from": <UTC>, "to": <UTC>, "lines": [{"key", "label", "unit", "points"}]}` (the same shape as the BL-1003 snapshot).
4. For the queue chart (BL-1003) read `--group http` in the same call and save the pools' numbers in the same record (names of pools replaced by `pool-1`, `pool-2` if they name a customer). BL-1003 P-01 writes its own file from this read.

## Proof
This packet is the live read. What it cannot prove is stated in the record.

## Depends on
Nothing. Blocked if UK-01's recorder lacks the group or its logs are not daily W3C (record it; owner decides D-3). No lane file.

## Eval
1. `test -f docs/blackbox/LIVE-CHECK-IISLOG-2026-12.md` exits 0 and `grep -c "REQ-024" docs/blackbox/LIVE-CHECK-IISLOG-2026-12.md` is at least 1.
2. `node -e "const j=require('./docs/prototypes/research/bl1002-iislog-uk01-snapshot.json');process.exit(j.host&&j.from&&j.to&&Array.isArray(j.lines)&&j.lines.some(l=>l.key.startsWith('iisLog.W3SVC'))?0:1)"` exits 0.
3. `grep -c -i "password\|token\|secret" docs/prototypes/research/bl1002-iislog-uk01-snapshot.json` prints 0, and the same grep on `docs/blackbox/LIVE-CHECK-IISLOG-2026-12.md` prints 0.
4. `grep -c -E "[A-Za-z0-9.-]+\.(com|net|org|ae)" docs/prototypes/research/bl1002-iislog-uk01-snapshot.json` prints 0 (no host or site names).
5. LIVE: host BG-SRV-UK-01, the read in Changes 1 returns at least one `iisLog.W3SVC<id>.requests` line with at least one point; the record states the number and the log-file count for the same minutes.
6. `git diff --name-only $BASE..HEAD` lists only paths from `## Write scope` (`$BASE` is the commit the builder branched from, written as `Base: <sha>` in the first commit message; SHARED-RULES R3).

## Parity
- CLI: `unravis blackbox series --group iisLog` (this packet is a read through it)
- MCP: `blackbox_get_series` (group `iisLog`)
- Code mode: `unravis.blackbox_get_series`
Eval: item 5 uses the CLI door; P-03 proves the other two return the same keys.
