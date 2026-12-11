# Blackbox recorder reliability: what was proved, what was not (11 Dec 2026)

Owner order (nachi, 11 Dec 2026 14:03 UTC): make the Blackbox recorder far harder to break; find the whole category of failures behind the incident (SQL could not be set up because a required service was never installed), not only the incident; prove it on a clean machine; never manufacture confidence.

This report says only what was run. Every claim has a link or a test name. Anything not run is under UNVERIFIED. Nothing here touched UK-01 or any other server, and the live `UnravisBlackbox` / `UnravisBlackboxSql` services on nachi's PC were never changed.

## 1. What was built (all merged into `develop` unless marked)

| Slice | What it gives a person | PR |
|---|---|---|
| Catalogue | 44 failure modes (installation, dependencies, services, permissions, settings, upgrade, restart, crash, recovery), each with detection, recovery, surface and a proof line; explorer page with filters | [#928](https://github.com/abhinavjp/unravis/pull/928) |
| Doctor | `unravis-blackbox doctor [--json]`: 12 read-only checks (elevation, host service, recording, settings, SQL service / reader / port / install record, Mongo, Redis, program-folder rights, leftovers) that name the real reason and the ordered fix steps. Never changes anything. | [#930](https://github.com/abhinavjp/unravis/pull/930), [#933](https://github.com/abhinavjp/unravis/pull/933) |
| Recording self-repair | The recorder notices a deleted recording folder, manifest or open hour file while running, rebuilds them, drops entries for files that are gone, and records one throttled note | [#932](https://github.com/abhinavjp/unravis/pull/932) |
| Setup knows the SQL service | Upgrade stops, re-grants and restarts it only if it was running; uninstall removes it (also when the host service or settings are gone); elevation check counts it; every fix text names a command that still exists | [#931](https://github.com/abhinavjp/unravis/pull/931) |
| Doctor doors | App route `GET /api/blackbox/this-pc/doctor`, CLI `unravis blackbox doctor`, MCP tool `blackbox_doctor`, Code Mode binding. AI hosts get only the doctor's closed-catalogue sentences (no account names, paths or raw error text). No UI yet. | [#934](https://github.com/abhinavjp/unravis/pull/934) (merged) |
| Settings last-known-good | A damaged `blackbox.json` no longer ends recording: the service starts from the last settings that ran healthy (or the previous copy), listens on this PC only, and records a visible note | [#935](https://github.com/abhinavjp/unravis/pull/935) (merged) |
| Clean-machine break-it harness | GitHub-hosted `windows-2022` workflow `blackbox-reliability` that installs the real distributed recorder, then breaks it 19 ways and records evidence. Refuses to run anywhere else. | [#929](https://github.com/abhinavjp/unravis/pull/929) (merged) |

## 2. PROVED (with evidence)

1. **The incident reproduces on a clean machine and is now measured.** Harness run [48839970949](https://github.com/abhinavjp/unravis/actions/runs/48839970949) (hosted windows-2022, artifact `blackbox-reliability-evidence`): scenario R13 reproduces the incident sentence for the SQL command (FM-009), and R12 reproduces the non-admin case where the real reason is not named (FM-003). Both are recorded as named known gaps, so a future fix flips them to must-pass.
2. **Recovery from a deleted recording folder works on a real install.** Same run, R03: folder recreated, sampling resumed in 15.2 s, a note is visible in the recording. The same scenario before PR 932 was a reproduced known gap (FM-040) in run [48824798082](https://github.com/abhinavjp/unravis/actions/runs/48824798082).
3. **The real distributed product installs, records, upgrades, stops and removes cleanly on a clean machine.** Same run: R00, R01, R02, R05, R06, R08, R10, R11, R15, R17 pass (11 pass in all with R03; 6 known gaps; 2 skipped by design).
4. **The harness is trustworthy as a gate.** Its first hosted runs exposed harness defects of its own (fixed before the green run). Each scenario has an expectation (`pass`, `known-gap:FM-nnn`, `skip-ok`); an unexpected result fails the job.
5. **Independent adversarial review found real defects in every slice, all fixed with tests that fail when the fix is reverted** (I checked by removing the production line in the cases marked mutation): doctor (two rounds), folder repair (6 defects; mutation-checked), setup SQL (two rounds), doctor doors (7), settings fallback (5; the fallback-skip guard was mutation-checked). Examples that mattered: a deleted folder left manifest entries for files that were gone; a stop timeout left the SQL service off; uninstall's fix text named a program uninstall deletes; the AI tool could have passed account names; a stale last-known-good copy could undo a loopback bind or be overwritten by a config that never ran.
6. **Local verification of each slice:** build for Windows and Linux, `go vet`, gofmt, `golangci-lint` with 0 issues, and the full tests of every touched package (for example `internal/setup` 217 s, `internal/blackbox` 113 s) all pass; the required GitHub check `fast-build` was green on the head commit of each merged PR (links in each PR body).

## 3. UNVERIFIED (not run; do not assume)

- A reboot of a machine with the recorder installed (hosted runner cannot reboot mid-job).
- A real SQL Server on the harness (R09, R16 skipped by design): the SQL service install, grant and enable path is tested with fakes and on the real service manager only for "service not installed" shapes.
- The elevated doctor on a real clean install (the harness ran the doctor's building blocks, not the elevated whole).
- A real dead network share or a hung Windows service manager (timeouts are tested with fakes).
- Whether a moved-in program keeps its SQL service account's read entries on a real machine after upgrade (grant restore is unit-tested).
- Uninstall does not yet take back the SQL service account's read entries (BL-1105; known gap, the setup package cannot name the grant type).
- The doctor doors against a real installed recorder through the running app (tests use fakes and the unit contract; the doctor itself was run on the real recorder).
- Clock jumps and a folder whose permissions change (not deleted) while recording.
- R07 and R14 scenarios only partly execute their breakage on the hosted runner.
- Remote servers: nothing was run on any server; the Salt verb for the doctor (`blackbox.doctor`) is not built.

## 4. COULD STILL FAIL (known gaps, each with a harness scenario or backlog item)

| Gap | Catalogue | State |
|---|---|---|
| Corrupt or missing `blackbox.json` at start stops recording | FM-032 | Fixed in PR 935 (harness R04 flips to must-pass after it merges) |
| install-sql / enable-sql / remove-sql read the admin-only settings before checking admin, so a non-admin sees the generic sentence; distinct sentence per refusal missing | FM-009, FM-003 | BL-1103, waits for rc.90 (it owns the refusal wording); R12 / R13 reproduce it |
| enable-sql says "running" while the SQL service can exit at once (no post-start health check) | FM-013 | BL-1103; R05b |
| SQL reader turns itself off for good after 10 connect failures; no automatic re-arm | FM-007 | BL-1104; R14 |
| `sc delete` while running: status names the missing service but does not say to install | FM-014 | R07 |
| No release check installs the SQL service for real | catalogue | BL-1102 makes the harness a release check once the shard-timeout problem is solved |
| Windows CI shards that hold `internal/setup` and `internal/blackbox` hit the 8-minute job limit and are cancelled (seen on 929, 931, 933, 934) | CI | Reported to the CI owner; this is a shard-balance problem, not a test failure |
| The web shows the new `settings-fallback` and repair notes with a generic title; the status screen has no doctor view | UI | BL-1101 and a label item, both need the prototype pipeline |
| Doctor does not yet report "running on last-known-good settings" | doctor | BL-1104 |

## 5. State at the time of writing (11 Dec 2026, 19:50 UTC)

- Merged into `develop`: 928, 930, 931, 932, 933, 934 (doctor doors, 9e6d95508), 929 (clean-machine harness, 766288d3c; merged from the cloud by mistake, the merger shown on GitHub is not abhinavjp), 935 (settings last-known-good, 0e126ac2a; run [48855231538](https://github.com/abhinavjp/unravis/actions/runs/48855231538)), 938 (enable-sql health check on every enable path; SQL reader keeps retrying connection trouble; 98ca6ba7b; run [48855829458](https://github.com/abhinavjp/unravis/actions/runs/48855829458), hosted harness run [48855829447](https://github.com/abhinavjp/unravis/actions/runs/48855829447) with no regressions).
- Merged: [939](https://github.com/abhinavjp/unravis/pull/939) (harness R04 must pass; ae3b0fc12). The first hosted run [48856880728](https://github.com/abhinavjp/unravis/actions/runs/48856880728) failed R04 for a real reason: the service had restarted 80 s before the corruption, so no last-known-good copy existed yet (written only after 90 s of healthy running, on purpose) and the service stopped with exit 1. The scenario now waits for the copy first and reports a missing copy as a product defect. Second hosted run [48860061501](https://github.com/abhinavjp/unravis/actions/runs/48860061501): R04 passes (copy present, recording kept, one settings-fallback note in the recording).
- A real defect found by CI on 935: the host test rig could not start the recorder on Linux (default Windows log folders are refused there), which made one test hang the Linux shard for 8 minutes on four attempts. Fixed (rig starts on Linux, a stuck tick now fails in 30 s with the recorder's own error); the shard timeouts were not shard weight there. Windows shards remain close to the 8-minute limit (one finished in 7 min 57 s): reported to the CI owner.
- Honest consequence of the 90 s rule: a damaged settings file within the first 90 s of healthy running after an install or restart still stops the recorder (no copy exists yet). The catalogue keeps this as open work.
- Built and waiting for owner approval before any real UI: the doctor screen prototype (BL-1101); the journey version (in the app, all entry points) is in progress.
- Release gate recommendation: do not ship an rc without 935 and 938; make `blackbox-reliability` a pre-promote check (BL-1102).

## 6. How to reproduce the proof

`gh run download <run id> -n blackbox-reliability-evidence` gives one folder per scenario (command log, service state, ACLs, events, status, SQL status) and `results.json`. Re-run: GitHub Actions, workflow `blackbox-reliability` (windows-2022 only; it refuses any other machine). Never run the harness on a real PC.

## 7. For the Salt owner: how the doctor is called through Salt

The Salt read verb `blackbox.doctor` is not built (the Salt tool is not in `develop` yet). Everything it needs already exists:

- Command to run on the target (Windows, read-only, safe without elevation): `unravis-blackbox.exe doctor --json` (the installed recorder's own exe; use the path from the install, not a guessed one).
- It reads only; it never writes, starts, stops or changes anything. Without administrator rights it reports the admin-only checks as skipped, never as passed.
- Output: one JSON document on stdout (`version`, `at`, `verdict`, `elevated`, and `checks[]` with `id`, `state`, `reason`, `say`, `fix[]`, `facts`). Exit code 0 means ok; 1 means degraded or failing (still valid output, do not treat it as a command failure).
- Safety: cap the output at 128 KiB, run with a 10-15 s timeout, strip control characters, and show only `say` and `fix` (the closed catalogue sentences) to AI hosts; `facts` may name accounts or paths and stays local. The app already does exactly this in `internal/blackbox/program_doctor.go` and `internal/server/blackbox_doctor.go`: model the verb on them and on the existing read verb for the SQL status (`blackbox.sqlstatus`).
- Not for remote writes: no fix is run by the verb. Fix steps are text for a person to run after their own approval.
