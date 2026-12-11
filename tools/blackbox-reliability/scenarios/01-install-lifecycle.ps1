# Scenarios R00, R01, R02, R05, R05b, R06, R07: canary, install, crash recovery, stop/start, disabled, delete.

function Get-StatusJsonSafe {
    param(
        [string]$BinaryPath,
        [string]$EvidenceDir,
        [string]$Label,
        [string]$Folder = ''
    )
    $args = @('status', '--json')
    if ($Folder) { $args += @('--folder', $Folder) }
    $r = Invoke-LoggedCommand -FilePath $BinaryPath -ArgumentList $args -EvidenceDir $EvidenceDir -Label $Label
    $obj = $null
    try {
        if ($r.Stdout) { $obj = $r.Stdout | ConvertFrom-Json }
    } catch { }
    return [pscustomobject]@{ Raw = $r; Json = $obj }
}

function Invoke-ScenarioR00 {
    param($Context)
    $id = 'R00'
    $title = 'Canary: status on missing folder and synthetic verdict check'
    $evDir = Join-Path $Context.EvidenceRoot $id
    $exp = Get-ExpectationForScenario -Id $id -Expectations $Context.Expectations

    $missing = Join-Path $env:RUNNER_TEMP ("bb-missing-" + [guid]::NewGuid().ToString('N'))
    $r = Invoke-LoggedCommand -FilePath $Context.BinaryPath -ArgumentList @('status', '--folder', $missing) -EvidenceDir $evDir -Label 'status-missing-folder'
    $hasSentence = $r.Combined -match 'No Blackbox recording'

    # Synthetic verdict check: prove the harness detects both unexpected-fail and now-passes.
    $vFail = (Resolve-ScenarioVerdict -Status 'fail' -Expectation 'pass').Verdict -eq 'unexpected-fail'
    $vFlip = (Resolve-ScenarioVerdict -Status 'pass' -Expectation 'known-gap:FM-000').Verdict -eq 'now-passes'

    $status = if ($hasSentence -and $vFail -and $vFlip) { 'pass' } else { 'fail' }
    $obs = "status-missing-sentence=$hasSentence (exit $($r.ExitCode)); synthetic-checks=$($vFail -and $vFlip)"
    $evFiles = Save-ScenarioEvidence -EvidenceDir $evDir -BinaryPath $Context.BinaryPath -RunStartUtc $Context.RunStartUtc
    return New-ScenarioResult -Id $id -Title $title -Status $status -Expectation $exp -Observed $obs -Evidence $evFiles
}

function Invoke-ScenarioR01 {
    param($Context)
    $id = 'R01'
    $title = 'Host install and initial recording'
    $evDir = Join-Path $Context.EvidenceRoot $id
    $exp = Get-ExpectationForScenario -Id $id -Expectations $Context.Expectations

    $installRes = Invoke-LoggedCommand -FilePath $Context.BinaryPath -ArgumentList @(
        'install', '--name', 'reliability', '--folder', $Context.DataFolder, '--port', "$($Context.Port)"
    ) -EvidenceDir $evDir -Label 'install'

    $waitSvc = Wait-Until -TimeoutSeconds 60 -PollSeconds 2 -Condition {
        $s = Get-Service -Name 'UnravisBlackbox' -ErrorAction SilentlyContinue
        if ($s -and $s.Status -eq 'Running') { return $true }
        return $false
    }

    $firstPoll = Wait-Until -TimeoutSeconds 45 -PollSeconds 3 -Condition {
        $st = Get-StatusJsonSafe -BinaryPath $Context.BinaryPath -EvidenceDir $evDir -Label 'status-poll-1'
        if ($st.Json -and $st.Json.ok -and $st.Json.samples -ge 1) { return $st.Json }
        return $null
    }

    $secondPoll = $null
    if ($firstPoll.Success) {
        $initialSamples = [int]$firstPoll.Value.samples
        $secondPoll = Wait-Until -TimeoutSeconds 45 -PollSeconds 3 -Condition {
            $st = Get-StatusJsonSafe -BinaryPath $Context.BinaryPath -EvidenceDir $evDir -Label 'status-poll-2'
            if ($st.Json -and $st.Json.ok -and [int]$st.Json.samples -gt $initialSamples) { return $st.Json }
            return $null
        }
    }

    $qfail = Invoke-LoggedCommand -FilePath 'sc.exe' -ArgumentList @('qfailure', 'UnravisBlackbox') -EvidenceDir $evDir -Label 'sc-qfailure'
    $qflag = Invoke-LoggedCommand -FilePath 'sc.exe' -ArgumentList @('qfailureflag', 'UnravisBlackbox') -EvidenceDir $evDir -Label 'sc-qfailureflag'
    $restartCount = ([regex]::Matches($qfail.Stdout, 'RESTART')).Count
    $has3Restarts = $restartCount -ge 3
    $hasFailureFlag = $qflag.Stdout -match 'FAILURE_ACTIONS_ON_NONCRASH_FAILURES\s*:\s*1|:\s*1\b'

    $ok = ($installRes.ExitCode -eq 0) -and $waitSvc.Success -and $firstPoll.Success -and ($null -ne $secondPoll -and $secondPoll.Success) -and $has3Restarts -and $hasFailureFlag
    $status = if ($ok) { 'pass' } else { 'fail' }
    $s1 = if ($firstPoll.Success) { $firstPoll.Value.samples } else { 0 }
    $s2 = if ($secondPoll -and $secondPoll.Success) { $secondPoll.Value.samples } else { $s1 }
    $obs = "installExit=$($installRes.ExitCode); svcRunning=$($waitSvc.Success) ($($waitSvc.ElapsedSeconds)s); samples=$s1->$s2; restarts=$restartCount; failureFlag=$hasFailureFlag"

    $evFiles = Save-ScenarioEvidence -EvidenceDir $evDir -BinaryPath $Context.BinaryPath -RunStartUtc $Context.RunStartUtc -DataFolder $Context.DataFolder
    return New-ScenarioResult -Id $id -Title $title -FM 'FM-011' -Status $status -Expectation $exp -Observed $obs -Evidence $evFiles
}

function Invoke-ScenarioR02 {
    param($Context)
    $id = 'R02'
    $title = 'Kill host process hard (taskkill /F)'
    $evDir = Join-Path $Context.EvidenceRoot $id
    $exp = Get-ExpectationForScenario -Id $id -Expectations $Context.Expectations

    $oldPid = Get-ServicePid -ServiceName 'UnravisBlackbox'
    $before = (Get-StatusJsonSafe -BinaryPath $Context.BinaryPath -EvidenceDir $evDir -Label 'status-before-kill').Json
    $beforeSamples = if ($before) { [int]$before.samples } else { 0 }

    if ($oldPid -le 0) {
        $evFiles = Save-ScenarioEvidence -EvidenceDir $evDir -BinaryPath $Context.BinaryPath -RunStartUtc $Context.RunStartUtc -DataFolder $Context.DataFolder
        return New-ScenarioResult -Id $id -Title $title -FM 'FM-011' -Status 'fail' -Expectation $exp -Observed 'Could not determine UnravisBlackbox PID before kill.' -Evidence $evFiles
    }

    $killRes = Invoke-LoggedCommand -FilePath 'taskkill.exe' -ArgumentList @('/F', '/PID', "$oldPid") -EvidenceDir $evDir -Label 'taskkill'

    $waitBack = Wait-Until -TimeoutSeconds 90 -PollSeconds 2 -Condition {
        $s = Get-Service -Name 'UnravisBlackbox' -ErrorAction SilentlyContinue
        $newPid = Get-ServicePid -ServiceName 'UnravisBlackbox'
        if ($s -and $s.Status -eq 'Running' -and $newPid -gt 0 -and $newPid -ne $oldPid) { return $newPid }
        return $null
    }

    $waitSamples = $null
    if ($waitBack.Success) {
        $waitSamples = Wait-Until -TimeoutSeconds 45 -PollSeconds 3 -Condition {
            $st = Get-StatusJsonSafe -BinaryPath $Context.BinaryPath -EvidenceDir $evDir -Label 'status-after-kill'
            if ($st.Json -and $st.Json.ok -and [int]$st.Json.samples -gt $beforeSamples) { return $st.Json }
            return $null
        }
    }

    $ok = ($killRes.ExitCode -eq 0) -and $waitBack.Success -and ($null -ne $waitSamples -and $waitSamples.Success)
    $status = if ($ok) { 'pass' } else { 'fail' }
    $newPidVal = if ($waitBack.Success) { $waitBack.Value } else { 0 }
    $afterSamples = if ($waitSamples -and $waitSamples.Success) { $waitSamples.Value.samples } else { $beforeSamples }
    $obs = "oldPid=$oldPid; newPid=$newPidVal (in $($waitBack.ElapsedSeconds)s); samples=$beforeSamples->$afterSamples"

    $evFiles = Save-ScenarioEvidence -EvidenceDir $evDir -BinaryPath $Context.BinaryPath -RunStartUtc $Context.RunStartUtc -DataFolder $Context.DataFolder
    return New-ScenarioResult -Id $id -Title $title -FM 'FM-011' -Status $status -Expectation $exp -Observed $obs -Evidence $evFiles
}

function Invoke-ScenarioR05Group {
    param($Context)
    $id5 = 'R05'
    $id5b = 'R05b'
    $evDir = Join-Path $Context.EvidenceRoot $id5
    $exp5 = Get-ExpectationForScenario -Id $id5 -Expectations $Context.Expectations
    $exp5b = Get-ExpectationForScenario -Id $id5b -Expectations $Context.Expectations

    $results = @()
    try {
        [void](Invoke-LoggedCommand -FilePath 'sc.exe' -ArgumentList @('stop', 'UnravisBlackbox') -EvidenceDir $evDir -Label 'sc-stop')
        $waitStopped = Wait-Until -TimeoutSeconds 30 -PollSeconds 2 -Condition {
            $s = Get-Service -Name 'UnravisBlackbox' -ErrorAction SilentlyContinue
            if ($s -and $s.Status -eq 'Stopped') { return $true }
            return $false
        }

        # Bounded poll for 15 s to confirm nothing restarts it after a clean sc stop.
        $restarted = Wait-Until -TimeoutSeconds 15 -PollSeconds 3 -Condition {
            $s = Get-Service -Name 'UnravisBlackbox' -ErrorAction SilentlyContinue
            if ($s -and $s.Status -eq 'Running') { return $true }
            return $false
        }

        $statusText = Invoke-LoggedCommand -FilePath $Context.BinaryPath -ArgumentList @('status') -EvidenceDir $evDir -Label 'status-while-stopped'
        $hasStoppedWord = $statusText.Combined -match '(?i)\bstopped\b'
        $hasStartHint = $statusText.Combined -match '(?i)\bstart\b'
        $r05bStatus = if ($hasStoppedWord -and $hasStartHint) { 'pass' } else { 'fail' }
        $r05bObs = "stoppedWord=$hasStoppedWord; startHint=$hasStartHint; autoRestarted=$($restarted.Success)"

        $startRes = Invoke-LoggedCommand -FilePath $Context.BinaryPath -ArgumentList @('start') -EvidenceDir $evDir -Label 'bb-start'
        $waitRun = Wait-Until -TimeoutSeconds 30 -PollSeconds 2 -Condition {
            $s = Get-Service -Name 'UnravisBlackbox' -ErrorAction SilentlyContinue
            if ($s -and $s.Status -eq 'Running') { return $true }
            return $false
        }
        $r05Ok = $waitStopped.Success -and (-not $restarted.Success) -and ($startRes.ExitCode -eq 0) -and $waitRun.Success
        $r05Status = if ($r05Ok) { 'pass' } else { 'fail' }
        $r05Obs = "stoppedIn=$($waitStopped.ElapsedSeconds)s; autoRestarted=$($restarted.Success); startExit=$($startRes.ExitCode); backRunning=$($waitRun.Success)"

        $evFiles = Save-ScenarioEvidence -EvidenceDir $evDir -BinaryPath $Context.BinaryPath -RunStartUtc $Context.RunStartUtc -DataFolder $Context.DataFolder
        $results += New-ScenarioResult -Id $id5 -Title 'Clean stop (sc stop) stays stopped, then start recovers' -FM 'FM-013' -Status $r05Status -Expectation $exp5 -Observed $r05Obs -Evidence $evFiles
        $results += New-ScenarioResult -Id $id5b -Title 'Stopped-without-marker status includes stopped and start hint' -FM 'FM-013' -Status $r05bStatus -Expectation $exp5b -Observed $r05bObs -Evidence $evFiles
        return $results
    } finally {
        $s = Get-Service -Name 'UnravisBlackbox' -ErrorAction SilentlyContinue
        if ($s -and $s.Status -ne 'Running') {
            $fix = Invoke-LoggedCommand -FilePath $Context.BinaryPath -ArgumentList @('start') -EvidenceDir $evDir -Label 'cleanup-start'
            if ($fix.ExitCode -ne 0) {
                throw "[CleanupFailed] R05 cleanup could not restart UnravisBlackbox: $($fix.Combined)"
            }
        }
    }
}

function Invoke-ScenarioR06 {
    param($Context)
    $id = 'R06'
    $title = 'Disabled service start gives plain reason and fix'
    $evDir = Join-Path $Context.EvidenceRoot $id
    $exp = Get-ExpectationForScenario -Id $id -Expectations $Context.Expectations

    try {
        [void](Invoke-LoggedCommand -FilePath 'sc.exe' -ArgumentList @('stop', 'UnravisBlackbox') -EvidenceDir $evDir -Label 'sc-stop')
        [void](Wait-Until -TimeoutSeconds 30 -PollSeconds 2 -Condition {
            $s = Get-Service -Name 'UnravisBlackbox' -ErrorAction SilentlyContinue
            if ($s -and $s.Status -eq 'Stopped') { return $true }
            return $false
        })
        [void](Invoke-LoggedCommand -FilePath 'sc.exe' -ArgumentList @('config', 'UnravisBlackbox', 'start=', 'disabled') -EvidenceDir $evDir -Label 'sc-disable')

        $startRes = Invoke-LoggedCommand -FilePath $Context.BinaryPath -ArgumentList @('start') -EvidenceDir $evDir -Label 'start-while-disabled'
        $mentionsDisabled = $startRes.Combined -match '(?i)disabled'
        $status = if ($startRes.ExitCode -ne 0 -and $mentionsDisabled) { 'pass' } else { 'fail' }
        $obs = "exit=$($startRes.ExitCode); mentionsDisabled=$mentionsDisabled; msg=$($startRes.Combined -replace '\r?\n', ' ')"

        $evFiles = Save-ScenarioEvidence -EvidenceDir $evDir -BinaryPath $Context.BinaryPath -RunStartUtc $Context.RunStartUtc -DataFolder $Context.DataFolder
        return New-ScenarioResult -Id $id -Title $title -FM 'FM-014' -Status $status -Expectation $exp -Observed $obs -Evidence $evFiles
    } finally {
        $cfgFix = Invoke-LoggedCommand -FilePath 'sc.exe' -ArgumentList @('config', 'UnravisBlackbox', 'start=', 'auto') -EvidenceDir $evDir -Label 'cleanup-enable'
        $stFix = Invoke-LoggedCommand -FilePath $Context.BinaryPath -ArgumentList @('start') -EvidenceDir $evDir -Label 'cleanup-start'
        if ($cfgFix.ExitCode -ne 0 -or $stFix.ExitCode -ne 0) {
            throw "[CleanupFailed] R06 cleanup failed to restore auto-start and Running state."
        }
    }
}

function Invoke-ScenarioR07 {
    param($Context)
    $id = 'R07'
    $title = 'sc delete while running, then status names missing service and install'
    $evDir = Join-Path $Context.EvidenceRoot $id
    $exp = Get-ExpectationForScenario -Id $id -Expectations $Context.Expectations

    try {
        # Ensure service is installed and running before deleting it via sc.exe.
        $svc = Get-Service -Name 'UnravisBlackbox' -ErrorAction SilentlyContinue
        if (-not $svc) {
            $port = Get-FreeLocalPort
            $inst = Invoke-LoggedCommand -FilePath $Context.BinaryPath -ArgumentList @('install', '--name', 'reliability', '--folder', $Context.DataFolder, '--port', "$port") -EvidenceDir $evDir -Label 'reinstall-for-r07'
            if ($inst.ExitCode -ne 0) {
                throw "[CleanupFailed] R07 could not reinstall UnravisBlackbox before sc delete: $($inst.Combined)"
            }
        }

        [void](Invoke-LoggedCommand -FilePath 'sc.exe' -ArgumentList @('delete', 'UnravisBlackbox') -EvidenceDir $evDir -Label 'sc-delete')
        $stRes = Invoke-LoggedCommand -FilePath $Context.BinaryPath -ArgumentList @('status', '--folder', $Context.DataFolder) -EvidenceDir $evDir -Label 'status-after-delete'
        $namesMissing = $stRes.Combined -match '(?i)not[- ]installed|missing'
        $saysInstall = $stRes.Combined -match '(?i)\binstall\b'
        $status = if ($namesMissing -and $saysInstall) { 'pass' } else { 'fail' }
        $obs = "namesMissing=$namesMissing; saysInstall=$saysInstall; status=$($stRes.Combined -replace '\r?\n', ' ')"

        $evFiles = Save-ScenarioEvidence -EvidenceDir $evDir -BinaryPath $Context.BinaryPath -RunStartUtc $Context.RunStartUtc -DataFolder $Context.DataFolder
        return New-ScenarioResult -Id $id -Title $title -FM 'FM-014' -Status $status -Expectation $exp -Observed $obs -Evidence $evFiles
    } finally {
        # Best-effort stop of any lingering service process after sc delete.
        $svcPid = Get-ServicePid -ServiceName 'UnravisBlackbox'
        if ($svcPid -gt 0) {
            [void](Invoke-LoggedCommand -FilePath 'taskkill.exe' -ArgumentList @('/F', '/PID', "$svcPid") -EvidenceDir $evDir -Label 'cleanup-kill-pid')
        }
    }
}
