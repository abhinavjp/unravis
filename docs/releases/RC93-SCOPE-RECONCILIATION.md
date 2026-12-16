# rc.93 scope reconciliation (16 Dec 2026)

Why: the continuous scope check showed 87 items tagged rc.93 in `docs/BACKLOG.md` that were neither built nor moved. Done once, by script, under nachi's scheduling delegation of 15 Dec 2026 (`cmsg_0154i2a1DFEjyop1DCimMhQM1odxLWgC1WBjGmf9zjNvP1`, see SCHEDULING-AUTHORITY.md).

Rules (deterministic):
1. Stay in rc.93: every Must or owner ask (a blocker: only nachi moves it), every item already moved twice (a third move needs nachi), and the items being built this cycle.
2. Everything else moves to rc.94 onward in batches of 10, with a reason and the delegation id. Order: second deferrals first, then priority (Should, Could, Low), owner-thread items before others, then id.
3. Nothing is dropped. A moved item keeps its text and gains a Moved: entry.

## Stays in rc.93 (14)

| id | why it stays |
| --- | --- |
| BL-1163 | being built this cycle |
| BL-721 | already moved twice: a third move needs nachi |
| BL-1088 | already moved twice: a third move needs nachi |
| BL-1082 | Must or owner ask: a blocker, only nachi moves it |
| BL-1083 | Must or owner ask: a blocker, only nachi moves it |
| BL-1084 | already moved twice: a third move needs nachi |
| BL-1085 | already moved twice: a third move needs nachi |
| BL-1086 | already moved twice: a third move needs nachi |
| BL-1087 | already moved twice: a third move needs nachi |
| BL-1110 | Must or owner ask: a blocker, only nachi moves it |
| BL-AUD-005 | Must or owner ask: a blocker, only nachi moves it |
| BL-AUD-009 | Must or owner ask: a blocker, only nachi moves it |
| BL-AUD-074 | Must or owner ask: a blocker, only nachi moves it |
| BL-AUD-075 | Must or owner ask: a blocker, only nachi moves it |

## Moved to rc.100 (10)

| id | priority | earlier moves |
| --- | --- | --- |
| BL-AUD-029 | could | 0 |
| BL-AUD-030 | could | 0 |
| BL-AUD-031 | could | 0 |
| BL-AUD-032 | could | 0 |
| BL-AUD-033 | could | 0 |
| BL-AUD-034 | could | 0 |
| BL-AUD-035 | could | 0 |
| BL-AUD-043 | could | 0 |
| BL-AUD-059 | could | 0 |
| BL-AUD-060 | could | 0 |

## Moved to rc.101 (3)

| id | priority | earlier moves |
| --- | --- | --- |
| BL-AUD-064 | could | 0 |
| BL-AUD-065 | could | 0 |
| BL-1061 | could | 0 |

## Moved to rc.94 (10)

| id | priority | earlier moves |
| --- | --- | --- |
| BL-AUD-010 | should | 1 |
| BL-AUD-014 | should | 1 |
| BL-AUD-022 | should | 1 |
| BL-AUD-023 | should | 1 |
| BL-AUD-024 | should | 1 |
| BL-AUD-037 | should | 1 |
| BL-AUD-046 | should | 1 |
| BL-AUD-047 | should | 1 |
| BL-AUD-048 | should | 1 |
| BL-AUD-049 | should | 1 |

## Moved to rc.95 (10)

| id | priority | earlier moves |
| --- | --- | --- |
| BL-AUD-050 | should | 1 |
| BL-AUD-051 | should | 1 |
| BL-AUD-052 | should | 1 |
| BL-AUD-053 | should | 1 |
| BL-AUD-054 | should | 1 |
| BL-AUD-055 | should | 1 |
| BL-AUD-056 | should | 1 |
| BL-AUD-057 | should | 1 |
| BL-AUD-058 | should | 1 |
| BL-AUD-061 | should | 1 |

## Moved to rc.96 (10)

| id | priority | earlier moves |
| --- | --- | --- |
| BL-AUD-062 | should | 1 |
| BL-AUD-068 | should | 1 |
| BL-AUD-069 | should | 1 |
| BL-AUD-076 | should | 1 |
| BL-AUD-077 | should | 1 |
| BL-AUD-078 | should | 1 |
| BL-AUD-079 | should | 1 |
| BL-AUD-080 | should | 1 |
| BL-AUD-081 | should | 1 |
| BL-AUD-082 | should | 1 |

## Moved to rc.97 (10)

| id | priority | earlier moves |
| --- | --- | --- |
| BL-AUD-083 | should | 1 |
| BL-AUD-084 | should | 1 |
| BL-AUD-085 | should | 1 |
| BL-AUD-086 | should | 1 |
| BL-1052 | should | 1 |
| BL-1053 | should | 1 |
| BL-1054 | should | 1 |
| BL-1057 | should | 1 |
| BL-1058 | should | 1 |
| BL-1141 | medium | 1 |

## Moved to rc.98 (10)

| id | priority | earlier moves |
| --- | --- | --- |
| BL-1059 | should | 0 |
| BL-AUD-001 | could | 0 |
| BL-AUD-002 | could | 0 |
| BL-AUD-003 | could | 0 |
| BL-AUD-004 | could | 0 |
| BL-AUD-006 | could | 0 |
| BL-AUD-008 | could | 0 |
| BL-AUD-011 | could | 0 |
| BL-AUD-012 | could | 0 |
| BL-AUD-013 | could | 0 |

## Moved to rc.99 (10)

| id | priority | earlier moves |
| --- | --- | --- |
| BL-AUD-015 | could | 0 |
| BL-AUD-016 | could | 0 |
| BL-AUD-017 | could | 0 |
| BL-AUD-018 | could | 0 |
| BL-AUD-019 | could | 0 |
| BL-AUD-020 | could | 0 |
| BL-AUD-021 | could | 0 |
| BL-AUD-026 | could | 0 |
| BL-AUD-027 | could | 0 |
| BL-AUD-028 | could | 0 |
