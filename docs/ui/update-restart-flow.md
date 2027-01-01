# Update restart flow: the old page and the new copy

Owner report (rc.78, 2026-12-02): after "Update now" the old browser page stayed on the "Installing" window and showed "Unravis has stopped" at the same time, and a new tab opened. This note records what was found, what was changed and what is still unverified.

## What was found (read-only investigation)

1. The app launches `unravis-setup --silent --close-app` and the install state becomes `launched`. Setup closes the app and starts a new copy.
2. The old page had no way to notice the restart. The last status reply it kept was `launched`, so the window stayed on "Installing" for as long as the page was open. Nothing polled for the app coming back and nothing timed out.
3. While the app was gone, the page's ordinary liveness rules ran as usual: three lost reads, or one failed 20-second light check, raised "Unravis has stopped". The window is a top-layer dialog, so both were on screen at once.
4. The new copy has a random port (`defaultPort = 0`) and a new random session token, so the old page could never reach it (it either gets nothing, or a 401 from a different run). Nothing told the new copy a page was already open, so it opened its own tab. That tab is by design for a normal start, but it is the "extra tab" after an update.

## What the fix does

Old page (web):
- The moment the page learns the state is `launched` (from any reply) it stops sending its session token anywhere (`holdSession` in `livenessCore.ts`: every request fails as unreachable and the journey log is blanked), and starts a plain-timer watch (plain `setTimeout`, not the visible-only poll, so a background tab still follows). The watch asks `POST /api/ui/returned` every 2 s, with a proof and never with the session token (see "The proof exchange").
- The old app, still running while setup works, answers the proof too, without a salt. The page then lifts the hold for one status read: still `launched` holds again and keeps watching (the 90 s and 15 minute limits start again), anything else (a cancelled or failed setup) ends the watch and returns to normal.
- The new copy answers with a salt. The page works out a one-time code from it and opens `/launch?c=<code>` at the new copy's own port, which brings the new session. The old token stays on hold and is never sent to the new copy.
- While the restart is expected, the "stopped" and "earlier run" banners stay quiet (`expectRestart` in `livenessCore.ts`, capped at 15 minutes). The window and the bar say "restarting" instead. The window and the stopped banner can no longer disagree.
- A 2xx without the right proof counts as another program and is refused.
- A 401, a wrong proof (another run or another program answers at this address) or no proven answer for 90 seconds: the window changes to "Unravis updated and opened in a new window", with Close and Check again. It never stays stuck.
- A page that never saw a reply that says `launched` (an idle or second tab during an update nobody watched) has no return secret, so it cannot come back by itself. Its next read is refused by the new copy and it shows the "started again" strip, and the new copy opens its own page. A page that saw `launched` without a secret says "opened in a new window". The version check in `noteAppVersion` cannot bring such a page back either: a new copy always has a new session.

New copy (Go):
- `internal/restarthandoff`: just before launching setup, the old app writes `update-restart.json` (port, return secret, expiry) in the session folder, owner-only, written atomically. Any older record is removed first, and removed again if the write fails (a Windows rename onto a locked file), so a failed write never leaves a stale record to adopt. The new copy claims it once at startup by renaming it to a unique name, reads that, and deletes it. A failed rename means no record; a claimed file that cannot be deleted can never be claimed again, and a later start sweeps it once it is 10 s old (the claim time is in its name; a younger one may belong to another start that began a moment ago). The same sweep removes leftover `.restart-*.tmp` files older than the record life. The record lives 2 minutes. A slower setup (a long administrator prompt) only costs the page its reload: the new copy then starts on a new address and opens its own page, as it always did.
- The new copy always serves the app on a fresh random port with a fresh token, as on any start. If the old port binds, it also listens there for 5 minutes, with a handler that answers `POST /api/ui/returned` and nothing else (`OldAddressHandler`, `serveOldAddress`): every other request is a 404. The bind is retried every 250 ms for up to 4 s (the old process may still be exiting) before giving up.
- If the port is taken, the new copy drops the secret. The old page cannot reach it, which is the "new window" outcome above, and the new copy opens one tab.
- With the old port the new copy waits 45 s for an old page to open its one-time code before opening a browser tab. If one does, no tab opens. A proof alone does not count, so a program that replays one cannot stop the tab. If it does not, one tab opens after 45 s. If that open fails, the one-time link is printed to the console as for any start that opened no browser (never to the log), and the launch code lives 10 minutes in this case, longer than the wait.
- The record is removed again if setup could not be launched (this includes a setup program that closes within 3 s), and by a timer if the old app is still running once the record's life is over (a cancelled or failed setup). If the write fails the update still goes ahead.
- A record is written, and taken, only by an interactive start of the real app (`startIsInteractive`: not `--no-browser`, never pipe mode, with or without `--loopback`, and Windows only) whose port and session the person did not choose. So `--port`, `--demo` and pipe runs write and take nothing.

## The proof exchange (why the page trusts nothing at its old address)

While the app restarts, its old address is free and another program on this PC could bind it. Some tabs send it the old session token before they learn of the launch: the 20 second check of an idle or second tab, the second look after a lost install reply, a page reloaded during setup. So the old token must be worthless afterwards: **every copy makes its own session token**, and none is ever handed over.

What is handed over is the **return secret**: 32 random bytes, one per running app, not a session. A page gets it only in an update reply whose state is `launched` (`returnSecret`; api.ts takes it out of the reply and keeps the first one in memory). The new copy gets it from the record. Nobody sends it again. `POST /api/ui/returned` is a public route (no token header) that uses it as an HMAC-SHA256 key:

While a page waits for the restart (it holds the secret, or its session is on hold) **it fetches no program code**: every dynamic import goes through `loadCode` (`livenessCore.ts`), which refuses. The Updates page is fetched before the first status read, so it is there to show the progress. A cancelled or failed setup clears the secret and lifts the block.

1. The page makes a random 32-byte nonce and sends `{nonce, proof}` with `proof = HMAC(secret, "unravis-return-client-v1" 0x00 port 0x00 nonce)`. Here `port` is the page's own port (`location.port`).
2. The app checks the proof (constant time) for the TCP port the connection arrived on, and answers `{proof, salt, port}` with `proof = HMAC(secret, "unravis-return-server-v1" 0x00 port 0x00 nonce 0x00 salt 0x00 newport)`. The copy that launched the update sends no salt and no port. The copy that started after it makes a fresh one and arms the launch code `HMAC(secret, "unravis-return-code-v1" 0x00 port 0x00 nonce 0x00 salt)` for 30 s, for one use.
3. The page trusts only a matching answer. With a salt it works out the same code and opens the existing `/launch` link with it on `127.0.0.1:newport`. A wrong or missing proof gets the page the "new window" outcome, and the page drops its token.

The new copy accepts the handed secret for 5 minutes. The codes of returning pages are kept apart from the start link's code, one for each page, so several tabs can come back and none cancels another.

Attacks that were considered:
- **Captured old token**: of no use, the copy it belonged to is gone.
- **Replay**: a program keeps the page's proof, frees the port and sends the proof to the new copy. It gets a proof and a salt, but the code is not in the answer and needs the secret. Each nonce is answered once, and the real page's own code is not disturbed.
- **Relay**: the port in the proof stops a relay to a copy on another port (which also keeps no secret). A program that frees the port but keeps a connection it accepted from the browser can pass the exchange on, but the page then opens the link on the new port, over a connection that program never had.
- **Leftovers on the old address**: a program that had the port can make a reloaded tab register a service worker there, or leave cached files. Nothing of the app, no code and no session is ever served or sent on that address again, and a service worker there cannot see a navigation to another port. It can only drop or pass on the exchange. Each answer there is `no-store` and sends `Clear-Site-Data` for storage (service workers included), and for the cache too on everything but the page's own question, because clearing the cache can take longer than the page waits.
- **Hostile code in the waiting page**: a lazily loaded part fetched from the program on the port would run in the page and read the secret. `loadCode` stops that, and a test checks that no dynamic import goes around it.
- **Reflection**: the labels differ, and the server proof covers the salt and the new port, so changing either is noticed.

The route keeps the Host and Origin checks, answers POST only, requires `application/json`, refuses `Sec-Fetch-Site` values other than `same-origin`, caps the body at 4 KB and counts only failures (a bad shape or a bad proof) against a limiter of its own, 120 per window, so a program flooding junk gets 429 for its own junk while a valid proof is never limited and cannot be locked out (the page reads a 429 as the app being down). The proofs share fixed test vectors in Go and in `web/tests/returnProof.test.cjs`.

## Same port versus new port

| Case | Old page | New copy |
| --- | --- | --- |
| Port free (usual) | Opens the new version by itself (on the start view) | New port and session, answers on the old port for 5 minutes, opens no tab |
| Port taken | Says "opened in a new window" after 401 or 90 s | New port, opens one tab |
| Record missing, expired or unreadable | Same as port taken | Same as port taken |
| Old page closed | n/a | Opens one tab after 45 s |
| Tray-only restart (`--background`, no browser) | Reloads by itself (the tray start counts as interactive) | Opens no tab, as always |

## Security note

The return secret crosses a process boundary in a file. The file is owner-only, claimed once by rename and then deleted, valid for 2 minutes, size-capped when read, never written when the person chose the token or port, and never written in pipe mode. Whoever can read it can read `session.json` too.

Residual risks, stated plainly: (1) A page without the secret cannot tell the app from a program that took the port. If it reads the status there, that program can answer `launched` with a secret of its own, and the page then opens that program's `/launch`; a reload by hand during the gap shows the same. It gets a page at the old address and the dead token, never a session of the new copy. (2) Ports are random: if a later run is given that same port and the browser still has a hostile service worker for it, the worker could act on that run. This holds for any local program that ever had the port, with or without an update; `Clear-Site-Data` removes it only when a request reaches the new copy on the old address. A part of the page that was already being fetched in the instant of the launch is not stopped. (3) A program that runs as the same Windows user can read `session.json` and is out of scope. (4) Other local programs can still refuse service by holding the port: the new copy then opens its own page.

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
