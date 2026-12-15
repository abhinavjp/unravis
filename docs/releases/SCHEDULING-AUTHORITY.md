# Who may schedule what between releases

Owner delegation, 15 Dec 2026, nachi's message `cmsg_0154i2a1DFEjyop1DCimMhQM1odxLWgC1WBjGmf9zjNvP1`
("You have my authorization to independently schedule and reschedule non-critical, independent functionality
between RCs, with proper justification and traceability. Do not silently abandon requirements, defer explicitly
designated release blockers or bypass mandatory safety approvals.").

## What the release owner (Claude) may do on its own

Move a **non-critical, independent** backlog item from one rc to a later rc, when all of this holds:

- the item is not a release blocker (see below);
- nothing that ships in the earlier rc depends on it, and it belongs to no feature group that would then be only partly merged (`tools/release/check-feature-groups.mjs`);
- the move is recorded in `docs/BACKLOG.md` as `Moved: rc.M -> rc.K; <reason>` and in `docs/requirements/rc-scope.json`;
- the item names the delegation: `Owner-Delegation: cmsg_0154i2a1DFEjyop1DCimMhQM1odxLWgC1WBjGmf9zjNvP1`.

## What is NOT covered (still needs nachi's own words, as before)

- An item marked `blocker: true` in the release manifest. Only nachi sets that field.
- A mandatory safety approval (security, credentials, rights, file deletion).
- Dropping or abandoning a requirement. A move is never a drop: the item stays visible with its new rc.
- Editing an approved prototype or its contract (needs `Owner-Cite`).

## Anti-repeat-deferral

An item moved twice is flagged by `tools/release/scope-status.mjs` as REPEAT-DEFER and goes first in the next cycle.
A third move is not covered by this delegation.

## Gate status

`check-release-scope` accepts `Owner-Delegation:` for non-blocker items once the gate change lands (tracked as BL-none, release tooling). Until then `Owner-ack:` with nachi's message id is still required.
