# BL-1189: end-to-end import tests wait for a slow job instead of failing at 10 s

Found on the owner's PC (17 Dec): `TestE2E_WizardScanCreateTagImport` and `TestE2E_UnreadableFindingIsNeverImportable` failed once with
"job did not finish" during prepush beside a running CI agent, and passed alone. Both wait for background scans and import jobs through
`discFix.waitScan`, `discFix.settle` and `caseEnv.settle`, which gave up after a fixed 10 s of wall clock.

Change: those three waits use `jobWaitDeadline(t)`: up to a minute (a fresh review found 2 minutes could use up a CI shard if every job hung), always one look, and at the latest 5 s before the test binary's own deadline, so a
stuck job still fails with its own message. No product code changes; no check is weakened (the tests assert the same results).

Test: `TestBL1189JobWaitsAllowASlowPCButEndBeforeTheTestDeadline`. Not reproduced here: the owner PC's load; the 10 s overrun was
reported, not measured.
