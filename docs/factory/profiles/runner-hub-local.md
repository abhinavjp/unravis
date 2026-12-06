# Runner Hub, local (harness)
<!-- profile: kind=harness; id=runner-hub-local; verified-on=2026-12-06; max-age-days=30; refresh-on=lane list change, auth failures change, hub image rebuild, real delegated job appears -->

## Documented
- Source runner-hub.md (2026-10-28): http://127.0.0.1:8080 (docs /help, /llms.txt, /delegate-job.md), Bearer token from `~/.fjsecrets/hub_token`; never print it.
- Job fields: `lane` (or runner+model+provider), `prompt`, `repo` (""|upload:<id>|git URL|/repos/<name>), `base`, `timeout` 1..3600 (default 1500), `owner`, `remote_id`. No effort field (hub-model-prompting 2026-11-03).
- Flow: `git bundle` -> `POST /api/uploads` -> `POST /api/jobs` -> poll `GET /api/jobs/<id>` -> `/patch`. Hub returns a patch, never merges.
- Effort per runner: droid `-r` (ignored for custom models per Factory docs); Cursor effort in model id; Manus and Antigravity none.
- 2026-10-28 lanes (stale): droid-opus-5-5, droid-sonnet-5, droid-kimi-k3, droid-glm-5-3, cursor-composer-2-5, manus-default, kilo nemotron free; codex-default down (hub passed `--ask-for-approval`).
- Pilot 2026-10-28: droid-sonnet-5 job 3990, 2-file Go fix, under 10 min, patch applied and passed `go test` (n=1).
- Remote hub is first preference since 2026-11-03; local is fallback.

## Verified here
- 2026-12-06 (Docker fj-hub): `/api/usage` returns 404.
- `/api/analytics/jobs` has tokens_in/out/cached on 693 of 2173 jobs.
- Job record has no cost field, no elapsed field (derive finished minus started), no harness field (use runner plus lane).
- All recent jobs are owner=probe: no real delegated work has run here, so no routing evidence.
- Lanes: 8 ok, 5 droid lanes fail auth, codex-default down.

## Unknown
- Whether any lane completes a real patch job today. Probe: one scratch job on an ok lane ("Reply with exactly: OK").
- Which 8 lanes are ok and whether names match the 2026-10-28 table. Probe: `GET /api/lanes`.
- Cost per job: no field. Estimate = tokens times a price table, labelled as estimate.
- Whether droid `-r` is honoured on hub lanes. Probe: same prompt, two lanes of one model, compare tokens.

## Effort guidance
- Documented: effort is not selectable per job; choose the lane.
- Inference: use as fallback only; no quality evidence exists here.

## Sources
- C:\Users\Abhinav\.claude\runner-hub.md (2026-10-28, update 2026-11-03)
- C:\Users\Abhinav\.claude\hub-model-prompting.md (2026-11-03)
- Probes on nachi's PC, 2026-12-06
