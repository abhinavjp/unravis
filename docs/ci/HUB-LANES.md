# Hub lanes that work (checked once, 16 Dec 2026 07:35 UTC, `hub-job.mjs lanes`)

Rule: probe once per session, do not retry a failing lane. Banned lanes (owner): battle-sonnet, master-opus, feedback-haiku.

- Used for the whole rc.89 to rc.94 stretch and still `ok`: `agy-gemini-4-hydrogen-medium` (default for code patches; no Go toolchain on the hub, run the tests locally), alternates `agy-gemini-4-neon-medium`, `agy-agy-b-gemini-4-hydrogen-medium`, `agy-agy-nirja-gemini-4-hydrogen-medium`.
- `ok` by probe: `claude-parth-kotak-sonnet`, `claude-raxit-shah-claude-sonnet-5`, `claude-raxit-shah-claude-opus-5-5` (review only), `droid-jayeshk2-glm-5-3`, `droid-jayeshk2-gpt-6-1-terra`, `droid-jayeshk2-kimi-k3-1-pro`, `droid-jayeshk2-mistral-large-4`, several gumloop, manus and pi lanes.
- `fail` by probe: `agy-claude-sonnet-5-5-medium-claude-sonnet-5-5-medium`, `claude-arpan/devopsteam/dishant/krutik/rakesh/sadab/sanketj/vaishvi-sonnet`, `commandcode-zai-org-glm-5-2`, `commandcode-deepseek-deepseek-v4-flash-fast`, the droid lanes without `jayeshk2`.
- `claude-chhaya-sonnet` probes `ok` but returned empty failed jobs twice (107508, 107509): do not use.

Every returned patch is untrusted: `git apply --check`, read the whole diff, run the tests locally.

## What wakes a model on the PC (checked 16 Dec 2026 07:40 UTC)

Windows scheduled tasks, none of them calls a model (all node or PowerShell scripts; `Unravis-FactoryWatchdog` runs watchdog, a hub-job sweep that only records finished jobs, and `conduct --scheduled`, which only proposes actions):

| Task | Interval | Runs | Model? |
|---|---|---|---|
| Homestretch-AutoRedeploy | 5 min | `auto-redeploy.ps1` (source: `tools/ci/Update-LiveCiAgent.ps1`, installs its own merged changes; `-Install` only the first time) | no |
| Unravis-ResourceGuard | 5 min | `resource\guard.ps1` | no |
| Unravis-FactoryWatchdog | 10 min | watchdog, hub-job sweep, runtime fetch, conduct | no |
| Unravis-DiskSweep, Unravis-Housekeeping | 1 h | maintenance scripts | no |
| Unravis rc slot (`Invoke-RcSlot.ps1`) | 2 h | model-free release engine | no, currently Disabled (last ran 3 Dec); the rc.94 pipeline `D:\Scratch\rc94-auto\run.ps1` does the same work with a checkpoint file |
| Sable-FactoryDashboard | at logon | dashboard web server (other project) | no |

Claude wake-ups: the Claude Desktop scheduled task `sable-factory-tick` (Sable factory, every 2 h at :07, AI run, other project, enabled) and one session cron in the Unravis thread (hourly overnight heartbeat from nachi's 10 Dec order). Both are model runs; neither is Unravis release plumbing.

## PC thread versus cloud thread

| | PC thread | Cloud thread |
|---|---|---|
| Hub lanes, delegate CLIs | yes (cloud hub, `hub-job.mjs`; delegate skill for codex/droid/cursor) | only what the cloud environment installs |
| Skills | delegate, hub-delegate, impeccable, prototype-pipeline, audit-ai-design-slop, plugin skills | project skills only |
| MCP | api_audit_explorer, Atlassian, GitLab, browser, computer use, terminal, scheduled tasks | project connectors only |
| Toolchain | Go 1.27.5, Node 22, Playwright, signing (Proton Pass `pass-cli`), `gh` as abhinav | none of the signing or release material |
| Release | Promote-Develop, Release.ps1, rc slot | cannot sign or publish |

Refused by the safety classifier or reserved for nachi's own words (do not work around): adding a dated allowance to `tools/release/partial-groups.txt`, removing a Group tag, writing an Owner-ack or citing an owner message, `--accept-deviations/--accept-structural/--accept-sheet`, `docs/ci/flaky-tests.txt`, `tools/ci`, `internal/localci`, `tools/prototypes/gate*`, secrets in chat, permission or ACL changes in product fixes, anything on the UK-01 server, stopping programs this thread did not start.
