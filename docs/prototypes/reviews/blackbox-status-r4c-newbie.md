Cost: ~170k tokens, ~25 minutes (fresh Sonnet, medium; run 4 Dec 2026, on the flow-continuity build)

NEWBIE REVIEW, round 1
Reviewer: fresh Sonnet, effort: medium

Setup notes (not findings). Used the "All fine (made up)" data. Screens reached: Blackbox status card, Open status panel, SQL Server tile, Redis tile and its Change connection, Recorder tile, "Case: add Redis (proposal)". I could NOT find the Place Blackbox wizard (SQL step, Record step) anywhere on the page. I tried every data and made-up-problem button, every tile, the top "Blackbox" link, the "?" prototype help, and the Recorder panel (including the stopped state). Part B is unreviewed for that reason. The only trace of it is the Recorder panel text "Choose single counters in the SQL step" and the "?" help text "MongoDB has no row in the Place Blackbox wizard".

## Tasks
1. Partly: "Standard" is pre-selected (filled radio and the "Now: Standard" chip). Its card says "The 13 Windows counters and the 7 always-on checks." Nothing says Standard is the light, low-effort option. I only reached that by finding "Load: Light." in the sentence under the cards, and I had to open the folded "What to record" first. Once opened, nothing in the radio row says whether I have saved this or the page just started this way. The only saved cue is the chip "Now: Standard".
2. Partly: I ticked "Text of the heaviest queries". The cost is only the word "Heavier" (a badge on the row, and "Load: Heavier." in the summary line). It has no number, no time, no percent, no "how much slower", and the words "Light/Medium/Heavier" are never explained. Two ticks came on: "Also ticked Heaviest queries, which it needs." That note sits below the row, outside the visible part at both 1440 and 390 (the sticky "Not saved yet / Save / Discard" bar covers the bottom). The summary says "Custom, based on Standard: 2 changes ... 2 extra checks". The slow-queries-text warning ("Query text can show what people searched for or typed...") is about privacy, not server cost. My cost worry is not answered.
3. Partly: the cause is written ("Also ticked Heaviest queries, which it needs."), but it is far from where I clicked and hidden below the sticky bar. The Starting point radios also flipped to "Custom" by themselves. Undo options: "Start over from Standard" (appears only in Custom), "Discard", or untick. Unticking "Heaviest queries" silently unticks the Text row too ("Also unticked Text of the heaviest queries, which needs it."). When my ticks matched a preset again, the radio jumped back to "Standard/Everything" and the "Start over" link vanished, with no message about it.
4. Partly: two places exist. (a) Status panel, Redis tile, "Change connection", dropdown "Use a saved connection / Type a new connection". (b) The "Case: add Redis" screen, Redis tile, form, "Save connection". After saving (b): "Saved Redis on cache1:6379. It now shows under Use a saved connection." I have no idea where "Use a saved connection" is, and it does not say whether recording starts. After saving (a): "Redis saved. Connection works." on the status list, and the Redis tile still says "Reads the basic health numbers."

## Story test
| Screen / state | Where am I | What happened | Where is the problem | Steps | Everything fine | Next action |
|---|---|---|---|---|---|---|
| Status card (All fine) | "Blackbox > web, this PC" | "Nothing needs you / Recording" | none | none | Yes: "Nothing needs you"; "100 MB of 2 GB used" is unexplained | "Open status" (clear) |
| Open status list | Panel "web / This PC" | "Nothing needs you now" | none | none | Yes, but "Gaps: Old gaps, 2 gaps, longest 3 min" has no verdict (amber? fine?) | Tiles have only a chevron; the list gives no "do this" |
| SQL Server tile, folded | "SQL Server, Recording" | "Now: Standard" | none | none | Partly: "Recording" green; nothing says query text is or is not recorded | Unclear; "What to record" is a fold with no "open me" cue except the arrow |
| SQL, Starting point open | Same | Choice of 4 presets | none | 4 cards | Partly: "Standard set. 13 of 13 ... Load: Light." | Pick a card, tick, or leave |
| SQL, ticked Text of queries (unsaved) | Same | "Custom, based on Standard: 2 changes" plus "Not saved yet" | Auto-tick note is below the fold | Save or Discard | No: the line says "Load: Heavier" and no explanation | Save or Discard (bar is clear) |
| SQL, after Save | Same | "Saved. Now: Custom, 13 of 13 counters, 2 extra checks." | The saved line never mentions query text | none | Partly: "Reads: The figures you picked" (vague) | None given |
| SQL, Check connection | Same | "Passed. Connected as the recorder's Windows login. Read the server version only. Nothing was changed." | none | none | Yes | None |
| SQL, Change connection | Form with saved-connection dropdown | Opened a connection form | none | Fill form | Unknown | Test only or Save |
| Redis, Change connection | "Use a saved connection" list | Options: "This PC (Memurai) (password saved)", "Test Redis", "Orders cache (not this PC) (password saved)" (disabled) | Disabled option has no reason except "(not this PC)" | Pick, Test only, Save | Partly | Save gives "Redis saved. Connection works." |
| Case: add Redis form | "What do you want to add?" | Form shown; "Proposal, not in the app yet" | none | Server, Port, User, Password, Name | Unknown | "Save connection" only; no test, no next step |

## Scan test
Takeaway in one sentence: SQL has four presets plus ticks with a "Load" word, and something is "Custom" and unsaved.
Scan or read: It reads (a wall of small grey text); the preset cards scan, the rest is sentences.
Heaviest block: the line under the cards, "Standard set. 13 of 13 Windows counters. 7 always-on checks. 0 extra checks. Load: Light. Change any setting and this becomes Custom." followed by "Counters are numbers Windows keeps about SQL Server. Checks are questions the recorder asks it. Load is the extra work it gets." Close second is the three-sentence query-text warning (about 37 words).
Rough words on first screen: about 160 with "What to record" folded (including the page behind the panel); about 190 once opened.

## Findings
1. [major] [hidden-state] "Text of the heaviest queries" row, SQL panel, ticked from Standard (1440 and 390)
   Expected: the "Also ticked Heaviest queries" note next to my click.
   What I saw / thought: a second box ticked itself above; the note was hidden below the sticky "Not saved yet" bar.
   Why it lost me: I thought the page was broken until I scrolled; on a phone the three sticky bars take about 220px of 844.
2. [major] [hidden-state] Starting point radios (Standard/Everything/Deep/Custom)
   Expected: the choice stays what I picked.
   What I saw / thought: ticking one box flips the radio to "Custom"; ticking back to a preset flips it back with no message, and "Start over from Standard" disappears.
   Why it lost me: a choice changed by itself, and the radio row is far from the checkboxes.
3. [major] [wrong-signal] "Load: Light / Medium / Heavier" badges and "Load is the extra work it gets."
   Expected: a cost I can judge (percent of CPU, seconds, MB).
   What I saw / thought: three unexplained words; "Light" is used for everything except the last two rows.
   Why it lost me: task 2 asks for the cost and I cannot get one. "Heavier" does not say heavier than what, or whether it is safe for my server.
4. [major] [disconnected] Place Blackbox wizard, SQL step and Record step
   Expected: a way to open the wizard from the page.
   What I saw / thought: nothing leads to it; only the Recorder panel mentions "the SQL step".
   Why it lost me: I cannot review or use it; a dead end.
5. [major] [disconnected] "Saved Redis on cache1:6379. It now shows under Use a saved connection." (Case: add Redis screen)
   Expected: a link or hint to where "Use a saved connection" is, and whether recording starts.
   What I saw / thought: that list lives in the Redis tile of the status panel, a different screen, and is never named from here.
   Why it lost me: no next step; I do not know whether I am done.
6. [major] [disconnected] "Case: add Redis" form: tiles "MongoDB / API audit logs", "SQL Server / Slow calls", "Redis / Cache health"
   Expected: clicking SQL Server or MongoDB changes the form.
   What I saw / thought: they look like tabs; clicking SQL Server and MongoDB changes nothing and the Redis form stays.
   Why it lost me: look clickable, are not. Also "Save connection" has no test step and no result other than "Saved".
7. [major] [disconnected] SQL panel header rows "Signs in with: the recorder's Windows login" vs "Seven standard checks ... Read with a SQL login." vs "Windows counters ... No SQL login needed."
   Expected: one answer to "what does this connect with".
   What I saw / thought: the Windows login is stated at the top, a SQL login in the checks, and "no SQL login needed" in the counters.
   Why it lost me: I cannot tell which things need which login or what to do if one fails.
8. [major] [outside-knowledge] "Heaviest queries", "Text of the heaviest queries" and the explanation "Unravis removes values, comments and anything that looks like a password. Table and column names still show."
   Expected: plain-language impact, for example "may show customer names".
   What I saw / thought: "values" and "table and column names" assume SQL knowledge; unsure what ends up recorded.
   Why it lost me: I cannot judge the privacy risk for task 2.
9. [minor] [jargon] "Counters", "checks", "Windows counters", "SQL Server counters read from SQL", "SQL Server counters in Windows", "Light/Medium/Heavier"
   Expected: one term per thing.
   What I saw / thought: "Windows counters" appears twice and "SQL Server counters" three times with different meanings; the gloss ("Counters are numbers Windows keeps...") sits under the cards, far from the rows.
   Why it lost me: I cannot tell the difference between counters from Windows and counters from SQL.
10. [minor] [jargon] Group "The checks below need View server state. A check the login cannot read is skipped."
    Expected: an explanation of "View server state" and which of my checks will be skipped.
    What I saw / thought: "View server state" is a permission name; "skipped" is silent.
    Why it lost me: I do not know what to ask my administrator or how to see what was skipped.
11. [minor] [jargon] "Resource Governor pools", "Availability group queues", "Latch waits", "Memory grants", "Worker threads", "Biggest memory users ... memory clerks", "Tempdb use", "Re-compilations per second", "Free list stalls per second", "Forwarded records per second"
    Expected: a short plain line each.
    What I saw / thought: "Only if you use ..." helps for two; the rest are SQL internals.
    Why it lost me: I cannot decide what to tick.
12. [minor] [no-next-step] Redis "Change connection" dropdown: "Orders cache (not this PC) (password saved)" (disabled)
    Expected: a reason it cannot be chosen and where to use it.
    What I saw / thought: greyed out; the Server field text says "The recorder reads Redis on this PC, so the server name cannot change here."
    Why it lost me: why is a connection I saved listed if it cannot be picked? And "Redis password" labels: "(password saved)" appears on two options but not on "Test Redis".
13. [minor] [wrong-signal] "Saved. Now: Custom, 13 of 13 counters, 2 extra checks." (after saving text of queries)
    Expected: the saved line says query text is now recorded.
    What I saw / thought: "2 extra checks" does not tell me.
    Why it lost me: the most sensitive item is not named in the saved confirmation; "Reads: The figures you picked" is vague.
14. [minor] [too-much-text] Under the Starting point cards: "Standard set. 13 of 13 Windows counters. 7 always-on checks. 0 extra checks. Load: Light. Change any setting and this becomes Custom." plus the gloss paragraph
    Expected: a short label or tooltip.
    What I saw / thought: the line repeats the card text and the "Now: Standard" chip; the gloss paragraph repeats what the rows say.
    Why it lost me: the screen-eating text is the same facts three times; could be "Light, 13 counters, 7 checks".
15. [minor] [too-much-text] Every checkbox row has a "What is recorded" link plus a "0 of N" count, and the folds repeat; 14 rows each with a similar sentence.
    Expected: one help fold at group level.
    What I saw / thought: long list; "0 of 3" is unexplained (3 what?).
    Why it lost me: hard to scan; heavy at 390.
16. [minor] [hidden-state] "What to record" folded: "Now: Standard"
    Expected: a visible cue that it opens, and whether "Now" means saved.
    What I saw / thought: it looks like a heading with a chip; I almost missed that the main controls were inside.
    Why it lost me: the SQL answers sit behind a click.
17. [minor] [jargon] "Test only" vs "Check connection" (two buttons, different panels), "Remember password: Off: the password is not kept at all. On: it is kept on this computer, sealed to your Windows account, and never shown again."
    Expected: a one-line distinction; "sealed to your Windows account" is unexplained.
    What I saw / thought: more than 20 words and a security term.
    Why it lost me: unsure what is stored.
18. [minor] [other] Redis form placeholders: "127.0.0.1", "unravis-bb", "Orders cache" greyed; "Test Redis" saved connection shows port 6380 while help text says "Redis usually listens on port 6379."
    Expected: clearer greyed-vs-real values.
    What I saw / thought: the placeholder looks like a filled value; the user-name placeholder "unravis-bb" looks like a suggestion to type.
    Why it lost me: could be mistaken for defaults already saved.
19. [minor] [other] "Needs Redis 6 or newer." and "Ask whoever runs Redis if you are not sure." (Case form)
    Expected: how to find my Redis version.
    What I saw / thought: no way to check.
    Why it lost me: pushes me to someone else.
20. [minor] [too-much-text] Prototype strip at top (3 rows of buttons) at 1440, and the "Proposal, not in the app yet" badge
    Expected: not part of the product.
    What I saw / thought: confusing as to what is real.
    Why it lost me: minor.

## Balance
Too wordy. Three worst places: (1) the SQL panel under the Starting point cards (summary line plus gloss paragraph, repeated facts); (2) the long list of check rows, each with its own sentence, "What is recorded" link and count; (3) the connection forms (help sentence under every field, "Remember password" paragraph).

## Words I could not explain
Counters / checks: SQL panel (gloss exists but is far away)
Load (Light, Medium, Heavier): badge on every row, summary line
Always-on checks: Starting point card "Standard"
Windows counters vs SQL Server counters read from SQL: row titles
View server state: group note above "Waiting and blocking"
Locks held and requested, Latch waits, Memory grants, Memory clerks, Worker threads, Resource Governor pools, Availability group queues, Tempdb: row titles
Page life expectancy, Free list stalls, Forwarded records, Re-compilations: counter list
Heaviest queries / query shapes: row text
Server facts: row title ("database options and settings")
Gaps (Old gaps): status list
Memurai: Redis dropdown option "This PC (Memurai)"
Sealed to your Windows account: Remember password help
Trust server certificate, Encrypt (Mandatory/Optional/Strict): SQL connection form

## Outside knowledge used
- Knowing what a "SQL login" and a "Windows login" are.
- Knowing that "query text" could hold private data.
- Knowing that Redis is a cache and its default port 6379.
- Inferring Standard is the lightest from the order of the cards and from "Load: Light".
- Guessing that the unsaved bar means nothing is changed until Save.
