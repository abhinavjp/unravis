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

## Review round (security review findings)
- Stale owner PID: the tables are now read with TCP_TABLE_OWNER_MODULE_ALL (MIB_TCPROW_OWNER_MODULE 160 bytes,
  MIB_TCP6ROW_OWNER_MODULE 192 bytes, rows 8-byte aligned so they start at offset 8). The owner must be created no
  later than the row's liCreateTimestamp and before the dial; a zero timestamp, a process that cannot be opened (no more
  service-list-only fallback) or an IPv4 ERROR_NOT_SUPPORTED refuses. Decision behind the ownerProcess seam (ownerTrusted).
- ConnTrusted replaced by ConnTrustedSince(conn, port, dialStart); every caller (DialTLS, Mongo dialer, SQL dialer,
  sql-fetch-cert) passes its own dial start; the Redis door passes Client.dialed and no longer falls back to now.
- ::1: a typed ::1 stays refused (errIPv6ThisPC unchanged); docs and comments corrected.
- Refusal sentences (Redis CLI/app copy, Redis and Mongo status, SQL listener-not-trusted, fetch-not-trusted) now say
  the program could not be confirmed as a Windows service or a service-account program, true for every cause.
