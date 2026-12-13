# Research: Blackbox doctor, the whole journey (reach, run, result, fix elsewhere, re-check)

Date: 2026-12-11. Extends `blackbox-doctor.md` (result screen). Scope here: how a diagnostic is reached, what it shows while it runs, how fixes and re-checks are handled. Web search returned little for two of the four products; those parts are marked "as known" and are not quotes.

## Goal and real data
A person on the server (or a remote person) reaches one check from where trouble shows, sees an honest run, gets one verdict, one next step, runs the fix elsewhere, comes back, re-checks and returns to what they were doing. Real data: `GET /api/blackbox/this-pc/doctor` (already in `internal/server/blackbox_doctor.go`: one answer, 15 s budget, rate limited, failure reasons `unavailable`, `rate`, `doctor-blocked`, `doctor-timeout`, `doctor-unreadable`, "too old"), the closed registry in `internal/blackbox/doctor.go`, and one real un-elevated payload taken on the dev PC on 11 Dec (1.5 s, 12 checks, 4 skipped, 2 fail).

## What similar products do
- **Windows Network Diagnostics / troubleshooter** ([Microsoft support](https://support.microsoft.com/en-us/help/10741/windows-fix-network-connection-issues)): reached from Settings and from the network icon (a failure surface), runs by itself, offers fixes, some need "Run as administrator". Lesson: the entry sits on the failing thing, and elevation is stated as a step.
- **Tailscale** ([bug report](https://tailscale.com/kb/1227/bug-report), [health warnings](https://pkg.go.dev/tailscale.com/health)): health warnings have severity; only high severity interrupts, the rest wait in Settings. A report command exists for hand-over to support. Lesson: one quiet doorway, escalate only when it matters; a support artefact is the last step.
- **Docker Desktop troubleshoot** (as known): a Troubleshoot menu with "Run diagnostics" that gives an id to quote to support. Lesson: the end of the road is a single thing you can hand over.
- **macOS Wireless Diagnostics** (as known): an assistant asks you to wait, then a summary with plain recommendations and a "Diagnostics" bundle on the desktop. Lesson: summary first, detail on request, hand-over file last.
- **flutter doctor, Chrome Safety Check** (earlier note): verdict, problems first, skipped is its own state.

## Patterns to copy
1. The doorway lives on the thing that shows trouble (status headline), not in a menu of tools.
2. Honest running state: what is being asked, how long at most, nothing fake. The real route answers once, so the screen lists the checks as "waiting" and resolves them together.
3. Verdict sentence first, one next thing, steps in working order, copy per command, where to paste it.
4. Skipped is never a pass: "could not check" counted separately.
5. Re-check keeps your place and shows what changed ("1 of 2 fixed"). A fix that failed twice changes tone and offers `unravis-blackbox bundle --since 2h`.
6. After success, return to the interrupted task.

## Patterns to avoid
Auto-run on open, nags and banners that return after dismissal, confetti on green, a button that changes a server, a generic "something went wrong", fake per-check progress, ten entry points that all look different.

## Visual style
The real Blackbox status dialog (980 px, area-card grid, headline banner with a 6 px tone edge, outlined buttons, IBM Plex, real tokens, light and dark). The doctor is one more screen inside that dialog (card, then detail, Back in the footer), not a new surface. Desktop only.
