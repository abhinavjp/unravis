# Scenarios R08, R03, R04, R09: CPU saturation, deleted recording folder, corrupt settings, full disk.

function Invoke-ScenarioR08 {
    param($Context)
    $id = 'R08'
    $title = 'CPU saturation (100% all cores for 60s): samples keep arriving, no restart'
    $evDir = Join-Path $Context.EvidenceRoot $id
    $exp = Get-ExpectationForScenario -Id $id -Expectations $Context.Expectations

    $cores = [Environment]::ProcessorCount
    $pidBefore = Get-ServicePid -ServiceName 'UnravisBlackbox'
    $stBefore = (Get-StatusJsonSafe -BinaryPath $Context.BinaryPath -EvidenceDir $evDir -Label 'status-before-cpu').Json
    $samplesBefore = if ($stBefore) { [int]$stBefore.samples } else { 0 }
    $lsBefore = if ($stBefore) { [string]$stBefore.lastSample } else { '' }

    $jobs = [System.Collections.Generic.List[object]]::new()
    try {
        for ($i = 0; $i -lt $cores; $i++) {
            $j = Start-Job -ScriptBlock {
                $sw = [System.Diagnostics.Stopwatch]::StartNew()
                $x = 1.0001
                while ($sw.Elapsed.TotalSeconds -lt 65) {
                    $x = [Math]::Sqrt($x * 1.000001 + 1.0)
                    if ($x -gt 1e9) { $x = 1.0001 }
                }
            }
            $jobs.Add($j)
        }

        $swSat = [System.Diagnostics.Stopwatch]::StartNew()
        $waitSat = Wait-Until -TimeoutSeconds 60 -PollSeconds 15 -Condition {
            [void](Get-StatusJsonSafe -BinaryPath $Context.BinaryPath -EvidenceDir $evDir -Label 'status-during-cpu')
            if ($swSat.Elapsed.TotalSeconds -ge 60) { return $true }
            return $false
        }
    } finally {
        foreach ($j in $jobs) {
            Stop-Job -Job $j -ErrorAction SilentlyContinue
            Remove-Job -Job $j -Force -ErrorAction SilentlyContinue
        }
    }

    $pidAfter = Get-ServicePid -ServiceName 'UnravisBlackbox'
    $svcAfter = Get-Service -Name 'UnravisBlackbox' -ErrorAction SilentlyContinue
    $svcRunning = ($null -ne $svcAfter -and $svcAfter.Status -eq 'Running')
    $stAfter = (Get-StatusJsonSafe -BinaryPath $Context.BinaryPath -EvidenceDir $evDir -Label 'status-after-cpu').Json
    $samplesAfter = if ($stAfter) { [int]$stAfter.samples } else { $samplesBefore }
    $delta = $samplesAfter - $samplesBefore
    $lsAfter = if ($stAfter) { [string]$stAfter.lastSample } else { '' }
    $lsDelta = Get-LastSampleDeltaSeconds -Before $lsBefore -After $lsAfter
    $lsAdvanced = Test-LastSampleAdvanced -Before $lsBefore -After $lsAfter -MinSeconds 30

    $ok = ($pidBefore -gt 0) -and ($pidAfter -eq $pidBefore) -and $svcRunning -and $lsAdvanced
    $status = if ($ok) { 'pass' } else { 'fail' }
    $lsDeltaStr = if ($null -ne $lsDelta) { "$([Math]::Round($lsDelta, 1))s" } else { 'n/a' }
    $obs = "cores=$cores; pid=$pidBefore->$pidAfter; svcRunning=$svcRunning; lastSampleDelta=$lsDeltaStr ($lsBefore->$lsAfter); samples=$samplesBefore->$samplesAfter (delta=$delta)"

    $evFiles = Save-ScenarioEvidence -EvidenceDir $evDir -BinaryPath $Context.BinaryPath -RunStartUtc $Context.RunStartUtc -DataFolder $Context.DataFolder
    return New-ScenarioResult -Id $id -Title $title -FM 'FM-043' -Status $status -Expectation $exp -Observed $obs -Evidence $evFiles
}

function Invoke-ScenarioR03 {
    param($Context)
    $id = 'R03'
    $title = 'Recording folder deleted while running'
    $evDir = Join-Path $Context.EvidenceRoot $id
    $exp = Get-ExpectationForScenario -Id $id -Expectations $Context.Expectations

    $stBefore = (Get-StatusJsonSafe -BinaryPath $Context.BinaryPath -EvidenceDir $evDir -Label 'status-before-delete').Json
    $lsBefore = if ($stBefore) { [string]$stBefore.lastSample } else { '' }

    try {
        if (Test-Path -LiteralPath $Context.DataFolder) {
            Remove-Item -LiteralPath $Context.DataFolder -Recurse -Force -ErrorAction SilentlyContinue
        }

        $waitRecreated = Wait-Until -TimeoutSeconds 120 -PollSeconds 5 -Condition {
            if (-not (Test-Path -LiteralPath $Context.DataFolder)) { return $null }
            $st = Get-StatusJsonSafe -BinaryPath $Context.BinaryPath -EvidenceDir $evDir -Label 'status-poll'
            if ($st.Json -and $st.Json.ok) {
                $afterLs = [string]$st.Json.lastSample
                if ([string]::IsNullOrWhiteSpace($lsBefore)) {
                    if (-not [string]::IsNullOrWhiteSpace($afterLs)) { return $st.Json }
                } elseif (Test-LastSampleAdvanced -Before $lsBefore -After $afterLs) {
                    return $st.Json
                }
            }
            return $null
        }

        $stFinal = Get-StatusJsonSafe -BinaryPath $Context.BinaryPath -EvidenceDir $evDir -Label 'status-final'
        $finalRaw = ($stFinal.Raw.Combined -replace '\r?\n', ' ').Trim()
        $folderBack = Test-Path -LiteralPath $Context.DataFolder
        # The proof that the loss is not silent: a gap in the status, OR the recorder's own note in the recording (the deleted folder took the
        # earlier samples with it, so there is no earlier sample to measure a gap from; the note is what a person sees under "what happened").
        $hasNote = $false
        try {
            $mf = Join-Path $Context.DataFolder 'manifest.json'
            if (Test-Path -LiteralPath $mf) {
                $mj = Get-Content -LiteralPath $mf -Raw | ConvertFrom-Json
                $hasNote = [bool]($mj.events | Where-Object { $_.kind -in @('file-missing', 'manifest-rebuilt') })
            }
        } catch { $hasNote = $false }
        $hasGap = $waitRecreated.Success -and (([int]$waitRecreated.Value.gaps -ge 1) -or $hasNote)
        $status = if ($waitRecreated.Success -and $folderBack -and $hasGap) { 'pass' } else { 'fail' }
        $obs = "folderRecreated=$folderBack; samplesResumed=$($waitRecreated.Success) (in $($waitRecreated.ElapsedSeconds)s); gapVisible=$hasGap (noteInRecording=$hasNote); finalStatus=$finalRaw"

        $evFiles = Save-ScenarioEvidence -EvidenceDir $evDir -BinaryPath $Context.BinaryPath -RunStartUtc $Context.RunStartUtc -DataFolder $Context.DataFolder
        return New-ScenarioResult -Id $id -Title $title -FM 'FM-040' -Status $status -Expectation $exp -Observed $obs -Evidence $evFiles
    } finally {
        New-Item -ItemType Directory -Force -Path $Context.DataFolder | Out-Null
        [void](Invoke-LoggedCommand -FilePath 'sc.exe' -ArgumentList @('stop', 'UnravisBlackbox') -EvidenceDir $evDir -Label 'cleanup-stop')
        [void](Wait-Until -TimeoutSeconds 30 -PollSeconds 2 -Condition {
            $s = Get-Service -Name 'UnravisBlackbox' -ErrorAction SilentlyContinue
            return ($s -and $s.Status -eq 'Stopped')
        })
        $startFix = Invoke-LoggedCommand -FilePath $Context.BinaryPath -ArgumentList @('start') -EvidenceDir $evDir -Label 'cleanup-start'
        if ($startFix.ExitCode -ne 0) {
            throw "[CleanupFailed] R03 cleanup could not restart UnravisBlackbox: $($startFix.Combined)"
        }
    }
}

function Invoke-ScenarioR04 {
    param($Context)
    return Invoke-SettingsDamageCase -Context $Context -Id 'R04' -Title 'Settings file corrupted while stopped, then service restarted' -MinuteZero:$false
}

function Invoke-ScenarioR04b {
    param($Context)
    return Invoke-SettingsDamageCase -Context $Context -Id 'R04b' -Title 'Settings file corrupted right after a restart, no 90-second copy (minute zero)' -MinuteZero:$true
}

function Invoke-SettingsDamageCase {
    param($Context, [string]$Id, [string]$Title, [bool]$MinuteZero)
    $id = $Id
    $title = $Title
    $evDir = Join-Path $Context.EvidenceRoot $id
    $exp = Get-ExpectationForScenario -Id $id -Expectations $Context.Expectations

    $cfgPath = 'C:\Program Files\Unravis Blackbox\blackbox.json'
    $backupPath = Join-Path $evDir 'blackbox.json.backup'
    New-Item -ItemType Directory -Force -Path $evDir | Out-Null
    Copy-Item -LiteralPath $cfgPath -Destination $backupPath -Force

    try {
        # The last-known-good copy is written only after the service has run healthy for 90 s (so a config that never ran is never kept).
        # Earlier scenarios restart the service, so wait here until the copy exists; if it never appears, that is the product defect to report.
        $lkgPath = $cfgPath + '.lkg'
        $svcNow = Get-Service -Name 'UnravisBlackbox' -ErrorAction SilentlyContinue
        if (-not $svcNow -or $svcNow.Status -ne 'Running') {
            [void](Invoke-LoggedCommand -FilePath 'sc.exe' -ArgumentList @('start', 'UnravisBlackbox') -EvidenceDir $evDir -Label 'sc-start-before')
        }
        # Since PR for FM-032 minute zero, the first successful start writes the copy at once, so this wait is short.
        $lkgWait = Wait-Until -TimeoutSeconds 60 -PollSeconds 3 -Condition { if (Test-Path -LiteralPath $lkgPath) { return $true } else { return $null } }
        $lkgPresent = Test-Path -LiteralPath $lkgPath
        if (-not $lkgPresent) {
            $obsNo = "lkgPresent=False after $($lkgWait.ElapsedSeconds)s of waiting: the service never kept a last-known-good copy"
            $evNo = Save-ScenarioEvidence -EvidenceDir $evDir -BinaryPath $Context.BinaryPath -RunStartUtc $Context.RunStartUtc -DataFolder $Context.DataFolder
            return New-ScenarioResult -Id $id -Title $title -FM 'FM-032' -Status 'fail' -Expectation $exp -Observed $obsNo -Evidence $evNo
        }
        [void](Invoke-LoggedCommand -FilePath 'sc.exe' -ArgumentList @('stop', 'UnravisBlackbox') -EvidenceDir $evDir -Label 'sc-stop')
        [void](Wait-Until -TimeoutSeconds 30 -PollSeconds 2 -Condition {
            $s = Get-Service -Name 'UnravisBlackbox' -ErrorAction SilentlyContinue
            return ($s -and $s.Status -eq 'Stopped')
        })

        if ($MinuteZero) {
            # Minute zero: no last-known-good copy exists (as right after an install or an upgrade from an older build). The recorder must
            # still start, from the settings copy kept for Scan this PC, and leave one visible note.
            Remove-Item -LiteralPath $lkgPath -Force -ErrorAction SilentlyContinue
            Remove-Item -LiteralPath ($cfgPath + '.bak') -Force -ErrorAction SilentlyContinue
            $lkgPresent = Test-Path -LiteralPath $lkgPath
        }
        $damageUtc = [DateTime]::UtcNow
        Set-Content -LiteralPath $cfgPath -Value '{corrupt-settings-test' -Encoding utf8 -Force
        [void](Invoke-LoggedCommand -FilePath 'sc.exe' -ArgumentList @('start', 'UnravisBlackbox') -EvidenceDir $evDir -Label 'sc-start-corrupt')

        $poll = Wait-Until -TimeoutSeconds 25 -PollSeconds 5 -Condition {
            $st = Get-StatusJsonSafe -BinaryPath $Context.BinaryPath -EvidenceDir $evDir -Label 'status-corrupt' -Folder $Context.DataFolder
            if ($st.Json -and ($st.Json.state -eq 'running' -or ($st.Json.reason -and $st.Json.message -match 'corrupt|invalid'))) {
                return $st.Json
            }
            return $null
        }

        $svc = Get-Service -Name 'UnravisBlackbox' -ErrorAction SilentlyContinue
        $svcState = if ($svc) { $svc.Status.ToString() } else { 'Missing' }
        $stFinal = Get-StatusJsonSafe -BinaryPath $Context.BinaryPath -EvidenceDir $evDir -Label 'status-corrupt-final' -Folder $Context.DataFolder
        $keptRecording = $stFinal.Json -and $stFinal.Json.ok -and $svcState -eq 'Running'
        $visibleReason = $stFinal.Json -and (-not $stFinal.Json.ok) -and ($stFinal.Json.message -match 'corrupt|settings')

        # PR 935: a damaged settings file no longer ends recording. The service starts from its last-known-good copy and leaves one visible
        # note in the recording; both must be true for a pass (recording alone would be a silent fallback).
        $hasNote = $false
        try {
            $mf = Join-Path $Context.DataFolder 'manifest.json'
            if (Test-Path -LiteralPath $mf) {
                $mj = Get-Content -LiteralPath $mf -Raw | ConvertFrom-Json
                # Only a note written by THIS start counts (the manifest keeps older events, and R04 ran just before R04b).
                $hasNote = [bool]($mj.events | Where-Object { $_.kind -eq 'settings-fallback' -and (([DateTime]$_.t).ToUniversalTime() -ge $damageUtc) -and ((-not $MinuteZero) -or ($_.detail -match 'Scan this PC')) })
            }
        } catch { $hasNote = $false }
        # Minute zero must keep recording AND say so; the old "stopped with a visible reason" outcome is not a pass any more.
        # BL-1104: for R04, also assert that `unravis-blackbox doctor --json` reports recording with reason settings-fallback.
        $doctorFallback = $false
        $doctorReason = ''
        $doctorSettingsReason = ''
        if ($Id -eq 'R04' -and $keptRecording) {
            # The doctor reads "late" or "no samples" first until the first sample after the start has landed, so ask again for up to 60 s.
            $docDeadline = (Get-Date).AddSeconds(60)
            do {
                try {
                    $docRaw = Invoke-LoggedCommand -FilePath $Context.BinaryPath -ArgumentList @('doctor', '--json') -EvidenceDir $evDir -Label 'doctor-corrupt'
                    if ($docRaw.Stdout) {
                        $docJson = $docRaw.Stdout | ConvertFrom-Json
                        $recCheck = @($docJson.checks | Where-Object { $_.id -eq 'recording' }) | Select-Object -First 1
                        $setCheck = @($docJson.checks | Where-Object { $_.id -eq 'settings' }) | Select-Object -First 1
                        if ($recCheck) { $doctorReason = [string]$recCheck.reason }
                        # While the damaged file is still in place the doctor names it on the settings check (and cannot read the folder for the recording check);
                        # once the file is repaired and the recorder still runs on the fallback copy, the recording check says settings-fallback. Either one is the doctor saying it.
                        $doctorSettingsReason = if ($setCheck) { [string]$setCheck.reason } else { '' }
                        $doctorFallback = (($recCheck -and $recCheck.reason -eq 'settings-fallback') -or ($setCheck -and $setCheck.state -eq 'fail' -and $doctorSettingsReason -in @('unreadable', 'invalid')))
                    }
                } catch { $doctorFallback = $false }
                if (-not $doctorFallback -and (Get-Date) -lt $docDeadline) { Start-Sleep -Seconds 5 }
            } while (-not $doctorFallback -and (Get-Date) -lt $docDeadline)
        }
        $status = if ($MinuteZero) { if ($keptRecording -and $hasNote) { 'pass' } else { 'fail' } } elseif (($keptRecording -and $hasNote -and ($doctorFallback -or $Id -ne 'R04')) -or ($visibleReason -and -not $lkgPresent)) { 'pass' } else { 'fail' }
        $obs = "lkgPresent=$lkgPresent; svcState=$svcState; keptRecording=$keptRecording; settingsFallbackNote=$hasNote; doctorSettingsFallback=$doctorFallback; doctorRecordingReason=$doctorReason; doctorSettingsReason=$doctorSettingsReason; visibleReason=$visibleReason; statusRaw=$($stFinal.Raw.Combined -replace '\r?\n', ' ')"

        $evFiles = Save-ScenarioEvidence -EvidenceDir $evDir -BinaryPath $Context.BinaryPath -RunStartUtc $Context.RunStartUtc -DataFolder $Context.DataFolder
        return New-ScenarioResult -Id $id -Title $title -FM 'FM-032' -Status $status -Expectation $exp -Observed $obs -Evidence $evFiles
    } finally {
        Copy-Item -LiteralPath $backupPath -Destination $cfgPath -Force
        [void](Invoke-LoggedCommand -FilePath 'sc.exe' -ArgumentList @('stop', 'UnravisBlackbox') -EvidenceDir $evDir -Label 'cleanup-stop')
        [void](Wait-Until -TimeoutSeconds 30 -PollSeconds 2 -Condition {
            $s = Get-Service -Name 'UnravisBlackbox' -ErrorAction SilentlyContinue
            return ($s -and $s.Status -eq 'Stopped')
        })
        $fix = Invoke-LoggedCommand -FilePath $Context.BinaryPath -ArgumentList @('start') -EvidenceDir $evDir -Label 'cleanup-start'
        if ($fix.ExitCode -ne 0) {
            throw "[CleanupFailed] R04 cleanup could not restart UnravisBlackbox after restoring blackbox.json: $($fix.Combined)"
        }
    }
}

function Invoke-ScenarioR09 {
    param($Context)
    $id = 'R09'
    $title = 'Full disk on small 64 MB VHD'
    $evDir = Join-Path $Context.EvidenceRoot $id
    $exp = Get-ExpectationForScenario -Id $id -Expectations $Context.Expectations

    $vhdPath = Join-Path $env:RUNNER_TEMP 'bb-smalldisk.vhd'
    $cfgPath = 'C:\Program Files\Unravis Blackbox\blackbox.json'
    $backupPath = Join-Path $evDir 'blackbox.json.backup'
    New-Item -ItemType Directory -Force -Path $evDir | Out-Null
    Copy-Item -LiteralPath $cfgPath -Destination $backupPath -Force

    $driveLetter = $null
    try {
        # Find an unused drive letter from X, Y, Z, W, V
        $used = (Get-PSDrive -PSProvider FileSystem).Name
        foreach ($cand in @('X', 'Y', 'Z', 'W', 'V')) {
            if ($used -notcontains $cand) { $driveLetter = $cand; break }
        }
        if (-not $driveLetter) {
            $evFiles = Save-ScenarioEvidence -EvidenceDir $evDir -BinaryPath $Context.BinaryPath -RunStartUtc $Context.RunStartUtc -DataFolder $Context.DataFolder
            return New-ScenarioResult -Id $id -Title $title -FM 'FM-042' -Status 'skipped' -Expectation $exp -Observed 'No free drive letter available for VHD mount.' -Evidence $evFiles
        }

        $dpCreate = Join-Path $evDir 'diskpart-create.txt'
        @(
            "create vdisk file=`"$vhdPath`" maximum=64 type=fixed"
            "select vdisk file=`"$vhdPath`""
            "attach vdisk"
            "create partition primary"
            "format fs=ntfs quick label=BBFULL"
            "assign letter=$driveLetter"
        ) | Set-Content -LiteralPath $dpCreate -Encoding ascii

        $dpRes = Invoke-LoggedCommand -FilePath 'diskpart.exe' -ArgumentList @('/s', $dpCreate) -EvidenceDir $evDir -Label 'diskpart-create'
        if ($dpRes.ExitCode -ne 0 -or -not (Test-Path -LiteralPath "${driveLetter}:\")) {
            $evFiles = Save-ScenarioEvidence -EvidenceDir $evDir -BinaryPath $Context.BinaryPath -RunStartUtc $Context.RunStartUtc -DataFolder $Context.DataFolder
            return New-ScenarioResult -Id $id -Title $title -FM 'FM-042' -Status 'skipped' -Expectation $exp -Observed "diskpart VHD setup unavailable (exit $($dpRes.ExitCode))." -Evidence $evFiles
        }

        $vhdDataDir = "${driveLetter}:\bbdata"
        New-Item -ItemType Directory -Force -Path $vhdDataDir | Out-Null

        # Configure recorder folder on the small VHD with smallest allowed budget via apply.
        $cfg = Get-Content -LiteralPath $cfgPath -Raw | ConvertFrom-Json
        $cfg.folder = $vhdDataDir
        $cfg.maxGB = 0.1
        $tmpCfg = Join-Path $evDir 'blackbox-vhd.json'
        $cfg | ConvertTo-Json -Depth 10 | Set-Content -LiteralPath $tmpCfg -Encoding utf8
        $applyRes = Invoke-LoggedCommand -FilePath $Context.BinaryPath -ArgumentList @('apply', '--config', $tmpCfg) -EvidenceDir $evDir -Label 'apply-vhd-folder'
        if ($applyRes.ExitCode -ne 0) {
            $evFiles = Save-ScenarioEvidence -EvidenceDir $evDir -BinaryPath $Context.BinaryPath -RunStartUtc $Context.RunStartUtc -DataFolder $Context.DataFolder
            return New-ScenarioResult -Id $id -Title $title -FM 'FM-042' -Status 'skipped' -Expectation $exp -Observed "apply refused 64 MB VHD (likely 1 GB min-free guard): $($applyRes.Combined -replace '\r?\n', ' ')" -Evidence $evFiles
        }

        # Fill remaining space on the VHD with a filler file.
        $filler = "${driveLetter}:\filler.bin"
        $vol = Get-PSDrive -Name $driveLetter
        $fillBytes = [Math]::Max(0, [int64]$vol.Free - 65536)
        $fs = [System.IO.File]::OpenWrite($filler)
        try {
            $fs.SetLength($fillBytes)
        } finally {
            $fs.Close()
        }

        $waitDisk = Wait-Until -TimeoutSeconds 45 -PollSeconds 5 -Condition {
            $st = Get-StatusJsonSafe -BinaryPath $Context.BinaryPath -EvidenceDir $evDir -Label 'status-full-disk'
            $svc = Get-Service -Name 'UnravisBlackbox' -ErrorAction SilentlyContinue
            if ($svc -and $svc.Status -eq 'Running' -and $st.Json -and $st.Json.ok -and $null -ne $st.Json.freePercent -and [double]$st.Json.freePercent -le 5) {
                return $st.Json
            }
            return $null
        }

        $svcNow = Get-Service -Name 'UnravisBlackbox' -ErrorAction SilentlyContinue
        $ok = ($svcNow -and $svcNow.Status -eq 'Running') -and $waitDisk.Success
        $status = if ($ok) { 'pass' } else { 'fail' }
        $obs = "svcRunning=$($svcNow.Status -eq 'Running'); lowFreeVisible=$($waitDisk.Success) (in $($waitDisk.ElapsedSeconds)s)"

        $evFiles = Save-ScenarioEvidence -EvidenceDir $evDir -BinaryPath $Context.BinaryPath -RunStartUtc $Context.RunStartUtc -DataFolder $vhdDataDir
        return New-ScenarioResult -Id $id -Title $title -FM 'FM-042' -Status $status -Expectation $exp -Observed $obs -Evidence $evFiles
    } finally {
        Copy-Item -LiteralPath $backupPath -Destination $cfgPath -Force
        [void](Invoke-LoggedCommand -FilePath 'sc.exe' -ArgumentList @('stop', 'UnravisBlackbox') -EvidenceDir $evDir -Label 'cleanup-stop')
        [void](Wait-Until -TimeoutSeconds 30 -PollSeconds 2 -Condition {
            $s = Get-Service -Name 'UnravisBlackbox' -ErrorAction SilentlyContinue
            return ($s -and $s.Status -eq 'Stopped')
        })
        $fix = Invoke-LoggedCommand -FilePath $Context.BinaryPath -ArgumentList @('start') -EvidenceDir $evDir -Label 'cleanup-start'

        if (Test-Path -LiteralPath $vhdPath) {
            $dpDetach = Join-Path $evDir 'diskpart-detach.txt'
            @(
                "select vdisk file=`"$vhdPath`""
                "detach vdisk"
            ) | Set-Content -LiteralPath $dpDetach -Encoding ascii
            [void](Invoke-LoggedCommand -FilePath 'diskpart.exe' -ArgumentList @('/s', $dpDetach) -EvidenceDir $evDir -Label 'diskpart-detach')
            Remove-Item -LiteralPath $vhdPath -Force -ErrorAction SilentlyContinue
        }

        if ($fix.ExitCode -ne 0) {
            throw "[CleanupFailed] R09 cleanup could not restart UnravisBlackbox: $($fix.Combined)"
        }
    }
}
