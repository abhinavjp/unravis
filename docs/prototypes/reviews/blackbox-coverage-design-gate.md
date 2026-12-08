Approved: 2026-12-08 (nachi, own message in wizard round 5, 19:18 UTC: approve the Coverage prototype with windows; own date and time picker; show both the investigation window and the comparison period). My reading of his cut-off case note, to be corrected by him: when Coverage is opened from a case that has an investigation, both windows start as that case's windows with a link back; with no case it starts at the last 24 hours.

# BL-1005 Blackbox coverage screen: design gate

## Run 1 (before goldfish round 1)
- Precheck: FAIL 0, WARN 1 (contrast skipped: axe-core not installed). First screen 111 words (budget 120). 22 states reachable from the state selector. Output in `blackbox-coverage-precheck/`.
- Impeccable read-through (operate mode): one table, status as icon plus word, one refresh action; no decoration layers.
- AI-slop pass (1440 screenshot, text only): no P0 or P1 findings.
- Data: example data modelled on `docs/blackbox/LIVE-CHECK-2026-12-06.md`, shown with an "Example data" bar. The owner's app is running and its command line is not reachable from this session, so a live snapshot was not taken.

## Run 2 (after goldfish round 1)
- Triage of round 1 (26 findings, 0 blockers, 15 majors): all fixed except 16 (status and charts stub screens are separate scaffolding) and 25 (mobile polish, covered by 4 and 14). Fixes: dates on every time, "Oldest reading" and "Newest reading", cause and next step in Stopped, SQL cause beside its row with a copyable command, Quiet explained, clock-wrong rows marked unreliable, gaps in amber with a list, visible Refresh result, plain SQL sign-in causes, loading timeout, one computer name, row hints, "Saved" chips, shorter help.
- Precheck: FAIL 0, WARN 2 (contrast skipped; one empty band at 390). First screen 119 words after trimming three hints (budget 120). No "Bulk add" text, no external loads.

## Run 3 (after goldfish round 2: 0 blockers, 10 majors, 10 minors; last fix round)
- Fixed: the SQL row detail toggles in place, next-step line in every problem state, mixed-state banners no longer start with "Recording.", one answer to how far back ("First reading (24 h)", "Kept 30 days. Oldest: ..."), the Gaps number looks like a button and opens its list below the table, team section holds only the parity line, the command output explained, Try again on Cut short. Rejected: 8 (running a command on the computer is the real fix path today). No third goldfish round without the owner's go (pipeline rule).
- Precheck: FAIL 0, WARN 2, first screen 120 words (budget 120). Fixes made through a Runner Hub lane because Codex had no credits; verified by the precheck.

## Run 3 (8 Dec 2026, after wizard round 5)
- Own window picker, comparison period, case prefill with a link back, "No case" and "Changed from case" states (28 states). Two further fresh reader rounds on the window revision (`blackbox-coverage-r3.md`, `blackbox-coverage-r4.md`): no blocker; fixes triaged; known open (other work): wordy SQL banners, "Add a Blackbox" leads to a screen that is not built.
- The reading of the owner's case note is printed in the prototype's "For the team" part so he can correct it.
