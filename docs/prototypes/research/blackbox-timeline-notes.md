# Research: Blackbox timeline recorder notes (screen type: event timeline with recorder notes)

Date: 2026-11-30. One pass, standard search. Goal: plain wording for two kinds of recorder note on the Blackbox "What happened" list: `throttled` (BL-826, held back under pressure) and `scheduled` (BL-842, read less often by design).

Real data: the recorder's own fixed formats (`throttled` detail `<reason>:<group>`, `scheduled` detail `<group>:<seconds>`), the real group names and plain titles from `web/src/lib/blackboxCatalogue.ts`, and the real restart rows from the Blackbox charts snapshot. No live UK-01 notes exist yet (nothing runs with this build there).

## What similar screens do
- [Elastic Fleet agent health](https://www.elastic.co/docs/reference/fleet/agent-health-status): separates states reported at once (Unhealthy) from states derived after a rule is met, with logs one click away. Fits: "by design" and "held back" are different kinds of state and must not share a word.
- [Actian agent status](https://docs.actian.com/integrationagent/3.0/User/MonitoringAgentStatus.htm), [N-able agent status](https://documentation.n-able.com/N-central/CMMC/userguide/Content/Services/Services_AgentStatus.html): labels are time-based ("not reported in 3 hours"), not cause-based. Avoid: a reader sees a gap and cannot tell if it is a fault. Our `scheduled` note exists to say "this gap is normal".
- [Huawei Cloud Eye circuit breaker](https://support.huaweicloud.com/en-us/ces_faq/ces_faq_0041.html): a protective pause is explained with its trigger and length. Fits `throttled`: say what held it back and for how long it can last.
- No source found for how Datadog or Grafana word intentional rate limiting; not claimed.

## Low load and ADHD-friendly ([St Andrews](https://digitalcommunications.wp.st-andrews.ac.uk/2025/02/12/designing-for-users-with-adhd/), [COGA summary](https://accessibilitychecker.org/blog/neurodivergent-ux-design))
Progressive disclosure, consistent layout, chunking. Applied: routine "by design" notes collapse into ONE quiet line, never one row per hour; the rows that need attention stay few and in the list.

## Patterns to copy
1. By-design notes are quiet (grey, one collapsed line); held-back notes are visible rows with an icon and a warn tone.
2. Each note names the part in plain words (the catalogue title), never the code name.
3. Reason words are a short chip; the full sentence sits behind a "?".

## Patterns to avoid
- One list row per hourly note (floods the 60-row list).
- The words "throttled", "cadence", "optional group" on the first screen.

## Visual style
ADHD-friendly default: one focal point (the list), icon plus tone plus words (never colour alone), numbers over prose, progressive disclosure for the by-design line and the "?" help.
