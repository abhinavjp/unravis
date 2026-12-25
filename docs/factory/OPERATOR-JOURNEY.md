# Factory operator journey: gaps and acceptance criteria

Owner brief, 20 Dec 2026: run routine delivery from Factory (`tools/factory/dashboard`, http://127.0.0.1:8791/) and Home Stretch
without opening Claude. The approved home page stays as it is. Everything below is added by progressive disclosure, in drawers.
Increment 1 (BL-1235) is marked **[I1]**. The rest is still to do. Each criterion becomes a deterministic test before it is built.

Rules that apply to every action: it is localhost only, and it needs the Host and exact Origin, a same-origin fetch and a
per-process token. Every action is written to an audit log and is idempotent. Single-flight and a file lock stop a second copy
running. A consequential action asks for consent. Actions reuse the existing scripts, tasks and installers, and add no new
supervisor. Status and available actions come from execution state, never from chat memory.

## 1. Operational truth [I1]
| Gap (found on live data, 20 Dec) | Acceptance |
|---|---|
| The release panel said "rc.96 done" while rc.97 ran. `state.json` lags and the lock, `lock-info.json` and the audit log were not reconciled. | Given a held lock or a live holder pid, and an audit `run-start` with no later `lock-released`, the page shows **current execution**: the version, stage and holder from `lock-info.json`, and the **frozen candidate** (the audit `pinned` commit). `state.json` is shown as the last finished run. |
| The rc panel said "ready to cut" while a cut was running. | While an execution runs, readiness names the run and not "ready to cut". The auto and slot gates are blockers of the **next scheduled** release only. |
| Panels said only OK, STALE or UNAVAILABLE. A failed refresh showing old data could not be told apart from an old source. | Every panel carries `reading`: `live`, `stale` (source time past its limit), `last-known` (refresh failed, older good read shown) or `missing`. |
| Mandatory and advisory findings were split only in the browser. | The snapshot lists `releaseTruth.mandatory[]` (with the script that refuses) and `advisory[]` (read by no release script). |

## 2. Home Stretch lifecycle [I1]
| Gap | Acceptance |
|---|---|
| The page knew only whether `homestretch.exe` ran. There was no endpoint check, no version and no start. | The snapshot gives the install path, the installed build (`vcs.revision` and time, read from the binary's bytes and never by running it) and every running copy with its real loopback port. It also says whether the app is **ready**: the port answers HTTP (200, or 401 "Open the link printed"). |
| Start used `open-homestretch.ps1`, which checks port 50882 and can start a second copy (BL-1222). | **Start** (consent) refuses when a copy already serves. It runs the launcher's own command (`-port 50882 -print-link`, same folder and log), then checks readiness for up to 20 s and reports `ready` or `failed` with the reason. Concurrent clicks start at most one process. |
| Nothing opened the app with its session. | **Open** is offered only when the app is ready. It returns the launcher's link only when `hs.log` is newer than the process and names the same port. The link is never put in the snapshot. |
| No way to tell why it is down. | **Diagnose** (read-only) shows the processes, ports, readiness probe, installed build, launcher log age and the last error-log lines (tokens hidden). **Recover** (consent) stops copies that do not serve, matched by install path only, then starts one copy and checks readiness. |

## 3. Later increments (gaps, acceptance first)
| Journey | Today | Gap | Acceptance |
|---|---|---|---|
| Submit an engineering request | Typed into a Claude thread | No intake in Factory | A form writes a durable request (`factory start` and a BL line in a branch PR). It is idempotent on its title hash and appears in Build in under 1 min. |
| Manage priorities | `docs/BACKLOG.md` order, edited by hand | No reorder or Must/Should toggle | A reorder opens one PR into develop. The queue (`queue.mjs`) reads it after merge. A Must that was moved twice stays first. |
| Review prototypes | Standalone HTML opened by a thread | Not listed in Factory | The drawer lists `docs/prototypes/*` that are waiting for review, with an open link and an answer that writes a round answer. |
| Answer decisions | `/round/<id>` page; answers are pasted by hand | The page cannot submit | Submit writes `<round>.answers.json` (consent, CSRF). The waiting pipeline resumes on its next pass. |
| Inspect evidence | `/status` raw tables | No per-item evidence | A work item drawer shows its gates, evidence refs, PR checks and the verified acceptance criteria count. Progress is counted in criteria satisfied, not in items moved. |
| Operate waiting, failed, blocked, stalled or interrupted work | The watchdog retries; the drawer only describes the problem | No contextual action | Each state has one action bound to its cause: retry a job (`hub-job`), resume a packet, release a stale claim, re-run CI. Each creates an owned job, refuses a duplicate and verifies the result. |
| Release actions | rc slot task; `rc-auto.json` by hand | No pause, resume or "cut now" with gates shown | Consent actions toggle `rc-auto.json`, start the slot once, or withdraw. They refuse while an execution runs, and the mandatory gates are shown before confirming. |
| Must-have starvation | `queue.mjs` deferral ordering (BL-1234) | Not shown with the reason it is not started | The drawer shows each eligible Must's age, moves and the blocker that holds it, and the action that resolves that blocker. |

## Test journeys (each increment)
Healthy operation, missing data, a failed dependency, an interrupted worker, concurrent actions, decisions and RC publication.
I1 covers truth and Home Stretch in `tools/factory/dashboard/test-truth.mjs`.
