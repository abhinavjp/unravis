# P-01 Read-only look at the HTTP.sys queue counters on UK-01

Item folder: `.forge/bl-1003-iis-queue-chart/` (context.md, decisions.md, spec.md, plan.md).

Wave W0 step 1 (docs only). Release rc.84 (a record, not code). Risk low. Needs the owner only to run one line if the remote read tool refuses `typeperf`.

## Outcome
A record of what BG-SRV-UK-01 (UK-01, the Live web server used for proof) really has: the instance names of `HTTP Service Request Queues`, whether `#n` or `---` names appear, the units and behaviour of the four counters (size, oldest age, rejected, arrival), what the age counter does on an empty queue, and what the recorder's series shows for the same minutes. A scrubbed snapshot for the prototype.

## Write scope
- `docs/blackbox/LIVE-CHECK-IISQUEUE-2026-12.md` (new)
- `docs/prototypes/research/bl1003-iisqueue-uk01-snapshot.json` (new)

## Must not change
- Every product file. No remote write, no setting change, no recorder update.

## Changes
0. Before the read: `unravis blackbox status -o json` must list a saved Blackbox whose name is exactly `BG-SRV-UK-01` (matched ignoring case, `internal/mcp/blackbox_host.go:87`). If none, use `--id <id>` of the pulled copy instead of `--host`, or stop and ask the owner to save it; write which in the record.
1. Recorder side: `unravis blackbox series --host BG-SRV-UK-01 --start <T> --end <T+1h> --group http -o json`, where T is the start of the last full UTC hour (now rounded down to the hour, minus one hour); if no `http` line has a point in that hour, widen to the last 24 hours (the tool's maximum) and write the window used. Save lines, `groups[]` cover counts and the pool names. The snapshot file holds `{"host": "BG-SRV-UK-01", "from": <UTC>, "to": <UTC>, "lines": [{"key", "label", "unit", "points"}]}` (the `lines` array of the answer, same shape as the BL-1002 snapshot).
2. Counter side (read-only): the one-line probes `typeperf -qx "HTTP Service Request Queues"` (names) and, with traffic, two `typeperf "\HTTP Service Request Queues(*)\ArrivalRate" "\HTTP Service Request Queues(*)\RejectedRequests" "\HTTP Service Request Queues(*)\MaxQueueItemAge" "\HTTP Service Request Queues(*)\CurrentQueueSize" -sc 3 -si 15` runs. The remote read grammar bans quotes (`docs/ops/REMOTE-SALT.md:122-126`), so this is run by the owner in his own session on the server, or skipped and replaced by a comparison with Perfmon on the server by the owner. The agent never runs a write. If the owner does not run it, write `record: UNVERIFIED, owner did not run` for each unit line below.
3. Decide from the output and record: unit of `MaxQueueItemAge` (seconds or ms) and its value on an empty queue (the line is absent, negative or zero); whether `ArrivalRate` and `RejectedRequests` read as per-second values or running totals (two readings 15 s apart with traffic); instance names versus app pool names (`Get-IISAppPool` names compared by the owner). Write exactly three lines, each alone on its line, with the value `unknown` when it is not proven:
   `Unit decided: maxQueueItemAge = <sec|ms|unknown>`
   `Unit decided: arrivalRate = <perSec|total|unknown>`
   `Unit decided: rejectedRequests = <perSec|count|unknown>`
4. Scrub: pool names replaced by `pool-1` ... when they name a customer; numbers kept.

## Proof
This packet is the live read; what it cannot show is written in the record.

## Depends on
Nothing. Blocked if UK-01 has no IIS or no recorder build with the `http` group. No lane file. BL-1002 P-05 reads the same host in the same session and may share the saved-Blackbox check.

## Eval
1. `test -f docs/blackbox/LIVE-CHECK-IISQUEUE-2026-12.md` exits 0 and `grep -c -E "MaxQueueItemAge|ArrivalRate|RejectedRequests" docs/blackbox/LIVE-CHECK-IISQUEUE-2026-12.md` is at least 3.
2. `grep -c -E '^Unit decided: (maxQueueItemAge = (sec|ms|unknown)|arrivalRate = (perSec|total|unknown)|rejectedRequests = (perSec|count|unknown))$' docs/blackbox/LIVE-CHECK-IISQUEUE-2026-12.md` prints 3 (one line per counter, from the fixed word lists).
3. `node -e "const j=require('./docs/prototypes/research/bl1003-iisqueue-uk01-snapshot.json');process.exit(j.host&&j.from&&j.to&&Array.isArray(j.lines)&&j.lines.some(l=>l.key.startsWith('http.')&&l.key.endsWith('.currentQueueSize'))?0:1)"` exits 0.
4. `grep -c -i "password\|token\|secret" docs/prototypes/research/bl1003-iisqueue-uk01-snapshot.json` prints 0, and the same grep on `docs/blackbox/LIVE-CHECK-IISQUEUE-2026-12.md` prints 0.
5. `grep -c -E "[A-Za-z0-9.-]+\.(com|net|org|ae)" docs/prototypes/research/bl1003-iisqueue-uk01-snapshot.json` prints 0 (no host or site names).
6. LIVE: host BG-SRV-UK-01, the `--group http` read in Changes 1 returns at least one `http.<pool>.currentQueueSize` line; the record lists its pool names (scrubbed).
7. `git diff --name-only $BASE..HEAD` lists only paths from `## Write scope` (`$BASE` is the commit the builder branched from, written as `Base: <sha>` in the first commit message; SHARED-RULES R3).

## Parity
- CLI: `unravis blackbox series --group http` (the read)
- MCP: `blackbox_get_series` (group `http`)
- Code mode: `unravis.blackbox_get_series`
Eval: item 6 uses the CLI door; P-04 proves the other two return the same keys.
