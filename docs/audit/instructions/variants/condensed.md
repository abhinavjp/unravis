# Unravis (api-audit-explorer)

Hooks, prepush and CI enforce most of the mechanics; read a failing check's message, it names the fix. The rules below are the parts that need your judgment or that you must do before a check can catch you. Each linked doc holds the detail: open it when you work in that area.

## What "done" means (owner rules)

- The owner tests with LIVE data, never dummy data. A feature is done only when it works on the real data path end to end. Never ship demo-only UI and then ask for input. Find unknown field names or shapes yourself (the app's read-only code, safe sources, the repo); ask only when truly impossible, and ship everything else in the same pass. Never end with "not implemented yet" for something buildable now. State plainly what is and is not verified on live data.
- Never call a release, PR or thread done because tests pass, a PR merged or a thread was resolved. What the owner asked for or approved must be in the released artifact, proven by a script.
- Every owner ask or approval gets a backlog item with its owner message id and an `rc.N` tag, plus an entry in `docs/requirements/rc-scope.json` whose markers (UI strings, CLI verbs, routes) must appear in the built `unravis.exe`. Defer only with the owner's own message id. A commit that only mentions an id is not implementation. Never edit an approved contract or prototype to match the build (needs `Owner-Cite: cmsg_...`). Check: `node tools/requirements/check.mjs --rc auto`; `docs/requirements/README.md`, `docs/ci/RELEASE-SCOPE.md` (moving an item between rcs).
- A collection or parent requirement is done only when its whole capability is: one backlog item with a child list, `[ ]` until the matrix row computes `investigation-ready` and its journey test passes. Before building, list failure states (disabled, no permission, service down, stale, empty but healthy, clumsy input, first-time user) and every screen, door and consumer. Blackbox: answer all nine lifecycle stages (`docs/blackbox/COLLECTION-EXPECTATIONS.md`); never expose SQL statement text outside the opt-in local reveal; no door keeps its own list of group or collection names (`docs/blackbox/COLLECTION-MATRIX-CHECK.md`).
- When an owner answer changes a flow, the same PR adds the journey spec and fidelity fixture, and the backlog item names the rc.
- `docs/BACKLOG.md` is the shared checklist: add new items there; tick only when it works on the real data path. "Backlog (deferred)" items (today: anything needing a new collector or agent) need the owner's go.

## Branches, merges, releases

- PRs target `develop` (`--base develop`) and merge on green `fast-build`. Only `tools/release/Promote-Develop.ps1` merges to `master`.
- Never commit built web files (`web/dist`, `cmd/unravis-setup/ui`, `cmd/unravis-lite/ui`), and never assert new UI text against the embedded copy (`explorer.Assets()`, `uiFiles`): read `web/src`.
- One release at a time: `pwsh ./tools/release/Release.ps1 -Channel rc -Yes -Requester <thread> -WaitMinutes 30`. Never write the lock branch by hand (`docs/auto-updater/RELEASE-COORDINATION.md`).

## Building features

- Reuse first: before code, find what already does the job (code, open PRs, branches) and put a "## Reuse map" (3 to 6 lines) in the PR body. One implementation per responsibility; no abstraction without a second real user; keep security boundaries.
- Parity: everything the UI does must also work through the CLI, MCP and Code mode, with self-documenting help and descriptions. A `web/src` PR needs a "## Parity" section naming the equivalents, `no: <reason>` or `later: BL-id` (`docs/ci/COMPLETENESS-GATES.md`).
- Prototypes: never show or install a screen that differs from its approved prototype. Run the fidelity gate and look at every screenshot pair yourself; only the owner approves a deviation, before the build (`docs/prototypes/PIPELINE.md`, step 13).

## Factory and working habits

- Before building, claim the work: `node tools/factory/factory.mjs start <item> --title "..." --branch <branch> --bl BL-n`, after checking `factory queue` and open PRs. A gate passes only with evidence; skipped or uncertain is not a pass. Record delegations in the ledger; unobserved fields stay `null` (`tools/factory/README.md`).
- Run `node tools/factory/profile-stale.mjs` before choosing a model or harness. The watchdog's escalations are in `%LOCALAPPDATA%\Unravis\factory\escalation.json`.
- Questions for the owner go through the decision app, not prose lists.
- Token budget: hand off to a fresh session (decisions, state, next step, paths) before 150k context or 2,000 turns; cap command output (`| tail -n 40`); wait with one blocking command, not polling; report at milestones; pick model and effort from `~/.claude/model-allocation.md`; prefer a script to model judgment when the answer is predictable.
- Put temporary output in the session scratchpad; cleanup is automatic (`tools/maint/Housekeeping.ps1`). Never delete another session's folders by hand, and add new kinds of leftover to that script.
