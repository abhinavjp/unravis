# Plan review summary (factory-complete), 8 Dec 2026

Plan: `.forge/factory-complete/` (19 phases, 82 tasks, 19 waves). Two review rounds, as capped.

## Round 1 (first draft: 18 phases, 71 tasks)
Reviewers: fresh Sonnet (plan-r1.md), Gemini goldfish (hub), Kimi adversarial (hub), GPT clumsy-user (hub), Codex gpt-6.2-sol executability. Claims of "missing file" that came from the review bundle (MODEL-EFFORT-POLICY.md, impact.mjs, evidence.mjs, prototype src, BACKLOG.md) were checked against the real repo and rejected.
Main fixes: eval runner hardened (SKIP/TODO, untracked files, shared-file rules, structured checks, no recursion); lib/control.mjs (PAUSE and level in one place); gate-result contract (path, history, na vs skipped, running marker, dirty, required steps); statuses carry-forward recomputed from the diff; board write API (TSK-07.8); transport B (TSK-10.6); phase 18 wiring; touch baseline and census tasks; daily summary and escalation actions; exactly-once dispatch design (client reference, atomic claim); evidence bound to code tree hashes.

## Round 2 (82 tasks)
Reviewers: Codex on the real repo (plan-r2-executability-codex.md), fresh Sonnet goldfish, fresh Sonnet adversarial/clumsy.
Main fixes: fidelity proofs use the real verify-hash and attester field names; scheduler runs `conduct --scheduled` whose mode follows the autonomy level (no reinstall at L1); merge guard wiring (TSK-18.5); store before attest (key, consume, signing contract); prepush finalization order and `testedHead`; per-task pull requests (no phase-landing deadlock); effective level validated against evidence for mandatory paths; evidence recomputed from a committed shadow log and decision-round answers; new node:test files instead of rewriting plain-assert tests; clean-tree and test-registration checks in eval; glossary, calendar and external-PR impact in plan.md; contradictions removed (cache key, timeouts, batch keys).

## Residual risks (accepted, to review with nachi)
- A hostile process running as the same Windows user could read the HMAC key or the local board token. Mitigations: file ACL, no key path in job environments, interactive owner confirmation, hash typed back. Written up in docs/factory/vision/RESIDUAL-RISKS.md by TSK-09.1.
- Builder-written tests can still be weak. Mitigations: the verifier re-runs evals, reads the diff, and a mutation probe (break the main function, the eval must fail) is part of review.
- The windowless-launcher PR (branch claude/hidden-consoles) transitively gates the scheduled conductor, the shadow week, level 1 and the final proof (plan.md section 3).
- The hub paging contract and the hub's prompt-prefix listing are verified on first use (tasks 02.4, 10.4); if absent the transport fails closed or reports truncation.
- Rehearsal of the implement and check actors needs level 2, which only nachi switches on.
