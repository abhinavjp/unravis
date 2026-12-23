# Research: Blackbox doctor ("Check this PC")

Date: 2026-12-11. Screen type: a read-only health check that lists several dependencies, each ok or not, with the real reason and ordered fix steps. Backlog item BL-1101.

## 1. Goal and real data
In 5 seconds a first-time investigator can say: is the recorder OK right now, what is wrong, what do I do first, and what this check does not cover. Real data: the JSON of `unravis-blackbox doctor --json` (docs/blackbox/DOCTOR.md): verdict (healthy, degraded, failing, unknown), elevated flag, and 12 checks, each with state (ok, warn, fail, unknown, skipped), a reason word, a plain `say` sentence and ordered `fix` steps. Sentences and steps in the prototype are copied from the closed registry in `internal/blackbox/doctor.go`. The doctor changes nothing, so every fix is text to copy.

## 2. What similar screens do
- **flutter doctor**: one line per check with a status mark, detail behind `-v`, and an install hint under each failing line. [Flutter Doctor](https://www.packtpub.com/en-de/product/flutter-cookbook-second-edition-second-edition-1-9781803245430/chapter/getting-started-with-flutter/confirming-your-environment-is-correct-with-flutter-doctor)
- **flutter_app_doctor**: one headline verdict with a warning count; a skipped check is shown as skipped, never as failed, so a missing input is not blamed. [pub.dev](https://pub.dev/packages/flutter_app_doctor)
- **Homebrew `brew doctor` and Chrome Safety Check** (from the vendors' public docs as known, not re-fetched): a list of checks, problems first, one action per problem.
- **Windows troubleshooters and Datadog agent status** (as known, not re-fetched): a text report in sections; Datadog is thorough but a wall of text, the opposite of what we want (see status-overview.md).
- **Our own status pop-up** (research/status-overview.md): health headline, then one card per area, fix next to the problem.

## 3. Patterns to copy
- **One verdict at the top**, with the count of things that need you ("1 thing needs you"). Single focal point.
- **Problems first, healthy checks collapsed** into one quiet row ("9 checks fine"), opened on demand.
- **Skipped is its own state** with its own icon, never ok and never failed; it says why and what to do (run as administrator).
- **Numbered fix steps with a copy button per command.** Order is the order that works; a person does step 1 then step 2.
- **A "what this check does not cover" line** (read-only, local only, this PC only) so an all-green screen is not over-trusted.
- **Icon shape plus word plus colour** for state (tick, triangle, cross, dash, question mark). WCAG 1.4.1.
- **Low cognitive load / ADHD basics**: one primary action, short chunked cards, progressive disclosure, predictable layout, warn before anything that changes things, no countdowns or auto-refresh. [St Andrews guide](https://digitalcommunications.wp.st-andrews.ac.uk/2025/02/12/designing-for-users-with-adhd/), [Salesforce neurodiversity](https://www.salesforce.com/blog/design-for-neurodiversity-slds/)

## 4. Patterns to avoid
- A fix button that changes something on a server (the doctor is read-only; the screen would lie about what it does).
- One long report with equal weight for ok and broken lines.
- Raw reason words (`not-installed`) as the headline; keep them as small secondary text.
- Offering a step whose precondition is missing (DOCTOR.md rule 6); steps stay in the registry order.
- Blocking on wide folder rights: warn only (DOCTOR.md rule 3).

## 5. Visual style
Same dark panel, tokens, fonts and outlined buttons as the approved Blackbox status prototype, desktop first (no phone view work). One verdict banner, a short numbered list of problem cards sorted by severity, healthy checks collapsed, icon plus word plus colour, mono boxes with a Copy button for commands, jargon behind "?".

## 23 Dec 2026: what is recorded (BL-1177)

Reused the pass above (under 30 days old). New only: the recorder's `collections[]` list (21 recorder groups, 8 areas). Applied: broken things first with their fix, one tile per area, healthy detail behind a click, one card for a stopped recorder instead of one per collection. Prototype: `docs/prototypes/blackbox-doctor-collections/`.
