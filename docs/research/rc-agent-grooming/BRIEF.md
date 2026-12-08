# RC Agent completion: grooming brief (shared by every groomer)

Owner order (nachi, 8 Dec 2026 09:51 to 10:02 UTC): all preparation finishes BEFORE implementation. For BL-1002 to BL-1010 and BL-1012 run Forge Discover, Forge Spec and Forge Plan, in that order, then work packets with a dependency graph ready for parallel execution. Every packet has eval criteria that are deterministic checks (a command, a file test, a count) so the builder can self-check. Every packet carries the CLI, MCP and Code mode parity check as an eval.

You are READ-ONLY on product code. You write only the files named under "Outputs". No builds, no Playwright, no web/ or Go compiles (a freeze is on while Open charts merges). Reading, grep and `node tools/...` reads are fine.

## Inputs you must read first

1. The backlog item text (`docs/BACKLOG.md`, search the BL id) and `docs/research/rc-agent-completion-triage.md`.
2. The owner's requirements document, as text: `docs/research/rc-agent-grooming/source/Unravis-Developer-Requirements.txt` (R1 to R13, sections 4 onward carry each requirement's What, Why and Done when). The status table `RC-AGENT-STATUS-2026-12-08.md` is not on this PC; the triage and the BL-1001 text carry its content.
3. The repo prior art for your item: code, docs, existing specs. Find it yourself with grep; cite `path:line`.
4. The research note(s) for your topic in `docs/research/rc-agent-grooming/research/` (written by the hub research battles). Treat them as claims to check, not facts: anything marked `[unverified]` stays unverified until you see a primary source.
5. `docs/prototypes/KNOWN-CONFUSIONS.md`, `docs/prototypes/PIPELINE.md` (UI items are prototype first), `docs/ci/COMPLETENESS-GATES.md`, `docs/blackbox/` footprint docs (footprint budget rule), `CLAUDE.md` (finish on live data; the owner tests only live data).

## Outputs (per item, folder `.forge/<slug>/`)

Slug: `bl-<id>-<short-name>` lowercase (example `bl-1002-iis-log-chart`). Create with `node tools/factory/factory.mjs start <slug> --title "<text>" --bl BL-<id> --branch claude/rc-agent-grooming` and record the gates only when true (`goal-recorded`, `spec-complete`, `plan-complete`) with an evidence path.

| File | What it holds |
|---|---|
| `context.md` | `## Goal` first (Problem, Outcome, Done when, Not in scope), then evidence with locators (`path:line`), what is unavailable, impact coverage (actors, states, permissions, integrations, regressions), open human decisions. |
| `decisions.md` | Only decisions that need the owner (changes what he sees or can do, what is stored or charged, or is costly to reverse). Each: id `D-<n>`, the question in plain words, 2 or 3 options, your recommendation and why, what it blocks. For a UI item, decisions the prototype will hold are listed as "waits for prototype". |
| `spec.md` | Requirements `REQ-###`, each observable and testable, traced to the Goal, a decision or evidence. No endpoint, class or algorithm unless binding. Include non-goals, states (empty, loading, error, long, many, keyboard) for UI items, the footprint budget for any collector, and the plain-English UI copy rules (first-time investigator, `docs/prototypes/KNOWN-CONFUSIONS.md`). |
| `plan.md` | Mode (`compact` or `detailed`) with the deciding factor; the packet list; the dependency edges (real ones only); the wave each packet can run in; risk label per packet (`low`, `medium`, `high`); live-proof steps and who must do them. |
| `packets/P-<nn>-<name>.md` | One execution packet, headings in this order: `## Outcome`, `## Write scope`, `## Must not change`, `## Changes`, `## Proof`, `## Depends on`, then `## Eval` and `## Parity`. Defined below. |

## Packet rules

- Small: one builder, one sitting, a write scope of a handful of files. Split anything bigger.
- `## Write scope` lists exact paths. Two packets in the same wave never share a path.
- `## Eval` is a numbered list of DETERMINISTIC checks, each one a command or a file/grep assertion with the expected result (exit code, count, string). Examples: `node tools/completeness/check.mjs --mode pr --base origin/develop --head HEAD` exits 0; `go test ./internal/server -run TestBlackboxSeriesServices -count=1` passes; `grep -c "services" internal/mcp/blackbox.go` is at least 2; a named Playwright spec `tools/e2e/specs/<file>.spec.ts` passes under 90 seconds and its test titles carry the BL id. No "looks right", no "review". If a check needs a live server, say `LIVE:` and name the host and the exact read; a live check is never the only eval of a packet.
- `## Parity` names the CLI, MCP and Code mode line for this packet, each a backticked command or tool that exists or that this packet adds, or `no: <reason of 12+ characters>`, or `later: BL-<id> <reason>`. Add an eval that proves each door returns the same new field or group as the screen (a Go test that calls the shared code, named). Mirror the PR template parity section: `.github/PULL_REQUEST_TEMPLATE.md`.
- Backend and CLI/MCP/Code mode twins ship in the SAME packet or an adjacent packet of the same wave. A UI packet never lands without its twin or its written reason.
- Footprint packets state the budget, the measurement command, and the `throttled` marker eval (`docs/blackbox/*-footprint.md` pattern).
- UI packets depend on an approved prototype: `Depends on: prototype BL-1011 approval` (not buildable before). Build-fidelity gate applies (`tools/prototypes/fidelity.mjs`).
- Do not invent facts about the repo. If a path or symbol is not found, write `UNVERIFIED: <what>` and add the grep you ran.
- Never include passwords, tokens or customer data. Never plan remote writes without the owner's own typed message (say so in the packet).

## Wave labels

`W0` can start now (backend or docs only, owner go already given: BL-1008 recorder, BL-1009 roll-ups, BL-1012, BL-1004 security review record). `W1` waits for the owner's prototype approval (BL-1011). `W2` is live proof after the build. Say which release the packet targets: `rc.84` or `rc.85`.

## Style

Plain English, short sentences, no filler. Tables for facts, numbered lists for steps. State what is verified (and how) and what is not.
