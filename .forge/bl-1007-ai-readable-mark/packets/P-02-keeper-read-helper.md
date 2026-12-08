# P-02 keeper-read-helper

> **HELD 2026-12-08 (owner answered BL-1007 D-1 B).** This packet was written for the A design (a prepared command, no switch in the window). It is superseded by the B plan (P-10 to P-20) and is NOT built. It stays here for reference: P-10 decides what carries over, and P-13 and P-16 carry over the read helper, the read route and the web library. It has no place in the dependency graph.

Item folder: `.forge/bl-1007-ai-readable-mark/` (spec.md, decisions.md, context.md). Run every Eval in Git Bash from the repository root, except lines starting `powershell`.

Wave W1, after the owner approves the prototype (BL-1011). Release: rc.85. Risk **high**. **Touches the Keeper** (reads the policy list; adds a test that the keeper audits mark and unmark). Flagged for the Opus security review P-07.

## Outcome

1. A method inside package `keeper` that asks the key keeper for the marks list and returns typed rows, so the dashboard never names the policy operations (the guard `TestOnlyTheCommandAndTheKeeperNameThePolicyWrites` stays green with its file unchanged).
2. A test proving the keeper writes one audit line for each mark and each unmark, naming the caller's SID and the record id and never the database, collection or reads (settles part of `UNVERIFIED` context finding 7: that the keeper writes the line; where the log file is stays for P-08). Spec: REQ-002, REQ-006.

## Write scope

- `internal/keeper/opspolicy_client.go` (new: `func (c *Client) OpsMarks(ctx context.Context) (OpsMarksView, error)`; `OpsMarksView` holds `Generation`, the 64-mark limit and rows with id, `Current`, database, collection, reads, `MarkedAt`)
- `internal/keeper/opspolicy_client_test.go` (new: `TestOpsMarksClientReadsTheList`, `TestOpsMarksClientFailsClosed`, `TestOpsMarkAndUnmarkWriteAKeeperAuditLine`)

If the existing client file already has the right place, the grep that finds it is recorded in the PR; a new file is the default so no existing keeper file changes.

## Must not change

`internal/keeper/opspolicy.go`, `opspolicy_ops.go`, `proto.go`, `auditlog.go` (no change to the policy format, the operations, who may call them or the audit line), `internal/clicore/cmdtree/sources_aireadable_test.go`, anything outside `internal/keeper`.

## Changes

1. Find the existing client and the way `Client` sends a request (grep `func (c \*Client)` in `internal/keeper`); `OpsMarks` uses the same transport and the same read class and rate limit. The wire constant for the list stays inside package `keeper`.
2. `OpsMarks` returns an error (never a partial list) on a keeper error, an unreadable policy (`unavailable`) or a reply that does not decode; the caller shows "cannot be read" then.
3. The rows carry no secret: the keeper reply holds no address, user or password. A decoded reply with an unknown field is refused, not ignored.
4. `TestOpsMarkAndUnmarkWriteAKeeperAuditLine`: with the test keeper's fake elevated caller, call mark then unmark; read the audit sink; assert two entries, `Op` `ops.mark` then `ops.unmark`, the record id, the SID, outcome `ok`, and that no database, collection or read name appears in either entry. Add a third case: a non-elevated caller's mark gives a refusal and an audit entry with a refused outcome (or, if the keeper writes none for a refusal, the test says so and asserts that no policy change happened; read `auditlog.go:16-31` first and assert what is true).

## Proof

The counted-pass line of Eval 1 prints 4. The guard passes with the file unchanged.

## Depends on

Prototype approval (BL-1011): the contract file `docs/prototypes/contracts/bl-1007-ai-readable.md` exists (pipeline step 9). No other packet. Lane place (SHARED-RULES R1): none; `internal/keeper/opspolicy_client*.go` is in no lane.

## Eval

1. `go test ./internal/keeper -run '^(TestOpsMarksClientReadsTheList|TestOpsMarksClientFailsClosed|TestOpsMarkAndUnmarkWriteAKeeperAuditLine|TestOpsMarkOperationsAreForAnAdministratorOnly)$' -count=1 -v 2>&1 | grep -c '^--- PASS: '` prints 4 (three tests are created here; `TestOpsMarkOperationsAreForAnAdministratorOnly` exists, `internal/keeper/opspolicy_test.go:91`; a test that was never written is not counted, so the count would be lower).
2. `go test ./internal/clicore/cmdtree -run '^TestOnlyTheCommandAndTheKeeperNameThePolicyWrites$' -count=1 -v 2>&1 | grep -c '^--- PASS: '` prints 1.
3. `git diff --name-only $BASE..HEAD -- internal/clicore/cmdtree/sources_aireadable_test.go internal/keeper/opspolicy.go internal/keeper/opspolicy_ops.go internal/keeper/proto.go internal/keeper/auditlog.go` prints nothing (`$BASE` = the `Base: <sha>` line of this packet's first commit, SHARED-RULES R3).
4. `grep -c "time.NewTicker\|go func" internal/keeper/opspolicy_client.go` prints 0 (no timer, no goroutine).
5. `go vet ./internal/keeper` exits 0.
6. `git diff --name-only $BASE..HEAD | grep -vxF -e internal/keeper/opspolicy_client.go -e internal/keeper/opspolicy_client_test.go | wc -l` prints 0.

## Parity

- CLI: `unravis sources ai-readable list` is the existing twin of this read (it uses the same keeper operation).
- MCP: `no: the mark grants an AI access, so the AI it grants must not be able to set it.`
- Code mode: `no: the mark grants an AI access, so the AI it grants must not be able to set it.`
- Eval: items 1 and 2 (the keeper refuses a non-elevated mark and the guard shows no other file names the write operations).
