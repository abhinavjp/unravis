Cost: 102,947 tokens, 6.2 min (fresh Sonnet, medium effort). Screenshots: shots/r2-clumsy/

Round 2 clumsy-user pass: 0 Blocker, 2 Major remain. No page errors in any run (1440x900, mouse and keyboard).

**Major 1: Windows Authentication accepts an empty server name.**
- Repro: `#sc=login:doctor`, reload, click "Change the sign-in", leave Server name empty, keep Windows Authentication, click "Save and check" (or "Test only").
- Result: "Not connected. SQL Server refused the recorder's Windows login NT SERVICE\UnravisBlackboxSql..." and offers "Find out why". That is a false diagnosis; nothing was entered to refuse. With SQL Server Authentication the same empty server correctly says "Type the server name first", so the two paths disagree.
- Screenshot: g-empty-windows-save.png (also f2-empty-save.png).
- Fix: run the empty-server check before the auth branch in formGo, for every auth type.

**Major 2: the port box accepts ports above 65535.**
- Repro: `#sc=two:doctor`, reload, type 70000 (or 99999999, cut to 99999) into the port box in step 2.
- Result: Copy is enabled, so the person can copy `config set probe.port 70000`, which can never be valid. The check is /^\d{2,5}$/; one-digit ports (1-9) are also blocked.
- Screenshots: e-port-junk.png, e-port-70000.png.
- Fix: validate 1 <= n <= 65535 and say "Use a number from 1 to 65535" in the Copy tooltip.

**Checked and OK**
- "Fix commands fail" ticked with "Run this for me...": shows "Windows ran it, but the change was refused. Nothing changed." plus "Try again". Check again afterwards still reports the recorder stopped. Double-clicking Ask Windows or Yes opens only one prompt.
- Closing the dialog during Run this for me: toast "The command ran. Open the check to confirm.", reopened status is fresh.
- Esc during the busy state backs out of the check view without errors.
- Rate limit: the 6th Check again gives "Too many tries in a minute"; "Skip 10 minutes" clears it.
- Switching scenario with the doctor open re-renders to the new state, no stale result or crash.
- Login form: wrong login gives "refused... Not saved". unravis_reader / Dummy-Pass-123 gives "Saved..." with "Check this PC". Switching to SQL Server Authentication shows user and password fields. Double-clicking Save does not duplicate the result. Esc inside a field returns to the check view and a second Esc to the status view.

**Not tested:** browser Back (the prototype never pushes history entries; harness limit).
**Minor, not blocking:** Esc inside the port box exits the whole check and discards the typed port.

**Verdict**
- Ship after fixing the two Majors; both are one-line validation fixes.
- Run-this-for-me, failure, close, rate-limit and scenario-switch paths are solid.
- No Blockers, no console errors.
