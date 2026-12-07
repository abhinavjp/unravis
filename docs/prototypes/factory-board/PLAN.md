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
