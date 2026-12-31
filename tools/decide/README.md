# decide

> **Status, 31 Dec 2026: don't merge or install this as it stands.** The owner already has a shared decision tool, `decision-round` (`~/.claude/decision-pipeline`, framework 2.1), and it does nearly all of this. The table below says what is left. Whether to remove `decide` from the PC is the owner's open question.
>
> | | |
> |---|---|
> | Already in `decision-round` | one question at a time, custom answer, notes, not sure, decide later, dependent questions, saved progress, themes, widgets and prototypes, Send back to the waiting session, receipts, safe resending, refusal of changed questions, copy fallback, a private claude.ai page, an overview of earlier answers |
> | Only there | the Factory dashboard link and `holdsRelease`, the answer history, a walkthrough and modules, the "I understand" tick for what is hard to undo |
> | Only here | `approved` before each step, one session takes answers on, `revise` keeps the answers that still fit, one approval that needs another, answers by plain chat, claude.ai answers over 4 KB, no Python |
> | Already in `tools/decisions` | the round and answer checks, the page and the chat fallback for this repository. It works without this branch, and develop hasn't changed it since |
>
> Worth moving to `decision-round`: `approved`. The rest has not been needed yet. The rule line that `install` adds clashes with `decision-round`, which records approvals as a scope and not as APPROVE lines, so the two must not be installed together.

A person's attention is the scarce part of working with AI tools. This asks for it well: questions as data, one at a time on a page made for it, and the answers straight back to the session that asked. No dependencies, Node 20 or newer, no network, no cost.

`node bin/decide.mjs` lists the commands. How an AI tool should use it: [skill/SKILL.md](skill/SKILL.md).

## Who does what
- **The AI tool** looks things up, writes the round (`round.json`) and acts on the answers.
- **The page** (`page/page.html`) shows one question at a time and keeps every step. Next and Back ask nobody anything.
- **The software** checks the round, the answers, the version and the approvals. An answer block is worked out again from what was picked, so an approval can't be written in by hand.

## What happens to an answer
Send gives the answers an id and posts them. They are stored once, whatever is sent twice. If the reply is lost, the page asks what became of that id before it sends again. The waiting command prints the answers in the session that asked and ends. `receive` takes them on, for one session only; then the page says that they arrived. `approved` checks one step against the newest answers to the newest questions.

| It says no when | Exit |
|---|---|
| answers are for older questions, another decision, or were replaced | 1 |
| somebody else already took them on | 1 |
| the step was not approved, was asked or answered again since, or needs another approval | 1 |
| the round or the answers are not valid | 2 |
| there are no answers yet | 3 |

A changed question loses its answer, and so does what rests on it. The rest stands.

## Where things are
`~/.decide/data/<project>/<decision>/` (`DECIDE_HOME` moves it). A project is its git repository, with all its worktrees, or its folder. `.decide.json` at its top may name it and give it a look: `{ "project": "Shop", "theme": { "accent": "#2fb8a6" } }`. Contrast is enforced whatever the colour.

The page server listens on 127.0.0.1 only and stops when nothing is open. Every decision has its own secret address.

## Where it installs
`node bin/decide.mjs install` shows the plan; `--yes` does it; `uninstall` takes it out again.

| AI tool | Skill folder | Pointer lines |
|---|---|---|
| Claude Code | `~/.claude/skills` | `~/.claude/CLAUDE.md` |
| Codex | `~/.agents/skills` | `~/.codex/AGENTS.md` |
| Gemini CLI, Antigravity | `~/.agents/skills` | `~/.gemini/GEMINI.md` |
| Copilot CLI, Cursor | `~/.agents/skills` | none |
| OpenCode | `~/.agents/skills` | `~/.config/opencode/AGENTS.md`, if there is one |
| claude.ai | upload the folder that `pack` makes | none |

The folders come from each tool's own documentation, read on 29 December 2026. A tool is only listed here because it reads these folders; [HARNESSES.md](HARNESSES.md) says where it was really tried.

## Limits
- Someone with full access to this account, an AI tool included, can write files or call the page's address as the person could. The rules stop mistakes, not a tool that sets out to cheat.
- Outside claude.ai the page opens on this computer only.
- On claude.ai the app shows the answers once more before they go to the chat, and hands them to the chat that is open, not always to the session that asked. That session reads them from the page's database.
- A sandboxed AI tool (Codex's `workspace-write`, for one) has to be allowed to write to `~/.decide` and use 127.0.0.1.
- `Send` never replaces the AI tool's own questions before payments, sign-ins, deletes or messages.

## Tests
`node test/test-decide.mjs` (offline, temporary folders). `test/test-decide-browser.mjs` uses the page in a real Chromium, with axe-core: see its first lines.

Design: W3C, [Making content usable for people with cognitive and learning disabilities](https://www.w3.org/TR/coga-usable/) (clear steps, let people go back, no data loss, no surprises, short text), WCAG 2.2 AA, and the Atkinson Hyperlegible Next typeface (SIL Open Font License, `page/fonts/OFL.txt`).
