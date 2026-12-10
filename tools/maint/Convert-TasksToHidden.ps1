#Requires -Version 7
<#
.SYNOPSIS
  Makes the ALREADY INSTALLED scheduled tasks of this repository run hidden and logged, without re-running their installers.

.DESCRIPTION
  For each of Unravis-FactoryWatchdog, Unravis-Housekeeping, Unravis-DiskSweep, 'Unravis rc slot', Unravis-CleanScratch and
  Homestretch-AutoRedeploy: when the task exists and its action does not run wscript.exe, the action is rewritten (Set-ScheduledTask) so that the
  SAME command (the original Execute and Arguments, the arguments split with the Windows command-line rules, a -WindowStyle Hidden switch kept)
  runs through the hidden launcher (tools/factory/tasklog): no console window, output in %LOCALAPPDATA%\Unravis\factory\logs\<task>.log.
  Settings.Hidden is set; triggers, principal and every other setting stay. A task that does not exist is reported and NEVER registered.
  The original action of every converted task is first saved in %LOCALAPPDATA%\Unravis\factory\tasklog\original-actions.json.
  One line per task is written to the output.

  Log task names: watchdog -> factory-watchdog, housekeeping, disk-sweep, rc-slot, clean-scratch, hs-auto-redeploy.

.PARAMETER Undo  Put the saved original actions (and the saved Hidden flag) back, then drop them from original-actions.json.
.NOTES
  -WhatIf shows what would change and writes nothing.
#>
[CmdletBinding(SupportsShouldProcess)]
param(
    [switch]$Undo
)

# HiddenTask.ps1: next to this script when installed, else in tools/factory/tasklog.
$script:HiddenTaskScript = @((Join-Path $PSScriptRoot 'HiddenTask.ps1'), (Join-Path $PSScriptRoot '..\factory\tasklog\HiddenTask.ps1')) |
    Where-Object { Test-Path -LiteralPath $_ -PathType Leaf } | Select-Object -First 1
if ($script:HiddenTaskScript) { . $script:HiddenTaskScript }

# Scheduled task name -> log task name (the shared contract).
function Get-HiddenConversionTargets {
    return @(
        [pscustomobject]@{ Name = 'Unravis-FactoryWatchdog'; Log = 'factory-watchdog' }
        [pscustomobject]@{ Name = 'Unravis-Housekeeping'; Log = 'housekeeping' }
        [pscustomobject]@{ Name = 'Unravis-DiskSweep'; Log = 'disk-sweep' }
        [pscustomobject]@{ Name = 'Unravis rc slot'; Log = 'rc-slot' }
        [pscustomobject]@{ Name = 'Unravis-CleanScratch'; Log = 'clean-scratch' }
        [pscustomobject]@{ Name = 'Homestretch-AutoRedeploy'; Log = 'hs-auto-redeploy' }
    )
}

# The task cmdlets are reached only through these two wrappers. Tests put scriptblocks into $script:TaskApi (Get, Set) so that they can never
# see or change a real scheduled task of the PC; by default the real Get-ScheduledTask / Set-ScheduledTask run.
if (-not $script:TaskApi) { $script:TaskApi = @{ Get = $null; Set = $null } }
function Get-TaskForConversion {
    param([string]$Name)
    if ($script:TaskApi.Get) { return @(& $script:TaskApi.Get $Name) }
    return @(Get-ScheduledTask -TaskName $Name -ErrorAction SilentlyContinue)
}
function Set-TaskForConversion {
    param([string]$TaskName, [string]$TaskPath, $Action, $Settings)
    $p = @{ TaskName = $TaskName; TaskPath = $TaskPath; Settings = $Settings }
    if ($PSBoundParameters.ContainsKey('Action')) { $p.Action = $Action }
    if ($script:TaskApi.Set) { & $script:TaskApi.Set $p; return }
    Set-ScheduledTask @p | Out-Null
}

function Get-OriginalActionsPath { return (Join-Path (Get-HiddenLauncherDir) 'original-actions.json') }

# Read-OriginalActions: the saved originals as an ordered hashtable keyed by task path + name ('\Unravis-Housekeeping').
function Read-OriginalActions {
    $map = [ordered]@{}
    $path = Get-OriginalActionsPath
    if (-not (Test-Path -LiteralPath $path -PathType Leaf)) { return $map }
    try {
        $json = Get-Content -LiteralPath $path -Raw | ConvertFrom-Json
        if ($null -eq $json) { throw 'Empty original-actions.json' }
        foreach ($p in $json.PSObject.Properties) { $map[$p.Name] = $p.Value }
        return $map
    } catch {
        $stamp = (Get-Date).ToString('yyyyMMddHHmmss')
        $backup = Join-Path (Split-Path -Parent $path) "original-actions.corrupt-$stamp.json"
        Copy-Item -LiteralPath $path -Destination $backup -Force
        Write-Warning "Corrupt original-actions.json copied to $backup; treating as empty."
        return [ordered]@{}
    }
}

function Write-OriginalActions {
    param($Map)
    $path = Get-OriginalActionsPath
    New-Item -ItemType Directory -Force -Path (Split-Path -Parent $path) | Out-Null
    $tmp = $path + '.tmp'
    [IO.File]::WriteAllText($tmp, ($Map | ConvertTo-Json -Depth 6), [Text.UTF8Encoding]::new($false))
    Move-Item -LiteralPath $tmp -Destination $path -Force
}

# ConvertTo-OriginalActionRecord: what is saved for one action (everything needed to put it back).
function ConvertTo-OriginalActionRecord {
    param($Action)
    return [ordered]@{ Execute = [string]$Action.Execute; Arguments = [string]$Action.Arguments; WorkingDirectory = [string]$Action.WorkingDirectory }
}

# Split-OriginalCommand: the executable (outer quotes removed) and the argument list of an action, with the Windows command-line rules.
function Split-OriginalCommand {
    param([string]$Execute, [string]$Arguments)
    $exe = ([string]$Execute).Trim()
    if ($exe.Length -ge 2 -and $exe.StartsWith('"') -and $exe.EndsWith('"')) { $exe = $exe.Substring(1, $exe.Length - 2) }
    return [pscustomobject]@{ Exe = $exe; ArgumentList = @(Split-HiddenArgumentLine ([string]$Arguments)) }
}

function Test-IsWscriptAction { param($Action) return ((([string]$Action.Execute).Trim().Trim('"') -replace '/', '\') -split '\\')[-1] -ieq 'wscript.exe' }

# Convert-TasksToHidden: one output line per task. Honours -WhatIf (a function with SupportsShouldProcess inherits it from the script).
function Convert-TasksToHidden {
    [CmdletBinding(SupportsShouldProcess)]
    param([switch]$Undo)
    if (-not $script:HiddenTaskScript -and -not (Get-Command Install-HiddenLauncher -ErrorAction SilentlyContinue)) {
        throw 'HiddenTask.ps1 was not found next to this script or in tools/factory/tasklog.'
    }
    $saved = Read-OriginalActions
    $launcher = $null
    foreach ($target in (Get-HiddenConversionTargets)) {
        $tasks = @(Get-TaskForConversion $target.Name)
        if ($tasks.Count -eq 0) { Write-Output "$($target.Name): not installed, nothing to do"; continue }
        foreach ($task in $tasks) {
            $key = ([string]$task.TaskPath).TrimEnd('\') + '\' + $task.TaskName
            $label = $target.Name
            try {
                if ($Undo) {
                    if (-not $saved.Contains($key)) { Write-Output "${label}: no saved original action, left as it is"; continue }
                    $rec = $saved[$key]
                    if (-not $PSCmdlet.ShouldProcess($label, 'Restore the original action')) { Write-Output "${label}: would restore the original action ($($rec.Actions[0].Execute))"; continue }
                    $actions = @($rec.Actions | ForEach-Object {
                            $a = @{ Execute = [string]$_.Execute }
                            if ([string]$_.Arguments) { $a.Argument = [string]$_.Arguments }
                            if ([string]$_.WorkingDirectory) { $a.WorkingDirectory = [string]$_.WorkingDirectory }
                            # hidden-windows: allow -Undo restores the ORIGINAL action on purpose (it was not hidden before the conversion)
                            New-ScheduledTaskAction @a
                        })
                    $settings = $task.Settings
                    $settings.Hidden = [bool]$rec.Hidden
                    Set-TaskForConversion -TaskName $task.TaskName -TaskPath $task.TaskPath -Action $actions -Settings $settings
                    $saved.Remove($key)
                    Write-OriginalActions $saved
                    Write-Output "${label}: restored the original action"
                    continue
                }
                $current = @($task.Actions)
                if ($current.Count -eq 0 -or -not @($current | Where-Object { -not (Test-IsWscriptAction $_) }).Count) {
                    # Already hidden through wscript; only make sure the task itself is flagged hidden.
                    if ($task.Settings.Hidden) { Write-Output "${label}: already hidden, left as it is"; continue }
                    if (-not $PSCmdlet.ShouldProcess($label, 'Set Settings.Hidden')) { Write-Output "${label}: would set Settings.Hidden"; continue }
                    $settings = $task.Settings; $settings.Hidden = $true
                    Set-TaskForConversion -TaskName $task.TaskName -TaskPath $task.TaskPath -Settings $settings
                    Write-Output "${label}: action already hidden, task flagged hidden"
                    continue
                }
                if (-not $PSCmdlet.ShouldProcess($label, "Run through the hidden launcher (log $($target.Log))")) {
                    Write-Output "${label}: would convert to a hidden, logged action (log $($target.Log)): $($current[0].Execute) $($current[0].Arguments)"
                    continue
                }
                if (-not $launcher) { $launcher = Install-HiddenLauncher }
                # The originals are saved BEFORE anything is changed, and an earlier saved original is never overwritten by a later one.
                if (-not $saved.Contains($key)) {
                    $saved[$key] = [ordered]@{
                        Saved   = [datetime]::UtcNow.ToString('o')
                        Hidden  = [bool]$task.Settings.Hidden
                        Actions = @($current | ForEach-Object { ConvertTo-OriginalActionRecord $_ })
                    }
                    Write-OriginalActions $saved
                }
                $new = @()
                foreach ($a in $current) {
                    if (Test-IsWscriptAction $a) { $new += $a; continue }
                    $cmd = Split-OriginalCommand -Execute $a.Execute -Arguments $a.Arguments
                    $h = New-HiddenTaskAction -Task $target.Log -Exe $cmd.Exe -ArgumentList $cmd.ArgumentList -Launcher $launcher
                    if ([string]$a.WorkingDirectory) { $h.WorkingDirectory = [string]$a.WorkingDirectory }
                    $new += $h
                }
                $settings = $task.Settings
                $settings.Hidden = $true
                Set-TaskForConversion -TaskName $task.TaskName -TaskPath $task.TaskPath -Action $new -Settings $settings
                Write-Output "${label}: converted to a hidden, logged action (log $($target.Log))"
            } catch {
                Write-Output "${label}: FAILED, left as it was: $($_.Exception.Message -replace '\s+', ' ')"
            }
        }
    }
}

# ---- Main. Dot-sourcing (the tests) only defines the functions.
if ($MyInvocation.InvocationName -ne '.') {
    $ErrorActionPreference = 'Stop'
    Convert-TasksToHidden -Undo:$Undo
}
