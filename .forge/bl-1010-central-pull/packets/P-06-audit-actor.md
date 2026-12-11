# P-06 The Servers audit line names its actor

> **Stays in rc.85 (replan 2026-12-08).** The rest of BL-1010 is deferred last, but BL-1006 P-02 needs the one audit actor helper (`audit.WithActor`, `audit.ActorFrom`) that this packet writes, and "who asked" is not specific to a central Unravis. Changes: (1) it no longer waits for P-01 (P-01 is deferred last); the file order on `internal/server/servers.go` is now P-06 first, then P-01 and the other deferred packets; (2) the Opus review named below as P-20 is deferred last, so this packet's audit-record change (the hash-chained record gains an `Actor` field) is reviewed inside BL-1006 P-06 (the credentials review), which must name `internal/remote/audit/audit.go` in its scope; (3) lines of its Write scope that touch `srvPullStart` and `srvRunPull` stay (they exist today). Everything else is unchanged.

Item folder: `.forge/bl-1010-central-pull/` (spec.md, decisions.md, context.md). Wave: W1 step 1. Risk: high (changes the hash-chained audit record; Opus review P-20). Release: rc.85. Covers REQ-053, REQ-073.

## Outcome

`audit.Record` gets an `Actor` field (`ui`, `cli`, `schedule`; `mcp` and `code` reserved). Every Servers audit line the app writes names its actor; the UI routes write `ui`. An audit file written before this change still verifies, and a line whose actor was edited afterwards fails verification. This packet owns the one shared helper for "who asked" (`audit.WithActor`, `audit.ActorFrom`); other items (BL-1006 P-02 for `source_list_imported`) use it and never read a request header for the actor (ADV-21).

## Write scope

- `internal/remote/audit/audit.go`
- `internal/remote/audit/audit_test.go`
- `internal/server/servers.go` (only `srvAuditRecord`, its callers' signature and the audit records built in `srvPullStart` and `srvRunPull`)
- `internal/server/servers_actor_test.go` (new)

## Must not change

- Any file outside `## Write scope`.
- The sealed secret path: no secret, key or password may enter a new answer, log line, audit line or error (REQ-070).
- Any remote write: this packet only reads servers (REQ-072).
- The meaning of `Prev` and `Hash` and the digest of lines that have no actor: an old line must produce the same digest as before.
- Route paths and the body shapes of existing routes.
- The activity log (`internal/activitylog`): its `claude` actor is not used here.

## Changes

1. Add `Actor string `json:"actor,omitempty"`` to `Record`; place it LAST in the struct so the JSON of an old record is byte-identical (the digest is of the marshalled JSON, `audit.go:231-244`).
2. Add constants `ActorUI`, `ActorCLI`, `ActorSchedule`, `ActorMCP`, `ActorCode` and a check that refuses any other value with `ErrInvalidActor`; `Append` refuses an empty actor for the verbs `pull-start`, `keep-current-on`, `keep-current-off`, `keep-current-pause` and `trim` (reads may leave it empty). The last two verbs are written by P-12.
3. `srvAuditRecord` takes an actor; the existing handlers pass `ui`. The pull job's `finish`, `read` and `cancel` lines copy the actor of the start line.
4. Add `audit.WithActor(ctx, actor)` and `audit.ActorFrom(ctx)` (default `ui`). The actor is a context value set only in-process (P-13 sets `cli` for the in-process call, P-12 sets `schedule`); a request header is NEVER read for it, so a client cannot choose its own label.

## Proof

- Real data path: the test writes a file with the OLD struct JSON (a literal fixture of 3 lines taken from the shape of `servers-audit.jsonl`), opens it with the new code, appends 2 new lines and verifies all 5.

## Depends on

P-01 (both edit `internal/server/servers.go`; P-01 is first, then this packet, then P-07 and P-09: plan.md, shared files). No other wait. No lane place (SHARED-RULES R1). Cross-item: BL-1006 P-02 uses this packet's `audit.WithActor` and `audit.ActorFrom` and starts only after this packet is merged, so it also waits for P-01 (BL-1006 P-02 `## Depends on` should name BL-1010 P-01 and P-06).

## Eval

1. Scope check: `git diff --name-only $BASE..HEAD | grep -vxF -f <(sed -n '/^## Write scope/,/^## Must not/s/^- `\([^`]*\)`.*/\1/p' .forge/bl-1010-central-pull/packets/P-06-*.md) | wc -l` prints 0 (`$BASE` = the `Base: <sha>` of the first commit, SHARED-RULES R3).
2. `go test ./internal/remote/audit -run 'TestOldChainStillVerifies|TestActorEditedFailsVerify|TestActorValuesRefused|TestActorFromContext' -count=1 -v 2>&1 | grep -c '^--- PASS: '` prints 4 (created here).
3. `go test ./internal/server -run 'TestServersActor' -count=1 -v 2>&1 | grep -c '^--- PASS: '` prints 2 (created here: `TestServersActorUIPullStartWritesUI` and `TestServersActorFailedAuditStopsPull`, the existing behavior kept).
4. `grep -n 'Actor' internal/remote/audit/audit.go | grep -c omitempty` prints 1.
5. `go vet ./internal/remote/audit ./internal/server` exits 0.
6. `go test ./internal/server -run 'TestServers' -count=1` passes (all existing Servers tests).
7. `node tools/completeness/check.mjs --mode pr --base $BASE --head HEAD` exits 0.
8. `bash tools/ci/prepush.sh` ends with the line `ready to push` (exit 0).

## Parity

- CLI: `no: an internal audit field; the audit is read by the screen's verify route and by the review`.
- MCP: `no: the audit chain is not an MCP surface`.
- Code mode: `no: same reason as MCP`.
- Eval: the actor reaches the CLI door through P-13 and P-14, which write `cli` lines (their evals 2 and 4).
