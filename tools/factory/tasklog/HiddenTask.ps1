<#
.SYNOPSIS
  Helpers (dot-source this file) so that no console window ever shows for an unattended task, hook or child process on Windows.

.DESCRIPTION
  Scheduled tasks run  wscript.exe //B //Nologo hidden-launch.vbs node run-task.mjs --task <name> -- <exe> <args>  : wscript is a GUI program (no
  console), the VBS script runs the line with window style 0, and run-task.mjs spawns every step with windowsHide and piped output, writing it to
  %LOCALAPPDATA%\Unravis\factory\logs\<task>.log. This file holds the PowerShell side:
    Install-HiddenLauncher       copy run-task.mjs, lib\tasklog.mjs and hidden-launch.vbs (the folder next to this file) to the installed folder
    Remove-HiddenLauncher        remove them again, unless another task still uses them
    New-HiddenTaskAction         the ScheduledTask action for a command (hidden + logged), with a hidden-only fallback when node.exe is missing
    Get-TaskVisibilityProblems   why an action would show a console (empty when fine)
    Start-HiddenProcess          run a program without a console, wait, return its exit code (kills the tree on timeout)
    Start-HiddenDetached         start a program without a console and return at once (fire and forget)
    ConvertTo-HiddenArgumentLine / Split-HiddenArgumentLine   Windows command-line quoting and its inverse
  Works dot-sourced from the repository (tools/factory/tasklog) or from an installed copy next to the installing script.
#>

$script:HiddenTaskRoot = $PSScriptRoot

# The installed wrapper folder (the contract shared with run-task.mjs): %LOCALAPPDATA%\Unravis\factory\tasklog
function Get-HiddenLauncherDir {
    $local = if ($env:LOCALAPPDATA) { $env:LOCALAPPDATA } else { Join-Path ([Environment]::GetFolderPath('UserProfile')) 'AppData\Local' }
    return (Join-Path $local 'Unravis\factory\tasklog')
}

function Get-HiddenLauncherFiles { return @('run-task.mjs', 'lib\tasklog.mjs', 'hidden-launch.vbs') }

# Quote one argument with the Windows rules (CommandLineToArgvW): quotes only when it is empty or holds white space or a quote; backslashes
# before a quote are doubled and the quote is escaped as \" .
function ConvertTo-HiddenArgument {
    param([AllowEmptyString()][string]$Argument)
    if ($Argument.Length -gt 0 -and $Argument -notmatch '[\s"]') { return $Argument }
    $sb = [Text.StringBuilder]::new()
    [void]$sb.Append('"')
    $slashes = 0
    foreach ($c in $Argument.ToCharArray()) {
        if ($c -eq [char]92) { $slashes++; continue }
        if ($c -eq [char]34) {
            [void]$sb.Append([char]92, $slashes * 2 + 1)
            [void]$sb.Append([char]34)
            $slashes = 0
            continue
        }
        if ($slashes -gt 0) { [void]$sb.Append([char]92, $slashes); $slashes = 0 }
        [void]$sb.Append($c)
    }
    if ($slashes -gt 0) { [void]$sb.Append([char]92, $slashes * 2) }
    [void]$sb.Append('"')
    return $sb.ToString()
}

function ConvertTo-HiddenArgumentLine {
    param([AllowEmptyCollection()][AllowEmptyString()][string[]]$ArgumentList = @())
    return ((@($ArgumentList) | ForEach-Object { ConvertTo-HiddenArgument ([string]$_) }) -join ' ')
}

# The inverse: split a command line (the part after the program name) into arguments with the Windows rules.
function Split-HiddenArgumentLine {
    param([AllowEmptyString()][string]$Line)
    $result = [Collections.Generic.List[string]]::new()
    if ([string]::IsNullOrEmpty($Line)) { return @() }
    $cur = [Text.StringBuilder]::new()
    $inQuote = $false; $has = $false; $i = 0; $n = $Line.Length
    while ($i -lt $n) {
        $c = $Line[$i]
        if ($c -eq [char]92) {
            $b = 0
            while ($i -lt $n -and $Line[$i] -eq [char]92) { $b++; $i++ }
            $has = $true
            if ($i -lt $n -and $Line[$i] -eq [char]34) {
                if ($b -gt 0) { [void]$cur.Append([char]92, [int][math]::Floor($b / 2)) }
                if ($b % 2 -eq 1) { [void]$cur.Append([char]34); $i++ }   # an even run leaves the quote to toggle the quoting below
            } elseif ($b -gt 0) { [void]$cur.Append([char]92, $b) }
            continue
        }
        if ($c -eq [char]34) {
            $has = $true
            if ($inQuote -and ($i + 1) -lt $n -and $Line[$i + 1] -eq [char]34) { [void]$cur.Append([char]34); $i += 2; continue }
            $inQuote = -not $inQuote; $i++; continue
        }
        if ([char]::IsWhiteSpace($c) -and -not $inQuote) {
            if ($has) { $result.Add($cur.ToString()); [void]$cur.Clear(); $has = $false }
            $i++; continue
        }
        [void]$cur.Append($c); $has = $true; $i++
    }
    if ($has) { $result.Add($cur.ToString()) }
    return $result.ToArray()   # callers wrap the call in @() (a single argument would otherwise unroll to a string)
}

# node.exe on the PATH, or $null. (Tests redefine this function to simulate a PC without node.)
function Find-HiddenNode {
    foreach ($name in 'node.exe', 'node') {
        $cmd = Get-Command $name -CommandType Application -ErrorAction SilentlyContinue | Select-Object -First 1
        if ($cmd -and $cmd.Source) { return [string]$cmd.Source }
    }
    return $null
}

# Where the launcher files are (or will be) without copying anything.
function Get-HiddenLauncherInfo {
    param([string]$Dir = (Get-HiddenLauncherDir))
    return [pscustomobject]@{
        Dir     = $Dir
        RunTask = (Join-Path $Dir 'run-task.mjs')
        Vbs     = (Join-Path $Dir 'hidden-launch.vbs')
        Node    = (Find-HiddenNode)
    }
}

# Install-HiddenLauncher: copy the wrapper from the folder next to this file (lib subfolder kept). From an installed copy of this file there is
# no wrapper next to it: the files already installed are used (and a warning says so when they are missing too).
function Install-HiddenLauncher {
    [CmdletBinding()]
    param([string]$SourceDir = $script:HiddenTaskRoot, [string]$TargetDir = (Get-HiddenLauncherDir))
    $files = Get-HiddenLauncherFiles
    $haveSource = $SourceDir -and -not (@($files | Where-Object { -not (Test-Path -LiteralPath (Join-Path $SourceDir $_) -PathType Leaf) }).Count)
    $same = $SourceDir -and ([IO.Path]::GetFullPath($SourceDir).TrimEnd('\', '/') -ieq [IO.Path]::GetFullPath($TargetDir).TrimEnd('\', '/'))
    if ($haveSource -and -not $same) {
        New-Item -ItemType Directory -Force -Path $TargetDir, (Join-Path $TargetDir 'lib') | Out-Null
        foreach ($f in $files) { Copy-Item -LiteralPath (Join-Path $SourceDir $f) -Destination (Join-Path $TargetDir $f) -Force }
    }
    $missing = @($files | Where-Object { -not (Test-Path -LiteralPath (Join-Path $TargetDir $_) -PathType Leaf) })
    if ($missing.Count -gt 0) { Write-Warning "Hidden launcher files are missing in ${TargetDir}: $($missing -join ', ')" }
    return (Get-HiddenLauncherInfo -Dir $TargetDir)
}

# Remove-HiddenLauncher: delete the installed wrapper files, unless another scheduled task still runs through hidden-launch.vbs (then they stay).
# Returns $true when the files were removed.
function Remove-HiddenLauncher {
    [CmdletBinding()]
    param([string]$TargetDir = (Get-HiddenLauncherDir))
    try {
        $users = @(Get-ScheduledTask -ErrorAction Stop | Where-Object { @($_.Actions | Where-Object { [string]$_.Arguments -like '*hidden-launch.vbs*' }).Count -gt 0 })
        if ($users.Count -gt 0) { return $false }
    } catch { return $false }
    foreach ($f in (Get-HiddenLauncherFiles)) {
        $p = Join-Path $TargetDir $f
        if (Test-Path -LiteralPath $p -PathType Leaf) { Remove-Item -LiteralPath $p -Force }
    }
    foreach ($d in @((Join-Path $TargetDir 'lib'), $TargetDir)) {
        if ((Test-Path -LiteralPath $d -PathType Container) -and -not @(Get-ChildItem -LiteralPath $d -Force).Count) { Remove-Item -LiteralPath $d }
    }
    return $true
}

# New-HiddenTaskAction: the ScheduledTask action that runs <Exe> <ArgumentList> hidden and logged as task <Task>. Callers put `--then` (and the
# next command) inside -ArgumentList for a second step. Without node.exe it falls back to a hidden run without a log (with a warning).
# -Launcher is the object from Install-HiddenLauncher (default: the installed folder).
function New-HiddenTaskAction {
    [CmdletBinding()]
    param(
        [Parameter(Mandatory)][string]$Task,
        [Parameter(Mandatory)][string]$Exe,
        [string[]]$ArgumentList = @(),
        [object]$Launcher = $null
    )
    $l = if ($null -ne $Launcher) { $Launcher } else { Get-HiddenLauncherInfo }
    if (-not $l.Vbs -or -not (Test-Path -LiteralPath $l.Vbs -PathType Leaf)) {
        throw "hidden-launch.vbs is not installed ($($l.Vbs)); run Install-HiddenLauncher first."
    }
    $tokens = @('//B', '//Nologo', [string]$l.Vbs)
    if ($l.Node -and $l.RunTask -and (Test-Path -LiteralPath $l.RunTask -PathType Leaf)) {
        $tokens += @([string]$l.Node, [string]$l.RunTask, '--task', $Task, '--', $Exe)
    } else {
        Write-Warning "node.exe or run-task.mjs was not found: task '$Task' will run hidden but without a log."
        $tokens += @($Exe)
    }
    $tokens += @($ArgumentList)
    # hidden-windows: allow New-HiddenTaskAction builds the //B //Nologo hidden-launch.vbs argument list in $tokens above
    return (New-ScheduledTaskAction -Execute 'wscript.exe' -Argument (ConvertTo-HiddenArgumentLine $tokens))
}

# Get-TaskVisibilityProblems: strings saying why the action would show a console window; empty when it is fine.
function Get-TaskVisibilityProblems {
    [CmdletBinding()]
    param([Parameter(Mandatory)]$Action)
    $problems = @()
    $exe = ([string]$Action.Execute).Trim().Trim('"')
    $leaf = (($exe -replace '/', '\') -split '\\')[-1].ToLowerInvariant()
    $consoleExes = @('powershell.exe', 'pwsh.exe', 'cmd.exe', 'node.exe', 'conhost.exe', 'python.exe', 'py.exe', 'git.exe', 'bash.exe', 'wsl.exe', 'cscript.exe', 'npm.cmd', 'npx.cmd', 'go.exe', 'gh.exe', 'docker.exe')
    if ($leaf -in $consoleExes -or $leaf -match '\.(cmd|bat)$') {
        $problems += "Execute is $leaf, a console program: its window shows when the task runs. Run it through wscript.exe //B //Nologo hidden-launch.vbs instead."
    } elseif ($leaf -eq 'wscript.exe') {
        if ([string]$Action.Arguments -notmatch '(?i)(^|\s)//B(\s|$)') { $problems += 'wscript.exe is started without //B (batch mode): it can show message boxes.' }
        if ([string]$Action.Arguments -notmatch '(?i)hidden-launch\.vbs') { $problems += 'wscript.exe does not run hidden-launch.vbs, so the child it starts may not be hidden.' }
    }
    return $problems   # callers wrap the call in @()
}

# Start-HiddenProcess: run a program with no console, ever (UseShellExecute false, CreateNoWindow, stdio redirected and drained in the
# background so a chatty child cannot block). Returns the exit code: 124 after a timeout (the process tree is killed with taskkill /T /F), 127
# when the program cannot start. Its combined output is left in $script:HiddenProcessOutput. -WaitMs below 0 waits without a limit.
function Start-HiddenProcess {
    [CmdletBinding()]
    param(
        [Parameter(Mandatory)][string]$FilePath,
        [string[]]$ArgumentList = @(),
        [int]$WaitMs = 120000,
        [string]$WorkingDirectory = ''
    )
    $script:HiddenProcessOutput = ''
    $psi = [Diagnostics.ProcessStartInfo]::new($FilePath)
    foreach ($a in @($ArgumentList)) { $psi.ArgumentList.Add([string]$a) }
    $psi.UseShellExecute = $false
    $psi.CreateNoWindow = $true
    $psi.RedirectStandardInput = $true
    $psi.RedirectStandardOutput = $true
    $psi.RedirectStandardError = $true
    if ($WorkingDirectory) { $psi.WorkingDirectory = $WorkingDirectory }
    $p = [Diagnostics.Process]::new()
    $p.StartInfo = $psi
    try {
        try { [void]$p.Start() } catch { $script:HiddenProcessOutput = $_.Exception.Message; return 127 }
        try { $p.StandardInput.Close() } catch { }
        $out = $p.StandardOutput.ReadToEndAsync()
        $err = $p.StandardError.ReadToEndAsync()
        if (-not $p.WaitForExit($WaitMs)) {
            try { & taskkill /PID $p.Id /T /F 2>&1 | Out-Null } catch { }
            try { $p.Kill($true) } catch { }
            [void]$p.WaitForExit(5000)
            [void]([Threading.Tasks.Task]::WaitAll(@($out, $err), 2000))
            $outText = if ($out.IsCompleted) { [string]$out.Result } else { '' }
            $errText = if ($err.IsCompleted) { [string]$err.Result } else { '' }
            $script:HiddenProcessOutput = $outText + $errText
            return 124
        }
        $p.WaitForExit()   # the parameterless call also waits for the redirected streams to end
        [void]([Threading.Tasks.Task]::WaitAll(@($out, $err), 5000))
        $outText = if ($out.IsCompleted) { [string]$out.Result } else { '' }
        $errText = if ($err.IsCompleted) { [string]$err.Result } else { '' }
        $script:HiddenProcessOutput = $outText + $errText
        return [int]$p.ExitCode
    } finally { $p.Dispose() }
}

# Start-HiddenDetached: start a program with no console and return at once (fire and forget); returns the process id, or 0 when it could not
# start. Runs through cmd.exe /d /c with >nul 2>&1 <nul and no pipe redirection so a chatty child cannot block on an unread pipe.
function Start-HiddenDetached {
    [CmdletBinding()]
    param(
        [Parameter(Mandatory)][string]$FilePath,
        [string[]]$ArgumentList = @(),
        [string]$WorkingDirectory = ''
    )
    $resolved = Get-Command -Name $FilePath -CommandType Application -ErrorAction SilentlyContinue | Select-Object -First 1
    if (-not $resolved) { return 0 }
    $inner = ConvertTo-HiddenArgument $FilePath
    if (@($ArgumentList).Count -gt 0) { $inner += ' ' + (ConvertTo-HiddenArgumentLine $ArgumentList) }
    $psi = [Diagnostics.ProcessStartInfo]::new('cmd.exe')
    $psi.Arguments = "/d /c `"$inner >nul 2>&1 <nul`""
    $psi.UseShellExecute = $false
    $psi.CreateNoWindow = $true
    if ($WorkingDirectory) { $psi.WorkingDirectory = $WorkingDirectory }
    $p = [Diagnostics.Process]::new()
    $p.StartInfo = $psi
    try {
        [void]$p.Start()
        return [int]$p.Id
    } catch { return 0 } finally { $p.Dispose() }
}
