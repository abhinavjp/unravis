# P-12 Live proof on a real host

**Item folder** `.forge/bl-1008-service-state-recorder/` (spec.md, decisions.md, context.md). Run every Eval in Git Bash from the repository root. `$BASE` is the commit the builder branched from; the builder writes `Base: <sha>` in the first commit message (SHARED-RULES R3).
**Wave** W2 (after the build; after P-01 to P-10 and P-13, and P-11 for the lane step). **Release** rc.84 for steps 1 to 6, rc.85 for step 7. **Risk** medium (touches a real server's service; owner's own go). **Spec** Goal "Done when" 1 to 7.

## Outcome

Each "Done when" line of the Goal is checked on a real Windows host with real data, and the figures are written into the footprint document. Nothing is ticked in `docs/BACKLOG.md` before this passes (CLAUDE.md: live data only; BL-1008 stays `backend + UI` and is ticked only with the lane, Path and Test). Per SHARED-RULES R8, only this packet ticks, only for what the live read proved, in a small separate PR for this item (on a conflict keep both sides).

## Write scope

- `docs/blackbox/SERVICE-STATE-FOOTPRINT.md` (the live figures section)
- `docs/blackbox/LIVE-CHECK-SERVICES.md` (new: what was read, by whom, results, with the UTC date inside the file)

## Must not change

- Any code. Any service on the host other than the one named below. No remote write is planned and none may be started without the owner's own typed message (SHARED-RULES R7: the owner types it himself); the stop and start of the test service is done by the owner or an administrator on the host, not by this item's tooling.
- Customer data: the live-check file holds names, states, times and counts only; no labels of saved connections, no paths, accounts or tokens.

## Changes

0. Needs a saved Blackbox named exactly `BG-SRV-UK-01`. Check with `unravis blackbox status -o json`. If none exists, use `--id <id>` of the pulled copy instead, or stop and ask the owner to save it. Write which one was used in the live-check file. (The resolver matches only a saved Blackbox whose name equals the host argument, ignoring case: `internal/mcp/blackbox_host.go:84-89`.)
1. Install the build on BG-SRV-UK-01 (owner's normal update path).
2. Read `unravis-blackbox config show --json`: the id `host.services` is on and the installed default services are in the watched list (no names beyond D-1). Add a made-up name only on a test host and see "added, not found on this host" in `config show`.
3. Read a window with the CLI: `unravis blackbox series --host BG-SRV-UK-01 --start <T-1h> --end <T> --group services -o json`, where `<T>` is the start of the last full UTC hour with traffic: a line `services.W3SVC.state` with the value 4 (running) exists; there is no line for a service not installed.
4. Measure: run `UNRAVIS_GROUP_CPU=1 go test ./internal/blackbox -run TestGroupCPUProfile -count=1 -v` on UK-01 only if the owner allows a Go toolchain there; otherwise read the recorder's own CPU in `unravis-blackbox status` before and after switching `host.services` off and on, over 10 minutes each, and record both. Write the result next to the target of about 1 ms (a reported number, not a limit).
5. With the owner's go (his own typed message, quoted with its time in the live-check file), he or an administrator stops and starts one low-risk watched service on a test host (never a customer-facing one without his word): read `unravis blackbox events` for that window: two changes with UTC times, `restarts` up by one, the exit code of the stop; read the same through MCP `blackbox_get_events` and `unravis ops blackbox --group services` (names visible).
6. Read `unravis blackbox coverage --host BG-SRV-UK-01`: type `services` with first and last record.
7. (W1, rc.85) Open the lane in the charts for the same window: the same two changes, restart tick, words, no jargon; a fresh reviewer's note.
8. Write each step as a table row `| step | PASS or FAIL or SKIPPED | what was read |` in the live-check file; a FAIL gets a backlog id.

## Proof

The live-check document, with the exact commands, the host name, the UTC times and the outputs (names, states, times and counts only; no path, account or token).

## Depends on

P-01 to P-10 and P-13 built and merged; P-11 for step 7. The owner's go for step 5 (a typed message).

## Eval

1. LIVE: host BG-SRV-UK-01; read `unravis blackbox series --host BG-SRV-UK-01 --start <T-1h> --end <T> --group services -o json`; the JSON has at least one line whose key starts `services.` and ends `.state`.
2. LIVE: same host; `unravis blackbox coverage --host BG-SRV-UK-01 -o json`; `dataTypes` contains an entry with `"type": "services"` and `recorded` true.
3. `grep -c "Measured on" docs/blackbox/SERVICE-STATE-FOOTPRINT.md` is at least 2 (the developer PC and the live host).
4. `grep -n -i -E "[A-Za-z]:\\\\|\.exe|NT AUTHORITY|NetworkService|LocalSystem|password|token|secret|mongodb://" docs/blackbox/LIVE-CHECK-SERVICES.md` prints nothing (the live-check text holds no path, account or secret).
5. `grep -c '| FAIL |' docs/blackbox/LIVE-CHECK-SERVICES.md` prints 0, or each FAIL row names a backlog id (`grep -c '| FAIL |.*BL-[0-9]'` equals the FAIL count); and `grep -c '| PASS |' docs/blackbox/LIVE-CHECK-SERVICES.md` is at least 5 (steps 1 to 4 and 6; step 5 is PASS or SKIPPED with the owner's quoted message).
6. `node tools/completeness/check.mjs --mode pr --base $BASE --head HEAD` exits 0.
7. Scope: `git diff --name-only $BASE..HEAD | grep -vxFf <(sed -n '/^## Write scope/,/^## Must not change/p' .forge/bl-1008-service-state-recorder/packets/P-12-live-proof.md | grep -o '`[^`]*`' | tr -d '`')` prints nothing.

A live check is never the only eval of a packet: the builder's evals for P-01 to P-10 and P-13 pass first.

## Parity

- CLI: `unravis blackbox series --group services`, `unravis blackbox events`, `unravis blackbox coverage`, `unravis ops blackbox --group services` (each read live).
- MCP: `blackbox_get_series`, `blackbox_get_events`, `blackbox_get_coverage`, `ops_blackbox` (the events read of step 5 repeated through MCP).
- Code mode: `unravis.blackbox_get_events` (the same read through Code mode on the PC that has the dashboard).
