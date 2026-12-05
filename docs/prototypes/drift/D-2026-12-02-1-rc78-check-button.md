---
id: D-2026-12-02-1
date: 2026-12-02
screen: blackbox-status
cause: backend-without-ui
status: closed
check-added: tools/completeness/check.mjs
---

# Strike D-2026-12-02-1: rc.78, the Check connection endpoint shipped without a button

**Found by:** the owner, 2 Dec, rc.77/rc.78: "Where is the button?"

## What differed
`POST /api/blackbox/check-connection` was built and tested, but no button reached it in the UI.

## Cause
A backend item was ticked "done" by Go tests alone; nothing required a reachable control.

## Gate that missed it
None existed.

## Closing
Closed: the completeness gates (`tools/completeness/check.mjs`, `docs/ui/BACKEND-ONLY.md`, "Definition of done: reachable" in `docs/BACKLOG.md`) now fail an API item with no screen path.
