# Post-merge failure audit

| | count |
|---|---|
| runs | 200 |
| success | 167 |
| failure | 16 |
| cancelled (superseded) | 17 |

Failure rate: 8.7% (failure / (success + failure))

CI time spent in failing runs: 189.8 minutes

## Failures by class

| class | runs |
|---|---|
| network | 1 |
| quarantined | 1 |
| escape-suspect | 6 |
| flake-suspect | 8 |

## Top failing tests

| test | failing runs | classes |
|---|---|---|
| TestDiskBudgetPollBetweenReadsAllocatesNothing | 7 | escape-suspect, flake-suspect |
| TestAppStartStartsAndWaitsForHello | 1 | quarantined |
| TestGrantToolListLimitsTheRun | 1 | flake-suspect |
| TestOpsBlackboxNoRecordingIsNotFoundWithFixedWordsAndNoPath | 1 | flake-suspect |
| TestOpsBlackboxNoRecordingIsNotFoundWithFixedWordsAndNoPath/folder_with_no_manifest | 1 | flake-suspect |
| TestRedisRefusedPasswordIsNotRetriedUntilTheFileChanges | 1 | flake-suspect |
| TestRemoveOwnPlaceholderLeavesOtherFilesAlone | 1 | flake-suspect |
| TestShareReadOncePerMinute | 1 | flake-suspect |
| TestSlowButSteadyDownloadFinishes | 1 | flake-suspect |

## Failing runs

| run | sha | created | class | failed jobs | tests |
|---|---|---|---|---|---|
| 48911750875 | 6a0af06 | 2026-12-12T01:17:03Z | escape-suspect | go-race (4/4), build | TestDiskBudgetPollBetweenReadsAllocatesNothing |
| 48906216679 | 39c471a | 2026-12-12T00:30:14Z | escape-suspect | go-race (4/4), build | TestDiskBudgetPollBetweenReadsAllocatesNothing |
| 48905070754 | 9d2138c | 2026-12-12T00:21:00Z | escape-suspect | go-race (4/4), build | TestDiskBudgetPollBetweenReadsAllocatesNothing |
| 48903388761 | 7657e80 | 2026-12-12T00:07:43Z | escape-suspect | go-race (4/4), build | TestDiskBudgetPollBetweenReadsAllocatesNothing |
| 48899656257 | 0a82328 | 2026-12-11T23:39:24Z | flake-suspect | linux-tests (4/4), linux-gates | TestRemoveOwnPlaceholderLeavesOtherFilesAlone |
| 48880079335 | 35a03a9 | 2026-12-11T21:31:36Z | flake-suspect | go-race (4/4), build | TestDiskBudgetPollBetweenReadsAllocatesNothing |
| 48879641321 | bc8dccf | 2026-12-11T21:29:05Z | flake-suspect | go-tests (1/4), build | TestSlowButSteadyDownloadFinishes |
| 48874624750 | 179232d | 2026-12-11T21:00:08Z | escape-suspect | go-race (4/4), build | TestDiskBudgetPollBetweenReadsAllocatesNothing |
| 48858541808 | 98ca6ba | 2026-12-11T19:28:26Z | escape-suspect | go-race (4/4), build | TestDiskBudgetPollBetweenReadsAllocatesNothing |
| 48793463401 | 2e64afd | 2026-12-11T13:35:06Z | network | package, build |  |
| 48480115207 | ef74e04 | 2026-12-10T05:30:52Z | quarantined | go-tests (2/4), build | TestAppStartStartsAndWaitsForHello |
| 48410995383 | f5b5035 | 2026-12-09T21:36:14Z | flake-suspect | go-tests (1/4), build | TestRedisRefusedPasswordIsNotRetriedUntilTheFileChanges |
| 47878360849 | 084bab0 | 2026-12-07T17:24:27Z | flake-suspect | go-race (4/4), build | TestOpsBlackboxNoRecordingIsNotFoundWithFixedWordsAndNoPath, TestOpsBlackboxNoRecordingIsNotFoundWithFixedWordsAndNoPath/folder_with_no_manifest |
| 47877149666 | e91af42 | 2026-12-07T17:18:31Z | flake-suspect | linux-tests (1/4), linux-gates | TestShareReadOncePerMinute |
| 47850856683 | 7e3e540 | 2026-12-07T15:10:53Z | flake-suspect | go-race (1/4), build | TestGrantToolListLimitsTheRun |
| 47846151640 | 53af1ac | 2026-12-07T14:47:46Z | flake-suspect | go-tests (2/4), build |  |
