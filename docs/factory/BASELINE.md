# Factory baseline (measured 2026-12-06)

Only numbers read from real data on 2026-12-06. Anything nobody records today says **unobservable**; it is not estimated. Re-measure with the commands named in each row; update the date when you do.

## Runtime against the targets (dev 5 min, release 15 min)

| Measure | Value | Source and how to re-measure |
|---|---|---|
| Fast gate, pull request (GitHub) | median 280 s, p90 400 s, n=4 | `tools/ci/gate-times.mjs`, workflow "Fast gate" |
| Fast gate, push (GitHub) | median 181 s, n=5 | same |
| Full CI, push, wall clock (GitHub) | median 467 s, p90 929 s, n=9 | same; slowest jobs go-tests 351-413 s |
| Full CI, scheduled | 515 s, n=1 | same |
| `ci-tools` job | 71-79 s | same |
| E2E, longest shard seen (shard 3 of 8) | 344.7 s | CI artifact of run 47633350148 (shards 1 and 3 downloaded) |
| E2E, whole suite (8 shards merged) | 1252 tests, 1223 passed, 29 skipped, 0 failing | `e2e-summary` artifact of the same run |
| Local `prepush.sh`, docs/tools only | 2 min 12 s | nachi's PC, earlier runs |
| Local `prepush.sh`, with Go steps | 7 min 45 s to 9 min 47 s; 23 min 44 s once while the PC was loaded | nachi's PC, 2026-12-06 |
| Local `prepush.sh --skip-tests` | 8 min 55 s | nachi's PC, 2026-12-06 |

Against the targets: the GitHub fast gate fits the 5 min dev target (median 280 s) but its p90 does not (400 s). The longest E2E shard (344.7 s) is over 5 min on its own. Full CI median (467 s) fits the 15 min release target; its p90 (929 s) does not. Local prepush with Go steps is over 5 min every time.

## Volume and quality signals

- Pull requests merged into `develop` in the 7 days to 2026-12-06: at least 191 (the listing was capped at 200).
- Design drift records: 10 files, 2 with `status: open`.
- Prototype review files: 136.
- Delegation ledger (`docs/factory/ledger.jsonl`): 12 entries on 2026-12-06, all from the factory build itself. Too few to say anything about a model. `node tools/factory/factory.mjs ledger report` prints the per-group view.

## Delegation capacity seen today

Codex ran out of workspace credits mid-day and left half-edited trees; droid failed with "Authentication failed"; one hub lane queued an hour and then failed on a rate limit; another sat queued with a release time 3.5 h away. Hub jobs on personal Claude lanes worked (38 s to 378 s per job). The hub `/api/usage` shows quota per runner: check it before choosing a lane.

## Watchdog footprint

`Unravis-FactoryWatchdog` runs every 10 minutes: 3 to 8 s per run on an idle PC, 29 to 71 s while a full prepush and Go builds were running (the process and task lookups then timed out and were reported as `unknown`, never as dead), one short Node process (about 65 MB), no network except the local hub on 127.0.0.1. First installed 2026-12-06.

## Unobservable today

| Measure | Why |
|---|---|
| First-prototype acceptance rate | no record of which prototype nachi accepted first time |
| Human feedback rounds per work item | not recorded; the decision app (`tools/decisions`) will record rounds from now on |
| Hub cost per job | the hub reports tokens, no price |
| Claude's verification effort (minutes, tokens) | not recorded before the ledger; ledger fields exist, rows are `null` |
| Codex and Cursor price per run | only tokens reported |
| Time from idea to merge per work item | `.forge` state files exist for 4 items, written from prose, not timestamps of real stage changes |
| Cloud thread stalls | the watchdog cannot see cloud sessions |

## What the framework adds (this PR series)

State files with gates (`tools/factory`), a delegation ledger, model and harness profiles with a stale check, a watchdog, a test impact matrix with a ratchet, an evidence report, and a decision app. Each ships with a test that runs in prepush and the fast gate.

## First end-to-end runs on real data (2026-12-06)

- `factory status import-popup` and `factory validate` on the 4 real work item state files: ok (stage implement, 2 unmet gates named).
- Watchdog: real dry run on live sessions (14 subjects, 0 false positives); real recovery test started and removed a real temp scheduled task; installed task ran with exit 0 in 7.9 s. One earlier first run hung about 50 s and was killed by hand; cause not found, the cause was a loaded PC slowing the PowerShell lookups; a 150 s self-stop was added (the task limit is 5 min).
- Decision app: the AI-helper round (5 questions, stars, visual) was published into a copy of a real work item, answered in headless Chromium with Q2 left blank, saved; the state file got "4 answered, 0 not-sure, 1 unanswered" and `status` listed Q2. The Blackbox, rc-agent and AI-helper wizards all validate and render.
- Matrix: 23 areas, 109 specs, 154 screens, 55 backlog items; 0 hard failures; 99 specs cited by no backlog item are baselined.
- Evidence report: real CI artifacts (2 of 8 shards), 306 tests, 0 failed, wall 344.7 s; no screenshots of passing tests exist because no run used `E2E_EVIDENCE=1` yet.
- Local prepush for the follow-up branch, full: steps 1-7 and 9-13 ok in 19 min 30 s on a loaded PC. Step 9 is the Go test comparison that failed once on #715 and passed here, so that failure was a flake. Step 8 failed on a stale lock from a dead process; the lock was removed and `go test -tags tauri_sidecar .` then passed.
