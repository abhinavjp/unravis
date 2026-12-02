# Research: start and stop accepting on the Machines page

Question: the Machines page says "Not accepting" and gives no way to change it. How do similar tools let a person pause and resume a machine, and what must the screen say about why?

## What similar tools do

(From general knowledge of these tools, not re-checked online today.)

| Tool | Control | Reason shown | Takeaway |
|---|---|---|---|
| Jenkins node | "Mark this node temporarily offline" with a free-text reason; "Bring this node back online" | Yes, the offline reason is printed on the node | One toggle, reason always visible |
| GitHub Actions self-hosted runner | Runner shows Idle, Active or Offline; pausing is done by stopping the service | No reason | Hand pause is hidden; a gap to avoid |
| GitLab runner | "Pause" toggle on the runner row; paused runners take no new jobs, running jobs finish | Paused badge only | Toggle plus a plain note that running jobs finish |
| TeamCity agent | "Disable agent" with a comment, "Enable agent" | Comment shown | Comment explains who and why |
| Buildkite agent | Pause and resume on the agent | Badge | Same pattern |

Common pattern: one verb pair (pause and resume), running jobs always finish, the reason sits next to the state.

## What is specific to Homestretch (from the live app, 2026-11-28)

- `local` was "Not accepting" because release 0.1.0-rc.70 was running on the same PC. That pause is by design and lifts by itself.
- There are two kinds of pause: a pause file (by hand, lifted with Resume) and a release pause (lifted by the release ending). Today the screen says "Paused. Resume it to start new jobs" for both, and the Queue-page Resume does nothing for a release pause. That sentence is wrong for the second kind.
- The pause file is queue-wide for the PC, not per machine. The copy must say "this PC".

## Design decisions

1. Show the reason in one sentence next to the state: release (with version) or pause file.
2. Hand pause: "Stop accepting" (confirm, says running jobs finish) and "Start accepting".
3. Release pause: no "Resume" button and no override (nachi, 2026-11-28 21:07 UTC: both slots busy is normal, do not accept on top). Say "Both slots busy, new jobs wait" in a neutral chip. Superseded: "Accept jobs now".
4. Same controls on the CLI: `unravis-ci queue pause|resume`, `machines slots <name> N`, `machines start <name>`.
5. Show the new state in a chip and in the result line the page already uses after every action.

## Slots, wake and the recommended number (added 2026-11-29)

- `serve --slots N` (default 2) is fixed at start; the claim loop uses `slots - running jobs`. A runtime override file `agents/<name>.slots` (like `.drain`) lets the UI raise it at once; lowering only stops new starts and never kills a job.
- An offline agent cannot be woken by the app today. Design: spawn a detached `unravis-ci serve` from the sibling exe with the flags it last ran with, recorded in `agents/<name>.start`. Only for this PC; for others, say what to run there.
- Recommendation (real numbers only): slots = clamp(floor(logical cores / most jobs one check runs at once), 1, cores). nachi's PC: i9-14900K, 32 logical cores, 63.7 GB RAM, 337.7 GB free on D:. Widest overlap measured from captured runs: ci.yml 10 jobs at once (fast-gate 3), so 32 / 10 = 3. Assumption stated on screen: about one core per job. Memory per run is not measured, so RAM is a fact, not an input. Remote machines need cores and RAM in the heartbeat; until then "not reported yet", no number.
