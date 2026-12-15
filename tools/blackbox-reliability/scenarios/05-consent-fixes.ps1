# Scenarios R20..R27: doctor consent-run fixes via probe-fixrun (BL-1109).

function Invoke-FixRunProbe {
    param(
        [Parameter(Mandatory)][string]$Program,
        [Parameter(Mandatory)][string]$Action,
        [Parameter(Mandatory)][ValidateSet('approve', 'decline')][string]$Answer,
        [Parameter(Mandatory)][string]$EvidenceDir,
        [Parameter(Mandatory)][string]$Label,
        [string]$PinOf = '',
        [int]$Port = 0,
        [switch]$RepeatAfterDecline
    )
    New-Item -ItemType Directory -Force -Path $EvidenceDir | Out-Null
    $outJson = Join-Path $EvidenceDir "$Label.json"
    if (Test-Path -LiteralPath $outJson) {
        Remove-Item -LiteralPath $outJson -Force -ErrorAction SilentlyContinue
    }

    $argList = @(
        'run', '-tags', 'blackboxproof', './tools/blackbox-reliability/probe-fixrun',
        '--program', $Program,
        '--action', $Action,
        '--answer', $Answer,
        '--out', $outJson
    )
    if ($PinOf) {
        $argList += @('--pin-of', $PinOf)
    }
    if ($Port -gt 0) {
        $argList += @('--port', "$Port")
    }
    if ($RepeatAfterDecline) {
        $argList += @('--repeat-after-decline')
    }

    $raw = Invoke-LoggedCommand -FilePath 'go' -ArgumentList $argList -EvidenceDir $EvidenceDir -Label $Label
    $json = $null
    if (Test-Path -LiteralPath $outJson) {
        try {
            $json = Get-Content -LiteralPath $outJson -Raw -ErrorAction Stop | ConvertFrom-Json
        } catch {
            $json = $null
        }
    }
    return [pscustomobject]@{
        Raw     = $raw
        Json    = $json
        OutPath = $outJson
    }
}

function Get-ServiceQcQuerySnapshot {
    param(
        [Parameter(Mandatory)][string]$ServiceName,
        [string]$EvidenceDir = '',
        [string]$Label = ''
    )
    $qc = Invoke-LoggedCommand -FilePath 'sc.exe' -ArgumentList @('qc', $ServiceName) -EvidenceDir $EvidenceDir -Label "$Label-qc"
    $qry = Invoke-LoggedCommand -FilePath 'sc.exe' -ArgumentList @('query', $ServiceName) -EvidenceDir $EvidenceDir -Label "$Label-query"
    $combined = @(
        "=== sc.exe qc $ServiceName (exit $($qc.ExitCode)) ==="
        $qc.Combined
        "=== sc.exe query $ServiceName (exit $($qry.ExitCode)) ==="
        $qry.Combined
    ) -join "`n"
    return [pscustomobject]@{
        Qc         = $qc
        Query      = $qry
        Raw        = $combined
        Normalized = ConvertTo-NormalizedServiceSnapshot -Text $combined
    }
}

function Get-ActiveRecorderExe {
    param($Context)
    $installedExe = 'C:\Program Files\Unravis Blackbox\unravis-blackbox.exe'
    if (Test-Path -LiteralPath $installedExe) { return $installedExe }
    if ($Context.SecondBinaryPath -and (Test-Path -LiteralPath $Context.SecondBinaryPath)) { return $Context.SecondBinaryPath }
    return $Context.BinaryPath
}

function Test-ServiceAutoStart {
    param([string]$QcStdout)
    if ([string]::IsNullOrEmpty($QcStdout)) { return $false }
    return ($QcStdout -imatch 'START_TYPE\s*:\s*2\s+AUTO_START')
}

function Invoke-ScenarioR20 {
    param($Context)
    $id = 'R20'
    $title = 'Consent fix start-recorder (approve): starts stopped service and resumes recording'
    $evDir = Join-Path $Context.EvidenceRoot $id
    $exp = Get-ExpectationForScenario -Id $id -Expectations $Context.Expectations
    $program = Get-ActiveRecorderExe -Context $Context

    try {
        [void](Invoke-LoggedCommand -FilePath 'sc.exe' -ArgumentList @('stop', 'UnravisBlackbox') -EvidenceDir $evDir -Label 'sc-stop')
        $waitStop = Wait-Until -TimeoutSeconds 30 -PollSeconds 2 -Condition {
            $s = Get-Service -Name 'UnravisBlackbox' -ErrorAction SilentlyContinue
            return ($s -and $s.Status -eq 'Stopped')
        }
        $stBefore = (Get-StatusJsonSafe -BinaryPath $program -EvidenceDir $evDir -Label 'status-before').Json
        $lsBefore = if ($stBefore) { [string]$stBefore.lastSample } else { '' }
        [void](Get-ServiceQcQuerySnapshot -ServiceName 'UnravisBlackbox' -EvidenceDir $evDir -Label 'before')
        [void](Save-ScenarioEvidence -EvidenceDir (Join-Path $evDir 'before') -BinaryPath $program -RunStartUtc $Context.RunStartUtc -DataFolder $Context.DataFolder)

        $probe = Invoke-FixRunProbe -Program $program -Action 'start-recorder' -Answer 'approve' -EvidenceDir $evDir -Label 'probe-start-recorder' -Port $Context.Port
        $ans = Get-ProbeAnswer -ProbeJson $probe.Json -Index 0

        $waitRun = Wait-Until -TimeoutSeconds 45 -PollSeconds 2 -Condition {
            $s = Get-Service -Name 'UnravisBlackbox' -ErrorAction SilentlyContinue
            return ($s -and $s.Status -eq 'Running')
        }
        $waitSamples = Wait-Until -TimeoutSeconds 45 -PollSeconds 3 -Condition {
            $st = Get-StatusJsonSafe -BinaryPath $program -EvidenceDir $evDir -Label 'status-after'
            if ($st.Json -and $st.Json.ok) {
                if ([string]::IsNullOrWhiteSpace($lsBefore)) {
                    if (-not [string]::IsNullOrWhiteSpace([string]$st.Json.lastSample)) { return $st.Json }
                } elseif (Test-LastSampleAdvanced -Before $lsBefore -After ([string]$st.Json.lastSample)) {
                    return $st.Json
                }
            }
            return $null
        }
        [void](Get-ServiceQcQuerySnapshot -ServiceName 'UnravisBlackbox' -EvidenceDir $evDir -Label 'after')

        $auditOk = ($null -ne $ans) -and (Test-ProbeAuditHasOutcome -AuditLines $ans.Audit -Action 'start-recorder' -Outcome 'done')
        $ok = ($probe.Raw.ExitCode -eq 0) -and ($null -ne $ans) -and ($ans.Outcome -eq 'done') -and ($ans.Prompts -eq 1) -and $auditOk -and $waitRun.Success -and $waitSamples.Success
        $status = if ($ok) { 'pass' } else { 'fail' }
        $outcomeStr = if ($ans) { $ans.Outcome } else { 'no-json' }
        $promptsStr = if ($ans) { $ans.Prompts } else { -1 }
        $lsAfter = if ($waitSamples.Success) { [string]$waitSamples.Value.lastSample } else { $lsBefore }
        $obs = "stopped=$($waitStop.Success); probeExit=$($probe.Raw.ExitCode); outcome=$outcomeStr; prompts=$promptsStr; auditDone=$auditOk; running=$($waitRun.Success); lastSample=$lsBefore->$lsAfter"

        $evFiles = Save-ScenarioEvidence -EvidenceDir $evDir -BinaryPath $program -RunStartUtc $Context.RunStartUtc -DataFolder $Context.DataFolder
        return New-ScenarioResult -Id $id -Title $title -Status $status -Expectation $exp -Observed $obs -Evidence $evFiles
    } finally {
        $s = Get-Service -Name 'UnravisBlackbox' -ErrorAction SilentlyContinue
        if (-not $s -or $s.Status -ne 'Running') {
            $fix = Invoke-LoggedCommand -FilePath $program -ArgumentList @('start') -EvidenceDir $evDir -Label 'cleanup-start'
            if ($fix.ExitCode -ne 0) {
                throw "[CleanupFailed] R20 cleanup could not restart UnravisBlackbox: $($fix.Combined)"
            }
        }
    }
}

function Invoke-ScenarioR21 {
    param($Context)
    $id = 'R21'
    $title = 'Consent fix repair-service (approve, step 1) + start-recorder (step 2): repairs config then starts and resumes recording'
    $evDir = Join-Path $Context.EvidenceRoot $id
    $exp = Get-ExpectationForScenario -Id $id -Expectations $Context.Expectations
    $program = Get-ActiveRecorderExe -Context $Context

    try {
        [void](Invoke-LoggedCommand -FilePath 'sc.exe' -ArgumentList @('config', 'UnravisBlackbox', 'start=', 'disabled') -EvidenceDir $evDir -Label 'sc-disable')
        [void](Invoke-LoggedCommand -FilePath 'sc.exe' -ArgumentList @('stop', 'UnravisBlackbox') -EvidenceDir $evDir -Label 'sc-stop')
        [void](Wait-Until -TimeoutSeconds 30 -PollSeconds 2 -Condition {
            $s = Get-Service -Name 'UnravisBlackbox' -ErrorAction SilentlyContinue
            return ($s -and $s.Status -eq 'Stopped')
        })
        $stBefore = (Get-StatusJsonSafe -BinaryPath $program -EvidenceDir $evDir -Label 'status-before').Json
        $lsBefore = if ($stBefore) { [string]$stBefore.lastSample } else { '' }
        [void](Get-ServiceQcQuerySnapshot -ServiceName 'UnravisBlackbox' -EvidenceDir $evDir -Label 'before')
        [void](Save-ScenarioEvidence -EvidenceDir (Join-Path $evDir 'before') -BinaryPath $program -RunStartUtc $Context.RunStartUtc -DataFolder $Context.DataFolder)

        # Step 1: repair-service fixes start type and recovery actions; it does not start the service, so outcome is partial (or done).
        $probeRepair = Invoke-FixRunProbe -Program $program -Action 'repair-service' -Answer 'approve' -EvidenceDir $evDir -Label 'probe-repair-service' -Port $Context.Port
        $ansRepair = Get-ProbeAnswer -ProbeJson $probeRepair.Json -Index 0

        $afterRepairSnap = Get-ServiceQcQuerySnapshot -ServiceName 'UnravisBlackbox' -EvidenceDir $evDir -Label 'after-repair'
        $isAuto = Test-ServiceAutoStart -QcStdout $afterRepairSnap.Qc.Stdout
        $qfail = Invoke-LoggedCommand -FilePath 'sc.exe' -ArgumentList @('qfailure', 'UnravisBlackbox') -EvidenceDir $evDir -Label 'sc-qfailure-after'
        $restartCheck = Test-QFailureRestarts -QFailureStdout $qfail.Stdout -ExpectedDelays @(5000, 15000, 60000)

        $repairOutcomeOk = ($null -ne $ansRepair) -and (($ansRepair.Outcome -eq 'done') -or ($ansRepair.Outcome -eq 'partial'))
        $repairAuditOk = ($null -ne $ansRepair) -and (Test-ProbeAuditHasAnyOutcome -AuditLines $ansRepair.Audit -Action 'repair-service' -Outcomes @('done', 'partial'))
        $repairOk = ($probeRepair.Raw.ExitCode -eq 0) -and $repairOutcomeOk -and ($ansRepair.Prompts -eq 1) -and $repairAuditOk -and $isAuto -and $restartCheck.Ok

        # Step 2: start-recorder starts the repaired service and resumes recording.
        $probeStart = Invoke-FixRunProbe -Program $program -Action 'start-recorder' -Answer 'approve' -EvidenceDir $evDir -Label 'probe-start-after-repair' -Port $Context.Port
        $ansStart = Get-ProbeAnswer -ProbeJson $probeStart.Json -Index 0

        $waitRun = Wait-Until -TimeoutSeconds 45 -PollSeconds 2 -Condition {
            $s = Get-Service -Name 'UnravisBlackbox' -ErrorAction SilentlyContinue
            return ($s -and $s.Status -eq 'Running')
        }
        $waitSamples = Wait-Until -TimeoutSeconds 45 -PollSeconds 3 -Condition {
            $st = Get-StatusJsonSafe -BinaryPath $program -EvidenceDir $evDir -Label 'status-after'
            if ($st.Json -and $st.Json.ok) {
                if ([string]::IsNullOrWhiteSpace($lsBefore)) {
                    if (-not [string]::IsNullOrWhiteSpace([string]$st.Json.lastSample)) { return $st.Json }
                } elseif (Test-LastSampleAdvanced -Before $lsBefore -After ([string]$st.Json.lastSample)) {
                    return $st.Json
                }
            }
            return $null
        }
        [void](Get-ServiceQcQuerySnapshot -ServiceName 'UnravisBlackbox' -EvidenceDir $evDir -Label 'after')

        $startAuditOk = ($null -ne $ansStart) -and (Test-ProbeAuditHasOutcome -AuditLines $ansStart.Audit -Action 'start-recorder' -Outcome 'done')
        $startOk = ($probeStart.Raw.ExitCode -eq 0) -and ($null -ne $ansStart) -and ($ansStart.Outcome -eq 'done') -and ($ansStart.Prompts -eq 1) -and $startAuditOk -and $waitRun.Success -and $waitSamples.Success

        $ok = $repairOk -and $startOk
        $status = if ($ok) { 'pass' } else { 'fail' }
        $repairOutcomeStr = if ($ansRepair) { $ansRepair.Outcome } else { 'no-json' }
        $repairPromptsStr = if ($ansRepair) { $ansRepair.Prompts } else { -1 }
        $startOutcomeStr = if ($ansStart) { $ansStart.Outcome } else { 'no-json' }
        $startPromptsStr = if ($ansStart) { $ansStart.Prompts } else { -1 }
        $lsAfter = if ($waitSamples.Success) { [string]$waitSamples.Value.lastSample } else { $lsBefore }
        $obs = "repair(probeExit=$($probeRepair.Raw.ExitCode),outcome=$repairOutcomeStr,prompts=$repairPromptsStr,auditOk=$repairAuditOk,autoStart=$isAuto,restarts=$($restartCheck.Delays -join '/')); start(probeExit=$($probeStart.Raw.ExitCode),outcome=$startOutcomeStr,prompts=$startPromptsStr,auditDone=$startAuditOk,running=$($waitRun.Success),lastSample=$lsBefore->$lsAfter)"

        $evFiles = Save-ScenarioEvidence -EvidenceDir $evDir -BinaryPath $program -RunStartUtc $Context.RunStartUtc -DataFolder $Context.DataFolder
        return New-ScenarioResult -Id $id -Title $title -Status $status -Expectation $exp -Observed $obs -Evidence $evFiles
    } finally {
        $cfgFix = Invoke-LoggedCommand -FilePath 'sc.exe' -ArgumentList @('config', 'UnravisBlackbox', 'start=', 'auto') -EvidenceDir $evDir -Label 'cleanup-enable'
        $stFix = Invoke-LoggedCommand -FilePath $program -ArgumentList @('start') -EvidenceDir $evDir -Label 'cleanup-start'
        if ($cfgFix.ExitCode -ne 0 -or $stFix.ExitCode -ne 0) {
            throw "[CleanupFailed] R21 cleanup failed to restore auto-start and Running state for UnravisBlackbox."
        }
    }
}

function Invoke-ScenarioR22 {
    param($Context)
    $id = 'R22'
    $title = 'Consent fix update-recorder (approve): upgrades installed v1 to v2 and resumes recording'
    $evDir = Join-Path $Context.EvidenceRoot $id
    $exp = Get-ExpectationForScenario -Id $id -Expectations $Context.Expectations

    if (-not $Context.SecondBinaryPath -or -not (Test-Path -LiteralPath $Context.SecondBinaryPath)) {
        $evFiles = Save-ScenarioEvidence -EvidenceDir $evDir -BinaryPath $Context.BinaryPath -RunStartUtc $Context.RunStartUtc -DataFolder $Context.DataFolder
        return New-ScenarioResult -Id $id -Title $title -Status 'skipped' -Expectation $exp -Observed 'Second binary (v2) was not provided.' -Evidence $evFiles
    }

    $installedExe = 'C:\Program Files\Unravis Blackbox\unravis-blackbox.exe'
    $v1Hash = (Get-FileHash -LiteralPath $Context.BinaryPath -Algorithm SHA256).Hash.ToLowerInvariant()
    $v2Hash = (Get-FileHash -LiteralPath $Context.SecondBinaryPath -Algorithm SHA256).Hash.ToLowerInvariant()

    try {
        # R10 runs earlier and upgrades the installed exe to v2; seed v1 first so update-recorder actually upgrades v1 -> v2.
        $curHash = if (Test-Path -LiteralPath $installedExe) {
            (Get-FileHash -LiteralPath $installedExe -Algorithm SHA256).Hash.ToLowerInvariant()
        } else { '' }
        if ($curHash -ne $v1Hash) {
            $seed = Invoke-LoggedCommand -FilePath $Context.BinaryPath -ArgumentList @(
                'update', '--expect-sha256', $v1Hash, '--json'
            ) -EvidenceDir $evDir -Label 'seed-v1'
            if ($seed.ExitCode -ne 0) {
                throw "[CleanupFailed] R22 setup could not seed v1 binary before testing update-recorder: $($seed.Combined)"
            }
            [void](Wait-Until -TimeoutSeconds 45 -PollSeconds 2 -Condition {
                $s = Get-Service -Name 'UnravisBlackbox' -ErrorAction SilentlyContinue
                return ($s -and $s.Status -eq 'Running')
            })
        }

        $stBefore = (Get-StatusJsonSafe -BinaryPath $Context.BinaryPath -EvidenceDir $evDir -Label 'status-before').Json
        $lsBefore = if ($stBefore) { [string]$stBefore.lastSample } else { '' }
        [void](Get-ServiceQcQuerySnapshot -ServiceName 'UnravisBlackbox' -EvidenceDir $evDir -Label 'before')
        [void](Save-ScenarioEvidence -EvidenceDir (Join-Path $evDir 'before') -BinaryPath $Context.BinaryPath -RunStartUtc $Context.RunStartUtc -DataFolder $Context.DataFolder)

        $probe = Invoke-FixRunProbe -Program $Context.SecondBinaryPath -Action 'update-recorder' -Answer 'approve' -EvidenceDir $evDir -Label 'probe-update-recorder' -Port $Context.Port
        $ans = Get-ProbeAnswer -ProbeJson $probe.Json -Index 0

        $waitRun = Wait-Until -TimeoutSeconds 60 -PollSeconds 2 -Condition {
            $s = Get-Service -Name 'UnravisBlackbox' -ErrorAction SilentlyContinue
            return ($s -and $s.Status -eq 'Running')
        }
        $gotHash = if (Test-Path -LiteralPath $installedExe) {
            (Get-FileHash -LiteralPath $installedExe -Algorithm SHA256).Hash.ToLowerInvariant()
        } else { '' }
        $waitSamples = Wait-Until -TimeoutSeconds 45 -PollSeconds 3 -Condition {
            $st = Get-StatusJsonSafe -BinaryPath $Context.SecondBinaryPath -EvidenceDir $evDir -Label 'status-after'
            if ($st.Json -and $st.Json.ok) {
                if ([string]::IsNullOrWhiteSpace($lsBefore)) {
                    if (-not [string]::IsNullOrWhiteSpace([string]$st.Json.lastSample)) { return $st.Json }
                } elseif (Test-LastSampleAdvanced -Before $lsBefore -After ([string]$st.Json.lastSample)) {
                    return $st.Json
                }
            }
            return $null
        }
        [void](Get-ServiceQcQuerySnapshot -ServiceName 'UnravisBlackbox' -EvidenceDir $evDir -Label 'after')

        $auditOk = ($null -ne $ans) -and (Test-ProbeAuditHasOutcome -AuditLines $ans.Audit -Action 'update-recorder' -Outcome 'done')
        $hashMatch = ($gotHash -eq $v2Hash)
        $ok = ($probe.Raw.ExitCode -eq 0) -and ($null -ne $ans) -and ($ans.Outcome -eq 'done') -and ($ans.Prompts -eq 1) -and $auditOk -and $hashMatch -and $waitRun.Success -and $waitSamples.Success
        $status = if ($ok) { 'pass' } else { 'fail' }
        $outcomeStr = if ($ans) { $ans.Outcome } else { 'no-json' }
        $promptsStr = if ($ans) { $ans.Prompts } else { -1 }
        $lsAfter = if ($waitSamples.Success) { [string]$waitSamples.Value.lastSample } else { $lsBefore }
        $obs = "probeExit=$($probe.Raw.ExitCode); outcome=$outcomeStr; prompts=$promptsStr; auditDone=$auditOk; hashMatch=$hashMatch; running=$($waitRun.Success); lastSample=$lsBefore->$lsAfter"

        $evFiles = Save-ScenarioEvidence -EvidenceDir $evDir -BinaryPath $Context.SecondBinaryPath -RunStartUtc $Context.RunStartUtc -DataFolder $Context.DataFolder
        return New-ScenarioResult -Id $id -Title $title -Status $status -Expectation $exp -Observed $obs -Evidence $evFiles
    } finally {
        $s = Get-Service -Name 'UnravisBlackbox' -ErrorAction SilentlyContinue
        if (-not $s -or $s.Status -ne 'Running') {
            $fix = Invoke-LoggedCommand -FilePath $Context.SecondBinaryPath -ArgumentList @('start') -EvidenceDir $evDir -Label 'cleanup-start'
            if ($fix.ExitCode -ne 0) {
                throw "[CleanupFailed] R22 cleanup could not restart UnravisBlackbox: $($fix.Combined)"
            }
        }
    }
}

function Invoke-ScenarioR23 {
    param($Context)
    $id = 'R23'
    $title = 'Consent fix apply-settings (approve): applies edited settings to running service'
    $evDir = Join-Path $Context.EvidenceRoot $id
    $exp = Get-ExpectationForScenario -Id $id -Expectations $Context.Expectations
    $program = Get-ActiveRecorderExe -Context $Context

    $cfgPath = 'C:\Program Files\Unravis Blackbox\blackbox.json'
    $backupPath = Join-Path $evDir 'blackbox.json.backup'
    New-Item -ItemType Directory -Force -Path $evDir | Out-Null
    Copy-Item -LiteralPath $cfgPath -Destination $backupPath -Force

    try {
        $cfg = Get-Content -LiteralPath $cfgPath -Raw | ConvertFrom-Json
        $newPort = Get-FreeLocalPort
        if ($null -ne $cfg.PSObject.Properties['port']) {
            $oldPort = [int]$cfg.port
            if ($newPort -eq $oldPort) { $newPort = Get-FreeLocalPort }
            $cfg.port = $newPort
            $settingNote = "port=$oldPort->$newPort"
            $checkPort = $true
        } else {
            $evFiles = Save-ScenarioEvidence -EvidenceDir $evDir -BinaryPath $program -RunStartUtc $Context.RunStartUtc -DataFolder $Context.DataFolder
            return New-ScenarioResult -Id $id -Title $title -Status 'skipped' -Expectation $exp -Observed 'blackbox.json has no port field to edit safely.' -Evidence $evFiles
        }
        $cfg | ConvertTo-Json -Depth 10 | Set-Content -LiteralPath $cfgPath -Encoding utf8

        $stBefore = (Get-StatusJsonSafe -BinaryPath $program -EvidenceDir $evDir -Label 'status-before').Json
        $lsBefore = if ($stBefore) { [string]$stBefore.lastSample } else { '' }
        [void](Get-ServiceQcQuerySnapshot -ServiceName 'UnravisBlackbox' -EvidenceDir $evDir -Label 'before')
        [void](Save-ScenarioEvidence -EvidenceDir (Join-Path $evDir 'before') -BinaryPath $program -RunStartUtc $Context.RunStartUtc -DataFolder $Context.DataFolder)

        $probe = Invoke-FixRunProbe -Program $program -Action 'apply-settings' -Answer 'approve' -EvidenceDir $evDir -Label 'probe-apply-settings' -Port $Context.Port
        $ans = Get-ProbeAnswer -ProbeJson $probe.Json -Index 0

        $waitRun = Wait-Until -TimeoutSeconds 45 -PollSeconds 2 -Condition {
            $s = Get-Service -Name 'UnravisBlackbox' -ErrorAction SilentlyContinue
            return ($s -and $s.Status -eq 'Running')
        }
        $portActive = $false
        if ($checkPort) {
            $waitPort = Wait-Until -TimeoutSeconds 30 -PollSeconds 2 -Condition {
                try {
                    $conn = Get-NetTCPConnection -State Listen -LocalPort $newPort -ErrorAction SilentlyContinue
                    if ($conn) { return $true }
                } catch { }
                return $false
            }
            $portActive = $waitPort.Success
        }
        $waitSamples = Wait-Until -TimeoutSeconds 45 -PollSeconds 3 -Condition {
            $st = Get-StatusJsonSafe -BinaryPath $program -EvidenceDir $evDir -Label 'status-after'
            if ($st.Json -and $st.Json.ok) {
                if ([string]::IsNullOrWhiteSpace($lsBefore)) {
                    if (-not [string]::IsNullOrWhiteSpace([string]$st.Json.lastSample)) { return $st.Json }
                } elseif (Test-LastSampleAdvanced -Before $lsBefore -After ([string]$st.Json.lastSample)) {
                    return $st.Json
                }
            }
            return $null
        }
        [void](Get-ServiceQcQuerySnapshot -ServiceName 'UnravisBlackbox' -EvidenceDir $evDir -Label 'after')

        $auditOk = ($null -ne $ans) -and (Test-ProbeAuditHasOutcome -AuditLines $ans.Audit -Action 'apply-settings' -Outcome 'done')
        $ok = ($probe.Raw.ExitCode -eq 0) -and ($null -ne $ans) -and ($ans.Outcome -eq 'done') -and ($ans.Prompts -eq 1) -and $auditOk -and $waitRun.Success -and $portActive -and $waitSamples.Success
        $status = if ($ok) { 'pass' } else { 'fail' }
        $outcomeStr = if ($ans) { $ans.Outcome } else { 'no-json' }
        $promptsStr = if ($ans) { $ans.Prompts } else { -1 }
        $lsAfter = if ($waitSamples.Success) { [string]$waitSamples.Value.lastSample } else { $lsBefore }
        $obs = "$settingNote; probeExit=$($probe.Raw.ExitCode); outcome=$outcomeStr; prompts=$promptsStr; auditDone=$auditOk; portActive=$portActive; running=$($waitRun.Success); lastSample=$lsBefore->$lsAfter"

        $evFiles = Save-ScenarioEvidence -EvidenceDir $evDir -BinaryPath $program -RunStartUtc $Context.RunStartUtc -DataFolder $Context.DataFolder
        return New-ScenarioResult -Id $id -Title $title -Status $status -Expectation $exp -Observed $obs -Evidence $evFiles
    } finally {
        Copy-Item -LiteralPath $backupPath -Destination $cfgPath -Force
        [void](Invoke-LoggedCommand -FilePath 'sc.exe' -ArgumentList @('stop', 'UnravisBlackbox') -EvidenceDir $evDir -Label 'cleanup-stop')
        [void](Wait-Until -TimeoutSeconds 30 -PollSeconds 2 -Condition {
            $s = Get-Service -Name 'UnravisBlackbox' -ErrorAction SilentlyContinue
            return ($s -and $s.Status -eq 'Stopped')
        })
        $fix = Invoke-LoggedCommand -FilePath $program -ArgumentList @('start') -EvidenceDir $evDir -Label 'cleanup-start'
        if ($fix.ExitCode -ne 0) {
            throw "[CleanupFailed] R23 cleanup could not restart UnravisBlackbox after restoring blackbox.json: $($fix.Combined)"
        }
    }
}

function Invoke-ScenarioR24 {
    param($Context)
    $id = 'R24'
    $title = 'Consent fix declined (cancelled prompt) + cooldown refusal for start-recorder and repair-service'
    $evDir = Join-Path $Context.EvidenceRoot $id
    $exp = Get-ExpectationForScenario -Id $id -Expectations $Context.Expectations
    $program = Get-ActiveRecorderExe -Context $Context

    $caseNotes = [System.Collections.Generic.List[string]]::new()
    $allOk = $true

    # Case 1: start-recorder declined + repeat-after-decline
    $c1Dir = Join-Path $evDir 'start-recorder'
    try {
        [void](Invoke-LoggedCommand -FilePath 'sc.exe' -ArgumentList @('stop', 'UnravisBlackbox') -EvidenceDir $c1Dir -Label 'sc-stop')
        [void](Wait-Until -TimeoutSeconds 30 -PollSeconds 2 -Condition {
            $s = Get-Service -Name 'UnravisBlackbox' -ErrorAction SilentlyContinue
            return ($s -and $s.Status -eq 'Stopped')
        })
        $before1 = Get-ServiceQcQuerySnapshot -ServiceName 'UnravisBlackbox' -EvidenceDir $c1Dir -Label 'before'
        [void](Save-ScenarioEvidence -EvidenceDir (Join-Path $c1Dir 'before') -BinaryPath $program -RunStartUtc $Context.RunStartUtc -DataFolder $Context.DataFolder)

        $probe1 = Invoke-FixRunProbe -Program $program -Action 'start-recorder' -Answer 'decline' -EvidenceDir $c1Dir -Label 'probe-decline-start' -Port $Context.Port -RepeatAfterDecline
        $a10 = Get-ProbeAnswer -ProbeJson $probe1.Json -Index 0
        $a11 = Get-ProbeAnswer -ProbeJson $probe1.Json -Index 1
        $after1 = Get-ServiceQcQuerySnapshot -ServiceName 'UnravisBlackbox' -EvidenceDir $c1Dir -Label 'after'

        $unchanged1 = ($before1.Normalized -eq $after1.Normalized)
        $noDone1 = ($null -ne $a10) -and (Test-ProbeAuditNoDone -AuditLines $a10.Audit -Action 'start-recorder')
        $c1Ok = ($null -ne $a10) -and ($null -ne $a11) -and
            ($a10.Outcome -eq 'cancelled') -and ($a10.Prompts -eq 1) -and
            $unchanged1 -and $noDone1 -and
            ($a11.Outcome -eq 'refused') -and ($a11.Reason -eq 'cooldown') -and ($a11.Prompts -eq 1)
        if (-not $c1Ok) { $allOk = $false }
        $caseNotes.Add("start-recorder(ok=$c1Ok,o0=$(if($a10){$a10.Outcome}else{'none'}),o1=$(if($a11){"$($a11.Outcome)/$($a11.Reason)"}else{'none'}),prompts=$(if($a10){$a10.Prompts}else{-1}),unchanged=$unchanged1,noDone=$noDone1)")
    } finally {
        $fix1 = Invoke-LoggedCommand -FilePath $program -ArgumentList @('start') -EvidenceDir $c1Dir -Label 'cleanup-start'
        if ($fix1.ExitCode -ne 0) {
            throw "[CleanupFailed] R24 start-recorder cleanup could not restart UnravisBlackbox: $($fix1.Combined)"
        }
    }

    # Case 2: repair-service declined + repeat-after-decline
    $c2Dir = Join-Path $evDir 'repair-service'
    try {
        [void](Invoke-LoggedCommand -FilePath 'sc.exe' -ArgumentList @('config', 'UnravisBlackbox', 'start=', 'disabled') -EvidenceDir $c2Dir -Label 'sc-disable')
        [void](Invoke-LoggedCommand -FilePath 'sc.exe' -ArgumentList @('stop', 'UnravisBlackbox') -EvidenceDir $c2Dir -Label 'sc-stop')
        [void](Wait-Until -TimeoutSeconds 30 -PollSeconds 2 -Condition {
            $s = Get-Service -Name 'UnravisBlackbox' -ErrorAction SilentlyContinue
            return ($s -and $s.Status -eq 'Stopped')
        })
        $before2 = Get-ServiceQcQuerySnapshot -ServiceName 'UnravisBlackbox' -EvidenceDir $c2Dir -Label 'before'
        [void](Save-ScenarioEvidence -EvidenceDir (Join-Path $c2Dir 'before') -BinaryPath $program -RunStartUtc $Context.RunStartUtc -DataFolder $Context.DataFolder)

        $probe2 = Invoke-FixRunProbe -Program $program -Action 'repair-service' -Answer 'decline' -EvidenceDir $c2Dir -Label 'probe-decline-repair' -Port $Context.Port -RepeatAfterDecline
        $a20 = Get-ProbeAnswer -ProbeJson $probe2.Json -Index 0
        $a21 = Get-ProbeAnswer -ProbeJson $probe2.Json -Index 1
        $after2 = Get-ServiceQcQuerySnapshot -ServiceName 'UnravisBlackbox' -EvidenceDir $c2Dir -Label 'after'

        $unchanged2 = ($before2.Normalized -eq $after2.Normalized)
        $noDone2 = ($null -ne $a20) -and (Test-ProbeAuditNoDone -AuditLines $a20.Audit -Action 'repair-service')
        $c2Ok = ($null -ne $a20) -and ($null -ne $a21) -and
            ($a20.Outcome -eq 'cancelled') -and ($a20.Prompts -eq 1) -and
            $unchanged2 -and $noDone2 -and
            ($a21.Outcome -eq 'refused') -and ($a21.Reason -eq 'cooldown') -and ($a21.Prompts -eq 1)
        if (-not $c2Ok) { $allOk = $false }
        $caseNotes.Add("repair-service(ok=$c2Ok,o0=$(if($a20){$a20.Outcome}else{'none'}),o1=$(if($a21){"$($a21.Outcome)/$($a21.Reason)"}else{'none'}),prompts=$(if($a20){$a20.Prompts}else{-1}),unchanged=$unchanged2,noDone=$noDone2)")
    } finally {
        $cfgFix = Invoke-LoggedCommand -FilePath 'sc.exe' -ArgumentList @('config', 'UnravisBlackbox', 'start=', 'auto') -EvidenceDir $c2Dir -Label 'cleanup-enable'
        $stFix = Invoke-LoggedCommand -FilePath $program -ArgumentList @('start') -EvidenceDir $c2Dir -Label 'cleanup-start'
        if ($cfgFix.ExitCode -ne 0 -or $stFix.ExitCode -ne 0) {
            throw "[CleanupFailed] R24 repair-service cleanup failed to restore auto-start and Running state."
        }
    }

    $status = if ($allOk) { 'pass' } else { 'fail' }
    $obs = $caseNotes -join '; '
    $evFiles = Save-ScenarioEvidence -EvidenceDir $evDir -BinaryPath $program -RunStartUtc $Context.RunStartUtc -DataFolder $Context.DataFolder
    return New-ScenarioResult -Id $id -Title $title -Status $status -Expectation $exp -Observed $obs -Evidence $evFiles
}

function Invoke-ScenarioR25 {
    param($Context)
    $id = 'R25'
    $title = 'Consent fix pinned-build guard fails/refuses mismatched helper (helper-changed) with zero prompts, approves matching'
    $evDir = Join-Path $Context.EvidenceRoot $id
    $exp = Get-ExpectationForScenario -Id $id -Expectations $Context.Expectations

    if (-not $Context.SecondBinaryPath -or -not (Test-Path -LiteralPath $Context.SecondBinaryPath)) {
        $evFiles = Save-ScenarioEvidence -EvidenceDir $evDir -BinaryPath $Context.BinaryPath -RunStartUtc $Context.RunStartUtc -DataFolder $Context.DataFolder
        return New-ScenarioResult -Id $id -Title $title -Status 'skipped' -Expectation $exp -Observed 'Second binary (v2) was not provided.' -Evidence $evFiles
    }

    try {
        [void](Invoke-LoggedCommand -FilePath 'sc.exe' -ArgumentList @('stop', 'UnravisBlackbox') -EvidenceDir $evDir -Label 'sc-stop')
        [void](Wait-Until -TimeoutSeconds 30 -PollSeconds 2 -Condition {
            $s = Get-Service -Name 'UnravisBlackbox' -ErrorAction SilentlyContinue
            return ($s -and $s.Status -eq 'Stopped')
        })
        $before = Get-ServiceQcQuerySnapshot -ServiceName 'UnravisBlackbox' -EvidenceDir $evDir -Label 'before'
        [void](Save-ScenarioEvidence -EvidenceDir (Join-Path $evDir 'before') -BinaryPath $Context.SecondBinaryPath -RunStartUtc $Context.RunStartUtc -DataFolder $Context.DataFolder)

        # Mismatched pin: pinned to v1, program is v2; product reports failed (or refused) with reason helper-changed and 0 prompts.
        $probeMismatch = Invoke-FixRunProbe -Program $Context.SecondBinaryPath -PinOf $Context.BinaryPath -Action 'start-recorder' -Answer 'approve' -EvidenceDir $evDir -Label 'probe-pin-mismatch' -Port $Context.Port
        $aMis = Get-ProbeAnswer -ProbeJson $probeMismatch.Json -Index 0
        $afterMis = Get-ServiceQcQuerySnapshot -ServiceName 'UnravisBlackbox' -EvidenceDir $evDir -Label 'after-mismatch'

        $unchangedMis = ($before.Normalized -eq $afterMis.Normalized)
        $noDoneMis = ($null -ne $aMis) -and (Test-ProbeAuditNoDone -AuditLines $aMis.Audit -Action 'start-recorder')
        $misOk = ($null -ne $aMis) -and (($aMis.Outcome -eq 'failed') -or ($aMis.Outcome -eq 'refused')) -and ($aMis.Reason -eq 'helper-changed') -and ($aMis.Prompts -eq 0) -and $unchangedMis -and $noDoneMis

        # Matching pin: pinned to v2, program is v2.
        $probeMatch = Invoke-FixRunProbe -Program $Context.SecondBinaryPath -PinOf $Context.SecondBinaryPath -Action 'start-recorder' -Answer 'approve' -EvidenceDir $evDir -Label 'probe-pin-match' -Port $Context.Port
        $aMatch = Get-ProbeAnswer -ProbeJson $probeMatch.Json -Index 0
        $waitRun = Wait-Until -TimeoutSeconds 45 -PollSeconds 2 -Condition {
            $s = Get-Service -Name 'UnravisBlackbox' -ErrorAction SilentlyContinue
            return ($s -and $s.Status -eq 'Running')
        }
        $auditDoneMatch = ($null -ne $aMatch) -and (Test-ProbeAuditHasOutcome -AuditLines $aMatch.Audit -Action 'start-recorder' -Outcome 'done')
        $matchOk = ($null -ne $aMatch) -and ($aMatch.Outcome -eq 'done') -and ($aMatch.Prompts -eq 1) -and $auditDoneMatch -and $waitRun.Success

        $ok = $misOk -and $matchOk
        $status = if ($ok) { 'pass' } else { 'fail' }
        $obs = "mismatch(ok=$misOk,o=$(if($aMis){"$($aMis.Outcome)/$($aMis.Reason)"}else{'none'}),prompts=$(if($aMis){$aMis.Prompts}else{-1}),unchanged=$unchangedMis,noDone=$noDoneMis); match(ok=$matchOk,o=$(if($aMatch){$aMatch.Outcome}else{'none'}),prompts=$(if($aMatch){$aMatch.Prompts}else{-1}),auditDone=$auditDoneMatch,running=$($waitRun.Success))"

        $evFiles = Save-ScenarioEvidence -EvidenceDir $evDir -BinaryPath $Context.SecondBinaryPath -RunStartUtc $Context.RunStartUtc -DataFolder $Context.DataFolder
        return New-ScenarioResult -Id $id -Title $title -Status $status -Expectation $exp -Observed $obs -Evidence $evFiles
    } finally {
        $s = Get-Service -Name 'UnravisBlackbox' -ErrorAction SilentlyContinue
        if (-not $s -or $s.Status -ne 'Running') {
            $fix = Invoke-LoggedCommand -FilePath $Context.SecondBinaryPath -ArgumentList @('start') -EvidenceDir $evDir -Label 'cleanup-start'
            if ($fix.ExitCode -ne 0) {
                throw "[CleanupFailed] R25 cleanup could not restart UnravisBlackbox: $($fix.Combined)"
            }
        }
    }
}

function Invoke-ScenarioR26 {
    param($Context)
    $id = 'R26'
    $title = 'Consent fix enable-sql (approve): without SQL Server it says it is not reading yet, never success'
    $evDir = Join-Path $Context.EvidenceRoot $id
    $exp = Get-ExpectationForScenario -Id $id -Expectations $Context.Expectations
    $program = Get-ActiveRecorderExe -Context $Context

    $sqlSvc = Get-Service -Name 'UnravisBlackboxSql' -ErrorAction SilentlyContinue
    if (-not $sqlSvc) {
        $evFiles = Save-ScenarioEvidence -EvidenceDir $evDir -BinaryPath $program -RunStartUtc $Context.RunStartUtc -DataFolder $Context.DataFolder
        return New-ScenarioResult -Id $id -Title $title -Status 'skipped' -Expectation $exp -Observed 'UnravisBlackboxSql service is not installed on this runner.' -Evidence $evFiles
    }

    $mssql = @(Get-Service -Name 'MSSQL*' -ErrorAction SilentlyContinue)
    $hasMssql = ($mssql.Count -gt 0)
    if ($hasMssql) {
        $evFiles = Save-ScenarioEvidence -EvidenceDir $evDir -BinaryPath $program -RunStartUtc $Context.RunStartUtc -DataFolder $Context.DataFolder
        return New-ScenarioResult -Id $id -Title $title -Status 'skipped' -Expectation $exp -Observed 'Runner has SQL Server installed; this scenario only judges the no-SQL-Server case.' -Evidence $evFiles
    }

    try {
        [void](Invoke-LoggedCommand -FilePath 'sc.exe' -ArgumentList @('stop', 'UnravisBlackboxSql') -EvidenceDir $evDir -Label 'sc-stop-sql')
        [void](Wait-Until -TimeoutSeconds 20 -PollSeconds 2 -Condition {
            $s = Get-Service -Name 'UnravisBlackboxSql' -ErrorAction SilentlyContinue
            return ($s -and $s.Status -eq 'Stopped')
        })
        [void](Get-ServiceQcQuerySnapshot -ServiceName 'UnravisBlackboxSql' -EvidenceDir $evDir -Label 'before')
        [void](Save-ScenarioEvidence -EvidenceDir (Join-Path $evDir 'before') -BinaryPath $program -RunStartUtc $Context.RunStartUtc -DataFolder $Context.DataFolder)

        $probe = Invoke-FixRunProbe -Program $program -Action 'enable-sql' -Answer 'approve' -EvidenceDir $evDir -Label 'probe-enable-sql' -Port $Context.Port
        $ans = Get-ProbeAnswer -ProbeJson $probe.Json -Index 0
        $afterSnap = Get-ServiceQcQuerySnapshot -ServiceName 'UnravisBlackboxSql' -EvidenceDir $evDir -Label 'after'
        $isAuto = Test-ServiceAutoStart -QcStdout $afterSnap.Qc.Stdout
        $sqlNow = Get-Service -Name 'UnravisBlackboxSql' -ErrorAction SilentlyContinue
        $runningOk = ($null -ne $sqlNow) -and ($sqlNow.Status -eq 'Running')
        $auditFailedOk = ($null -ne $ans) -and (Test-ProbeAuditHasOutcome -AuditLines $ans.Audit -Action 'enable-sql' -Outcome 'failed')
        $noDoneOk = ($null -ne $ans) -and (Test-ProbeAuditNoDone -AuditLines $ans.Audit -Action 'enable-sql')
        $sampleWait = ($null -ne $ans) -and (($ans.Reason -eq 'sample-wait') -or ($ans.Say -like '*has not written a reading yet*'))

        $ok = ($probe.Raw.ExitCode -eq 0) -and ($null -ne $ans) -and ($ans.Outcome -eq 'failed') -and ($ans.Prompts -eq 1) -and $auditFailedOk -and $noDoneOk -and $isAuto -and $runningOk
        $status = if ($ok) { 'pass' } else { 'fail' }
        $sqlState = if ($sqlNow) { $sqlNow.Status.ToString() } else { 'Missing' }
        $obs = "hasMssql=$hasMssql; probeExit=$($probe.Raw.ExitCode); outcome=$(if($ans){$ans.Outcome}else{'no-json'}); prompts=$(if($ans){$ans.Prompts}else{-1}); auditFailed=$auditFailedOk; noDone=$noDoneOk; autoStart=$isAuto; sqlState=$sqlState; sampleWait=$sampleWait"

        $evFiles = Save-ScenarioEvidence -EvidenceDir $evDir -BinaryPath $program -RunStartUtc $Context.RunStartUtc -DataFolder $Context.DataFolder
        return New-ScenarioResult -Id $id -Title $title -Status $status -Expectation $exp -Observed $obs -Evidence $evFiles
    } finally {
        $cfgFix = Invoke-LoggedCommand -FilePath 'sc.exe' -ArgumentList @('config', 'UnravisBlackboxSql', 'start=', 'auto') -EvidenceDir $evDir -Label 'cleanup-enable-sql'
        if ($cfgFix.ExitCode -ne 0) {
            throw "[CleanupFailed] R26 cleanup could not restore auto-start on UnravisBlackboxSql."
        }
    }
}

function Invoke-ScenarioR27 {
    param($Context)
    $id = 'R27'
    $title = 'Consent fix repair-sql-service (approve, step 1): restores auto-start and recovery actions on disabled SQL service without starting it'
    $evDir = Join-Path $Context.EvidenceRoot $id
    $exp = Get-ExpectationForScenario -Id $id -Expectations $Context.Expectations
    $program = Get-ActiveRecorderExe -Context $Context

    $sqlSvc = Get-Service -Name 'UnravisBlackboxSql' -ErrorAction SilentlyContinue
    if (-not $sqlSvc) {
        $evFiles = Save-ScenarioEvidence -EvidenceDir $evDir -BinaryPath $program -RunStartUtc $Context.RunStartUtc -DataFolder $Context.DataFolder
        return New-ScenarioResult -Id $id -Title $title -Status 'skipped' -Expectation $exp -Observed 'UnravisBlackboxSql service is not installed on this runner.' -Evidence $evFiles
    }

    try {
        [void](Invoke-LoggedCommand -FilePath 'sc.exe' -ArgumentList @('config', 'UnravisBlackboxSql', 'start=', 'disabled') -EvidenceDir $evDir -Label 'sc-disable-sql')
        [void](Invoke-LoggedCommand -FilePath 'sc.exe' -ArgumentList @('stop', 'UnravisBlackboxSql') -EvidenceDir $evDir -Label 'sc-stop-sql')
        [void](Wait-Until -TimeoutSeconds 20 -PollSeconds 2 -Condition {
            $s = Get-Service -Name 'UnravisBlackboxSql' -ErrorAction SilentlyContinue
            return ($s -and $s.Status -eq 'Stopped')
        })
        [void](Get-ServiceQcQuerySnapshot -ServiceName 'UnravisBlackboxSql' -EvidenceDir $evDir -Label 'before')
        [void](Save-ScenarioEvidence -EvidenceDir (Join-Path $evDir 'before') -BinaryPath $program -RunStartUtc $Context.RunStartUtc -DataFolder $Context.DataFolder)

        $probe = Invoke-FixRunProbe -Program $program -Action 'repair-sql-service' -Answer 'approve' -EvidenceDir $evDir -Label 'probe-repair-sql' -Port $Context.Port
        $ans = Get-ProbeAnswer -ProbeJson $probe.Json -Index 0
        $afterSnap = Get-ServiceQcQuerySnapshot -ServiceName 'UnravisBlackboxSql' -EvidenceDir $evDir -Label 'after'
        $isAuto = Test-ServiceAutoStart -QcStdout $afterSnap.Qc.Stdout
        $qfail = Invoke-LoggedCommand -FilePath 'sc.exe' -ArgumentList @('qfailure', 'UnravisBlackboxSql') -EvidenceDir $evDir -Label 'sc-qfailure-after'
        $restartCheck = Test-QFailureRestarts -QFailureStdout $qfail.Stdout -ExpectedDelays @(5000, 15000, 60000)
        $sqlNow = Get-Service -Name 'UnravisBlackboxSql' -ErrorAction SilentlyContinue
        $outcomeOk = ($null -ne $ans) -and (($ans.Outcome -eq 'done') -or ($ans.Outcome -eq 'partial'))
        $auditOk = ($null -ne $ans) -and (Test-ProbeAuditHasAnyOutcome -AuditLines $ans.Audit -Action 'repair-sql-service' -Outcomes @('done', 'partial'))

        $ok = ($probe.Raw.ExitCode -eq 0) -and $outcomeOk -and ($ans.Prompts -eq 1) -and $auditOk -and $isAuto -and $restartCheck.Ok
        $status = if ($ok) { 'pass' } else { 'fail' }
        $sqlState = if ($sqlNow) { $sqlNow.Status.ToString() } else { 'Missing' }
        $obs = "probeExit=$($probe.Raw.ExitCode); outcome=$(if($ans){$ans.Outcome}else{'no-json'}); prompts=$(if($ans){$ans.Prompts}else{-1}); auditOk=$auditOk; autoStart=$isAuto; restarts=$($restartCheck.Delays -join '/'); sqlState=$sqlState"

        $evFiles = Save-ScenarioEvidence -EvidenceDir $evDir -BinaryPath $program -RunStartUtc $Context.RunStartUtc -DataFolder $Context.DataFolder
        return New-ScenarioResult -Id $id -Title $title -Status $status -Expectation $exp -Observed $obs -Evidence $evFiles
    } finally {
        $cfgFix = Invoke-LoggedCommand -FilePath 'sc.exe' -ArgumentList @('config', 'UnravisBlackboxSql', 'start=', 'auto') -EvidenceDir $evDir -Label 'cleanup-enable-sql'
        if ($cfgFix.ExitCode -ne 0) {
            throw "[CleanupFailed] R27 cleanup could not restore auto-start on UnravisBlackboxSql."
        }
    }
}
