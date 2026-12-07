---
id: D-2026-12-06-1
date: 2026-12-06
screen: blackbox-status
cause: plain-helpers-not-hub
status: closed
check-added: tools/prototypes/attest.mjs
---

# Implementation done by plain in-session helpers instead of the delegate / hub-delegate skills

Owner rule (nachi, repeated 6 Dec 2026 08:51 UTC, cmsg_0154i2a1DFEjyop1DCimMhQMJUaTNyzqN93gJ6umcc21Yo): "use delegate and hub-delegate skill to implement always". This is the second time the rule was missed (first: 27 Nov, `implement-on-pc-via-delegate`).

## What happened
Five work packets of the DEV-12 and multi-drive Disk space build were done by plain Sonnet subagents of the factory session (Agent tool) instead of hub jobs:
- sqlCode / sqlFailedAt pass-through (commit f8be68bf)
- prototype merge of the DEV-12 and drives copies (commit 40e91bd0)
- DEV-12 web build (commit cde4dcb6)
- drives recorder side, FID-22 (commit 70658518)
- drives routes + CLI + MCP + Code Mode (stopped part-way, partial work saved outside the repo and not used, rerun as hub job 104765)

## Ruling (coordinator, relaying nachi's rule)
The routes packet is rerun as a hub job. The four finished packets are not rewritten; each gets an independent hub review job against its committed diff, fixes also go through hub jobs, and each is recorded in `docs/prototypes/fidelity/blackbox-status.packets.json` with its lapse marker.

## Mechanical fix (cause: nothing forced a record of how a packet was built)
- Every work packet is a row in `blackbox-status.packets.json`: `id`, `what`, `hubJob` (the hub job that implemented it), or, for a packet built outside the hub, `lapse` (a drift strike id) plus `hubReviewJob`.
- `tools/prototypes/attest.mjs` refuses to write the attestation when a packet row has neither a `hubJob` nor a `lapse` + `hubReviewJob`, when the lapse strike does not exist in this folder, or when the file is missing.
- `docs/prototypes/fidelity/PACKET-TEMPLATE.md` is the brief header every packet starts from and asks for the hub job id up front.

Close this strike when the check is merged and referenced in `check-added`.

## Closed (7 Dec 2026)
The packets check (checkPackets in tools/prototypes/attest.mjs) and docs/prototypes/fidelity/PACKET-TEMPLATE.md are in this branch (hub job 104771). The attestation was written with every packet row passing that check (a hub job, or a lapse plus a hub review job).
