# Homestretch: streak per base branch, research note

## 1. Goal and real data
The Local checks fold shows one streak: how many pull requests in a row (newest first) have the same result locally and on GitHub, out of a gate of 20. The compare report now also carries `streakByBase` ({"develop":1} today; master is absent, meaning 0). The user wants the count per base branch next to the overall count, so a develop streak is not hidden by one master disagreement. Real data: report of 2026-12-02 (streak 1, gate 20, develop 1, 6 disagree).

## 2. What similar screens do
Confirmed sources were not fetched for this small slice; entries marked from memory.
- GitHub branch protection and Actions status badges: one status per branch, shown as a list. From memory.
- Buildkite and CircleCI: a per-branch pass rate beside the overall rate. From memory, unconfirmed.
- Segmented progress bars with "n of m" text: common for a count toward a target.

## 3. Patterns to copy
- One row per scope: label, bar, "n of 20" in words and numbers (never colour alone, [WCAG 1.4.1](https://www.w3.org/WAI/WCAG22/Understanding/use-of-color.html)).
- Overall row first, branches below, same bar so rows compare at a glance.
- The existing bar, tokens and fold stay; one added heading and one help sentence.

## 4. Patterns to avoid
- A table or chart for two numbers.
- A new tab or screen: the fold already holds this fact.
- Per-base "restarted by PR N": the report does not record the base on disagreements.

## 5. Visual style
Same segmented bar as today, one per row; label left, count right; a muted help line; no new colours.
