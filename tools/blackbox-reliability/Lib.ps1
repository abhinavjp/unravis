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
    $bytes = [byte[]]::new(15)
    [System.Security.Cryptography.RandomNumberGenerator]::Fill($bytes)
    # 24-char password with Windows complexity (upper, lower, digit, symbol) without printing.
    $b64 = [Convert]::ToBase64String($bytes)
    return 'Bb!' + $b64.Substring(0, 19) + '9a'
}

function Test-FailureFlagTrue {
    <#
    .SYNOPSIS
      Checks whether sc.exe qfailureflag stdout reports FAILURE_ACTIONS_ON_NONCRASH_FAILURES: TRUE.
    #>
    [CmdletBinding()]
    param([string]$QFailureFlagStdout)
    if ([string]::IsNullOrEmpty($QFailureFlagStdout)) { return $false }
    return ($QFailureFlagStdout -imatch 'FAILURE_ACTIONS_ON_NONCRASH_FAILURES:\s+TRUE')
}

function Get-QFailureRestartDelays {
    <#
    .SYNOPSIS
      Extracts RESTART action delay values (in ms) from sc.exe qfailure stdout.
    #>
    [CmdletBinding()]
    param([string]$QFailureStdout)
    if ([string]::IsNullOrEmpty($QFailureStdout)) { return @() }
    $matches = [regex]::Matches(
        $QFailureStdout,
        'RESTART\s+--\s+Delay\s*=\s*(\d+)\s+milliseconds',
        [System.Text.RegularExpressions.RegexOptions]::IgnoreCase
    )
    $delays = [System.Collections.Generic.List[int]]::new()
    foreach ($m in $matches) {
        $delays.Add([int]$m.Groups[1].Value)
    }
    return $delays.ToArray()
}

function Test-QFailureRestarts {
    <#
    .SYNOPSIS
      Verifies that sc.exe qfailure stdout has the expected RESTART actions and delays.
    #>
    [CmdletBinding()]
    param(
        [string]$QFailureStdout,
        [int[]]$ExpectedDelays = @(5000, 15000, 60000)
    )
    $delays = @(Get-QFailureRestartDelays -QFailureStdout $QFailureStdout)
    $ok = ($delays.Count -eq $ExpectedDelays.Count)
    if ($ok) {
        for ($i = 0; $i -lt $ExpectedDelays.Count; $i++) {
            if ($delays[$i] -ne $ExpectedDelays[$i]) {
                $ok = $false
                break
            }
        }
    }
    return [pscustomobject]@{
        Ok     = $ok
        Count  = $delays.Count
        Delays = $delays
    }
}

function Get-LastSampleDeltaSeconds {
    <#
    .SYNOPSIS
      Parses two ISO-8601 lastSample timestamps and returns (After - Before) in seconds, or $null if invalid.
    #>
    [CmdletBinding()]
    param(
        [string]$Before,
        [string]$After
    )
    if ([string]::IsNullOrWhiteSpace($Before) -or [string]::IsNullOrWhiteSpace($After)) {
        return $null
    }
    $styles = [System.Globalization.DateTimeStyles]::RoundtripKind
    $culture = [System.Globalization.CultureInfo]::InvariantCulture
    $dtBefore = [datetimeoffset]::MinValue
    $dtAfter = [datetimeoffset]::MinValue
    if (-not [datetimeoffset]::TryParse($Before, $culture, $styles, [ref]$dtBefore)) {
        return $null
    }
    if (-not [datetimeoffset]::TryParse($After, $culture, $styles, [ref]$dtAfter)) {
        return $null
    }
    return ($dtAfter - $dtBefore).TotalSeconds
}

function Test-LastSampleAdvanced {
    <#
    .SYNOPSIS
      Returns $true when both ISO timestamps parse and After is at least MinSeconds later than Before (or strictly greater when MinSeconds <= 0).
    #>
    [CmdletBinding()]
    param(
        [string]$Before,
        [string]$After,
        [double]$MinSeconds = 0
    )
    $delta = Get-LastSampleDeltaSeconds -Before $Before -After $After
    if ($null -eq $delta) { return $false }
    if ($MinSeconds -le 0) {
        return ($delta -gt 0)
    }
    return ($delta -ge $MinSeconds)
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
    # Capture ownership and ACL chain for the data folder and its parents.
    if ($DataFolder) {
        $chainLines = [System.Collections.Generic.List[string]]::new()
        $paths = @()
        $paths += Join-Path $DataFolder 'sql'
        $paths += $DataFolder
        $parentPath = $DataFolder
        while ($true) {
            $parentPath = [System.IO.Path]::GetDirectoryName($parentPath)
            if (-not $parentPath) { break }
            $paths += $parentPath
            if ($parentPath -match '^[A-Za-z]:\\?$') { break }
        }
        foreach ($p in $paths) {
            $chainLines.Add("=== $p ===")
            if (-not (Test-Path -LiteralPath $p)) {
                $chainLines.Add('does not exist')
                $chainLines.Add('')
                continue
            }
            try {
                $owner = (Get-Acl -LiteralPath $p).Owner
            } catch {
                $owner = "error: $($_.Exception.Message)"
            }
            try {
                $attrs = (Get-Item -LiteralPath $p -Force).Attributes
            } catch {
                $attrs = "error: $($_.Exception.Message)"
            }
            $chainLines.Add("owner: $owner")
            $chainLines.Add("attributes: $attrs")
            $icaclsRes = Invoke-LoggedCommand -FilePath 'icacls.exe' -ArgumentList @($p)
            $chainLines.Add($icaclsRes.Combined)
            $chainLines.Add('')
            if ($p -eq (Join-Path $DataFolder 'sql')) {
                try {
                    $children = Get-ChildItem -LiteralPath $p -Force -ErrorAction Stop
                    foreach ($c in $children) {
                        try {
                            $cOwner = (Get-Acl -LiteralPath $c.FullName).Owner
                        } catch {
                            $cOwner = "error: $($_.Exception.Message)"
                        }
                        $chainLines.Add("child: $($c.Name) attributes=$($c.Attributes) owner=$cOwner")
                    }
                } catch {
                    $chainLines.Add("error listing children: $($_.Exception.Message)")
                }
                $chainLines.Add('')
            }
        }
        Set-Content -LiteralPath (Join-Path $EvidenceDir 'datafolder-chain.txt') -Value ($chainLines -join "`n") -Encoding utf8
        $files.Add('datafolder-chain.txt')
    }

    $sources = @('UnravisBlackbox', 'UnravisBlackboxSql', 'Service Control Manager')
    $sinceLocal = $RunStartUtc.ToLocalTime()
    foreach ($logName in @('Application', 'System')) {
        $evtFile = "events-$logName.txt"
        try {
            $evts = Get-WinEvent -LogName $logName -MaxEvents 200 -ErrorAction Stop |
                Where-Object { $_.TimeCreated -ge $sinceLocal -and ($sources -contains $_.ProviderName) } |
                Select-Object -First 50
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

function ConvertTo-NormalizedServiceSnapshot {
    <#
    .SYNOPSIS
      Normalizes sc.exe qc / query text for deterministic state comparison by removing volatile PID/timestamp/checkpoint fields.
    #>
    [CmdletBinding()]
    param([string]$Text)
    if ([string]::IsNullOrEmpty($Text)) { return '' }
    $normalized = $Text -replace "`r`n", "`n" -replace "`r", "`n"
    $kept = [System.Collections.Generic.List[string]]::new()
    foreach ($line in ($normalized -split "`n")) {
        $trimmed = $line.TrimEnd()
        if ($trimmed -match '^\s*(PID|CHECKPOINT|WAIT_HINT|TIME|TIMESTAMP)\s*:') {
            continue
        }
        $kept.Add($trimmed)
    }
    return ($kept -join "`n").Trim()
}

function Test-ProbeAuditHasOutcome {
    <#
    .SYNOPSIS
      Returns $true when any probe audit line contains blackbox_doctor_fix with the given action and outcome.
    #>
    [CmdletBinding()]
    param(
        [string[]]$AuditLines = @(),
        [Parameter(Mandatory)][string]$Action,
        [Parameter(Mandatory)][string]$Outcome
    )
    if (-not $AuditLines) { return $false }
    $actionPat = 'action=' + [regex]::Escape($Action) + '(?![A-Za-z0-9_-])'
    $outcomePat = 'outcome=' + [regex]::Escape($Outcome) + '(?![A-Za-z0-9_-])'
    foreach ($line in $AuditLines) {
        if ([string]::IsNullOrEmpty($line)) { continue }
        if ($line -match 'blackbox_doctor_fix' -and $line -match $actionPat -and $line -match $outcomePat) {
            return $true
        }
    }
    return $false
}

function Test-ProbeAuditHasAnyOutcome {
    <#
    .SYNOPSIS
      Returns $true when any probe audit line contains blackbox_doctor_fix with the given action and one of the expected outcomes.
    #>
    [CmdletBinding()]
    param(
        [string[]]$AuditLines = @(),
        [Parameter(Mandatory)][string]$Action,
        [Parameter(Mandatory)][string[]]$Outcomes
    )
    foreach ($outcome in $Outcomes) {
        if (Test-ProbeAuditHasOutcome -AuditLines $AuditLines -Action $Action -Outcome $outcome) {
            return $true
        }
    }
    return $false
}

function Test-ProbeAuditNoDone {
    <#
    .SYNOPSIS
      Returns $true when no probe audit line records outcome=done (optionally scoped to a specific action).
    #>
    [CmdletBinding()]
    param(
        [string[]]$AuditLines = @(),
        [string]$Action = ''
    )
    if (-not $AuditLines) { return $true }
    $donePat = 'outcome=done(?![A-Za-z0-9_-])'
    $actionPat = if ($Action) { 'action=' + [regex]::Escape($Action) + '(?![A-Za-z0-9_-])' } else { '' }
    foreach ($line in $AuditLines) {
        if ([string]::IsNullOrEmpty($line)) { continue }
        if ($line -match $donePat) {
            if (-not $actionPat -or $line -match $actionPat) {
                return $false
            }
        }
    }
    return $true
}

function Get-ProbeAnswer {
    <#
    .SYNOPSIS
      Extracts a normalized answer summary from a probe-fixrun JSON object at the given index.
    #>
    [CmdletBinding()]
    param(
        $ProbeJson,
        [int]$Index = 0
    )
    if ($null -eq $ProbeJson -or $null -eq $ProbeJson.answers) {
        return $null
    }
    $answers = @($ProbeJson.answers)
    if ($Index -lt 0 -or $Index -ge $answers.Count) {
        return $null
    }
    $ans = $answers[$Index]
    $res = if ($ans.body -and $ans.body.result) { $ans.body.result } else { $null }
    return [pscustomobject]@{
        HttpStatus = [int]$ans.httpStatus
        Action     = if ($res) { [string]$res.action } else { '' }
        Outcome    = if ($res) { [string]$res.outcome } else { '' }
        Reason     = if ($res) { [string]$res.reason } else { '' }
        Say        = if ($res) { [string]$res.say } else { '' }
        Next       = if ($res) { [string]$res.next } else { '' }
        Verify     = if ($ans.body -and $ans.body.verify) { @($ans.body.verify) } else { @() }
        Prompts    = if ($null -ne $ProbeJson.prompts) { [int]$ProbeJson.prompts } else { -1 }
        Audit      = if ($ProbeJson.audit) { @($ProbeJson.audit | ForEach-Object { [string]$_ }) } else { @() }
        Pin        = if ($null -ne $ProbeJson.pin) { [string]$ProbeJson.pin } else { '' }
    }
}
