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
        foreach ($file in (@($files | ForEach-Object { Join-Path $code $_ }) + $utility)) {
            if (Test-Path -LiteralPath $file -PathType Leaf) { Remove-Item -LiteralPath $file }
        }
        foreach ($dir in @((Join-Path $code 'lib'), $code, $factoryLib, $destination)) {
            if ((Test-Path -LiteralPath $dir -PathType Container) -and !(Get-ChildItem -LiteralPath $dir -Force)) {
                Remove-Item -LiteralPath $dir
            }
        }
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
    $powershell = Join-Path $PSHOME 'powershell.exe'
    if (!(Test-Path -LiteralPath $powershell -PathType Leaf)) { $powershell = Join-Path $PSHOME 'pwsh.exe' }
    $script = Join-Path $code 'watchdog.mjs'
    $command = "& '$($node.Replace("'", "''"))' '$($script.Replace("'", "''"))' --act; exit " + '$LASTEXITCODE'
    $arguments = '-NoProfile -NonInteractive -WindowStyle Hidden -Command "' + $command + '"'
    $action = New-ScheduledTaskAction -Execute $powershell -Argument $arguments
    $trigger = New-ScheduledTaskTrigger -Once -At (Get-Date).AddMinutes(1) -RepetitionInterval (New-TimeSpan -Minutes 10)
    $settings = New-ScheduledTaskSettingsSet -ExecutionTimeLimit (New-TimeSpan -Minutes 5) -MultipleInstances IgnoreNew `
        -Hidden -AllowStartIfOnBatteries -DontStopIfGoingOnBatteries
    $user = [Security.Principal.WindowsIdentity]::GetCurrent().Name
    $principal = New-ScheduledTaskPrincipal -UserId $user -LogonType Interactive -RunLevel Limited

    New-Item -ItemType Directory -Path (Join-Path $code 'lib'), $factoryLib -Force | Out-Null
    foreach ($file in $files) {
        $source = Join-Path $PSScriptRoot $file
        $target = Join-Path $code $file
        if ($source -ne $target) { Copy-Item -LiteralPath $source -Destination $target -Force }
    }
    $sourceUtility = Join-Path (Split-Path -Parent $PSScriptRoot) 'lib\cli-util.mjs'
    if ($sourceUtility -ne $utility) { Copy-Item -LiteralPath $sourceUtility -Destination $utility -Force }
    Register-ScheduledTask -TaskName $taskName -TaskPath $taskPath -Action $action -Trigger $trigger `
        -Settings $settings -Principal $principal -Force | Out-Null
    Write-Output "Installed $taskName using $script."
}
