# Worker isolation (BL-1238)

Unattended product work (replenishment, BL-1236) runs only as a restricted local account. Code: `tools/factory/isolation/`. Status: built, not installed, nothing enabled.

## Assets and attacker

What must stay out of the worker's reach: the owner's GitHub credential (push to any branch, merge, release), the owner's Claude sign-in, `D:\secret`, SSH and signing keys, the release tooling, the factory's own state (`%LOCALAPPDATA%\Unravis\factory`: switches, claims, packets) and the owner's repository checkout (its `.git` config and hooks run whenever the owner uses git).

The attacker is whatever runs as the worker: the headless Claude session (steered by a backlog row, a file, a dependency or a web page it reads) and every piece of code it writes, including the tests and `prepush.sh` it runs. Assume all of it is hostile.

## Boundary

| Threat | Control | Enforced by |
|---|---|---|
| Worker reads or uses the owner's credentials | Separate standard account with its own profile. Full DENY entries on the owner's profile, the repository, every fixed non-system drive (Windows gives Authenticated Users Modify on `D:\`), `D:\secret` and the factory state. The probe also opens single high-value files directly (Claude and GitHub CLI credentials, SSH keys, `.git\config`, `continuity.json`). The environment is built from `worker.json` and never inherited. No credential helper. Its own empty Windows vault. | Installer ACLs. The probe tries every path as the worker. The owner-side static check reads the deny entries. |
| Worker signs in or is reached interactively | Each install sets a fresh random password that is never shown, logged or stored by our code. Interactive, RDP and network logon are denied. Batch logon only. | Installer (user rights). |
| The stored password is stolen | A password is stored: Task Scheduler keeps it as an LSA secret, readable only by SYSTEM and administrators, who already control this PC. S4U would store none, but registering it for another account is refused with "Access is denied" on this PC. The password opens only the restricted worker, and every install replaces it. | Installer. Status check: LogonType must be Password. |
| Worker plants a program the owner later runs | The worker cannot write to, or create, any folder on the owner's PATH or any folder the factory tasks run executables from (`ownerExecDirs` in `worker.json`). | Probe, which tries each folder. |
| Worker elevates | Users group only, and the task runs at the Limited run level. | Static check plus probe (`whoami /groups`). |
| Worker alters its own launcher, the request queue or the switches | `runtime` and `inbox` are read-only to the worker. The state folder sits in the owner's profile, which the worker is denied. The runtime must match the reviewed blobs at HEAD. | ACLs, the probe, the runtime hash check. |
| Owner's git runs worker-planted config or hooks | The worker has its own clones in `workspace`. Code crosses only as bundle files. The owner fetches the worker's bundle into `refs/factory/quarantine/<id>` in its own repo and checks it there. The owner never runs git in a worker folder. | `replenish.mjs` `publishIsolated`. |
| Worker pushes, merges or publishes | The worker has no GitHub credential. Push and PR creation run in the owner's runner, after the path and secret checks on every commit. Nothing merges. | Code plus probe (`git credential fill`, `gh auth status`). |
| Worker-written code runs as the owner through this PC's CI agent | The agent runs a pull request's code in the owner's account when the owner opened it, and the factory opens its pull requests as the owner. So the agent refuses every branch whose name ends in `-factory`, by whichever name it is asked for (`internal/localci/factory_branch.go`). The owner's runner picks the branch name and the worker cannot change it. The agent publishes `refusesFactoryBranches` in its heartbeat. Every agent on this PC that has a heartbeat must say so, freshly, and no other PC may have run an agent in the last days. Otherwise nothing is queued, pushed or opened. GitHub's own runners still test the pull request, with a read-only token and no secrets. | The agent, `isolation/ci-agent.mjs`, `TestFactory*` in `internal/localci`. |
| Worker changes code that builds, tests, releases or installs | An allowlist, not a blocklist: only `.go` files directly in the named log readers, and release-note fragments (`isolation/policy.mjs`). A test checks that of all programs only the desktop app uses those folders. `unravis.exe` runs as SYSTEM on servers and Lite is often started as administrator, so nothing they load is on the list. A changed Go file may import only a short list of packages, none of which starts a program, writes a file or opens a connection, and may have no `init` function, build tag, compiler directive, `go` statement or invisible character. That is a filter, not a sandbox ("Merged code still runs" below). `merge-when-green` and the merge guard refuse `-factory` branches. | `replenish.mjs` `publishRefusal`, `policy.mjs` `goProblem`, `TestFactoryPackagesReachOnlyTheDesktopApp`. |
| One job tampers with a later one | Every job starts with a new, empty home folder that is deleted after it. Before and after each job the launcher ends every other program of the worker account that Windows shows as its own, and starts nothing if one stays (limit: "Hidden leftovers" below). The task runs one launcher at a time; later requests wait. `status` fails when the task allows more. | `launcher.mjs`, the installer (`-MultipleInstances Queue`). |
| Owner acts on worker-written data | `done.json`, logs and `probe.json` are read as data. No pid from the worker is ever killed or trusted. Effort times are bounded by when the owner queued the job. | `isolation.mjs` `jobState`. |
| Isolation silently missing | Every replenish pass checks: account, task principal (password logon, Limited) and its exact command, deny entries, runtime hashes, the worker's home and `claude` program (path and SHA-256 recorded at install), a probe under 24 h old, the CI agent's refusal, and an independent review bound to the hashes in `REVIEW_PATHS`. The reviewed files must also be unchanged on disk, with no git flag that hides a change. A Claude update changes the hash, so the installer must be run again after one. Any unknown means stop. There is no fallback to running as the owner. | `isolationStatus`. Tests: `test-isolation.mjs`, `test-replenish.mjs`. |

## Claude authentication (honest)

Nobody can sign in as the worker, so `claude /login` as that account is not possible. The worker uses its own credential, which the owner pastes once into the elevated installer through a hidden prompt. The installer stores it in `home\claude.env`, readable only by the worker, SYSTEM and Administrators.

Default: a `claude setup-token` token (`-Credential OAuthToken`). The owner runs `claude setup-token` in their own session and pastes the result into the installer. It draws on the owner's existing plan. Extra paid usage must be turned off in the Claude account first: the factory stops when a usage reading says extra usage is allowed, but a reading that does not mention it proves nothing. It can do inference only and can be revoked on its own. The variable name `CLAUDE_CODE_OAUTH_TOKEN` comes from Claude Code's documentation and was not verified on this PC.

`-Credential ApiKey`, a Console API key billed per token, is available only if the owner chooses paid usage.

## Residual risk

- **Exposed Claude credential.** Code the worker writes (tests, `prepush.sh`) runs as the worker and can read its Claude credential. Mitigation: its own token, limited to Claude calls, that the owner can revoke at any time.
- **Forgeable prepush.** The prepush result is reported by the worker, so it can be forged. A forged pass opens a PR. GitHub's runners test that PR on their own machines. Merging it makes its code run as the owner (the app, local builds, the next release), so the independent review of the exact head commit before the merge is the real boundary.
- **Checking out a factory PR.** Checking out or running a factory PR locally runs worker-written code as the owner. Review it in GitHub, or test it as the worker.
- **Owner-run packet worker.** The watchdog's packet worker (`continuity.json` `ai`) still runs headless Claude as the owner. Replenishment no longer uses it: it has its own key, `isolation.claude`. Leave `ai` unconfigured for unattended work.
- **Hidden leftovers.** A program can take away all access to itself. Windows then shows no owner for it, exactly as for its own services, so the launcher cannot tell it apart and does not end it (tried on 24 Dec 2026). Such a leftover can spoil or forge a later job of the same account, forge the usage reading, and keep using the Claude plan after its job, so "one item at a time" is then not certain. It gets nothing of the owner's, and every branch passes the same checks and the same review.
- **CI agents nobody sees.** The heartbeat check covers agents that use this PC's usual CI state folder. An old agent program started by hand with `homestretch ci run-pr`, or one that uses another state folder, is not seen and could run a factory branch as the owner.
- **Merged code still runs.** Code in the allowed folders runs in the desktop app and in tests as the owner. The import rule makes harm harder, not impossible: Go code with a data race can break memory safety and from there reach anything the owner can, a package variable can run code when the app starts, and a new test can call a helper that is there already to read any file of the owner into the test output. The review before the merge is the boundary and must look for these.
- **Untrusted output.** Worker output (logs, PR text) can carry prompt injection to whoever reads it.
- **Admin bypass.** An administrator, or the owner elevated, can read everything. The isolation protects the owner from the worker, not the reverse.
- **Network.** Network egress is open. The worker can send its own workspace and key anywhere. It never holds the owner's secrets.
- **Unconfirmed on this PC.** A password-logon task for another account registered and ran (result 0) with the deny logon rights in place. This installer and the effective denials are confirmed only by the probe after install.

## Switches

- **Level 2 is required by policy.** SPEC 2.6 puts Claude implement jobs at autonomy level 2. Replenishment does not run below it, and there is no workaround.
- **Each actor has its own switch.** Raising to L2 need not wake the other L2 actors. In `continuity.json`, `"levelTwo": { "claudeRequests": false, "implement": false, "check": false, "verify": false, "dispatch": false, "merge": false }` keeps the conductor's judge requests and implement dispatch, the check, implement and verify actors, the dispatcher and PC transport, and the merge executor asleep (`lib/control.mjs` `actorAllowed`, read by each of them). Replenishment keeps its own `"replenish": { "enabled": true }`, which is off by default. An unreadable `continuity.json` switches every actor off.
- **Absent keys keep today's behaviour.**
- **Re-attestation after merge.** These files are in the L1 and L2 evidence paths, so effective L2 needs the usual re-attestation after merge.

## Usage reading and links the worker plants

- The owner's conductor reads no file under a worker-controlled folder for usage. It opens a loopback socket (random port and nonce, one connection, 64 KiB at most), queues a `usage` request, and the worker's launcher runs one fixed one-word claude call on a pipe and sends only the `rate_limit_event` lines to that socket. The reading is parsed in memory and cached in `<state>\replenish\usage-reading.json`, written by the owner.
- A check-then-open read of worker files (`isolation/safe-read.mjs`) cannot be made race-free on Windows, so it is best effort for the few outbox reads that remain, not a boundary (see the setting below).
- **Required, checked by `isolation.mjs status` (fails closed):** local-to-remote symbolic link evaluation is off. Windows otherwise follows a link the worker plants to a UNC or WebDAV path, and the owner's process would authenticate there. The installer sets it (`-HardenLinks`, elevated, idempotent, prints before and after; `fsutil behavior set SymlinkEvaluation L2R:0`). Revert with one line: `fsutil behavior set SymlinkEvaluation L2R:1`. The WebClient service is left alone (it may serve other things); `status` only prints whether it runs. This setting is the control for the owner-side reads of worker files that remain (job records and heartbeat in `jobState`, effort times in `measureEffort`, the bundle copy): `safe-read.mjs` checks are best effort.
- The status page on this PC (`tools/factory/dashboard`) looks up which Windows account is behind each connection and gives data, its token and its buttons only to the account it runs as. The worker account can reach the port but gets nothing from it.
- The launcher change means the runtime copy must be reinstalled (re-run the installer) before `status` passes again.

## Owner steps

1. Merge this change.
2. Turn off extra usage in the Claude account. Then run elevated: `pwsh -File tools\factory\isolation\Install-WorkerIsolation.ps1`. Paste a fresh `claude setup-token` token when it asks. Re-running is a clean start: it stops the worker, removes `outbox`, `workspace` and `home` without following links and makes them new (unfinished worker output is lost), sets a new task password, and skips deny entries already in place. The old `claude.env` is not kept, so paste a fresh token. After a run interrupted while applying deny entries, run `-Uninstall` first.
3. Not elevated: add `"isolation": { "root": "C:\\UnravisWorker", "claude": ["claude", "-p", "--permission-mode", "acceptEdits", "--allowedTools", "..."] }` to `continuity.json`. The command is checked by the same rules as the watchdog's.
4. Run `node tools/factory/isolation/isolation.mjs probe`, then `status`.
5. Have the code at HEAD independently security-reviewed. The reviewer commits `docs/factory/isolation-review.json` containing `{ "verdict": "pass", "independent": true, "reviewer": "...", "hashes": { "<path>": "<git rev-parse HEAD:<path>>" } }` for each path in `REVIEW_PATHS` (`tools/factory/isolation/isolation.mjs`). The factory never writes this file.
6. Only then set `replenish.enabled`, plus the `levelTwo` switches you want.

To remove everything, run the installer with `-Uninstall`, then revoke the token in the Claude account: a copy may have left the PC.
