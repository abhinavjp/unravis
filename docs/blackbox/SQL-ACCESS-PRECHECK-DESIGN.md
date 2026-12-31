# SQL access pre-check and `sql.auto` (BL-692): design

Status: built 2026-12-30 as explicit opt-in under the security review conditions (`internal/bbsql/autostart.go`); not verified live. Today `install-sql` leaves `UnravisBlackboxSql` stopped with its off latch set, the owner
runs the printed grant, and `enable-sql` (administrator) clears the latch and starts it (W8-03, rule C14).

## Problem

Only the service account `NT SERVICE\UnravisBlackboxSql` can say whether its own grant is in place, so there is no offline check by
anyone else. Starting the service normally before the grant latches a denial that survives restarts.

## Proposal: a "waiting for grant" state inside the SQL service

1. A new state word, `waiting-grant`, written only by `install-sql`, and only when `sql.auto` is true. It is not the off latch.
2. In that state the service runs the existing rights proof and nothing else, at most once an hour (no sampler, no query text, no file
   but `status.json`). A refused login or missing permission does not latch and is not a strike.
3. The first good proof moves the state to normal collection at the configured profile. One way only: nothing ever moves a state back to
   `waiting-grant`.
4. Every other state (off latch, `denied`, auto-off) behaves as today and only `enable-sql` clears it.
5. `sql-status` and the doors say "waiting for the grant", show the grant text and the time of the last try.

## What it keeps

- The Blackbox never runs a grant (C14). The owner still does.
- No new right, account, listener or control of one service by another. No secret is read or written.
- No per-tick work: one login an hour, only while waiting.

## For the reviewer to decide

- It changes W8-03: the service runs, and tries to sign in, before the owner activates it. Each refused try is a failed-login line
  (18456) in the SQL Server error log and may raise the owner's security alerts.
- Should waiting end after a time limit (suggested: 7 days, then the off latch)?
- `sql.auto` default: `WHOLE-STACK.md` 4.2 suggests on for new installs, off for existing ones. Needs the owner's decision.
- A wide-rights login (for example the service added to sysadmin) is a warning, not a refusal (rc.90). Should auto-start still arm on it?
  Suggested: no, leave that to `enable-sql`.
- A stored SQL login instead of Windows sign-in: keep manual. A wrong password retried hourly can lock the login.
- Older programs must read `waiting-grant` as off: confirm the strict state parser refuses it and fails closed.
- Proof needed before release: a real Windows server with and without the grant (BL-141, BL-555).
