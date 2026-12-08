# P-01 Read-only look at the HTTP.sys queue counters on UK-01

Wave W0a (docs only). Release rc.84 (a record, not code). Risk low. Needs the owner only to run one line if the remote read tool refuses `typeperf`.

## Outcome
A record of what BG-SRV-UK-01 really has: the instance names of `HTTP Service Request Queues`, whether `#n` or `---` names appear, the units and behaviour of the four counters (size, oldest age, rejected, arrival), what the age counter does on an empty queue, and what the recorder's series shows for the same minutes. A scrubbed snapshot for the prototype.

## Write scope
- `docs/blackbox/LIVE-CHECK-IISQUEUE-2026-12.md` (new)
- `docs/prototypes/research/bl1003-iisqueue-uk01-snapshot.json` (new)

## Must not change
- Every product file. No remote write, no setting change, no recorder update.

## Changes
1. Recorder side: `unravis blackbox series --host BG-SRV-UK-01 --start <T> --end <T+1h> --group http -o json`. Save lines, `groups[]` cover counts and the pool names.
2. Counter side (read-only): the one-line probes `typeperf -qx "HTTP Service Request Queues"` (names) and, with traffic, two `typeperf "\HTTP Service Request Queues(*)\ArrivalRate" "\HTTP Service Request Queues(*)\RejectedRequests" "\HTTP Service Request Queues(*)\MaxQueueItemAge" "\HTTP Service Request Queues(*)\CurrentQueueSize" -sc 3 -si 15` runs. The remote read grammar bans quotes (`docs/ops/REMOTE-SALT.md:122-126`), so this is run by the owner in his own session on the server, or skipped and replaced by a comparison with Perfmon on the server by the owner. The agent never runs a write.
3. Decide from the output and record: unit of `MaxQueueItemAge` (seconds or ms) and its value on an empty queue (the line is absent, negative or zero); whether `ArrivalRate` and `RejectedRequests` read as per-second values or running totals (two readings 15 s apart with traffic); instance names versus app pool names (`Get-IISAppPool` names compared by the owner).
4. Scrub: pool names replaced by `pool-1` ... when they name a customer; numbers kept.

## Proof
This packet is the live read; what it cannot show is written in the record.

## Depends on
Nothing. Blocked if UK-01 has no IIS or no recorder build with the `http` group.

## Eval
1. `test -f docs/blackbox/LIVE-CHECK-IISQUEUE-2026-12.md` exits 0 and `grep -c -E "MaxQueueItemAge|ArrivalRate|RejectedRequests" docs/blackbox/LIVE-CHECK-IISQUEUE-2026-12.md` is at least 3.
2. `grep -c -i -E "seconds|milliseconds" docs/blackbox/LIVE-CHECK-IISQUEUE-2026-12.md` is at least 1 (the unit is stated).
3. `node -e "const j=require('./docs/prototypes/research/bl1003-iisqueue-uk01-snapshot.json');process.exit(Array.isArray(j.lines)&&j.lines.some(l=>l.key.startsWith('http.'))?0:1)"` exits 0.
4. `grep -c -i "password\|token\|secret" docs/prototypes/research/bl1003-iisqueue-uk01-snapshot.json` prints 0.
5. LIVE: host BG-SRV-UK-01, the `--group http` read in Changes 1 returns at least one `http.<pool>.currentQueueSize` line; the record lists its pool names.

## Parity
- CLI: `unravis blackbox series --group http` (the read)
- MCP: `blackbox_get_series` (group `http`)
- Code mode: `unravis.blackbox_get_series`
Eval: item 5 uses the CLI door; P-04 proves the other two return the same keys.
