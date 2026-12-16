# SWP-1129-3: prove who listens on the local SQL port before anything is sent

## Goal
The Blackbox SQL service and `unravis-blackbox sql-fetch-cert` connect to the SQL Server on this PC (127.0.0.1 / ::1 / this PC's own
address, `probe.port` or 1433, or a named instance's port from SQL Browser). Before this change they trusted whatever accepted the TCP
connection. Any local user can bind a port above 1023 while SQL Server is stopped or restarting, so:
- A: with a stored SQL login and `TrustServerCertificate` on, the impostor completes TLS and receives the SQL password in LOGIN7.
  (With integrated auth it receives the service account's Windows authentication exchange.)
- B: `sql-fetch-cert` (run elevated) saves the impostor's certificate as `server.der`; after `config set probe.serverCertificate fetched`
  the service pins the impostor for good.
- C: an impostor that answers PRELOGIN and then sends nothing holds the elevated `sql-fetch-cert` until it is killed (no read deadline).

## Current behaviour (read in the code)
- `internal/bbsql/conn.go` `loopbackDialer.DialContext`: asserts the resolved address is loopback or this PC, dials, returns the conn to
  go-mssqldb, which then writes PRELOGIN. No owner check.
- `cmd/unravis-blackbox/sqlfetchcert.go` `fetchServerCert`: `net.Dialer.DialContext`, writes PRELOGIN at once, TLS with
  `InsecureSkipVerify`, no read deadline (owner rule "limit load, not duration").
- Redis already does the right thing: `bbredis.ConnTrusted(conn, port)` reads the TCP table row of THIS connection
  (GetExtendedTcpTable, owner PID of the server end) and trusts only a service-account token or the PID of an active Windows service.

## Acceptance
1. For every LOCAL SQL dial of the service (any auth mode), the owner of the server end of that very TCP connection is checked before
   the driver writes a byte. Refused: the connection is closed, nothing was written, the connect fails with a new fixed code
   `listener-not-trusted` (reason word `connect`, so the card says "could not reach SQL Server, will retry"; no new reason word, no screen
   change). A remote target (stored login for another machine) is not checked (the table only knows this PC's sockets).
2. `sql-fetch-cert` runs the same check after the dial and before PRELOGIN. Refused: fixed reason `fetch-not-trusted`, nothing read,
   nothing saved, and the next address is not tried (an impostor answered).
3. `sql-fetch-cert` keeps "no overall timeout, a slow server is waited for", but a peer that sends nothing at all for
   `sqlFetchIdleGap` (60 s) between bytes ends the command with `fetch-timeout`. Every byte received restarts the gap: it is an idle-gap
   limit, not a duration limit.
4. Windows code stays in the existing build-tagged files; off Windows the check passes (developer machines), as for Redis.

## Failure states
- Check cannot read the TCP table / service list: fail closed (bbredis rule), same `listener-not-trusted`.
- IPv6 connection (::1): ConnTrusted cannot match an IPv6 row, so it refuses. The driver tries the next resolved address (127.0.0.1), and
  `sql-fetch-cert` tries 127.0.0.1 first. A SQL Server that listens ONLY on ::1 is refused: fail closed, named in the report.
- SQL Server in a container, or run by hand as a console program (not a service): refused (same as Redis). Named in the report.
- Remote target: no check (by design, unchanged).

## What an attacker would try (for the security review)
- Bind 1433 / probe.port while SQL Server restarts; answer PRELOGIN + TLS with a self-signed cert -> refused before any byte (test).
- Race: be the listener at dial time, hand over later -> the check is on the server end of this very connection (row matched by both
  ends), not "who listens on the port now".
- Run the impostor under a session-0 or scheduled-task logon, or from Program Files -> no image path or session counts; only a service
  account token or an active service PID (bbredis.trustDecision, unchanged).
- Install a per-user service instance -> excluded (serviceUserBits, unchanged).
- Use ::1 instead of 127.0.0.1 -> IPv6 never trusted.
- Answer SQL Browser (UDP 1434) with another port -> the TCP connection to that port is checked like any other.
- Stall `sql-fetch-cert` after PRELOGIN -> refused earlier now; a real but hung server ends after the idle gap.
- Make the check error (exhaust the table call) -> fail closed.

## Reuse map
- `internal/bbredis/listener*.go` `ConnTrusted(net.Conn, port)`: reused as is for SQL (second real user); no copy, no new package.
  `internal/bbsql` already imports a sibling for the shared "this PC" rule (`bbmongo.ThisMachineHost`), same pattern.
- `internal/bbsql/conn.go` `loopbackDialer.DialContext`: the one local dial seam of the service; the check goes there, before clamping.
- `internal/bbsql/errors.go` `reasonByCode`: new code mapped to the existing reason word `connect` (no new word, no UI change).
- `cmd/unravis-blackbox/sqlfetchcert.go` `fetchServerCert` / `sqlReasonSentences`: one new fixed reason, one idle-gap conn wrapper.
- Not touched: `internal/blackbox/{sqlservice_windows,service_update,logs,catalogue,sqlchecks,sqllogin_file}.go`.

## Not done here (reported)
- Wizard sentence "TrustServerCertificate sends the password to whatever is listening": a visible copy change needs a prototype; and with
  this check the sentence is no longer true for this PC (a remote target cannot use TrustServerCertificate at all: CodeTrustNotThisPC).
- IPv6 table lookup (MIB_TCP6ROW_OWNER_PID): would let a ::1-only SQL Server pass; untestable here, fail-closed meanwhile. This
  also refuses a stored target name that resolves to one of this PC's own IPv6 addresses (thisPCAddress counts it as this PC,
  so the check runs and cannot prove the owner).
- PID reuse: the owner PID is read from the TCP table and then opened; a process that exits in between can be replaced by an
  unrelated one with the same PID. Follow-up design: read TCP_TABLE_OWNER_MODULE_ALL's liCreateTimestamp and refuse when
  GetProcessTimes says the process started after the connection was created. Not built here (Windows only, untestable here).

## Review fixes (2026-12-16)
- MUST 1: the check refused the driver's UDP SQL Browser query, so every named instance failed. Now only TCP dials are checked;
  the dial to the port the browser names is checked like any other. Test: TestNamedInstanceBrowserQueryIsNotRefusedAndItsTCPDialIsChecked
  (red without the isTCP guard: "SQL Browser was never asked (checks [udp:1434] ...)").
- MUST 2: go-mssqldb returns a typed-nil *mssql.Conn with an error; the orphan closer called Close on it and the nil dereference
  killed the process. The connect goroutine now normalises: on error, close a real conn and pass nil; a nil conn without error
  becomes an error. Tests: TestStalledConnectPastItsBudgetDoesNotCrashTheRecorder (real driver, a listener that never answers),
  TestAbandonedConnectAnsweringWithTheDriversTypedNilIsNotClosed (deterministic); both panic in connectGuarded.func2 without the fix.
- MUST 3: wording now says "a Windows service or a program running under a service account" (service error text, sql-fetch-cert
  reason and help, What's New fragment).
- SHOULD 5: thisPCAddress stays separate from thisMachineHost on purpose (opposite safe side); comment says why.
- SHOULD 7: sql-fetch-cert header says a forged browser answer only steers a TCP dial that is then checked.

## Gate (prepush)
- Run 1 (branch as it was): step 9 three wall-clock failures (below), step 11 lint QF1008 x2 in sqlfetchcert.go (mine) -> fixed
  in 609997ef.
- Run 2: step 1 failed: the branch (and external2/integration itself, without this change) is 36 commits behind origin/develop.
- Run 3, in a throwaway detached copy of 609997ef merged with origin/develop (clean merge; the branch itself is unchanged):
  steps 1-8 and 10-14 ok, step 9 FAILED, verdict `prepush: NOT ready to push (1 problem(s)).`
  The step 9 failures are `internal/importer/schedule.TestSecondCronRowsHitWorkBudget` (took 48 s, limit 20 s) and
  `internal/secretscrub.TestMaskHostileInputIsFast` (per-MB time budget). Neither package is touched or imported by this
  change. Alone they pass twice on this branch (18.8 s, 16.7 s; 8.3 s, 7.8 s) and twice on a clean origin/develop f870063c
  (13.1 s, 13.6 s; 7.0 s, 6.8 s). On the same clean develop, run together with other packages
  (`go test ./internal/importer/... ./internal/secretscrub/... ./internal/evidence/... ./internal/casestore/... ./internal/blackbox/...`)
  both fail the same way (52.97 s; 2.07 s for 1.5 MB): wall-clock budgets that fail under load (other builders run on this
  machine), not this change. Not baselined.
