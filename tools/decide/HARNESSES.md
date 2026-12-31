# Where it was tried

Tested: somebody or something really did it there, end to end. Untested: it should work, from the documentation. Add a line with the date when you try one.

| Place | Asking and answers | State |
|---|---|---|
| Linux, Node 22, Chromium | page, Send, receipt, recovery, approvals: `test/` (31 offline, 18 browser tests) | tested 30 Dec 2026, version 1.0.1 |
| An AI tool that knew only the installed skill | wrote a round, asked, waited, answered a question back with a new version, took on, checked approvals | tested 29 Dec 2026, twice, with a scripted person |
| claude.ai page: database and owner-only rules | stored, read back, taken on once, receipt written | tested 29 Dec 2026 through the page service's tools |
| claude.ai page: pressing Send in the app | a person answered and pressed Send; the app's own dialog, then the project's main chat got the message; the stored answers and digest matched it; the asking session took them on, another session was refused; receipt written | tested 29 Dec 2026. Not seen: how the open page showed the receipt |
| Windows 11, Node 22: tests and install | `test/test-decide.mjs` 28 passed, 1 skipped (needs Linux root) after a line-ending fix; `install`, `doctor` all ok; rule files gained only the marked block | tested 29 Dec 2026 |
| Claude Code 2.1.292 on Windows | skill listed in a running session; background `ask`; a person answered on the page and pressed Send; answers printed in the session; `receive`, `approved` on one line; `receive` again as another session refused | tested 29 Dec 2026 |
| Claude Code on Windows, a real decision | three questions, revised twice while open; answered on the page the next morning; the waiting command ended and the session took them on, ran `approved` before a step and read a custom answer as not an approval | seen in that session's record, 30 and 31 Dec 2026 |
| Codex CLI 0.166.0 on Windows (`codex exec`, `workspace-write` sandbox) | found the skill and named its first step; `ask --no-wait` stopped with EPERM writing to `~/.decide/data`; `wait` not reached; interactive Codex not tried | skill found: tested; asking and answers: untested, blocked in that sandbox, 29 Dec 2026 |
| Antigravity 2.23.0, IDE 2.5.5 on Windows | not run. Pointer is in `~/.gemini/GEMINI.md`. Its existing global skills are under `~/.gemini/config/skills` and `~/.gemini/antigravity-ide/skills`; its documentation says it also reads `~/.agents/skills` (not tried) | untested 29 Dec 2026 |
| Cursor 3.34.23 on Windows | not run (command-line agent broken here); skill is in `~/.agents/skills` | untested 29 Dec 2026 |
| OpenCode 2.0.29 on Windows | not run (no sign-in); skill is in `~/.agents/skills`; no global AGENTS.md, so no pointer | untested 29 Dec 2026 |
| Gemini CLI, Copilot CLI | not installed on the Windows PC | untested |
| Firefox, Safari, a real phone, a screen reader | | untested |
