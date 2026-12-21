# Research: create-case wizard (BL-AUD-005)

## 1. Goal and real data
Owner (20 Nov): "Why does the UI as whole of this whole case creation looks really ugly". The goal is one coherent, calm create flow. Real data: `CreateWizard.svelte` (Name, Sources, Review), `wizardCopy.ts`, `wizardSourcesCopy.ts`, `wizardCreateCopy.ts`, `discoverCopy.ts`; name 2 to 80 characters, optional environments (comma list, chips), optional case key (12+ characters, repeat), scan of this PC (Web server, Windows, App logs, Databases, Live; chips Needs administrator, Large), add MongoDB, SQL Server, Redis, files, review with window, notice, host picking, progress, per-file result table. Confirmed in code: only the Name step was ever restyled (BL-173 was font only).

## 2. What similar screens do
- Stripe and Linear onboarding: one centred card, one question group per step, one solid primary button, step trail above.
- GitHub "new repository": a single form, label above field, hint under, error replaces the hint.
- Datadog agent install: a numbered list of what was found with a status per row, nothing hidden behind tabs.
- Windows Setup: Back and Next fixed bottom right, a short line saying why Next is off.

## 3. Patterns to copy
Connected stepper with done ticks; fields in one column with a fixed label, hint, error rhythm; found sources as checkable rows with one status sticker each; the summary as a two-column list; the button row inside the card, not floating.

## 4. Patterns to avoid
Four shades of grey text on one screen; bare outlined boxes inside outlined boxes; chips that look like buttons (Unravis rule: outline = press me, sticker = information); a second primary button; a wall of hint paragraphs.

## 5. Visual style
ADHD defaults: one solid accent button per screen, hints 13 px grey one line each, groups separated by space not borders, calm dark default, light supported, state stickers soft filled with no outline.
