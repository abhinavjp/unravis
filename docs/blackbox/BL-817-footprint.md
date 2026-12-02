# BL-817 footprint: socket counts per owning process

The `tcp` group now also records the 5 processes that own the most sockets, from the same
`GetTcpTable2` buffer it already reads for the state counts.

| Budget | Value | Enforced by |
| --- | --- | --- |
| New syscalls | 0 (same buffer, same size query, same byte ceiling) | `TestTCPOwnersOverCeilingReadsAndAllocatesNothing`, `TestTCPSnapshotCarriesOwners` |
| Data copied | owning pid (offset 20) and state (offset 0) per row; no address, port or name | `TestTCPOwnersCarryNoAddressOrName` |
| Size per sample | at most 5 entries; worst case (65536 rows, 5000 owners) adds 236 bytes of JSON, limit under 1 KB | `TestTCPOwnersWorstCaseJSONUnderOneKB` |
| Row work | capped by `maxTCPStateRows`; a table over the byte ceiling returns nothing new and allocates nothing | `TestTCPOwnersOverCeilingReadsAndAllocatesNothing` |
| Tier | optional (not core tier): the field sits on the existing `tcp` group, so it follows that group's cadence and own-load skipping; it adds no tier or switch of its own | n/a |

Measured over fakes (`go test -bench TCPOwners`, worst case 65536 rows, 5000 owners): about 0.75 ms
per sample and 556 KB of transient allocation (one map plus a slice of per-owner counters, freed
after the sample). A typical host with a few hundred sockets is a small fraction of that.

Notes:
- Windows reports sockets in TIME_WAIT with owning pid 0. Pid 0 is not a process, so those rows are skipped and never take a busiest-owner slot.
- The pid is recorded without a name: the recorder has no cheap pid-to-name lookup in this group,
  and none was added.
- Not measured live: CPU on a real host with a large table. No live run was made.
