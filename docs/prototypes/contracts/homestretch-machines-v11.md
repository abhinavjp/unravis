# Contract: Homestretch Machines v11 (real build)

Prototype file: `docs/prototypes/homestretch-machines-v9/homestretch-machines-v11-prototype.html`

Source of truth for the look and wording: `docs/prototypes/homestretch-machines-v9/homestretch-machines-v11-prototype.html` and its `src/`. This file fixes what the real engine, API, CLI and UI must do. Approved by nachi 2026-11-29. No new prototype.

## Rule that came out of review

What a button says must be what it does. Take out of service lets running jobs finish and then stops the machine. It never kills a running job. A Go test must prove this.

## Per-machine files (state folder, `agents/`)

| File | Written by | Meaning |
|---|---|---|
| `<name>.pause` | `machines.pause` | JSON `{"holdRunning":bool,"at":RFC3339,"by":"homestretch"\|"cli"}`. Present = you paused this machine. |
| `<name>.slots` | `machines.slots` | One integer, 1 to 64 (text). Overrides `--slots`. Absent = flag value. |
| `<name>.start` | `unravis-ci serve` at start | JSON `{"host":hostname,"exe":path,"args":[...],"dir":cwd,"at":RFC3339}`: how this agent was started, used to start it again. |
| `<name>.held.<itemid>` | the run child | Marker: that job is waiting between steps because of the pause (`holdRunning`). Removed when it carries on or ends. |
| `<name>.drain` | existing | Unchanged. A drain lets running jobs finish; the agent exits when idle. |

Writes are atomic (use `writeAtomic`). Reads tolerate a missing or broken file (treat as absent).

## Engine behaviour

1. **Pause (stop new jobs).** While `<name>.pause` exists the agent claims nothing. Running jobs carry on. Heartbeat `state` is `paused`, `pausedBy` is `file`.
2. **Hold running (`holdRunning:true`).** each running job waits before starting any step (the first included) (poll once a second, honour cancel, so a stop from the Queue still works). It writes its `held` marker while waiting. When the pause file goes away, or `holdRunning` is false, it carries on. The job timeout does not count the held time as a failure of the step: do not start a step while held. A job already past its last step simply ends.
   - Plumbing: `serve` passes `--hold-file <agents/name.pause>` to the child (`run-item`), `ItemRunner` passes it to `PROptions`/`RefOptions`/`RunOptions`, and the step loop in `localci/run.go` (the `for i, st := range job.Steps` loop) calls a `waitWhileHeld(ctx)` before every step, the first included (a job that starts while held must not run a step). In-process runner gets the same option.
   - A release in progress is not held. It carries on. A release pause (`pauseReason` "a release is running on this PC") stays as is; `pausedBy` is `release` for it. If both apply, `pausedBy` is `file` (the user's pause wins).
3. **Resume.** Removes `<name>.pause` (and the drain mark if present and the agent is still running, existing behaviour). Held jobs carry on within a second. Outcomes: `resumed`, `not-paused`, `not-running`, `cannot-resume` (agent exited after a drain: use start), `unknown`. Existing outcomes keep their meaning.
4. **Take out of service.** The existing drain. Do not change it, but add a test that a drain with two running fake jobs lets both finish with their real outcome (not cancelled) and the agent then exits.
5. **Slots.** The agent re-reads `<name>.slots` every tick. Valid integer in 1 to 64: that is the number of slots. Raising applies at once and the next claim may use it. Lowering never cancels a running job: `free = slots - running`, claim only when `free > 0`. Heartbeat `slots` is the effective number. A broken file is ignored.
6. **Start (wake an offline machine).** `machines.start` reads `<name>.start`, refuses unless the heartbeat is stale (gone) and `host` equals this host's name, then starts `exe args...` detached in `dir` through an injectable `Spawner` (`env.spawn`; tests use a fake and never start a process). Outcomes: `started`, `already-running` (fresh heartbeat), `no-start-info`, `other-pc`, `failed`. After starting, the page shows "Starting..." for 90 s (UI only).
7. **Specs.** The heartbeat gains `specs`: `{"logicalCores":int,"ramGb":number,"freeDiskGb":number}`, filled by the agent on its own host (Go: `runtime.NumCPU()`, total RAM via the existing helper if any, else a small Windows/Linux reader; disk free of the state drive). Missing = the key is absent, the UI says "not reported yet". No new collector or agent: this is the same heartbeat the agent already writes. Keep the CPU/RAM cost nil: read RAM once at start, disk at most once a minute.
8. **Heartbeat additions.** `pausedBy` (`""`, `file`, `release`), `buildHold` (`none`, `pausing`, `held`), `heldJobs` (ids). `buildHold`: `pausing` while `holdRunning` and some running job has no held marker, `held` when every running job has a marker, `none` otherwise (also when nothing is running).

## Read API: `HSMachine` (internal/releasedash/hsapi.go)

New fields, all additive:

```json
{
  "pausedBy": "file",
  "buildHold": "held",
  "heldJobs": ["it-123"],
  "canStart": true,
  "specs": {"logicalCores": 32, "ramGb": 63.7, "freeDiskGb": 337.7, "minFreeGb": 10},
  "advice": {"recommended": 3, "cores": 32, "widest": 10, "widestCheck": "ci.yml", "fromRuns": 20, "waiting": 0}
}
```

- `state` stays `ready|paused|draining|low-disk|gone`. A machine paused by a running release with both slots busy still reads `ready` (the UI decides the word, per v11).
- `advice` appears only when `specs` is known and a widest check can be found. `recommended = clamp(floor(logicalCores / widest), 1, logicalCores)`. `widest` = most jobs one check runs at once, taken from real data: the run history in the state folder (peak concurrent jobs per workflow over recent runs, `fromRuns` = runs looked at), falling back to the parsed workflow of the listed projects. `widestCheck` is the workflow file name. `waiting` = queued items that could run on this machine. RAM is a fact only; it is never in the formula.
- `canStart` = state is `gone`, a `.start` file exists and its host is this PC.
- Names and text pass through the existing `v.rd`/`rdAll` redaction like the other fields.

## Actions (internal/hsaction/machines.go) and CLI

| Action id | Args | CLI | Outcome text must say |
|---|---|---|---|
| `machines.pause` | `{name, holdRunning}` | `unravis-ci machines pause NAME [--hold-build]` | what stops, and what carries on (jobs finish, or each pauses after its step) |
| `machines.resume` | `{name}` | `unravis-ci machines resume NAME` | the machine takes jobs again, and the held build continues if there was one |
| `machines.slots` | `{name, slots}` | `unravis-ci machines slots NAME N` | new number, "takes effect at once" or "running jobs keep running" |
| `machines.start` | `{name}` | `unravis-ci machines start NAME` | started, or why not |
| `machines.drain` | existing | `unravis-ci drain --name NAME` | unchanged |

Validation: `name` must pass `ValidAgentName`; `slots` is a whole number 1 to 64 and not above the machine's cores when specs are known; invalid input returns `Invalid` with a plain message. All actions follow the existing `register(define(...))` shape, return `Changed`, work through the existing write channel, and appear in the actions list the UI reads. Add the CLI verbs to `internal/hscli/commands.go` and wire in `internal/cicli`.

## UI (cmd/unravis-releases/ui)

Port the v11 prototype `src/` (ops.js, app.js, components.css, util.js) to the real UI, keeping every rule of the strict CSP test `web/tests/homestretchUi.test.cjs` (no inline script, no `style=""`, no `data:`). In detail:

- Machine card: one wrapping head row (icon, name as plain text on the Machines page, chips, buttons right), the "local" alignment bug fixed; two columns from 1000 px; status words from the cause: Running, Ready, Pausing, Paused (build on hold), Paused by you, Release running, Offline, Starting...
- Dialogs, not drawers: Pause (three choices), Slots (stepper, Recommended + Use, live effect line, Why N three lines), Rules. Esc, Cancel and scrim click close; Tab stays inside; focus returns.
- The dropdown for projects: name, repo and description on their own lines.
- Held marks: "On hold" / "Finishing step" in Queue rows, machine card and Overview; the top bar reads "N running · M on hold · K waiting"; waiting line only when something waits and no slot is free.
- Offline machine on this PC: "Start the agent" (calls `machines.start`), then disabled "Starting..." for 90 s.
- Real data only: the UI reads the fields above; with a field missing it shows the "not reported yet" text, never a made-up number.

## Done means

Go tests for every action and engine rule (temp dirs and fakes only; never touch the live agent), a test that the drain does not kill running jobs, a test for the between-steps hold, the UI test file passing, and a fidelity script that drives the real engine for the three pause options and checks the text against what happened. Then live on nachi's PC.
