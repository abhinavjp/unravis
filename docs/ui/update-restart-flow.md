# Update restart flow: the old page and the new copy

Owner report (rc.78, 2026-12-02): after "Update now" the old browser page stayed on the "Installing" window and showed "Unravis has stopped" at the same time, and a new tab opened. This note records what was found, what was changed and what is still unverified.

## What was found (read-only investigation)

1. The app launches `unravis-setup --silent --close-app` and the install state becomes `launched`. Setup closes the app and starts a new copy.
2. The old page had no way to notice the restart. The last status reply it kept was `launched`, so the window stayed on "Installing" for as long as the page was open. Nothing polled for the app coming back and nothing timed out.
3. While the app was gone, the page's ordinary liveness rules ran as usual: three lost reads, or one failed 20-second light check, raised "Unravis has stopped". The window is a top-layer dialog, so both were on screen at once.
4. The new copy has a random port (`defaultPort = 0`) and a new random session token, so the old page could never reach it (it either gets nothing, or a 401 from a different run). Nothing told the new copy a page was already open, so it opened its own tab. That tab is by design for a normal start, but it is the "extra tab" after an update.

## What the fix does

Old page (web):
- A `launched` reply starts a plain-timer recovery (plain `setTimeout`, not the visible-only poll, so a background tab still follows). It asks `POST /api/ui/returned` every 2 s, with a proof and never with the session token (see "The proof exchange").
- From the first lost read of a launched update the page stops sending its session token anywhere (`holdSession` in `livenessCore.ts`: every request fails as unreachable and the journey log is blanked). The hold ends only when the app has proved it holds the session, or when the restart is over without the update happening.
- While the restart is expected, the "stopped" and "earlier run" banners stay quiet (`expectRestart` in `livenessCore.ts`, capped at 15 minutes). The window and the bar say "restarting" instead. The window and the stopped banner can no longer disagree.
- A 2xx whose body carries the app's proof (same port, same session): the page has told the app it is here, and reloads once onto the new version. A 2xx without the right proof counts as another program and is refused.
- A 401, a wrong proof (another run or another program answers at this address) or no answer for 90 seconds: the window changes to "Unravis updated and opened in a new window", with Close and Check again. It never stays stuck.
- If the page notices first that the status read now says a different version, or the light check sees a changed version or commit (an update applied while nobody watched), it first proves the app the same way and reloads once only on a verified answer.
- If the update did not happen (`failed`, or same version and not `launched`), the restart expectation ends and the normal screens return.

New copy (Go):
- `internal/restarthandoff`: just before launching setup, the old app writes `update-restart.json` (port, session token, expiry) in the session folder, owner-only, written atomically. Any older record is removed first, and removed again if the write fails (a Windows rename onto a locked file), so a failed write never leaves a stale record to adopt. The new copy claims it once at startup by renaming it to a unique name, reads that, and deletes it. A failed rename means no record; a claimed file that cannot be deleted can never be claimed again, and a later start sweeps it once it is 10 s old (the claim time is in its name; a younger one may belong to another start that began a moment ago). The same sweep removes leftover `.restart-*.tmp` files older than the record life. The record lives 2 minutes. A slower setup (a long administrator prompt) only costs the page its reload: the new copy then starts on a new address and opens its own page, as it always did.
- If the old port binds, the new copy uses the same port and token, so the old page's session is still valid and its recovery call succeeds. The bind is retried every 250 ms for up to 4 s (the old process may still be exiting) before giving up.
- If the port is taken, the new copy starts as before (new token, random port). The old page cannot reach it, which is the "new window" outcome above, and the new copy opens one tab.
- On the same port the new copy waits 45 s for a verified `POST /api/ui/returned` before opening a browser tab. If the old page calls it, no tab opens. If it does not, one tab opens after 45 s. If that open fails, the one-time link is printed to the console as for any start that opened no browser (never to the log), and the launch code lives 10 minutes in this case, longer than the wait.
- The record is removed again if setup could not be launched (this includes a setup program that closes within 3 s), and by a timer if the old app is still running once the record's life is over (a cancelled or failed setup). If the write fails the update still goes ahead.
- A record is written, and taken, only by an interactive start of the real app (`startIsInteractive`: not `--no-browser`, never pipe mode, with or without `--loopback`, and Windows only) whose port and session the person did not choose. So a token given in `AUDIT_SESSION_TOKEN` is never copied to disk, and `--port`, `--demo` and pipe runs write and take nothing.

## The proof exchange (why the page never sends its token to an unverified peer)

While the app restarts, its old address is free and another program on this PC could bind it. The old page therefore never sends the real `X-Audit-Token` there. `POST /api/ui/returned` is a public route (no token header) that proves the session with HMAC-SHA256 instead:

1. The page makes a random 32-byte nonce and sends `{nonce, proof}` with `proof = HMAC(token, "unravis-return-client-v1" 0x00 port 0x00 nonce)`. Here `port` is the page's own port (`location.port`).
2. The app checks the proof (constant time) against its own token and the TCP port the connection arrived on. Only then does it tell the launch code that the page is back, and it answers `{proof}` with `proof = HMAC(token, "unravis-return-server-v1" 0x00 port 0x00 nonce)`.
3. The page reloads only if that answer matches. A wrong or missing proof (another program, another run with a new token) gets the page the "new window" outcome, and the page drops its token.

The nonce stops replay, the two labels stop a reflected proof, and the port stops one local port relaying the exchange to another. The route keeps the Host and Origin checks, answers POST only, requires `application/json`, refuses `Sec-Fetch-Site` values other than `same-origin`, caps the body at 4 KB and counts only failures (a bad shape or a bad proof) against a limiter of its own, 120 per window, so a program flooding junk gets 429 for its own junk while a valid proof is never limited and cannot be locked out (the page reads a 429 as the app being down). The route has no separate cap on total requests: checking a proof is one HMAC over a body of at most 4 KB. Same design as `internal/sessionproof`; the proofs share fixed test vectors in Go and in `web/tests/returnProof.test.cjs`.

## Same port versus new port

| Case | Old page | New copy |
| --- | --- | --- |
| Port free (usual) | Reloads by itself onto the new version | Same port and session, opens no tab |
| Port taken | Says "opened in a new window" after 401 or 90 s | New port, opens one tab |
| Record missing, expired or unreadable | Same as port taken | Same as port taken |
| Old page closed | n/a | Opens one tab after 45 s |
| Tray-only restart (`--background`, no browser) | Reloads by itself (same port and session are kept; the tray start counts as interactive) | Opens no tab, as always |

## Security note

The session token now crosses a process boundary in a file. It is the same token that already sits in `session.json` while the app runs. The handoff file is owner-only, claimed once by rename and then deleted, valid for 2 minutes, size-capped when read, never written when the person chose the token or port, and never written in pipe mode. `POST /api/ui/returned` takes no token: it takes a proof and gives one, and the page never sends the real token to an address that has not proved it holds it.

Residual risks, stated plainly: (1) the page keeps polling the status route with the token until its first lost read, so a program that binds the port in the few seconds between the app's exit and that read (one poll, 3 s) could receive one request carrying the token. This window is the page's ordinary polling and was there before; the hold closes it after the first miss. (2) The same applies to any plain crash of the app, outside an update: the page keeps its normal behaviour there, which is out of scope here. (3) The record on disk is as exposed as `session.json` for up to 2 minutes. This hand-off of a secret through a file needs a security review.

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
