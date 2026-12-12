# Self-test for pure helpers in Lib.ps1.
# Runs anywhere with pwsh; requires no admin rights and touches no Windows services.

$ErrorActionPreference = 'Stop'
. (Join-Path $PSScriptRoot 'Lib.ps1')

$script:Failures = 0

function Assert-Equal {
    param($Actual, $Expected, [string]$Message)
    if ($Actual -ne $Expected) {
        Write-Host "FAIL: $Message (expected '$Expected', got '$Actual')" -ForegroundColor Red
        $script:Failures++
    }
}

function Assert-True {
    param([bool]$Condition, [string]$Message)
    if (-not $Condition) {
        Write-Host "FAIL: $Message" -ForegroundColor Red
        $script:Failures++
    }
}

# --- Safety guard tests ---
$noSvc = { param($n) $false }
$noPath = { param($p) $false }
$elevated = { $true }

$r = Test-CleanHostedVM -GitHubActions 'false' -RunnerEnvironment 'github-hosted' -ServiceExists $noSvc -PathExists $noPath -IsElevated $elevated
Assert-Equal $r.Allowed $false 'Refuses when GITHUB_ACTIONS is not true'
Assert-True ($r.Reason -match 'GITHUB_ACTIONS') 'Reason names GITHUB_ACTIONS'

$r = Test-CleanHostedVM -GitHubActions 'true' -RunnerEnvironment 'self-hosted' -ServiceExists $noSvc -PathExists $noPath -IsElevated $elevated
Assert-Equal $r.Allowed $false 'Refuses when RUNNER_ENVIRONMENT is not github-hosted'
Assert-True ($r.Reason -match 'github-hosted') 'Reason names github-hosted'

$r = Test-CleanHostedVM -GitHubActions 'true' -RunnerEnvironment 'github-hosted' -ServiceExists { param($n) $n -eq 'UnravisBlackbox' } -PathExists $noPath -IsElevated $elevated
Assert-Equal $r.Allowed $false 'Refuses when UnravisBlackbox service exists'
Assert-True ($r.Reason -match 'UnravisBlackbox') 'Reason names UnravisBlackbox'

$r = Test-CleanHostedVM -GitHubActions 'true' -RunnerEnvironment 'github-hosted' -ServiceExists { param($n) $n -eq 'UnravisBlackboxSql' } -PathExists $noPath -IsElevated $elevated
Assert-Equal $r.Allowed $false 'Refuses when UnravisBlackboxSql service exists'
Assert-True ($r.Reason -match 'UnravisBlackboxSql') 'Reason names UnravisBlackboxSql'

$r = Test-CleanHostedVM -GitHubActions 'true' -RunnerEnvironment 'github-hosted' -ServiceExists $noSvc -PathExists { param($p) $true } -IsElevated $elevated
Assert-Equal $r.Allowed $false 'Refuses when C:\Program Files\Unravis Blackbox exists'
Assert-True ($r.Reason -match 'Unravis Blackbox') 'Reason names program folder'

$r = Test-CleanHostedVM -GitHubActions 'true' -RunnerEnvironment 'github-hosted' -ServiceExists $noSvc -PathExists $noPath -IsElevated { $false }
Assert-Equal $r.Allowed $false 'Refuses when not elevated'
Assert-True ($r.Reason -match 'elevated') 'Reason names elevated'

$r = Test-CleanHostedVM -GitHubActions 'true' -RunnerEnvironment 'github-hosted' -ServiceExists $noSvc -PathExists $noPath -IsElevated $elevated
Assert-Equal $r.Allowed $true 'Allows when all clean-hosted-VM conditions hold'
Assert-Equal $r.Reason '' 'No refusal reason when allowed'

# --- Verdict logic tests ---
Assert-Equal (Resolve-ScenarioVerdict -Status 'pass' -Expectation 'pass').Verdict 'ok' 'pass + pass -> ok'
Assert-Equal (Resolve-ScenarioVerdict -Status 'fail' -Expectation 'pass').Verdict 'unexpected-fail' 'fail + pass -> unexpected-fail'
Assert-Equal (Resolve-ScenarioVerdict -Status 'skipped' -Expectation 'pass').Verdict 'unexpected-skip' 'skipped + pass -> unexpected-skip'
Assert-Equal (Resolve-ScenarioVerdict -Status 'skipped' -Expectation 'skip-ok').Verdict 'ok' 'skipped + skip-ok -> ok'
Assert-Equal (Resolve-ScenarioVerdict -Status 'pass' -Expectation 'skip-ok').Verdict 'ok' 'pass + skip-ok -> ok'
Assert-Equal (Resolve-ScenarioVerdict -Status 'fail' -Expectation 'skip-ok').Verdict 'unexpected-fail' 'fail + skip-ok -> unexpected-fail'
Assert-Equal (Resolve-ScenarioVerdict -Status 'fail' -Expectation 'known-gap:FM-002').Verdict 'ok' 'fail + known-gap -> ok'
$np = Resolve-ScenarioVerdict -Status 'pass' -Expectation 'known-gap:FM-002'
Assert-Equal $np.Verdict 'now-passes' 'pass + known-gap -> now-passes'
Assert-True ($np.Note -match 'flip the expectation') 'now-passes includes flip message'
Assert-Equal (Resolve-ScenarioVerdict -Status 'skipped' -Expectation 'known-gap:FM-002').Verdict 'unexpected-skip' 'skipped + known-gap -> unexpected-skip'

# --- Result aggregation and formatting tests ---
$res1 = New-ScenarioResult -Id 'R01' -Title 'Host install' -Status 'pass' -Expectation 'pass' -Observed 'OK' -Evidence @('commands.log')
$res2 = New-ScenarioResult -Id 'R03' -Title 'Folder deleted' -FM 'FM-040' -Status 'fail' -Expectation 'known-gap:FM-040' -Observed 'Did not recreate'
Assert-True (Test-AllVerdictsOk -Results @($res1, $res2)) 'All verdicts ok returns true'

$res3 = New-ScenarioResult -Id 'R02' -Title 'Kill host' -Status 'fail' -Expectation 'pass' -Observed 'Did not restart'
Assert-True (-not (Test-AllVerdictsOk -Results @($res1, $res3))) 'Unexpected fail causes Test-AllVerdictsOk false'

$md = Format-SummaryMarkdown -Results @($res1, $res2) -RunnerNote 'Test note'
Assert-True ($md -match '\| R01 \| Host install \|') 'Markdown includes R01 row'
Assert-True ($md -match '\| R03 \| Folder deleted \| FM-040 \|') 'Markdown includes R03 FM row'

# --- Wait-Until tests ---
$script:tries = 0
$wOk = Wait-Until -Condition { $script:tries++; if ($script:tries -ge 2) { return 'ready' }; return $null } -TimeoutSeconds 5 -PollSeconds 1 -Sleep { param($s) }
Assert-Equal $wOk.Success $true 'Wait-Until succeeds on second poll'
Assert-Equal $wOk.Value 'ready' 'Wait-Until returns condition value'

$wFail = Wait-Until -Condition { $null } -TimeoutSeconds 0 -PollSeconds 1 -Sleep { param($s) }
Assert-Equal $wFail.Success $false 'Wait-Until times out when condition stays false'

# --- Expectations JSON sanity ---
$expPath = Join-Path $PSScriptRoot 'expectations.json'
Assert-True (Test-Path -LiteralPath $expPath) 'expectations.json exists'
$expObj = Get-Content -LiteralPath $expPath -Raw | ConvertFrom-Json
Assert-Equal (Get-ExpectationForScenario -Id 'R00' -Expectations $expObj) 'pass' 'R00 expectation loaded'
Assert-Equal (Get-ExpectationForScenario -Id 'R03' -Expectations $expObj) 'pass' 'R03 expectation loaded'
Assert-Equal (Get-ExpectationForScenario -Id 'R04' -Expectations $expObj) 'pass' 'R04 expectation loaded'
Assert-Equal (Get-ExpectationForScenario -Id 'R04b' -Expectations $expObj) 'pass' 'R04b expectation loaded'
Assert-Equal (Get-ExpectationForScenario -Id 'R05b' -Expectations $expObj) 'known-gap:FM-013' 'R05b expectation loaded'
Assert-Equal (Get-ExpectationForScenario -Id 'R06' -Expectations $expObj) 'pass' 'R06 expectation flipped to pass'
Assert-Equal (Get-ExpectationForScenario -Id 'R14' -Expectations $expObj) 'known-gap:FM-007' 'R14 expectation loaded'

# --- sc.exe qfailureflag & qfailure parsing tests ---
$qflagTrue = @"
[SC] QueryServiceConfig2 SUCCESS

SERVICE_NAME: UnravisBlackbox
        FAILURE_ACTIONS_ON_NONCRASH_FAILURES:  TRUE
"@
Assert-True (Test-FailureFlagTrue -QFailureFlagStdout $qflagTrue) 'Test-FailureFlagTrue matches TRUE'
Assert-True (Test-FailureFlagTrue -QFailureFlagStdout 'FAILURE_ACTIONS_ON_NONCRASH_FAILURES:   true') 'Test-FailureFlagTrue is case-insensitive'
Assert-True (-not (Test-FailureFlagTrue -QFailureFlagStdout 'FAILURE_ACTIONS_ON_NONCRASH_FAILURES:  FALSE')) 'Test-FailureFlagTrue rejects FALSE'
Assert-True (-not (Test-FailureFlagTrue -QFailureFlagStdout '')) 'Test-FailureFlagTrue rejects empty'

$qfailOk = @"
[SC] QueryServiceConfig2 SUCCESS

SERVICE_NAME: UnravisBlackbox
        RESET_PERIOD (in seconds)    : 86400
        FAILURE_ACTIONS              : RESTART -- Delay = 5000 milliseconds.
                                       RESTART -- Delay = 15000 milliseconds.
                                       RESTART -- Delay = 60000 milliseconds.
"@
$rf1 = Test-QFailureRestarts -QFailureStdout $qfailOk
Assert-True $rf1.Ok 'Test-QFailureRestarts accepts 5000/15000/60000'
Assert-Equal $rf1.Count 3 'Test-QFailureRestarts counts 3 actions'

$qfailWrongDelay = @"
        FAILURE_ACTIONS              : RESTART -- Delay = 5000 milliseconds.
                                       RESTART -- Delay = 10000 milliseconds.
                                       RESTART -- Delay = 60000 milliseconds.
"@
Assert-True (-not (Test-QFailureRestarts -QFailureStdout $qfailWrongDelay).Ok) 'Test-QFailureRestarts rejects wrong delay'
Assert-True (-not (Test-QFailureRestarts -QFailureStdout 'RESTART -- Delay = 5000 milliseconds.').Ok) 'Test-QFailureRestarts rejects fewer than 3 actions'

# --- lastSample comparison helper tests ---
$t0 = '2026-12-11T15:00:00.0000000Z'
$t20 = '2026-12-11T15:00:21.5000000Z'
$t35 = '2026-12-11T15:00:35.0000000Z'
Assert-True (Test-LastSampleAdvanced -Before $t0 -After $t20) 'Test-LastSampleAdvanced detects advance > 0s'
Assert-True (-not (Test-LastSampleAdvanced -Before $t0 -After $t0)) 'Test-LastSampleAdvanced rejects equal timestamps'
Assert-True (-not (Test-LastSampleAdvanced -Before $t20 -After $t0)) 'Test-LastSampleAdvanced rejects backwards timestamps'
Assert-True (Test-LastSampleAdvanced -Before $t0 -After $t35 -MinSeconds 30) 'Test-LastSampleAdvanced accepts >= 30s advance'
Assert-True (-not (Test-LastSampleAdvanced -Before $t0 -After $t20 -MinSeconds 30)) 'Test-LastSampleAdvanced rejects < 30s when MinSeconds=30'
Assert-True (-not (Test-LastSampleAdvanced -Before '' -After $t20)) 'Test-LastSampleAdvanced rejects empty Before'
Assert-True (-not (Test-LastSampleAdvanced -Before $t0 -After 'not-a-date')) 'Test-LastSampleAdvanced rejects invalid After'

# --- New-RandomPassword tests ---
$pw = New-RandomPassword
Assert-Equal $pw.Length 24 'New-RandomPassword generates 24-char password'
Assert-True ($pw -cmatch '[A-Z]' -and $pw -cmatch '[a-z]' -and $pw -match '[0-9]' -and $pw -match '[^A-Za-z0-9]') 'New-RandomPassword satisfies complexity'

if ($script:Failures -gt 0) {
    Write-Host "$($script:Failures) test(s) failed." -ForegroundColor Red
    exit 1
}

Write-Host 'All Test-Lib.ps1 checks passed.' -ForegroundColor Green
exit 0
