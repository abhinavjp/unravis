# Redis and MongoDB: is the recorder connected?

The recorder runs on servers as well as PCs. It only talks to a Redis or MongoDB on its own machine
(loopback), so every sentence says "on this machine".

## Where to look

1. `unravis-blackbox redis-status` and `unravis-blackbox mongo-status` print the state in plain words
   (add `--json` for the state word). They read the public status file each group rewrites when its state
   changes, and at least once an hour. Nothing connects to Redis or Mongo to answer.
2. The diagnostics log (`diagnostics.log` in the Blackbox folder) gets one line each time the state changes, never
   one per beat: `redis state=down`, `mongo state=ok`. A group that is on but has nothing to look at (no
   Redis or Mongo listening, no saved login) writes once per run
   `group name=redis state=not-applicable why=...`.

## State words

| State | Meaning |
|---|---|
| `ok` | Answering; figures are being recorded. |
| `no-password-needed` / `no-credential-needed` | Answering and recorded; no sign-in is asked for. |
| `password-needed` / `credential-needed` | The store asks for a sign-in and none is saved. Save one (`set-redis-password`, `set-mongo-credentials`). |
| `password-refused` / `auth-refused` | The saved sign-in was refused. Check it or save a new one. |
| `down` | Not answering on this machine (stopped or restarting). The recorder looks again after a pause. |
| `not-trusted` | A program that is not an installed service holds the port; nothing was sent to it. |
| `denied` | Signed in, but the user may not read the figures. Run the read-only script from the status verb. |
| `wide` (Mongo) | The saved user may do more than read; nothing is sent. Save a read-only user. |
| `too-old-for-user` (Redis) | Redis before version 6 has no users; a password only. |
| `not-installed` | No Redis or Mongo on this machine. |
| `unknown` | The recorder has not reported yet. If the store is not on this machine, nothing is needed. |
