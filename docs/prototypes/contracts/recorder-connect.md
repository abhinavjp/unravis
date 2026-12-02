# Contract: recorder-connect

Prototype file: web/prototype/recorder-connect.html (the "Connect the recorder" popup for Redis and Mongo, the SQL step, the manage view, and the "Start the tutorial" button with its first-visit tour)
Approved by nachi: 2026-12-01 06:53:15Z ("Prototype approved"). Design gate and reviews: docs/prototypes/reviews/recorder-connect-{design-gate,r1,r2,r3,triage-r1,triage-r2,triage-r3}.md
Drift record (written at build time): docs/prototypes/drift/recorder-connect.md

Container: modal dialog (`<dialog>` with a scrim) opened from the Blackbox drawer and the status popup. One frame with a head (title, server label, "Step n of 4" line, 4-dot stepper), a scrolling body and a fixed foot (Back left, Close, one primary right). Escape closes it and returns focus to the control that opened it. It keeps the real app's tokens and focus trap.

Layout regions: head, body, foot. In "manage" mode (already connected) the stepper and step line are hidden and the body is one panel with the current state and the actions.

| Component | Widget type | Notes |
|---|---|---|
| Title and server label | h2 + sub line | "Connect Redis to the recorder" or "Redis and the recorder" (manage); server label under it |
| Stepper | 4-dot ordered list: Connection, Read-only user, Recorder access, Recording | Done dots show a tick; current has aria-current="step"; step 2 may read "Already set" or "Not needed" |
| Saved connection | select ("Type a new connection" first) | Same saved-connection idea as the Case wizards |
| Address | text input + hint | Suggested from the server name; Mongo address excludes user and password |
| User name (optional) | text input + hint | Hidden when the Redis is older than 6 |
| Password | password input with show/hide | Never echoed; stored sealed; the same field names as the Case wizards |
| Check / Test and list databases | primary button, result panel | Next stays disabled until a check has passed |
| Result panel | status sentence per state | ok, refused, down, old (Redis before 6), wide (Mongo account can write), missing |
| Make the read-only user | script box (read-only textarea) + Copy | Built from the recorder's allowlist, not hand-typed |
| Recorder access | save control, then "I ran it. Check" | Last step before recording |
| Manage panel | summary + actions (Change, Forget, Check again) | Shown when state is ok |
| Tour | spotlight popup: count, title, text, Back, Next, Skip tour | First visit per server or after a data reset; Esc closes and the tour comes back later |
| Start the tutorial | secondary button in the drawer head, status popup head and connect head | Always replays the tour; never auto-opens on a repeat visit |

Key states (one screenshot each, in docs/prototypes/reviews/recorder-connect-shots/ or the fidelity output folder):
1. redis-step1-nothing-saved
2. redis-step1-checked-ok
3. redis-step1-refused
4. redis-step1-down
5. redis-old-version (no user step, password only)
6. redis-step2-make-user (script box)
7. redis-step3-recorder-access
8. redis-step4-recording
9. redis-manage-ok
10. mongo-step1-checked, mongo-wide (account can write)
11. sql-step1 (Windows login, nothing to type)
12. tour-step-one, tutorial button in the drawer head

Primary buttons: Check, Test and list databases, Next, Make the read-only user, Test again, Save for the recorder, I ran it. Check, Done, Close

Reuse allowed: `BlackboxSqlCollect.svelte` wiring and `blackboxSql*.ts` helpers (logic stays; markup and container follow the prototype), existing CSS tokens, the real tour component. `Drawer.svelte` is NOT reused: the container is a dialog.

Data: every state above is driven by the real status the recorder writes (`redis-status.json` and the Mongo equivalent) and the real credential route. No demo state ships in the built screen. The prototype's own state picker is not built.

Deviations: listed by the builder in the PR under "Deviations" and in docs/prototypes/drift/recorder-connect.md. Expected: the prototype's demo state picker (not built), the saved-connection list (real list from the server, may be empty), anything the backend cannot provide yet (named in the PR).
