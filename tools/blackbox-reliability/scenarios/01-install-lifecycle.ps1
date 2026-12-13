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
        if ($st.Json -and $st.Json.ok -and -not [string]::IsNullOrWhiteSpace([string]$st.Json.lastSample)) { return $st.Json }
        return $null
    }

    $secondPoll = $null
    if ($firstPoll.Success) {
        $initialLastSample = [string]$firstPoll.Value.lastSample
        Start-Sleep -Seconds 20
        $secondPoll = Wait-Until -TimeoutSeconds 45 -PollSeconds 3 -Condition {
            $st = Get-StatusJsonSafe -BinaryPath $Context.BinaryPath -EvidenceDir $evDir -Label 'status-poll-2'
            if ($st.Json -and $st.Json.ok -and (Test-LastSampleAdvanced -Before $initialLastSample -After ([string]$st.Json.lastSample))) {
                return $st.Json
            }
            return $null
        }
    }

    $qfail = Invoke-LoggedCommand -FilePath 'sc.exe' -ArgumentList @('qfailure', 'UnravisBlackbox') -EvidenceDir $evDir -Label 'sc-qfailure'
    $qflag = Invoke-LoggedCommand -FilePath 'sc.exe' -ArgumentList @('qfailureflag', 'UnravisBlackbox') -EvidenceDir $evDir -Label 'sc-qfailureflag'
    $restartCheck = Test-QFailureRestarts -QFailureStdout $qfail.Stdout -ExpectedDelays @(5000, 15000, 60000)
    $hasFailureFlag = Test-FailureFlagTrue -QFailureFlagStdout $qflag.Stdout

    $ok = ($installRes.ExitCode -eq 0) -and $waitSvc.Success -and $firstPoll.Success -and ($null -ne $secondPoll -and $secondPoll.Success) -and $restartCheck.Ok -and $hasFailureFlag
    $status = if ($ok) { 'pass' } else { 'fail' }
    $ls1 = if ($firstPoll.Success) { [string]$firstPoll.Value.lastSample } else { 'none' }
    $ls2 = if ($secondPoll -and $secondPoll.Success) { [string]$secondPoll.Value.lastSample } else { $ls1 }
    $obs = "installExit=$($installRes.ExitCode); svcRunning=$($waitSvc.Success) ($($waitSvc.ElapsedSeconds)s); lastSample=$ls1->$ls2; restartActions=$($restartCheck.Count) ($($restartCheck.Delays -join '/')); failureFlag=$hasFailureFlag"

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
    $beforeLastSample = if ($before) { [string]$before.lastSample } else { '' }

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
            if ($st.Json -and $st.Json.ok -and (Test-LastSampleAdvanced -Before $beforeLastSample -After ([string]$st.Json.lastSample))) {
                return $st.Json
            }
            return $null
        }
    }

    $ok = ($killRes.ExitCode -eq 0) -and $waitBack.Success -and ($null -ne $waitSamples -and $waitSamples.Success)
    $status = if ($ok) { 'pass' } else { 'fail' }
    $newPidVal = if ($waitBack.Success) { $waitBack.Value } else { 0 }
    $afterLastSample = if ($waitSamples -and $waitSamples.Success) { [string]$waitSamples.Value.lastSample } else { $beforeLastSample }
    $obs = "oldPid=$oldPid; newPid=$newPidVal (in $($waitBack.ElapsedSeconds)s); lastSample=$beforeLastSample->$afterLastSample"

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
        $hasStartHint = $statusText.Combined -match '(?is)Next:.*\bstart\b'

        # BL-1103: status --json must carry stoppedAt/stoppedReason and a Next sentence naming the time,
        # and doctor --json must report host-service reason 'stopped' with facts.stoppedAt.
        $statusJson = (Get-StatusJsonSafe -BinaryPath $Context.BinaryPath -EvidenceDir $evDir -Label 'status-json-while-stopped').Json
        $stoppedAtParsed = [DateTime]::MinValue
        $hasStatusStoppedAt = ($null -ne $statusJson) -and [DateTime]::TryParse([string]$statusJson.stoppedAt, [ref]$stoppedAtParsed) -and (([DateTime]::UtcNow - $stoppedAtParsed.ToUniversalTime()).TotalMinutes -lt 10) -and (([DateTime]::UtcNow - $stoppedAtParsed.ToUniversalTime()).TotalMinutes -gt -1)
        $hasStatusStoppedReason = ($null -ne $statusJson) -and ([string]$statusJson.stoppedReason -eq 'stopped')
        $hasNextTime = ($null -ne $statusJson) -and ([string]$statusJson.next -match '\d{4}-\d{2}-\d{2} \d{2}:\d{2}')

        $doctorCmd = Invoke-LoggedCommand -FilePath $Context.BinaryPath -ArgumentList @('doctor', '--json') -EvidenceDir $evDir -Label 'doctor-while-stopped'
        $doctorReason = ''
        $doctorStoppedAt = ''
        if ($doctorCmd.Stdout) {
            try {
                $docObj = $doctorCmd.Stdout | ConvertFrom-Json -ErrorAction Stop
                $hostChk = $docObj.checks | Where-Object { $_.id -eq 'host-service' } | Select-Object -First 1
                if ($hostChk) {
                    $doctorReason = [string]$hostChk.reason
                    if ($hostChk.facts) {
                        $doctorStoppedAt = [string]$hostChk.facts.stoppedAt
                    }
                }
            } catch {
                $doctorReason = 'json-parse-error'
            }
        }
        $hasDoctorStopped = ($doctorReason -eq 'stopped') -and (-not [string]::IsNullOrWhiteSpace($doctorStoppedAt))

        # BL-1117: the quiet door (doctor --json --only host-service) answers with exactly that one check and the same reason.
        $onlyCmd = Invoke-LoggedCommand -FilePath $Context.BinaryPath -ArgumentList @('doctor', '--json', '--only', 'host-service') -EvidenceDir $evDir -Label 'doctor-only-while-stopped'
        $onlyOk = $false
        if ($onlyCmd.Stdout) {
            try {
                $onlyObj = $onlyCmd.Stdout | ConvertFrom-Json -ErrorAction Stop
                $onlyChecks = @($onlyObj.checks)
                $onlyOk = ($onlyChecks.Count -eq 1) -and ([string]$onlyChecks[0].id -eq 'host-service') -and ([string]$onlyChecks[0].reason -eq 'stopped')
            } catch {
                $onlyOk = $false
            }
        }

        $r05bOk = $hasStoppedWord -and $hasStartHint -and $hasStatusStoppedAt -and $hasStatusStoppedReason -and $hasNextTime -and $hasDoctorStopped -and $onlyOk
        $r05bStatus = if ($r05bOk) { 'pass' } else { 'fail' }
        $r05bObs = "stoppedWord=$hasStoppedWord; startHint=$hasStartHint; stoppedAt=$hasStatusStoppedAt; stoppedReason=$hasStatusStoppedReason; nextTime=$hasNextTime; doctorReason=$doctorReason; doctorOnlyOk=$onlyOk; doctorStoppedAt=$(-not [string]::IsNullOrWhiteSpace($doctorStoppedAt)); autoRestarted=$($restarted.Success)"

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

function Open-ServiceHandleHold {
    # FM-014: a service is only "marked for deletion" (not removed at once) while some program still holds an open handle to it,
    # the way services.msc or a monitoring tool does. Hold one read-only handle so the delete is delayed, like on a real PC.
    param([string]$Name)
    if (-not ('BbSvcHold' -as [type])) {
        Add-Type -TypeDefinition @'
using System;
using System.Runtime.InteropServices;
public static class BbSvcHold {
    [DllImport("advapi32.dll", SetLastError=true, CharSet=CharSet.Unicode)] static extern IntPtr OpenSCManagerW(string m, string d, uint a);
    [DllImport("advapi32.dll", SetLastError=true, CharSet=CharSet.Unicode)] static extern IntPtr OpenServiceW(IntPtr h, string n, uint a);
    [DllImport("advapi32.dll", SetLastError=true)] static extern bool CloseServiceHandle(IntPtr h);
    public static IntPtr[] Open(string name) {
        IntPtr m = OpenSCManagerW(null, null, 0x0001);
        if (m == IntPtr.Zero) return null;
        IntPtr s = OpenServiceW(m, name, 0x0001);
        if (s == IntPtr.Zero) { CloseServiceHandle(m); return null; }
        return new IntPtr[] { m, s };
    }
    public static void Close(IntPtr[] h) {
        if (h == null) return;
        CloseServiceHandle(h[1]);
        CloseServiceHandle(h[0]);
    }
}
'@
    }
    return [BbSvcHold]::Open($Name)
}

function Invoke-ScenarioR07 {
    param($Context)
    $id = 'R07'
    $id7b = 'R07b'
    $title = 'sc delete while running flags marked-for-delete (R07b), then after the process ends status names not-installed and says to install'
    $title7b = 'Delete-marked running service is flagged by status, doctor and sc qc 1072'
    $evDir = Join-Path $Context.EvidenceRoot $id
    $exp = Get-ExpectationForScenario -Id $id -Expectations $Context.Expectations
    $exp7b = Get-ExpectationForScenario -Id $id7b -Expectations $Context.Expectations
    $r07Folder = $Context.DataFolder + '-r07'
    $targetFolder = $Context.DataFolder
    $results = @()
    $holdHandle = $null

    try {
        # Ensure service is installed and running before deleting it via sc.exe.
        $svc = Get-Service -Name 'UnravisBlackbox' -ErrorAction SilentlyContinue
        if (-not $svc) {
            if (Test-Path -LiteralPath $r07Folder) {
                Remove-Item -LiteralPath $r07Folder -Recurse -Force -ErrorAction SilentlyContinue
            }
            New-Item -ItemType Directory -Force -Path $r07Folder | Out-Null
            $targetFolder = $r07Folder

            $port = Get-FreeLocalPort
            $inst = Invoke-LoggedCommand -FilePath $Context.BinaryPath -ArgumentList @('install', '--name', 'reliability', '--folder', $r07Folder, '--port', "$port") -EvidenceDir $evDir -Label 'reinstall-for-r07'
            if ($inst.ExitCode -ne 0) {
                $evFiles = Save-ScenarioEvidence -EvidenceDir $evDir -BinaryPath $Context.BinaryPath -RunStartUtc $Context.RunStartUtc -DataFolder $r07Folder
                $r07bSkip = New-ScenarioResult -Id $id7b -Title $title7b -FM 'FM-014' -Status 'skipped' -Expectation $exp7b -Observed 'Could not reinstall UnravisBlackbox before sc delete' -Evidence $evFiles
                $r07Skip = New-ScenarioResult -Id $id -Title $title -FM 'FM-014' -Status 'skipped' -Expectation $exp -Observed "Could not reinstall UnravisBlackbox before sc delete: $($inst.Combined -replace '\r?\n', ' ')" -Evidence $evFiles
                return @($r07bSkip, $r07Skip)
            }
        }

        $holdHandle = Open-ServiceHandleHold -Name 'UnravisBlackbox'
        [void](Invoke-LoggedCommand -FilePath 'sc.exe' -ArgumentList @('delete', 'UnravisBlackbox') -EvidenceDir $evDir -Label 'sc-delete')
        # FM-014: while the delete-marked service is still running, verify status, doctor --json, and sc qc 1072.
        $stMarked = Invoke-LoggedCommand -FilePath $Context.BinaryPath -ArgumentList @('status', '--folder', $targetFolder) -EvidenceDir $evDir -Label 'status-while-marked'
        $docMarked = Invoke-LoggedCommand -FilePath $Context.BinaryPath -ArgumentList @('doctor', '--json') -EvidenceDir $evDir -Label 'doctor-while-marked'
        $qcMarked = Invoke-LoggedCommand -FilePath 'sc.exe' -ArgumentList @('qc', 'UnravisBlackbox') -EvidenceDir $evDir -Label 'sc-qc-while-marked'

        $statusFlagsMarked = $stMarked.Combined -match '(?i)removing the recorder'
        $doctorHostReason = ''
        $doctorFlagsMarked = $false
        try {
            $docObj = $docMarked.Stdout | ConvertFrom-Json
            if ($docObj -and $docObj.checks) {
                $hostChk = $docObj.checks | Where-Object { $_.id -eq 'host-service' } | Select-Object -First 1
                if ($hostChk) {
                    $doctorHostReason = [string]$hostChk.reason
                    $doctorFlagsMarked = ($doctorHostReason -eq 'marked-for-delete')
                }
            }
        } catch {
            $doctorFlagsMarked = $false
        }
        # Windows shows a delete-marked running service in one of two ways: QueryServiceConfig fails with 1072, or (seen on the hosted run) it reads as a normal config whose start type is Disabled while the service is still running.
        $qcHas1072 = ($qcMarked.Combined -match 'FAILED 1072') -or ($qcMarked.Combined -match 'START_TYPE\s*:\s*4\s+DISABLED')
        [BbSvcHold]::Close($holdHandle)
        $holdHandle = $null
        $r07bStatus = if ($statusFlagsMarked -and $doctorFlagsMarked -and $qcHas1072) { 'pass' } else { 'fail' }
        $r07bObs = "statusFlagsMarked=$statusFlagsMarked; doctorHostReason=$doctorHostReason; doctorFlagsMarked=$doctorFlagsMarked; qcHas1072=$qcHas1072"

        $svcPid = Get-ServicePid -ServiceName 'UnravisBlackbox'
        if ($svcPid -gt 0) {
            [void](Invoke-LoggedCommand -FilePath 'taskkill.exe' -ArgumentList @('/F', '/PID', "$svcPid") -EvidenceDir $evDir -Label 'kill-marked-pid')
        }
        $waitGone = Wait-Until -TimeoutSeconds 30 -PollSeconds 1 -Condition {
            $null -eq (Get-Service -Name 'UnravisBlackbox' -ErrorAction SilentlyContinue)
        }
        if (-not $waitGone.Success) {
            $evFiles = Save-ScenarioEvidence -EvidenceDir $evDir -BinaryPath $Context.BinaryPath -RunStartUtc $Context.RunStartUtc -DataFolder $targetFolder
            $results += New-ScenarioResult -Id $id7b -Title $title7b -FM 'FM-014' -Status $r07bStatus -Expectation $exp7b -Observed $r07bObs -Evidence $evFiles
            $results += New-ScenarioResult -Id $id -Title $title -FM 'FM-014' -Status 'fail' -Expectation $exp -Observed "Service UnravisBlackbox did not disappear within 30s after sc delete and taskkill (pid=$svcPid)." -Evidence $evFiles
            return $results
        }

        $stRes = Invoke-LoggedCommand -FilePath $Context.BinaryPath -ArgumentList @('status', '--folder', $targetFolder) -EvidenceDir $evDir -Label 'status-after-delete'
        $namesNotInstalled = $stRes.Combined -match '(?i)not-installed'
        $saysInstall = $stRes.Combined -match '(?i)\binstall\b'
        $status = if ($namesNotInstalled -and $saysInstall) { 'pass' } else { 'fail' }
        $obs = "namesNotInstalled=$namesNotInstalled; saysInstall=$saysInstall; goneIn=$($waitGone.ElapsedSeconds)s; status=$($stRes.Combined -replace '\r?\n', ' ')"

        $evFiles = Save-ScenarioEvidence -EvidenceDir $evDir -BinaryPath $Context.BinaryPath -RunStartUtc $Context.RunStartUtc -DataFolder $targetFolder
        $results += New-ScenarioResult -Id $id7b -Title $title7b -FM 'FM-014' -Status $r07bStatus -Expectation $exp7b -Observed $r07bObs -Evidence $evFiles
        $results += New-ScenarioResult -Id $id -Title $title -FM 'FM-014' -Status $status -Expectation $exp -Observed $obs -Evidence $evFiles
        return $results
    } finally {
        if ($null -ne $holdHandle) { [BbSvcHold]::Close($holdHandle) }
        # Best-effort stop of any lingering service process after sc delete, then remove the temporary R07 folder.
        $svcPid = Get-ServicePid -ServiceName 'UnravisBlackbox'
        if ($svcPid -gt 0) {
            [void](Invoke-LoggedCommand -FilePath 'taskkill.exe' -ArgumentList @('/F', '/PID', "$svcPid") -EvidenceDir $evDir -Label 'cleanup-kill-pid')
        }
        if (Test-Path -LiteralPath $r07Folder) {
            Remove-Item -LiteralPath $r07Folder -Recurse -Force -ErrorAction SilentlyContinue
        }
    }
}
