# Pure helper functions and VM evidence utilities for the Blackbox reliability harness.
# This file must have zero side effects when dot-sourced so Test-Lib.ps1 can run anywhere.

function Test-CleanHostedVM {
    <#
    .SYNOPSIS
      Refuses to run unless on an elevated, clean GitHub-hosted runner.
    #>
    [CmdletBinding()]
    param(
        [string]$GitHubActions = $env:GITHUB_ACTIONS,
        [string]$RunnerEnvironment = $env:RUNNER_ENVIRONMENT,
        [scriptblock]$ServiceExists = {
            param([string]$Name)
            $null -ne (Get-Service -Name $Name -ErrorAction SilentlyContinue)
        },
        [scriptblock]$PathExists = {
            param([string]$Path)
            Test-Path -LiteralPath $Path
        },
        [scriptblock]$IsElevated = {
            if (-not $IsWindows) { return $false }
            $identity = [Security.Principal.WindowsIdentity]::GetCurrent()
            $principal = [Security.Principal.WindowsPrincipal]::new($identity)
            return $principal.IsInRole([Security.Principal.WindowsBuiltInRole]::Administrator)
        }
    )

    if ($GitHubActions -ne 'true') {
        return [pscustomobject]@{ Allowed = $false; Reason = 'Refusing to run: GITHUB_ACTIONS is not true.' }
    }
    if ($RunnerEnvironment -ne 'github-hosted') {
        return [pscustomobject]@{ Allowed = $false; Reason = 'Refusing to run: RUNNER_ENVIRONMENT is not github-hosted.' }
    }
    if (& $ServiceExists 'UnravisBlackbox') {
        return [pscustomobject]@{ Allowed = $false; Reason = 'Refusing to run: service UnravisBlackbox already exists.' }
    }
    if (& $ServiceExists 'UnravisBlackboxSql') {
        return [pscustomobject]@{ Allowed = $false; Reason = 'Refusing to run: service UnravisBlackboxSql already exists.' }
    }
    if (& $PathExists 'C:\Program Files\Unravis Blackbox') {
        return [pscustomobject]@{ Allowed = $false; Reason = 'Refusing to run: C:\Program Files\Unravis Blackbox already exists.' }
    }
    if (-not (& $IsElevated)) {
        return [pscustomobject]@{ Allowed = $false; Reason = 'Refusing to run: process is not elevated.' }
    }

    return [pscustomobject]@{ Allowed = $true; Reason = '' }
}

function Resolve-ScenarioVerdict {
    <#
    .SYNOPSIS
      Computes the harness verdict from scenario status and expectation.
    #>
    [CmdletBinding()]
    param(
        [Parameter(Mandatory)]
        [ValidateSet('pass', 'fail', 'skipped')]
        [string]$Status,

        [Parameter(Mandatory)]
        [string]$Expectation
    )

    $isKnownGap = $Expectation -like 'known-gap:*'
    $isSkipOk = $Expectation -eq 'skip-ok'

    switch ($Status) {
        'pass' {
            if ($isKnownGap) {
                return [pscustomobject]@{
                    Verdict = 'now-passes'
                    Note    = 'now passes, flip the expectation'
                }
            }
            return [pscustomobject]@{ Verdict = 'ok'; Note = '' }
        }
        'fail' {
            if ($isKnownGap) {
                return [pscustomobject]@{ Verdict = 'ok'; Note = 'known gap reproduced' }
            }
            return [pscustomobject]@{ Verdict = 'unexpected-fail'; Note = '' }
        }
        'skipped' {
            if ($isSkipOk) {
                return [pscustomobject]@{ Verdict = 'ok'; Note = 'skip allowed' }
            }
            return [pscustomobject]@{ Verdict = 'unexpected-skip'; Note = '' }
        }
    }
}

function New-ScenarioResult {
    [CmdletBinding()]
    param(
        [Parameter(Mandatory)][string]$Id,
        [Parameter(Mandatory)][string]$Title,
        [string]$FM = '',
        [Parameter(Mandatory)][ValidateSet('pass', 'fail', 'skipped')][string]$Status,
        [Parameter(Mandatory)][string]$Expectation,
        [Parameter(Mandatory)][string]$Observed,
        [string[]]$Evidence = @()
    )

    $resolved = Resolve-ScenarioVerdict -Status $Status -Expectation $Expectation
    $obsText = $Observed
    if ($resolved.Note -and $resolved.Verdict -eq 'now-passes') {
        $obsText = "$($resolved.Note): $Observed"
    }

    return [pscustomobject]@{
        id          = $Id
        title       = $Title
        fm          = $FM
        status      = $Status
        expectation = $Expectation
        verdict     = $resolved.Verdict
        observed    = $obsText
        evidence    = @($Evidence)
    }
}

function Get-ExpectationForScenario {
    [CmdletBinding()]
    param(
        [Parameter(Mandatory)][string]$Id,
        [Parameter(Mandatory)]$Expectations
    )

    if ($Expectations -is [hashtable]) {
        if ($Expectations.ContainsKey($Id)) { return [string]$Expectations[$Id] }
        return 'pass'
    }
    $prop = $Expectations.PSObject.Properties[$Id]
    if ($null -ne $prop -and -not [string]::IsNullOrWhiteSpace([string]$prop.Value)) {
        return [string]$prop.Value
    }
    return 'pass'
}

function Test-AllVerdictsOk {
    [CmdletBinding()]
    param([Parameter(Mandatory)][object[]]$Results)

    if ($Results.Count -eq 0) { return $false }
    foreach ($r in $Results) {
        if ($r.verdict -ne 'ok') { return $false }
    }
    return $true
}

function Format-SummaryMarkdown {
    [CmdletBinding()]
    param(
        [Parameter(Mandatory)][object[]]$Results,
        [string]$RunnerNote = ''
    )

    $lines = [System.Collections.Generic.List[string]]::new()
    $lines.Add('## Blackbox Clean-VM Reliability Results')
    $lines.Add('')
    if ($RunnerNote) {
        $lines.Add($RunnerNote)
        $lines.Add('')
    }
    $lines.Add('| ID | Title | FM | Status | Expectation | Verdict | Observed |')
    $lines.Add('| --- | --- | --- | --- | --- | --- | --- |')
    foreach ($r in $Results) {
        $obs = ($r.observed -replace '\|', '\|' -replace '\r?\n', ' ').Trim()
        if ($obs.Length -gt 180) { $obs = $obs.Substring(0, 177) + '...' }
        $fmCell = if ($r.fm) { $r.fm } else { '-' }
        $lines.Add("| $($r.id) | $($r.title) | $fmCell | $($r.status) | $($r.expectation) | $($r.verdict) | $obs |")
    }
    return ($lines -join "`n")
}

function Wait-Until {
    <#
    .SYNOPSIS
      Bounded poll loop. Calls Condition repeatedly until it returns a truthy value or TimeoutSeconds elapses.
    #>
    [CmdletBinding()]
    param(
        [Parameter(Mandatory)][scriptblock]$Condition,
        [int]$TimeoutSeconds = 60,
        [int]$PollSeconds = 2,
        [scriptblock]$Sleep = { param($sec) Start-Sleep -Seconds $sec }
    )

    $sw = [System.Diagnostics.Stopwatch]::StartNew()
    while ($true) {
        $val = & $Condition
        if ($val) {
            return [pscustomobject]@{
                Success        = $true
                ElapsedSeconds = [Math]::Round($sw.Elapsed.TotalSeconds, 1)
                Value          = $val
            }
        }
        if ($sw.Elapsed.TotalSeconds -ge $TimeoutSeconds) {
            return [pscustomobject]@{
                Success        = $false
                ElapsedSeconds = [Math]::Round($sw.Elapsed.TotalSeconds, 1)
                Value          = $null
            }
        }
        & $Sleep $PollSeconds
    }
}

function Get-FreeLocalPort {
    $listener = [System.Net.Sockets.TcpListener]::new([System.Net.IPAddress]::Loopback, 0)
    try {
        $listener.Start()
        return ([System.Net.IPEndPoint]$listener.LocalEndpoint).Port
    } finally {
        $listener.Stop()
    }
}

function New-RandomPassword {
    $bytes = [byte[]]::new(18)
    [System.Security.Cryptography.RandomNumberGenerator]::Fill($bytes)
    # Ensure Windows complexity (upper, lower, digit, symbol) without printing.
    return 'Bb!' + [Convert]::ToBase64String($bytes) + '9a'
}

function Invoke-LoggedCommand {
    <#
    .SYNOPSIS
      Runs a command, captures stdout/stderr/exit code, and appends an entry to commands.log in EvidenceDir.
    #>
    [CmdletBinding()]
    param(
        [Parameter(Mandatory)][string]$FilePath,
        [string[]]$ArgumentList = @(),
        [string]$EvidenceDir = '',
        [string]$Label = '',
        [switch]$RedactCommand
    )

    $psi = [System.Diagnostics.ProcessStartInfo]::new()
    $psi.FileName = $FilePath
    foreach ($a in $ArgumentList) {
        [void]$psi.ArgumentList.Add($a)
    }
    $psi.RedirectStandardOutput = $true
    $psi.RedirectStandardError = $true
    $psi.UseShellExecute = $false
    $psi.CreateNoWindow = $true

    $proc = [System.Diagnostics.Process]::new()
    $proc.StartInfo = $psi
    [void]$proc.Start()
    $stdoutTask = $proc.StandardOutput.ReadToEndAsync()
    $stderrTask = $proc.StandardError.ReadToEndAsync()
    $proc.WaitForExit()
    $stdout = $stdoutTask.GetAwaiter().GetResult()
    $stderr = $stderrTask.GetAwaiter().GetResult()
    $code = $proc.ExitCode

    $cmdDisplay = if ($RedactCommand) {
        "$FilePath <redacted-arguments>"
    } else {
        "$FilePath $($ArgumentList -join ' ')"
    }

    if ($EvidenceDir) {
        New-Item -ItemType Directory -Force -Path $EvidenceDir | Out-Null
        $logPath = Join-Path $EvidenceDir 'commands.log'
        $entry = @(
            "=== [$Label] $(Get-Date -Format 'o') ==="
            "CMD: $cmdDisplay"
            "EXIT: $code"
            "--- STDOUT ---"
            $stdout.TrimEnd()
            "--- STDERR ---"
            $stderr.TrimEnd()
            ""
        ) -join "`n"
        Add-Content -LiteralPath $logPath -Value $entry -Encoding utf8
    }

    return [pscustomobject]@{
        Command  = $cmdDisplay
        ExitCode = $code
        Stdout   = $stdout
        Stderr   = $stderr
        Combined = ($stdout + "`n" + $stderr).Trim()
    }
}

function Get-ServicePid {
    param([Parameter(Mandatory)][string]$ServiceName)
    $res = Invoke-LoggedCommand -FilePath 'sc.exe' -ArgumentList @('queryex', $ServiceName)
    if ($res.ExitCode -ne 0) { return 0 }
    if ($res.Stdout -match 'PID\s*:\s*(\d+)') {
        return [int]$Matches[1]
    }
    return 0
}

function Save-ScenarioEvidence {
    <#
    .SYNOPSIS
      Captures service configs, ACLs, recent Event Log entries, and recorder status JSONs for a scenario.
    #>
    [CmdletBinding()]
    param(
        [Parameter(Mandatory)][string]$EvidenceDir,
        [Parameter(Mandatory)][string]$BinaryPath,
        [Parameter(Mandatory)][datetime]$RunStartUtc,
        [string]$DataFolder = ''
    )

    New-Item -ItemType Directory -Force -Path $EvidenceDir | Out-Null
    $files = [System.Collections.Generic.List[string]]::new()
    if (Test-Path -LiteralPath (Join-Path $EvidenceDir 'commands.log')) {
        $files.Add('commands.log')
    }

    foreach ($svc in @('UnravisBlackbox', 'UnravisBlackboxSql')) {
        $scFile = "sc-$svc.txt"
        $out = [System.Collections.Generic.List[string]]::new()
        foreach ($verb in @('qc', 'qfailure', 'qfailureflag', 'queryex')) {
            $r = Invoke-LoggedCommand -FilePath 'sc.exe' -ArgumentList @($verb, $svc)
            $out.Add("=== sc.exe $verb $svc (exit $($r.ExitCode)) ===")
            $out.Add($r.Combined)
            $out.Add('')
        }
        Set-Content -LiteralPath (Join-Path $EvidenceDir $scFile) -Value ($out -join "`n") -Encoding utf8
        $files.Add($scFile)
    }

    $progDir = 'C:\Program Files\Unravis Blackbox'
    $cfgPath = Join-Path $progDir 'blackbox.json'
    $aclOut = [System.Collections.Generic.List[string]]::new()
    foreach ($p in @($progDir, $cfgPath)) {
        if (Test-Path -LiteralPath $p) {
            $r = Invoke-LoggedCommand -FilePath 'icacls.exe' -ArgumentList @($p)
            $aclOut.Add("=== icacls $p (exit $($r.ExitCode)) ===")
            $aclOut.Add($r.Combined)
        } else {
            $aclOut.Add("=== $p (does not exist) ===")
        }
        $aclOut.Add('')
    }
    Set-Content -LiteralPath (Join-Path $EvidenceDir 'icacls.txt') -Value ($aclOut -join "`n") -Encoding utf8
    $files.Add('icacls.txt')

    $sources = @('UnravisBlackbox', 'UnravisBlackboxSql', 'Service Control Manager')
    foreach ($logName in @('Application', 'System')) {
        $evtFile = "events-$logName.txt"
        try {
            $evts = Get-WinEvent -FilterHashtable @{
                LogName      = $logName
                ProviderName = $sources
                StartTime    = $RunStartUtc.ToLocalTime()
            } -MaxEvents 50 -ErrorAction SilentlyContinue
            if ($evts) {
                $lines = $evts | ForEach-Object {
                    "$($_.TimeCreated.ToString('o')) [$($_.LevelDisplayName)] $($_.ProviderName) (Id $($_.Id)): $($_.Message -replace '\r?\n', ' ')"
                }
                Set-Content -LiteralPath (Join-Path $EvidenceDir $evtFile) -Value ($lines -join "`n") -Encoding utf8
            } else {
                Set-Content -LiteralPath (Join-Path $EvidenceDir $evtFile) -Value '(no matching events)' -Encoding utf8
            }
        } catch {
            Set-Content -LiteralPath (Join-Path $EvidenceDir $evtFile) -Value "(event query failed: $($_.Exception.Message))" -Encoding utf8
        }
        $files.Add($evtFile)
    }

    if (Test-Path -LiteralPath $BinaryPath) {
        $statusArgs = @('status', '--json')
        if ($DataFolder -and -not (Test-Path -LiteralPath $cfgPath)) {
            $statusArgs += @('--folder', $DataFolder)
        }
        $st = Invoke-LoggedCommand -FilePath $BinaryPath -ArgumentList $statusArgs
        Set-Content -LiteralPath (Join-Path $EvidenceDir 'status.json') -Value $st.Combined -Encoding utf8
        $files.Add('status.json')

        $sqlSt = Invoke-LoggedCommand -FilePath $BinaryPath -ArgumentList @('sql-status', '--json')
        Set-Content -LiteralPath (Join-Path $EvidenceDir 'sql-status.json') -Value $sqlSt.Combined -Encoding utf8
        $files.Add('sql-status.json')
    }

    return @($files)
}
