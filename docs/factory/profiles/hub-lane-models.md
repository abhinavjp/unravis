# Hub lane models (model)
<!-- profile: kind=model; id=hub-lane-models; verified-on=2026-12-09; max-age-days=30; refresh-on=hub lane list change, any lane job result, vendor model release -->

Tags: (P) primary, (S) secondary, (I) inference. Lane names are from 2026-11-04 and mostly gone by 2026-11-19; the 2026-12-09 probes below are the current facts.

## Documented
- kimi-k3 (droid lane): (P Moonshot) effort low/high/max, default max, so slow; (S) always-on thinking, eager to act, so give hard file limits; (S) 1M ctx but FW route about 128K (I); timeout 2400+. Factory 1.2x (P).
- glm-5.x: (P Z.ai, Cursor docs) GLM-5.3 reasoning cannot be disabled, default max; (P Factory) 0.56x. (I) cheap bulk packets, tight spec, timeout 1800+. Remote cheap lane glm-5.2 via commandcode is a 2026-11-19 pick, no tips known.
- composer-2.5 (cursor): (P Cursor) RL-trained for tool use, file edits, terminal; no effort levels; (S) 200k ctx. (I) quick concrete edits, weak for design or review.
- nemotron-3-ultra (kilo, free): (P NVIDIA) 550B/55B active, up to 1M ctx, reasoning budget control; (P Factory) 0.24x. (I) scratch only, never sole reviewer; free tier may log prompts, rate limits.
- deepseek V4.1 Flash: (S) 1M ctx, reasoning shares the max_tokens budget; no official page found. (I) cheap mechanical work.
- grok: Grok 4.6 (P xAI) 500K ctx, effort low/medium/high default/xhigh; 6 of 34 jobs failed in 24 h (2026-11-04); (I) third-opinion reviewer. Grok 4.7 via Cursor (HARNESSES, docs, not probed): review and harder reasoning.
- mistral: no profile data in sources. `pi-nvidia-mistral` is a review pick only (hub-delegate 2026-11-19); bare droid mistral-large-4 was paused 2026-11-04.
- All: droid ignores `-r` for custom models (P Factory); write a work order with exact files; verify every patch.

## Verified here
- 2026-12-06 probe, lane pi-explabs-deepseek-v4-1-flash: answered "OK" (job 104842, n=1).
- 2026-12-09 probe, lane warp-claude-5-5-sonnet-medium: job 105864 OK; its real packet job 105851 gave a patch that applied and passed tests. cmd: `hub-job.mjs submit --lane L --prompt-file probe.md --timeout 300` + `wait`
- 2026-12-09 probe, lane gumloop-kimi-k3: job 105865 OK, but real packet job 105852 ended "done" with an EMPTY patch. cmd: `hub-job.mjs submit --lane L --prompt-file probe.md --timeout 300` + `wait`
- 2026-12-09 probe, lane pi-nvidia-mistral: job 105867 OK, model id not exposed. cmd: `hub-job.mjs submit --lane L --prompt-file probe.md --timeout 300` + `wait`
- 2026-12-09 probe, lane claude-it-sonnet: job 105866 timed out (exit 143); real packet job 105853 failed empty. Unreliable. cmd: `hub-job.mjs submit --lane L --prompt-file probe.md --timeout 300` + `wait`
- 2026-12-09 lane list (`hub-job.mjs lanes`): warp, gumloop, pi, agy, manus lanes ok; most claude-* personal lanes fail; droid-az-* absent.

## Unknown
- Quality of any lane on real packets. Probe: one small packet with tests per lane, reviewed locally.
- Which of these models are reachable today. Probe: hub `lanes`.
- Mistral model identity and behaviour. Probe: trivial job, ask it to print its model id.
- K3/GLM actual effort on hub lanes. Probe: compare tokens on a repeated prompt.

## Effort guidance
- Documented: K3 and GLM-5.3 run at max by default (slow); Composer has none; Grok 4.6 default high.
- Inference: none of these is selectable per job on the hub; choose by lane.

## Sources
- C:\Users\Abhinav\.claude\hub-model-prompting.md (2026-11-03, 2026-11-04)
- C:\Users\Abhinav\.claude\skills\delegate\HARNESSES.md (2026-11-25)
- C:\Users\Abhinav\.claude\skills\hub-delegate\SKILL.md (2026-11-19 picks)
- Probe on nachi's PC, 2026-12-06
