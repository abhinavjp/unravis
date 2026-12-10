<#
.SYNOPSIS  Tests HiddenTask.ps1 (tools/factory/tasklog) and Convert-TasksToHidden.ps1. Registers no real task (the task cmdlets are mocked) and touches nothing outside a throwaway folder. Exit 1 on any failure.
#>
$ErrorActionPreference = 'Stop'
$here = Split-Path -Parent $MyInvocation.MyCommand.Path
. (Join-Path $here 'Convert-TasksToHidden.ps1')   # defines the converter and dot-sources HiddenTask.ps1

$fail = 0
function Check { param([bool]$Cond, [string]$Name) if ($Cond) { Write-Host "ok    $Name" } else { Write-Host "FAIL  $Name"; $script:fail++ } }
function Same { param($A, $B) return ((@($A) | ConvertTo-Json -Compress) -ceq (@($B) | ConvertTo-Json -Compress)) }

# ---- mocks: nothing here can touch a real scheduled task
$script:registerCalled = $false
$script:setCalls = @()
$script:fakeTasks = @()
function Register-ScheduledTask { $script:registerCalled = $true }
function Unregister-ScheduledTask { $script:registerCalled = $true }
# The converter reaches the task cmdlets only through $script:TaskApi, so these hooks always win over the real tasks of this PC.
$script:TaskApi = @{
    Get = { param($Name) @($script:fakeTasks | Where-Object { $_.TaskName -eq $Name }) }
    Set = { param($P) $script:setCalls += [pscustomobject]@{ TaskName = $P.TaskName; TaskPath = $P.TaskPath; Action = @($P.Action); Settings = $P.Settings; Trigger = $P.Trigger; Principal = $P.Principal } }
}
# hidden-windows: allow stand-in for the ScheduledTasks module on a machine without it; creates an in-memory object, no task, no process
if (-not (Get-Command New-ScheduledTaskAction -ErrorAction SilentlyContinue)) {
    # no ScheduledTasks module on this machine (not Windows): a stand-in with the properties the code uses
    function New-ScheduledTaskAction { [CmdletBinding()] param([string]$Execute, [string]$Argument, [string]$WorkingDirectory) return [pscustomobject]@{ Execute = $Execute; Arguments = $Argument; WorkingDirectory = $WorkingDirectory } }
}

$base = Join-Path ([IO.Path]::GetTempPath()) ('hidden-test-' + [guid]::NewGuid().ToString('N').Substring(0, 8))
$saveLocal = $env:LOCALAPPDATA
try {
    $env:LOCALAPPDATA = Join-Path $base 'Local'
    New-Item -ItemType Directory -Force -Path $env:LOCALAPPDATA | Out-Null
    $tl = Get-HiddenLauncherDir
    Check ($tl -like '*Unravis*factory*tasklog') 'launcher dir is %LOCALAPPDATA%\Unravis\factory\tasklog'

    # ---- quoting and splitting (Windows command-line rules)
    Check ((ConvertTo-HiddenArgument 'plain') -ceq 'plain') 'quoting: a plain argument stays bare'
    Check ((ConvertTo-HiddenArgument 'C:\Program Files\x.exe') -ceq '"C:\Program Files\x.exe"') 'quoting: an argument with a space is quoted'
    Check ((ConvertTo-HiddenArgument '') -ceq '""') 'quoting: an empty argument becomes ""'
    Check ((ConvertTo-HiddenArgument 'say "hi"') -ceq '"say \"hi\""') 'quoting: an embedded double quote is escaped as \"'
    Check ((ConvertTo-HiddenArgument 'C:\dir with space\') -ceq '"C:\dir with space\\"') 'quoting: a trailing backslash is doubled inside quotes'
    Check ((ConvertTo-HiddenArgument 'a\"b') -ceq '"a\\\"b"') 'quoting: backslashes before a quote are doubled'
    Check ((ConvertTo-HiddenArgument 'C:\no\space\x') -ceq 'C:\no\space\x') 'quoting: backslashes without a quote or space stay'
    Check ((ConvertTo-HiddenArgumentLine @('a', 'b c', '')) -ceq 'a "b c" ""') 'quoting: a line joins the arguments with single spaces'
    $tricky = @('plain', 'with space', '', 'q"uote', 'C:\Program Files\n\', 'a\\"b', 'tab	x', '-WindowStyle', '& ''C:\x y\node.exe'' ''w.mjs'' --act; exit $rc')
    Check (Same @(Split-HiddenArgumentLine (ConvertTo-HiddenArgumentLine $tricky)) $tricky) 'splitting: quoting then splitting gives the original arguments back'
    Check (Same @(Split-HiddenArgumentLine '-NoProfile -WindowStyle Hidden -File "C:\a b\c.ps1" -Event periodic') @('-NoProfile', '-WindowStyle', 'Hidden', '-File', 'C:\a b\c.ps1', '-Event', 'periodic')) 'splitting: a typical installed task command line'
    Check (Same @(Split-HiddenArgumentLine '-Command "& ''C:\n\node.exe'' ''x.mjs'' --act; exit $rc"') @('-Command', '& ''C:\n\node.exe'' ''x.mjs'' --act; exit $rc')) 'splitting: the old watchdog -Command string stays one argument'
    Check (Same @(Split-HiddenArgumentLine '  a   "b  c"  ') @('a', 'b  c')) 'splitting: extra white space is ignored outside quotes'
    Check ((@(Split-HiddenArgumentLine '')).Count -eq 0 -and (@(Split-HiddenArgumentLine $null)).Count -eq 0) 'splitting: an empty line has no arguments'
    Check (Same @(Split-HiddenArgumentLine 'x "" y') @('x', '', 'y')) 'splitting: "" is an empty argument'
    Check (Same @(Split-HiddenArgumentLine 'C:\a\b "d\\" e') @('C:\a\b', 'd\', 'e')) 'splitting: backslashes only count before a quote'

    # ---- New-HiddenTaskAction
    $vbsDir = Join-Path $base 'fake launcher dir'   # a space on purpose
    New-Item -ItemType Directory -Force -Path (Join-Path $vbsDir 'lib') | Out-Null
    foreach ($f in 'run-task.mjs', 'lib\tasklog.mjs', 'hidden-launch.vbs') { Set-Content -LiteralPath (Join-Path $vbsDir $f) -Value 'x' }
    $vbs = Join-Path $vbsDir 'hidden-launch.vbs'; $runTask = Join-Path $vbsDir 'run-task.mjs'
    $node = if ($IsWindows) { 'C:\Program Files\nodejs\node.exe' } else { '/opt/node js/bin/node' }
    $withNode = [pscustomobject]@{ Dir = $vbsDir; RunTask = $runTask; Vbs = $vbs; Node = $node }
    $a = New-HiddenTaskAction -Task 'factory-watchdog' -Exe $node -ArgumentList @('C:\x y\watchdog.mjs', '--act', '--then', $node, 'C:\x y\sweep.mjs', '--root', 'D:\repo', '--git-ref', 'origin/develop') -Launcher $withNode
    Check ($a.Execute -ceq 'wscript.exe') 'action: runs wscript.exe'
    $expect = @('//B', '//Nologo', $vbs, $node, $runTask, '--task', 'factory-watchdog', '--', $node, 'C:\x y\watchdog.mjs', '--act', '--then', $node, 'C:\x y\sweep.mjs', '--root', 'D:\repo', '--git-ref', 'origin/develop')
    Check ($a.Arguments -ceq (ConvertTo-HiddenArgumentLine $expect)) 'action: //B //Nologo "<vbs>" "<node>" "<run-task.mjs>" --task <task> -- <exe> <args...>'
    Check ($a.Arguments.StartsWith('//B //Nologo "' + $vbs + '" "' + $node + '" "' + $runTask + '" --task factory-watchdog -- ')) 'action: the paths with spaces are double-quoted, plain tokens are not'
    Check (Same @(Split-HiddenArgumentLine $a.Arguments) $expect) 'action: the argument line splits back into exactly the intended arguments (--then included)'
    Check (@(Get-TaskVisibilityProblems -Action $a).Count -eq 0) 'action: the wrapper action has no visibility problem'

    $noNode = [pscustomobject]@{ Dir = $vbsDir; RunTask = $runTask; Vbs = $vbs; Node = $null }
    $fb = New-HiddenTaskAction -Task 'housekeeping' -Exe 'C:\pwsh\pwsh.exe' -ArgumentList @('-NoProfile', '-File', 'C:\a b\h.ps1') -Launcher $noNode -WarningVariable fbWarn -WarningAction SilentlyContinue
    Check ($fb.Execute -ceq 'wscript.exe' -and (Same @(Split-HiddenArgumentLine $fb.Arguments) @('//B', '//Nologo', $vbs, 'C:\pwsh\pwsh.exe', '-NoProfile', '-File', 'C:\a b\h.ps1'))) 'fallback without node: wscript //B //Nologo "<vbs>" <exe> <args> (hidden, no wrapper)'
    Check ($fb.Arguments -notmatch 'run-task\.mjs' -and $fb.Arguments -notmatch '--task') 'fallback without node: no run-task.mjs, no --task'
    Check (@($fbWarn).Count -ge 1 -and ([string]$fbWarn[0] -match 'without a log')) 'fallback without node: writes a warning'
    Check (@(Get-TaskVisibilityProblems -Action $fb).Count -eq 0) 'fallback without node: still counted as hidden'
    $missingVbs = [pscustomobject]@{ Dir = $vbsDir; RunTask = $runTask; Vbs = (Join-Path $vbsDir 'nope.vbs'); Node = $node }
    $thrown = $null; try { $null = New-HiddenTaskAction -Task 't' -Exe 'x' -Launcher $missingVbs } catch { $thrown = $_.Exception.Message }
    Check ([bool]$thrown -and $thrown -match 'hidden-launch\.vbs') 'action: a missing hidden-launch.vbs is an error, never a visible task'
    # node discovery through the real function path: a PC without node.exe
    function Find-HiddenNode { return $null }
    $info = Get-HiddenLauncherInfo -Dir $vbsDir
    Check ($null -eq $info.Node -and $info.Vbs -eq $vbs -and $info.RunTask -eq $runTask) 'launcher info: Node is $null when node.exe cannot be found'
    function Find-HiddenNode { return $node }

    # ---- Install-HiddenLauncher copies from the source folder, keeps lib\, and returns Dir/RunTask/Vbs/Node
    $installed = Install-HiddenLauncher -SourceDir $vbsDir
    Check ($installed.Dir -eq $tl -and $installed.Vbs -eq (Join-Path $tl 'hidden-launch.vbs') -and $installed.RunTask -eq (Join-Path $tl 'run-task.mjs') -and $installed.Node -eq $node) 'install: returns Dir, RunTask, Vbs and Node'
    Check ((Test-Path -LiteralPath (Join-Path $tl 'run-task.mjs')) -and (Test-Path -LiteralPath (Join-Path $tl 'lib\tasklog.mjs')) -and (Test-Path -LiteralPath (Join-Path $tl 'hidden-launch.vbs'))) 'install: run-task.mjs, lib\tasklog.mjs and hidden-launch.vbs are copied'
    $none = Join-Path $base 'empty-source'; New-Item -ItemType Directory -Force -Path $none | Out-Null
    $again = Install-HiddenLauncher -SourceDir $none -WarningAction SilentlyContinue
    Check ((Test-Path -LiteralPath $again.Vbs) -and $again.Dir -eq $tl) 'install: a source without the wrapper keeps the installed files'

    # ---- Get-TaskVisibilityProblems
    foreach ($bad in 'powershell.exe', 'C:\Program Files\PowerShell\7\pwsh.exe', 'C:\Windows\System32\cmd.exe', 'C:\Program Files\nodejs\node.exe', 'conhost.exe', 'C:\Python312\python.exe', 'C:\x\run.bat') {
        $pr = @(Get-TaskVisibilityProblems -Action ([pscustomobject]@{ Execute = $bad; Arguments = '-File x' }))
        Check ($pr.Count -ge 1 -and $pr[0] -match 'console') "visibility: $bad is a problem"
    }
    Check (@(Get-TaskVisibilityProblems -Action ([pscustomobject]@{ Execute = '"C:\Windows\System32\PWSH.EXE"'; Arguments = '' })).Count -ge 1) 'visibility: quotes and case do not hide a console program'
    Check (@(Get-TaskVisibilityProblems -Action ([pscustomobject]@{ Execute = 'wscript.exe'; Arguments = '//B //Nologo "C:\t\hidden-launch.vbs" node x' })).Count -eq 0) 'visibility: wscript.exe //B //Nologo with the launcher is fine'
    Check (@(Get-TaskVisibilityProblems -Action ([pscustomobject]@{ Execute = 'C:\Windows\System32\wscript.exe'; Arguments = '//B //Nologo "C:\t\hidden-launch.vbs" node x' })).Count -eq 0) 'visibility: a full path to wscript.exe is fine'
    Check (@(Get-TaskVisibilityProblems -Action ([pscustomobject]@{ Execute = 'wscript.exe'; Arguments = '"C:\t\hidden-launch.vbs" node x' })).Count -ge 1) 'visibility: wscript.exe without //B is a problem'
    Check (@(Get-TaskVisibilityProblems -Action ([pscustomobject]@{ Execute = 'wscript.exe'; Arguments = '//B //Nologo "C:\t\other.vbs"' })).Count -ge 1) 'visibility: wscript.exe not running hidden-launch.vbs is a problem'
    Check (@(Get-TaskVisibilityProblems -Action ([pscustomobject]@{ Execute = 'C:\Apps\SomeGui.exe'; Arguments = '' })).Count -eq 0) 'visibility: a GUI executable is fine'

    # ---- the converter (task cmdlets mocked)
    $iwd = 'C:\Program Files\PowerShell\7'
    $pwshExe = Join-Path $iwd 'pwsh.exe'
    $wdArgs = '-NoProfile -NonInteractive -WindowStyle Hidden -Command "& ''C:\Program Files\nodejs\node.exe'' ''C:\Users\me\AppData\Local\Unravis\factory\watchdog\watchdog\watchdog.mjs'' --act; $rc = $LASTEXITCODE; exit $rc"'
    $hkArgs = '-NoProfile -NonInteractive -WindowStyle Hidden -ExecutionPolicy Bypass -File "C:\Users\me\AppData\Local\Unravis\maint\Housekeeping.ps1" -Event periodic'
    function New-FakeTask { param([string]$Name, [string]$Exe, [string]$ArgLine, [bool]$Hidden = $false, [string]$Dir = '', [string]$Path = '\') return [pscustomobject]@{ TaskName = $Name; TaskPath = $Path; Actions = @([pscustomobject]@{ Execute = $Exe; Arguments = $ArgLine; WorkingDirectory = $Dir }); Settings = [pscustomobject]@{ Hidden = $Hidden; ExecutionTimeLimit = 'PT5M'; StartWhenAvailable = $true }; Triggers = @('keep-me'); Principal = 'keep-me-too' } }
    $script:fakeTasks = @(
        (New-FakeTask 'Unravis-FactoryWatchdog' $pwshExe $wdArgs $false)
        (New-FakeTask 'Unravis-Housekeeping' $pwshExe $hkArgs $true 'C:\work dir')
        (New-FakeTask 'Unravis-CleanScratch' 'wscript.exe' '//B //Nologo "C:\t\hidden-launch.vbs" x' $true)
        (New-FakeTask 'Homestretch-AutoRedeploy' 'C:\Windows\System32\cmd.exe' '/c C:\hs\redeploy.cmd "arg one"' $false '' '\Homestretch\')
    )
    Remove-Item -LiteralPath (Get-OriginalActionsPath) -ErrorAction SilentlyContinue

    $names = @((Get-HiddenConversionTargets).Name)
    Check (Same $names @('Unravis-FactoryWatchdog', 'Unravis-Housekeeping', 'Unravis-DiskSweep', 'Unravis rc slot', 'Unravis-CleanScratch', 'Homestretch-AutoRedeploy')) 'converter: the six task names'
    Check (Same @((Get-HiddenConversionTargets).Log) @('factory-watchdog', 'housekeeping', 'disk-sweep', 'rc-slot', 'clean-scratch', 'hs-auto-redeploy')) 'converter: the log task names'

    # -WhatIf changes and writes nothing
    $lines = @(Convert-TasksToHidden -WhatIf 6>$null)
    Check ($script:setCalls.Count -eq 0 -and -not (Test-Path -LiteralPath (Get-OriginalActionsPath))) 'converter -WhatIf: no Set-ScheduledTask call and no original-actions.json'
    Check ($lines.Count -eq 6) 'converter: one line per task, installed or not'
    Check (($lines -join "`n") -match 'Unravis-DiskSweep: not installed') 'converter: a task that does not exist is reported as not installed'

    # real conversion
    $script:setCalls = @()
    $lines = @(Convert-TasksToHidden 6>$null)
    Check ($lines.Count -eq 6) 'converter: still one line per task'
    Check (-not $script:registerCalled) 'converter: never registers or unregisters a task'
    Check ((@($script:setCalls | Where-Object { $_.TaskName -eq 'Unravis-DiskSweep' })).Count -eq 0 -and (@($script:setCalls | Where-Object { $_.TaskName -eq 'Unravis rc slot' })).Count -eq 0) 'converter: nothing is touched for a task that is not installed'
    Check ((@($script:setCalls | Where-Object { $_.TaskName -eq 'Unravis-CleanScratch' })).Count -eq 0) 'converter: a task that already runs wscript.exe and is hidden is left alone'
    Check ($script:setCalls.Count -eq 3) 'converter: three tasks rewritten (watchdog, housekeeping, redeploy)'
    $wd = $script:setCalls | Where-Object { $_.TaskName -eq 'Unravis-FactoryWatchdog' }
    $wdTok = @(Split-HiddenArgumentLine $wd.Action[0].Arguments)
    Check ($wd.Action[0].Execute -ceq 'wscript.exe' -and $wdTok[0] -eq '//B' -and $wdTok[3] -eq $node -and $wdTok[5] -eq '--task' -and $wdTok[6] -eq 'factory-watchdog' -and $wdTok[7] -eq '--' -and $wdTok[8] -eq $pwshExe) 'converter: watchdog runs wscript //B ... --task factory-watchdog -- <original exe>'
    Check (Same @($wdTok | Select-Object -Skip 9) @(Split-HiddenArgumentLine $wdArgs)) 'converter: the original arguments are kept exactly (split with the Windows rules), -Command string intact'
    Check (@($wdTok | Select-Object -Skip 9) -contains '-WindowStyle' -and (@($wdTok | Select-Object -Skip 9))[([array]::IndexOf(@($wdTok | Select-Object -Skip 9), '-WindowStyle') + 1)] -eq 'Hidden') 'converter: the -WindowStyle Hidden switch is kept'
    Check ($wd.Settings.Hidden -eq $true -and $wd.Settings.ExecutionTimeLimit -eq 'PT5M' -and $wd.Settings.StartWhenAvailable -eq $true) 'converter: Settings.Hidden is set, the other settings are passed through unchanged'
    Check ($null -eq $wd.Trigger -and $null -eq $wd.Principal) 'converter: triggers and principal are not passed, so they stay as registered'
    $hk = $script:setCalls | Where-Object { $_.TaskName -eq 'Unravis-Housekeeping' }
    $hkTok = @(Split-HiddenArgumentLine $hk.Action[0].Arguments)
    Check ($hkTok[6] -eq 'housekeeping' -and (Same @($hkTok | Select-Object -Skip 9) @(Split-HiddenArgumentLine $hkArgs))) 'converter: housekeeping keeps its quoted -File path as one argument'
    Check ($hk.Action[0].WorkingDirectory -eq 'C:\work dir') 'converter: a working directory is kept'
    $hs = $script:setCalls | Where-Object { $_.TaskName -eq 'Homestretch-AutoRedeploy' }
    Check ($hs.TaskPath -eq '\Homestretch\' -and @(Split-HiddenArgumentLine $hs.Action[0].Arguments)[6] -eq 'hs-auto-redeploy' -and @(Split-HiddenArgumentLine $hs.Action[0].Arguments)[8] -eq 'C:\Windows\System32\cmd.exe') 'converter: the task path is kept and the log name is hs-auto-redeploy'
    Check ((@(Split-HiddenArgumentLine $hs.Action[0].Arguments) | Select-Object -Last 1) -eq 'arg one') 'converter: a quoted argument with a space survives'

    # -Undo data
    $orig = Get-Content -LiteralPath (Get-OriginalActionsPath) -Raw | ConvertFrom-Json
    Check (@($orig.PSObject.Properties).Count -eq 3) 'undo data: original-actions.json holds the three converted tasks'
    $o1 = $orig.'\Unravis-FactoryWatchdog'
    Check ($o1.Actions[0].Execute -ceq $pwshExe -and $o1.Actions[0].Arguments -ceq $wdArgs -and $o1.Hidden -eq $false) 'undo data: the original Execute, Arguments and Hidden flag are stored exactly'
    Check ($orig.'\Unravis-Housekeeping'.Hidden -eq $true -and $orig.'\Unravis-Housekeeping'.Actions[0].WorkingDirectory -eq 'C:\work dir') 'undo data: a working directory and an already-set Hidden flag are stored'
    Check ($null -ne $orig.'\Homestretch\Homestretch-AutoRedeploy') 'undo data: the key is task path + name'
    # the tasks now carry the converted actions; a second run must not overwrite the saved originals, and must leave them alone
    foreach ($c in $script:setCalls) { $t = $script:fakeTasks | Where-Object { $_.TaskName -eq $c.TaskName }; $t.Actions = @($c.Action); $t.Settings.Hidden = $true }
    $script:setCalls = @()
    $lines = @(Convert-TasksToHidden 6>$null)
    Check ($script:setCalls.Count -eq 0 -and (($lines -join "`n") -match 'already hidden')) 'converter: running again changes nothing'
    $orig2 = Get-Content -LiteralPath (Get-OriginalActionsPath) -Raw | ConvertFrom-Json
    Check ($orig2.'\Unravis-FactoryWatchdog'.Actions[0].Arguments -ceq $wdArgs) 'undo data: a second run keeps the first (real) original'

    $lines = @(Convert-TasksToHidden -Undo -WhatIf 6>$null)
    Check ($script:setCalls.Count -eq 0 -and ((Get-Content -LiteralPath (Get-OriginalActionsPath) -Raw | ConvertFrom-Json).PSObject.Properties | Measure-Object).Count -eq 3) 'undo -WhatIf: nothing is changed'
    Check (($lines -join "`n") -match [regex]::Escape("would restore the original action ($pwshExe)")) 'undo -WhatIf: message names $rec.Actions[0].Execute'
    $lines = @(Convert-TasksToHidden -Undo 6>$null)
    Check ($script:setCalls.Count -eq 3) 'undo: the three converted tasks are restored'
    $u = $script:setCalls | Where-Object { $_.TaskName -eq 'Unravis-FactoryWatchdog' }
    Check ($u.Action[0].Execute -ceq $pwshExe -and $u.Action[0].Arguments -ceq $wdArgs -and $u.Settings.Hidden -eq $false) 'undo: the original command line and Hidden flag come back'
    $uh = $script:setCalls | Where-Object { $_.TaskName -eq 'Unravis-Housekeeping' }
    Check ($uh.Action[0].Arguments -ceq $hkArgs -and $uh.Action[0].WorkingDirectory -eq 'C:\work dir' -and $uh.Settings.Hidden -eq $true) 'undo: housekeeping gets its command, working directory and its (already set) Hidden flag back'
    Check (((Get-Content -LiteralPath (Get-OriginalActionsPath) -Raw | ConvertFrom-Json).PSObject.Properties | Measure-Object).Count -eq 0) 'undo: the restored entries are dropped from original-actions.json'
    $script:setCalls = @()
    $lines = @(Convert-TasksToHidden -Undo 6>$null)
    Check ($script:setCalls.Count -eq 0 -and (($lines -join "`n") -match 'no saved original')) 'undo: with nothing saved it leaves the tasks alone'

    # corrupt original-actions.json: backs up, warns, and -Undo reports no saved original without crashing
    Set-Content -LiteralPath (Get-OriginalActionsPath) -Value '{corrupt'
    $script:setCalls = @()
    $corruptWarn = $null
    $lines = @(Convert-TasksToHidden -Undo -WarningVariable corruptWarn -WarningAction SilentlyContinue 6>$null)
    $corruptCopy = @(Get-ChildItem -LiteralPath (Get-HiddenLauncherDir) -Filter 'original-actions.corrupt-*.json')
    Check ($script:setCalls.Count -eq 0 -and @($corruptWarn).Count -ge 1 -and $corruptCopy.Count -ge 1) 'undo corrupt json: backs up file and warns'
    Check (($lines -join "`n") -match 'no saved original action, left as it is') 'undo corrupt json: says no saved original action, left as it is'
    Remove-Item -LiteralPath (Get-OriginalActionsPath) -ErrorAction SilentlyContinue
    $corruptCopy | Remove-Item -Force -ErrorAction SilentlyContinue

    # ---- Start-HiddenProcess: exit codes
    $pw = (Get-Command pwsh -ErrorAction Stop).Source
    Check ((Start-HiddenProcess -FilePath $pw -ArgumentList @('-NoProfile', '-NonInteractive', '-Command', 'exit 0') -WaitMs 60000) -eq 0) 'process: exit code 0'
    Check ((Start-HiddenProcess -FilePath $pw -ArgumentList @('-NoProfile', '-NonInteractive', '-Command', 'exit 7') -WaitMs 60000) -eq 7) 'process: exit code 7 comes back'
    $rc = Start-HiddenProcess -FilePath $pw -ArgumentList @('-NoProfile', '-NonInteractive', '-Command', '[Console]::Out.Write(''out-text''); [Console]::Error.Write(''err-text''); exit 2') -WaitMs 60000
    Check ($rc -eq 2 -and $script:HiddenProcessOutput -match 'out-text' -and $script:HiddenProcessOutput -match 'err-text') 'process: output of both streams is drained and kept in $script:HiddenProcessOutput'
    $big = Start-HiddenProcess -FilePath $pw -ArgumentList @('-NoProfile', '-NonInteractive', '-Command', '1..20000 | ForEach-Object { [Console]::Out.WriteLine(''x'' * 50) }; exit 4') -WaitMs 60000
    Check ($big -eq 4) 'process: a child that writes far more than a pipe buffer does not block'
    $argFile = Join-Path $base 'arg.ps1'
    Set-Content -LiteralPath $argFile -Value 'param($x) if ($x -ceq ''a b "c"'') { exit 0 } else { exit 9 }'
    Check ((Start-HiddenProcess -FilePath $pw -ArgumentList @('-NoProfile', '-NonInteractive', '-File', $argFile, 'a b "c"') -WaitMs 60000) -eq 0) 'process: arguments with spaces and quotes arrive unchanged'
    $sw = [Diagnostics.Stopwatch]::StartNew()
    $to = Start-HiddenProcess -FilePath $pw -ArgumentList @('-NoProfile', '-NonInteractive', '-Command', 'Start-Sleep 60') -WaitMs 1500
    Check ($to -eq 124 -and $sw.Elapsed.TotalSeconds -lt 30) 'process: a timeout returns 124 and ends the process'
    $sw = [Diagnostics.Stopwatch]::StartNew()
    $gcCmd = "Start-Process -FilePath '$($pw -replace "'","''")' -ArgumentList '-NoProfile','-NonInteractive','-Command','Start-Sleep 10' -WindowStyle Hidden; Start-Sleep 60"
    $gc = Start-HiddenProcess -FilePath $pw -ArgumentList @('-NoProfile', '-NonInteractive', '-Command', $gcCmd) -WaitMs 1500
    Check ($gc -eq 124 -and $sw.Elapsed.TotalSeconds -lt 15) 'process: a grandchild keeping the pipe open still returns 124 within the limit'
    Check ((Start-HiddenProcess -FilePath (Join-Path $base 'no-such-program.exe') -WaitMs 5000) -eq 127) 'process: a program that cannot start returns 127'
    $sw = [Diagnostics.Stopwatch]::StartNew()
    $dpid = Start-HiddenDetached -FilePath $pw -ArgumentList @('-NoProfile', '-NonInteractive', '-Command', 'Start-Sleep 20')
    Check ($dpid -gt 0 -and $sw.Elapsed.TotalSeconds -lt 15) 'detached: returns a process id at once'
    if ($dpid -gt 0) { try { Stop-Process -Id $dpid -Force -ErrorAction SilentlyContinue } catch { } }
    $marker200k = Join-Path $base 'detached-200k.done'
    $bigDetached = Start-HiddenDetached -FilePath $pw -ArgumentList @('-NoProfile', '-NonInteractive', '-Command', "1..4000 | ForEach-Object { [Console]::Out.WriteLine('x' * 50) }; Set-Content -LiteralPath '$($marker200k -replace "'","''")' -Value 'done'")
    $deadline200k = [DateTime]::UtcNow.AddSeconds(15)
    while (-not (Test-Path -LiteralPath $marker200k) -and [DateTime]::UtcNow -lt $deadline200k) { Start-Sleep -Milliseconds 100 }
    Check ($bigDetached -gt 0 -and (Test-Path -LiteralPath $marker200k)) 'detached: a child that prints 200 KB still finishes'
    Check ((Start-HiddenDetached -FilePath (Join-Path $base 'no-such-program.exe')) -eq 0) 'detached: a program that cannot start returns 0'
} catch {
    Write-Host "FAIL  test crashed: $($_.Exception.Message)"; Write-Host $_.ScriptStackTrace; $fail++
} finally {
    $env:LOCALAPPDATA = $saveLocal
    if ($base -and (Split-Path -Leaf $base) -like 'hidden-test-*' -and (Test-Path -LiteralPath $base)) { Remove-Item -LiteralPath $base -Recurse -Force -ErrorAction SilentlyContinue }
}
if ($fail -gt 0) { Write-Host "$fail check(s) failed"; exit 1 }
Write-Host 'all checks passed'
