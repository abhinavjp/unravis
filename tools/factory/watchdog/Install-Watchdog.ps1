[CmdletBinding(SupportsShouldProcess)]
param(
    [Parameter(Mandatory, ParameterSetName = 'Install')][switch]$Install,
    [Parameter(Mandatory, ParameterSetName = 'Uninstall')][switch]$Uninstall,
    [Parameter(Mandatory, ParameterSetName = 'Status')][switch]$Status
)

$ErrorActionPreference = 'Stop'
$taskName = 'Unravis-FactoryWatchdog'
$destination = Join-Path $env:LOCALAPPDATA 'Unravis\factory\watchdog'
$runtime = Join-Path $env:LOCALAPPDATA 'Unravis\factory\runtime'
$code = Join-Path $destination 'watchdog'
$taskPath = '\'
$files = @(
    'watchdog.mjs', 'Install-Watchdog.ps1', 'README.md',
    'lib\paths.mjs', 'lib\signals.mjs', 'lib\classify.mjs', 'lib\episodes.mjs',
    'lib\actions.mjs', 'lib\transcript-tail.mjs'
)
$factoryLib = Join-Path $destination 'lib'
$utility = Join-Path $factoryLib 'cli-util.mjs'
$manifestFile = Join-Path $destination 'install-hashes.json'
# The hub-job sweep (tools/factory/sweep) runs in the same task right after the watchdog: no second task. Paths are relative to tools/factory
# and keep their layout under $destination so the sweep's relative imports resolve.
$sweepFiles = @(
    'lib\ledger.mjs', 'lib\state.mjs', 'stages.json', 'ledger-hub.mjs',
    'sweep\sweep.mjs', 'sweep\hub-jobs.mjs', 'sweep\status.mjs'
)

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
    return
}

if ($Uninstall) {
    if ($PSCmdlet.ShouldProcess($taskName, "Unregister task and remove installed watchdog files from $destination")) {
        if (Get-ScheduledTask -TaskName $taskName -TaskPath $taskPath -ErrorAction SilentlyContinue) {
            Unregister-ScheduledTask -TaskName $taskName -TaskPath $taskPath -Confirm:$false
        }
        foreach ($file in (@($files | ForEach-Object { Join-Path $code $_ }) + $utility + (Join-Path $code 'HiddenTask.ps1'))) {
            if (Test-Path -LiteralPath $file -PathType Leaf) { Remove-Item -LiteralPath $file }
        }
        foreach ($file in ($sweepFiles | ForEach-Object { Join-Path $destination $_ })) {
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
    # Checkout only after a successful fetch: an old FETCH_HEAD must never replace the last good runtime.
    $gitLiteral = $git.Replace("'", "''")
    $runtimeLiteral = $runtime.Replace("'", "''")
    $refreshCommand = "& '$gitLiteral' -C '$runtimeLiteral' fetch --quiet origin develop; if (`$LASTEXITCODE -eq 0) { & '$gitLiteral' -C '$runtimeLiteral' checkout --quiet --detach FETCH_HEAD }; exit `$LASTEXITCODE"
    # Later steps are best-effort; the hidden wrapper retains the watchdog's exit code.
    $taskArguments = @($script, '--act', '--then', $node, $sweepScript, '--root', $repo, '--git-ref', 'origin/develop',
        '--then', 'powershell.exe', '-NoProfile', '-NonInteractive', '-Command', $refreshCommand,
        '--then', $node, $conductScript, '--scheduled', '--root', $runtime)
    $trigger = New-ScheduledTaskTrigger -Once -At (Get-Date).AddMinutes(1) -RepetitionInterval (New-TimeSpan -Minutes 10)
    $settings = New-ScheduledTaskSettingsSet -ExecutionTimeLimit (New-TimeSpan -Minutes 5) -MultipleInstances IgnoreNew `
        -Hidden -AllowStartIfOnBatteries -DontStopIfGoingOnBatteries
    $user = [Security.Principal.WindowsIdentity]::GetCurrent().Name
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
    $sourceUtility = Join-Path (Split-Path -Parent $PSScriptRoot) 'lib\cli-util.mjs'
    if ($sourceUtility -ne $utility) { Copy-Item -LiteralPath $sourceUtility -Destination $utility -Force }
    $factorySource = Split-Path -Parent $PSScriptRoot
    foreach ($file in $sweepFiles) {
        $source = Join-Path $factorySource $file
        $target = Join-Path $destination $file
        if ($source -ne $target) { Copy-Item -LiteralPath $source -Destination $target -Force }
    }
    # Keep the source paths as well as the installed hashes: either side changing
    # after installation is drift. Reinstalling from the installed script must
    # still compare against the real repository, not against itself.
    $repoFactory = if ([IO.Path]::GetFullPath($factorySource).TrimEnd('\', '/') -ieq [IO.Path]::GetFullPath($destination).TrimEnd('\', '/')) {
        Join-Path $repo 'tools\factory'
    } else { $factorySource }
    $hashPairs = @()
    foreach ($file in $files) {
        $hashPairs += @{ source = (Join-Path (Join-Path $repoFactory 'watchdog') $file); installed = (Join-Path $code $file) }
    }
    $hashPairs += @{ source = (Join-Path $repoFactory 'lib\cli-util.mjs'); installed = $utility }
    foreach ($file in $sweepFiles) {
        $hashPairs += @{ source = (Join-Path $repoFactory $file); installed = (Join-Path $destination $file) }
    }
    $hashPairs += @{ source = (Join-Path $repoFactory 'tasklog\HiddenTask.ps1'); installed = (Join-Path $code 'HiddenTask.ps1') }
    foreach ($file in (Get-HiddenLauncherFiles)) {
        $hashPairs += @{ source = (Join-Path (Join-Path $repoFactory 'tasklog') $file); installed = (Join-Path $launcher.Dir $file) }
    }
    $hashEntries = @($hashPairs | ForEach-Object {
        $sourceHash = (Get-FileHash -LiteralPath $_.source -Algorithm SHA256).Hash.ToLowerInvariant()
        $installedHash = (Get-FileHash -LiteralPath $_.installed -Algorithm SHA256).Hash.ToLowerInvariant()
        if ($sourceHash -ne $installedHash) { throw "Installed task differs from repository: $($_.source)" }
        @{ source = $_.source; installed = $_.installed; sha256 = $sourceHash }
    })
    @{ schema = 1; files = $hashEntries } | ConvertTo-Json -Depth 5 | Set-Content -LiteralPath $manifestFile -Encoding UTF8
    Register-ScheduledTask -TaskName $taskName -TaskPath $taskPath -Action $action -Trigger $trigger `
        -Settings $settings -Principal $principal -Force | Out-Null
    Write-Output "Installed $taskName using $script."
}
