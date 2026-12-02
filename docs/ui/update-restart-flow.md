# Update restart flow: the old page and the new copy

Owner report (rc.78, 2026-12-02): after "Update now" the old browser page stayed on the "Installing" window and showed "Unravis has stopped" at the same time, and a new tab opened. This note records what was found, what was changed and what is still unverified.

## What was found (read-only investigation)

1. The app launches `unravis-setup --silent --close-app` and the install state becomes `launched`. Setup closes the app and starts a new copy.
2. The old page had no way to notice the restart. The last status reply it kept was `launched`, so the window stayed on "Installing" for as long as the page was open. Nothing polled for the app coming back and nothing timed out.
3. While the app was gone, the page's ordinary liveness rules ran as usual: three lost reads, or one failed 20-second light check, raised "Unravis has stopped". The window is a top-layer dialog, so both were on screen at once.
4. The new copy has a random port (`defaultPort = 0`) and a new random session token, so the old page could never reach it (it either gets nothing, or a 401 from a different run). Nothing told the new copy a page was already open, so it opened its own tab. That tab is by design for a normal start, but it is the "extra tab" after an update.

## What the fix does

Old page (web):
- A `launched` reply starts a plain-timer recovery (plain `setTimeout`, not the visible-only poll, so a background tab still follows). It asks `POST /api/ui/returned` every 2 s.
- While the restart is expected, the "stopped" and "earlier run" banners stay quiet (`expectRestart` in `livenessCore.ts`, capped at 15 minutes). The window and the bar say "restarting" instead. The window and the stopped banner can no longer disagree.
- Answer 2xx (same port, same session): the page tells the app it is here and reloads once onto the new version.
- Answer 401 (another run answers at this address) or no answer for 90 seconds: the window changes to "Unravis updated and opened in a new window", with Close and Check again. It never stays stuck.
- If the page notices first that the status read now says a different version, or the light check sees a changed version or commit (an update applied while nobody watched), it reloads once too.
- If the update did not happen (`failed`, or same version and not `launched`), the restart expectation ends and the normal screens return.

New copy (Go):
- `internal/restarthandoff`: just before launching setup, the old app writes `update-restart.json` (port, session token, expiry) in the session folder, owner-only, written atomically. The new copy takes it once at startup and always deletes it.
- If the old port binds, the new copy uses the same port and token, so the old page's session is still valid and its recovery call succeeds.
- If the port is taken, the new copy starts as before (new token, random port). The old page cannot reach it, which is the "new window" outcome above, and the new copy opens one tab.
- On the same port the new copy waits 20 s for `POST /api/ui/returned` before opening a browser tab. If the old page calls it, no tab opens. If it does not, one tab opens after 20 s.
- The record is removed again if setup could not be launched, if the write fails the update still goes ahead, and the record is ignored when `--port`, `AUDIT_SESSION_TOKEN`, `--demo` or a non-interactive start is in use.

## Same port versus new port

| Case | Old page | New copy |
| --- | --- | --- |
| Port free (usual) | Reloads by itself onto the new version | Same port and session, opens no tab |
| Port taken | Says "opened in a new window" after 401 or 90 s | New port, opens one tab |
| Record missing, expired or unreadable | Same as port taken | Same as port taken |
| Old page closed | n/a | Opens one tab after 20 s |
| Tray-only restart (`--background`, no browser) | Reloads by itself (same port and session are kept; the tray start counts as interactive) | Opens no tab, as always |

## Security note

The session token now crosses a process boundary in a file. It is the same token that already sits in `session.json` while the app runs. The handoff file is owner-only, consumed once, deleted on read or on launch failure, valid for 10 minutes, size-capped when read, and ignored when the person chose a port or token. `POST /api/ui/returned` needs the session token like every other UI route and only closes a channel.

## Why there is no Playwright spec

The e2e harness runs a prebuilt demo exe from the main checkout and cannot be rebuilt here (web/dist is generated and not part of this change), and a real install needs the setup program and a UAC prompt, which the harness cannot do. The page state machine is unit tested with mocked timers instead (`web/tests/updateRestart.test.cjs`), and the Go side with `internal/restarthandoff`, `internal/server/page_returned_test.go` and `cmd/audit-explorer/restarthandoff_test.go`. A real update is on the backlog (BL-UPD-02).

## New wording needing owner OK

All in `web/src/lib/copy/updatesCopy.ts`.
- `restartingSub`: "Unravis is restarting. This page reloads by itself when it is back."
- `movedTitle` and `statusTitle.restarted`: "Unravis updated and opened in a new window"
- `movedSub`: "This page cannot follow it. Use the new Unravis window and close this page. If you do not see one, open Unravis from the Start menu or its tray icon."
- `statusSub.restarted`: "This page cannot follow it. Use the new Unravis window and close this page."
- `checkAgain`: "Check again"

## Verified and not verified

Verified: web unit tests (page state machine with mocked timers, wiring, copy lint), Go unit tests (handoff record rules, route and parity, the new copy's port reuse, fallback and tab skipping), `go vet`, gofmt, svelte-check.

Not verified: a real install on Windows (needs UAC and the setup program), so the same-port reload in a real browser, and the port-taken fallback in the real app, have not been seen live. The demo build has no install path.
