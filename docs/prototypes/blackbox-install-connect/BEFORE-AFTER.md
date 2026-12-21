# Before and after (spec v1.1 to v2.0)

Before = the v1.1 prototype (evidence/before/). After = v2.0 (evidence/r3/). Same viewport, same theme. All wording and layout facts below are measured in the page by evidence/probe.cjs.

| Problem found | Before (v1.1) | After (v2.0) |
|---|---|---|
| The SQL step was a scroll maze | Body scroll height 1506px in a 308px window at 1280x720 (about 5 screens). The connection form sat on top; "Starting point" was off screen. | Both connection forms are collapsed rows with a status line. Closed step is 518px of content in a 328px window. Opening one row closes the other, so two forms never stack. Pair: before/1280x720-dark-1-sql-start.png and r3/1280x720-dark-1-sql-start.png |
| The new feature was not discoverable | Form first, no summary of what was set | Rows read "SQL Server connection (optional) - Not set. The recorder uses SQL Server on this PC." and change to "Not checked yet", "Works", "Needs attention" |
| Order differed from the real app | Connection above Starting point | Starting point and counters keep the real order; the two optional rows sit above them, collapsed |
| Choice with no label | "Type the details / Paste a connection string" had a hidden legend | Visible label "How do you want to enter it?" |
| Jargon | "The certificate is not trusted", "Show the certificate options", "Not allowed:", "Encrypt=false: the connection is always encrypted." | "This PC cannot confirm the server is the real one", "Fix this in More options", "Ignored for safety:", "You asked for no encryption. Unravis always encrypts, so this was ignored." |
| Trap wording | "Press Next again to go on without it, or test it first." | "This connection is not tested. Press Check connection, or press Next to go on without it." |
| Escape key did nothing | The leave question never opened with Esc | Esc opens it, Esc again closes it, focus returns to the close button |
| Admin error hidden | Shown under the review cards, below the footer | Moves to the top, takes focus, role alert, new wording "Windows did not let us install. Nothing was installed. Press Place on this PC again and choose Yes when Windows asks." |
| Focus lost on Next, Back, Place | Focus fell to the page body | Focus moves to the step title on every step change |
| Stale "Works" | A test result stayed after the user changed a box | Any edit clears the result and the status line |
| Review hid typed MongoDB | "No connection added." although an address was typed | Shows the address, user and "Not checked" or "Checked: works" |
| Pasted text could run as HTML | A pasted tag ran a script | Text is escaped; a malformed string gives "This text could not be read. Check it and try again." |
| Failures not announced | role status | role alert for failures, status for success |
| Light theme looked broken in screenshots | Screenshot taken mid-transition | Probe waits for the theme transition; both themes pass the viewport gate |

Not changed on purpose: the centred 680px pop-up, the nine-step rail style, Back/Skip/Next footer, the Starting point cards (all match the real app, see SPEC BASELINE-VERIFIED).

Open items left for the real build (not prototype defects): a real focus trap and inert background in the dialog; the real counters list; the Go change in SPEC section 2.
