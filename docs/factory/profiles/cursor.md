# Cursor agent CLI (harness)
<!-- profile: kind=harness; id=cursor; verified-on=2026-12-06; max-age-days=30; refresh-on=agent on PATH, login, agent models output, Cursor plan change -->

## Documented
- Source HARNESSES.md, 2026-11-25, all UNVERIFIED there (not logged in). Binary then at `C:\Users\Abhinav\AppData\Local\Packages\Claude_pzs8sxrjxfjjc\LocalCache\Local\cursor-agent\agent.cmd`, version 2026.10.22.
- Preflight: `agent status`; user runs `agent login`; `agent models` lists ids.
- Read-only: `agent -p --mode ask --output-format json --trust --workspace <dir> --model <id> <brief>`. Write: same without `--mode ask`, clean tree or fresh worktree. No `--force`, `--yolo`, `--approve-mcps`.
- JSON fields: `result`, `is_error`, `duration_ms`, `session_id`. `is_error: false` is self-report.
- Shares `~/.cursor/mcp.json` with the editor; headless MCP loading unverified.
- Permissions: `~/.cursor/cli-config.json`, `<project>/.cursor/cli.json`, deny wins.
- Effort is part of the model id (bracket form `'<id>[effort=high]'`), not a flag.
- Models (Cursor docs, not probed): Composer 2.5 = cheapest, fast exact edits, no effort levels; Grok 4.7 = review and harder reasoning; Claude/GPT/Gemini need a Premium plan.
- Prompting (cursor.com/blog/agent-best-practices): name file, edge case, pattern; verifiable goal; new run instead of patching with follow-ups.
- Hub: composer-2.5 documented as RL-trained for tool use and file edits, 200k context (S) (hub-model-prompting 2026-11-03).

## Verified here
- 2026-12-06: `agent` is not on PATH in Git Bash or PowerShell. The 2026-11-25 claim "installed 2026.10.22, not logged in" could not be reproduced by PATH lookup (the full-path binary was not rechecked).

## Unknown
- Whether the full-path binary still exists, its version and login state. Probe: run `agent status` by full path.
- Every command form above (never ran logged in). Probe: after login, one read-only run with a trivial brief and `--output-format json`.
- Whether `~/.cursor/mcp.json` servers load headless. Probe: read first run's output for MCP lines.
- Model ids and effort bracket syntax. Probe: `agent models`.
- Whether Cursor-runner hub lanes (cursor-composer-2-5, cursor-grok-4.7) were ok on 2026-12-06: not recorded. Probe: hub `lanes`.

## Effort guidance
- Documented: effort lives in the model id; Composer 2.5 has none.
- Inference: use Composer 2.5 only for exact named-file edits with a test command; nothing verified.

## Sources
- C:\Users\Abhinav\.claude\skills\delegate\HARNESSES.md (2026-11-25)
- C:\Users\Abhinav\.claude\hub-model-prompting.md (2026-11-03)
- PATH probe on nachi's PC, 2026-12-06
