# keeper-handover: triage of round 1 (newbie, clumsy, goldfish) and design gate run 1

One fix round, applied 7 Dec 2026. F = fixed, R = rejected with reason. Wording changes only, plus prototype bugs; layout and flow are unchanged.

## Wording and content (newbie, goldfish)
- F "Windows approval box never shown / is Yes right": note and waiting text now say "choose Yes in the box that appears / that asks to allow changes".
- F "Blackbox and helper never explained": help text and how-line 1 explain the Blackbox and why Windows approval is needed.
- F "does not save" vs "sealed copy": now "Unravis does not keep it" and "Only the Blackbox keeps a protected copy".
- F alarming "other programs could read": reworded to "as with any password typed here".
- F "the pack": one line says what it is.
- F Cancel and what happens at the end of the wait: waiting text covers both; the clock is 2 minutes (m:ss), not 20 s.
- F helper-changed read like a virus warning: adds "your login was not sent anywhere" and who to tell; primary disabled.
- F password kept after a failure: failure messages say "Your details are still here".
- F "Press the button again" vs "Try again": now "Press Try again".
- F Login database unclear: hint added. Test only unclear: help text says it starts and keeps nothing.
- F Done: says where the login lives and that Open status lets you stop it.
- R "Not read" chip, "skip verification", "certificate file": existing product words, out of scope here.
- R LocalPC header: the app's real header. R Back closes the dialog: real footer.
- R Blocked today still looks usable: it is a comparison state, not built.

## Prototype bugs (clumsy)
- F two answers at once after Test only, Mongo/Redis reset of fields, countdown restart on where toggle, password carried to a new connection and Show password left on, double-click cancel, empty address starts, X mid-wait only cancels, focus lost, Enter in a field does nothing, reopened Done dialog, password typed into the address, dark theme off screen on phone, small tap targets, form squeezed on phone.
- F Start recording in blocked state is not announced: strip is now `role="alert"`.
- R Esc on a closed select: native browser behaviour.

## Design gate run 1 (P1)
- F dead How link while waiting (controls locked individually, link stays live; the note is also hidden while waiting).
- F 20 s clock replaced by the real 2-minute wait.
- F amber chip beside a calm status while waiting: neutral chip.
- F Done leaves the form: form hidden in Done.
- R Back and X both close in Ready: Back is the app's real button.

## Design gate run 2 and checks
Re-rendered at 1440 and 390: no horizontal overflow in 9 states, no console errors, flow ready to waiting (2:00) to done verified in a browser.
