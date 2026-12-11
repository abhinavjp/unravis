Cost: about 91k tokens, 2.5 min (Sonnet, medium effort, fresh agent)

GOLDFISH REVIEW, round 1
Reviewer: claude-sonnet-5-5, effort: medium

## Tasks
1. Partly: In the default state, the "Right now" box lists "Recorder service", "Recordings" and "Settings file" with green ticks, and "7 checks fine" expands to "Recordings: Recording is active and samples are arriving on time." That says yes. But the red headline "1 thing needs you: SQL recording service" sits above it, and nothing says whether the PC is "recording" overall. "Checked 11 Dec, 14:02 UTC" gives no clue how old that is (I did not know the current time). Recording is not named as one verdict anywhere. In "Folder missing" the box shows "Recordings" with "Problem", but "Recorder service" is still ticked, so "working" has two answers. In "Not administrator", "Right now" shows "Recorder service: Skipped" and "Recordings" with a tick, so I could not tell if the recorder runs at all.
2. Partly: Default state. "SQL recording service ... Problem. The SQL recording service is not installed" has numbered steps. Step 1 "As administrator" `unravis-blackbox install-sql` with Copy. Step 2 "Run the grant it prints in SQL Server Management Studio". Step 3 `unravis-blackbox enable-sql`. I cannot do this from the screen. Nothing says where to type a command, how to become administrator, what "the grant" is, or how to confirm it worked (only "Check again"). Folder-missing says only `unravis-blackbox start`. It does not say why the folder is missing, or whether `start` makes it. Settings-damaged says `unravis-blackbox apply` with no explanation. Not-administrator gives "Run this command from an elevated (Run as administrator) prompt" and `unravis-blackbox doctor`, with no instruction on how to open that prompt.
3. Partly: The box "What this check does not cover" lists "Other servers (this PC only)", "SQL logins (no SQL connection)" and "Changes (you run the steps)". It is far from the verdict and in small text. It does not say what could still be wrong on a fine day. For example, it never says whether the data recorded is correct or complete, or whether it is being read by anyone. "SQL logins (no SQL connection)" and "Changes (you run the steps)" cannot be understood at all. The "All fine" state says "All fine. Nothing needs you." with no caveat next to it. Optional items such as MongoDB and Redis show as "not set up" and are not counted in the fine total.

## Story test
| Screen / state | Where am I | What happened | Where is the problem | Steps | Everything fine | Next action |
|---|---|---|---|---|---|---|
| Landing (390px): "Blackbox", "web this PC", button "Open status" | P (Unravis? Blackbox? "web" is unexplained) | No | No | No | No | Partly: "Open status" is clickable, but at 1440 the panel is already open and this screen is absent |
| Landing (1440): "Check this PC" panel, default state "SQL service not installed" | P (title "Check this PC", but "Blackbox status" back button and "web" are unclear) | Yes: "1 thing needs you: SQL recording service" | Yes: red card "SQL recording service Problem" | Partly: numbered 1,2,3, but they are fix steps, not what ran | Partly: red headline plus ticked "Right now" box | Partly: "Copy" on step 1, but no sign it runs anywhere |
| "All fine" | P | Yes: "All fine. Nothing needs you." | n/a | No (10 checks fine is collapsed) | Yes on text, but the caveat box is far away | No next action (fine) |
| "Not administrator" | P | Partly: "Partly checked: 4 checks need administrator." | Partly: the card is titled "Administrator rights ... Warning" | One command: `unravis-blackbox doctor` | No: unknown | Partly: run in an elevated prompt (not explained) |
| "Folder missing" | P | Yes: "1 thing needs you: Recordings" | Yes: "The recordings folder does not exist." | One command: `unravis-blackbox start` | No | Partly |
| "Settings damaged" | P | Yes: "Settings file ... not valid" | Yes | One command: `unravis-blackbox apply` | No | Partly |
| "Mostly skipped" | P | Partly: "Partly checked: 10 checks need administrator." | Partly | One command | No: 1 check fine and 10 skipped, yet the headline is amber | Partly |
| "Wide rights" | P | Partly: "Works, with 1 warning." | Partly: "BUILTIN\Users can change files in the recorder's program folder" | "No action is required for the recorder to work" | Partly: fine plus warning | Partly: no action given, but the warning reads like a risk |
| Back "‹ Blackbox status" | P | Went to a page headed "web This PC" with "Checks every part of the recorder on this PC. Changes nothing." and a "Check this PC" button | n/a (the red headline is still on top) | n/a | n/a | Partly: "Check this PC" |
| "×" | N | Page changed to "Unravis / Blackbox / web this PC / Open status" with nothing saying it closed | n/a | n/a | n/a | "Open status" |

## Scan test
Takeaway in one sentence: a red box says something about the SQL recording service is wrong, and there are commands to copy.
Scan or read: read
Visual or wall of text: Mostly scannable shapes: red or green icons, "Problem" tag, numbered circles, collapsed rows. The steps, though, are unexplained commands. The heaviest block is the "SQL recording service" card, with the sentence "The SQL recording service is not installed, so SQL recording cannot run." plus three steps. In every non-default state, once I expand the collapsed sections, the check descriptions and the repeated MongoDB and Redis "If you want it ..." blocks form a wall.
Rough words on first screen: about 150 at 1440x900

## Findings
1. [major] [no-next-step] Steps 1 to 3 in "SQL recording service" card, default state
   Expected: to know where to run `unravis-blackbox install-sql`.
   What I saw / thought: a shield "As administrator" tag and a code box with Copy. I did not know what to paste it into.
   Why it lost me: no terminal, window or "how to open it" shown. I would copy and have nowhere to paste.
2. [blocker] [jargon] Step 2: "Run the grant it prints in SQL Server Management Studio"
   Expected: plain instruction.
   What I saw / thought: "grant" and "SQL Server Management Studio" mean nothing. It has no Copy and no code box, yet it refers to something "it prints" that I never see.
   Why it lost me: I cannot do this step. (Outside knowledge.)
3. [major] [hidden-state] Header "Checked 11 Dec, 14:02 UTC" and "Check again" button
   Expected: to see that it re-checked.
   What I saw / thought: after "Check again" the text above changed to "Checked again just now. Nothing changed." That is the only evidence. No spinner, no time, and the red state stayed.
   Why it lost me: I cannot tell that my step worked or that the page is fresh. Nothing says "do the steps, then press this".
4. [major] [disconnected] "Right now" box (green ticks: Recorder service, Recordings, Settings file) next to the red headline
   Expected: one answer to "is recording working".
   What I saw / thought: ticks sit beside the "Problem". "Right now" never says what "now" is or how it differs from "7 checks fine".
   Why it lost me: duplicates information and contradicts it in some states (Folder missing: Recorder service ticked, Recordings "Problem").
5. [major] [wrong-signal] "Not administrator" state: "Right now" shows "Recordings" ticked but "Recorder service: Skipped"
   Expected: a skipped check not to look fine.
   What I saw / thought: "Recordings: Recording is active and samples are arriving" is listed as fine while the recorder service itself was not checked.
   Why it lost me: it reads as working when the page says it could not verify the service.
6. [major] [wrong-signal] "Mostly skipped" state: "1 check fine" and 10 skipped
   Expected: a clear "cannot tell" state.
   What I saw / thought: headline "Partly checked: 10 checks need administrator." and "Warning". A reader may take "Partly checked" as mostly fine.
   Why it lost me: with 10 of 11 unverified, the verdict gives no verdict on whether recording works.
7. [major] [outside-knowledge] "Run this command from an elevated (Run as administrator) prompt"
   Expected: steps to open such a prompt.
   What I saw / thought: "elevated prompt" and "As administrator" tag are unexplained. The same command appears in the "Not administrator" and "Mostly skipped" states, which says `unravis-blackbox doctor` but this screen is already "Check this PC".
   Why it lost me: "doctor" vs "Check this PC" seem to be the same thing, but nothing says so.
8. [major] [no-next-step] "Folder missing" state: single step `unravis-blackbox start`
   Expected: a reason for the missing folder.
   What I saw / thought: I do not know whether `start` creates the folder or only starts the service, which is shown as running.
   Why it lost me: a guess is needed.
9. [major] [no-next-step] "Settings damaged": `unravis-blackbox apply`
   Expected: what "apply" does and what it will overwrite.
   What I saw / thought: "The settings file is not valid." with no say on whether my settings are lost.
   Why it lost me: I may take a destructive action blind.
10. [major] [too-much-text] "What this check does not cover" box
   Expected: a short caveat next to the verdict.
   What I saw / thought: small, right-hand, below the fold on narrow screens, with "SQL logins (no SQL connection)" and "Changes (you run the steps)" unclear.
   Why it lost me: this is task-3 content hidden in a grey side box that looks like a footer. "Changes (you run the steps)" is not a thing a check can fail to cover.
11. [minor] [jargon] Row labels in "Skipped (2)", "7 checks fine" lists: "SQL reader", "SQL install record", "Leftovers", "Program folder rights", "SQL Server port"
   Expected: plain names.
   What I saw / thought: "Leftovers" is described only as "No leftover services or install records were found." "SQL install record is present, matches the active settings, and the settings file is locked" is dense.
   Why it lost me: unexplained internals.
12. [minor] [jargon] "Skipped (2)" body: "A skipped check could not run. It is never counted as fine."
   Expected: a reason shown with each skipped item.
   What I saw / thought: two skipped items (SQL reader, SQL install record) each say "Same fix as above." There is no way to see "above".
   Why it lost me: "Same fix as above" is unexplained when the section is expanded in other states (it follows names stacked in a list, so I cannot tell which line it belongs to).
13. [minor] [wrong-signal] "Details" summary inside the problem card, expanded: "reason / not-installed / service / UnravisBlackboxSql"
   Expected: readable detail.
   What I saw / thought: raw words (`reason`, `not-installed`, `named-account-can-write`, `accounts`).
   Why it lost me: internal codes shown to a reader.
14. [minor] [too-much-text] "Optional, not set up" in Folder missing and Settings damaged: the same "SQL Server recording is not configured on this machine. If you want it / As administrator Optional: to record SQL Server. install-sql" shown 4 times (once per SQL row) with Copy each
   Expected: one block.
   What I saw / thought: it repeats 4 times. Could be one line with one Copy.
   Why it lost me: it makes SQL look like the problem the first time.
15. [minor] [wrong-signal] "Optional ... If you want it ... As administrator Optional: to record MongoDB" and `config set mongo.status on`
   Expected: to be told what this does.
   What I saw / thought: the red or amber headline is not about MongoDB, but a Copy button invites me to try it.
   Why it lost me: unclear risk.
16. [minor] [hidden-state] "Copy" button changes to "Copied" with no other sign
   Expected: it is fine, but it flips back unseen.
   What I saw / thought: no hint about where the text went.
   Why it lost me: small.
17. [minor] [dead-end] "×" (top right) and the "‹ Blackbox status" back button
   Expected: "×" to close and "‹" to go back to the same place.
   What I saw / thought: "‹ Blackbox status" shows a "web This PC" page with a "Check this PC" button and "Close". "×" shows the "Unravis / Blackbox ... Open status" page. Three layers deep (Open status, then "Check this PC", then the result) and the two exits go to different levels. The "Close" button repeats "×".
   Why it lost me: I could not tell where I was, or which exit undoes which.
18. [minor] [outside-knowledge] Page header "web · This PC" / "web This PC"
   Expected: to know what "web" refers to.
   What I saw / thought: "web" could be a server name, a mode or a type. At 390px it wraps below the title.
   Why it lost me: label unexplained. "This PC" vs "Other servers (this PC only)" is also confusing.
19. [minor] [other] Top yellow bar "PROTOTYPE, not Unravis ... State" with the state buttons
   Expected: it is clear this is a demo switcher.
   What I saw / thought: it is, but it is the first thing at 390px and takes about a fifth of the screen, pushing the real content down.
   Why it lost me: noise.
20. [minor] [hidden-state] Warning "Wide rights": "BUILTIN\Users can change files in the recorder's program folder, so it could replace the recorder program" and "No action is required for the recorder to work"
   Expected: a clear "do nothing" or "fix this".
   What I saw / thought: sentence over 20 words with an account name I do not know. It is a security warning but says "No action is required". No step is offered.
   Why it lost me: I do not know if I should ignore it.
21. [minor] [outside-knowledge] Headline wording "needs you" and "Problem" tag
   Expected: severity.
   What I saw / thought: the only status words are "Problem" and "Warning". The headline never says "not recording".
   Why it lost me: do I stop, or can I wait?

## Balance
too wordy in the expanded sections; sparse where it matters (the verdict on "is recording working" and the "how to" for the steps). Three worst places: (a) the expanded "7 checks fine" / "Skipped" / "Optional" lists with full sentences per row; (b) the repeated "Optional: to record SQL Server" blocks; (c) the "Details" raw-code lines.

## Words I could not explain
administrator / elevated prompt: Steps tags and "Not administrator" card
grant: Step 2 of the SQL problem
SQL Server Management Studio: Step 2
unravis-blackbox (install-sql, enable-sql, doctor, start, apply, config set): all code boxes
service / UnravisBlackbox / UnravisBlackboxSql: card text and "Recorder service"
SQL install record: Skipped and fine lists
SQL reader: Skipped list
Leftovers: fine list
Program folder rights / TrustedInstaller / SYSTEM / BUILTIN\Users: fine list and "Wide rights" warning
SQL logins (no SQL connection): "What this check does not cover"
Changes (you run the steps): same box
"web": header
Skipped vs "Optional, not set up": section titles
samples: "samples are arriving on time"
the grant: Step 2

## Outside knowledge used
That `unravis-blackbox ...` lines go in a terminal and that "As administrator" means a terminal opened with admin rights. That "Check again" is the way to confirm a fix. That "SQL" means a database product and that the "grant" is a database permission step. That the "Skipped" items are unverified, not fine. That "Wide rights" is a file-permissions matter.

---

## Triage (author)

Words on first screen: 120 before triage, 114 after (precheck; toolbar compacted into one State list).

| # | Verdict | What changed or why not |
|---|---|---|
| 1 | fixed | "?" next to "Steps": how to open an administrator terminal, paste and press Enter. |
| 2 | fixed | "?" next to the grant step: what the grant is and where it runs. Step text itself stays the real registry sentence. |
| 3 | fixed | "Then press Check again." under the steps; the reply now shows the time ("Checked again at 14:03 UTC. Nothing changed."). |
| 4 | fixed | The side box is now "Is the recorder itself working? Yes / No / Can't tell", derived from the three rows; the headline is about the first problem only. |
| 5 | fixed | Same box: a skipped service row gives "Can't tell" instead of a green look. |
| 6 | fixed | 6 or more checks skipped for administrator: headline "Can't tell: N checks need administrator." |
| 7 | fixed | Same "?" explains the elevated prompt and that `unravis-blackbox doctor` is this same check from the command line. |
| 8 | rejected | The real fix text for folder-missing is one step; adding what `start` does would invent doctor content. Open question for the registry owner (S4 re-creates the folder). |
| 9 | rejected | Same: the real fix for invalid settings is `apply`. Open question: does `apply` overwrite damaged settings? Not stated in DOCTOR.md. |
| 10 | fixed | Box renamed "A green result does not prove": other servers, SQL logins (no connection is opened), recorded numbers. |
| 11 | fixed | Plain titles: "Left behind after uninstall", "Who can change the program folder". SQL install record kept (real name, explained by its sentence). |
| 12 | fixed | "Same steps as the problem card." |
| 13 | rejected | Details is collapsed on purpose and holds the reason word and facts for support and the CLI; the plain sentence is above it. Label now "reason word". |
| 14 | fixed | Identical optional steps are shown once. |
| 15 | rejected | The row says "Optional" and sits in a collapsed "Optional, not set up" section; Copy only copies text. |
| 16 | rejected | The button itself says "Copied" in place for 1.6 s; nothing else changes. |
| 17 | rejected | Same pattern as the approved status pop-up (X and Close); Back and Esc go one level up, X closes. |
| 18 | rejected | "web" is the recorder name, same as the approved status screen. |
| 19 | fixed | Toolbar compacted to one State list and a theme button. |
| 20 | rejected | Sentence is 17 words, real registry text; "No action is required" is the real fix. |
| 21 | fixed | See 4: the side box states plainly whether the recorder itself works. |

Round 2: the pipeline asks for it (1 blocker, several majors), but the brief for this run says one goldfish round. Not run; coordinator to decide.
