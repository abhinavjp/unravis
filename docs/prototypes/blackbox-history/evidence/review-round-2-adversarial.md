Reviewer: adversarial (fresh claude-sonnet-5-6)
Date: 2026-12-22
Findings: 10
Status: open items
html-sha256: 9f7eecaf1f9bcd85c3fbb96805377a8eff41c0f0f81090e34c7aa8a401c7efa5

The reviewer saw an earlier HTML version (sha 2211da58...). Fixes were checked by script, not by the reviewer again.

- [x] Hours with no sample read as "Not on this server" and "Complete". Fixed.
- [x] Range after the data end crashed. Fixed.
- [x] Empty date crashed. Fixed.
- [x] Ranges silently stopped at 31 days. Fixed.
- [x] Only 9 SQL record kinds shown and counted. Fixed.
- [x] Typed values lost on zone change and servers menu. Fixed.
- [ ] A time that happens twice can move by an hour after a zone switch. Accepted residual: prototype-only defect; the real screen must keep the instant.
- [ ] Made-up readings cover only the first minutes of each hour. Accepted residual: considered, a sample, stated in SPEC.
- [ ] "Start where recording began" is not offered when deleted hours rank first. Accepted residual: considered, "Start from kept hours" covers that range.
- [x] "The other server is shown" with nothing shown. Fixed.
