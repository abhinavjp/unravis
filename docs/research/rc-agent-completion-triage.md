# RC Agent completion: triage of the gaps (8 Dec 2026)

Owner ask (2026-12-08 09:40 UTC): finish every gap, UI and backend, and make it all visible in the Blackbox charts. Aim: the next or next-to-next rc.
Status source: `RC-AGENT-STATUS-2026-12-08.md` (project files, `rc-agent/`). Develop and master were the same commit (c447b8d). Backlog: section "RC Agent completion" in `docs/BACKLOG.md`, BL-1001 to BL-1012.

## Triage

| Gap | Kind | Backlog | Size | Blocker |
|---|---|---|---|---|
| R1d IIS request log chart | UI only | BL-1002 | M | prototype approval; live IIS read |
| R1e IIS queue chart | UI only | BL-1003 | S | prototype approval; live counter read |
| R1b/R1c SQL deadlocks, plans, top statements | UI + live | BL-1004 | M | security review record; SQL on UK-01 |
| R7/R5 coverage screen | UI only | BL-1005 | M | prototype approval |
| R6 bulk add screen | UI only | BL-1006 | M | prototype approval |
| R4 AI-readable mark | UI only | BL-1007 | M | prototype approval |
| R1g service state | Backend + UI | BL-1008 | L | footprint budget; prototype approval |
| R9 fast paths | Backend + UI | BL-1009 | L | real timings from UK-01 |
| R3 central pull finish | Backend + UI | BL-1010 | L | `rcagent` ACL on UK-01 |
| R2 ranked answers | Backend | BL-1012 | S | check PDF wording |
| Prototype round | Process | BL-1011 | - | the owner |

Not in this list: R1f faulting module / exception code (owner kept IDs only, decision 7A), R1j, R1k, R11, R12 (dropped).

## Already built, only proof missing (existing items)

R1a, R1h, R1i, R1f (BL-804), R8 (BL-994), R4 ops reader (BL-990, BL-991), R2 and R7 on a server (BL-992). These need live checks, several need the owner's own message for a remote write.

## Honest note on the date

UI is prototype first. Nothing UI is built until the owner approves the prototypes, so the rc date depends on that approval. Backend-only work (BL-1008 recorder, BL-1009 roll-ups, BL-1012) and live proofs can run while the prototypes are waiting.
