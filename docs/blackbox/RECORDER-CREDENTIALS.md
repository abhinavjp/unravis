# Recorder credentials (Redis and Mongo)

Status: design note, 2026-11-30. Asked for by the owner ("is there no option to connect to Mongo and Redis in the Blackbox?"). Nothing in this note is built yet except the Redis recorder side (section 2). Needs: the owner's read of the open questions (section 8), then one Opus review of the sealed path (the coordinator is told before it starts), then the prototype (section 7), then the build slices.

## 1. The rule

A credential the recorder needs belongs to **the recorder on that server**. It is set **once per server** and never per case. A case that uses a Blackbox holds only a `blackbox` source tag and the read key; it never asks for, holds or borrows a SQL, Mongo or Redis connection (PR 529 closes the last place that did). SQL needs no stored credential at all: the recorder signs in as its own Windows login (`NT SERVICE\UnravisBlackboxSql`) with the generated grant script. Redis and Mongo have no Windows login, so they are the two places where a secret must exist.

Hard limits, the same for both:
- The secret is **sealed at rest on that server** with the machine key, in a locked folder under the Blackbox folder (access list: SYSTEM and Administrators only). It is not in `blackbox.json`, a pack, a bundle, a log line, an audit entry, an API answer, a case file, the case's saved connections, or this repo.
- It is read **only by the recorder process** while collecting. No route and no command returns it.
- It reaches the server through **standard input of one command or one authenticated local call**, never an argument, an environment variable or a file the person writes.
- The account is **read-only** and its rights are written down (section 3 and 5) with the text to remove them.
- Every failure is a fixed reason and a fixed sentence. The secret, a path and the cause never appear in them.
- The recorder collects metrics and plan facts only. No Redis values, no Mongo documents.

## 2. Redis: what exists and what is missing

Exists (recorder side, built and tested):
- `internal/bbredis/password.go`: `SavePassword`, `LoadPassword`, `RemovePassword` over `password.sealed` in the locked `<folder>\redis` folder (machine-key seal through `sealedfile.Protector`).
- `cmd/unravis-blackbox/redispassword.go`: `set-redis-password` and `clear-redis-password`. Password on standard input, tested against the Redis on this PC before saving, sent only when Redis asks for one **and** the program on the port is an installed program or a service account (`bbredis.ListenerCheck`), fixed reasons for every failure (`redis-password-invalid`, `redis-unreachable`, `redis-password-refused`, `redis-password-save`, `redis-no-password`, `redis-not-trusted`).
- The Redis collector uses the sealed password when it exists.

Missing (BL-698 says so too):
1. A **server route and panel box** to hand the password to `set-redis-password`. The panel's elevated-run helper (`Elev.Run(ctx, exe, args, elevated)`) has no standard input, so this slice needs a way to give an elevated process a secret without argv (open question Q1).
2. A **remote path** for a server this PC does not run (UK-01): the same command run through the Servers tool, with the secret typed once in the app and passed to the child's standard input only, never written down (same discipline as the SQL grant: child-process environment or stdin only, nothing persisted).
3. The panel's **Redis section reads the recorder's real state** (no password needed, password saved and working, password refused, Redis not reachable), in the same shape as the SQL section (PR 528): state words, plus "Check again". No "remove" button that forgets a secret the person cannot see; "Clear" maps to `clear-redis-password`.

## 3. Mongo: what to build

There is no Mongo collector (BL-797, owner go given in the 08:21Z relay). Spec in `docs/blackbox/MONGO-COLLECTOR.md` (next note). Credential side:

- **Account**: one user on the server's `admin` database, created by the person once, read-only. Preferred least-privilege role: a custom role with only the actions the collector uses (`serverStatus`, `replSetGetStatus`, `connPoolStats`, `top`, `getLog`, `listDatabases`, `inprog` for current operations, and `find` on `system.profile` only). Fallback if a custom role is refused by policy: the built-in `clusterMonitor`. Never `root`, `dbAdmin`, `readWrite` or any role that can read user collections. The exact action list is verified on the Sable sandbox record before it is written into the generated script.
- **Generated script**, like the SQL grant: the app shows a `mongosh` script (create role, create user with a placeholder for the password the person types into mongosh themselves) plus the revoke text. The app never generates or sees the password for creation; the person chooses it, then types it once into the Blackbox panel.
- **Storage**: `password.sealed` style file in a locked `<folder>\mongo` folder holding user, authentication database, host, port and the sealed password (`internal/bbmongo`, same shape as `bbredis/password.go`). TLS and the CA are recorded as a certificate fingerprint (pinned, like the SQL certificate), not as a stored private key.
- **Command**: `set-mongo-credentials` and `clear-mongo-credentials`, standard input for the password, test connect before saving, trust check of the listener before the password is sent, fixed reasons (same set as Redis plus `mongo-auth-refused`, `mongo-role-too-wide`). `mongo-role-too-wide` refuses an account that can read user collections or write, so a wrong account is never silently used.

## 4. Where it is configured (once per server, never per case)

| Server | How |
|---|---|
| The PC the app runs on | Blackbox panel, section "Redis" / "Mongo": the person types the password once; the app hands it to the recorder (Q1); the panel then shows the recorder's own state. |
| A remote server (UK-01) | The Servers tool runs the same command over the Salt channel. The person types the password in the app; it goes to the child's standard input; it is not stored on the PC. Until that exists the person runs `set-redis-password` / `set-mongo-credentials` on the server. |
| A case | Never. A case with a Blackbox source asks for no connection. |

## 5. Footprint and failure behaviour

Reading a sealed file is once at start and on change (`PasswordModTime`). The connection is held open and reused, one session per collector, closed on stop. The Mongo budget (CPU, memory, bytes per round, command count) goes in the collector spec with a measured before and after. A refused or unreachable credential does not stop the core tier; the collector writes a `throttled`/error marker with a fixed reason and retries on the recorder's normal back-off (never a tight loop, never failing a server read because it was slow: LOAD-NOT-DURATION).

## 6. What the Opus review looks at (one pass, announced first)

1. How the secret gets into the elevated process (Q1) and that no copy lands in a process list, log, temp file, crash dump or audit line.
2. The seal: machine key versus user key, the locked-folder ACL set before the file is written, atomic write, file-size cap.
3. The listener trust check before a password is sent, and the Mongo equivalent (pinned certificate; no downgrade to plain).
4. The role-too-wide check cannot be bypassed and cannot leak role contents.
5. No route, pack or bundle can carry the secret out (grep and a test that walks every route's answer for the planted secret).

## 7. Order of work

1. This note (Q1 to Q3 answered or defaulted).
2. Opus review of the sealed path (announced first).
3. Panel prototype: Redis and Mongo sections in the Blackbox panel, standalone HTML, opened in the owner's Chrome with a Desktop shortcut; owner approves; then the real UI.
4. Slice A, Redis end to end: route, panel box, state words, live check on this PC; then the remote path.
5. Mongo collector spec (budget, fields, read-only role), then slice B: `bbmongo`, commands, collector, panel section, live check on the Sable `BG-SRV-UK-01 - sandbox read` Mongo.
6. Every slice: footprint budget, measured before and after, an enforcing test, a fresh review, `docs/BACKLOG.md` ticked only when it works on live data.

## 8. Open questions (defaults in bold; the build starts on the defaults unless the owner changes one)

- **Q1. How the secret reaches the elevated recorder side.** Default: **the recorder service (already SYSTEM) takes it on its existing authenticated local control channel, over a per-request pipe whose access list is the app user and SYSTEM, and seals it itself.** Alternative: a new elevated run with standard input. Decided by the Opus review.
- **Q2. Mongo account shape.** Default: **custom minimal role, `clusterMonitor` as fallback.**
- **Q3. Remote servers.** Default: **same command over the Servers tool; the secret is typed in the app each time it is set and never stored on the PC.**
