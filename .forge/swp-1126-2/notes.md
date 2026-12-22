# swp-1126-2 notes (workstream 3, external-3)

## Found
- Most of the item was already on develop (commit 4036f90ca, "listener trust by accepted connection"): `bbredis.ConnTrusted`
  matched the server-end row of THIS connection in the IPv4 table (TCP_TABLE_OWNER_PID_ALL) and applied the SWP-1126-1 rule
  (`trustDecision`: service-account token or active Windows service PID). Gaps: IPv4 table only (IPv6 refused, a dual-stack
  server end in the IPv6 table was a false refusal); row parsing and matching were Windows-only (no Linux test of the
  foreign-row case); the PID was checked without pinning the process (stale or reused PID).
- The paths in the backlog line moved: the check lives in internal/bbredis (listener*.go), called from
  internal/blackbox/redis.go (connect) and cmd/unravis-blackbox/redispassword.go (redisCheckTLS).

## Did
- internal/bbredis/serverend.go (new, all OS): table parsers for MIB_TCPTABLE_OWNER_PID and MIB_TCP6TABLE_OWNER_PID
  (fail closed on short buffers), `serverEndPIDs`, `connTrustedBy` (seams: rows, trusted), `redisConnTrustedBy`
  (loopback only, bounded by the dial time), `ownerDecision` (running, started before the dial, then trustDecision).
- listener_windows.go: reads both tables (ERROR_NOT_SUPPORTED on IPv6 = no IPv6 sockets), `pidTrustedBefore` holds the
  process handle open over the decision; listenerTrusted and ConnTrusted use the shared decision.
- resp.go: Client.dialed set by Dial and DialTLS.
- Words: redis-not-trusted sentence (CLI and route copy) no longer says "installed program" (SWP-1126-1 dropped that rule).
- docs/user/blackbox.md: SQL paragraph says ::1 is now checked by the same rule, not refused.
- Tests: internal/bbredis/serverend_swp11262_test.go (Linux), listener_windows_test.go (real tables, Windows only).
