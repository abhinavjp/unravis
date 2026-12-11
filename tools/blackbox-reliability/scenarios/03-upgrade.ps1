# Scenario R10: upgrade mid-run via `unravis-blackbox update`.

function Invoke-ScenarioR10 {
    param($Context)
    $id = 'R10'
    $title = 'Upgrade mid-run with second binary (update --expect-sha256)'
    $evDir = Join-Path $Context.EvidenceRoot $id
    $exp = Get-ExpectationForScenario -Id $id -Expectations $Context.Expectations

    if (-not $Context.SecondBinaryPath -or -not (Test-Path -LiteralPath $Context.SecondBinaryPath)) {
        $evFiles = Save-ScenarioEvidence -EvidenceDir $evDir -BinaryPath $Context.BinaryPath -RunStartUtc $Context.RunStartUtc -DataFolder $Context.DataFolder
        return New-ScenarioResult -Id $id -Title $title -FM 'FM-021' -Status 'skipped' -Expectation $exp -Observed 'Second binary was not provided.' -Evidence $evFiles
    }

    $wantHash = (Get-FileHash -LiteralPath $Context.SecondBinaryPath -Algorithm SHA256).Hash.ToLowerInvariant()
    $stBefore = (Get-StatusJsonSafe -BinaryPath $Context.BinaryPath -EvidenceDir $evDir -Label 'status-before-update').Json
    $lsBefore = if ($stBefore) { [string]$stBefore.lastSample } else { '' }

    $updRes = Invoke-LoggedCommand -FilePath $Context.SecondBinaryPath -ArgumentList @(
        'update', '--expect-sha256', $wantHash, '--json'
    ) -EvidenceDir $evDir -Label 'update'

    $waitRun = Wait-Until -TimeoutSeconds 60 -PollSeconds 2 -Condition {
        $s = Get-Service -Name 'UnravisBlackbox' -ErrorAction SilentlyContinue
        if ($s -and $s.Status -eq 'Running') { return $true }
        return $false
    }

    $installedExe = 'C:\Program Files\Unravis Blackbox\unravis-blackbox.exe'
    $gotHash = if (Test-Path -LiteralPath $installedExe) {
        (Get-FileHash -LiteralPath $installedExe -Algorithm SHA256).Hash.ToLowerInvariant()
    } else { '' }

    $waitSamples = Wait-Until -TimeoutSeconds 45 -PollSeconds 3 -Condition {
        $st = Get-StatusJsonSafe -BinaryPath $Context.SecondBinaryPath -EvidenceDir $evDir -Label 'status-after-update'
        if ($st.Json -and $st.Json.ok -and (Test-LastSampleAdvanced -Before $lsBefore -After ([string]$st.Json.lastSample))) {
            return $st.Json
        }
        return $null
    }

    $ok = ($updRes.ExitCode -eq 0) -and $waitRun.Success -and ($gotHash -eq $wantHash) -and $waitSamples.Success
    $status = if ($ok) { 'pass' } else { 'fail' }
    $lsAfter = if ($waitSamples.Success) { [string]$waitSamples.Value.lastSample } else { $lsBefore }
    $obs = "updateExit=$($updRes.ExitCode); hashMatch=$($gotHash -eq $wantHash); running=$($waitRun.Success); lastSample=$lsBefore->$lsAfter"

    $evFiles = Save-ScenarioEvidence -EvidenceDir $evDir -BinaryPath $Context.SecondBinaryPath -RunStartUtc $Context.RunStartUtc -DataFolder $Context.DataFolder
    return New-ScenarioResult -Id $id -Title $title -FM 'FM-021' -Status $status -Expectation $exp -Observed $obs -Evidence $evFiles
}
