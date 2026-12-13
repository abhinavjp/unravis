<#
.SYNOPSIS
  Clean-VM break-it reliability harness for unravis-blackbox.exe.
  Refuses to run anywhere except an elevated, clean GitHub-hosted runner.
#>
[CmdletBinding()]
param(
    [Parameter(Mandatory)][string]$BinaryPath,
    [string]$SecondBinaryPath = '',
    [string]$EvidenceRoot = (Join-Path $env:RUNNER_TEMP 'bb-evidence'),
    [string]$ExpectationsPath = (Join-Path $PSScriptRoot 'expectations.json')
)

$ErrorActionPreference = 'Stop'

. (Join-Path $PSScriptRoot 'Lib.ps1')

$guard = Test-CleanHostedVM
if (-not $guard.Allowed) {
    Write-Host $guard.Reason
    exit 3
}

foreach ($sf in (Get-ChildItem -LiteralPath (Join-Path $PSScriptRoot 'scenarios') -Filter '*.ps1' | Sort-Object Name)) {
    . $sf.FullName
}

$expectations = Get-Content -LiteralPath $ExpectationsPath -Raw | ConvertFrom-Json
$dataFolder = Join-Path $env:RUNNER_TEMP 'bb-recordings'
New-Item -ItemType Directory -Force -Path $EvidenceRoot | Out-Null

$context = [pscustomobject]@{
    BinaryPath       = (Resolve-Path -LiteralPath $BinaryPath).Path
    SecondBinaryPath = if ($SecondBinaryPath) { (Resolve-Path -LiteralPath $SecondBinaryPath).Path } else { '' }
    DataFolder       = $dataFolder
    Port             = Get-FreeLocalPort
    EvidenceRoot     = $EvidenceRoot
    Expectations     = $expectations
    RunStartUtc      = (Get-Date).ToUniversalTime()
}

$scenarioOrder = @(
    'Invoke-ScenarioR00',
    'Invoke-ScenarioR01',
    'Invoke-ScenarioR02',
    'Invoke-ScenarioR08',
    'Invoke-ScenarioR03',
    'Invoke-ScenarioR04',
    'Invoke-ScenarioR04b',
    'Invoke-ScenarioR05Group',
    'Invoke-ScenarioR06',
    'Invoke-ScenarioR09',
    'Invoke-ScenarioR10',
    'Invoke-ScenarioR14',
    'Invoke-ScenarioR12',
    'Invoke-ScenarioR13',
    'Invoke-ScenarioR11',
    'Invoke-ScenarioR15',
    'Invoke-ScenarioR16',
    # Consent-run fix scenarios (R20..R27) run here after R10/R11/R15/R16 so both
    # UnravisBlackbox (upgraded to v2 by R10; R22 re-seeds v1 before testing upgrade)
    # and UnravisBlackboxSql (installed by R11) are present, and before R17/R07
    # which uninstall/delete the services.
    'Invoke-ScenarioR20',
    'Invoke-ScenarioR21',
    'Invoke-ScenarioR22',
    'Invoke-ScenarioR23',
    'Invoke-ScenarioR24',
    'Invoke-ScenarioR25',
    'Invoke-ScenarioR26',
    'Invoke-ScenarioR27',
    'Invoke-ScenarioR17',
    'Invoke-ScenarioR07'
)

$results = [System.Collections.Generic.List[object]]::new()
$aborted = $false
$abortReason = ''

foreach ($fn in $scenarioOrder) {
    Write-Host "=== Running $fn ==="
    try {
        $res = & $fn -Context $context
        foreach ($item in @($res)) {
            $results.Add($item)
            Write-Host ("  [{0}] status={1} expectation={2} verdict={3} :: {4}" -f $item.id, $item.status, $item.expectation, $item.verdict, $item.observed)
        }
    } catch {
        $msg = $_.Exception.Message
        if ($msg -match '^\[CleanupFailed\]') {
            $aborted = $true
            $abortReason = $msg
            Write-Host "ABORTING remaining scenarios: $msg" -ForegroundColor Red
            break
        }
        throw
    }
}

$resultsPath = Join-Path $EvidenceRoot 'results.json'
$results | ConvertTo-Json -Depth 6 | Set-Content -LiteralPath $resultsPath -Encoding utf8

$note = if ($aborted) { "**ABORTED:** $abortReason" } else { '' }
$summaryMd = Format-SummaryMarkdown -Results $results.ToArray() -RunnerNote $note
Write-Host ""
Write-Host $summaryMd

if ($env:GITHUB_STEP_SUMMARY) {
    Add-Content -LiteralPath $env:GITHUB_STEP_SUMMARY -Value $summaryMd -Encoding utf8
}

if ($aborted) {
    exit 1
}

if (-not (Test-AllVerdictsOk -Results $results.ToArray())) {
    Write-Host "One or more scenarios had an unexpected verdict." -ForegroundColor Red
    exit 1
}

Write-Host "All scenario verdicts are ok." -ForegroundColor Green
exit 0
