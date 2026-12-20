# Who may schedule what between releases

Owner delegation, 15 Dec 2026, nachi's message `cmsg_0154i2a1DFEjyop1DCimMhQM1odxLWgC1WBjGmf9zjNvP1`
("You have my authorization to independently schedule and reschedule non-critical, independent functionality
between RCs, with proper justification and traceability. Do not silently abandon requirements, defer explicitly
designated release blockers or bypass mandatory safety approvals.").

Reaffirmed by Abhinav, 16 Dec 2026 17:28 UTC (`cmsg_01VVUHoHEyyvssnDwyqE3iAc7c5SEanNmidTjTq2vjSyS4`): release scheduling within the approved scope belongs to the release owner and is not asked again. Cancelling a requirement, a security exception or a quality-gate waiver stays with the owner.

Standing policy, 20 Dec 2026, owner answer `cmsg_01VVUHoHEyyvssnDwyqE3iAcXGq5JjWTvBHaZh9UN3JqNT` (round `2026-12-20-rolling-rc-scope`): at each rc
freeze, unfinished non-blocking items are carried forward automatically, keeping their priority, history and requirements; repeated
deferrals are tracked and prioritised; no recurring scope approvals. `tools/release/rc-roll.mjs` writes those moves (docs/ci/RC-CADENCE.md
"Rolling scope") with `Owner-Delegation: cmsg_01VVUHoHEyyvssnDwyqE3iAcXGq5JjWTvBHaZh9UN3JqNT`; the gates accept either id, with the same limits below.

The rule is implemented once, in `tools/release/check-release-scope.mjs`. No other script re-checks who may move an item.

## What the release owner (Claude) may do on its own

Move a **non-critical, independent** backlog item from one rc to a later rc, when all of this holds:

- the item is not an explicitly designated release blocker (see below). A Must or an owner-ask item is a priority class, not a blocker, and may be moved with a reason;
- nothing that ships in the earlier rc depends on it, and it belongs to no feature group that would then be only partly merged (`tools/release/check-feature-groups.mjs`);
- the move is recorded in `docs/BACKLOG.md` as `Moved: rc.M -> rc.K; <reason>` and in `docs/requirements/rc-scope.json`;
- the item names the delegation: `Owner-Delegation: cmsg_0154i2a1DFEjyop1DCimMhQM1odxLWgC1WBjGmf9zjNvP1`.

## What is NOT covered (still needs nachi's own words, as before)

- An item marked `blocker: true` in the release manifest. Only nachi sets that field.
- A mandatory safety approval (security, credentials, rights, file deletion).
- Dropping or abandoning a requirement. A move is never a drop: the item stays visible with its new rc.
- Editing an approved prototype or its contract (needs `Owner-Cite`).

## Anti-repeat-deferral

A repeat deferral is a flag, never an approval gate (nachi 15 Dec 2026, cmsg_0154i2a1DFEjyop1DCimMhQM1odxLWgC1WBjGmf9zjNvP1, relayed 16 Dec 04:18 UTC by the coordinator): an item moved twice or more is flagged by `tools/release/scope-status.mjs` and `check-release-scope.mjs` as REPEAT-DEFER, goes first in the next cycle and is listed in the morning report. Every move still needs its reason and the delegation id, so nothing is abandoned silently.

## Gate status

`check-release-scope` and `scope-status` accept `Owner-Delegation:` for every item that is not an explicitly designated blocker, whatever the number of earlier moves. A blocker (`Blocker: true`) still needs `Owner-ack:` with nachi's message id.

## Moved again (repeat deferrals, for the morning report)

Each line is a flag, not an approval gate. Under nachi's 15 Dec 2026 delegation (cmsg_0154i2a1DFEjyop1DCimMhQM1odxLWgC1WBjGmf9zjNvP1) these go first in the next cycle. "Times" counts every Moved: entry on the item.

| Item | Move | Times | Reason |
|---|---|---|---|
| BL-1082 | rc.94 -> rc.95 (16 Dec) | 4 | the recorder-stopped status words wait for the status-words prototype round (the wizard answer is open); rc... |
| BL-1083 | rc.94 -> rc.95 (16 Dec) | 4 | the Low and Could-not-read disk-space words wait for the same status-words prototype round and need the rec... |
| BL-1174 | rc.94 -> rc.95 (16 Dec) | 1 | no recovery stage is built yet (no commit names it); it follows the doctor work of PR 1136 and is not part ... |
| BL-1005 | rc.94 -> rc.95 (16 Dec) | 3 | the coverage screen needs its approved prototype and a gate run first and none is started; kept first in th... |
| BL-1110 | rc.94 -> rc.95 (16 Dec) | 4 | the re-baseline of the status prototype follows the status-words round; not part of the rc.94 content; kept... |
| BL-1084 | rc.94 -> rc.95 (16 Dec) | 4 | part of the status-words round that follows rc.94; kept first in the next cycle |
| BL-1085 | rc.94 -> rc.95 (16 Dec) | 4 | part of the status-words round that follows rc.94; kept first in the next cycle |
| BL-1086 | rc.94 -> rc.95 (16 Dec) | 4 | part of the status-words round that follows rc.94; kept first in the next cycle |
| BL-1087 | rc.94 -> rc.95 (16 Dec) | 4 | part of the status-words round that follows rc.94; kept first in the next cycle |
| BL-1175 | rc.94 -> rc.95 (16 Dec) | 1 | no commit names it yet; it is not part of the rc.94 content (the rc.94 slice is the gated Blackbox picker, ... |
| BL-AUD-005 | rc.94 -> rc.95 (16 Dec) | 3 | still no ready build: it needs a prototype round first; kept first in the next cycle |
| BL-AUD-009 | rc.94 -> rc.95 (16 Dec) | 4 | still no ready build: connection strings at install need a design round first; kept first in the next cycle |
| BL-AUD-010 | rc.94 -> rc.95 (16 Dec) | 3 | it is not part of the rc.94 content (the rc.94 slice is the gated Blackbox picker, fold and plan-cache name... |
| BL-AUD-014 | rc.94 -> rc.95 (16 Dec) | 3 | it is not part of the rc.94 content (the rc.94 slice is the gated Blackbox picker, fold and plan-cache name... |
| BL-AUD-022 | rc.94 -> rc.95 (16 Dec) | 3 | it is not part of the rc.94 content (the rc.94 slice is the gated Blackbox picker, fold and plan-cache name... |
| BL-AUD-023 | rc.94 -> rc.95 (16 Dec) | 3 | it is not part of the rc.94 content (the rc.94 slice is the gated Blackbox picker, fold and plan-cache name... |
| BL-AUD-024 | rc.94 -> rc.95 (16 Dec) | 3 | it is not part of the rc.94 content (the rc.94 slice is the gated Blackbox picker, fold and plan-cache name... |
| BL-AUD-037 | rc.94 -> rc.95 (16 Dec) | 3 | it is not part of the rc.94 content (the rc.94 slice is the gated Blackbox picker, fold and plan-cache name... |
| BL-AUD-046 | rc.94 -> rc.95 (16 Dec) | 3 | it is not part of the rc.94 content (the rc.94 slice is the gated Blackbox picker, fold and plan-cache name... |
| BL-AUD-047 | rc.94 -> rc.95 (16 Dec) | 3 | it is not part of the rc.94 content (the rc.94 slice is the gated Blackbox picker, fold and plan-cache name... |
| BL-AUD-048 | rc.94 -> rc.95 (16 Dec) | 3 | it is not part of the rc.94 content (the rc.94 slice is the gated Blackbox picker, fold and plan-cache name... |
| BL-AUD-049 | rc.94 -> rc.95 (16 Dec) | 3 | it is not part of the rc.94 content (the rc.94 slice is the gated Blackbox picker, fold and plan-cache name... |
| BL-AUD-074 | rc.94 -> rc.95 (16 Dec) | 4 | the CI improvement work continues in the factory thread and is not part of the rc.94 content; kept first in... |
| BL-AUD-075 | rc.94 -> rc.95 (16 Dec) | 3 | the CPU and memory spike work continues in the factory thread and is not part of the rc.94 content; kept fi... |
| BL-1173 | split | 0 | the built part merged in PR 1136; the open rest is BL-1177 in rc.95 |
| BL-1176 | rc.94 -> rc.95 (16 Dec) | 1 | design, reviews and proofs done; the module code is its own PR and is not built |
| BL-1172 | split | 0 | the built parts merged in PRs 1124 and 1133; the open rest is BL-1178 in rc.95 |
