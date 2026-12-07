# Codex CLI (harness)
<!-- profile: kind=harness; id=codex; verified-on=2026-12-06; max-age-days=30; version-cmd=codex --version; version=codex-cli 0.166.0; refresh-on=codex version change, model list change, login change, sandbox or approval flag change -->

## Documented
- Source HARNESSES.md (verified on nachi's PC 2026-11-25): `codex exec -m <model> -s read-only|workspace-write --ignore-user-config -c windows.sandbox=elevated -c model_reasoning_effort=<effort> --ephemeral --color never -C <dir> -o <answer.md> -`, brief on stdin.
- Preflight: `codex login status`. Write mode only in a clean tree or fresh worktree.
- `--ignore-user-config`: the user config loads MCP servers that act outside the repo. Never drop it. It sets approval to never and drops effort to none, so always pass effort.
- `-c windows.sandbox=elevated` is required in both modes; without it shell commands are "blocked by policy" and write runs write nothing.
- `-o` is the final message; stdout is transcript, session id, tokens used.
- Do not use `codex review` (no `--ignore-user-config`, `-s`, `-C`). `codex exec` rejects `--ask-for-approval`. `codex exec resume` gave no final message: follow-up = fresh run.
- Exit code is 0 even when Codex was blocked or gave up. Verify output.
- Codex may load user-level skills; say "do not load skills" for a clean opinion.
- Effort values listed: low, medium, high, xhigh, max, ultra. Per-model acceptance not documented.
- Prompting (OpenAI guidance, quoted in HARNESSES.md): state the result and 1-2 boundaries, name paths, say how to verify.

## Verified here
- 2026-12-06: codex-cli 0.166.0, logged in with ChatGPT (same version as 2026-11-25).
- 2026-12-06: full flag set (`-s read-only --ignore-user-config -c windows.sandbox=elevated --ephemeral --color never -o file -`, brief on stdin) works. `-m gpt-6.2-sol` with effort low and xhigh both exit 0 and answered OK (13,068 tokens each, 6 s). `gpt-6.1-terra` low exit 0 (6,720 tokens, 5 s). Accepted values do not prove behaviour changes.
- 2026-12-06 (later): runs failed with "workspace out of credits" and left half-edited trees. Check credits before write runs; verify the tree after any failure.
- 2026-12-06: gpt-6.2-sol medium built a 1,267-line dependency-free Node tool from a 4 KB brief in 436 s, 40,316 tokens. First-pass accepted after Claude read the code and ran its tests. No scope violations. n=1 task.

## Unknown
- Isolated probe of `-s workspace-write`: exercised only inside the 2026-12-06 build, not alone.
- Which efforts each model accepts beyond those above. Probe: loop efforts with a trivial prompt.
- Whether effort changes quality on real work. Needs the same task at two efforts, n over 1.
- Price per run: only tokens are reported. No price table here.

## Effort guidance
- Documented (HARNESSES.md): medium for a broad survey or mechanical change, high to trace one cause across files, xhigh for several interacting causes.
- Verified n=1: medium sufficed for one 4 KB-brief build.
- Inference: low is fine for connectivity probes only.

## Sources
- C:\Users\Abhinav\.claude\skills\delegate\HARNESSES.md (2026-11-25)
- Probes on nachi's PC, 2026-12-06 (task brief for this file set)
