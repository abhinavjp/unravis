[CmdletBinding(SupportsShouldProcess)]
param(
    [Parameter(Mandatory, ParameterSetName = 'Install')][switch]$Install,
    [Parameter(Mandatory, ParameterSetName = 'Uninstall')][switch]$Uninstall,
    [Parameter(Mandatory, ParameterSetName = 'Status')][switch]$Status
)

$ErrorActionPreference = 'Stop'
$taskName = 'Unravis-FactoryWatchdog'
$destination = Join-Path $env:LOCALAPPDATA 'Unravis\factory\watchdog'
$code = Join-Path $destination 'watchdog'
$taskPath = '\'
$files = @(
    'watchdog.mjs', 'Install-Watchdog.ps1', 'README.md',
    'lib\paths.mjs', 'lib\signals.mjs', 'lib\classify.mjs', 'lib\episodes.mjs',
    'lib\actions.mjs', 'lib\transcript-tail.mjs'
)
$factoryLib = Join-Path $destination 'lib'
$utility = Join-Path $factoryLib 'cli-util.mjs'
# The hub-job sweep (tools/factory/sweep) runs in the same task right after the watchdog: no second task. Paths are relative to tools/factory
# and keep their layout under $destination so the sweep's relative imports resolve.
$sweepFiles = @(
    'lib\ledger.mjs', 'lib\state.mjs', 'stages.json', 'ledger-hub.mjs',
    'sweep\sweep.mjs', 'sweep\hub-jobs.mjs', 'sweep\status.mjs'
)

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
    # The main checkout (not a worktree that may be deleted) is where the sweep reads origin/develop from.
    $common = (& git -C $PSScriptRoot rev-parse --path-format=absolute --git-common-dir) -join ''
    $repo = if ($LASTEXITCODE -eq 0 -and $common) { Split-Path -Parent $common } else { $null }
    if (!$repo) { throw 'Cannot find the main checkout for the sweep and conductor. Nothing was installed.' }
    $sweepScript = Join-Path $destination 'sweep\sweep.mjs'
    # Run the conductor from the main checkout so its code and autonomy level are read on each pass.
    $conductScript = Join-Path $repo 'tools\factory\conduct\conduct.mjs'
    if (!(Test-Path -LiteralPath $conductScript -PathType Leaf)) { throw 'The conductor is missing from the main checkout. Nothing was installed.' }
    # Later steps are best-effort; the hidden wrapper retains the watchdog's exit code.
    $taskArguments = @($script, '--act', '--then', $node, $sweepScript, '--root', $repo, '--git-ref', 'origin/develop',
        '--then', $node, $conductScript, '--scheduled', '--root', $repo)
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
    Register-ScheduledTask -TaskName $taskName -TaskPath $taskPath -Action $action -Trigger $trigger `
        -Settings $settings -Principal $principal -Force | Out-Null
    Write-Output "Installed $taskName using $script."
}
