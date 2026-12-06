# Claude Opus 5.5 (model)
<!-- profile: kind=model; id=claude-opus-5-5; verified-on=2026-11-25; max-age-days=90; refresh-on=new Opus release, price change, effort default change, Opus 5.5 prompting guide read -->

## Documented
- Source MODEL-EFFORT-POLICY.md (docs checked 2026-11-25). Id `claude-opus-5-5`. Owner rule: Opus only when risk is really high.
- Price per MTok in/out: $4/$20 (2x Sonnet 5.5). Fast mode is 2x ($8/$40): do not use. Cache reads $0.20.
- Thinking cannot be turned off on 5.5 models; it is billed as output.
- Claude Code reports Opus 5.5 at `medium` matches or beats Opus 5 at `high` on coding evals (policy, from Claude Code docs).
- Use for: security, crypto, credentials, data-loss review; performance-critical review; release, setup, uninstaller, updater; spec/plan on those; last resort after two failed Sonnet fix rounds.
- Repo evidence, n=1 (PR 238): Opus found attacker-class gaps Sonnet missed; later rounds ended CLEAN. Opus is not only for security (PR 228 review found 1 High and 4 Medium in a CLI change), but that does not justify Opus for all CLI work.
- Prompting for Opus 5 (primary Anthropic page, read 2026-11-03; 5.5 deltas NOT read): give the full spec up front; it widens scope, so state the intended scope; narrates and writes long, so ask for brevity; delegates to subagents readily; drop "double-check" lines; in reviews do not say "only high severity", it obeys literally and reports less, so ask for all findings with severity labels.
- Factory multiplier 1.6x for opus-5-5, default effort medium on droid (P docs.factory.com, 2026-11-03).

## Verified here
- No probe of this model's behaviour has been run on this PC. Nothing dated.

## Unknown
- Opus 5.5 specific prompting guide: not read. Probe: read the Anthropic Opus 5.5 prompting page and diff against the bullets above.
- Token use versus Sonnet 5.5 at equal effort: no number. Probe: same task, both models.
- Whether Opus review lowers escaped defects, beyond n=1. Probe: seeded-defect security file, Sonnet versus Opus.
- Default effort in Claude Code here. Probe: read subagent/session settings.

## Effort guidance
- Documented: `high` for security, crypto, data-loss and performance review; `xhigh` only for long multi-file attacker analysis or when a MUST survives round 2 (fresh reviewer).
- Documented: round 3 on the same area uses Opus even if Sonnet started; never below Opus for the security class.
- Documented: `max` only with an eval showing headroom; it can overthink.
- Inference: `medium` is probably enough for a design read of one flow; unmeasured.

## Sources
- D:\Scratch\factory-init\docs\ci\MODEL-EFFORT-POLICY.md (2026-11-25)
- C:\Users\Abhinav\.claude\hub-model-prompting.md (2026-11-03)
- C:\Users\Abhinav\.claude\model-allocation.md (2026-11-03)
