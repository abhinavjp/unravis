# P-09 source-manager

Item folder: `.forge/bl-1006-bulk-add-sources/` (spec.md, decisions.md, context.md). Run every Eval in Git Bash from the repository root, except lines starting `powershell`. `$BASE` is the commit this packet branched from; the builder writes `Base: <sha>` in the first commit message (SHARED-RULES R3).

Wave W1 (new, 2026-12-08, from the owner's custom answer to D-1). Risk **high**: it opens and closes database connections that use saved passwords through the key keeper, and it must stay inside what a scoped AI host may read. Touches credentials: YES (saved connections, the key keeper). Release: rc.85. Covers `spec.md` REQ-030 to REQ-036. Reviewed in P-06 (Opus). The owner's answer is the go for this packet (no new collector or agent: it adds no recorder and no service).

## Outcome

The RC Agent can read ALL the saved sources it is allowed to read, although Unravis keeps at most 8 open at once (`internal/audit/models.go:13` `MaxSources = 8`; the refusal is `errHeldLimit` at `internal/keeper/auditrepo.go:219-222` and `:282-285`). Unravis manages the cap itself:

1. When an audit read names a source that is saved (a link in the source-link store) but not open, Unravis opens it first, from the saved link, through the same repository path a person's Connect uses.
2. When 8 are open and a ninth is needed, Unravis closes the open source that was used longest ago (least recently used) and opens the new one. Closing never forgets the saved link and never deletes the source from the saved list.
3. A source that is slow to open or to read makes the read wait in a queue. Nothing fails because of the cap. There is no new time limit on a server read (`docs/blackbox/LOAD-NOT-DURATION.md`); the manager limits only its own work (one open at a time, a fixed pause between opens).
4. A source that cannot be opened (the saved connection has no stored password, the keeper is stopped, the host is down) is reported with its plain reason for that source only; it is not reported as "cap reached".
5. A scoped AI host never gets a source outside its grant: the manager opens a source only when the caller's own scope already names it (`internal/mcp/bridge.go:331` `checkScope`, `b.scoped`, `b.sources`). The manager never widens a grant.

## Write scope

UNVERIFIED file names: the builder confirms each with the grep named and records the result in the PR.

- `internal/sourcemgr/manager.go` (new package: the open set, the least-recently-used order, the queue, the pause)
- `internal/sourcemgr/manager_test.go` (new)
- `internal/keeper/auditrepo.go` (only a new method that closes one open source and leaves its saved link; `DeleteSource` at `:377` also drops the link, so it cannot be used. UNVERIFIED: whether a close-only call exists; `grep -n "discardLocal\|discardHeld" internal/keeper/auditrepo.go`)
- `internal/keeper/auditrepo_close_test.go` (new)
- `internal/server/source_manager.go` (new: wires the manager into the handler; a function that opens ONE saved link on demand, built on the existing `reconnectPass(ctx, budget, only, cooldown)` at `internal/server/reconnect.go:513`)
- `internal/server/source_manager_test.go` (new)
- `internal/server/reconnect.go` (only what is needed to expose "open this one link now"; UNVERIFIED how much)

## Must not change

`audit.MaxSources` (the cap stays 8; raising it is out, see `decisions.md` D-1), the sources routes' answers for sources that are open today, `sourcelinks` (ids and names only, no password), `internal/mcp/bridge.go` scope checks (read, never edited), the credential rule (no password is read, logged or returned), the key keeper's protocol (`internal/keeper/proto.go`).

## Changes

1. `sourcemgr.Manager`: `Ensure(ctx, ids []string) error` makes every id open (opening and closing as needed) before a read runs; `Touch(id)` marks a source used; the open set is at most `audit.MaxSources`. An `Ensure` for more than 8 distinct ids in one call is refused with a plain sentence that names the other 8-limit ("one question can name at most 8 sources", `internal/audit/query.go:11`) and does not try to open them all; the agent then splits the question (see P-11).
2. Order of use: every successful read through the repository calls `Touch`. When a source must be closed, the one with the oldest `Touch` goes, never one that has a read in flight.
3. Queue: opens are done one at a time per saved connection and one at a time overall; the caller waits (the request stays open, no new timeout) and its context cancel is honoured. The manager exposes how many are waiting (used by P-10 and P-12).
4. The hook: before an audit read runs, the handler passes the source ids of the request to `Ensure`. UNVERIFIED which function that is; `grep -n "sourceIds\|SourceIDs" internal/server/*.go | grep -v _test` lists the places and the builder records the one common entry point (a single call, not one per route).
5. The scoped host rule (point 5 of Outcome) is tested by a fake bridge with a grant of two ids and a request for a third.
6. Closing never touches the key keeper's stored password and never writes the link store (a test compares the link store before and after).
7. Audit and log lines: one line per open and per close with the source id, the reason (`asked`, `rotated`) and counts. Never a connection label, address, database or collection name.
8. Tests created here: `TestManagerOpensASavedSourceOnDemand`, `TestManagerClosesTheLeastRecentlyUsedAtTheCap`, `TestManagerNeverClosesASourceInUse`, `TestManagerQueuesASlowOpenWithoutFailing`, `TestManagerReportsAnUnopenableSourceByItsOwnReason`, `TestManagerNeverWidensAScopedGrant`, `TestManagerCloseKeepsTheSavedLink`, `TestManagerRefusesMoreThanEightIdsInOneCall`.

## Proof

Unit tests with fakes pass. The live proof is P-07 step 7 (a read of a closed source on the owner's PC opens it and closes the least recently used one; ids and counts only). Nothing is verified on live data by this packet.

## Depends on

None inside this item for the start. The Opus review P-06 covers it; merge waits for that verdict. No prototype approval is needed (no screen). Lane place: `internal/keeper/auditrepo.go` and `internal/server/reconnect.go` are in no lane (grep of `.forge/bl-10*/packets` found only BL-1006 P-09 writing them; the other packets that name these paths only read them: UNVERIFIED, the builder repeats the grep). The doors packet P-10 follows this one.

## Eval

1. `go test ./internal/sourcemgr -run '^(TestManagerOpensASavedSourceOnDemand|TestManagerClosesTheLeastRecentlyUsedAtTheCap|TestManagerNeverClosesASourceInUse|TestManagerQueuesASlowOpenWithoutFailing|TestManagerReportsAnUnopenableSourceByItsOwnReason|TestManagerNeverWidensAScopedGrant|TestManagerRefusesMoreThanEightIdsInOneCall)$' -count=1 -v 2>&1 | grep -c '^--- PASS: '` prints 7 (all created here).
2. `go test ./internal/keeper ./internal/server -run 'TestManagerCloseKeepsTheSavedLink|TestSourceManager' -count=1 -v 2>&1 | grep -c '^--- PASS: '` prints at least 2 (`TestManagerCloseKeepsTheSavedLink` and one `TestSourceManager...` test, both created here).
3. `grep -c 'MaxSources = 8' internal/audit/models.go` prints 1 (the cap is unchanged).
4. `go test ./internal/keeper ./internal/server ./internal/audit -count=1` exits 0 (nothing that exists changed).
5. `git diff --name-only $BASE..HEAD | grep -vxF -e internal/keeper/auditrepo.go -e internal/server/reconnect.go | grep -vc '^internal/sourcemgr/\|^internal/keeper/auditrepo_close_test.go$\|^internal/server/source_manager'` prints 0.
6. `node tools/completeness/check.mjs --mode pr --base $BASE --head HEAD` exits 0.
7. No password or address in a log line: `go test ./internal/sourcemgr ./internal/server -run 'TestManagerLogLinesHoldIdsAndCountsOnly' -count=1 -v 2>&1 | grep -c '^--- PASS: '` prints at least 1 (created here).

## Parity

- CLI: `unravis audit sources list` (exists; P-10 makes it list saved closed sources too). The manager itself has no command: it acts when any door reads.
- MCP: `audit_list_sources` (exists; changed in P-10). Every audit read tool benefits (`audit_compare`, `audit_get_requests` and the others open the source on demand).
- Code mode: `unravis.audit_list_sources` and the audit functions (same bridge code). Parity eval: P-12 `TestBL1006DoorsOpenAClosedSource` calls the shared code through the CLI path, the MCP bridge and the Code mode binding.
