Cost: 101701 tokens, 5.4 min (one fresh Sonnet agent, medium effort)

GOLDFISH REVIEW, round 1
Reviewer: claude-sonnet-5-5, effort: medium

## Tasks
1. Yes: Press "Check connection" under "SQL Server" (or "Check all three"). It shows a status chip "✓ Works" plus the line "SQL Server answered and accepted the sign-in." Failure shows "✕ Login refused" or "! Cannot reach", each with a sentence of cause. A "?" button then lists "What was checked", "Technical code ok. Took 0.4 seconds. Version 16.0 (SQL Server 2022)". Caveat: while checking, a striped bar and "Waiting for the server. A check stops after 8 seconds." appear. The panel never says what the "sign-in" is (whose account, set where).
2. Partly: "Redis" shows "✕ Login refused" with "Enter the password again". Clicking opens a field "Redis password / Used for this one check, then forgotten. It is never saved." / "Check with this password". That fixes only the one check, not the cause. For SQL Server and MongoDB the button is "Change the saved sign-in", and clicking it only shows "In the real app this opens: Servers, BG-SRV-UK-01, connection details. Nothing opens in this prototype." As a user I cannot tell where that is. Redis and the other two get different remedies for the same error, with no explanation. Nothing says that "Enter the password again" will not repair the saved login.
3. Partly: "Checking only reads. It never changes the server." sits in small grey text at the bottom of the databases list, far from the buttons. The "?" detail adds "Asked for the server version only", "Read which rights this login has", "Nothing was read". "Recorders: on another server, status read-only" is also shown. Nothing on screen says what "Check again" or "Set it up" do. Trust rests on a single sentence I cannot verify.

## Story test
| Screen / state | Where am I | What happened | Where is the problem | Steps | Everything fine | Next action |
|---|---|---|---|---|---|---|
| First screen (no recorder, nothing checked) | P: header "Blackbox", behind it "Unravis / Your investigation would be here." | N: three chips "– Not checked" | N: none | N: no steps shown | P: "Recorders: BG-SRV-UK-01 ✓ Running" suggests yes. "Not checked" is neither fine nor broken | Y: "Check all three" |
| Checking (running) | Y | P: "... Checking", striped bar | N | P: checks complete one after another, with no count | N: "Waiting for the server. A check stops after 8 seconds." | N: wait; the buttons are not disabled or explained |
| One of each | Y | Y: Works / Login refused / Cannot reach | Y: per-row chip and sentence | P: "What was checked" is hidden behind "?" | N: 1 of 3 fine, nothing summarises it | P: "Enter the password again", "Check the server and port" |
| Everything works | Y | Y: three "✓ Works" | N: none | P: "?" | P: three green chips, no overall line | N: no next action, and no summary like "all three answer" |
| Login refused (all three) | Y | Y | Y: per row | P | N | P: "Change the saved sign-in" leads nowhere in this prototype. "Enter the password again" is only on Redis |
| Cannot reach | Y | Y | Y: "Nothing answered at that address and port" | P | N | P: "Check the server and port" is a dead end (prototype note at the very bottom of the panel). The VPN hint is plain text, not a button |
| Not set up | Y | P: "– Not set up, This source is not set up yet, so there is nothing to check." | P: "source" is a new word | N | N | P: "Set it up", which opens nothing |
| Has a recorder installed | P: "Recorders: This computer ✓ Running  Open status" | Y | N | N | Y: "Running" | P: "Open status": nothing visible happens, only a faint note at the bottom |
| After closing the panel (×) | N: only "Unravis / Your investigation would be here." | N: it vanished with no message | N | N | N | P: the header "Blackbox" button reopens it |

## Scan test
Takeaway in one sentence: A panel called Blackbox lists three databases with Works/Refused/Cannot reach chips, and a button to check them.
Scan or read: scan for the chips (green tick, red cross, "!" icon) and the three names, but the explanation sentences have to be read.
Visual or wall of text: mostly visual. The chips and names group clearly. The heaviest block is the error paragraph under each failing database ("Redis was reached, but it refused the sign-in. The user name or password is wrong, or the password has expired.") plus the "Cannot reach" block, which carries three sentences.
Rough words on first screen: about 135 including the yellow prototype bar (about 40 of them); about 85 inside the panel.

## Findings
1. [major] [outside-knowledge] Whole panel: "SQL Server", "Redis", "MongoDB", "BG-SRV-UK-01 : 1655"
   Expected: A word on what these are, or what they are for here.
   What I saw / thought: Names and a code with a colon and number. "Databases" is the only hint.
   Why it lost me: I cannot say what "BG-SRV-UK-01 : 1655" is (a server? an address?) and I do not know whether I should care.
2. [major] [disconnected] "Enter the password again" (Redis, Login refused) versus "Change the saved sign-in" (SQL Server and MongoDB, same state)
   Expected: One remedy for one error.
   What I saw / thought: Different button text per database. Redis's password field says "Used for this one check, then forgotten. It is never saved."
   Why it lost me: I cannot tell which repairs the problem, or why Redis is treated differently. Typing the password does not fix anything for later.
3. [blocker] [dead-end] "Change the saved sign-in" and "Check the server and port" and "Set it up" (any failing or unset state)
   Expected: To land on a place where I can fix the connection.
   What I saw / thought: The only feedback is a small grey note near the bottom: "In the real app this opens: Servers, BG-SRV-UK-01, connection details. Nothing opens in this prototype." Everything else on screen stays the same.
   Why it lost me: For task 2 the only real fix is a dead end. The note also appears far from the button and I may not see it.
4. [major] [hidden-state] "Open status" (recorder installed) and the three fix buttons above
   Expected: A visible change near the button.
   What I saw / thought: Only a note appeared at the very bottom of the panel, below the recorder row, and only after scrolling.
   Why it lost me: I thought the click did nothing.
5. [major] [too-much-text] "Cannot reach" body: "Nothing answered at that address and port. The server may be switched off, the port may be wrong, or a firewall is in the way." plus "If this server is only reachable over the company network, connect the VPN first." plus "Check the server and port"
   Expected: A short word like "No answer" and one action.
   What I saw / thought: Three sentences and four causes, several unrelated ("firewall", "VPN"). Could be one line plus a "?".
   Why it lost me: I do not know which cause applies or what a "firewall" or "VPN" has to do with me.
6. [minor] [too-much-text] Login-refused text repeated three times when all fail: "... was reached, but it refused the sign-in. The user name or password is wrong, or the password has expired."
   Expected: Say it once.
   What I saw / thought: The same 20-word sentence under each database.
   Why it lost me: Repeats what the red "✕ Login refused" chip already says. A shorter line or the "?" would do.
7. [major] [jargon] "Technical code login_refused. Took 0.3 seconds." and "Version 16.0 (SQL Server 2022)", "Read which rights this login has" in the "?" detail
   Expected: Plain words.
   What I saw / thought: "login_refused" is a machine code; "rights" and "login" are not explained.
   Why it lost me: The one place that says what the check did also says "Read which rights this login has", which sounds like looking into accounts, undermining task 3.
8. [major] [no-next-step] "Everything works" state, panel with three "✓ Works"
   Expected: An overall line or what to do next.
   What I saw / thought: Nothing says all is well, and nothing to click apart from "Check again".
   Why it lost me: I cannot tell whether my investigation can proceed. The panel does not say what these checks are for.
9. [minor] [wrong-signal] "? " round button next to "Check again"
   Expected: A help for what the button means.
   What I saw / thought: It opens "What was checked" as a block between rows. Several can be open at once and they push content down. It looks like a help icon but shows a log of this run.
   Why it lost me: The "?" in the same row as "Check again" implies it explains that button.
10. [minor] [hidden-state] Initial "– Not checked" next to a recorder row already saying "✓ Running"
    Expected: A hint that the two are different.
    What I saw / thought: A green "Running" with grey "Not checked" below it.
    Why it lost me: "Running" and "Works" look the same type of green tick. I cannot tell they are different checks.
11. [minor] [other] "Check all three" (header of the Databases list)
    Expected: Clear sequence.
    What I saw / thought: The rows turn to "Checking" one after another (MongoDB was still checking when the other two had finished). The button stays active, with no "2 of 3" count.
    Why it lost me: I do not know if I should click again or wait.
12. [major] [disconnected] "Recorders: BG-SRV-UK-01 ✓ Running, on another server, status read-only" and "This computer ✓ Running"
    Expected: To know what a recorder is and how it relates to the databases above.
    What I saw / thought: "Recorder" appears first in "No recorder is installed on this computer" and is never explained. The top note "A recorder is installed on this computer. It uses these same databases." is the only link.
    Why it lost me: "Running" next to a refused login looks contradictory. I cannot tell what "on another server, status read-only" means.
13. [minor] [other] Header "Blackbox" button behind the open panel
    Expected: A button I can use or a visible way back.
    What I saw / thought: The open panel covers it, so only "×" closes it. After closing, the page shows only "Your investigation would be here." No message that the checks are kept or gone.
    Why it lost me: After closing, I have no way to see the last results; reopening resets to "Not checked".
14. [minor] [jargon] "Not set up" with "This source is not set up yet, so there is nothing to check."
    Expected: The same word as the row title ("database").
    What I saw / thought: "source" appears nowhere else.
    Why it lost me: Panel says "Databases" everywhere, then "source".
15. [minor] [other] "Checking only reads. It never changes the server." (small grey line under the list)
    Expected: Near the buttons that run checks.
    What I saw / thought: It is easy to miss and only shown after the list. Not shown in the "Redis password" field area, where I am about to type a password.
    Why it lost me: The safety claim for task 3 is faint and far away.
16. [minor] [other] Mobile 390 wide: the panel takes the whole screen; the yellow prototype bar is collapsed.
    Expected: A visible way back to the page.
    What I saw / thought: Only a small "×" at top right (36x36).
    Why it lost me: Small target; the layout otherwise works.

## Balance
right to slightly too wordy; the three worst places: the "Cannot reach" explanation (three sentences plus a VPN hint), the repeated "Login refused" sentence under each database, and the "?" detail list ("Technical code ...", "Read which rights this login has").

## Words I could not explain
sign-in: every error sentence, and "Change the saved sign-in"
saved sign-in: "Change the saved sign-in" (saved where, by whom?)
BG-SRV-UK-01 : 1655: under each database name
Recorder / Recorders: "No recorder is installed on this computer", "Recorders" heading
Running: Recorders row (what is running?)
source: "This source is not set up yet"
rights / login: "Read which rights this login has"
Technical code: "?" detail
firewall, VPN: "Cannot reach" text
status read-only: Recorders row, "on another server, status read-only"
Unravis / "Your investigation": header area behind the panel

## Outside knowledge used
Knowing that SQL Server, Redis and MongoDB are databases, that "1655" is a port, that "BG-SRV-UK-01" is a server name, that a VPN is a company-network connection, and that "sign-in refused" means a wrong user name or password. Also knowing the yellow bar (PROTOTYPE controls) is a test harness, not part of the product.
