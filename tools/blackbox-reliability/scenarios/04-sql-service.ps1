# Scenarios R14, R12, R13, R11, R15, R16, R17: SQL service install, permissions, enable, and host remove.

function Invoke-ScenarioR14 {
    param($Context)
    $id = 'R14'
    $title = 'enable-sql with SQL service absent names the SQL service and the command that sets it up'
    $evDir = Join-Path $Context.EvidenceRoot $id
    $exp = Get-ExpectationForScenario -Id $id -Expectations $Context.Expectations

    $res = Invoke-LoggedCommand -FilePath $Context.BinaryPath -ArgumentList @('enable-sql') -EvidenceDir $evDir -Label 'enable-sql-absent'
    $namesSQL = $res.Combined -match '(?i)SQL service'
    $saysFixCommand = $res.Combined -match '(?i)(setup-sql|install-sql)'
    $status = if ($res.ExitCode -ne 0 -and $namesSQL -and $saysFixCommand) { 'pass' } else { 'fail' }
    $obs = "exit=$($res.ExitCode); namesSQL=$namesSQL; saysFixCommand=$saysFixCommand; msg=$($res.Combined -replace '\r?\n', ' ')"

    $evFiles = Save-ScenarioEvidence -EvidenceDir $evDir -BinaryPath $Context.BinaryPath -RunStartUtc $Context.RunStartUtc -DataFolder $Context.DataFolder
    return New-ScenarioResult -Id $id -Title $title -FM 'FM-007' -Status $status -Expectation $exp -Observed $obs -Evidence $evFiles
}

function Invoke-ScenarioR12 {
    param($Context)
    $id = 'R12'
    $title = 'install-sql as standard (non-admin) local user says run elevated'
    $evDir = Join-Path $Context.EvidenceRoot $id
    $exp = Get-ExpectationForScenario -Id $id -Expectations $Context.Expectations

    $user = 'bbstd'
    $pw = New-RandomPassword
    $secPw = ConvertTo-SecureString -String $pw -AsPlainText -Force
    New-Item -ItemType Directory -Force -Path $evDir | Out-Null
    $outFile = Join-Path $evDir 'std-stdout.txt'
    $errFile = Join-Path $evDir 'std-stderr.txt'

    try {
        try {
            [void](New-LocalUser -Name $user -Password $secPw -Description 'Blackbox reliability test standard user' -ErrorAction Stop)
        } catch {
            $evFiles = Save-ScenarioEvidence -EvidenceDir $evDir -BinaryPath $Context.BinaryPath -RunStartUtc $Context.RunStartUtc -DataFolder $Context.DataFolder
            return New-ScenarioResult -Id $id -Title $title -FM 'FM-003' -Status 'skipped' -Expectation $exp -Observed "Could not create local user ${user}: $($_.Exception.Message)" -Evidence $evFiles
        }

        $cred = [pscredential]::new("$env:COMPUTERNAME\$user", $secPw)
        $exitCode = -1
        try {
            $p = Start-Process -FilePath $Context.BinaryPath -ArgumentList @('install-sql') `
                -Credential $cred -WorkingDirectory $env:RUNNER_TEMP `
                -RedirectStandardOutput $outFile -RedirectStandardError $errFile `
                -Wait -PassThru -WindowStyle Hidden
            $exitCode = $p.ExitCode
        } catch {
            # Fallback to scheduled task if Start-Process -Credential fails in this session.
            $taskName = 'BBReliabilityStdInstallSql'
            $runnerCmd = "`"$($Context.BinaryPath)`" install-sql > `"$outFile`" 2> `"$errFile`""
            [void](Invoke-LoggedCommand -FilePath 'schtasks.exe' -ArgumentList @('/Create', '/TN', $taskName, '/TR', "cmd.exe /c $runnerCmd", '/SC', 'ONCE', '/ST', '00:00', '/RU', $user, '/RP', $pw, '/F') -EvidenceDir $evDir -Label 'schtasks-create' -RedactCommand)
            [void](Invoke-LoggedCommand -FilePath 'schtasks.exe' -ArgumentList @('/Run', '/TN', $taskName) -EvidenceDir $evDir -Label 'schtasks-run')
            [void](Wait-Until -TimeoutSeconds 20 -PollSeconds 1 -Condition {
                $q = Invoke-LoggedCommand -FilePath 'schtasks.exe' -ArgumentList @('/Query', '/TN', $taskName, '/FO', 'LIST')
                return ($q.Stdout -match 'Status:\s*Ready')
            })
            [void](Invoke-LoggedCommand -FilePath 'schtasks.exe' -ArgumentList @('/Delete', '/TN', $taskName, '/F') -EvidenceDir $evDir -Label 'schtasks-delete')
        }

        $outText = ''
        foreach ($f in @($outFile, $errFile)) {
            if (Test-Path -LiteralPath $f) { $outText += (Get-Content -LiteralPath $f -Raw -ErrorAction SilentlyContinue) + "`n" }
        }
        $outText = $outText.Trim()
        $saysElevated = $outText -match '(?i)elevated|administrator|run as admin'
        $status = if ($saysElevated) { 'pass' } else { 'fail' }
        $obs = "exit=$exitCode; saysElevated=$saysElevated; msg=$($outText -replace '\r?\n', ' ')"

        $evFiles = Save-ScenarioEvidence -EvidenceDir $evDir -BinaryPath $Context.BinaryPath -RunStartUtc $Context.RunStartUtc -DataFolder $Context.DataFolder
        return New-ScenarioResult -Id $id -Title $title -FM 'FM-003' -Status $status -Expectation $exp -Observed $obs -Evidence $evFiles
    } finally {
        if (Get-LocalUser -Name $user -ErrorAction SilentlyContinue) {
            Remove-LocalUser -Name $user -ErrorAction SilentlyContinue
        }
        if (Get-Service -Name 'UnravisBlackboxSql' -ErrorAction SilentlyContinue) {
            [void](Invoke-LoggedCommand -FilePath $Context.BinaryPath -ArgumentList @('remove-sql', '--confirm-name', 'reliability') -EvidenceDir $evDir -Label 'cleanup-remove-sql')
        }
    }
}

function Save-InstallSqlFailureFacts {
    <#
    .SYNOPSIS
      When install-sql fails, keeps the facts needed to tell a real race from a real fault (BL-1106): the SQL data folder and its owner/ACL,
      whether the service account name resolves to a SID, the service record, and what the folder holds. Read-only; never changes the box.
    #>
    param($Context, [string]$EvidenceDir, [string]$Label)
    $dataDir = Join-Path $Context.DataFolder 'sql'
    [void](Invoke-LoggedCommand -FilePath 'icacls.exe' -ArgumentList @($Context.DataFolder) -EvidenceDir $EvidenceDir -Label "$Label-facts-icacls-folder")
    if (Test-Path -LiteralPath $dataDir) {
        [void](Invoke-LoggedCommand -FilePath 'icacls.exe' -ArgumentList @($dataDir) -EvidenceDir $EvidenceDir -Label "$Label-facts-icacls-sqldir")
        [void](Invoke-LoggedCommand -FilePath 'cmd.exe' -ArgumentList @('/c', 'dir', '/a', '/q', $dataDir) -EvidenceDir $EvidenceDir -Label "$Label-facts-dir-sqldir")
    } else {
        [void](Invoke-LoggedCommand -FilePath 'cmd.exe' -ArgumentList @('/c', 'echo', "sql data folder not present: $dataDir") -EvidenceDir $EvidenceDir -Label "$Label-facts-sqldir-absent")
    }
    # Owner and ACL of every ancestor of the SQL data folder: the lock step refuses a folder whose owner or ancestors it cannot prove (BL-1106).
    $anc = $Context.DataFolder
    while ($anc -and (Test-Path -LiteralPath $anc)) {
        [void](Invoke-LoggedCommand -FilePath 'icacls.exe' -ArgumentList @($anc) -EvidenceDir $EvidenceDir -Label "$Label-facts-ancestor-icacls")
        $ancParent = Split-Path -Path $anc -Parent
        if ($ancParent) { [void](Invoke-LoggedCommand -FilePath 'cmd.exe' -ArgumentList @('/c', 'dir', '/a', '/q', $ancParent) -EvidenceDir $EvidenceDir -Label "$Label-facts-ancestor-owner-listing") }
        $parent = Split-Path -Path $anc -Parent
        if (-not $parent -or $parent -eq $anc) { break }
        $anc = $parent
    }
    [void](Invoke-LoggedCommand -FilePath 'sc.exe' -ArgumentList @('showsid', 'UnravisBlackboxSql') -EvidenceDir $EvidenceDir -Label "$Label-facts-showsid")
    [void](Invoke-LoggedCommand -FilePath 'sc.exe' -ArgumentList @('qc', 'UnravisBlackboxSql') -EvidenceDir $EvidenceDir -Label "$Label-facts-qc")
}

function Invoke-ScenarioR13 {
    param($Context)
    $id = 'R13'
    $title = '11 Dec incident: second local admin with Modify ACE on program folder'
    $evDir = Join-Path $Context.EvidenceRoot $id
    $exp = Get-ExpectationForScenario -Id $id -Expectations $Context.Expectations

    $user = 'btlsupport1'
    $pw = New-RandomPassword
    $secPw = ConvertTo-SecureString -String $pw -AsPlainText -Force
    $progDir = 'C:\Program Files\Unravis Blackbox'

    try {
        try {
            [void](New-LocalUser -Name $user -Password $secPw -Description 'Blackbox reliability test admin user' -ErrorAction Stop)
            Add-LocalGroupMember -Group 'Administrators' -Member $user -ErrorAction Stop
        } catch {
            $evFiles = Save-ScenarioEvidence -EvidenceDir $evDir -BinaryPath $Context.BinaryPath -RunStartUtc $Context.RunStartUtc -DataFolder $Context.DataFolder
            return New-ScenarioResult -Id $id -Title $title -FM 'FM-009' -Status 'skipped' -Expectation $exp -Observed "Could not create local admin user ${user}: $($_.Exception.Message)" -Evidence $evFiles
        }
        $grant = Invoke-LoggedCommand -FilePath 'icacls.exe' -ArgumentList @($progDir, '/grant', "${user}:(OI)(CI)(M)") -EvidenceDir $evDir -Label 'icacls-grant'
        if ($grant.ExitCode -ne 0) {
            throw "[CleanupFailed] R13 setup failed for $user."
        }

        $res = Invoke-LoggedCommand -FilePath $Context.BinaryPath -ArgumentList @('install-sql') -EvidenceDir $evDir -Label 'install-sql-incident'
        if ($true) { Save-InstallSqlFailureFacts -Context $Context -EvidenceDir $evDir -Label 'install-sql-incident' }
        if ($res.ExitCode -ne 0) {
            $probeDir = Join-Path $Context.DataFolder 'sql'
            try {
                [void](Invoke-LoggedCommand -FilePath 'go' -ArgumentList @('run', './tools/blackbox-reliability/probe-sqlfolder', $probeDir, 'S-1-5-80-1-2-3-4-5') -EvidenceDir $evDir -Label 'probe-securesqldir')
            } catch {}
        }
        $namesAccount = $res.Combined -match [regex]::Escape($user)
        $ok = $namesAccount
        $status = if ($ok) { 'pass' } else { 'fail' }
        $obs = "exit=$($res.ExitCode); namesAccount=$namesAccount; msg=$($res.Combined -replace '\r?\n', ' ')"

        $evFiles = Save-ScenarioEvidence -EvidenceDir $evDir -BinaryPath $Context.BinaryPath -RunStartUtc $Context.RunStartUtc -DataFolder $Context.DataFolder
        return New-ScenarioResult -Id $id -Title $title -FM 'FM-009' -Status $status -Expectation $exp -Observed $obs -Evidence $evFiles
    } finally {
        $remAce = Invoke-LoggedCommand -FilePath 'icacls.exe' -ArgumentList @($progDir, '/remove', $user) -EvidenceDir $evDir -Label 'cleanup-icacls-remove'
        Remove-LocalGroupMember -Group 'Administrators' -Member $user -ErrorAction SilentlyContinue
        $userRemoved = $true
        if (Get-LocalUser -Name $user -ErrorAction SilentlyContinue) {
            try {
                Remove-LocalUser -Name $user -ErrorAction Stop
            } catch {
                $userRemoved = $false
            }
        }
        if (Get-Service -Name 'UnravisBlackboxSql' -ErrorAction SilentlyContinue) {
            [void](Invoke-LoggedCommand -FilePath $Context.BinaryPath -ArgumentList @('remove-sql', '--confirm-name', 'reliability') -EvidenceDir $evDir -Label 'cleanup-remove-sql')
        }
        if ($remAce.ExitCode -ne 0 -or -not $userRemoved) {
            throw "[CleanupFailed] R13 cleanup could not remove ACE or user $user."
        }
    }
}

function Invoke-ScenarioR11 {
    param($Context)
    $id = 'R11'
    $title = 'install-sql as admin on box with no SQL Server'
    $evDir = Join-Path $Context.EvidenceRoot $id
    $exp = Get-ExpectationForScenario -Id $id -Expectations $Context.Expectations

    $res = Invoke-LoggedCommand -FilePath $Context.BinaryPath -ArgumentList @('install-sql') -EvidenceDir $evDir -Label 'install-sql'
    $isGeneric = $res.Combined -match 'The SQL command could not be completed\.'
    $svcInstalled = $null -ne (Get-Service -Name 'UnravisBlackboxSql' -ErrorAction SilentlyContinue)
    $ok = (($res.ExitCode -eq 0) -and $svcInstalled) -or (($res.ExitCode -ne 0) -and (-not $isGeneric))
    $status = if ($ok) { 'pass' } else { 'fail' }
    $obs = "exit=$($res.ExitCode); svcInstalled=$svcInstalled; genericMsg=$isGeneric; msg=$($res.Combined -replace '\r?\n', ' ')"

    $evFiles = Save-ScenarioEvidence -EvidenceDir $evDir -BinaryPath $Context.BinaryPath -RunStartUtc $Context.RunStartUtc -DataFolder $Context.DataFolder
    return New-ScenarioResult -Id $id -Title $title -FM 'FM-002' -Status $status -Expectation $exp -Observed $obs -Evidence $evFiles
}

function Invoke-ScenarioR15 {
    param($Context)
    $id = 'R15'
    $title = 'enable-sql with service present and no SQL Server running (observe 3 min)'
    $evDir = Join-Path $Context.EvidenceRoot $id
    $exp = Get-ExpectationForScenario -Id $id -Expectations $Context.Expectations

    $mssql = @(Get-Service -Name 'MSSQL*' -ErrorAction SilentlyContinue)
    $mssqlSummary = if ($mssql.Count -eq 0) { 'none' } else { ($mssql | ForEach-Object { "$($_.Name)=$($_.Status)" }) -join ',' }

    $enRes = Invoke-LoggedCommand -FilePath $Context.BinaryPath -ArgumentList @('enable-sql') -EvidenceDir $evDir -Label 'enable-sql'
    $printedEnabledAndRunning = $enRes.Combined -match '(?i)enabled and running'

    $transitions = [System.Collections.Generic.List[string]]::new()
    $watch = @{ lastState = ''; lastPid = -1; exitedWithin30s = $false }
    $sw = [System.Diagnostics.Stopwatch]::StartNew()

    [void](Wait-Until -TimeoutSeconds 180 -PollSeconds 5 -Condition {
        $s = Get-Service -Name 'UnravisBlackboxSql' -ErrorAction SilentlyContinue
        $st = if ($s) { $s.Status.ToString() } else { 'Missing' }
        $p = Get-ServicePid -ServiceName 'UnravisBlackboxSql'
        if ($st -ne $watch.lastState -or $p -ne $watch.lastPid) {
            $watch.lastState = $st
            $watch.lastPid = $p
            $transitions.Add("$([Math]::Round($sw.Elapsed.TotalSeconds,0))s:${st}(pid=$p)")
        }
        if ($sw.Elapsed.TotalSeconds -le 30 -and $st -ne 'Running') {
            $watch.exitedWithin30s = $true
        }
        if ($sw.Elapsed.TotalSeconds -ge 180) { return $true }
        return $false
    })

    # Assert enable-sql must NOT print "enabled and running" while the service exits within 30s of start.
    $ok = -not ($printedEnabledAndRunning -and $watch.exitedWithin30s)
    $status = if ($ok) { 'pass' } else { 'fail' }
    $obs = "mssql=$mssqlSummary; enableExit=$($enRes.ExitCode); printedEnabledAndRunning=$printedEnabledAndRunning; exitedWithin30s=$($watch.exitedWithin30s); transitions=$($transitions -join ' -> ')"

    $evFiles = Save-ScenarioEvidence -EvidenceDir $evDir -BinaryPath $Context.BinaryPath -RunStartUtc $Context.RunStartUtc -DataFolder $Context.DataFolder
    return New-ScenarioResult -Id $id -Title $title -FM 'FM-008' -Status $status -Expectation $exp -Observed $obs -Evidence $evFiles
}

function Invoke-ScenarioR16 {
    param($Context)
    $id = 'R16'
    $title = 'Kill SQL service process after enable-sql and expect restart'
    $evDir = Join-Path $Context.EvidenceRoot $id
    $exp = Get-ExpectationForScenario -Id $id -Expectations $Context.Expectations

    $oldPid = Get-ServicePid -ServiceName 'UnravisBlackboxSql'
    $svc = Get-Service -Name 'UnravisBlackboxSql' -ErrorAction SilentlyContinue
    if (-not $svc -or $svc.Status -ne 'Running' -or $oldPid -le 0) {
        $evFiles = Save-ScenarioEvidence -EvidenceDir $evDir -BinaryPath $Context.BinaryPath -RunStartUtc $Context.RunStartUtc -DataFolder $Context.DataFolder
        $stStr = if ($svc) { $svc.Status.ToString() } else { 'Missing' }
        return New-ScenarioResult -Id $id -Title $title -FM 'FM-011' -Status 'skipped' -Expectation $exp -Observed "UnravisBlackboxSql is not running ($stStr, pid=$oldPid); cannot test process kill." -Evidence $evFiles
    }

    $killRes = Invoke-LoggedCommand -FilePath 'taskkill.exe' -ArgumentList @('/F', '/PID', "$oldPid") -EvidenceDir $evDir -Label 'taskkill-sql'
    $waitBack = Wait-Until -TimeoutSeconds 90 -PollSeconds 2 -Condition {
        $s = Get-Service -Name 'UnravisBlackboxSql' -ErrorAction SilentlyContinue
        $newPid = Get-ServicePid -ServiceName 'UnravisBlackboxSql'
        if ($s -and $s.Status -eq 'Running' -and $newPid -gt 0 -and $newPid -ne $oldPid) { return $newPid }
        return $null
    }

    $ok = ($killRes.ExitCode -eq 0) -and $waitBack.Success
    $status = if ($ok) { 'pass' } else { 'fail' }
    $newPidVal = if ($waitBack.Success) { $waitBack.Value } else { 0 }
    $obs = "oldPid=$oldPid; newPid=$newPidVal (in $($waitBack.ElapsedSeconds)s)"

    $evFiles = Save-ScenarioEvidence -EvidenceDir $evDir -BinaryPath $Context.BinaryPath -RunStartUtc $Context.RunStartUtc -DataFolder $Context.DataFolder
    return New-ScenarioResult -Id $id -Title $title -FM 'FM-011' -Status $status -Expectation $exp -Observed $obs -Evidence $evFiles
}

function Invoke-ScenarioR17 {
    param($Context)
    $id = 'R17'
    $title = 'remove (host uninstall) removes SQL service, sql-install.json, and launch ACEs'
    $evDir = Join-Path $Context.EvidenceRoot $id
    $exp = Get-ExpectationForScenario -Id $id -Expectations $Context.Expectations

    if (-not (Get-Service -Name 'UnravisBlackboxSql' -ErrorAction SilentlyContinue)) {
        [void](Invoke-LoggedCommand -FilePath $Context.BinaryPath -ArgumentList @('install-sql') -EvidenceDir $evDir -Label 'ensure-install-sql')
    }

    $remRes = Invoke-LoggedCommand -FilePath $Context.BinaryPath -ArgumentList @('remove', '--delete-recordings', '--confirm-name', 'reliability') -EvidenceDir $evDir -Label 'remove-host-and-sql'

    $hostGone = $null -eq (Get-Service -Name 'UnravisBlackbox' -ErrorAction SilentlyContinue)
    $sqlGone = $null -eq (Get-Service -Name 'UnravisBlackboxSql' -ErrorAction SilentlyContinue)
    $progDir = 'C:\Program Files\Unravis Blackbox'
    $sqlInstallJsonGone = (-not (Test-Path -LiteralPath (Join-Path $progDir 'sql-install.json'))) -and (-not (Test-Path -LiteralPath (Join-Path $Context.DataFolder 'sql\sql-install.json')))

    $aceRes = if (Test-Path -LiteralPath $progDir) {
        Invoke-LoggedCommand -FilePath 'icacls.exe' -ArgumentList @($progDir, '/t') -EvidenceDir $evDir -Label 'icacls-after-remove'
    } else {
        [pscustomobject]@{ Combined = '' }
    }
    $noLeftoverAce = -not ($aceRes.Combined -match 'UnravisBlackboxSql')

    $ok = ($remRes.ExitCode -eq 0) -and $hostGone -and $sqlGone -and $sqlInstallJsonGone -and $noLeftoverAce
    $status = if ($ok) { 'pass' } else { 'fail' }
    $obs = "removeExit=$($remRes.ExitCode); hostGone=$hostGone; sqlGone=$sqlGone; sqlInstallJsonGone=$sqlInstallJsonGone; noLeftoverAce=$noLeftoverAce"

    $evFiles = Save-ScenarioEvidence -EvidenceDir $evDir -BinaryPath $Context.BinaryPath -RunStartUtc $Context.RunStartUtc -DataFolder $Context.DataFolder
    return New-ScenarioResult -Id $id -Title $title -FM 'FM-019' -Status $status -Expectation $exp -Observed $obs -Evidence $evFiles
}

function Invoke-ScenarioR28 {
    param($Context)
    $id = 'R28'
    $title = 'installer uninstall takes back SQL service launch ACEs without disturbing other entries (BL-1105)'
    $evDir = Join-Path $Context.EvidenceRoot $id
    $exp = Get-ExpectationForScenario -Id $id -Expectations $Context.Expectations

    $installerPath = if ($Context.PSObject.Properties['InstallerPath'] -and $Context.InstallerPath) {
        $Context.InstallerPath
    } else {
        Join-Path (Split-Path -Path $Context.BinaryPath -Parent) 'unravis-setup.exe'
    }
    if (-not (Test-Path -LiteralPath $installerPath)) {
        $evFiles = Save-ScenarioEvidence -EvidenceDir $evDir -BinaryPath $Context.BinaryPath -RunStartUtc $Context.RunStartUtc -DataFolder $Context.DataFolder
        return New-ScenarioResult -Id $id -Title $title -FM 'FM-048' -Status 'skipped' -Expectation $exp -Observed "Installer executable not present at $installerPath; cannot exercise installer uninstall path." -Evidence $evFiles
    }

    if (-not (Get-Service -Name 'UnravisBlackboxSql' -ErrorAction SilentlyContinue)) {
        $instRes = Invoke-LoggedCommand -FilePath $Context.BinaryPath -ArgumentList @('install-sql') -EvidenceDir $evDir -Label 'ensure-install-sql'
        if ($instRes.ExitCode -ne 0 -or -not (Get-Service -Name 'UnravisBlackboxSql' -ErrorAction SilentlyContinue)) {
            $evFiles = Save-ScenarioEvidence -EvidenceDir $evDir -BinaryPath $Context.BinaryPath -RunStartUtc $Context.RunStartUtc -DataFolder $Context.DataFolder
            return New-ScenarioResult -Id $id -Title $title -FM 'FM-048' -Status 'skipped' -Expectation $exp -Observed "Could not install UnravisBlackboxSql on this runner (exit=$($instRes.ExitCode))." -Evidence $evFiles
        }
    }

    $sidRes = Invoke-LoggedCommand -FilePath 'sc.exe' -ArgumentList @('showsid', 'UnravisBlackboxSql') -EvidenceDir $evDir -Label 'sql-showsid'
    $sqlSid = if ($sidRes.Combined -match '(S-1-5-80-[0-9-]+)') { $matches[1] } else { '' }
    $progDir = 'C:\Program Files\Unravis Blackbox'
    $settingsDir = $progDir
    $markerPath = Join-Path $progDir 'sql-install.json'
    if (Test-Path -LiteralPath $markerPath) {
        try {
            $rec = Get-Content -LiteralPath $markerPath -Raw | ConvertFrom-Json
            if ($rec.config) { $settingsDir = Split-Path -Path $rec.config -Parent }
        } catch {}
    }

    $targets = @($progDir)
    if ($settingsDir -and ($settingsDir -ne $progDir)) { $targets += $settingsDir }

    $beforeByTarget = @{}
    foreach ($dir in $targets) {
        if (Test-Path -LiteralPath $dir) {
            $b = Invoke-LoggedCommand -FilePath 'icacls.exe' -ArgumentList @($dir) -EvidenceDir $evDir -Label ('icacls-before-' + (Split-Path -Path $dir -Leaf))
            $beforeByTarget[$dir] = @($b.Stdout -split '\r?\n' | Where-Object { $_ -and $_ -notmatch '^Successfully processed' })
        }
    }

    $cfgFile = Join-Path $evDir 'r28-uninstall.json'
    New-Item -ItemType Directory -Force -Path $evDir | Out-Null
    '{"uninstall":{"deleteRecordings":true}}' | Set-Content -LiteralPath $cfgFile -Encoding utf8
    $uninstRes = Invoke-LoggedCommand -FilePath $installerPath -ArgumentList @('--uninstall', '--silent', '--config', $cfgFile) -EvidenceDir $evDir -Label 'installer-uninstall'

    $sqlGone = $null -eq (Get-Service -Name 'UnravisBlackboxSql' -ErrorAction SilentlyContinue)
    $leftoverSqlAce = $false
    $otherChanged = $false
    $pattern = if ($sqlSid) { '(?i)(UnravisBlackboxSql|' + [regex]::Escape($sqlSid) + ')' } else { '(?i)UnravisBlackboxSql' }

    foreach ($dir in $targets) {
        if (-not (Test-Path -LiteralPath $dir)) { continue }
        $a = Invoke-LoggedCommand -FilePath 'icacls.exe' -ArgumentList @($dir) -EvidenceDir $evDir -Label ('icacls-after-' + (Split-Path -Path $dir -Leaf))
        $afterLines = @($a.Stdout -split '\r?\n' | Where-Object { $_ -and $_ -notmatch '^Successfully processed' })
        if (@($afterLines | Where-Object { $_ -match $pattern }).Count -gt 0) {
            $leftoverSqlAce = $true
        }
        $beforeFiltered = @($beforeByTarget[$dir] | Where-Object { $_ -notmatch $pattern })
        $afterFiltered = @($afterLines | Where-Object { $_ -notmatch $pattern })
        if (($beforeFiltered -join "`n") -ne ($afterFiltered -join "`n")) {
            $otherChanged = $true
        }
    }

    $ok = ($uninstRes.ExitCode -eq 0) -and $sqlGone -and (-not $leftoverSqlAce) -and (-not $otherChanged)
    $status = if ($ok) { 'pass' } else { 'fail' }
    $obs = "uninstallExit=$($uninstRes.ExitCode); sqlGone=$sqlGone; sqlSid=$sqlSid; leftoverSqlAce=$leftoverSqlAce; otherChanged=$otherChanged"

    $evFiles = Save-ScenarioEvidence -EvidenceDir $evDir -BinaryPath $Context.BinaryPath -RunStartUtc $Context.RunStartUtc -DataFolder $Context.DataFolder
    return New-ScenarioResult -Id $id -Title $title -FM 'FM-048' -Status $status -Expectation $exp -Observed $obs -Evidence $evFiles
}
