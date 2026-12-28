<#
.SYNOPSIS
  Starts the Unravis Factory status page hidden and opens it. Read-only, no AI, bound to 127.0.0.1.
.DESCRIPTION
  Start-Dashboard.ps1            start the page if it is not already answering, then open it in the default browser
  Start-Dashboard.ps1 -NoOpen    start only (the logon task uses this)
  Start-Dashboard.ps1 -Install   register a per-user logon task named Unravis-FactoryDashboard (same pattern as Install-Watchdog.ps1)
  Start-Dashboard.ps1 -Status    say whether the page answers
  Start-Dashboard.ps1 -Uninstall remove the logon task
  The page is served from the factory runtime checkout (%LOCALAPPDATA%\Unravis\factory\runtime, kept on origin/develop by the watchdog)
  when it has the page, else from this checkout; --supervise restarts it after a crash and when the runtime moves.
  The page is http://127.0.0.1:8791/ unless -Port or UNRAVIS_DASHBOARD_PORT says otherwise.
#>
[CmdletBinding(SupportsShouldProcess)]
param(
    [switch]$Install,
    [switch]$Uninstall,
    [switch]$Status,
    [switch]$NoOpen,
    [int]$Port = $(if ($env:UNRAVIS_DASHBOARD_PORT) { [int]$env:UNRAVIS_DASHBOARD_PORT } else { 8791 })
)

$ErrorActionPreference = 'Stop'
$taskName = 'Unravis-FactoryDashboard'
$taskPath = '\'
$server = Join-Path $PSScriptRoot 'server.mjs'
$merged = Join-Path $env:LOCALAPPDATA 'Unravis\factory\runtime\tools\factory\dashboard\server.mjs'
if (Test-Path -LiteralPath $merged -PathType Leaf) { $server = $merged }
# Always passed: an older server.mjs ignores it, and the registered task must supervise once the runtime moves on.
$serverArgs = @($server, '--port', "$Port", '--supervise')
$url = "http://127.0.0.1:$Port/"
# HiddenTask.ps1 (tools/factory/tasklog) keeps every console window away; it is next to the factory folders in the repository.
$hiddenTaskScript = @((Join-Path $PSScriptRoot 'HiddenTask.ps1'), (Join-Path (Split-Path -Parent $PSScriptRoot) 'tasklog\HiddenTask.ps1')) |
    Where-Object { Test-Path -LiteralPath $_ -PathType Leaf } | Select-Object -First 1
if ($hiddenTaskScript) { . $hiddenTaskScript }

# Any program on this PC can take the port first. Only one that runs as this user is the status page; a program whose user cannot be read is not.
function Test-PortIsMine {
    $listeners = @(Get-NetTCPConnection -LocalPort $Port -State Listen -ErrorAction SilentlyContinue)
    if (-not $listeners) { return $false }
    $me = [Security.Principal.WindowsIdentity]::GetCurrent().User.Value
    foreach ($id in @($listeners.OwningProcess | Select-Object -Unique)) {
        $p = Get-CimInstance Win32_Process -Filter "ProcessId=$id" -ErrorAction SilentlyContinue
        if (-not $p -or (Invoke-CimMethod -InputObject $p -MethodName GetOwnerSid -ErrorAction SilentlyContinue).Sid -ne $me) { return $false }
    }
    return $true
}

function Test-DashboardUp {
    try {
        if (-not (Test-PortIsMine)) { return $false }
        $r = Invoke-WebRequest -Uri ($url + 'healthz') -UseBasicParsing -TimeoutSec 3 -Headers @{ Host = "127.0.0.1:$Port" }
        return ($r.StatusCode -eq 200)
    } catch { return $false }
}

# A page started before --supervise existed has no /api/version. It holds the port, so the merged page cannot start; say which process.
function Get-OldPageWarning {
    if (-not (Test-DashboardUp)) { return $null }
    try { $null = Invoke-WebRequest -Uri ($url + 'api/version') -UseBasicParsing -TimeoutSec 3; return $null } catch { }
    $owner = (Get-NetTCPConnection -State Listen -LocalPort $Port -ErrorAction SilentlyContinue | Select-Object -First 1).OwningProcess
    return "An older status page (process $owner) holds port $Port. Stop it with: Stop-Process -Id $owner ; then: Start-ScheduledTask -TaskName $taskName"
}

if ($Status) {
    $old = Get-OldPageWarning
    if ($old) { Write-Output $old }
    if (Test-DashboardUp) { Write-Output "The Factory status page answers at $url" } else { Write-Output "The Factory status page does not answer at $url" }
    $task = Get-ScheduledTask -TaskName $taskName -TaskPath $taskPath -ErrorAction SilentlyContinue
    if ($task) { Write-Output "$taskName is $($task.State)." } else { Write-Output "$taskName is not installed." }
    return
}

if ($Uninstall) {
    if ($PSCmdlet.ShouldProcess($taskName, 'Unregister the logon task')) {
        if (Get-ScheduledTask -TaskName $taskName -TaskPath $taskPath -ErrorAction SilentlyContinue) {
            Unregister-ScheduledTask -TaskName $taskName -TaskPath $taskPath -Confirm:$false
        }
        Write-Output "Uninstalled $taskName."
    }
    return
}

$node = (Get-Command node.exe -CommandType Application -ErrorAction Stop | Select-Object -First 1).Source
$versionText = (& $node --version) -join ''
if ($versionText -notmatch '^v(\d+)\.(\d+)' -or [version]::new([int]$Matches[1], [int]$Matches[2]) -lt [version]'22.1') {
    throw "Node 22.1 or later is required; found $versionText."
}

if ($Install) {
    if (-not $hiddenTaskScript) { throw 'HiddenTask.ps1 was not found in tools/factory/tasklog. Nothing was installed.' }
    if ($PSCmdlet.ShouldProcess($taskName, "Register a per-user logon task that runs $server hidden on port $Port")) {
        $launcher = Install-HiddenLauncher
        if (-not $launcher.Node -or -not (Test-Path -LiteralPath $launcher.Vbs -PathType Leaf)) { throw 'The hidden, logged launcher is incomplete. The task was not registered.' }
        $action = New-HiddenTaskAction -Task 'factory-dashboard' -Exe $node -ArgumentList $serverArgs -Launcher $launcher
        $user = [Security.Principal.WindowsIdentity]::GetCurrent().Name
        $trigger = New-ScheduledTaskTrigger -AtLogOn -User $user
        $trigger.Delay = 'PT1M'
        # The page is a server: no time limit, one copy only, restart it if it dies.
        $settings = New-ScheduledTaskSettingsSet -ExecutionTimeLimit ([TimeSpan]::Zero) -MultipleInstances IgnoreNew -Hidden `
            -AllowStartIfOnBatteries -DontStopIfGoingOnBatteries -RestartCount 3 -RestartInterval (New-TimeSpan -Minutes 1)
        $principal = New-ScheduledTaskPrincipal -UserId $user -LogonType Interactive -RunLevel Limited
        Register-ScheduledTask -TaskName $taskName -TaskPath $taskPath -Action $action -Trigger $trigger -Settings $settings -Principal $principal -Force | Out-Null
        Write-Output "Installed ${taskName}: starts hidden at log-on, serves $url from $server"
        $old = Get-OldPageWarning
        if ($old) { Write-Output $old } else { Start-ScheduledTask -TaskName $taskName -TaskPath $taskPath }
    }
    return
}

$old = Get-OldPageWarning
if ($old) { Write-Warning $old }
if (-not (Test-DashboardUp)) {
    if ($hiddenTaskScript) {
        $processId = Start-HiddenDetached -FilePath $node -ArgumentList $serverArgs -WorkingDirectory $PSScriptRoot
        if ($processId -le 0) { throw 'Could not start the status page.' }
    } else {
        # hidden-windows: allow fallback when the shared launcher is absent; the window style is Hidden
        Start-Process -FilePath $node -ArgumentList $serverArgs -WindowStyle Hidden | Out-Null
    }
    $deadline = (Get-Date).AddSeconds(20)
    while (-not (Test-DashboardUp) -and (Get-Date) -lt $deadline) { Start-Sleep -Milliseconds 300 }
    if (-not (Test-DashboardUp)) { throw "The status page did not answer at $url within 20 seconds (is the port in use by something else?)." }
}
Write-Output "Unravis Factory status page: $url"
# hidden-windows: allow opens the page in the default browser, a GUI program, not a console
if (-not $NoOpen) { Start-Process $url }
