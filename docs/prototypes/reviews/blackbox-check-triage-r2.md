# blackbox-check triage, round 2

Source: `blackbox-check-r2.md`. No round 3 (needs nachi's go). First screen stays 117 words.

| # | Sev | Finding | Result |
|---|---|---|---|
| 1, 3, 7 | blocker, major | The next-step buttons open only a note | Rejected: a prototype opens nothing by design; each note names the real destination. The destinations are listed in the BACKLOG item for the real UI and need nachi's approval. |
| 2 | major | "Redis has no saved sign-in here" sounds like a contradiction | Fixed: "This app keeps no Redis password." |
| 4 | major | "Cannot reach" has guesses, firewall, VPN | Rejected again, same reason as round 1 (text comes from the endpoint). Question for nachi in the BACKLOG item. |
| 5 | major | "0 of 3 work. Fix the others below." when nothing is broken; "Check again" on a not-set-up card | Fixed: summary reads "3 not set up yet. 0 of 3 work."; the not-set-up card shows only "Set it up". |
| 6 | major | A refused login checked again and again could lock the account | Fixed: a line under every refused login: "Checking again with the same sign-in can lock the account. Fix the sign-in first." The endpoint does one sign-in per press, never retries by itself. Open for the real UI: ask nachi whether "Check again" should be disabled after a refusal. |
| 8, 9 | major, minor | Close and state reset | Rejected: results are kept when the panel closes and reopens; the reset is the prototype switch. |
| 10 | minor | Yellow bar is loud | Rejected: by design, it marks what is not the product; collapsed on a phone. |
| 11 | minor | Ghost "Blackbox" behind the close button | Rejected: not reproducible (the drawer is opaque); probably the slide-in animation frame. |
| 12, 17 | minor | Running vs databases; server name link | Rejected: explained by the line under "Recorders"; linking is real-UI work. |
| 13, 14 | minor | Technical code, repeated paragraphs | Rejected: code is already behind the button; the repeat is a rare all-fail state. |
| 15 | minor | Four verbs | Rejected: each says what it does ("Check all three", "Check connection", "Check again", "What was checked"). |
| 16 | minor | Counter read as re-checking all | Fixed: "N still checking." |
| 18 | minor | Same dash for "Not checked" and "Not set up" | Fixed: "Not checked" now has an empty circle. |
