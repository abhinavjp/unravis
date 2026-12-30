---
name: decide
description: Ask the person to decide on a page made for it, and get validated answers back in this session. Use when you need their judgment, approval, sign-off or preference between real options, when several open questions are piling up, or when they ask for a decision page, wizard, options to compare or "help me decide". Also when they say their answers are in, or paste a block that starts with DECISIONS.
---

# decide

Their attention is the scarce part. Do the hard thinking, then make deciding easy. The tool does the page, saving, checking and delivery; you do the judgment.

Command: `{{DECIDE}}` (needs Node 20; run it with no arguments for help). Below it is written `decide`.

## 1. Before you ask
- `decide log --search "<words>"`: use what they already decided. Ask again only when the facts changed, and say what changed in `reopens`.
- Look in the code, documents, open work. Settle what you have the authority to settle and report it. More risk, more checking.
- One small yes or no? Ask it in chat and stop here.

## 2. Write the round
Read [references/questions.md](references/questions.md) once per session: how to write a question that is clear on first reading, the JSON, and an example. At most 5 questions a round, the ones that unblock most first. Save the file as UTF-8 in a temporary folder outside the repository; the tool keeps its own copy. Then `decide validate round.json` and act on its advice.

For anything costly or hard to undo, have a fresh reader (a subagent that doesn't know your pick) go through the round first. No subagent? Reread it as a newcomer, and say in `basis.unsure` that nobody else checked it.

## 3. Ask
**On their computer** (Claude Code, Codex, Gemini CLI, Copilot, Cursor, OpenCode and the like):
- `decide ask round.json` opens the page and ends when they press Send, printing the answers into this session. If your shell can run a command in the background and tell you when it ends, run it that way and carry on with work that doesn't depend on the answers.
- If it can't: `decide ask round.json --no-wait`, give them the link, do other work, then `decide wait <decision> --timeout-min 9`, again as needed. Give the shell call a longer limit than the wait, or wait for less. Exit code 3 means not yet.
- If a sandbox stops it, ask the person to allow it `~/.decide` and 127.0.0.1 for this run; never widen a sandbox yourself. Without a port: `decide chat <decision>` and `decide from-chat`. Without its folder nothing can be kept: ask in chat, one question at a time.

**In claude.ai, a cloud session or on their phone**: read [references/claude-pages.md](references/claude-pages.md). A link to 127.0.0.1 doesn't reach them there.

Tell them in one line what the page is for, with the link. Don't repeat the questions in chat.

## 4. When answers come
1. `decide receive <decision> --submission <id>` before you act. The page then shows that they arrived. If it is refused, someone else took them on or newer answers replaced them: read the reason, don't act twice.
2. Read notes and custom answers. A custom answer is never an approval, and is often a question back.
3. Do only what was approved. `decide approved <decision> <line>` right before each approved step (`<line>` is the name before the colon in the answers). Exit 1 means don't. Exit 0 still means: read the line, and meet every condition in it.
4. A question back or "not sure": put your answer in the question's `reply` (the page shows it under their own words), or explain better or split it. Then `decide revise <decision> round.json` and wait again. Answers to questions you didn't touch still stand, and the page goes straight to the changed one. Decide later: leave it open and work around it.

An approval covers the words on its line, nothing near it. Your tool's own rules on asking before payments, sign-ins, deletes, messages and other people still hold: Send on this page never replaces them. Never answer for the person, and never fill in `from-chat` or `from-block` with anything but their own words.

## If something goes wrong
- "Check my answers", or this session was restarted: `decide status`, then `decide wait <decision> --once`.
- They closed the page: `decide open <decision>`. Their answers so far are kept.
- They pasted the block instead: `decide from-block <decision> <file or ->`.
- The facts changed while they were deciding: `decide revise <decision> round.json`, then `wait` again.
- On Windows, hand over the person's text as a UTF-8 file, not through a pipe: PowerShell garbles accents in pipes.
