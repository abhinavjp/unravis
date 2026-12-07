# Runner Hub, remote hub.brainpayroll.ae (harness)
<!-- profile: kind=harness; id=runner-hub-remote; verified-on=2026-12-06; max-age-days=30; refresh-on=lane list change, 502 or auth errors, hub-job.mjs change, banned-lane change -->

## Documented
- Source hub-delegate SKILL.md and runner-hub.md (update 2026-11-19). Docs at /help and /delegate-job.md. Credentials in `~/.fjsecrets/cloud_hub.env` (never print). Custom User-Agent needed (Cloudflare 403 otherwise, runner-hub.md 2026-11-04).
- Commands: `node ~/.claude/skills/hub-delegate/hub-job.mjs lanes|submit|wait`.
- BANNED lanes (owner, 2026-11-03): battle-sonnet, master-opus, feedback-haiku. The script refuses them.
- Lane names drift: the 2026-11-04 droid-az-* lanes were gone by 2026-11-19. List lanes first and pick `ok`.
- Skill's non-personal picks (2026-11-19): implementation claude-sonnet, commandcode-zai-org-glm-5-2, cursor-composer-2-5; review cursor-grok-4.7, pi-nvidia-mistral; cheap pi-explabs-deepseek-v4-1-flash. Avoid `*-free` lanes (may log prompts).
- Slim single-commit bundle only (`--paths`); full history gives HTTP 413. No secrets, vault data, .env.
- Job fields: lane, prompt, repo, base, timeout 1..3600, owner, remote_id. No effort field (2026-11-04). Statuses queued/running/done/failed/timeout/killed.
- Never trust hub output: read the whole diff, re-run build and tests, `git apply --check`. Cap review loops at 2.
- Keep crypto, key handling, deletion, security review off the hub.

## Verified here
- 2026-12-06: `lanes` listed 53 ok probes, many are other people's personal lanes (claude@<person>, droid@jayeshk).
- 2026-12-06: scratch job 104842 on pi-explabs-deepseek-v4-1-flash, prompt "Reply with exactly: OK": status done, text OK, exit_code 0 (n=1, trivial).
- 2026-12-06: `GET /api/jobs/<id>`, `/api/analytics/jobs`, `/api/usage` returned 502 for a while, then 200. Job record has tokens and no cost field.
- 2026-12-06: `/api/usage` gives per-runner five_hour and seven_day % for claude, droid, agy, codex (supported flag). Lane `ok` does not mean quota: a queued job sat in `rate_limit` until a release time ~3.5 h away; commandcode failed after 1 h queued (reset ~5 days). Check `/api/usage` and use a lane with headroom.
- 2026-12-06: claude-sonnet showed `fail`; personal lanes claude-chhaya-sonnet, claude-it-sonnet accepted jobs.

## Unknown
- Whether 502s on GET are transient: seen once, recovered; the waiter dies on one. Probe: retry.
- Whether other skill picks (commandcode, cursor, pi-nvidia-mistral) were ok today. Probe: `lanes`, filter by name.
- Patch quality of any lane: no real patch job run here. Probe: one small real packet with tests, reviewed locally.
- Upload size limit for 413. Probe: not cheap; read /delegate-job.md.

## Effort guidance
- Documented: no per-job effort; effort is the lane's own default.
- Inference: cheap lanes for mechanical work only until one real patch is accepted.

## Sources
- C:\Users\Abhinav\.claude\skills\hub-delegate\SKILL.md (undated, bans 2026-11-03, picks 2026-11-19)
- C:\Users\Abhinav\.claude\runner-hub.md (2026-11-04, 2026-11-19)
- C:\Users\Abhinav\.claude\hub-model-prompting.md (2026-11-04)
- Probes on nachi's PC, 2026-12-06
