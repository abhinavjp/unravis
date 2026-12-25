# Isolation re-review, 21 Dec 2026: NOT approved (BL-1238)

Independent reviewer: Claude Opus 5.5 security review subagent. It did not write PR 1249 or PR 1250.
Base: `0b75a241b` (develop after PR 1250). Scope: the diffs of PR 1249 (the usage-reserve guard in `replenish.mjs`) and PR 1250 (`conduct/cli-usage.mjs` and its wiring in `replenish.mjs`), checked against `docs/factory/WORKER-ISOLATION.md`.

`docs/factory/isolation-review.json` is left unchanged, so `isolation.mjs status` stays NOT ISOLATED. That is the intended outcome until finding 1 is fixed and a new independent review is committed.

Evidence at the base:
- `test-isolation`, `test-cli-usage` and `test-replenish` pass, 30 of 30.
- `isolation.mjs status` reports one problem only: the review covers another version of `replenish.mjs`. The account, task, deny entries, runtime hashes and the under-24-hour probe all pass.
- Unchanged since the last review: `tools/factory/isolation` (`ee20c1caf`) and `conduct.mjs` (`7675c762`).
- Changed: `replenish.mjs` is now `b5e81328`.
- New: `cli-usage.mjs` (`232bdfc6`).

## Findings

| # | Severity | Finding |
|---|---|---|
| 1 | **High (blocks)** | **The owner follows links the worker plants.** `cli-usage.mjs` `readStreams` lists every folder the worker creates under `outbox\jobs` and opens `<name>\job.json` and `<name>\log.txt` with `fs.openSync` / `readFileSync`. It never checks for a symbolic link, junction or other reparse point, and never checks that the resolved path stays under the outbox. Developer Mode is on, on this PC (`AllowDevelopmentWithoutDevLicense = 1`), so a standard account such as the worker can create file symlinks. A link to a UNC path (`\\host\share\x`, or WebDAV `\\host@SSL\x`) makes the owner's conductor connect to that host as the owner and send the owner's NTLM credential. Network egress is open, so this is the credential exposure the boundary exists to prevent. It runs on every replenish pass where the hub reading is unusable, and the owner never has to queue the job. Content cannot leak, because only numbers come out of the parse, but the connection itself is the leak. The pre-existing `isolation.mjs` `jobState`/`readJson` and `measureEffort` read worker-written outbox files the same way. They were accepted in the last review, and they share this exposure. |
| 2 | Medium | **The gate does not cover `cli-usage.mjs`.** It parses worker output and submits worker jobs, but it is not in `REVIEW_PATHS`, so a later change to it does not trip NOT ISOLATED. Add it to `REVIEW_PATHS` in the fix. |
| 3 | Low | **A forged reading overrides a real stop.** A fresh hub reading over the reserve is now replaced by the CLI reading, because any gate reason triggers the CLI read. The CLI reading comes from the worker and can be forged. Before PR 1249, a hub reading at its reserve stopped new starts. Keep the stricter of the two readings. |
| 4 | Low | **`readStreams` trusts the worker's `startedAt`.** A future time passes the age filter (`now - at` is negative). Folders the owner never queued are also accepted. The threat model says worker times are bounded by when the owner queued the job. Read only owner-queued job ids, and reject times later than now. |
| 5 | Low | **One rate-limit check never fires.** `readCliUsage` checks `jobState` for the next attempt's id, which has not been queued yet, so with the real `jobState` it never reports a job running. Only a stubbed test exercises it. The 5-minute state file is the real limit. Check the previous attempt's id instead. |
| 6 | Low | **The CLI entry skips the isolation check.** `node cli-usage.mjs` queues a worker job without calling `isolationStatus`; replenish does gate on it. `isolation.mjs probe` has the same gap, already accepted. |
| 7 | Info | **Prototype keys resolve.** `WINDOWS[name]` resolves `__proto__` and `constructor`. This is harmless, because only numbers in 0..1 are kept. Use `Object.hasOwn`. |

## What passes

- **Credential isolation.** The probe runs as the worker, through the existing `submit` and launcher path. The launcher runs `cfg.claude` with the fixed arguments, and the job id matches `JOB_ID`. The owner side never reads `claude.env` or any token, and the probe is not a packet, so `publishIsolated` never publishes its outbox.
- **Fixed, restricted command.** The probe command is fixed (plan mode, `Read` only, denied tools, strict MCP, one turn) and is checked by `aiCommandProblem`.
- **Untrusted log content.** Log text is parsed with `JSON.parse` per line, from the last 2 MB only. No code runs. Only finite fractions between 0 and 1 are used, and no log text reaches a decision or the output.
- **Fail-closed gate.** `usageGate` stops on no reading, a stale, partial or future-dated one, or one over the reserve. A probe runs only when `act` is set and isolation passes.
- **Rate limit.** The state file allows at most one probe per 5 minutes.

## Residual risk, stated plainly

The worker writes its own job logs, so it can forge a low usage reading. The forged reading only lets starts proceed inside the existing start budget: `maxActive` 1, 1 start per 5 hours, 2 per day. The worker's setup-token already draws on the owner's plan, and code the worker runs can spend that usage directly. So the forged reading gives the worker no new capability, apart from finding 3. A forged high or stale reading only stops new starts.

## Fix needed before a new review

1. Before opening any worker-written file in `outbox`:
   - `lstat` the job folder and the file;
   - refuse symbolic links, junctions and other reparse points;
   - refuse any `realpath` outside `<root>\outbox\jobs`, or one that starts with `\\`.

   Apply this to `cli-usage.mjs` and to the shared outbox readers.
2. Add tests that plant a file symlink and a folder junction, and show that both are ignored.
3. Fix findings 2 to 4.
4. Then request a new independent review.

## Re-review 2, after PR 1253 (base `33d8fec4e`): still NOT approved

Findings 2 to 7 are closed:
- `cli-usage.mjs` is now in `REVIEW_PATHS`.
- A hub reading over the reserve can no longer be overridden.
- `readStreams` takes its times from the owner's inbox file.
- The rate limit now checks the previous attempt.
- The CLI entry checks `isolationStatus`.
- `Object.hasOwn` is used.

Finding 1 is only partly closed. `safe-read.mjs` correctly refuses links, UNC, `\\?\`, device and stream paths, files that are too large, and anything that is not a regular file. It still has a time-of-check to time-of-use gap.

| # | Severity | Finding |
|---|---|---|
| 1b | **High (blocks)** | **A folder swapped during the read is followed.** `checked()` lstats each part of the path. `readTail` then lstats the whole path again and opens it. Both of those calls resolve the parent folders again. Between the check and the open, the worker can swap a parent folder (`jobs\X`) for a junction, or for a folder symlink that points to a UNC path. The ino/dev comparison only compares the second lstat with the open, and both go through the swapped folder, so it passes. Reproduced: a worker-style loop swapped `jobs\X` for a junction to an outside folder for 7.5 s. `readTail` returned the outside file's content 183 times; a correct reader returns it 0 times. Swapping the file itself (`log.txt`) for a file symlink is caught by the ino check, but only after `openSync` has followed the link. On this PC, `SymlinkEvaluation` Local-to-remote is ENABLED and the WebClient (WebDAV) service is running. So following a link to `\\host\x` or `\\host@SSL\x` still sends the owner's credential. Checking the path in code cannot close this on Windows from Node: there is no no-follow open. `copyWorkerFile` has the same gap. |

Fix needed:
1. Close the class at the OS level, as an installer step plus a static check in `staticProblems`: `fsutil behavior set SymlinkEvaluation L2R:0`. Remote-to-local and remote-to-remote are already off. Also consider stopping WebClient.
2. In `readTail`, compare the opened handle's dev and ino with the ones `checked()` saw (`bigint`), not with a second lstat.
3. Add a race test like the one above.

## Re-review 3, after PR 1255 (base `258236069`): still NOT approved

**The usage channel passes.**
- **No worker files for usage.** The owner reads no file the worker controls for usage.
- **Bounded parsing.** The listener binds 127.0.0.1 and rejects any other peer. Its nonce is 128 random bits and goes only in the owner-written inbox request. It reads at most 64 KiB and 200 lines, which it parses in memory as numbers only. `observedAt` is the owner's own clock, and the result is cached in the owner's state folder. Any error, wrong nonce or timeout returns null (fail closed).
- **Fixed launcher command.** The launcher's `usage` kind takes only a port of 1024 or above and a 32-hex nonce. The command is fixed: plan mode, `Read` only, one turn. stdout goes to a pipe and is filtered to `rate_limit_event` lines; stderr is dropped. It runs as the worker with the worker's own credential.
- **Tests.** 38 of 38 pass (isolation, safe-read, cli-usage, replenish).

Residual risks of the channel, accepted:
- The worker is the sender, so it can report any percentage. That lets starts proceed only inside the start budget: `maxActive` 1, 1 per 5 hours, 2 per day. Its token already spends on the owner's plan, and a hub reading over the reserve still stops starts.
- Any local process can connect first and send junk. That only makes this pass fail closed: a denial of service, not a bypass.

| # | Severity | Finding |
|---|---|---|
| 1c | **High (blocks)** | **Owner-context reads of worker paths remain.** `isolation.mjs` `jobState` reads `done.json`, `job.json` and `heartbeat.json`. It is called by the publish path on every acting pass. `replenish.mjs` `measureEffort` reads `job.json`, `done.json` and the tail of `log.txt` on every pass, preview included. `copyWorkerFile` reads `work.bundle`. All of these still go through `safe-read.mjs`, and PR 1255 itself documents that file as "best effort, not a boundary". The race from re-review 2 (183 outside reads in 7.5 s) applies to every one of them. Local-to-remote symlink evaluation is still ENABLED on this PC, and the WebClient service is running. So a worker-planted folder symlink to `\\host\x` or `\\host@SSL\x`, swapped in during the race, still makes the owner's process authenticate to that host. Finding 1 is closed only for usage. |
| 8 | Low | **The status info line reads "unknown".** `hardeningInfo` reports SymlinkEvaluation as `unknown` on this PC. The regex expects "Local to remote symbolic links are …", but this Windows build prints "Local-to-remote symbolic link evaluation is: ENABLED". |

Fix needed (smallest):
1. Make local-to-remote link evaluation disabled a **required** `staticProblems` check, not information. Owner step, admin: `fsutil behavior set SymlinkEvaluation L2R:0`. Also stopping or disabling WebClient is advised.
2. Fix the regex for the build output above.

Remote-to-local and remote-to-remote are already disabled. With L2R off as well, no link the worker plants can reach the network, and the remaining local junction races give the owner only data from its own disk. Treat that data as untrusted: numbers for effort, and the bundle must pass `git bundle verify` plus the existing path and secret checks.
