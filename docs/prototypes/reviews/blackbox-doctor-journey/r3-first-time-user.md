Cost: 81,611 tokens, 3.5 min (fresh Sonnet, medium). Shots: shots/r3-first-time/. No Blockers, 2 Majors.
Worked: the skipped box and its one button are understood before pressing; Windows prompt marked SIMULATED; No gives "You did not approve it. Nothing ran." with Ask again and a copy fallback; stopped button explains "only starts the recorder service"; SQL list ticks itself after Yes on step 1.
Major 1: "Mark it done" claims something the app has not seen; the step turns into a green tick with "Done. The check saw it." Fix: different state for self-marked steps, drop the line, do not count them as done.
Major 2: the grant step is full of jargon and does not say what stops working until it is done. Fix: one plain line for whoever looks after SQL Server, note-for-admin button prominent, "Until then, SQL is not recorded; everything else is."
Verdict: consent and No handled well; "Mark it done" breaks the "how do I know it is done" promise; fix both Majors.
