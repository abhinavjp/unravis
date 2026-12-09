# W1 brief: structured gate results (delegate job, Sonnet, effort medium)

Source: SPEC 2.2, 2.3, 6A V7; ROADMAP W1. Files you may touch: `tools/ci/prepush.sh`, `tools/ci/prepush-lib.sh`, new `tools/factory/lib/gate-result.mjs`, `tools/factory/sync.mjs`, `tools/factory/lib/state.mjs` (evidence resolution check only), their tests, `docs/ci/THREAD-GATE.md` (one paragraph). Do not touch `.github/`, `routing.json` or the order or content of prepush steps.

Build
1. `prepush.sh` writes `gate-result.json` (also on early exit): `{schema, head, base, startedAt, secs, steps:[{id, status: ok|failed|skipped|ended-early, secs, logFile}], failing:{step, tail (last 40 lines), class}, verdict}`. Class by deterministic match: flaky, stale-branch, windows-lock, assertion, lint, timeout, other. Logs go to a path under the temp dir that survives the run (the file names it).
2. `sync.mjs` derives `prepush` from that file: `pass` only when every step is `ok` at the current head; any skipped, ended-early or head mismatch is `uncertain`; failed is `fail` with the failing step id and three tail lines in `note`.
3. New gate records written after a cutover date constant (2026-12-09) must have evidence that resolves to a file in the repo or a URL; older records are grandfathered. `factory validate` enforces it.
4. Per-step seconds are the S3 instrument: `factory.mjs` needs no change; add `node tools/factory/lib/gate-result.mjs summary <file>` printing step seconds.

Tests (offline, in `run-tool-tests.mjs`): fixtures for all-ok, a failed step per class, `--skip-tests`, ended-early, head mismatch, missing file, truncated JSON, unresolved evidence before and after the cutover. A real `prepush.sh --skip-tests` run in a scratch clone must produce a valid file.

Done when: acceptance A: every new failed gate names step, class and tail; R1 and R2 for new records; no existing committed state file fails `validate`; no prepush step removed or reordered.
