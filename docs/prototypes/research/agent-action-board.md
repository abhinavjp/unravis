# Research: action board that hands work to an AI agent (screen type: agent task console)

Date: 2026-12-07. One pass, web search; sources are vendor docs and practitioner posts, so they guide and do not prove. Builds on [factory-board.md](factory-board.md) (status board patterns).

## 1. Goal and real data

nachi (project thread, 2026-12-07 16:26 UTC): clear separation of things, and "back connection to Claude": buttons whose click gets Claude to do things, where needed. Real data: the same factory snapshot; every button is built from a real item (finished items, merged PRs, hub jobs, failed checks, the waiting live test).

## 2. What similar screens do

- Microsoft Planner agent: assign the agent from any view; task states Queued, In progress, Needs input, Done (review the output). [docs](https://support.microsoft.com/hr-hr/planner/copilot/execute-tasks-with-planner-agent)
- Writesonic agent tasks: states separate who holds the task (Todo, In Progress, Pending Approval, In Review); In Review is the one that needs the person. [API docs](https://apidocs.writesonic.com/agents/tasks)
- Replit agent task board: Drafts, Active, Ready, Done columns; dependent tasks wait in Queued. [docs](https://docs.replit.com/features/agent/task-lifecycle)
- Task queue pattern: show position and what is waiting, not a spinner. [aiuxplayground](https://www.aiuxplayground.com/pattern/task-queue)
- Agent needs input: do not style a small clarification like a production approval; offer options, not an open question. [DEV](https://dev.to/haaaaaley/design-the-moment-an-ai-agent-needs-human-input-4mni), [Primer delegate](https://primer.style/product/scenario-patterns/delegate)
- Human-in-the-loop guides: friction scales with risk (low: act and log; medium: preview; high: stop and ask); show a plan before a long task; keep an activity log and a visible stop; show how long it has waited. [spinchange](https://spinchange.github.io/vulture-nest/hitl-ui-patterns.html), [LangChain](https://docs.langchain.com/oss/python/langchain/frontend/human-in-the-loop)

## 3. Patterns to copy

- Split by who holds the ball: You, Claude, Running. One list per holder, so "what is waiting on me" is never mixed with "what Claude can take".
- Two button kinds, labelled: **Run** (a safe factory command, runs at once, result and command shown, logged) and **Ask Claude** (judgment work, shows what Claude will be told first, then a queued request). Matches the low-risk and medium-risk tiers.
- One status vocabulary everywhere: Waiting for usage, Queued, Working, Needs you, Done, Failed; same shape and words in the lane, the item row and the side panel.
- A side panel with the preview before sending, a visible Cancel, and the same panel afterwards showing progress and the result.
- An activity list under Running so nothing Claude or a tool did is hidden.
- A copy-the-prompt and copy-the-command fallback so the CLI twin stays equal.

## 4. Patterns to avoid

- A spinner with no state words; a modal for something that stays open while Claude works; calling every pause "needs input".
- Silent runs: every Run and every request appears in the activity list with its command.
- Pretending Claude's answer: until a real result exists the panel says so; previews of later states are labelled as previews.

## 5. Visual style

Same calm neutral surface as v1. Three lanes with flat rows (no card grid). Buttons: Run is outlined, Ask Claude is the single filled accent so it reads as the one way back to Claude. Status = icon shape + word + colour. Detail (work items, health, tool or by hand) sits in tabs below the lanes, collapsed rows inside.
