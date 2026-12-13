Cost: 105,724 tokens, 4.9 min (fresh Sonnet, medium effort). Screenshots: docs/prototypes/reviews/blackbox-doctor-journey/shots/r1-first-time/

First-time-user review, round 1, of blackbox-doctor-journey. I drove the page in Chromium at 1440x900 through states Recorder stopped, Two problems, Recorder not installed and SQL service missing. In Recorder stopped I ran the full fix and recheck. SQL service missing and Recorder not installed I only opened to the Blackbox pop-up (drawer), not the doctor; I did not exercise "Run this for me…" or the Windows approval prompt, or the other journeys.
Shots: D:\Scratch\bbrel-proto\docs\prototypes\reviews\blackbox-doctor-journey\shots\r1-first-time\ (abbreviated S\ below).

**(1) Where am I, is my recorder OK?**
A red banner says "The recorder on this PC is not recording" (S\03-stopped.png). That part is clear. The page below it is full of healthy-looking numbers (508 requests, 98.4%) with no hint that they stop at 14:10. "This PC" is never said to mean the machine I am sitting at, and the pop-up lists three servers (web-a, web-b, web-e, S\14-twob-drawer.png).

**(2) What next?**
Find out why, wait, then one command to Copy (S\05). Easy for the Recorder stopped case only. Two problems is far harder (S\17-two-result.png).

**(3) Will I know it worked?**
Mostly. After Check again I got "Fixed. Nothing wrong found" and a green "Nothing needs you now" (S\12, S\13). Several things blunt it (below).

**Blocker**
1. Two problems, step 1 has no command and no button (S\17). "Find the port SQL Server listens on" says to look in "SQL Server Configuration Manager, TCP/IP properties". I would not know what that is or where to find it. There is no "when it worked" line. Step 2 then has a "port" box that gates its Copy button (Copy is disabled until a port is typed). Fix: tell me where to click, offer a button to find the port, or say "ask your IT person" with the note-for-admin button.
2. The recorder did not start, and nobody told me. I never saw an "unavailable" notice; the harness's plain PowerShell window also reported "Started UnravisBlackbox." with no admin rights (S\10). A real beginner would follow "Run as administrator" without knowing what it means. Fix: add a one-line "how to open PowerShell as administrator" (right-click Start, then Windows PowerShell (Admin)) next to the first command, and show what a refusal looks like.

**Major**
3. The ✓ appears on the step the moment I press Copy, before I have run anything (S\08). It reads as "done". Fix: show "Copied" only; the tick belongs to the recheck.
4. The "Fixed" headline contradicts its own subtitle: "Fixed. Nothing wrong found" with "2 could not run without administrator rights" (S\12). The two unchecked items stay unexplained: "SQL install record" and "Program folder rights". Fix: headline "Recorder is running again; 2 checks were skipped", with a plain reason for each.
5. Times disagree after the fix. "Checked 14:32" stays unchanged after the recheck, the card says "Last read 14:30", yet the recorder was just restarted. Also "Old gaps: 1 gap, longest 1.8 min" appears without saying the 14:10 gap is the stop I just fixed (S\13). Fix: show "Recording again since 14:33" and explain the gap.
6. Jargon with no gloss: Blackbox in the header (red dot, no explanation until the drawer's "In a nutshell" text), "probe.port", "enable-sql", "TCP/IP", "Observed P95", "4xx/5xx", "Could not check / Not in use, optional / Fine", "1 steps", "Recorder service" vs "Recording". The banner says "Part of the recorder needs you" while the pop-up says "The recorder cannot find SQL Server" and the drawer card says "SQL recording needs you". Three phrases for one problem. Fix: one phrase, glossed once.
7. The "unravis-blackbox doctor" Full check is buried inside the collapsed "Could not check" group (S\06). I would never find it. It says run it as administrator but not why. Fix: surface it when skipped checks exist.

**Minor**
8. The dialog is short for its content, and its heading is partly cut off once the guide panel is open (S\08). Fix: scroll position or taller dialog.
9. "Find out why" appears twice at once (banner and pop-up card) and means "check this PC", which I would not guess. Fix: "Check this PC".
10. "Run this for me…" is a link style, easy to miss, and "This PC only. Windows asks first." does not say what a Windows prompt looks like. Fix: show a screenshot or one line describing it.
11. Collapsed rows show only counts (2, 1, 4) with no hint of content. Fix: preview the first item name.
12. "Check again" and "Done" appear side by side after a fix with no cue which to press (S\12). Fix: make "Done" the only primary button.

**Verdict**
- Where am I: clear for a stopped recorder, vague for "Part of the recorder needs you".
- What next: one command and Copy works when you can open admin PowerShell; the SQL port step stops a beginner dead.
- Knowing it worked: Check again → "Fixed" works, but the premature ✓, mixed headline and stale times undermine trust.
- Wording: "this PC", "Blackbox" and the problem names change between banner, drawer and pop-up.
- Overall: good skeleton, not ready for first-timers until blockers 1-2 and majors 3-5 are fixed.
