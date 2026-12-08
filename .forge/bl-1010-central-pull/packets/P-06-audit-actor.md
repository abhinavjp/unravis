# P-06 The Servers audit line names its actor

Wave: W1.1. Risk: high (changes the hash-chained audit record; Opus review P-20). Release: rc.85. Covers REQ-053, REQ-073.

## Outcome

`audit.Record` gets an `Actor` field (`ui`, `cli`, `schedule`; `mcp` and `code` reserved). Every Servers audit line the app writes names its actor; the UI routes write `ui`. An audit file written before this change still verifies, and a line whose actor was edited afterwards fails verification.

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
2. Add constants `ActorUI`, `ActorCLI`, `ActorSchedule`, `ActorMCP`, `ActorCode` and a check that refuses any other value with `ErrInvalidActor`; `Append` refuses an empty actor for the verbs `pull-start`, `keep-current-on`, `keep-current-off` (reads may leave it empty).
3. `srvAuditRecord` takes an actor; the existing handlers pass `ui`. The pull job's `finish`, `read` and `cancel` lines copy the actor of the start line.
4. Add `audit.WithActor(ctx, actor)` and `audit.ActorFrom(ctx)` (default `ui`). The actor is a context value set only in-process (P-13 sets `cli` for the in-process call); a request header is NEVER read for it, so a client cannot choose its own label.

## Proof

- Real data path: the test writes a file with the OLD struct JSON (a literal fixture of 3 lines taken from the shape of `servers-audit.jsonl`), opens it with the new code, appends 2 new lines and verifies all 5.

## Depends on

None.

## Eval

1. `go test ./internal/remote/audit -count=1` passes with tests named `TestOldChainStillVerifies`, `TestActorEditedFailsVerify`, `TestActorValuesRefused`.
2. `go test ./internal/server -run 'TestServersActor' -count=1` passes: a UI pull start writes `actor` `ui`; a failed audit write stops the pull (existing behavior kept).
3. `grep -c 'omitempty' internal/remote/audit/audit.go` is at least 1 on the Actor line: `grep -n 'Actor' internal/remote/audit/audit.go | grep -c omitempty` is 1.
4. `go vet ./internal/remote/audit ./internal/server` exits 0.
5. `go test ./internal/server -run 'TestServers' -count=1` passes (all existing Servers tests).
6. `node tools/completeness/check.mjs --mode pr --base origin/develop --head HEAD` exits 0
7. `bash tools/ci/prepush.sh` ends with the line `ready to push` (exit 0)

## Parity

- CLI: `no: an internal audit field; the audit is read by the screen's verify route and by the review`.
- MCP: `no: the audit chain is not an MCP surface`.
- Code mode: `no: same reason as MCP`.
- Eval: the actor reaches the three doors through P-13 and P-14, which write `cli` lines (their eval 4).
