# Blackbox Open status: owner decisions on the gate report

Source: nachi, 5 Dec 2026 22:00 UTC, message `cmsg_0154i2a1DFEjyop1DCimMhQM8FzYR3D5dqB7ZuoSQxZmw2`, answering the wizard for build 0.1.0-rc.79+dev.ba8dba0c, gate run 29.
His closing line: "This build stays blocked until every line above is an APPROVE." The attestation is not committed and PR 693 is not merged until every line below is approved or fixed.

| Id | His answer | What happens | State |
|---|---|---|---|
| SCOPE | APPROVE: 7,025 states compared structurally only | `reviewScopeApproved = true` | approved |
| DEV-1 | APPROVE: keep the fold, update the prototype | `approved: true`; the prototype gets the fold (FID-8) | approved, prototype update open |
| DEV-7 | APPROVE | `approved: true` | approved |
| LIM-3 | APPROVE and add a backlog item: access-denied hint on the start step | `approved: true`; FID-6 | approved, FID-6 open |
| DEV-2 | REJECT: change the app to match the prototype | FID-9 | open |
| DEV-5 | REJECT: change the app | FID-9 | open |
| DEV-6 | REJECT: change the app | FID-9 | open |
| DEV-8 | REJECT: change the app | FID-10 (needs the query-text security review first) | open |
| DEV-12 | CUSTOM: OFF (not selected) must look different from not recording because of a problem; see how other cards do it | FID-11, prototype first | open |
| DEV-3, 4, 9, 10, 11, 13, 14, 15, 16, 17 | CUSTOM: research which side is right, Opus decides and judges | FID-12: decision memo, then fix | open |
| LIM-1 | REJECT: build it before release | FID-13 | open |
| LIM-4 | REJECT: add test support first | FID-14 | open |
| LIM-2, 5, 6, 7 | CUSTOM: Opus designs a deterministic plus AI way that is fast, accurate, cheap, no rework | FID-15 | open |

Order of work: rejected items and DEV-12 first, then the Opus judgments, then the LIM work.
