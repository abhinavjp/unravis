# Real-build journeys

Owner rule, 2026-12-02 (after rc.78 shipped a Check connection endpoint with no button): done means a person can reach it by clicking from the home screen of the installed build. A prototype review and a screen test only look at screens that exist. A journey starts from the task a person has and asks whether the screen they would use leads there at all.

This file is the list. `docs/prototypes/GOLDFISH-REVIEW-PROMPT.md` ("Real installed build mode") is how a fresh reviewer runs it. `docs/ci/RC-CADENCE.md` ("Before the owner is told to test") says when. `docs/ui/entrypoints.json` is the code-side twin: every route, tool and collector must name a click path, and a journey here proves the path is real.

## How a journey is run

1. Install the rc on a clean checkout of the installer (or open the installed rc the slot just published). Not a prototype, not the dev server, not demo data unless the journey says so.
2. The reviewer gets only the **Task** line, in the person's words. Never the Expected clicks, never a screen label.
3. The reviewer starts at the home screen, clicks, and writes down each screen it landed on. It stops when it has done the task, or when it has looked everywhere it reasonably would and cannot find the way. "I could not find it" is a result; it is the result rc.78 should have produced for journey 1.
4. A person or an agent then compares the clicks with **Expected clicks**. A different path that works is fine (update this file). No path is a **blocker**: the feature is not done, whatever the backlog says.
5. The result goes in `docs/prototypes/reviews/real-build-<rc>.md`: one row per journey, `reached` or `not reached`, the clicks taken, and the BACKLOG id for each `not reached`.

Click paths are written from the header drawers (Patterns, Ledger, Export, Add files, Blackbox, Servers, AI access, Updates, Glossary). On a window narrower than 1100 px the same entries sit under More, so every path below starts `Home > More > ...`, which works at any width. Labels are as built; when a label changes, change it here in the same pull request. **Labels confirmed in `web/src` on 2026-12-02:** Home, Case home, Lock, Patterns, Export, Add files, Blackbox, Servers, Updates, Glossary, AI access, Run analysis, Sources traced, Place a Blackbox, Slow call screen, Archive, Find on this PC. **Written from the code or the backlog, not seen in a build (an author comparing a reviewer's clicks may find a different label, which is a note to fix here, not a failure):** Check connection (does not exist yet, BBCHK-3), Get recordings, Land, Check all three, Settings changes (BL-698, not built), Open evidence (BL-349, not built), Audit log > Check (BL-834, not built), Connect an AI guide (BL-CONNAI-3, not built), Check now, Archived cases > Restore, New case, Install and Start. No journey has been walked on a running build yet; the first walk is REACH-5's first use at the next rc.

## Journeys

| # | Task (what the person says) | Expected clicks | Done when the person sees | State at 2026-12-02 |
|---|---|---|---|---|
| 1 | "Is my SQL, Redis and Mongo connection working, for the Blackbox on this server?" | Home > More > Blackbox > Check connection (one per saved source, and Check all three) | For each source: works, login refused, cannot reach, or not set up, plus one next step | NOT REACHED: BBCHK-3 (REACH-10). The endpoint is in the build, the button is not |
| 2 | "Add this PC's log files from the other computer, and make sure one file is accepted." | Home > More > Add files > add a computer > pick the file > Check > Import > Result | The file listed as read, with its row count, and the computer it belongs to | Reached. Needs the owner's live run (IMPZ-5) |
| 3 | "One of my sources is not showing in the timeline. Why?" | Home > Case home > Run analysis > Sources traced (the source's row) | The source's state in words (not imported, failed with the real reason, or imported) and one button for it | Built under BL-880; check it in the build |
| 4 | "Connect Claude (or another AI) to Unravis so it can read the data." | Home > More > AI access > approve a program; Connect an AI guide | The program listed as approved, its tools shown, and steps with copy buttons for the install path | PARTLY: approving is built; the in-app guide is BL-CONNAI-3 (BL-CONNAI-3, group connect-ai) |
| 5 | "My Redis server log has no year and no time zone. Read it in the right zone." | Home > More > Add files > the file > Check card "does not say which computer wrote it" > pick the zone > Import | Rows with times in UTC and the zone named; a left-out file shows its fix inline and Read again | Built (IMPZ-2, IMPZ-3); IMPZ-5 is the live proof |
| 6 | "Start recording this PC (SQL, Redis, Mongo, the machine itself)." | Home > More > Blackbox > Place a Blackbox > This computer > Install and Start | The recorder shown as running, with what it records and what it will not | Built; elevated install needs a live Windows run |
| 7 | "Get the recordings and logs from our remote server onto this PC." | Home > More > Servers > connect > pick the machine > Get recordings > Land | The files listed with their sizes, and the case that now holds them | Built; live-verified only on UK-01 |
| 8 | "Is there a newer version, and what is in it?" | Home > More > Updates (the version chip does the same) > What's new | The version, whether it is the newest, and the notes in plain words | Built |
| 9 | "I have a slow-checkout complaint from 17 October. Start an investigation." | Home > Case home > New case > add sources > Run analysis | The first answer: where the time went, with the sources used | Built |
| 10 | "Find the slowest call in that window and see what it was waiting for." | Home > Case home > Run analysis > Slowest > the call > Slow call screen | The call's time split into its parts, and the line of the source that proves it | Built |
| 11 | "Give my manager a report of what I found." | Home > More > Export > preview > confirm | A file the person can open, and what it contains and leaves out | Built |
| 12 | "Lock everything while I step away, then open it again." | Home > Lock; then unlock with the master key | The cases hidden while locked, back after the key; a wrong key says so in words | Built |
| 13 | "Put an old case away and bring it back later." | Home > Case home > Archive; later > Archived cases > Restore | The case gone from the list, then listed again with its data | Built |
| 14 | "The AI gave me a reference code for a record. Open that record." | Home > More > AI access > Open evidence > paste | The source and record the code stands for, opened | NOT REACHED: BL-349 (REACH-11). Only the server route exists |
| 15 | "Has anyone changed the remote-server access log?" | Home > More > Servers > Audit log > Check | "Intact" or "broken at entry N", in words | NOT REACHED: BL-834 (REACH-12). Only the server route exists |
| 16 | "What settings were changed on that remote Blackbox, and when?" | Home > More > Blackbox > (the remote Blackbox) > Settings changes | A list of changes with who and when | NOT REACHED: BL-698 (REACH-13). Only the server route exists |
| 17 | "Set up SQL for the first time on this PC and choose what to collect." Also: "Change the SQL connection and see what is collected." | Home > More > Blackbox > Open status > SQL > Set up > Save > (collector choice opens by itself) > Done. At most 5 clicks after opening SQL; zero returns to the card list | The SQL card showing what is recorded now, the choice made without leaving the flow | Prototype only (BBCK-10); count the clicks on the real build and write them in the result row |

Journeys 1, 14, 15 and 16 are the four gaps in `docs/ui/BACKEND-ONLY.md`. They are listed on purpose: a build that is "done" must either reach them or say so.

## Adding a journey

Every backlog item tagged UI or backend gets a journey (or an edit to one) in the same pull request, written as the person's task and the clicks. A feature with no screen (a CLI command or MCP tool) names the command in **Expected clicks** and the sentence a person would type to an AI. If you cannot write the task in the person's words, the feature has no user yet.
