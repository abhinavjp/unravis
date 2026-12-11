## Goal
Problem: nachi cannot see how the autonomous factory is really running, and the first prototype (v1) mixed everything on one screen and had no way to get Claude to act from it.
Outcome: one simple local page with clearly separated groups (what needs nachi, what Claude can do now, what is running, the pipeline by stage, health, tool or by hand), and buttons that hand work to Claude (or run a safe factory command) right where the need appears.
Done when: nachi approves a prototype that shows (1) the groups clearly apart, (2) a button next to every item Claude could act on, and (3) what he sees after a click, from "sent" to "Claude's result". Real data only, then the build and the fidelity gate.
Not in scope: running the factory's stages differently, new collectors or agents beyond the request channel, any action that deletes data, Opus or cloud work.

Source: nachi, project thread 2026-12-07 16:26 UTC (feedback on v1): "Need clear bifurcation of things. And back connection to the Claude. So relevant buttons whose click will get claude to do things and like where needed claude can be used easily." He suggested forge-discover.

## Prototype assessment
Recommended: a multi-step journey (click, preview of what is sent, queued, working, result or needs-you) with competing layouts for grouping, and ambiguous state transitions after a click.
Held for the prototype:
- How the groups are split (by who must act, or by stage).
- What a click shows before and after sending.

## Evidence (read 2026-12-07)
- v1 prototype and its two goldfish reviews: `docs/prototypes/factory-board/`, `docs/prototypes/reviews/factory-board-r1.md`, `-r2.md`. Findings that still apply: commands without a button lost the reader; "Why it failed" has no reason because the factory stores only the commit; 7 items finished and nobody moved them on; 3 merged PRs without CI green recorded; 17 of 29 hub jobs not accepted.
- Real factory commands that already do the deterministic steps: `factory.mjs advance|unblock|next`, `sync.mjs <item> --ci|--prepush|--completeness|--fidelity`, `ledger-hub.mjs <job> --outcome accepted` (tools/factory/README.md).
- A way to reach Claude from the PC exists in three forms: `claude -p` headless on the PC (subscription login; the older API-key credit expired 3 Dec 2026 per memory, so not relied on), the Runner Hubs for delegated Sonnet jobs (`hub-delegate`), and a new Claude Code or Desktop session. None is a "queue a request" feature today. Claude usage is 84% (5 h) and 96% (week) on 2026-12-07, so a request must be able to wait.
- Unreadable or not found: no existing request queue; the Desktop app's deep link for starting a session with a prefilled prompt was not found. Effect: the prototype shows a request file plus a PC-side dispatcher, and a copy-prompt fallback.

## Open human decisions (author took the default, nachi can change)
1. Safe factory commands (record CI green, advance, unblock, accept a hub job): run at once on click, or ask first? Default: run at once and show the exact command and result; no data is deleted.
2. Anything that needs judgment (why did a check fail, fix it, write the spec): goes to Claude as a queued request on Sonnet, never Opus, never cloud. Default taken.
3. Where requests live: files in `%LOCALAPPDATA%\Unravis\factory\requests\`, not in the repo. Default taken.
4. Usage guard: when Claude usage is at or above 95% a request is still accepted but shows "waits for the reset". Default taken.
5. Free question to Claude ("Ask Claude about the factory"): include. Default taken.
