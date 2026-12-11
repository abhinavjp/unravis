# Factory board: handoff (2026-12-07)

Stopped on request of the coordinator; the work is absorbed by the thread "Design complete autonomous factory vision".

## Done

- v1 (status board) and v2 (three groups by who acts; Run and Ask Claude buttons; side panel with request lifecycle) built from a real snapshot. Standalone file: `docs/prototypes/factory-board/factory-board-prototype.html` (rebuild: `node capture.mjs` then `node build.mjs` in that folder).
- Desktop copy: `C:\Users\Abhinav\Desktop\Factory board prototype.html` (v1), `Factory board prototype v2.html` (v2).
- Research: `docs/prototypes/research/factory-board.md`, `docs/prototypes/research/agent-action-board.md`.
- Reviews: `docs/prototypes/reviews/factory-board-design-gate.md` (runs 1 to 4), `factory-board-r1.md`, `factory-board-r2.md` (v1 goldfish), `factory-board-v2-r1.md` (v2 goldfish, triaged).
- Build plan with the request channel (request JSON files, dispatcher, CLI twin, usage guard): `docs/prototypes/factory-board/PLAN.md`.
- forge item `.forge/factory-board/` (context, decisions, state at the prototype stage).

## Not done / open

- v2 round 1 fixes are applied but not re-reviewed; no round 2, nachi has not seen v2.
- Nothing is wired: no request is sent, no command is run. No dispatcher, collector library or server exists yet.
- Gaps found in real data, to carry into the gap analysis: the factory stores only the commit of a failed pre-push (not the reason); no usage reset time is recorded; 15 of 16 items sit at Implement and none was ever advanced by a tool; merged PRs have no CI-green record; 17 of 29 hub jobs are not accepted; the PR check's slowest tenth (12 min) is over the 5 min limit.
- Decisions taken by default (nachi can change): safe commands run at once; judgment work goes to Claude as a queued request on Sonnet on this PC; requests live outside the repo; at 95% usage requests wait; a free "Ask Claude" box is included.
