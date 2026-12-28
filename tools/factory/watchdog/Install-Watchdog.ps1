[CmdletBinding(SupportsShouldProcess)]
param(
    [Parameter(Mandatory, ParameterSetName = 'Install')][switch]$Install,
    [Parameter(Mandatory, ParameterSetName = 'Uninstall')][switch]$Uninstall,
    [Parameter(Mandatory, ParameterSetName = 'Status')][switch]$Status
)

$ErrorActionPreference = 'Stop'
$taskName = 'Unravis-FactoryWatchdog'
# An on-demand task of its own: the watchdog starts it when a release was cut off (a restart, a killed shell); it runs Release.ps1 for hours,
# far past the watchdog task's 15-minute limit. No trigger: nothing else starts it (lib/release-resume.mjs).
$resumeTaskName = 'Unravis-ReleaseResume'
# BL-1212: the light one-minute pass over work packets (packet.mjs advance). It detects a dead worker within a minute and starts the
# step again in the same pass; a finished job does not wait for it (its supervisor advances the packet itself).
$pulseTaskName = 'Unravis-FactoryPulse'
# Repair job for hash drift: on demand, no trigger. The watchdog starts it when the installed watchdog files differ from the runtime (develop,
# refreshed by the watchdog task itself) for two runs in a row; it runs this installer from the runtime, and the next watchdog run re-hashes.
# Bounded by the watchdog's episodes (5/15/45 minutes, three starts), then reported for a person (lib/actions.mjs).
$refreshTaskName = 'Unravis-WatchdogRefresh'
$destination = Join-Path $env:LOCALAPPDATA 'Unravis\factory\watchdog'
$runtime = Join-Path $env:LOCALAPPDATA 'Unravis\factory\runtime'
# The rc slot's state folder: the release-stall detector and slot trigger read it (lib/release-stall.mjs).
$rcslotDir = Join-Path $env:LOCALAPPDATA 'Unravis\rcslot'
$code = Join-Path $destination 'watchdog'
$taskPath = '\'
$files = @(
    'watchdog.mjs', 'resume-release.mjs', 'Install-Watchdog.ps1', 'README.md',
    'lib\release-resume.mjs', 'lib\paths.mjs', 'lib\signals.mjs', 'lib\classify.mjs', 'lib\episodes.mjs',
    'lib\actions.mjs', 'lib\transcript-tail.mjs',
    'job.mjs', 'packet.mjs', 'lib\jobs.mjs', 'lib\packets.mjs', 'lib\deps.mjs', 'lib\release-stall.mjs', 'lib\alerts.mjs', 'lib\promote-recovery.mjs',
    'lib\quiet-watch.mjs', 'lib\storage-watch.mjs'
)
$factoryLib = Join-Path $destination 'lib'
$utility = Join-Path $factoryLib 'cli-util.mjs'
$manifestFile = Join-Path $destination 'install-hashes.json'
# Sweep paths are relative to tools/factory. The sibling ci directory is
# installed beside $destination, preserving sweep's ../../ci imports.
function Get-SweepFiles {
    param([string]$FactorySource)
    $repoRoot = [IO.Path]::GetFullPath((Split-Path -Parent (Split-Path -Parent $FactorySource))).TrimEnd('\', '/') + [IO.Path]::DirectorySeparatorChar
    $base = [Uri]::new(([IO.Path]::GetFullPath($FactorySource).TrimEnd('\', '/') + [IO.Path]::DirectorySeparatorChar), [UriKind]::Absolute)
    $pending = [Collections.Generic.Stack[string]]::new()
    $seen = [Collections.Generic.HashSet[string]]::new([StringComparer]::OrdinalIgnoreCase)
    $pending.Push([IO.Path]::GetFullPath((Join-Path $FactorySource 'sweep\sweep.mjs')))
    $pending.Push([IO.Path]::GetFullPath((Join-Path $FactorySource 'dashboard\peer.mjs')))   # imported by watchdog\lib\deps.mjs
    while ($pending.Count) {
        $file = $pending.Pop()
        if (!$file.StartsWith($repoRoot, [StringComparison]::OrdinalIgnoreCase)) { throw "Sweep import escapes repository: $file" }
        if (!$seen.Add($file)) { continue }
        if (!(Test-Path -LiteralPath $file -PathType Leaf)) { throw "Sweep dependency is missing: $file" }
        [Uri]::UnescapeDataString($base.MakeRelativeUri([Uri]::new($file, [UriKind]::Absolute)).ToString()).Replace('/', [IO.Path]::DirectorySeparatorChar)
        if ([IO.Path]::GetExtension($file) -ne '.mjs') { continue }
        $text = [IO.File]::ReadAllText($file)
        # Include static module imports/re-exports and JSON assets read via import.meta.url.
        $pattern = '(?s)\b(?:import|export)\s+(?:[^;]*?\s+from\s*)?[''"](\.{1,2}/[^''"]+\.mjs)[''"]|new\s+URL\s*\(\s*[''"](\.{1,2}/[^''"]+\.json)[''"]\s*,\s*import\.meta\.url\s*\)'
        foreach ($match in [regex]::Matches($text, $pattern)) {
            $relative = if ($match.Groups[1].Success) { $match.Groups[1].Value } else { $match.Groups[2].Value }
            $pending.Push([IO.Path]::GetFullPath((Join-Path (Split-Path -Parent $file) $relative)))
        }
    }
}

# HiddenTask's process helper uses ProcessStartInfo.ArgumentList, which is unavailable in Windows PowerShell 5.1.
function Invoke-WatchdogGit {
    param([string]$FilePath, [string[]]$ArgumentList)
    if ($PSVersionTable.PSVersion.Major -ge 6) {
        return (Start-HiddenProcess -FilePath $FilePath -ArgumentList $ArgumentList)
    }
    $script:HiddenProcessOutput = ''
    $psi = [Diagnostics.ProcessStartInfo]::new($FilePath)
    $psi.Arguments = ConvertTo-HiddenArgumentLine $ArgumentList
    $psi.UseShellExecute = $false
    $psi.CreateNoWindow = $true
    $psi.RedirectStandardInput = $true
    $psi.RedirectStandardOutput = $true
    $psi.RedirectStandardError = $true
    $p = [Diagnostics.Process]::new()
    $p.StartInfo = $psi
    try {
        try { [void]$p.Start() } catch { $script:HiddenProcessOutput = $_.Exception.Message; return 127 }
        $p.StandardInput.Close()
        $out = $p.StandardOutput.ReadToEndAsync()
        $err = $p.StandardError.ReadToEndAsync()
        if (!$p.WaitForExit(120000)) {
            try { $p.Kill() } catch { }
            $script:HiddenProcessOutput = 'Git timed out.'
            return 124
        }
        $p.WaitForExit()
        $script:HiddenProcessOutput = [string]$out.Result + [string]$err.Result
        return [int]$p.ExitCode
    } finally { $p.Dispose() }
}

# HiddenTask.ps1 (tools/factory/tasklog) keeps every console window away: next to this script when installed, else in the repository.
$hiddenTaskScript = @((Join-Path $PSScriptRoot 'HiddenTask.ps1'), (Join-Path (Split-Path -Parent $PSScriptRoot) 'tasklog\HiddenTask.ps1')) |
    Where-Object { Test-Path -LiteralPath $_ -PathType Leaf } | Select-Object -First 1
if ($hiddenTaskScript) { . $hiddenTaskScript }

if ($Status) {
    $task = Get-ScheduledTask -TaskName $taskName -TaskPath $taskPath -ErrorAction SilentlyContinue
    if ($task) {
        $info = $task | Get-ScheduledTaskInfo
        Write-Output "$taskName is $($task.State). Last run $($info.LastRunTime), result $($info.LastTaskResult)."
    } else {
        Write-Output "$taskName is missing."
    }
    $resumeTask = Get-ScheduledTask -TaskName $resumeTaskName -TaskPath $taskPath -ErrorAction SilentlyContinue
    if ($resumeTask) {
        $resumeInfo = $resumeTask | Get-ScheduledTaskInfo
        Write-Output "$resumeTaskName is $($resumeTask.State) (on demand: it only runs after a release was cut off). Last run $($resumeInfo.LastRunTime), result $($resumeInfo.LastTaskResult)."
    } else {
        Write-Output "$resumeTaskName is missing: a cut-off release would only be reported, not resumed. Run -Install again."
    }
    $pulseTask = Get-ScheduledTask -TaskName $pulseTaskName -TaskPath $taskPath -ErrorAction SilentlyContinue
    if ($pulseTask) {
        $pulseInfo = $pulseTask | Get-ScheduledTaskInfo
        Write-Output "$pulseTaskName is $($pulseTask.State). Last run $($pulseInfo.LastRunTime), result $($pulseInfo.LastTaskResult)."
    } else {
        Write-Output "$pulseTaskName is missing: work packets advance only on completion events and the ten-minute watchdog. Run -Install again."
    }
    $refreshTask = Get-ScheduledTask -TaskName $refreshTaskName -TaskPath $taskPath -ErrorAction SilentlyContinue
    if ($refreshTask) {
        $refreshInfo = $refreshTask | Get-ScheduledTaskInfo
        Write-Output "$refreshTaskName is $($refreshTask.State) (on demand: the watchdog starts it when the installed files drift from develop). Last run $($refreshInfo.LastRunTime), result $($refreshInfo.LastTaskResult)."
    } else {
        Write-Output "$refreshTaskName is missing: installed watchdog drift would only be reported, not repaired. Run -Install again."
    }
    return
}

if ($Uninstall) {
    if ($PSCmdlet.ShouldProcess($taskName, "Unregister task and remove installed watchdog files from $destination")) {
        if (Get-ScheduledTask -TaskName $taskName -TaskPath $taskPath -ErrorAction SilentlyContinue) {
            Unregister-ScheduledTask -TaskName $taskName -TaskPath $taskPath -Confirm:$false
        }
        if (Get-ScheduledTask -TaskName $resumeTaskName -TaskPath $taskPath -ErrorAction SilentlyContinue) {
            Unregister-ScheduledTask -TaskName $resumeTaskName -TaskPath $taskPath -Confirm:$false
        }
        if (Get-ScheduledTask -TaskName $pulseTaskName -TaskPath $taskPath -ErrorAction SilentlyContinue) {
            Unregister-ScheduledTask -TaskName $pulseTaskName -TaskPath $taskPath -Confirm:$false
        }
        if (Get-ScheduledTask -TaskName $refreshTaskName -TaskPath $taskPath -ErrorAction SilentlyContinue) {
            Unregister-ScheduledTask -TaskName $refreshTaskName -TaskPath $taskPath -Confirm:$false
        }
        foreach ($file in (@($files | ForEach-Object { Join-Path $code $_ }) + $utility + (Join-Path $code 'HiddenTask.ps1'))) {
            if (Test-Path -LiteralPath $file -PathType Leaf) { Remove-Item -LiteralPath $file }
        }
        $sweepFiles = @('lib\ledger.mjs', 'lib\state.mjs', 'lib\derived-done.mjs', 'stages.json', 'ledger-hub.mjs',
            'sweep\sweep.mjs', 'sweep\hub-jobs.mjs', 'sweep\status.mjs')
        if (Test-Path -LiteralPath $manifestFile -PathType Leaf) {
            try {
                $manifest = Get-Content -LiteralPath $manifestFile -Raw | ConvertFrom-Json
                $sweepFiles += @($manifest.files | Where-Object { $_.sweep -eq $true } | ForEach-Object { $_.sweepPath })
            } catch { }
        }
        foreach ($file in ($sweepFiles | Where-Object { $_ } | ForEach-Object { Join-Path $destination $_ })) {
            $full = [IO.Path]::GetFullPath($file)
            $allowed = @($destination, (Join-Path (Split-Path -Parent $destination) 'ci')) | Where-Object {
                $full.StartsWith([IO.Path]::GetFullPath($_).TrimEnd('\', '/') + [IO.Path]::DirectorySeparatorChar, [StringComparison]::OrdinalIgnoreCase)
            }
            if (!$allowed) { continue }
            if (Test-Path -LiteralPath $file -PathType Leaf) { Remove-Item -LiteralPath $file }
        }
        if (Test-Path -LiteralPath $manifestFile -PathType Leaf) { Remove-Item -LiteralPath $manifestFile }
        foreach ($dir in @((Join-Path $code 'lib'), $code, $factoryLib, (Join-Path $destination 'sweep'), $destination)) {
            if ((Test-Path -LiteralPath $dir -PathType Container) -and !(Get-ChildItem -LiteralPath $dir -Force)) {
                Remove-Item -LiteralPath $dir
            }
        }
        # The shared wrapper stays while another hidden task (housekeeping, rc slot ...) still uses it.
        if (Get-Command Remove-HiddenLauncher -ErrorAction SilentlyContinue) { [void](Remove-HiddenLauncher) }
        Write-Output "Uninstalled $taskName."
    }
    return
}

if ($PSCmdlet.ShouldProcess($taskName, "Copy watchdog to $destination and register a per-user task every 10 minutes")) {
    $node = (Get-Command node.exe -CommandType Application | Select-Object -First 1).Source
    $versionText = (& $node --version) -join ''
    if ($versionText -notmatch '^v(\d+)\.(\d+)') { throw "Cannot read the Node version from '$versionText'." }
    $nodeVersion = [version]::new([int]$Matches[1], [int]$Matches[2])
    if ($nodeVersion -lt [version]'22.1') { throw "Node 22.1 or later is required; found $versionText. Nothing was installed." }
    if (!$hiddenTaskScript) { throw 'HiddenTask.ps1 was not found next to this script or in tools/factory/tasklog. Nothing was installed.' }
    $script = Join-Path $code 'watchdog.mjs'
    $git = (Get-Command git.exe -CommandType Application | Select-Object -First 1).Source
    $rc = Invoke-WatchdogGit -FilePath $git -ArgumentList @('-C', $PSScriptRoot, 'rev-parse', '--path-format=absolute', '--git-common-dir')
    $common = if ($rc -eq 0) { $script:HiddenProcessOutput.Trim() } else { $null }
    $repo = if ($common) { Split-Path -Parent $common } else { $null }

    if (Test-Path -LiteralPath $runtime) {
        # Require a registered linked worktree, not a directory inside another checkout or an unrelated repository.
        if (!(Test-Path -LiteralPath (Join-Path $runtime '.git') -PathType Leaf)) { throw 'The runtime is not a linked worktree. Nothing was installed.' }
        $rc = Invoke-WatchdogGit -FilePath $git -ArgumentList @('-C', $runtime, 'rev-parse', '--path-format=absolute', '--show-toplevel')
        $top = if ($rc -eq 0) { $script:HiddenProcessOutput.Trim() } else { '' }
        $rc = Invoke-WatchdogGit -FilePath $git -ArgumentList @('-C', $runtime, 'rev-parse', '--path-format=absolute', '--git-common-dir')
        $runtimeCommon = if ($rc -eq 0) { $script:HiddenProcessOutput.Trim() } else { '' }
        $rc = Invoke-WatchdogGit -FilePath $git -ArgumentList @('-C', $runtime, 'rev-parse', '--path-format=absolute', '--git-dir')
        $runtimeGit = if ($rc -eq 0) { $script:HiddenProcessOutput.Trim() } else { '' }
        $rc = Invoke-WatchdogGit -FilePath $git -ArgumentList @('-C', $runtime, 'worktree', 'list', '--porcelain', '-z')
        $listed = if ($rc -eq 0) {
            @($script:HiddenProcessOutput -split "`0" | Where-Object {
                $_.StartsWith('worktree ') -and [IO.Path]::GetFullPath($_.Substring(9)).TrimEnd('\', '/') -ieq [IO.Path]::GetFullPath($runtime).TrimEnd('\', '/')
            }).Count -gt 0
        } else { $false }
        if (!$top -or !$runtimeCommon -or !$runtimeGit -or
            !$listed -or
            [IO.Path]::GetFullPath($top).TrimEnd('\', '/') -ine [IO.Path]::GetFullPath($runtime).TrimEnd('\', '/') -or
            [IO.Path]::GetFullPath((Split-Path -Parent $runtimeGit)).TrimEnd('\', '/') -ine [IO.Path]::GetFullPath((Join-Path $runtimeCommon 'worktrees')).TrimEnd('\', '/') -or
            ($common -and [IO.Path]::GetFullPath($common).TrimEnd('\', '/') -ine [IO.Path]::GetFullPath($runtimeCommon).TrimEnd('\', '/'))) {
            throw 'The runtime is not a worktree of the main repository. Nothing was installed.'
        }
        if (!$repo) { $repo = Split-Path -Parent $runtimeCommon }
    } else {
        if (!$repo) { throw 'Cannot find the main checkout or an existing runtime. Nothing was installed.' }
        # Worktree creation and later fetches only add worktree metadata and refs; they never touch the main checkout's tree, index or branch.
        foreach ($gitArgs in @(
            @('-C', $repo, 'worktree', 'add', '--detach', '--no-checkout', $runtime, 'origin/develop'),
            @('-C', $runtime, 'sparse-checkout', 'set', '--cone', 'tools', '.forge', 'docs'),
            @('-C', $runtime, 'checkout', '--detach', 'origin/develop')
        )) {
            $rc = Invoke-WatchdogGit -FilePath $git -ArgumentList $gitArgs
            if ($rc -ne 0) { throw "Cannot create the runtime worktree (git exit $rc): $($script:HiddenProcessOutput). Nothing was installed." }
        }
    }
    $sweepScript = Join-Path $destination 'sweep\sweep.mjs'
    $conductScript = Join-Path $runtime 'tools\factory\conduct\conduct.mjs'
    if (!(Test-Path -LiteralPath $conductScript -PathType Leaf)) { throw 'The conductor is missing from the runtime. Nothing was installed.' }
    # Runs from the runtime like the conductor; it writes at most one report per UAE hour.
    $reportScript = Join-Path $runtime 'tools\factory\conduct\hourly-report.mjs'
    $launcherFiles = Get-HiddenLauncherFiles
    $launcherSource = Split-Path -Parent $hiddenTaskScript
    $launcherTarget = Get-HiddenLauncherDir
    $sourceComplete = @($launcherFiles | Where-Object { !(Test-Path -LiteralPath (Join-Path $launcherSource $_) -PathType Leaf) }).Count -eq 0
    $targetComplete = @($launcherFiles | Where-Object { !(Test-Path -LiteralPath (Join-Path $launcherTarget $_) -PathType Leaf) }).Count -eq 0
    if (!$sourceComplete -and !$targetComplete) { throw 'The hidden, logged launcher is incomplete. The task was not registered.' }
    $factorySource = Split-Path -Parent $PSScriptRoot
    $sweepFiles = @(Get-SweepFiles $factorySource)
    # Checkout only after a successful fetch. Never FETCH_HEAD: the rc slot's full fetch in this checkout can rewrite it between
    # the two commands, and its first line is then some other branch (23 Dec: the runtime ran a 6-day-old branch and failed a slot).
    $gitLiteral = $git.Replace("'", "''")
    $runtimeLiteral = $runtime.Replace("'", "''")
    $refreshCommand = "& '$gitLiteral' -C '$runtimeLiteral' fetch --quiet origin develop; if (`$LASTEXITCODE -eq 0) { & '$gitLiteral' -C '$runtimeLiteral' checkout --quiet --detach refs/remotes/origin/develop }; exit `$LASTEXITCODE"
    # Later steps are best-effort; the hidden wrapper retains the watchdog's exit code.
    # --deps: Docker and the Home Stretch agent are restarted through Homestretch-AutoRedeploy; the app and the dashboard are reported.
    $depsList = 'docker,homestretch-agent,homestretch-app,factory-dashboard'
    $taskArguments = @($script, '--act', '--deps', $depsList, '--release-repo', $repo, '--rcslot-dir', $rcslotDir, '--then', $node, $sweepScript, '--root', $repo, '--git-ref', 'origin/develop',
        '--then', 'powershell.exe', '-NoProfile', '-NonInteractive', '-Command', $refreshCommand,
        '--then', $node, $conductScript, '--scheduled', '--root', $runtime,
        '--then', $node, $reportScript, '--write', '--root', $runtime)
    $user = [Security.Principal.WindowsIdentity]::GetCurrent().Name
    $trigger = New-ScheduledTaskTrigger -Once -At (Get-Date).AddMinutes(1) -RepetitionInterval (New-TimeSpan -Minutes 10)
    # After a restart or a log-in the watchdog runs 2 minutes later (network and the password manager need a moment) and then every 5
    # minutes for the first 30 minutes, so a cut-off release is picked up quickly; after that the ten-minute repeat above is all there is,
    # because each run also chains the sweep, a fetch, the conductor and the report. StartWhenAvailable runs a mark that was missed while the
    # PC was off. The task still needs the user logged on (it runs in their session, where Proton Pass is signed in).
    $logonTrigger = New-ScheduledTaskTrigger -AtLogOn -User $user
    $logonTrigger.Delay = 'PT2M'
    $logonTrigger.Repetition = (New-ScheduledTaskTrigger -Once -At (Get-Date) -RepetitionInterval (New-TimeSpan -Minutes 5) -RepetitionDuration (New-TimeSpan -Minutes 30)).Repetition
    $settings = New-ScheduledTaskSettingsSet -ExecutionTimeLimit (New-TimeSpan -Minutes 15) -MultipleInstances IgnoreNew `
        -Hidden -AllowStartIfOnBatteries -DontStopIfGoingOnBatteries -StartWhenAvailable
    $resumeSettings = New-ScheduledTaskSettingsSet -ExecutionTimeLimit (New-TimeSpan -Hours 6) -MultipleInstances IgnoreNew `
        -Hidden -AllowStartIfOnBatteries -DontStopIfGoingOnBatteries
    $principal = New-ScheduledTaskPrincipal -UserId $user -LogonType Interactive -RunLevel Limited

    New-Item -ItemType Directory -Path (Join-Path $code 'lib'), $factoryLib, (Join-Path $destination 'sweep') -Force | Out-Null
    foreach ($file in $files) {
        $source = Join-Path $PSScriptRoot $file
        $target = Join-Path $code $file
        if ($source -ne $target) { Copy-Item -LiteralPath $source -Destination $target -Force }
    }
    if ($hiddenTaskScript -ne (Join-Path $code 'HiddenTask.ps1')) { Copy-Item -LiteralPath $hiddenTaskScript -Destination (Join-Path $code 'HiddenTask.ps1') -Force }
    $launcher = Install-HiddenLauncher
    if (!$launcher.Node -or !(Test-Path -LiteralPath $launcher.Vbs -PathType Leaf) -or
        !(Test-Path -LiteralPath $launcher.RunTask -PathType Leaf) -or
        !(Test-Path -LiteralPath (Join-Path $launcher.Dir 'lib\tasklog.mjs') -PathType Leaf)) {
        throw 'The hidden, logged launcher is incomplete. The task was not registered.'
    }
    $action = New-HiddenTaskAction -Task 'factory-watchdog' -Exe $node -ArgumentList $taskArguments -Launcher $launcher
    $resumeScript = Join-Path $code 'resume-release.mjs'
    $resumeAction = New-HiddenTaskAction -Task 'release-resume' -Exe $node -ArgumentList @($resumeScript, '--release-repo', $repo) -Launcher $launcher
    $pulseAction = New-HiddenTaskAction -Task 'factory-pulse' -Exe $node -ArgumentList @((Join-Path $code 'packet.mjs'), 'advance') -Launcher $launcher
    # Always the runtime's installer (develop), never this copy: the repair installs what develop holds. Windows PowerShell, like the watchdog's
    # own refresh command, so no pwsh install is assumed.
    $refreshArgs = @('-NoProfile', '-NonInteractive', '-ExecutionPolicy', 'Bypass', '-File', (Join-Path $runtime 'tools\factory\watchdog\Install-Watchdog.ps1'), '-Install')
    $refreshAction = New-HiddenTaskAction -Task 'watchdog-refresh' -Exe 'powershell.exe' -ArgumentList $refreshArgs -Launcher $launcher
    $refreshSettings = New-ScheduledTaskSettingsSet -ExecutionTimeLimit (New-TimeSpan -Minutes 10) -MultipleInstances IgnoreNew `
        -Hidden -AllowStartIfOnBatteries -DontStopIfGoingOnBatteries
    $pulseTrigger = New-ScheduledTaskTrigger -Once -At (Get-Date).AddMinutes(1) -RepetitionInterval (New-TimeSpan -Minutes 1)
    $pulseLogon = New-ScheduledTaskTrigger -AtLogOn -User $user
    $pulseLogon.Delay = 'PT1M'
    $pulseSettings = New-ScheduledTaskSettingsSet -ExecutionTimeLimit (New-TimeSpan -Minutes 5) -MultipleInstances IgnoreNew `
        -Hidden -AllowStartIfOnBatteries -DontStopIfGoingOnBatteries -StartWhenAvailable
    $sourceUtility = Join-Path (Split-Path -Parent $PSScriptRoot) 'lib\cli-util.mjs'
    if ($sourceUtility -ne $utility) { Copy-Item -LiteralPath $sourceUtility -Destination $utility -Force }
    foreach ($file in $sweepFiles) {
        $source = Join-Path $factorySource $file
        $target = Join-Path $destination $file
        New-Item -ItemType Directory -Path (Split-Path -Parent $target) -Force | Out-Null
        if ($source -ne $target) { Copy-Item -LiteralPath $source -Destination $target -Force }
    }
    # Paths are repository-relative so a deleted installer worktree does not
    # affect drift checks. Reinstalling from the installed copy keeps that mapping.
    $repoFactory = if ([IO.Path]::GetFullPath($factorySource).TrimEnd('\', '/') -ieq [IO.Path]::GetFullPath($destination).TrimEnd('\', '/')) {
        Join-Path $repo 'tools\factory'
    } else { $factorySource }
    $repoBase = [Uri]::new(([IO.Path]::GetFullPath((Split-Path -Parent (Split-Path -Parent $repoFactory))).TrimEnd('\', '/') + [IO.Path]::DirectorySeparatorChar), [UriKind]::Absolute)
    $hashPairs = @()
    foreach ($file in $files) {
        $hashPairs += @{ source = (Join-Path (Join-Path $repoFactory 'watchdog') $file); installed = (Join-Path $code $file); repoPath = "tools/factory/watchdog/$($file.Replace('\', '/'))" }
    }
    foreach ($file in $sweepFiles) {
        $sourcePath = [IO.Path]::GetFullPath((Join-Path $repoFactory $file))
        $repoPath = [Uri]::UnescapeDataString($repoBase.MakeRelativeUri([Uri]::new($sourcePath, [UriKind]::Absolute)).ToString())
        $hashPairs += @{ source = (Join-Path $repoFactory $file); installed = (Join-Path $destination $file); repoPath = $repoPath; sweep = $true; sweepPath = $file }
    }
    $hashPairs += @{ source = (Join-Path $repoFactory 'tasklog\HiddenTask.ps1'); installed = (Join-Path $code 'HiddenTask.ps1'); repoPath = 'tools/factory/tasklog/HiddenTask.ps1' }
    foreach ($file in (Get-HiddenLauncherFiles)) {
        $hashPairs += @{ source = (Join-Path (Join-Path $repoFactory 'tasklog') $file); installed = (Join-Path $launcher.Dir $file); repoPath = "tools/factory/tasklog/$($file.Replace('\', '/'))" }
    }
    $hashEntries = @($hashPairs | ForEach-Object {
        $installedHash = (Get-FileHash -LiteralPath $_.installed -Algorithm SHA256).Hash.ToLowerInvariant()
        $_.sha256 = $installedHash
        $_
    })
    # A detached worktree stores its commit directly in its private HEAD file.
    $runtimeHead = $null
    try {
        $gitFile = (Get-Content -LiteralPath (Join-Path $runtime '.git') -Raw).Trim()
        if ($gitFile -match '^gitdir:\s*(.+)$') {
            $gitDir = $Matches[1]
            if (![IO.Path]::IsPathRooted($gitDir)) { $gitDir = Join-Path $runtime $gitDir }
            $head = (Get-Content -LiteralPath (Join-Path $gitDir 'HEAD') -Raw).Trim()
            if ($head -match '^[a-fA-F0-9]{40,64}$') { $runtimeHead = $head.ToLowerInvariant() }
        }
    } catch { }
    @{ schema = 1; runtimeHead = $runtimeHead; files = $hashEntries } | ConvertTo-Json -Depth 5 | Set-Content -LiteralPath $manifestFile -Encoding UTF8
    Register-ScheduledTask -TaskName $taskName -TaskPath $taskPath -Action $action -Trigger @($trigger, $logonTrigger) `
        -Settings $settings -Principal $principal -Force | Out-Null
    Register-ScheduledTask -TaskName $resumeTaskName -TaskPath $taskPath -Action $resumeAction `
        -Settings $resumeSettings -Principal $principal -Force | Out-Null
    Register-ScheduledTask -TaskName $pulseTaskName -TaskPath $taskPath -Action $pulseAction -Trigger @($pulseTrigger, $pulseLogon) `
        -Settings $pulseSettings -Principal $principal -Force | Out-Null
    Register-ScheduledTask -TaskName $refreshTaskName -TaskPath $taskPath -Action $refreshAction `
        -Settings $refreshSettings -Principal $principal -Force | Out-Null
    Write-Output "Installed $taskName using $script, $resumeTaskName (on demand) for a release that was cut off, $pulseTaskName (every minute) for work packets, and $refreshTaskName (on demand) to repair installed-file drift."
}
