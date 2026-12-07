# Factory board: build plan (after nachi approves the prototype)

Goal: one simple local page where nachi sees how the autonomous factory is really running. Real data only.

## What gets built

| Piece | What | Data it reads (read-only) |
|---|---|---|
| `tools/factory/board/collect.mjs` | the collector: `capture.mjs` of the prototype turned into a library, one function `collect()` returning the same JSON shape as `capture/snapshot.json`; each source has its own "could not read" result (never a guessed value) | `.forge/*/state.json`, `docs/factory/ledger.jsonl` and `%LOCALAPPDATA%\Unravis\factory\*`, both Runner Hubs (GET only), `gh` (PRs, workflow runs) |
| `tools/factory/board/serve.mjs` | serves the page on `127.0.0.1` only, refreshes the data every 60 s, no writes, no credentials in the page | collector |
| `tools/factory/board/board.mjs` | the CLI twin: `node tools/factory/board/board.mjs` prints the same verdict, groups, speed lines and by-hand list as text; `--json` prints the snapshot; `--open` starts the page and opens it | collector |
| page | the prototype's `src/` unchanged in layout; `window.__SNAPSHOT__` replaced by a fetch of `/snapshot.json` | |
| tests | collector shape test against a fixture, group classification test, an e2e that opens the page from a fixture, and the build-fidelity gate against this prototype | |

## Rules it follows

- Implementation only through delegate and hub-delegate on nachi's PC, Sonnet, mind the usage pacing (5 h at 84%, week at 96% on 2026-12-07).
- After the build: contract in `docs/prototypes/contracts/factory-board.md`, the build-fidelity gate, then it is shown to nachi.
- Not part of the Unravis app, so the UI-parity rule gets a reason: it is a developer tool for the factory. The CLI twin exists; an MCP read tool is a later add (`factory_board` returning the snapshot) if nachi wants threads to read it.

## Honest limits, kept on the page

- The watchdog sees only sessions on this PC; cloud threads are not visible.
- Gate speeds come from GitHub runs (median and slowest tenth of the last 30); the local pre-push time is not recorded anywhere yet, so it is not shown.
- "By hand" counts come from how each gate was recorded. A gate recorded by hand and a gate written afterwards from prose look the same to the factory.

## v2: groups by who acts, and the way back to Claude

The page has three lanes: **Needs you**, **Claude can do now**, **Running now**; the old detail (work items by stage, health, tool or by hand) sits in tabs below. Every button is built from a real item.

### Two button kinds

| Kind | Used for | What a click does |
|---|---|---|
| **Run** (outlined) | safe factory tool commands: `factory.mjs advance`, `sync.mjs --ci`, `factory.mjs next` | the side panel lists the exact commands; "Run now" runs them at once on this PC, shows the output and logs the run |
| **Ask Claude** (filled) | work that needs judgment: accept hub jobs, find why a check failed, find why the PR check is slow, prepare a live test, anything typed in the header box | the side panel shows the request text Claude will get (editable), the usage guard, then "Send to Claude" writes a request file |

### The request channel (decisions, nachi can change any)

1. A request is one JSON file in `%LOCALAPPDATA%\Unravis\factory\requests\req-<date>-<nnn>.json` (not in the repo). Fields: `id`, `kind`, `title`, `prompt`, `context` (item slug, snapshot time), `createdAt`, `status`, `result`.
2. `status` is one of `waiting` (usage at or above 95%), `queued`, `working`, `needs` (Claude asked something, answer stored in the file), `done`, `failed`. The page shows exactly these words everywhere.
3. A small dispatcher on this PC (`tools/factory/board/dispatch.mjs`, started by the same scheduled task as the watchdog) picks the oldest `queued` request and starts one Claude session on this PC with the request prompt, model Sonnet, never Opus, never the cloud (project rule). It writes `working`, then `done`, `failed` or `needs`. At 95% usage or more it leaves the request `waiting` and retries after the reset.
4. The page reads the request files; no credentials in the page, the server listens on 127.0.0.1 only. The only write the page can do is "create a request file" and "cancel a queued request".
5. Same from a terminal: `node tools/factory/board/board.mjs ask "<text>" [--item <slug>]`, `board.mjs requests` (list), `board.mjs cancel <id>`, `board.mjs run <action>`. `--json` on each.
6. Every Run and every request shows under Running now, with its command or prompt, so nothing is hidden.

### Added tests

Request file shape and state transitions; dispatcher picks oldest queued, skips while usage is high, never starts a second session while one works; the action list is derived from a fixture snapshot (counts match); the page e2e sends a request from the panel and sees it queued; the build-fidelity gate against this prototype.

### Not in this prototype

No request is really sent and no command is run. The "Answer 1 / Answer 2" buttons and the result areas are layout previews; real text comes from Claude. The "Preview only" row in the panel exists only in the prototype.

## v3: control centre (prototype only until nachi approves)

Spec: `docs/factory/vision/SPEC.md` sections 2.4, 2.5, 3 and 6; brief: `docs/factory/vision/PROTOTYPE-BRIEF.md`.

- Top strip: one derived sentence (healthy, needs attention, degraded, first run) and four vitals (Needs you, Moving, Stuck, Efficiency), each opening the zone that explains it.
- Three zones: Your desk (answers, approvals, live checks, "Tell the factory"), Factory floor (stage strip, Running now, Handled 24 h, Can be handled now), Proof (SPEC section 3 rows with today, target, source, age).
- Item story drawer from any row: stages, gates and evidence, PR, delegated jobs, failure reason or "not recorded", what happens next, buttons.
- Detail tabs: Work items, Jobs, Evidence, Health, Usage, Activity.
- Buttons follow SPEC 6.3: Run (auto, outlined), Ask Claude (filled, shows the exact request first), Answer (opens the decision round page), Approve, Tell the factory. One request vocabulary: Waiting for usage, Queued, Working, Needs you, Done, Failed.
- Build notes: the real page reads the planner's actions (SPEC 2.4) instead of the prototype's `build()`; "Preview a state" is removed; `Handled` counts come from the conductor log; CLI twin `factory.mjs board|actions|ask|answer` and the read-only MCP tool `factory_board` return the same snapshot.
