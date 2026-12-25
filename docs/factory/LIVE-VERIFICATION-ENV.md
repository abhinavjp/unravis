# Live verification environment (BL-none: verification infrastructure)

Written 2026-12-22. Question from the owner: merged features cannot obtain live acceptance evidence, so `docs/BACKLOG.md` items stay "built, not live-verified". Why, and how do we make it solvable without bypassing any gate?

## 1. Why live evidence never arrives (findings)

1. **No target exists on the machines that run the Factory.** `docs/blackbox/LIVE-CHECK-2026-12-20-musts.md` says it plainly: this PC has no IIS (`W3SVC`), no SQL Server instance (`MSSQL*`), no Redis or Garnet, and W32Time is stopped. Checked again 2026-12-22 (read-only, no admin): `where redis-server mongod sqlcmd iisexpress sqllocaldb` finds only `sqlcmd` (client) and `mongosh` (client); services match only `UnravisBlackboxSql` (Unravis's own sidecar, not SQL Server) and `com.docker.service` (Stopped). Docker CLI, WSL (only the `docker-desktop` distro), winget, .NET 8/9/10 runtimes, Node and Go are present.
2. **Tests use in-process fakes.** `internal/blackbox/redis_test.go` has a hand-written `redisFake` and switches the Windows listener-trust check off (`bbredis.ListenerCheck`). That proves parsing, never a real server. BACKLOG notes such as BL-551, BL-555, BL-575 ("columns come from Microsoft Learn, no real SQL Server has run them") stay open indefinitely because nothing can run them unattended.
3. **The real path has real Windows trust checks.** The Redis group refuses a listener that is not an installed service account (`bbredis.listenerTrusted`); SQL needs a service login with VIEW SERVER STATE; installing a service or Windows feature needs elevation. The restricted Factory worker (`docs/factory/WORKER-ISOLATION.md`) must not do admin actions. So a worker cannot stand up the real environment by itself.
4. **No machine-readable state.** The only vocabulary is free text ("Not live-verified", `live-verified`, `demo-only-verified`) inside long lines. Nothing says which evidence file backs a claim, so every session re-derives it and defaults to "ask the owner to test".
5. **Owner is the only live verifier**, by rule ("the owner tests with LIVE data"). That is a human gate, kept. The fix is to remove the part that is not judgment: standing up a real, isolated, representative target and recording hashes and results, so the owner only has to accept evidence, not produce it.

## 2. Per-target plan (cheapest isolated, unattended, reproducible environment)

"Needs approval" means a listed decision in section 5. Nothing here connects to production, and recorded query or log text is treated as untrusted (the existing scrub paths apply; fixtures must be synthetic or scrubbed).

| Target | Cheapest isolated environment | Admin? | Download / licence / size | Unattended? | Proves | Does not prove |
|---|---|---|---|---|---|---|
| Redis | Throwaway server process on a loopback port in a temp dir (`--save "" --appendonly no`). No official Windows build: use **Garnet** (Microsoft, MIT, .NET, runtime already installed) or **Valkey/Redis under WSL/Docker** | No for a user-run binary; WSL distro install or Docker Desktop start may need it | Garnet release zip or NuGet package, tens of MB (verify); needs hash pin | Yes, once the binary is pinned on disk | Real INFO/SLOWLOG/CLIENT replies, flavour detection (`garnet_version`) | Windows service-account trust path (section 4) |
| MongoDB | `mongod` Community zip, `--dbpath` temp, `--bind_ip 127.0.0.1 --port N`, no auth then with auth | No | Official zip from MongoDB, several hundred MB, SSPL licence (internal test use; owner to confirm) | Yes | Real serverStatus/currentOp shapes, TLS and auth variants (`internal/bbmongo`) | Atlas / replica-set specifics unless started with `--replSet` |
| SQL Server | **LocalDB** (per-user instance, sysadmin owner, real DMVs incl. Query Store) or Linux container image via Docker | MSI install of LocalDB/Express is per-machine (admin once); container needs Docker Desktop running and EULA acceptance | LocalDB MSI roughly 50 MB; image roughly 1.5 GB; Microsoft licence/EULA | Yes after one approved install | BL-551/555/575 columns, VIEW SERVER STATE denied/allowed case (second low-privilege login) | SQL Agent, AGs, big-server load, the `NT SERVICE\UnravisBlackboxSql` login path (needs the installed service) |
| IIS | **IIS Express** per-user site writing real W3C `u_ex*.log` to a temp dir; log import and case flows run on those. Real IIS (app pools, `w3wp`, HTTPERR, FREB) needs the Windows feature | IIS Express MSI: admin once. Real IIS feature: admin | IIS Express about 5 MB, free | Yes for log kinds | BL-503 log import, time zone handling on real log lines | BL-135 app-pool and `w3wp` watch, HTTPERR, FREB: need real IIS on an authorised integration or throwaway VM |
| Windows (event log, perf counters, services) | This PC itself is real Windows: the recorder already reads real PDH counters and services (see LIVE-CHECK-2026-12-20-musts.md). Run the harness read-only on this PC | No | None | Yes | Real counters, event log reads | Other Windows versions or locales (CI matrix) |
| Investigation workflow (import to timeline to compare) | Synthetic deterministic dataset generator (seeded; log, XE, Query Store, bb recording) fed into the real app under a throwaway data dir via CLI/API; `tools/e2e/fixtures` already holds fixtures | No | None | Yes | End-to-end behaviour on the real code path with representative shapes | That the owner's real production logs parse (needs a scrubbed real sample, section 5 D5) |

Rule for any download: pinned URL, pinned sha256 recorded in `tools/live-verify/pins.json` (to be added with the approval), verified before first execution, run only from a per-run temp directory, loopback only, stopped by process id by the harness that started it.

## 3. The harness (built and run)

`tools/live-verify/run.mjs` (Node, no dependencies). One collector so far: Redis. What one run does:

1. Makes a temp directory, starts a Redis-protocol server on `127.0.0.1:<ephemeral port>` and seeds it from a deterministic dataset (`lib.mjs`, seed 20261222, 40 rounds at 15 s, a 5-round spike of `instantaneous_ops_per_sec` = 9000 at rounds 20 to 24).
2. Builds the real `unravis` CLI (`go build ./cmd/unravis`).
3. Runs `TestLiveVerifyRedisRecording` (`internal/blackbox/liveverify_redis_test.go`, skipped unless driven by the harness): the real Redis group, group collector, recorder and store write a real hourly recording over the port.
4. Runs the real `unravis blackbox inspect --offline --summary --group redis --from --to --json` over four windows and asserts the half-open rule (`[from, to)`): `[r0,r20)` has 20 rounds and no spike; `[r20,r25)` has exactly the 5 spike rounds; `[r25,r40)` has 15 rounds and no spike; the whole recording has 40 and max 9000; a reversed window is never the whole recording. A negative control checks the first sample says Redis `state: ok` with a version (an earlier broken run recorded `state: down` and the harness caught it).
5. Tears down and writes `tools/live-verify/out/evidence-redis-<provider>.json`: versions (node, go, git sha, OS), server banner, dataset hash, recording file hashes, CLI hash, per-window counts, every assertion, tier, result.

Usage:

```
node tools/live-verify/test-lib.mjs                 # unit checks of the dataset and stand-in
node tools/live-verify/run.mjs                      # emulated stand-in server (default)
node tools/live-verify/run.mjs --provider binary --server-bin PATH --server-sha256 HEX   # a vetted real server binary; never downloads
node tools/live-verify/run.mjs --keep               # keep the temp directory for inspection
```

Tiers in the evidence file: `emulated` (stand-in server, proves the Unravis path and the time-window contract only) and `real-server` (hash-verified real binary). Neither is `live-verified`, because the Windows listener-trust check is bypassed in the test seam; the evidence says so in `listenerTrustCheck`.

First run result (emulated, 2026-12-22, commit 8672af5c7 plus this branch): 13 of 13 assertions passed. Real-binary provider is written but has NOT been run: no server binary is on this PC.

## 4. State vocabulary (proposal, not applied)

Four states, each with a one-line definition. An item has exactly one current state; the line carries it as `[state: ...]` plus the evidence path.

- **implemented**: code is merged to develop; no automated proof beyond the build.
- **tested**: automated tests pass on the real code path, including a harness run at tier `emulated` or in-process fakes. Says nothing about a real server.
- **live-verified**: a harness evidence file at tier `real-server` or `integration` (or an owner-signed live check document) shows the real path against a real server of the named version, with hashes, window and result `pass`, and the run was against the item's stated scope (see "Tick after" in the item). Evidence path is recorded on the item.
- **released**: the live-verified build is in a published RC/release (tag recorded).

Promotion rule: `tested` to `live-verified` happens only when `tools/live-verify` (or the owner) writes an evidence JSON with `result: pass`, `tier` in `real-server|integration`, `listenerTrustCheck` not bypassed for items that depend on it, and the item's own "tick after" conditions all covered. The `[x]` tick keeps its rule (real data path, repo rule); `[x]` without `live-verified` stays "demo-only-verified". The harness may propose the state line; a person ticks.

DRAFT edit 1 for `docs/BACKLOG.md`, section "How to use this file", replace the "Tick an item" bullet's last sentence with:

> Every item carries one state: `implemented` (merged), `tested` (automated tests pass on the real code path), `live-verified` (a `tools/live-verify` evidence file at tier `real-server` or `integration`, or an owner-signed live check, is linked on the item) or `released` (that build is in a published RC). Write it as `[state: tested]`. `live-verified` and `demo-only-verified` keep their meaning for the tick. Never write `live-verified` without an evidence path. See `docs/factory/LIVE-VERIFICATION-ENV.md`.

DRAFT edit 2, example for BL-551 (append): `[state: tested] Evidence needed: tools/live-verify sql provider at tier real-server on SQL Server 2016-2022 (LocalDB acceptable for columns; a second low-privilege login for the VIEW SERVER STATE case).` The same one-line suffix would apply to BL-555, BL-575, BL-135, BL-139/140/141 (the last three need the installed service, so tier `integration`).

DRAFT edit 3 for `tools/ci/check-backlog-ids.mjs` (separate PR): fail when a line says `live-verified` without an `evidence:` path that exists. Not built here.

## 5. Decisions needed from the owner (one bundled round)

Each is independent; none was taken.

- **D1. Approve a pinned Redis-compatible server (Garnet) for the harness.**
  Scope: one release zip or NuGet package, URL and sha256 written to `tools/live-verify/pins.json` by me and shown to you before the first run. Safeguards: hash verified before execution, user-level only, per-run temp dir, loopback port, no network egress, stopped by pid. Limits: Redis tier only; no service install. Audit: evidence JSON holds binary name and hash; the pin file change is a normal PR. Alternative: WSL with the distro's valkey (needs a distro install).
- **D2. Approve the official MongoDB Community zip for the same use.** Scope, safeguards and audit as D1; size is several hundred MB; SSPL licence for internal testing only (please confirm that is acceptable). Limit: standalone `mongod`, no replica set unless asked.
- **D3. Approve SQL Server LocalDB (or Express) once.** Scope: one per-machine MSI install by you (admin, one time). After that the harness creates and deletes its own per-run LocalDB instance as the current user. Safeguards: instance named `unravis-lv-<runid>`, deleted at teardown, synthetic data only, never a real database file. Limits: no SQL Agent or AG; the service-login path stays `integration`. Audit: evidence JSON with instance version and hash of the seed script. Alternative: Docker Desktop plus the Microsoft Linux image (EULA acceptance is yours).
- **D4. Approve IIS Express (one admin MSI install) and name one authorised Windows integration host (or throwaway VM) for real IIS, SQL service-login and Windows-service probes.** Scope: IIS Express for log kinds; the integration host for BL-135, BL-139/140/141 and the Redis trust path. Safeguards: not production, no customer data, read-only probes, a dedicated low-privilege account, a time box. Limits: one run per release candidate. Audit: evidence JSON signed into `docs/blackbox/LIVE-CHECK-<date>.md` by whoever ran it.
- **D5. Approve one scrubbed real sample per kind (IIS u_ex, HTTPERR, XE, Query Store export, app log)** to become fixtures. Safeguards: run through the existing scrubber, you review the diff, no hostnames, users, tokens or query literals. Without it the investigation workflow is proven on synthetic shapes only.
- **D6. Approve the state vocabulary and the draft edits 1 to 3 in section 4.** Scope: docs and one CI check. No item changes state without an evidence file.
- **D7. Standing authorisation for unattended harness runs by the Factory worker.** Scope: it may run `tools/live-verify` at the tiers already approved in D1 to D4 against loopback and the named test host only. Safeguards: no admin, no new downloads (hash pins only), no production address (loopback and the named host are an allowlist in the harness), a cap of one run per candidate per target, failure reported not retried more than once. Limits: it can never tick an item or move it to `live-verified`; a person does, from the evidence. Audit: every run writes an evidence JSON and a ledger line.

## 6. What is verified and what is not

- Verified (ran): harness plus real recorder, store and `unravis blackbox inspect --offline` with `--from/--to`, against a stand-in RESP server, 13 of 13 assertions; `go vet ./internal/blackbox` clean; dataset determinism test.
- Not verified: any real Redis, Valkey, Garnet, MongoDB, SQL Server or IIS. The `--provider binary` path has not been run. The Windows trust path for Redis is bypassed. The harness covers the Redis group and the time-window flag of the offline reader only; MCP and the app's own time-window parity are not exercised here. Mongo, SQL, IIS and workflow providers are planned, not built. No BACKLOG item changes state in this PR.
