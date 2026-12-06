# GPT-6 family via Codex (model)
<!-- profile: kind=model; id=gpt-6-family; verified-on=2026-12-06; max-age-days=30; refresh-on=codex model list change, new gpt-6.x release, second probe run, codex version change -->

## Documented
- Source HARNESSES.md (probed 2026-11-25). Models: gpt-6.2-astra, gpt-6.2-sol, gpt-6.1-sol, gpt-6.1-terra, gpt-6-luna (starts at high); `gpt-6-astra` listed by CLI, not probed.
- Review probe, one 51-line synthetic file, 4 planted defects, 1 bonus, 2 decoys. ONE RUN EACH (n=1), rough ranking only:

| Model | Effort | Found | Bonus | Findings | Wrong | Time | Tokens |
|---|---|---|---|---|---|---|---|
| 6.2-astra | high | 4/4 | yes | 10 | 0 | 62 s | 27k |
| 6.2-sol | high | 4/4 | yes | 10 | 0 | 93 s | 18k |
| 6.2-sol | medium | 4/4 | yes | 13 | 3 contrived | 68 s | 28k |
| 6.1-sol | medium | 4/4 | yes | 7 | 0 | 66 s | 12k |
| 6.1-terra | medium | 4/4 | yes | 6 | 0 | 33 s | 31k |
| 6-luna | high | 3/4 | no | 5 | 1 backwards | 35 s | 41k |

- Implementation probe (one function, 6 tests, n=1 each): sol medium 29 s, terra medium 25 s, luna high 26 s; all 6/6, in scope. Too easy to separate.
- Picks (HARNESSES): terra medium = quick review or well-specified build; sol high = thorough review; 6.1-sol medium = low-noise review; astra high = hardest second opinion; luna high = mechanical edits only, not review.
- Prompting: Sol models follow scope words literally; ask for exhaustive output ("report every defect"); name paths; state verification.
- (P OpenAI, hub-model-prompting 2026-11-04) GPT-6.1 Sol effort low/medium(default)/high/xhigh/max, no none.

## Verified here
- 2026-12-06: gpt-6.2-sol low and xhigh, gpt-6.1-terra low all exit 0 on a trivial prompt; no behaviour difference shown.
- 2026-12-06: gpt-6.2-sol medium built a 1,267-line Node tool from a 4 KB brief (436 s, 40,316 tokens), first-pass accepted (n=1).

## Unknown
- Ranking stability: every row is n=1. Probe: rerun the review probe twice per model.
- Whether astra, luna and gpt-6.1-sol still exist on 0.166.0. Probe: trivial run per id.
- Effort acceptance for luna low and sol max/ultra. Probe: trivial run per effort.
- Cost per run: tokens only; no price.

## Effort guidance
- Documented (HARNESSES): medium for survey or mechanical work, high to trace one cause across files, xhigh for interacting causes.
- Verified n=1: sol medium found 4/4 but added 3 contrived findings; high had none. Triage contrived items.
- Inference: luna at high for edits with a test command only.

## Sources
- C:\Users\Abhinav\.claude\skills\delegate\HARNESSES.md (2026-11-25)
- C:\Users\Abhinav\.claude\hub-model-prompting.md (2026-11-04)
- Probes on nachi's PC, 2026-12-06
