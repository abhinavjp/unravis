# Claude Sonnet 5.5 (model)
<!-- profile: kind=model; id=claude-sonnet-5-5; verified-on=2026-11-25; max-age-days=90; refresh-on=new Sonnet release, price change, effort default change, Claude Code version change -->

## Documented
- Source MODEL-EFFORT-POLICY.md (docs checked 2026-11-25). Id `claude-sonnet-5-5`; factory default for grooming, building, tests, normal PR review, UI audit, research, docs, CI fixes.
- Price per MTok in/out: $2/$10. Cache reads about 5 percent of input ($0.10). Opus 5.5 is 2x per token; Haiku 5.5 is 20x cheaper.
- Thinking is billed as output and cannot be turned off on 5.5 models. Effort is the cost lever.
- Default effort is `high` on the models overview and choosing-a-model pages but `medium` on the Claude Code model-config page. Set effort explicitly.
- Rate limits are per model class (Sonnet 5.5 and Opus 5.5 separate). Spend cap error `enforced_spend_limit_reached` has no retry-after: stop, do not retry.
- Claude Code docs: Sonnet handles most coding; subagents default to low effort.
- Repo evidence, n=1 (PR 238, briefs differed): Sonnet found two logic bugs Opus did not list; Opus found the attacker-class gaps (path races, UNC paths, forged log events) Sonnet missed. Reading: good at logic, weaker at attacker analysis.
- For Sonnet 5 (not 5.5) hub-model-prompting 2026-11-03 gave (I) only: apply the Opus patterns (explicit scope, no redundant verification asks, brevity ask); medium for well-specified packets.

## Verified here
- No probe of this model's behaviour has been run on this PC. Nothing dated.

## Unknown
- Which default effort Claude Code applies in this factory. Probe: run a subagent with no effort and read its transcript or settings.
- Whether Claude Code honours per-subagent `effort`/`model` in the installed version. Probe: spawn one with effort set, check the record.
- Token use versus Opus 5.5 at equal effort: no number. Probe: same task, both models, compare usage.
- Review accuracy on risky code beyond n=1. Probe: a seeded-defect file like the Codex review probe.

## Effort guidance
- Documented (policy table): medium for build, tests, research, CI fix; high for grooming/spec, normal PR review, multi-file or unfamiliar code; low-medium for docs.
- Documented: raise effort before raising model; `max` only with an eval; `xhigh` for 30+ minute work.
- Documented: pick effort at task start; changing it mid-session can invalidate the prompt cache.
- Escalate to Opus (high) when the diff is on the risky list or two fix rounds fail on one bug.

## Sources
- D:\Scratch\factory-init\docs\ci\MODEL-EFFORT-POLICY.md (2026-11-25)
- C:\Users\Abhinav\.claude\model-allocation.md (2026-11-03)
- C:\Users\Abhinav\.claude\hub-model-prompting.md (2026-11-03)
