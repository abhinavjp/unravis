Cost: not reported by the tool (fresh Sonnet, medium effort, read-only)

CLUMSY-USER REVIEW, round 2 (final), 4 Dec 2026, whole-connection build. Condensed from the reviewer's reply; triage in blackbox-status-triage-r6.md. No console errors, no mobile overflow.

## Findings
1. [major] Redis/MongoDB refused: the whole form can open without the user and password typed in the guide (carryTyped reads only g-pw and g-usr). Many-problems: picking saved connection r1 and Save and check repeats "still refuses the saved password".
2. [major] A saved-but-untested connection that then fails its check keeps saying saved and fine; the card lacks the whole button and address hint.
3. [major] SQL No login / permission missing: text says "Sign-in saved... still cannot read" while the headline says "No login", and an address hint shows although the address was reached.
4. [major] Refused states: "This could also be the wrong address or port." shows on refused guides although refused means the server answered.
5. [major] Typed password lost on Esc, Back or x without warning.
6. [major] Whole form validation: http://x, "mongodb://" alone or whitespace accepted; field errors stay after editing.
7. [minor] "Change the address" and "Change the whole connection" side by side look alike; saved/ok cards say "Change connection".
8. [minor] Clicks within about 400 ms of a screen change are ignored with no feedback.
9. [minor] Double-click on Save and check can run a second check; disable while running.
10. [minor] "Saved. Redis saved. Connection works." says Saved twice.
11. [minor] Switching the problem with the whole form open keeps labels of the old problem.
12. [minor] Empty password passes in the simulation.
13. [minor] Focus does not return to the opener after Esc.
14. [minor] 390: whole button can fall below the fold in a long card.
15. [minor] Long, emoji or newline server names accepted and widen the card.

Worked well: whole button next to the targeted fix on every failed card with the same wording; Save and check / Test only consistent; flow reaches "what is recorded" with Change and Done; Back, Esc and x step out one level.
