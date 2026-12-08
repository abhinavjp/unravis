# P-12 Live proof on a real host

**Wave** W2 (after the build; after P-01 to P-10, and P-11 for the lane step). **Release** rc.84 for steps 1 to 6, rc.85 for step 7. **Risk** medium (touches a real server's service; owner's own go). **Spec** Goal "Done when" 1 to 7.

## Outcome

Each "Done when" line of the Goal is checked on a real Windows host with real data, and the figures are written into the footprint document. Nothing is ticked in `docs/BACKLOG.md` before this passes (CLAUDE.md: live data only; BL-1008 stays `backend + UI` and is ticked only with the lane, Path and Test).

## Write scope

- `docs/blackbox/SERVICE-STATE-FOOTPRINT.md` (the live figures section)
- `docs/blackbox/LIVE-CHECK-2026-12-<day>-services.md` (new: what was read, by whom, results)

## Must not change

- Any code. Any service on the host other than the one named below. No remote write is planned and none may be started without the owner's own typed message; the stop and start of the test service is done by the owner or an administrator on the host, not by this item's tooling.

## Changes

1. Install the build on BG-SRV-UK-01 (owner's normal update path).
2. Read `unravis-blackbox config show --json`: the id `host.services` is on and the installed default services are in the watched list (no names beyond D-1).
3. Read a window with the CLI: `unravis blackbox series --host BG-SRV-UK-01 --start T --end T --group services -o json`: a line `services.W3SVC.state` with the value 4 (running) exists; there is no line for a service not installed.
4. Measure: run `UNRAVIS_GROUP_CPU=1 go test ./internal/blackbox -run TestGroupCPUProfile -count=1 -v` on UK-01 only if the owner allows a Go toolchain there; otherwise read the recorder's own CPU in `unravis-blackbox status` before and after switching `host.services` off and on, over 10 minutes each, and record both. Write the result next to the target of about 1 ms (a reported number, not a limit).
5. With the owner's go, he or an administrator stops and starts one low-risk watched service on a test host (never a customer-facing one without his word): read `unravis blackbox events` for that window: two changes with UTC times, `restarts` up by one, the exit code of the stop; read the same through MCP `blackbox_get_events` and `unravis ops blackbox --group services` (names visible).
6. Read `unravis blackbox coverage --host BG-SRV-UK-01`: type `services` with first and last record.
7. (W1, rc.85) Open the lane in the charts for the same window: the same two changes, restart tick, words, no jargon; a fresh reviewer's note.

## Proof

The live-check document, with the exact commands, the host name, the UTC times and the outputs (names, states, times and counts only; no path, account or token).

## Depends on

P-01 to P-10 built and merged; P-11 for step 7. The owner's go for step 5 (a typed message).

## Eval

1. LIVE: host BG-SRV-UK-01; read `unravis blackbox series --host BG-SRV-UK-01 --start <T-1h> --end <T> --group services -o json`; the JSON has at least one line whose key starts `services.` and ends `.state`.
2. LIVE: same host; `unravis blackbox coverage --host BG-SRV-UK-01 -o json`; `dataTypes` contains an entry with `"type": "services"` and `recorded` true.
3. `grep -c "Measured on" docs/blackbox/SERVICE-STATE-FOOTPRINT.md` is at least 2 (the developer PC and the live host).
4. `grep -n -i -E "[A-Za-z]:\\\\|\.exe|NT AUTHORITY|NetworkService|LocalSystem" docs/blackbox/LIVE-CHECK-2026-12-*-services.md` prints nothing (the live-check text holds no path or account).
5. `node tools/completeness/check.mjs --mode pr --base origin/develop --head HEAD` exits 0.

A live check is never the only eval of a packet: the builder's evals for P-01 to P-10 pass first.

## Parity

- CLI: `unravis blackbox series --group services`, `unravis blackbox events`, `unravis blackbox coverage`, `unravis ops blackbox --group services` (each read live).
- MCP: `blackbox_get_series`, `blackbox_get_events`, `blackbox_get_coverage`, `ops_blackbox` (the events read of step 5 repeated through MCP).
- Code mode: `unravis.blackbox_get_events` (the same read through Code mode on the PC that has the dashboard).
