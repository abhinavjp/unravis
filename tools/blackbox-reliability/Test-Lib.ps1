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
Assert-Equal (Get-ExpectationForScenario -Id 'R03' -Expectations $expObj) 'known-gap:FM-040' 'R03 expectation loaded'

if ($script:Failures -gt 0) {
    Write-Host "$($script:Failures) test(s) failed." -ForegroundColor Red
    exit 1
}

Write-Host 'All Test-Lib.ps1 checks passed.' -ForegroundColor Green
exit 0
