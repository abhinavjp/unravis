# REACH-8 notes

## Goal
Each journey in docs/prototypes/REAL-BUILD-JOURNEYS.md becomes one Playwright spec that starts at home and follows the click path,
runnable against the installed build of an rc. Journeys that are not reachable today are skipped tests whose title names the backlog id.

## Current behaviour (read from the code, 2026-12-17)
- The e2e harness (tools/e2e) starts an exe with `--demo` (support/launcher.ts); `run-e2e.ps1 -Exe <path>` sets UNRAVIS_EXE. That is the
  existing way to point the suite at an installed build (C:\Program Files\Unravis\unravis.exe or %LOCALAPPDATA%\Programs\Unravis\unravis.exe,
  internal/setup/layout.go DefaultLocation + AppExeName). No other "installed build" harness exists; RC-CADENCE runs journeys by a reviewer.
- The nightly Linux run (nightly-e2e.yml) runs every file in tools/e2e/specs and fails above 31 skipped tests (--max-skipped 31) and on any
  failure not in e2e-linux-known-failures.txt. Journey specs carry several skipped tests and cannot be run here, so they live in their own
  folder tools/e2e/journeys with playwright.journeys.config.ts (same pattern as playwright.archive.config.ts and run-e2e.ps1 -Archive).
- Header: below 1100 px every drawer sits in the More menu (AppHeader.svelte). Add files, Export and "This case" are in it only on the
  analysis screen (app.screen === 'running'); the start screen has Blackbox, Servers, AI access, Updates, What's new, Glossary, Lock.
- Labels that differ from the journeys file today: "Home" is "All cases"; "Case home" is "This case"; "New case" is "Create a new case";
  "Archive" is "Save case file"; "Archived cases" is "Saved cases"; "Install and Start" is "Place on this PC"; "Get recordings" and "Land"
  do not exist (the Servers wizard says "See what they have" and "Copy"); Check connection exists in the Blackbox drawer row
  ("More about this recorder" > Connections), BBCHK-3 still open; Run analysis lives on the analysis screen (case page > Open the analysis).
- Not built (no label in web/src): Open evidence (BL-349), Audit log > Check (BL-834), Settings changes (BL-698), Connect an AI guide
  (BL-CONNAI-3), the SQL flow-continuity collector step (BBCK-10).
- Demo facts probed on a scratch build (Linux): a master key can be set, locked and unlocked in the demo; restore-in-place works with no master
  key; Servers answer 503 "not available in this build" in demo mode (cmd/audit-explorer/servers.go wireServers).

## Acceptance
- One spec per journey: tools/e2e/journeys/reach-journey-NN.spec.ts, every test title "REACH-8: journey N, ...".
- Starts at home (support/journeys.ts startAtHome), clicks by role and visible label through More.
- NOT REACHED and live-only parts are test.skip with the backlog id in the title.
- Static guard tools/ci/check-real-build-journeys.mjs: a journey without a spec, a spec for a journey that is not in the file, a title without
  REACH-8 and its own number, a skip with no backlog id (or an id not in BACKLOG.md), a State id missing from the spec, all fail.
  Test: tools/ci/test-real-build-journeys.mjs (fixtures + the real repo), hooked in tools/ci/tool-tests.txt.

## Failure states
- More button label carries extra words ("More: a panel is open", "More, 2 theories in the ledger"): matched by prefix.
- Servers 503 in demo, wrong master key 401, locked cases 423: allowed per test with a reason.
- Archive folder check is Windows-only: the save-case-file step skips off Windows (as KEY-07 does).

## Reuse map
- tools/e2e/support/fixtures.ts (demo per file, page on the token) and launcher.ts (UNRAVIS_EXE): reused unchanged; -Exe is the installed-build switch.
- tools/e2e/support/ui.ts goHome/openCase/filesTile and bbStatus.ts recorderMore/openStatus/openArea: reused for the start and the Blackbox drawer.
- playwright.archive.config.ts + run-e2e.ps1 -Archive: same pattern for playwright.journeys.config.ts + run-e2e.ps1 -Journeys.
- tools/ci/check-backlog-reach.mjs + test-backlog-reach.mjs: same shape (pure function + CLI, self-test plus the real repo) for the guard.
- New and reusable: support/journeys.ts (startAtHome, fromMore, backHome) for any later journey spec.
