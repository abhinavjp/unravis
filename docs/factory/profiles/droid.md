# Factory droid CLI (harness)
<!-- profile: kind=harness; id=droid; verified-on=2026-12-06; max-age-days=30; refresh-on=droid version change, login, PATH change, settings.json trustedFolders change -->

## Documented
- Source HARNESSES.md (2026-11-25, written when droid was not installed): `droid exec -f <brief.md> --cwd <worktree> --auto medium -o json`.
- `--auto low` allows edits; `--auto medium` also allows tests and commits (tell it not to commit). No flag = read-only.
- Folder must be in `trustedFolders` in `~/.factory/settings.json`.
- Model comes from settings; `-m` overrides. `-r` sets reasoning but not for custom (BYOK) models (docs.factory.com droid-exec, quoted in hub-model-prompting, 2026-11-03/04).
- `"subtype": "success"` and exit 0 mean droid finished, not that the task succeeded. Iterate with `droid exec -s <session_id>`.
- Fail-fast: an action above the autonomy level stops the run; earlier edits stay in the tree.
- Hints: `--use-spec` plans first; split large inputs (about 50 files per run).
- Factory price multipliers (2026-11-03): glm-5.3-flash 0.06, nemotron-3-ultra 0.24, glm-5.3 0.56, claude-sonnet-5 0.8, kimi-k3 1.2, claude-opus-5-5 1.6.
- The droid default model is not stated in Factory docs read; do not assume it.

## Verified here
- 2026-12-06: droid 0.212.0 runs in Git Bash at `C:\Users\Abhinav\bin\droid`; not found in PowerShell PATH.
- 2026-12-06: local Runner Hub: 5 droid lanes fail auth (see runner-hub-local).
- 2026-12-06: a droid run on this PC failed with "Authentication failed": not logged in. nachi must log in; Claude never does.

## Unknown
- Available models: none reachable until login works.
- Whether the `droid exec` flags above still hold on 0.212.0. Probe: `droid exec --help`.
- Whether `-r` is honoured for any model here. Probe: same trivial prompt at two `-r` values, compare tokens.
- Whether `~/.factory/settings.json` exists with trustedFolders. Probe: read the file.
- Default model identity. Probe: ask it to print its model id.

## Effort guidance
- Documented: default autonomy read-only; `-r` ignored for custom models.
- Verified: droid is unavailable until nachi logs in. Do not route work to it.

## Sources
- C:\Users\Abhinav\.claude\skills\delegate\HARNESSES.md (2026-11-25)
- C:\Users\Abhinav\.claude\hub-model-prompting.md (2026-11-03, 2026-11-04)
- Probes on nachi's PC, 2026-12-06
