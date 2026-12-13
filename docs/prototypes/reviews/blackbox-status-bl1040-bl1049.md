# Goldfish round 1 on the Blackbox status prototype (BL-1040 and BL-1049 states), 10 Dec 2026
Cost: about 150,000 tokens, 40 min (reviewer's estimate; fresh Sonnet, medium).
Fixed in the prototype (hub job 106668): another-server warning loop with default Off (blocker); contradictory warning sentences; "Recording from this PC to..." note; restart wording ("you do not need to do anything", Windows Services steps instead of "Services >"); source cards say "Last known:" while restarting/unreachable; Open charts disabled while restarting; the Start recording confirmation no longer vanishes after 5 s.
Parked as separate backlog items (found on states that existed before this work, not part of BL-1040/1049): "Charts appear after the first reading" shown while the recorder is stopped; Disk space "All fine" over a low-space drive and an unreadable share; SQL "Give the login access" says Step 1 of 2 with no step 2 and no "check again" button; "Fixed. Redis is recording." shown twice and "Next: choose what to record" wording; "View only" badge unexplained; "?" help buttons; jargon list (service, TLS, CA file, SSMS, redis-cli, Query Store, NonWindows, profiler); Redis on another server is a dead end (no button); empty gaps in the "Not set up" drawer.
Rejected: the Windows prompt text appears before the action (existing guidance); the yellow bar findings (prototype chrome).

# Round 2 (fresh Sonnet, medium), same night
Cost: about 160,000 tokens, 30 min. No blocker. Majors and how they were handled (hub job 106680, precheck FAIL 0, first screen 120 words):
- Restart text contradicted its own timer: now follows the timer (under 60 s / 60 to 90 s).
- Over 90 s: not-set-up cards said "Nothing is broken" under a red box: now "Cannot check right now: the recorder is not answering."
- Disabled "Wait until the restart finishes" was wrong for the Windows wait and for the failed restart: three own reasons; Windows wait gets "Try again".
- Results of Test only / Save and check sat in a squeezed footer: now inside the scrolled form under Encryption.
- "Passed" did not say address, Encryption, or that nothing was saved; "Failed" did not say the old connection still records: fixed.
- Name does not match did not say which names: now names both.
- Warning words and layout: jargon replaced, warning sits below the four radios.
Rejected or parked: words TLS / CA file stay (explained by the hint line); the yellow bar findings; time stamps in the prototype data.
Third round: not run (cap is two); the build is checked by the fidelity gate. Approval: nachi was asleep; the prototype is accepted under the overnight authority and is listed in the morning list for his review in rc.89.
