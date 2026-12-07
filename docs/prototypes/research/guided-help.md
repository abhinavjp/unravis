# Research: guided help in the Blackbox status pop-up

## 1. Goal and real data
Help shows only when a check fails or a permission is missing, one step at a time; all green costs 0 words. Triggers: SQL Server login lacks a permission, Redis or MongoDB auth failed, a Windows service is stopped. The pop-up already is one aria-modal dialog with in-pop pages, Back, and a "Copy a note for the server admin" button.

## 2. What others do
- [NN/g progressive disclosure](https://www.nngroup.com/articles/progressive-disclosure/): staged steps suit little interdependence; too many steps means navigation.
- [NN/g tutorials study](https://www.nngroup.com/articles/mobile-tutorials/): tutorials and overlays made tasks feel harder; prefer just-in-time help.
- [GOV.UK task list](https://design-system.service.gov.uk/components/task-list/): any order, several sittings; wrong for a fixed order.
- [GOV.UK step by step navigation](https://design-system.service.gov.uk/patterns/step-by-step-navigation): journeys in a fixed order, but not inside a service.
- [Carbon progress indicator](https://carbondesignsystem.com/components/progress-indicator/usage/): 3 or more linear steps, fine in a modal.
- [Carbon toggletip](https://carbondesignsystem.com/components/toggletip/usage/): not for critical or required workflow content.
- [Microsoft dialogs and flyouts](https://learn.microsoft.com/windows/apps/design/controls/dialogs-and-flyouts/): dialog interrupts; inline for spot errors.
- [Microsoft teaching tip](https://learn.microsoft.com/windows/apps/design/controls/dialogs-and-flyouts/teaching-tip): not for errors; users read 3 to 5 words.
- [Shopify setup guide](https://shopify.dev/docs/api/app-home/patterns/compositions/setup-guide): expandable steps, progress count (no Stripe or Vercel docs found).
- [Datadog Agent install page](https://www.datadoghq.com/blog/datadog-agent/): shows a newly detected Agent at once, which is "check again".
- [Windows UAC](https://learn.microsoft.com/windows/security/application-security/application-control/user-account-control/how-it-works): one consent prompt on a dimmed desktop.
- [W3C COGA](https://www.w3.org/TR/coga-usable/): "Separate Each Instruction", "Make Each Step Clear". [APG modal](https://www.w3.org/WAI/ARIA/apg/patterns/dialogmodal/): focus in, Esc closes, focus returns.
- Not found: Material 3 stepper guidance, Windows "Get help" flow docs.

## 3. Comparison (2 good, 1 partial, 0 poor; my judgement)
Need = only when needed. One = one step at a time. Load = low load. A11y = keyboard and screen reader. NoMod = no modal on modal. Copy = safe script copy.

| Pattern | Need | One | Load | A11y | NoMod | Copy | Sum |
|---|---|---|---|---|---|---|---|
| Inline step card under the failed check | 2 | 2 | 2 | 2 | 2 | 1 | 11 |
| Step page inside the existing pop-up | 2 | 2 | 1 | 2 | 2 | 2 | 11 |
| Separate "fix it with me" modal | 2 | 2 | 2 | 2 | 0 | 2 | 10 |
| Stepper showing all steps | 2 | 1 | 1 | 2 | 2 | 2 | 10 |
| Accordion (any step first) | 2 | 0 | 1 | 2 | 2 | 2 | 9 |
| Slideshow (no source) | 2 | 2 | 1 | 1 | 2 | 1 | 9 |
| Small popover | 2 | 1 | 1 | 1 | 1 | 1 | 7 |
| Coach marks | 1 | 2 | 1 | 1 | 0 | 0 | 5 |

The inline card has no navigation but is cramped for a script at 390 px. The step page has room and survives a trip to the admin tool. Popovers and coach marks are transient, so a script can vanish.

## 4. Recommendation
One "fix steps" family, two skins. Only the current step is in the page. "I did it, check again" decides what follows: same failure stays and says what is still wrong, a different failure shows the matching step, a pass closes the card with a tick. Done steps shrink to one tick line. Focus moves to the step heading and a polite live region says "Step 2 of 2".

1. SQL Server permission: step page in the pop-up (existing `sql-grant` screen), 2 steps.
```
Give the login access   Step 1 of 2   Reason: it cannot read health data.   [script] [Copy script] then [Next]
Step 2: A SQL Server admin runs the script.   [Copy note for admin]   [I did it, check again]
```
2. Redis auth failed: inline card; the check separates "wrong password" from "no rights" and shows only that step.
```
(!) Redis refused the password.   Step 1: Enter the password.  [field]  [I did it, check again]
(only if no rights) Step 2: the Redis admin runs this.  [command]  [Copy command]  [I did it, check again]
```
3. MongoDB auth failed: same inline card.
```
(!) MongoDB refused the sign-in.   Step 1: Enter login and password.  [fields]  [I did it, check again]
(only if not authorised) Step 2: [script] [Copy script] [I did it, check again]
```
4. Windows service stopped: inline card; step 2 appears only if step 1 fails or is refused.
```
(x) <service name> is stopped.   Step 1: [Start service]  (Windows asks for your OK)
Step 2: Open PowerShell as administrator, paste.  [command] [Copy command] [I did it, check again]
```

Copy budget per step, code excluded: title 6 words or fewer, one reason sentence of 20 or fewer, one instruction sentence of 20 or fewer, buttons 3 words or fewer except the fixed "I did it, check again", 45 words visible at most, script 6 lines at most. Jargon goes behind "?".

Safe copy: read-only visible text, copied text equals shown text, "Copied" is announced, no real secret (use `<password>`). Prefer no trailing newline so a paste does not run itself (judgement).

Idempotent scripts: safe to run twice, for example `IF NOT EXISTS (SELECT 1 FROM sys.server_principals WHERE name = N'unravis') CREATE LOGIN [unravis] ...; GRANT VIEW SERVER STATE TO [unravis];`.

Visual style: one calm card, one focal step, icon plus word, tick lines, no carousel or overlay.

## 5. Open decisions for the owner
1. After "I did it", should the pop-up remember the step when reopened later? Recommended: yes, for the session.
2. May Unravis try the service start itself (one UAC prompt), or only show the command? Recommended: try it, command as fallback.
