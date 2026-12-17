# Agent instruction audit, 16 Dec 2026

**Result: `CLAUDE.md` stays. Condensing it loses behaviour, and deleting only rationale saves too little to matter.** Only two dead file pointers were fixed, and `tools/ci/test-instruction-pointers.mjs` now fails CI on a new one.

## Ablation

`ablation.mjs` answers each scenario with a tool-less `claude -p` (Sonnet, low effort, no user or project settings) given one instruction variant, then grades the answer in a second call that does not know the variant. Both scenario sets were written by separate agents from the original file only; `scenarios-holdout.json` was written after the first rewrite and was not tuned against.

Share of criteria met (16 scenarios per set):

| Variant | `CLAUDE.md` size | First set | Held-out set |
|---|---|---|---|
| No instructions | 0 | 18.5% | 19.3% |
| Original | 13.2 KB | 87.5% (5 reps) | 96.4% (5 reps) |
| Deletion-only trim | 11.7 KB | 88.9% (5 reps) | 92.0% (5 reps) |
| Condensed rewrite | 4.9 KB | 63.7% (3 reps) | 68.0% (3 reps) |
| Rewrite with lost details restored | 6.5 KB | 88.7% (3 reps) | 72.7% (3 reps) |

Variant files are in `variants/` (the original is `CLAUDE.md` at `ff2e57b`); every graded score (`scenario arm repeat criteria`) is in `scores.json`.

- The instructions matter: without them about 19% of the required behaviour appears.
- The restored rewrite matched the original on the set it was fixed against and lost 23 points on the held-out set. Tuning a rewrite against its own eval proves nothing.
- The trim (rationale and implementation description removed) saves about 590 input tokens a session, about 1% of a headless session's base. Its held-out loss of 4.4 points is partly in text it did not touch, so it may be noise. The saving does not justify it either way.
- The same variant moved by up to 4 points between runs.

Limits: single answer, no tools, so it measures what an agent knows up front, not what CI would catch later. The grader is a model. Cost of all runs: about $17 list-price equivalent.

## Where the context goes

Tokens sent with the first message of a headless `claude -p` run in this repository (not the desktop app, which loads more):

| Configuration | Tokens |
|---|---|
| Default | 60,677 |
| Without MCP servers | 56,601 |
| Also without user settings (skills, plugins) | 41,920 |
| Also without built-in tools | 10,516 |
| No project at all | 2,924 |

Measured with `echo ok | claude -p --model sonnet --output-format json`, summing `input_tokens`, `cache_creation_input_tokens` and `cache_read_input_tokens`, adding in turn `--strict-mcp-config`, then `--setting-sources project`, then `--tools ""`. The last row ran from an empty folder with `--setting-sources ""`.

User-level skills and plugins (about 14,700) and MCP servers (about 4,100) each cost more than any `CLAUDE.md` edit could save. Which of them this project needs is the owner's choice; nothing was changed.

## Enforcement checked

Already enforced, so no new mechanism: built web files in a PR (`fast-gate.yml`, `prepush.sh`), release lock (`Promote-Develop.ps1`, `Release.ps1`), PRs defaulting to `develop` (repository default branch), housekeeping and the token hand-off warning (hooks).

Not enforced: "no test asserts new UI text against the embedded copy".

Rerun: `node ablation.mjs --scenarios scenarios-holdout.json --out r.json --reps 5 --arm full=../../../CLAUDE.md --arm other=<file> --arm none=`
