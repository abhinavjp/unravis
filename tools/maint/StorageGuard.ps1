<#
.SYNOPSIS
    Watches free space on C: and D:, forecasts when it runs out, frees regenerable data and writes one state file.
.DESCRIPTION
    Runs every 5 minutes as the user task Unravis-StorageGuard (registered by Housekeeping.ps1 -Install).
    Writes %LOCALAPPDATA%\Unravis\maint\storage-state.json (schema 1). Heavy work must wait while admitHeavy is false.
    Deletes only two kinds of regenerable data: pictures (*.png in a gate run's "shots" and "delta" folders under D:\Scratch,
    3 quiet days after a newer finished run of the same gate covers all its states, otherwise after 7 quiet days,
    never one listed in storage-keep.txt or a git-visible file) and old Go build cache entries (never younger than 2 hours), on this PC and in the test system's Docker volume.
    Also deletes old test output (BL-1650): pictures, *.log and the builds of Unravis itself under D:\Scratch and the session
    scratchpads, once nothing in that folder (two levels down) has changed for -OutputAgeDays days. Gate runs, folders
    holding a recording or saved case, listed, git-visible and in-use folders stay.
    Everything else is left to Housekeeping and the disk sweep, which are started when a drive is under pressure.
.PARAMETER FakeDrives  Tests only: JSON like {"D":{"free":1,"total":10}} instead of the real drives.
.PARAMETER NoTasks     Do not start other scheduled tasks.
.PARAMETER DryRun      Delete nothing, start nothing, write no state; print every file that would go.
#>
[CmdletBinding()]
param(
    [string]$StateDir = (Join-Path $env:LOCALAPPDATA 'Unravis\maint'),
    [string]$ScratchRoot = 'D:\Scratch',
    [string]$ClaudeScratch,   # Claude session scratchpads; defaults to %TEMP%\claude for a real run only
    [string[]]$GoCacheDirs = @('D:\GoCache\build', (Join-Path $env:LOCALAPPDATA 'go-build')),
    [string]$FakeDrives,
    [long]$GoCacheLimit = 8GB,
    [string]$Docker = 'docker',
    [string]$DockerCacheVolume = 'localci-gocache',
    [string]$DockerOwnerScript,   # defaults to docker-owner.mjs: beside an installed copy (ci\), else in this repository (tools\ci)
    [switch]$NoTasks,
    [switch]$DryRun,
    [int]$BudgetSeconds = 180,
    [int]$OutputAgeDays = 7,   # 0 turns the old-output step off
    [string[]]$RunningLines    # tests only: stands in for the command lines of the running processes
)
$ErrorActionPreference = 'Stop'

$TaskName = 'Unravis-StorageGuard'
$EveryMinutes = 5
$Floors = @{ C = 10GB; D = $null }   # D: recording pauses below 10% free
$Now = [DateTime]::UtcNow

function Get-Drives([switch]$After) {
    $out = [ordered]@{}
    if ($FakeDrives) {
        $fake = $FakeDrives | ConvertFrom-Json
        foreach ($p in $fake.PSObject.Properties) { $free = if ($After -and $null -ne $p.Value.freeAfter) { $p.Value.freeAfter } else { $p.Value.free }; $out[$p.Name] = @{ free = [long]$free; total = [long]$p.Value.total } }
        return $out
    }
    foreach ($name in 'C', 'D') {
        $d = [IO.DriveInfo]::new("${name}:\")
        if ($d.IsReady) { $out[$name] = @{ free = $d.AvailableFreeSpace; total = $d.TotalSize } }
    }
    $out
}

# GB consumed per hour since the oldest sample of the last $Minutes; needs $NeedHours of samples.
function Get-GbPerHour {
    param([object[]]$History, [string]$Drive, [long]$Free, [int]$Minutes = 125, [double]$NeedHours = 0.5)
    $old = $History | Where-Object { $_.drive -eq $Drive -and ($Now - $_.at).TotalMinutes -le $Minutes } | Sort-Object at | Select-Object -First 1
    if (-not $old) { return $null }
    $hours = ($Now - $old.at).TotalHours
    if ($hours -lt $NeedHours) { return $null }
    [Math]::Round(($old.free - $Free) / 1GB / $hours, 2)
}

function Get-DriveState {
    param([string]$Name, [hashtable]$Drive, [object[]]$History)
    $floor = if ($Floors[$Name]) { [long]$Floors[$Name] } else { [long]($Drive.total * 0.10) }
    $rate = Get-GbPerHour $History $Name $Drive.free
    $hours = if ($null -ne $rate -and $rate -gt 0.1) { [Math]::Round([Math]::Max([double]0, [double]($Drive.free - $floor)) / 1GB / $rate, 1) } else { $null }
    $level = 'ok'
    if ($Drive.free -lt $floor * 1.8 -or ($null -ne $hours -and $hours -lt 24)) { $level = 'warn' }
    if ($Drive.free -lt $floor * 1.3 -or ($null -ne $hours -and $hours -lt 3)) { $level = 'critical' }
    # A fast fall hides in the long rate. The last 20 minutes can only raise a drive to warn (early cleanup), never hold work.
    $burst = Get-GbPerHour $History $Name $Drive.free 20 0.15
    if ($level -eq 'ok' -and $null -ne $burst -and $burst -gt 1 -and ([double]($Drive.free - $floor)) / 1GB / $burst -lt 3) { $level = 'warn' }
    [ordered]@{
        freeBytes = $Drive.free; totalBytes = $Drive.total; freePct = [Math]::Round(100.0 * $Drive.free / $Drive.total, 1)
        gbPerHour = $rate; burstGbPerHour = $burst; hoursToFloor = $hours; floorBytes = $floor; level = $level
    }
}

# Recursive files without following junctions or symlinks; stops at the deadline so the state file is always written in time.
function Get-Files {
    param([string]$Dir, [DateTime]$Deadline)
    $options = [IO.EnumerationOptions]@{ RecurseSubdirectories = $true; IgnoreInaccessible = $true; AttributesToSkip = 'ReparsePoint' }
    foreach ($f in [IO.DirectoryInfo]::new($Dir).EnumerateFiles('*', $options)) {
        if ([DateTime]::UtcNow -gt $Deadline) { return }
        $f
    }
}

# Outside a git checkout: yes. Inside one: only a folder git ignores and tracks nothing in (never uncommitted work).
function Test-Disposable {
    param([string]$Dir, [string]$Root)
    $walk = $Dir
    while ($walk -and $walk.Length -ge $Root.Length) {
        if (Test-Path -LiteralPath (Join-Path $walk '.git')) {
            & git -C $walk check-ignore -q -- $Dir 2>$null
            if ($LASTEXITCODE -ne 0) { return $false }
            $files = & git -C $walk ls-files -- $Dir 2>$null
            return $LASTEXITCODE -eq 0 -and -not $files
        }
        $walk = Split-Path $walk -Parent
    }
    $true
}

# The gate a run belongs to, from its report or journal; $null when neither says (then the run is kept).
function Get-Gate {
    param([string]$Run)
    foreach ($name in 'report.json', 'journal.jsonl') {
        $file = Join-Path $Run $name
        if (-not (Test-Path -LiteralPath $file)) { continue }
        # A running gate appends to its journal: never open it in a way that blocks the writer.
        try {
            $reader = [IO.StreamReader]::new([IO.File]::Open($file, 'Open', 'Read', 'ReadWrite, Delete'))
            try { $head = [char[]]::new(2000); $n = $reader.Read($head, 0, 2000) } finally { $reader.Dispose() }
        } catch { return }
        # protoSha256 is the screen check's own mark: other tools also write a "gate" field.
        $text = [string]::new($head, 0, $n)
        if ($text -match '"protoSha256"\s*:' -and $text -match '"gate"\s*:\s*"([^"]+)"') { return $Matches[1] }
    }
}

# States of a run, from verdicts.json; $null when unreadable.
function Get-Verdicts {
    param([string]$Run)
    try { Get-Content -LiteralPath (Join-Path $Run 'verdicts.json') -Raw -ErrorAction Stop | ConvertFrom-Json -AsHashtable -ErrorAction Stop } catch { }
}

# Whether a run captured its screens: a report is written before the browser opens and again after failures, so its
# presence proves nothing. Parsed as a stream of JSON, because real reports reach 190 MB.
function Test-Complete {
    param([string]$Run)
    try {
        $stream = [IO.File]::Open((Join-Path $Run 'report.json'), 'Open', 'Read', 'ReadWrite, Delete')
        try {
            $doc = [Text.Json.JsonDocument]::Parse($stream)
            try {
                $top = $doc.RootElement
                $summary = $top.GetProperty('summary')
                $none = [Text.Json.JsonElement]::new()
                $summary.GetProperty('states').GetInt32() -gt 0 -and $summary.GetProperty('tooling-error').GetInt32() -eq 0 -and
                -not $top.GetProperty('incomplete').GetBoolean() -and -not $top.TryGetProperty('environment', [ref]$none)
            } finally { $doc.Dispose() }
        } finally { $stream.Dispose() }
    } catch { $false }   # unreadable or another shape: it replaces nothing
}

# A keep line that is not a full path stops all screenshot removal: better full than a protected run lost.
function Get-KeepList {
    $keepFile = Join-Path $StateDir 'storage-keep.txt'
    if (-not (Test-Path -LiteralPath $keepFile)) { return }
    foreach ($line in Get-Content -LiteralPath $keepFile -ErrorAction Stop) {
        $path = $line.Trim().Trim('"', "'")
        if (-not $path -or $path.StartsWith('#')) { continue }
        if (-not [IO.Path]::IsPathFullyQualified($path)) { throw "storage-keep.txt: not a full path: $line" }
        [IO.Path]::GetFullPath($path).TrimEnd('\')
    }
}

# Session scratchpads are temporary by definition and filled C: with 100,000 gate pictures (BL-1370). There, the pictures of a
# finished run (it has a report.json) go once nothing in the run has changed for 24 hours. Reports and contact sheets stay.
function Remove-ScratchpadShots {
    param([hashtable]$Tally, [DateTime]$Deadline)
    if (-not $ClaudeScratch -or -not (Test-Path -LiteralPath $ClaudeScratch)) { return }
    $root = [IO.Path]::GetFullPath($ClaudeScratch).TrimEnd('\')
    $keep = @(Get-KeepList)
    $options = [IO.EnumerationOptions]@{ RecurseSubdirectories = $true; IgnoreInaccessible = $true; AttributesToSkip = 'ReparsePoint'; MaxRecursionDepth = 3 }
    # <project>\<session>\scratchpad, never through a link.
    $link = [IO.FileAttributes]::ReparsePoint
    foreach ($pad in Get-ChildItem -Path (Join-Path $root '*\*\scratchpad') -Directory -Force -ErrorAction SilentlyContinue) {
        if (($pad.Attributes -bor $pad.Parent.Attributes -bor $pad.Parent.Parent.Attributes) -band $link) { continue }
        foreach ($report in $pad.EnumerateFiles('report.json', $options)) {
            if ([DateTime]::UtcNow -gt $Deadline) { return }
            $run = $report.Directory.FullName
            if ($keep | Where-Object { "$run\".StartsWith("$_\", [StringComparison]::OrdinalIgnoreCase) -or $_.StartsWith("$run\", [StringComparison]::OrdinalIgnoreCase) }) { continue }
            $shots = @(Get-ChildItem -LiteralPath $run -Directory -Force | Where-Object { $_.Name -in 'shots', 'delta' -and -not ($_.Attributes -band $link) })
            if (-not $shots) { continue }
            $newest = $report.LastWriteTimeUtc
            foreach ($f in Get-Files $run $Deadline) { if ($f.LastWriteTimeUtc -gt $newest) { $newest = $f.LastWriteTimeUtc } }
            if ([DateTime]::UtcNow -gt $Deadline) { return }   # a partial scan cannot prove the run is idle
            if (($Now - $newest).TotalHours -lt 24) { continue }
            foreach ($dir in $shots) {
                if (-not (Test-Disposable $dir.FullName $root)) { continue }
                foreach ($f in Get-Files $dir.FullName $Deadline) {
                    if ($f.Extension -ne '.png') { continue }
                    if ([DateTime]::UtcNow -gt $Deadline) { return }
                    Remove-One $f $Tally
                }
            }
        }
    }
}

# Every run that stays says why (BL-1650), so a full disk can be explained from the log.
function Write-Keep { param([string]$Run, [string]$Why) Write-Host "keep  ${Run}: $Why" }

function Remove-OldShots {
    param([hashtable]$Tally, [DateTime]$Deadline)
    if (-not (Test-Path -LiteralPath $ScratchRoot)) { return }
    # Without the keep list nothing is known to be protected, so a real run removes nothing.
    if (-not $DryRun -and -not (Test-Path -LiteralPath (Join-Path $StateDir 'storage-keep.txt'))) { return }
    $root = [IO.Path]::GetFullPath($ScratchRoot).TrimEnd('\')
    $keep = @(Get-KeepList)
    $options = [IO.EnumerationOptions]@{ RecurseSubdirectories = $true; IgnoreInaccessible = $true; AttributesToSkip = 'ReparsePoint'; MaxRecursionDepth = 6 }
    $deep = [IO.EnumerationOptions]@{ RecurseSubdirectories = $true; IgnoreInaccessible = $false; AttributesToSkip = 'ReparsePoint' }
    $complete = @{}
    $runs = foreach ($shots in [IO.DirectoryInfo]::new($root).EnumerateDirectories('shots', $options)) {
        if ([DateTime]::UtcNow -gt $Deadline) { return }
        $run = $shots.Parent.FullName
        $gate = Get-Gate $run
        if (-not $gate) { continue }
        $report = Join-Path $run 'report.json'
        [pscustomobject]@{
            run = $run; shots = $shots.FullName; gate = $gate
            finished = $(if (Test-Path -LiteralPath $report) { (Get-Item -LiteralPath $report).LastWriteTimeUtc })
        }
    }
    $running = @(Get-RunningPaths)
    if (-not $running) { return }   # no process list: cannot tell what is in use
    foreach ($r in $runs) {
        if ([DateTime]::UtcNow -gt $Deadline) { return }
        if ($keep | Where-Object { "$($r.run)\".StartsWith("$_\", [StringComparison]::OrdinalIgnoreCase) -or $_.StartsWith("$($r.run)\", [StringComparison]::OrdinalIgnoreCase) }) { Write-Keep $r.run 'storage-keep.txt protects it'; continue }
        # The run itself, or a folder above it below the root: a process given a parent may read anything inside.
        $used = $false
        for ($at = $r.run; $at.Length -gt $root.Length -and -not $used; $at = Split-Path $at) {
            $tail = if ($at -eq $r.run) { '(?![\w.-])' } else { '/?(?=["''\s]|$)' }
            $pattern = [regex]::Escape($at.Replace('\', '/')) + $tail
            $used = [bool]($running | Where-Object { $_ -match $pattern })
        }
        if ($used) { Write-Keep $r.run 'a running process names it or a folder above it'; continue }
        $newest = $null
        # A copy keeps the old write time, so a file is as new as the later of the two.
        try {
            foreach ($f in [IO.DirectoryInfo]::new($r.run).EnumerateFiles('*', $deep)) {
                if ([DateTime]::UtcNow -gt $Deadline) { return }
                $at = if ($f.CreationTimeUtc -gt $f.LastWriteTimeUtc) { $f.CreationTimeUtc } else { $f.LastWriteTimeUtc }
                if (-not $newest -or $at -gt $newest) { $newest = $at }
            }
        } catch { Write-Keep $r.run 'part of it cannot be read'; continue }
        if ([DateTime]::UtcNow -gt $Deadline) { return }   # a partial scan cannot prove the run is idle
        if (-not $newest) { Write-Keep $r.run 'it has no files'; continue }
        # The owner's decision of 1 Jan 2027 (round 2027-01-01-picture-retention): a replaced run's pictures go after
        # 3 quiet days, any run's after 7, reviewed or not. Reports, verdicts and logs always stay.
        $idle = ($Now - $newest).TotalHours
        if ($idle -lt 72) { Write-Keep $r.run 'it changed within the last 72 hours'; continue }
        if ($idle -lt 168) {
            $mine = Get-Verdicts $r.run
            if (-not $mine -or -not $mine.Count) { Write-Keep $r.run 'it has no readable verdicts, so it goes after 7 days'; continue }
            $covered = $runs | Where-Object { $_.gate -eq $r.gate -and $_.run -ne $r.run -and $_.finished -and $_.finished -gt $newest } | Where-Object {
                $theirs = Get-Verdicts $_.run
                $theirs -and -not @($mine.Keys | Where-Object { -not $theirs.ContainsKey($_) }).Count -and
                [IO.Directory]::GetFiles($_.shots, '*.png').Count -ge [Math]::Max(1, [IO.Directory]::GetFiles($r.shots, '*.png').Count) -and
                $(if (-not $complete.ContainsKey($_.run)) { $complete[$_.run] = Test-Complete $_.run }; $complete[$_.run])
            }
            if (-not $covered) { Write-Keep $r.run 'no newer finished run shows all of its screens, so it goes after 7 days'; continue }
        }
        # delta holds difference pictures and copies of the baseline's, for review: finished with when the shots are, often larger.
        $delta = [IO.DirectoryInfo]::new((Join-Path $r.run 'delta'))
        $folders = @($r.shots) + @(if ($delta.Exists -and -not ($delta.Attributes -band [IO.FileAttributes]::ReparsePoint)) { $delta.FullName })
        # One protected folder keeps the whole run.
        if ($folders | Where-Object { -not (Test-Disposable $_ $root) }) { Write-Keep $r.run 'git tracks it or it is not plain scratch'; continue }
        foreach ($dir in $folders) {
            foreach ($f in Get-Files $dir $Deadline) {
                if ($f.Extension -ne '.png') { continue }
                if ([DateTime]::UtcNow -gt $Deadline) { return }
                Remove-One $f $Tally
            }
        }
    }
}

# The owner's order of 29 Dec 2026: old screenshots, logs and output go. A run folder ($Depth levels under the root) is judged
# as one tree: a recording, a saved case, a gate run, a tool, a recent file or anything unreadable keeps all of it.
function Remove-OldOutput {
    param([string]$Base, [int]$Depth, [hashtable]$Tally, [DateTime]$Deadline)
    if ($OutputAgeDays -le 0 -or -not $Base -or -not (Test-Path -LiteralPath $Base)) { return }
    # Without the keep list nothing is known to be protected, so a real run removes nothing.
    if (-not $DryRun -and -not (Test-Path -LiteralPath (Join-Path $StateDir 'storage-keep.txt'))) { return }
    $root = [IO.Path]::GetFullPath($Base).TrimEnd('\')
    $keep = @(Get-KeepList)
    $running = @(Get-RunningPaths)
    if (-not $running) { return }   # no process list: cannot tell what is in use
    $cut = $Now.AddDays(-$OutputAgeDays)
    $flat = [IO.EnumerationOptions]@{ AttributesToSkip = 'ReparsePoint' }
    $deep = [IO.EnumerationOptions]@{ RecurseSubdirectories = $true; IgnoreInaccessible = $false; AttributesToSkip = 'ReparsePoint' }
    $evidence = '^(report\.json|journal\.jsonl|verdicts\.json|case\.db)|^bb-|\.unravis-case|\.minute$'
    $units = @([IO.DirectoryInfo]::new($root))
    foreach ($level in 1..$Depth) {
        $units = @(foreach ($d in $units) { try { $d.EnumerateDirectories('*', $flat) } catch { } })
    }
    if ($units.Count -gt 1) { $units = $units | Get-Random -Count $units.Count }   # a cut run must not always stop at the same folder
    $disposable = @{}
    foreach ($u in $units) {
        if ([DateTime]::UtcNow -gt $Deadline) { return }
        $path = $u.FullName
        if ($u.Attributes -band [IO.FileAttributes]::ReparsePoint) { continue }
        if ($keep | Where-Object { "$path\".StartsWith("$_\", [StringComparison]::OrdinalIgnoreCase) -or $_.StartsWith("$path\", [StringComparison]::OrdinalIgnoreCase) }) { continue }
        $fwd = $path.Replace('\', '/')
        if ($running | Where-Object { $_.IndexOf($fwd, [StringComparison]::OrdinalIgnoreCase) -ge 0 }) { continue }
        # A process given a parent folder (--baseline D:\Scratch\x) may read anything inside it.
        if ($Depth -gt 1) {
            $named = [regex]::Escape($u.Parent.FullName.Replace('\', '/')) + '/?(?=["''\s]|$)'
            if ($running | Where-Object { $_ -match $named }) { continue }
        }
        $files = [Collections.Generic.List[IO.FileInfo]]::new()
        $hold = $false
        try {
            foreach ($f in $u.EnumerateFiles('*', $deep)) {
                if ([DateTime]::UtcNow -gt $Deadline) { return }   # a partial scan cannot prove the folder is idle
                # go.exe or node.exe: an installed tool is in live use however old its files are.
                # A copy keeps the old write time, so a file is as new as the later of the two.
                if ($f.Name -match $evidence -or $f.Name -in 'go.exe', 'node.exe' -or $f.DirectoryName -match '\\crash(es)?(\\|$)' -or
                    $f.LastWriteTimeUtc -ge $cut -or $f.CreationTimeUtc -ge $cut) { $hold = $true; break }
                # Never inside a toolchain or a dependency tree: tools verify those files and break when one is missing.
                if ($f.DirectoryName -match '\\(node_modules|toolchains|testdata|vendor|site-packages|pkg\\mod|cache\\mod)(\\|$)') { continue }
                if ($f.Name -match '\.(png|log)$|^(unravis|homestretch|hs)[^\\]*\.exe$|\.test\.exe$') { $files.Add($f) }
            }
        } catch { continue }   # unreadable (or gone): what cannot be seen may be evidence
        if ($hold) { continue }
        foreach ($f in $files) {
            if ([DateTime]::UtcNow -gt $Deadline) { return }
            $dir = $f.DirectoryName
            if (-not $disposable.ContainsKey($dir)) { $disposable[$dir] = Test-Disposable $dir $root }
            if (-not $disposable[$dir]) { continue }
            # A locked old file is skipped, not a failed cleanup: a failure would rerun the whole cleanup every 5 minutes.
            $errors = $Tally.errors; $last = $Tally.lastError
            Remove-One $f $Tally
            $Tally.errors = $errors; $Tally.lastError = $last
        }
    }
}

# A project's temporary folder (<root>\<project>\tmp, root from storage-policy.json) is where its runs put TEMP, so what has had no
# new file for two days goes. A recording, a saved case, a kept, tracked, named or unreadable entry stays.
function Remove-IdleProjectTmp {
    param([hashtable]$Tally, [DateTime]$Deadline)
    $policy = Join-Path $StateDir 'storage-policy.json'
    if (-not (Test-Path -LiteralPath $policy)) { return }
    if (-not $DryRun -and -not (Test-Path -LiteralPath (Join-Path $StateDir 'storage-keep.txt'))) { return }
    $root = [string](Get-Content -LiteralPath $policy -Raw | ConvertFrom-Json).root
    if (-not [IO.Path]::IsPathFullyQualified($root)) { throw "storage-policy.json: root is not a full path: $root" }
    if (-not (Test-Path -LiteralPath $root)) { return }
    $keep = @(Get-KeepList)
    $running = @(Get-RunningPaths)
    if (-not $running) { return }
    $cut = $Now.AddHours(-48)
    $flat = [IO.EnumerationOptions]@{ AttributesToSkip = 'ReparsePoint' }
    $deep = [IO.EnumerationOptions]@{ RecurseSubdirectories = $true; IgnoreInaccessible = $false; AttributesToSkip = 'ReparsePoint' }
    # Every kind of file goes here, so the hold list is wide: reports, cases, bundles, recordings, databases, dumps, crash folders.
    $evidence = '^(report\.json|journal\.jsonl|verdicts\.json|case\.db|crash(es)?)(\.gz)?$|^bb-|\.unravis-case|\.minute$|\.manifest\.json$|\.(mp4|webm|mkv|zip|dmp|etl|db|sqlite3?)(-wal|-shm)?$'
    $entries = @(foreach ($project in [IO.DirectoryInfo]::new($root).EnumerateDirectories('*', $flat)) {
        $tmp = [IO.DirectoryInfo]::new((Join-Path $project.FullName 'tmp'))
        if ($tmp.Exists -and -not ($tmp.Attributes -band [IO.FileAttributes]::ReparsePoint)) { $tmp.EnumerateFileSystemInfos('*', $flat) }
    })
    if ($entries.Count -gt 1) { $entries = $entries | Get-Random -Count $entries.Count }
    foreach ($e in $entries) {
        if ([DateTime]::UtcNow -gt $Deadline) { return }
        $path = $e.FullName
        if ($e.Attributes -band [IO.FileAttributes]::ReparsePoint) { continue }
        if ($e.LastWriteTimeUtc -ge $cut -or $e.CreationTimeUtc -ge $cut) { continue }
        if ($keep | Where-Object { "$path\".StartsWith("$_\", [StringComparison]::OrdinalIgnoreCase) -or $_.StartsWith("$path\", [StringComparison]::OrdinalIgnoreCase) }) { continue }
        $fwd = $path.Replace('\', '/')
        if ($e.Name -match $evidence) { continue }
        if ($running | Where-Object { $_.IndexOf($fwd, [StringComparison]::OrdinalIgnoreCase) -ge 0 }) { continue }
        # A process given the tmp folder itself may read anything inside it.
        $named = [regex]::Escape((Split-Path $path).Replace('\', '/')) + '/?(?=["''\s]|$)'
        if ($running | Where-Object { $_ -match $named }) { continue }
        $isDir = $e -is [IO.DirectoryInfo]
        try {
            $all = @(if ($isDir) { foreach ($x in $e.EnumerateFileSystemInfos('*', $deep)) { if ([DateTime]::UtcNow -gt $Deadline) { return }; $x } } else { $e })
        } catch { continue }
        if ($all | Where-Object { $_.LastWriteTimeUtc -ge $cut -or $_.CreationTimeUtc -ge $cut -or $_.Name -match $evidence -or $_.Name -eq '.git' } | Select-Object -First 1) { continue }
        if (-not (Test-Disposable $(if ($isDir) { $path } else { Split-Path $path }) $root)) { continue }
        $errors = $Tally.errors; $last = $Tally.lastError
        foreach ($f in $all) { if ($f -is [IO.FileInfo]) { if ([DateTime]::UtcNow -gt $Deadline) { return }; Remove-One $f $Tally } }
        $Tally.errors = $errors; $Tally.lastError = $last
        if ($isDir -and -not $DryRun) {
            # Empty folders only, deepest first: anything left behind keeps its folder.
            foreach ($d in @($all | Where-Object { $_ -is [IO.DirectoryInfo] } | Sort-Object { $_.FullName.Length } -Descending) + $e) { try { [IO.Directory]::Delete($d.FullName) } catch { } }
        }
    }
}

# Command lines of the running processes, one spelling for Windows, forward-slash, JSON-escaped and Git Bash (/d/x) paths.
function Get-RunningPaths {
    $lines = if ($RunningLines) { $RunningLines } else { @(Get-CimInstance Win32_Process | ForEach-Object CommandLine) }
    $lines | Where-Object { $_ } | ForEach-Object { $_.Replace('\\', '\').Replace('\', '/') -replace '(?<![\w:./])/([a-z])/', '$1:/' }
}

# A Go build cache inside scratch (a run's own GOCACHE) is rebuilt by the next build: 9 GB of them sat on D: (30 Dec 2026).
# Go writes a marker README, and refreshes an entry's time when it uses it, so a cache with nothing newer than a day is idle.
# Only the entries in its two-hex folders go.
function Remove-IdleScratchGoCaches {
    param([string]$Base, [hashtable]$Tally, [DateTime]$Deadline)
    if (-not $Base -or -not (Test-Path -LiteralPath $Base)) { return }
    if (-not $DryRun -and -not (Test-Path -LiteralPath (Join-Path $StateDir 'storage-keep.txt'))) { return }
    $root = [IO.Path]::GetFullPath($Base).TrimEnd('\')
    $keep = @(Get-KeepList)
    $running = @(Get-RunningPaths)
    if (-not $running) { return }
    $flat = [IO.EnumerationOptions]@{ AttributesToSkip = 'ReparsePoint' }
    $units = @([IO.DirectoryInfo]::new($root).EnumerateDirectories() | Where-Object { -not ($_.Attributes -band [IO.FileAttributes]::ReparsePoint) })
    if ($units.Count -gt 1) { $units = $units | Get-Random -Count $units.Count }
    foreach ($u in $units) {
        if ([DateTime]::UtcNow -gt $Deadline) { return }
        if ($running | Where-Object { $_.IndexOf($u.FullName.Replace('\', '/'), [StringComparison]::OrdinalIgnoreCase) -ge 0 }) { continue }
        # Walked folder by folder so the deadline holds in a large tree with no cache in it.
        $open = [Collections.Generic.Stack[object]]::new()
        $open.Push(@($u, 0))
        while ($open.Count) {
            if ([DateTime]::UtcNow -gt $Deadline) { return }
            $dir, $level = $open.Pop()
            $cache = $dir.FullName
            if (-not [IO.File]::Exists("$cache\trim.txt")) {
                if ($level -lt 8) {
                    # Never a cache, and the biggest trees: not worth the walk.
                    try { foreach ($child in $dir.EnumerateDirectories('*', $flat)) { if ($child.Name -notin '.git', 'node_modules', 'shots', 'delta', 'states') { $open.Push(@($child, ($level + 1))) } } } catch { }
                }
                continue
            }
            if ($keep | Where-Object { "$cache\".StartsWith("$_\", [StringComparison]::OrdinalIgnoreCase) -or $_.StartsWith("$cache\", [StringComparison]::OrdinalIgnoreCase) }) { continue }
            $readme = Join-Path $cache 'README'
            if (-not (Test-Path -LiteralPath $readme) -or -not (Select-String -LiteralPath $readme -SimpleMatch 'cached build artifacts from the Go build system' -Quiet)) { continue }
            # Only Go's own layout, one level down: a clone or saved output below a cache keeps its two-hex folders.
            $entries = @(foreach ($sub in $dir.EnumerateDirectories('??', $flat)) {
                if ($sub.Name -match '^[0-9a-f]{2}$') { Get-Files $sub.FullName $Deadline | Where-Object { $_.DirectoryName -eq $sub.FullName -and $_.Name -match '^[0-9a-f]{64}-[ad]$' } }
            })
            if ([DateTime]::UtcNow -gt $Deadline) { return }   # a partial scan cannot prove the cache is idle
            # A copy keeps the old write time, so an entry is as new as the later of the two.
            $cut = $Now.AddHours(-24)
            if ($entries | Where-Object { $_.LastWriteTimeUtc -gt $cut -or $_.CreationTimeUtc -gt $cut } | Select-Object -First 1) { continue }
            if (-not $entries -or -not (Test-Disposable $cache $root)) { continue }
            foreach ($f in $entries) {
                if ([DateTime]::UtcNow -gt $Deadline) { return }
                $f.Refresh()
                if ($f.LastWriteTimeUtc -gt $cut) { break }   # a build started using it
                # A locked entry is skipped, not a failed cleanup: a failure would rerun the whole cleanup every 5 minutes.
                $errors = $Tally.errors; $last = $Tally.lastError
                Remove-One $f $Tally
                $Tally.errors = $errors; $Tally.lastError = $last
            }
        }
    }
}

function Remove-One {
    param([IO.FileInfo]$File, [hashtable]$Tally)
    $size = $File.Length
    if ($DryRun) {
        Write-Host "would delete $size $($File.FullName)"
        $drive = $File.FullName.Substring(0, 1).ToUpperInvariant()
        $Tally.freed[$drive] = [long]$Tally.freed[$drive] + $size
        return
    }
    try {
        $File.Delete()
        $drive = $File.FullName.Substring(0, 1).ToUpperInvariant()
        $Tally.freed[$drive] = [long]$Tally.freed[$drive] + $size
    } catch { $Tally.errors++; $Tally.lastError = $_.Exception.Message }
}

# Oldest entries first until under the limit, never one used in the last 2 hours (Go refreshes the time on use).
function Remove-OldGoCache {
    param([double]$MinAgeHours, [hashtable]$Tally, [DateTime]$Deadline)
    $age = [Math]::Max(2, $MinAgeHours)
    foreach ($dir in $GoCacheDirs) {
        if (-not (Test-Path -LiteralPath $dir)) { continue }
        $entries = @(Get-Files $dir $Deadline | Where-Object { $_.Directory.Name -match '^[0-9a-f]{2}$' })
        $total = [long]($entries | Measure-Object -Property Length -Sum).Sum
        foreach ($f in $entries | Sort-Object LastWriteTimeUtc) {
            if ($total -le $GoCacheLimit -or ($Now - $f.LastWriteTimeUtc).TotalHours -lt $age -or [DateTime]::UtcNow -gt $Deadline) { break }
            $size = $f.Length
            Remove-One $f $Tally
            $total -= $size
        }
    }
}

# The local test system keeps the Linux build cache of the owner's runs in a Docker volume (internal/localci/docker.go). Nothing
# else bounds it: it reached 35 GB inside Docker's disk on D:. It is only a cache, so the entries used longest ago go until it fits
# the same limit as the Go caches on this PC, never one used within the last day (lower ages would only make the Linux tests
# start cold, since trimming does not free the drive). Docker's disk file does not shrink by itself: this
# stops it growing, and the room is reused, but it does not show as free space on the drive, so it is not counted as reclaimed.
function Invoke-Docker {
    param([string[]]$Arguments, [int]$Seconds)
    $info = [Diagnostics.ProcessStartInfo]@{ FileName = $Docker; UseShellExecute = $false; CreateNoWindow = $true; RedirectStandardOutput = $true; RedirectStandardError = $true }
    if ($Docker -like '*.ps1') { $info.FileName = 'pwsh'; foreach ($a in '-NoProfile', '-File', $Docker) { $info.ArgumentList.Add($a) } }
    foreach ($a in $Arguments) { $info.ArgumentList.Add($a) }
    try { $p = [Diagnostics.Process]::Start($info) } catch { return }   # no Docker on this PC
    $out = $p.StandardOutput.ReadToEndAsync()
    $errors = $p.StandardError.ReadToEndAsync()
    if (-not $p.WaitForExit($Seconds * 1000)) { try { $p.Kill($true) } catch { }; return }
    [pscustomobject]@{ code = $p.ExitCode; out = $out.Result.Trim(); err = $errors.Result.Trim() }
}

# Returns the bytes freed inside Docker's disk; $null when there was nothing to do it with (no Docker, no volume, no image).
function Limit-DockerGoCache {
    if (-not $Docker) { return }
    # Another Windows account can take the Docker pipe while Docker is down, so ask whose it is before the first call.
    $dockerOwnerCheck = $DockerOwnerScript
    if (-not $dockerOwnerCheck) {
        $dockerOwnerCheck = Join-Path $PSScriptRoot 'ci\docker-owner.mjs'
        if (-not (Test-Path -LiteralPath $dockerOwnerCheck)) { $dockerOwnerCheck = Join-Path $PSScriptRoot '..\ci\docker-owner.mjs' }
    }
    $said = & node $dockerOwnerCheck 2>&1
    if ($LASTEXITCODE -eq 3) { return }   # no Docker runs
    if ($LASTEXITCODE -ne 0) { throw "Docker not used: $said" }
    $volume = Invoke-Docker @('volume', 'inspect', $DockerCacheVolume) 30
    if (-not $volume -or $volume.code -ne 0) { return }
    # One of the test system's own images, already on this PC: nothing is ever downloaded for this.
    $images = Invoke-Docker @('images', '--format', '{{.Repository}}:{{.Tag}}', 'localci-linux') 30
    if (-not $images -or $images.code -ne 0 -or -not $images.out) { return }
    $image = ($images.out -split "`n")[0].Trim()
    $script = 'k(){ du -sk /c | cut -f1; }; b=$(k); for h in 96 48 24; do [ $(k) -gt LIMIT ] || break; ' +
        'find /c -mindepth 2 -type f -mmin +$((h*60)) -delete; done; echo $b $(k)'
    if ($DryRun) { $script = 'b=$(du -sk /c | cut -f1); echo $b $b' }
    $script = $script.Replace('LIMIT', [string][long]($GoCacheLimit / 1KB))
    $name = 'unravis-cache-trim'
    $run = Invoke-Docker @('run', '--rm', '--name', $name, '--pull', 'never', '--network', 'none', '--user', '1001:1001',
        '-v', "${DockerCacheVolume}:/c", '--entrypoint', 'sh', $image, '-c', $script) 120
    if (-not $run) { [void](Invoke-Docker @('rm', '-f', $name) 30); throw 'trimming the Docker build cache took too long' }
    if ($run.code -ne 0 -or $run.out -notmatch '^(\d+) (\d+)$') { throw "trimming the Docker build cache failed: $($run.err)" }
    if ($DryRun) { Write-Host ('docker build cache {0:n1} GB, limit {1:n1} GB' -f ([long]$Matches[1] / 1MB), ($GoCacheLimit / 1GB)); return }
    [Math]::Max([long]0, ([long]$Matches[1] - [long]$Matches[2]) * 1KB)
}

function Write-Atomic {
    param([string]$Path, [string]$Text)
    $temp = "$Path.tmp"
    [IO.File]::WriteAllText($temp, $Text)
    [IO.File]::Move($temp, $Path, $true)
}

if (-not $PSBoundParameters.ContainsKey('ClaudeScratch') -and -not $PSBoundParameters.ContainsKey('ScratchRoot')) { $ClaudeScratch = Join-Path ([IO.Path]::GetTempPath()) 'claude' }
# A test run with fake drives never touches the real Docker.
if ($FakeDrives -and -not $PSBoundParameters.ContainsKey('Docker')) { $Docker = '' }
New-Item -ItemType Directory -Force -Path $StateDir | Out-Null
$stateFile = Join-Path $StateDir 'storage-state.json'
$historyFile = Join-Path $StateDir 'storage-history.csv'
$lockName = 'Global\UnravisStorageGuard' + $(if ($FakeDrives) { '-test' } else { '' })
$mutex = [Threading.Mutex]::new($false, $lockName)
try { $owned = $mutex.WaitOne(0) } catch [Threading.AbandonedMutexException] { $owned = $true }
if (-not $owned) { exit 0 }

try {
    $previous = $null
    try { $previous = Get-Content -LiteralPath $stateFile -Raw | ConvertFrom-Json } catch { }
    $history = @()
    if (Test-Path -LiteralPath $historyFile) {
        $history = @(Get-Content -LiteralPath $historyFile | ForEach-Object {
            $p = $_ -split ','
            if ($p.Count -eq 3) { try { [pscustomobject]@{ at = [DateTime]::Parse($p[0], $null, 'RoundtripKind'); drive = $p[1]; free = [long]$p[2] } } catch { } }
        })
    }

    $before = Get-Drives
    $states = [ordered]@{}
    foreach ($name in $before.Keys) { $states[$name] = Get-DriveState $name $before[$name] $history }
    $levels = @($states.Values | ForEach-Object level)
    $worst = if ($levels -contains 'critical') { 'critical' } elseif ($levels -contains 'warn') { 'warn' } else { 'ok' }

    $cleanup = $previous.cleanup
    $tasksStartedAt = $previous.tasksStartedAt
    function Save-State([bool]$Admit) {
        if ($DryRun) { return }
        Write-Atomic $stateFile ([ordered]@{
            schema = 1; ts = [DateTime]::UtcNow.ToString('o'); taskName = $TaskName; nextDueAt = $Now.AddMinutes($EveryMinutes).ToString('o')
            drives = $states; admitHeavy = $Admit; cleanup = $cleanup; tasksStartedAt = $tasksStartedAt
        } | ConvertTo-Json -Depth 6)
    }
    # Hold heavy work at critical; once held, release only when nothing is critical and each drive has 5 GB of margin.
    function Test-Admit {
        foreach ($s in $states.Values) {
            if ($s.level -eq 'critical') { return $false }
            if ($previous -and $previous.admitHeavy -eq $false -and $s.freeBytes -lt $s.floorBytes * 1.3 + 5GB) { return $false }
        }
        $true
    }
    # Written before the cleanup too: a slow or killed cleanup must not stop the readings.
    Save-State (Test-Admit)
    $lastEnded = $null
    if ($cleanup.endedAt) { $lastEnded = ([DateTime]$cleanup.endedAt).ToUniversalTime() }
    # Under pressure on every run; otherwise routine retention once an hour (and after a failed cleanup).
    # A scan that found nothing enough waits half an hour unless a drive got worse; the readings still run every time.
    $minutes = if ($lastEnded) { ($Now - $lastEnded).TotalMinutes } else { 1e9 }
    $rank = @{ ok = 0; warn = 1; critical = 2 }
    $worse = -not $cleanup.level -or $rank[$worst] -gt $rank[[string]$cleanup.level]
    $pressed = $worst -ne 'ok' -and ($worse -or $cleanup.result -notin 'none', 'ineffective' -or $minutes -ge 30)
    if ($DryRun -or $pressed -or $minutes -ge 55 -or $cleanup.result -eq 'failed') {
        $startedAt = [DateTime]::UtcNow
        $tally = @{ freed = @{}; errors = 0; lastError = $null }
        $deadline = $startedAt.AddSeconds($BudgetSeconds)
        $cacheAge = @{ ok = 24; warn = 6; critical = 2 }[$worst]
        $failure = $null
        # Scratchpads go first with their own slice, so the other two steps can never use up their time (they once took it all).
        $slice = $startedAt.AddSeconds([Math]::Min(60, $BudgetSeconds))
        try { Remove-ScratchpadShots $tally $slice } catch { $failure = $_.Exception.Message }
        $cutOff = @(if ($ClaudeScratch -and [DateTime]::UtcNow -gt $slice) { 'scratchpads' })
        foreach ($step in { Remove-OldGoCache $cacheAge $tally $deadline }, { Remove-OldShots $tally $deadline }) {
            try { & $step } catch { $failure = $_.Exception.Message }
        }
        if ([DateTime]::UtcNow -gt $deadline) { $cutOff += 'cache or gate runs' }
        # Its own slice after the others: it can neither be starved by them nor starve them. Deleted files stay deleted, so a cut scan resumes.
        # Each root has its own slice, so a large first root cannot starve the second.
        foreach ($base in $ScratchRoot, $ClaudeScratch) {
            # Finding the Go caches alone took 11 s on D: (31 Dec 2026), more than a third of a 30 s slice.
            $seconds = [Math]::Max(60, $BudgetSeconds / 3)
            $outputSlice = [DateTime]::UtcNow.AddSeconds($seconds)
            # A run's own Go caches first, in at most a third of the slice.
            $goSlice = [DateTime]::UtcNow.AddSeconds($seconds / 3)
            try { Remove-IdleScratchGoCaches $base $tally $goSlice } catch { $failure = $_.Exception.Message }
            if ([DateTime]::UtcNow -gt $goSlice) { $cutOff += 'scratch Go caches' }
            try { Remove-OldOutput $base $(if ($base -eq $ClaudeScratch) { 2 } else { 1 }) $tally $outputSlice } catch { $failure = $_.Exception.Message }
            if ([DateTime]::UtcNow -gt $outputSlice) { $cutOff += 'old output' }
        }
        $tmpSlice = [DateTime]::UtcNow.AddSeconds(30)
        try { Remove-IdleProjectTmp $tally $tmpSlice } catch { $failure = $_.Exception.Message }
        if ([DateTime]::UtcNow -gt $tmpSlice) { $cutOff += 'project tmp' }
        $dockerFreed = $null
        $dockerError = $null
        # Reported on its own: a Docker fault must not make the drive cleanup look failed and rescan every run.
        try { $dockerFreed = Limit-DockerGoCache } catch { $dockerError = $_.Exception.Message }
        $after = Get-Drives -After
        $freed = [long]($tally.freed.Values | Measure-Object -Sum).Sum
        $still = @($after.Keys | Where-Object { (Get-DriveState $_ $after[$_] $history).level -ne 'ok' })
        # Others free space too (the CI agent trims its own store): a pressured drive that gained is not an ineffective run.
        $gained = [long]0
        foreach ($n in $still) { if ($before[$n]) { $gained += [Math]::Max([long]0, [long]($after[$n].free - $before[$n].free)) } }
        $result = if ($failure -or ($tally.errors -gt 0 -and $freed -eq 0)) { 'failed' }
                  elseif ($still.Count -gt 0 -and $freed -lt 1GB -and $gained -lt 1GB) { 'ineffective' }
                  elseif ($freed -eq 0) { 'none' } else { 'ok' }
        $streak = if ($result -in 'ineffective', 'failed') { [int]$cleanup.ineffectiveRuns + 1 } else { 0 }
        $perDrive = { param($source) $h = [ordered]@{}; foreach ($n in $before.Keys) { $h[$n] = [long]$source[$n] }; $h }
        $beforeFree = @{}; $afterFree = @{}
        foreach ($n in $before.Keys) { $beforeFree[$n] = $before[$n].free; $afterFree[$n] = $after[$n].free }
        $cleanup = [ordered]@{
            startedAt = $startedAt.ToString('o'); endedAt = [DateTime]::UtcNow.ToString('o'); ok = $result -ne 'failed'
            reclaimedBytes = $freed; error = $(if ($failure) { $failure } else { $tally.lastError }); ineffectiveRuns = $streak
            result = $result; level = $worst; cutOff = ($cutOff -join ', '); dockerCacheFreedBytes = $dockerFreed; dockerCacheError = $dockerError; freedBytes = (& $perDrive $tally.freed); beforeBytes = (& $perDrive $beforeFree); afterBytes = (& $perDrive $afterFree)
        }
        foreach ($name in $after.Keys) { $states[$name] = Get-DriveState $name $after[$name] $history }
        # Worktrees, temp folders and caches belong to the two existing cleaners: ask them early, at most hourly.
        # The disk sweep only reacts to C:, so D: pressure alone does not start it.
        $due = -not $tasksStartedAt -or ($Now - ([DateTime]$tasksStartedAt).ToUniversalTime()).TotalMinutes -ge 60
        if (-not $NoTasks -and -not $DryRun -and $worst -ne 'ok' -and $due) {
            $tasks = @('Unravis-Housekeeping')
            if ($states.C -and $states.C.level -ne 'ok') { $tasks += 'Unravis-DiskSweep' }
            foreach ($task in $tasks) { try { Start-ScheduledTask -TaskName $task } catch { } }
            $tasksStartedAt = $Now.ToString('o')
        }
    }

    Save-State (Test-Admit)

    $lines = @($history | Where-Object { ($Now - $_.at).TotalHours -le 6 } | ForEach-Object { '{0},{1},{2}' -f $_.at.ToString('o'), $_.drive, $_.free })
    foreach ($name in $states.Keys) { $lines += '{0},{1},{2}' -f $Now.ToString('o'), $name, $states[$name].freeBytes }
    if (-not $DryRun) { Write-Atomic $historyFile (($lines -join "`n") + "`n") }
} finally {
    $mutex.ReleaseMutex()
    $mutex.Dispose()
}
exit 0
