# blackbox-check triage, round 1

Source: `blackbox-check-r1.md`. One in, one out: every fix replaced or removed something; no new section was added to the first screen (first screen 117 words, budget 120).

| # | Sev | Finding | Result |
|---|---|---|---|
| 1 | major | "BG-SRV-UK-01 : 1655" unexplained | Fixed: address line now reads "Server BG-SRV-UK-01, port 1655". |
| 2 | major | Redis and the others get different remedies for login refused | Fixed in words: the password field now says "Redis has no saved sign-in here", which is the real reason (the app holds no saved Redis record). The difference stays on purpose. |
| 3 | blocker | Next-step buttons "dead end" | Partly rejected, partly fixed. In the prototype nothing can open (by design, the real screens are not wired). The yellow note is now scrolled into view directly under the button that was pressed and has `role="status"`. Open for nachi: the real destinations are written in the BACKLOG item. |
| 4 | major | "Open status" note at the bottom | Fixed: the note is next to the button and scrolled into view. |
| 5 | major | "Cannot reach" has three sentences | Rejected for this round: the text is the endpoint's own sentence (`dbcheck.Build`), and the causes are the actionable part. A shorter default with the causes behind "What was checked" is a change to the endpoint text; listed as a question for nachi in the BACKLOG item. |
| 6 | minor | Login-refused sentence repeated when all three fail | Rejected: an all-fail state is rare, and each row must read alone. |
| 7 | major | "Technical code", "rights" jargon | Fixed: "Read which rights this login has" became "Checked that this login can read server health data. It changed nothing." The code stays, labelled "Technical code", behind the button. |
| 8 | major | No overall line when everything works | Fixed: a summary line above the list ("All three work. Nothing to fix." / "1 of 3 work. Fix the others below."). |
| 9 | minor | Round "?" looked like help for "Check again" | Fixed: replaced by a quiet text button "What was checked". |
| 10 | minor | "Running" and "Works" look alike | Fixed by the one-line explanation under "Recorders" (see 12). |
| 11 | minor | No count while checking | Fixed: summary line says "Checking: 1 of 3 answered so far." |
| 12 | major | "Recorder" never explained | Fixed: "A recorder is the small program that watches a server's databases." under the heading. |
| 13 | minor | After close, last results unclear | Rejected: results are kept while the page is open; whether the real app keeps the last answer across restarts is a question for nachi. |
| 14 | minor | "source" word | Fixed in the prototype and in `internal/dbcheck/result.go` ("This database is not set up yet ..."). |
| 15 | minor | Read-only line far from the buttons | Fixed: moved above the list, directly under "Databases". |
| 16 | minor | Small close target on a phone | Rejected: 36 px, the same as the app's own close button. |

Round 2 is required by the pipeline rule (round 1 had a blocker and more than 3 majors). Run 2 of the gate follows in `blackbox-check-design-gate.md`.
