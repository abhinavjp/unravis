# Claude Haiku 5.5 (model)
<!-- profile: kind=model; id=claude-haiku-5-5; verified-on=2026-11-25; max-age-days=90; refresh-on=new Haiku release, price change, first factory use with measured result -->

## Documented
- Source MODEL-EFFORT-POLICY.md (docs checked 2026-11-25). Id `claude-haiku-5-5`. Cheap tier for mechanical work.
- Price per MTok in/out: $0.10/$0.50; prompts over 100K: $0.50/$2.50. 20x cheaper than Sonnet 5.5.
- Thinking cannot be turned off on 5.5 models; it is billed as output.
- Claude Code docs: Haiku for simple subagents and read-heavy exploration.
- Policy uses (table): backlog bookkeeping, PR bodies, handoff notes (low); table-driven or golden test updates (low); lint, format, rebase conflicts (low); typos and link fixes (low); simple one-fact lookups (low); re-running a known UI audit and diffing the baseline (low); docs-only or backlog-only PR review (medium).
- Policy choice, not measured: do not use Haiku to review code. Needing judgment (priority, ticking on real data) goes to Sonnet medium.
- Drop-down rule: mechanical work (rename, baseline refresh, rebase, ticking boxes, formatting) goes to Haiku at low.
- model-allocation.md (2026-11-03): subagent packet must name file, symbol and test for Haiku to edit.

## Verified here
- No probe of this model has been run on this PC. Nothing dated. The policy has no head-to-head result for Haiku.

## Unknown
- Accuracy on factory mechanical tasks. Probe: run one baseline refresh and one backlog tick, diff against a Sonnet result.
- Whether docs-only review by Haiku misses real issues. Probe: seed a doc with 3 factual errors, count catches.
- Token overrun risk from always-on thinking at `low`. Probe: log usage on three mechanical tasks.
- Per-subagent effort support in installed Claude Code. Probe: spawn with effort low, check the record.

## Effort guidance
- Documented: `low` for all mechanical tasks above; `medium` only for docs-only or backlog-only PR review.
- Documented: if a task needs a judgment call, move to Sonnet medium; do not raise Haiku effort to cover it.
- Inference: none beyond policy.

## Sources
- D:\Scratch\factory-init\docs\ci\MODEL-EFFORT-POLICY.md (2026-11-25)
- C:\Users\Abhinav\.claude\model-allocation.md (2026-11-03)
