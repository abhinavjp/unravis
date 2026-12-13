# Blackbox recorder reliability: what was proved, what was not (final, 13 Dec 2026)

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
| Hosted proof of the Ask-Windows fixes | Scenarios R20-R27 run the real fix handler (the app's own route, guard, elevation call, audit line) on a hosted windows-2022 VM with a non-interactive approval stub: start-recorder, update-recorder, apply-settings, enable-sql, repair-service, repair-sql-service, a declined prompt with its 30 s cooldown, and a changed program refused before any prompt. It found and fixed one real bug (a stopped and disabled service was reported as plain stopped, BL-1112 / FM-047). | [#978](https://github.com/abhinavjp/unravis/pull/978) (merged) |
| Status says what to do next | `unravis-blackbox status` ends with a Next line (and a `next` field in --json) when the recorder is stopped or not installed. Two harness scenarios (R07, R14) were wrong checks and were corrected, not the product. | [#979](https://github.com/abhinavjp/unravis/pull/979) (merged) |
| Doctor plan in the doors | The doctor answer in the CLI, MCP and Code Mode lists, read-only, which fixes the app could run after the person approves the Windows prompt. No door can run a fix. A shared fixture keeps the Go and web mappings equal. | [#980](https://github.com/abhinavjp/unravis/pull/980) (merged) |

## 2. PROVED (with evidence)

1. **The incident reproduces on a clean machine and is now measured.** Harness run [48839970949](https://github.com/abhinavjp/unravis/actions/runs/48839970949) (hosted windows-2022, artifact `blackbox-reliability-evidence`): scenario R13 reproduces the incident sentence for the SQL command (FM-009), and R12 reproduces the non-admin case where the real reason is not named (FM-003). Both are recorded as named known gaps, so a future fix flips them to must-pass.
2. **Recovery from a deleted recording folder works on a real install.** Same run, R03: folder recreated, sampling resumed in 15.2 s, a note is visible in the recording. The same scenario before PR 932 was a reproduced known gap (FM-040) in run [48824798082](https://github.com/abhinavjp/unravis/actions/runs/48824798082).
3. **The real distributed product installs, records, upgrades, stops and removes cleanly on a clean machine.** Same run: R00, R01, R02, R05, R06, R08, R10, R11, R15, R17 pass (11 pass in all with R03; 6 known gaps; 2 skipped by design).
4. **The harness is trustworthy as a gate.** Its first hosted runs exposed harness defects of its own (fixed before the green run). Each scenario has an expectation (`pass`, `known-gap:FM-nnn`, `skip-ok`); an unexpected result fails the job.
5. **Independent adversarial review found real defects in every slice, all fixed with tests that fail when the fix is reverted** (I checked by removing the production line in the cases marked mutation): doctor (two rounds), folder repair (6 defects; mutation-checked), setup SQL (two rounds), doctor doors (7), settings fallback (5; the fallback-skip guard was mutation-checked). Examples that mattered: a deleted folder left manifest entries for files that were gone; a stop timeout left the SQL service off; uninstall's fix text named a program uninstall deletes; the AI tool could have passed account names; a stale last-known-good copy could undo a loopback bind or be overwritten by a config that never ran.
6. **Local verification of each slice:** build for Windows and Linux, `go vet`, gofmt, `golangci-lint` with 0 issues, and the full tests of every touched package (for example `internal/setup` 217 s, `internal/blackbox` 113 s) all pass; the required GitHub check `fast-build` was green on the head commit of each merged PR (links in each PR body).

7. **The Ask-Windows fixes run end to end on a real VM through the shipped code path.** Hosted run [49102915940](https://github.com/abhinavjp/unravis/actions/runs/49102915940): R20 start-recorder (stopped service now Running, samples advancing), R21 repair-service then start-recorder, R22 update-recorder (program hash equals the new build), R23 apply-settings (port changed and listening), R24 declined prompt (outcome cancelled, nothing changed, repeat refused as cooldown, no done audit line) for start-recorder and repair-service, R25 changed program (outcome failed, reason helper-changed, zero prompts, nothing changed; matching pin then runs) and R26/R27 enable-sql and repair-sql-service on a runner without SQL Server. The prompt itself is replaced by a stub that approves or declines; the handler, guard, answer file and audit are the shipped ones.
8. **Hosted gaps closed:** run [49102918536](https://github.com/abhinavjp/unravis/actions/runs/49102918536): R05b (Next line), R07 (not-installed plus install hint) and R14 (setup-sql named) pass and are must-pass now.
9. **Independent reviews of the new work:** an Opus security review of the elevation seam (a test-only build tag, not compiled by any release path; no HIGH or MEDIUM) and a fresh Sonnet review of the doctor change and scenarios (2 HIGH and 4 MEDIUM, all fixed before merge). Reviewers' LOW notes: the seam's mutex only guards writes (the value is set before the server starts); a declined prompt never fires the waiting-for-Windows observer, so R24 cannot prove that screen state clears.

## 3. UNVERIFIED (not run; do not assume)

- **A real UAC prompt.** The hosted harness replaces the prompt with an approval stub; the real Windows consent dialog, a person clicking Yes or No, and the elevated process it starts were not exercised. (Declined and approved paths are proved against the stub only.)
- **A real SQL Server.** R26 and R27 ran on a runner with no SQL Server. The grant, the login check, a real SQL reader connection and the SQL restart behaviour are covered by fakes and by the service manager only.
- **A reboot** of a machine with the recorder installed (a hosted job cannot reboot mid-run); automatic start after boot and the restart delays under a real crash are not proved (the delays are read back with sc qfailure, not triggered).
- **A real clean install** from the shipped installer on a machine nobody has touched, run by a person (the hosted VM is clean but is not the owner's machine, and the installer there is the harness's build).
- The elevated doctor on a real clean install (the harness ran its building blocks and the fix handler, not the whole elevated check).
- A real dead network share or a hung Windows service manager (timeouts are tested with fakes).
- Whether a moved-in program keeps its SQL service account's read entries on a real machine after upgrade (unit-tested only).
- Uninstall does not take back the SQL service account's read entries (BL-1105; the setup package cannot name the grant type).
- The doctor doors against a real installed recorder through the running app (tests use fakes; the doctor itself ran on the real recorder).
- Clock jumps and a folder whose permissions change while recording.
- Remote servers: nothing was run on any server; the Salt verb `blackbox.doctor` is not built. UK-01 and every other server were never touched.
- Developer builds have no helper pin, so an unsigned helper is accepted there (release builds fail without the pin: `build.ps1 -Release`, `release.yml`). The hosted proof of the pin guard (R25) used an explicit pin, the same one a release build embeds.

## 4. COULD STILL FAIL (known gaps, each with a harness scenario or backlog item)

| Gap | Catalogue | State |
|---|---|---|
| A service marked for deletion while still running is not flagged (Windows keeps it until it stops) | FM-014 | Open. R07 now proves the case after the service is gone. |
| After a clean stop the recorder stays off until a person starts it; status now says how, but there is no alert | FM-013 | Open by design; BL-1103 follows up |
| SQL reader turns itself off for good after 10 connect failures (no automatic re-arm) | FM-007 | The enable-sql sentence is right (R14 passes); the reader retry part is BL-1104 |
| install-sql / enable-sql / remove-sql refusal wording | FM-003, FM-009 | Fixed in rc.90 (PR 941), R12 and R13 prove it; not touched here |
| No release check installs the SQL service for real | FM-046 | BL-1102 makes the harness a release check once the shard-timeout problem is solved |
| Windows CI shards that hold `internal/setup` and `internal/blackbox` hit the 8-minute job limit and are cancelled | CI | Reported to the CI owner; shard balance, not a test failure |
| The web shows the `settings-fallback` and repair notes with a generic title | UI | BL-1101 and a label item, both need the prototype pipeline |
| Doctor does not report "running on last-known-good settings" | doctor | BL-1104 |
| Doctor quiet re-check and SQL port candidates are not exposed to the CLI, MCP or Code Mode (only the plan is) | doors | BL-1107 stays open |
| A declined prompt does not clear the app's "waiting for Windows" state in a way the harness can prove | UI | The harness decline path returns before the observer fires; needs a real-prompt test |
| BL-1111 and BL-1112 carry hosted proof but are not ticked: the feature-group gate blocks ticking while the blackbox-reliability group is partly merged (BL-1102 to BL-1106 open) | process | Tick when the group completes |

## 5. State at the time of writing (13 Dec 2026)

- Earlier slices (928 to 939, 943, 945, 950, 955, 960, 977) are merged into `develop`; this report's section 1 lists them.
- Merged on 13 Dec: [978](https://github.com/abhinavjp/unravis/pull/978) (hosted proof of the consent-run fixes and the stopped-and-disabled doctor fix) and [979](https://github.com/abhinavjp/unravis/pull/979) (status Next line; R05b, R07, R14 must-pass). [980](https://github.com/abhinavjp/unravis/pull/980) (the doctor plan in the CLI, MCP and Code Mode doors; BL-1107 stays open for the quiet re-check and SQL port candidates).
- The hosted harness now has scenarios R00 to R27; the expectation list (`tools/blackbox-reliability/expectations.json`) has no known gap left for R05b, R07, R14 or R20 to R27. R09 is skipped by design (no SQL Server on the runner). The `local/*` checks on every PR fail on the runner's Go toolchain mismatch (needs go 1.27.5, found 1.27.4); they are not caused by these PRs.
- Not touched on purpose: rc.90 files and the R13 expectations (the rc.90 thread owns them), the SQL grant by the person's own Windows login (parked), and the protected SQL refusal wording.

## 6. How to reproduce the proof

`gh run download <run id> -n blackbox-reliability-evidence` gives one folder per scenario (command log, service state, ACLs, events, status, SQL status) and `results.json`. Re-run: GitHub Actions, workflow `blackbox-reliability` (windows-2022 only; it refuses any other machine). Never run the harness on a real PC.

## 7. For the Salt owner: how the doctor is called through Salt

The Salt read verb `blackbox.doctor` is not built (the Salt tool is not in `develop` yet). Everything it needs already exists:

- Command to run on the target (Windows, read-only, safe without elevation): `unravis-blackbox.exe doctor --json` (the installed recorder's own exe; use the path from the install, not a guessed one).
- It reads only; it never writes, starts, stops or changes anything. Without administrator rights it reports the admin-only checks as skipped, never as passed.
- Output: one JSON document on stdout (`version`, `at`, `verdict`, `elevated`, and `checks[]` with `id`, `state`, `reason`, `say`, `fix[]`, `facts`). Exit code 0 means ok; 1 means degraded or failing (still valid output, do not treat it as a command failure).
- Safety: cap the output at 128 KiB, run with a 10-15 s timeout, strip control characters, and show only `say` and `fix` (the closed catalogue sentences) to AI hosts; `facts` may name accounts or paths and stays local. The app already does exactly this in `internal/blackbox/program_doctor.go` and `internal/server/blackbox_doctor.go`: model the verb on them and on the existing read verb for the SQL status (`blackbox.sqlstatus`).
- Not for remote writes: no fix is run by the verb. Fix steps are text for a person to run after their own approval.
