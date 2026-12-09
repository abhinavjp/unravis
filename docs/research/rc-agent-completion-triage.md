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

## Parity today (CLI, MCP, Code mode) per requirement, 8 Dec 2026

Read from `docs/llms.txt` (33 MCP tools, 53 CLI commands, 33 Code mode functions; Code mode mirrors the MCP tools) and the series group lists in `internal/mcp/blackbox.go`.

| Req | CLI | MCP | Code mode | Gap |
|---|---|---|---|---|
| R1a, R1b, R1c, R1d, R1e, R1f, R1h, R1i | Yes (`blackbox series --group ...`, `blackbox events`) | Yes (`blackbox_get_series`, `blackbox_get_events`) | Yes (same tools) | none |
| R1g | No | No | No | not built (BL-1008) |
| R2, R4, R5, R7, R10 | Yes | Yes | Yes | none (the R4 mark is CLI-only by design) |
| R3 | Partly (list, browse, plan) | Partly | Partly | no pull, export, scrub (BL-955, BL-1010) |
| R6 | Yes (`sources import-list`) | No, by design | No, by design | owner operation (BL-962) |
| R8 | Partly (read via coverage; set only with `unravis-blackbox config set` on the host) | Partly (read only) | Partly (read only) | no set from `unravis`, MCP, Code mode |
| R9 | Partly (`ops blackbox --summary`) | Partly | Partly | roll-ups, "still running" (BL-1009) |
| R13 | n/a | n/a | n/a | a gate |

Totals of the 19 active: all three doors 13, n/a 1 (R13), partial 3 (R3, R8, R9), CLI only by design 1 (R6), none 1 (R1g).
