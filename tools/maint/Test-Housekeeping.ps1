<#
.SYNOPSIS  Tests Housekeeping.ps1 (and the owner filter it adds to Clean-Scratch.ps1) on a throwaway tree. Touches nothing outside it. Exit 1 on any failure.
#>
$ErrorActionPreference = 'Stop'
# A release running on this PC must not change what these checks see: they get a release folder of their own, with no lock held.
$env:UNRAVIS_RELEASE_DATA = Join-Path ([IO.Path]::GetTempPath()) ('unravis-hk-release-' + [guid]::NewGuid().ToString('N'))
$here = Split-Path -Parent $MyInvocation.MyCommand.Path
$hk = Join-Path $here 'Housekeeping.ps1'
. (Join-Path $here 'Clean-Scratch.ps1')
. $hk

$fail = 0
function Check { param([bool]$Cond, [string]$Name) if ($Cond) { Write-Host "ok    $Name" } else { Write-Host "FAIL  $Name"; $script:fail++ } }
function G { param([string]$Dir) $o = & git -c user.email=t@t -c user.name=t -c protocol.file.allow=always -C $Dir @args 2>&1; if ($LASTEXITCODE -ne 0) { throw "git $args failed: $o" }; return $o }

$base = Join-Path ([IO.Path]::GetTempPath()) ('hk-test-' + [guid]::NewGuid().ToString('N').Substring(0, 8))
$local = Join-Path $base 'Local'
$temp = Join-Path $local 'Temp'
$claude = Join-Path $temp 'claude'
$home2 = Join-Path $base 'Home'
$projects = Join-Path $home2 '.claude\projects'
$scratch = Join-Path $base 'Scratch'
$origin = Join-Path $base 'origin.git'
$repo = Join-Path $base 'repo'
$now = [datetime]::UtcNow
$clock = $now.AddDays(3)   # everything real is "old" by then; things meant to be recent are stamped just before $clock

function Set-All {
    param([string]$Path, [datetime]$When)
    foreach ($i in @(Get-ChildItem -LiteralPath $Path -Recurse -Force -ErrorAction SilentlyContinue | Sort-Object { $_.FullName.Length } -Descending)) { $i.CreationTimeUtc = $When; $i.LastWriteTimeUtc = $When }
    $d = Get-Item -LiteralPath $Path -Force; $d.CreationTimeUtc = $When; $d.LastWriteTimeUtc = $When
}
function Set-Worktree-Time {
    param([string]$Wt, [datetime]$When)
    $m = [regex]::Match((Get-Content -LiteralPath (Join-Path $Wt '.git') -Raw), 'gitdir:\s*(.+)')
    if ($m.Success) { Set-All $m.Groups[1].Value.Trim() $When }
    Set-All $Wt $When
}
function New-Session {
    param([string]$Hash, [string]$Id, [bool]$Mine, [datetime]$ScratchTime, [datetime]$TranscriptTime)
    $d = Join-Path $claude "$Hash\$Id"
    New-Item -ItemType Directory -Force -Path (Join-Path $d 'scratchpad') | Out-Null
    [IO.File]::WriteAllBytes((Join-Path $d 'scratchpad\a.bin'), (New-Object byte[] 4096))
    Set-All $d $ScratchTime
    if ($Mine) {
        $f = Join-Path $projectDir "$Id.jsonl"
        Set-Content -LiteralPath $f -Value '{}'
        (Get-Item -LiteralPath $f).LastWriteTimeUtc = $TranscriptTime
    }
    return $d
}
function Run { param([bool]$Apply, [string[]]$Running = @(), [string[]]$Protect = @()) Invoke-HousekeepingRun -Repo $repo -DoApply $Apply -Clock $clock -TempRoot $temp -ProjectsRoot $projects -ScratchRoots @($scratch) -Running $Running -Protect $Protect -GoCacheLimitGB 0 6>$null }

$pw0 = (Get-Command pwsh).Source
try {
    # ---- a real repository with a remote, develop and master, and registered worktrees
    New-Item -ItemType Directory -Force -Path $claude, $projects, $scratch | Out-Null
    & git init --bare -q -b develop $origin
    & git clone -q $origin $repo 2>&1 | Out-Null
    G $repo checkout -q -b develop | Out-Null
    Set-Content -LiteralPath (Join-Path $repo 'a.txt') -Value 'a'
    G $repo add a.txt | Out-Null; G $repo commit -q -m init | Out-Null
    G $repo push -q origin develop | Out-Null; G $repo push -q origin develop:master | Out-Null
    $projectDir = Join-Path $projects (ConvertTo-ProjectName $repo)
    New-Item -ItemType Directory -Force -Path $projectDir | Out-Null
    Check ((ConvertTo-ProjectName 'D:\Projects\api-audit-explorer') -ceq 'D--Projects-api-audit-explorer') 'project folder name matches the Claude convention'

    # worktrees
    $wtMerged = Join-Path $scratch 'wt-merged'; G $repo worktree add -q -b b-merged $wtMerged | Out-Null
    $wtDirty = Join-Path $scratch 'wt-dirty'; G $repo worktree add -q -b b-dirty $wtDirty | Out-Null
    Set-Content -LiteralPath (Join-Path $wtDirty 'new.txt') -Value 'untracked'
    $wtUnmerged = Join-Path $scratch 'wt-unmerged'; G $repo worktree add -q -b b-unmerged $wtUnmerged | Out-Null
    Set-Content -LiteralPath (Join-Path $wtUnmerged 'u.txt') -Value 'u'; G $wtUnmerged add u.txt | Out-Null; G $wtUnmerged commit -q -m work | Out-Null
    $wtActive = Join-Path $scratch 'wt-active'; G $repo worktree add -q -b b-active $wtActive | Out-Null
    $wtRecent = Join-Path $scratch 'wt-recent'; G $repo worktree add -q -b b-recent $wtRecent | Out-Null
    $wtOutside = Join-Path $base 'elsewhere-wt'; G $repo worktree add -q -b b-outside $wtOutside | Out-Null
    foreach ($w in $wtMerged, $wtDirty, $wtUnmerged, $wtActive, $wtOutside) { Set-Worktree-Time $w $now.AddDays(-2) }
    Set-Worktree-Time $wtRecent $clock.AddHours(-1)

    # sessions: mine (old, live transcript, no transcript), another repository's, and a second hash dir
    $sOld = New-Session 'hashA' 'aaaaaaaa-old' $true $now.AddDays(-2) $now.AddDays(-2)
    $sLive = New-Session 'hashA' 'bbbbbbbb-live' $true $now.AddDays(-2) $clock.AddMinutes(-10)
    $sNoTr = New-Session 'hashA' 'cccccccc-nomap' $false $now.AddDays(-2) $now
    $sOther = New-Session 'hashB' 'dddddddd-other' $false $now.AddDays(-2) $now
    $sRun = New-Session 'hashB' 'eeeeeeee-run' $true $now.AddDays(-2) $now.AddDays(-2)
    $otherProj = Join-Path $projects 'D--Some-Other-Repo'; New-Item -ItemType Directory -Force -Path $otherProj | Out-Null
    Set-Content -LiteralPath (Join-Path $otherProj 'ffffffff-foreign.jsonl') -Value '{}'
    $sForeign = New-Session 'hashB' 'ffffffff-foreign' $false $now.AddDays(-2) $now
    # temp pattern folders
    $tProbe = Join-Path $temp 'unravis-probe-1'; New-Item -ItemType Directory -Force -Path $tProbe | Out-Null; [IO.File]::WriteAllBytes((Join-Path $tProbe 'x.bin'), (New-Object byte[] 4096)); Set-All $tProbe $now.AddDays(-2)
    $tDevRun = Join-Path $temp 'unravis-dev-live'; New-Item -ItemType Directory -Force -Path $tDevRun | Out-Null; Set-All $tDevRun $now.AddDays(-2)
    $tUci = Join-Path $temp 'uci-keepme'; New-Item -ItemType Directory -Force -Path $tUci | Out-Null; Set-All $tUci $now.AddDays(-9)
    $tOtherTemp = Join-Path $temp 'something-else'; New-Item -ItemType Directory -Force -Path $tOtherTemp | Out-Null; Set-All $tOtherTemp $now.AddDays(-9)

    # board-evidence test fixtures hold a half-made clone; the same broken clone under another name must still be kept
    $mk = { param($name, $when) $d = Join-Path $temp $name; New-Item -ItemType Directory -Force -Path (Join-Path $d 'repo\.git') | Out-Null; [IO.File]::WriteAllBytes((Join-Path $d 'repo\.git\pack'), (New-Object byte[] 4096)); Set-All $d $when; $d }
    $tRev = & $mk 'board-rev-test-Ab12cd' $now.AddDays(-2)
    $tRevNew = & $mk 'board-rev-test-Ef34gh' $clock.AddHours(-1)
    $tRevRun = & $mk 'board-rev-test-Ij56kl' $now.AddDays(-2)
    $tRevOdd = & $mk 'board-rev-test-my-own-work' $now.AddDays(-2)
    $tProbeGit = & $mk 'unravis-probe-git' $now.AddDays(-2)

    $script:ProcessLinesOverride = @('x')   # the re-check after a rename reads this, not the real process list
    $running = @("C:\tool\x.exe --cwd $wtActive", 'node server.js --dir ' + $tDevRun, 'claude.exe --resume eeeeeeee-run', 'git.exe clone x ' + (Join-Path $tRevRun 'repo'))

    # ---- dry run changes nothing
    $r = Run $false $running
    Check ((Test-Path $sOld) -and (Test-Path $wtMerged) -and (Test-Path $tProbe)) 'dry run deletes nothing'
    Check ($r.ScratchWould -gt 0 -and $r.WtWould -ge 1 -and $r.TempWould -gt 0) 'dry run reports what it would free'

    # ---- real run
    $r = Run $true $running
    Check (-not (Test-Path $sOld)) 'old session of this repo with an old transcript is deleted'
    Check (Test-Path $sLive) 'old scratch is KEPT when its transcript changed within the idle window'
    Check (Test-Path $sNoTr) 'session without a transcript in this repo is kept'
    Check (Test-Path $sOther) 'session in another hash folder with no transcript is untouched'
    Check (Test-Path $sForeign) "another repository's session (transcript in another project folder) is untouched"
    Check (Test-Path $sRun) 'a session named by a running process is kept'
    Check (-not (Test-Path $wtMerged)) 'merged, clean, idle worktree is removed'
    Check ((Test-Path $wtDirty) -and (Test-Path (Join-Path $wtDirty 'new.txt'))) 'worktree with an untracked file is kept'
    Check (Test-Path $wtUnmerged) 'worktree with unmerged commits is kept'
    Check (Test-Path $wtActive) 'worktree named by a running process is kept'
    Check (Test-Path $wtRecent) 'recently touched worktree is kept'
    Check (Test-Path $wtOutside) 'worktree outside the scratch folders is kept'
    Check (Test-Path $repo) 'main checkout is kept'
    Check ((G $repo branch --list b-merged) -match 'b-merged') 'the branch of a removed worktree still exists'
    Check (-not (Test-Path $tProbe)) 'unravis-probe folder is deleted'
    Check (Test-Path $tDevRun) 'unravis-dev folder named by a running process is kept'
    Check (-not (Test-Path $tRev)) 'old half-cloned board-rev-test fixture is deleted'
    Check ((Test-Path $tRevNew) -and (Test-Path $tRevRun)) 'recent or in-use board-rev-test fixture is kept'
    Check ((Test-Path $tRevOdd) -and (Test-Path $tProbeGit)) 'a broken clone under any other name is kept'
    Check ((Test-Path $tUci) -and (Test-Path $tOtherTemp)) 'uci-* and unrelated Temp folders are untouched'
    Check ($r.ScratchFreed -gt 0 -and $r.WtRemoved -eq 1) 'run reports what it freed'

    # ---- idempotent: a second run finds nothing more
    $r2 = Run $true $running
    Check ($r2.ScratchFreed -eq 0 -and $r2.WtRemoved -eq 0 -and $r2.TempFreed -eq 0) 'second run changes nothing'

    # ---- the checkout in use is protected even when it would qualify
    $wtSelf = Join-Path $scratch 'wt-self'; G $repo worktree add -q -b b-self $wtSelf | Out-Null; Set-Worktree-Time $wtSelf $now.AddDays(-2)
    $null = Run $true $running @($wtSelf)
    Check (Test-Path $wtSelf) 'the checkout that runs the script is never removed'

    # ---- fetch failure keeps everything
    $wtF = Join-Path $scratch 'wt-fetch'; G $repo worktree add -q -b b-fetch $wtF | Out-Null; Set-Worktree-Time $wtF $now.AddDays(-2)
    G $repo remote set-url origin (Join-Path $base 'missing.git') | Out-Null
    $null = Run $true $running
    Check (Test-Path $wtF) 'a failed fetch keeps the worktree'
    G $repo remote set-url origin $origin | Out-Null

    # ---- ignored files are in no branch: a worktree holding one is kept, one holding only rebuildable folders goes
    Add-Content -LiteralPath (Join-Path $repo '.git\info\exclude') -Value @('secret.local', 'node_modules/', '__pycache__/', '.pytest_cache/')
    $wtIgn = Join-Path $scratch 'wt-ignored'; G $repo worktree add -q -b b-ign $wtIgn | Out-Null
    Set-Content -LiteralPath (Join-Path $wtIgn 'secret.local') -Value 'customer extract'; Set-Worktree-Time $wtIgn $now.AddDays(-2)
    $wtNm = Join-Path $scratch 'wt-nodemod'; G $repo worktree add -q -b b-nm $wtNm | Out-Null
    New-Item -ItemType Directory -Force -Path (Join-Path $wtNm 'node_modules') | Out-Null; Set-Content -LiteralPath (Join-Path $wtNm 'node_modules\x.js') -Value '1'; foreach ($c in '__pycache__', '.pytest_cache') { New-Item -ItemType Directory -Force -Path (Join-Path $wtNm $c) | Out-Null; Set-Content -LiteralPath (Join-Path $wtNm "$c\x") -Value '1' }; Set-Worktree-Time $wtNm $now.AddDays(-2)
    $null = Run $true $running
    Check ((Test-Path (Join-Path $wtIgn 'secret.local'))) 'worktree holding an ignored file is kept'
    Check (-not (Test-Path $wtNm)) 'worktree holding only rebuildable folders is removed'

    # ---- a worktree that is some process's working directory cannot be renamed, so it stays
    $wtCwd = Join-Path $scratch 'wt-cwd'; G $repo worktree add -q -b b-cwd $wtCwd | Out-Null; Set-Worktree-Time $wtCwd $now.AddDays(-2)
    $holder = Start-Process -FilePath $pw0 -ArgumentList '-NoProfile', '-Command', 'Start-Sleep 120' -WorkingDirectory $wtCwd -PassThru -WindowStyle Hidden
    try {
        Start-Sleep -Milliseconds 1500
        $null = Run $true $running
        Check (Test-Path $wtCwd) 'worktree that is a process working directory is kept'
    } finally { try { $holder.Kill() } catch { }; $holder.WaitForExit(5000) | Out-Null }

    # ---- a worktree inside a live Claude session folder is kept
    $liveWt = Join-Path $claude 'hashD\jjjjjjjj-livewt\wt'; New-Item -ItemType Directory -Force -Path (Split-Path $liveWt) | Out-Null
    G $repo worktree add -q -b b-livewt $liveWt | Out-Null; Set-Worktree-Time $liveWt $now.AddDays(-2)
    $lf = Join-Path $projectDir 'jjjjjjjj-livewt.jsonl'; Set-Content -LiteralPath $lf -Value '{}'; (Get-Item -LiteralPath $lf).LastWriteTimeUtc = $clock.AddMinutes(-10)
    $null = Run $true $running
    Check (Test-Path $liveWt) 'worktree of a session with a recent transcript is kept'

    # ---- two sessions with one short name: either could be alive
    $twinDir = Join-Path $claude 's\000000000077'; $twinWt = Join-Path $twinDir 'wt'; New-Item -ItemType Directory -Force -Path $twinDir | Out-Null
    G $repo worktree add -q -b b-twinwt $twinWt | Out-Null; Set-Worktree-Time $twinWt $now.AddDays(-2)
    $why = { Get-WorktreeKeepReason -Path $twinWt -Running @() -Clock $clock -AgeHours 24 -Roots @($claude) -Protect @() -OwnerDirs @($projectDir) }
    Check ($null -eq (& $why)) 'worktree under an unknown short name: quiet, clean and merged is enough'
    $twins = foreach ($i in 1, 2) {
        $id = [guid]::NewGuid().ToString(); $script:ShortNames[$id] = '000000000077'
        $f = Join-Path $projectDir "$id.jsonl"; Set-Content -LiteralPath $f -Value '{}'; (Get-Item -LiteralPath $f).LastWriteTimeUtc = $clock.AddDays(-2); $f
    }
    Check ((& $why) -eq 'its Claude session may be alive') 'worktree under a short name two sessions share is kept'
    Remove-Item -LiteralPath $twins
    $idsFor = ${function:Get-SessionIdsFor}
    try {
        function Get-SessionIdsFor { throw 'access denied' }
        Check ((& $why) -eq 'its Claude session may be alive') 'worktree is kept while the project folders cannot be read'
    } finally { ${function:Get-SessionIdsFor} = $idsFor }

    # ---- the owner's keep list, in both directions; a list that cannot be read keeps everything
    $keepSaved = $script:KeepFile
    try {
        $script:KeepFile = Join-Path $base 'wt-keep.txt'
        foreach ($line in $twinWt, (Join-Path $twinWt 'inside'), (Split-Path $twinWt)) {
            Set-Content -LiteralPath $script:KeepFile -Value $line
            Check ((& $why) -eq 'storage-keep.txt protects it') "worktree kept by the keep list line $(Split-Path -Leaf $line)"
        }
        Set-Content -LiteralPath $script:KeepFile -Value ($twinWt + '-other')
        Check ($null -eq (& $why)) 'a keep line for a neighbour with a longer name does not keep it'
        Set-Content -LiteralPath $script:KeepFile -Value 'relative\path'
        Check ((& $why) -eq 'storage-keep.txt could not be read') 'an unreadable keep list keeps the worktree'
    } finally { $script:KeepFile = $keepSaved }

    # ---- prune only touches folders that are gone from our own roots
    $wtGone = Join-Path $base 'gone-wt'; G $repo worktree add -q -b b-gone $wtGone | Out-Null
    $wtGoneMoved = $wtGone + '-moved'; Move-Item -LiteralPath $wtGone -Destination $wtGoneMoved
    $wtPr = Join-Path $scratch 'wt-prune'; G $repo worktree add -q -b b-pr $wtPr | Out-Null; Set-Worktree-Time $wtPr $now.AddDays(-2)
    $null = Run $true $running
    Check (-not (Test-Path $wtPr)) 'a merged worktree is removed in the same run'
    Check (((G $repo worktree list --porcelain) -join ' ') -match 'gone-wt') 'a missing worktree outside the roots keeps its registration'
    Move-Item -LiteralPath $wtGoneMoved -Destination $wtGone

    # ---- agent worktrees under <repo>\.claude\worktrees follow the same safety rules (the script adds that root itself)
    $agentRoot = Join-Path $repo '.claude\worktrees'
    $agRoots = @($scratch, $agentRoot)
    function RunAg { param([string[]]$Protect = @()) Invoke-HousekeepingRun -Repo $repo -DoApply $true -Clock $clock -TempRoot $temp -ProjectsRoot $projects -ScratchRoots $agRoots -Running $running -Protect $Protect -GoCacheLimitGB 0 6>$null }
    function New-AgentWt { param([string]$Name) $w = Join-Path $agentRoot $Name; G $repo worktree add -q -b ("b-" + $Name) $w | Out-Null; Set-Worktree-Time $w $now.AddDays(-2); return $w }
    $agMerged = New-AgentWt 'agent-merged'
    $agDirty = New-AgentWt 'agent-dirty'; Set-Content -LiteralPath (Join-Path $agDirty 'n.txt') -Value 'x'
    $agUnmerged = New-AgentWt 'agent-unmerged'; Set-Content -LiteralPath (Join-Path $agUnmerged 'u.txt') -Value 'u'; G $agUnmerged add u.txt | Out-Null; G $agUnmerged commit -q -m work | Out-Null; Set-Worktree-Time $agUnmerged $now.AddDays(-2)
    $agNamed = New-AgentWt 'agent-named'
    $agSub = New-AgentWt 'agent-cwdsub'; New-Item -ItemType Directory -Force -Path (Join-Path $agSub 'sub') | Out-Null; Set-Worktree-Time $agSub $now.AddDays(-2)
    $agLive = New-AgentWt 'agent-live'
    $agLiveProj = Join-Path $projects (ConvertTo-ProjectName $agLive); New-Item -ItemType Directory -Force -Path $agLiveProj | Out-Null
    $lt = Join-Path $agLiveProj 'sess.jsonl'; Set-Content -LiteralPath $lt -Value '{}'; (Get-Item -LiteralPath $lt).LastWriteTimeUtc = $clock.AddMinutes(-10)
    $running = $running + @("C:\tool\x.exe --cwd $agNamed")
    $r = RunAg @((Join-Path $agSub 'sub'))
    Check (-not (Test-Path $agMerged)) 'agent worktree: merged, clean, idle worktree under .claude\worktrees is removed'
    Check ((G $repo branch --list b-agent-merged) -match 'b-agent-merged') 'agent worktree: its branch is never deleted'
    Check (Test-Path (Join-Path $agDirty 'n.txt')) 'agent worktree: an untracked file keeps it'
    Check (Test-Path $agUnmerged) 'agent worktree: unmerged commits keep it'
    Check (Test-Path $agNamed) 'agent worktree: a process naming it keeps it'
    Check (Test-Path $agSub) 'agent worktree: a protected checkout inside it (current directory in a subfolder) keeps it'
    Check (Test-Path $agLive) 'agent worktree: a recently changed transcript of its own Claude project keeps it'
    Check (Test-Path $repo) 'agent worktree: the main checkout is never removed'
    # The "session may be alive" window is the same 24 hours as the worktree's own quiet time, and subfolders (subagents) count.
    $agSubAgent = New-AgentWt 'agent-subagent'
    $agSubProj = Join-Path $projects (ConvertTo-ProjectName $agSubAgent); New-Item -ItemType Directory -Force -Path (Join-Path $agSubProj 'sess\subagents') | Out-Null
    $sf = Join-Path $agSubProj 'sess\subagents\agent-1.jsonl'; Set-Content -LiteralPath $sf -Value '{}'
    foreach ($x in @($sf, (Join-Path $agSubProj 'sess\subagents'), (Join-Path $agSubProj 'sess'), $agSubProj)) { (Get-Item -LiteralPath $x).LastWriteTimeUtc = $clock.AddHours(-5) }
    $agStale = New-AgentWt 'agent-stale'
    $agStaleProj = Join-Path $projects (ConvertTo-ProjectName $agStale); New-Item -ItemType Directory -Force -Path (Join-Path $agStaleProj 'sess') | Out-Null
    $stf = Join-Path $agStaleProj 'sess\old.jsonl'; Set-Content -LiteralPath $stf -Value '{}'
    foreach ($x in @($stf, (Join-Path $agStaleProj 'sess'), $agStaleProj)) { (Get-Item -LiteralPath $x).LastWriteTimeUtc = $clock.AddDays(-3) }
    $null = RunAg
    Check (Test-Path $agSubAgent) 'agent worktree: a subagent transcript changed 5 hours ago (inside the 24 hour window) keeps it'
    Check (-not (Test-Path $agStale)) 'agent worktree: its Claude project folder untouched for 3 days does not keep it'
    # A project folder that cannot be read is NOT treated as idle: the worktree stays. (The folder is old, so only the failed read can keep it.)
    $agDeny = New-AgentWt 'agent-denied'
    $agDenyProj = Join-Path $projects (ConvertTo-ProjectName $agDeny); New-Item -ItemType Directory -Force -Path (Join-Path $agDenyProj 'sess') | Out-Null
    foreach ($x in @((Join-Path $agDenyProj 'sess'), $agDenyProj)) { (Get-Item -LiteralPath $x).LastWriteTimeUtc = $clock.AddDays(-3) }
    $denied = $false
    try {
        & icacls $agDenyProj /deny "$($env:USERNAME):(RD)" 2>&1 | Out-Null
        if ($LASTEXITCODE -eq 0) { try { $null = Get-ChildItem -LiteralPath $agDenyProj -Force -ErrorAction Stop } catch { $denied = $true } }
        if ($denied) {
            $null = RunAg
            Check (Test-Path $agDeny) 'agent worktree: a Claude project folder that cannot be read keeps it (a failed read is not idle)'
        } else { Write-Host 'skip  unreadable project folder (could not deny read on this machine)' }
    } finally { & icacls $agDenyProj /remove:d "$($env:USERNAME)" 2>&1 | Out-Null }
    $null = Run $true $running
    Check (Test-Path $agUnmerged) 'agent worktree: not removed by a run whose roots do not include .claude\worktrees'

    # ---- the Go build cache: every location, per-location report, cap, fallback, never a real cache
    function New-FakeCache {
        param([string]$Dir, [int]$MB, [bool]$Readme = $true)
        New-Item -ItemType Directory -Force -Path (Join-Path $Dir '3f') | Out-Null
        if ($Readme) { Set-Content -LiteralPath (Join-Path $Dir 'README') -Value 'This directory holds cached build artifacts from the Go build system. Run "go clean -cache" if the directory is getting too large.' }
        [IO.File]::WriteAllBytes((Join-Path $Dir '3f\x-d'), (New-Object byte[] ($MB * 1MB)))
    }
    $gcRoot = Join-Path $base 'gocaches'
    $gcLocal = Join-Path $gcRoot 'Local'; $gcHome = Join-Path $gcRoot 'Home'
    $gcA = Join-Path $gcLocal 'go-build'
    $gcPkg1 = Join-Path $gcHome 'AppData\Local\Packages\Claude_abc123\LocalCache\Local\go-build'
    $gcPkg2 = Join-Path $gcHome 'AppData\Local\Packages\Claude_zzz999\LocalCache\Local\go-build'
    $gcOtherPkg = Join-Path $gcHome 'AppData\Local\Packages\Other_xyz\LocalCache\Local\go-build'
    $gcExtra = Join-Path $gcRoot 'GoCache\build'
    foreach ($c in $gcA, $gcPkg1, $gcPkg2, $gcOtherPkg, $gcExtra) { New-FakeCache $c 2 }
    $found = @(Get-GoCacheLocations -GoEnvDir $gcA -LocalAppData $gcLocal -UserProfile $gcHome -ExtraDirs @($gcExtra, (Join-Path $gcRoot 'missing\build')))
    Check ($found.Count -eq 4) 'go cache locations: go env + localappdata (same folder once), two Claude_* packages and the extra folder; a missing one is skipped'
    Check (($found.Path -contains $gcPkg1) -and ($found.Path -contains $gcPkg2) -and ($found.Path -contains $gcExtra) -and ($found.Path -contains $gcA)) 'go cache locations: the Packages\Claude_* folders are found by glob'
    Check (-not ($found.Path -contains $gcOtherPkg)) 'go cache locations: a package that is not Claude_* is never touched'

    $lim = 0.005   # GB, about 5 MB, so 8 MB is over and 2 MB is under
    $big = Join-Path $gcRoot 'big'; $small = Join-Path $gcRoot 'small'; $nonCache = Join-Path $gcRoot 'notgo'; $bigGo = Join-Path $gcRoot 'biggo'; $huge = Join-Path $gcRoot 'huge'
    New-FakeCache $big 8; New-FakeCache $small 2; New-FakeCache $nonCache 8 $false; New-FakeCache $bigGo 8; New-FakeCache $huge 20
    $locs = @([pscustomobject]@{ Label = 'pkg-big'; Path = $big }, [pscustomobject]@{ Label = 'small'; Path = $small }, [pscustomobject]@{ Label = 'notgo'; Path = $nonCache })
    $modDir = Join-Path $gcRoot 'modcache'; New-Item -ItemType Directory -Force -Path $modDir | Out-Null; [IO.File]::WriteAllBytes((Join-Path $modDir 'm.bin'), (New-Object byte[] (3MB)))

    $g = Invoke-GoCacheClean -DoApply $false -LimitGB $lim -Running @() -Locations $locs -UseGo $false -ModCacheDir $modDir 6>$null
    Check ((Test-Path (Join-Path $big '3f\x-d')) -and $g.WouldFreeBytes -ge 8MB -and $g.FreedBytes -eq 0) 'go cache dry run: reports what it would free and deletes nothing'
    Check (($g.Locations | Where-Object Label -eq 'pkg-big').Status -eq 'would clean') 'go cache dry run: the over-limit location is marked'
    $g = Invoke-GoCacheClean -DoApply $true -LimitGB $lim -Running @() -Locations $locs -UseGo $false -ModCacheDir $modDir 6>$null
    Check ((-not (Test-Path (Join-Path $big '3f\x-d'))) -and (Test-Path (Join-Path $big 'README'))) 'go cache cap: a location over the limit is emptied (rename and delete), README kept'
    Check ((Test-Path (Join-Path $small '3f\x-d'))) 'go cache cap: a location under the limit is left alone'
    Check ((Test-Path (Join-Path $nonCache '3f\x-d'))) 'go cache: a folder without the Go README is never touched'
    Check ((($g.Locations | Where-Object Label -eq 'pkg-big').FreedBytes -ge 8MB) -and (($g.Locations | Where-Object Label -eq 'small').FreedBytes -eq 0)) 'go cache: GB freed is reported per location'
    Check ((Test-Path (Join-Path $modDir 'm.bin')) -and $g.ModCacheBytes -ge 3MB) 'go module cache: measured and reported, never deleted'

    # the fallback deletes only what Go itself writes: a sibling folder or a user's file in the same directory must survive
    $sib = Join-Path $gcRoot 'sibling'; New-FakeCache $sib 8
    New-Item -ItemType Directory -Force -Path (Join-Path $sib 'mod\cache') | Out-Null; Set-Content -LiteralPath (Join-Path $sib 'mod\cache\keep.txt') -Value 'module cache'
    Set-Content -LiteralPath (Join-Path $sib 'notes.txt') -Value 'mine'; New-Item -ItemType Directory -Force -Path (Join-Path $sib 'abc') | Out-Null
    Set-Content -LiteralPath (Join-Path $sib 'abc\keep.txt') -Value 'three hex digits is not a Go folder'
    foreach ($f in 'log.txt', 'trim.txt', 'testexpire.txt') { Set-Content -LiteralPath (Join-Path $sib $f) -Value '1' }
    New-Item -ItemType Directory -Force -Path (Join-Path $sib 'a1') | Out-Null; Set-Content -LiteralPath (Join-Path $sib 'a1\x') -Value '1'
    New-Item -ItemType Directory -Force -Path (Join-Path $sib 'b2.deleting-0123abcd') | Out-Null; Set-Content -LiteralPath (Join-Path $sib 'b2.deleting-0123abcd\x') -Value '1'
    $g = Invoke-GoCacheClean -DoApply $true -LimitGB $lim -Running @() -Locations @([pscustomobject]@{ Label = 'sib'; Path = $sib }) -UseGo $false 6>$null
    Check ((-not (Test-Path (Join-Path $sib '3f'))) -and (-not (Test-Path (Join-Path $sib 'a1'))) -and (-not (Test-Path (Join-Path $sib 'log.txt'))) -and (-not (Test-Path (Join-Path $sib 'trim.txt'))) -and (-not (Test-Path (Join-Path $sib 'testexpire.txt')))) 'go cache fallback: the two-hex-digit folders and log.txt, trim.txt, testexpire.txt are deleted'
    Check ((Test-Path (Join-Path $sib 'mod\cache\keep.txt')) -and (Test-Path (Join-Path $sib 'notes.txt')) -and (Test-Path (Join-Path $sib 'abc\keep.txt')) -and (Test-Path (Join-Path $sib 'README'))) 'go cache fallback: a sibling mod\ folder, a user file, a three-letter folder and README all survive'
    Check (-not (Test-Path (Join-Path $sib 'b2.deleting-0123abcd'))) 'go cache fallback: a leftover of an earlier killed run is deleted too'

    # leftovers of a killed fallback are swept (also after a successful go clean), and only leftovers
    $lo = Join-Path $gcRoot 'leftovers'; New-FakeCache $lo 1
    New-Item -ItemType Directory -Force -Path (Join-Path $lo 'c3.deleting-deadbeef') | Out-Null; Set-Content -LiteralPath (Join-Path $lo 'c3.deleting-deadbeef\x') -Value '1'
    Set-Content -LiteralPath (Join-Path $lo 'log.txt.deleting-deadbeef') -Value '1'
    New-Item -ItemType Directory -Force -Path (Join-Path $lo 'zz.deleting-deadbeef') | Out-Null
    New-Item -ItemType Directory -Force -Path (Join-Path $lo 'mod.deleting-deadbeef') | Out-Null
    Remove-GoCacheEntries -Dir $lo -LeftoversOnly $true 6>$null
    Check ((-not (Test-Path (Join-Path $lo 'c3.deleting-deadbeef'))) -and (-not (Test-Path (Join-Path $lo 'log.txt.deleting-deadbeef')))) 'go cache sweep: leftover <hex>.deleting-<8 hex> folders and files are removed'
    Check ((Test-Path (Join-Path $lo '3f\x-d')) -and (Test-Path (Join-Path $lo 'zz.deleting-deadbeef')) -and (Test-Path (Join-Path $lo 'mod.deleting-deadbeef'))) 'go cache sweep: live cache folders and names that are not Go leftovers are left alone'

    # a cache UNDER the limit still gets its leftovers swept (only when applying), and its live folders stay
    $under = Join-Path $gcRoot 'under-leftover'; New-FakeCache $under 2
    New-Item -ItemType Directory -Force -Path (Join-Path $under 'e5.deleting-0badf00d') | Out-Null; [IO.File]::WriteAllBytes((Join-Path $under 'e5.deleting-0badf00d\x'), (New-Object byte[] (1MB)))
    New-Item -ItemType Directory -Force -Path (Join-Path $under 'zz.deleting-0badf00d') | Out-Null
    $underLoc = @([pscustomobject]@{ Label = 'under'; Path = $under })
    $null = Invoke-GoCacheClean -DoApply $false -LimitGB $lim -Running @() -Locations $underLoc -UseGo $false 6>$null
    Check (Test-Path (Join-Path $under 'e5.deleting-0badf00d\x')) 'go cache under the limit: a dry run deletes no leftover'
    $g = Invoke-GoCacheClean -DoApply $true -LimitGB $lim -Running @() -Locations $underLoc -UseGo $false 6>$null
    Check ((-not (Test-Path (Join-Path $under 'e5.deleting-0badf00d'))) -and ($g.Locations[0].Status -eq 'under limit') -and ($g.Locations[0].FreedBytes -ge 1MB)) 'go cache under the limit: an old .deleting-* leftover is swept and counted as freed'
    Check ((Test-Path (Join-Path $under '3f\x-d')) -and (Test-Path (Join-Path $under 'zz.deleting-0badf00d')) -and (Test-Path (Join-Path $under 'README'))) 'go cache under the limit: live folders, README and non-Go names are left alone'

    if (Get-Command go -ErrorAction SilentlyContinue) {
        $loGo = Join-Path $gcRoot 'leftovers-go'; New-FakeCache $loGo 8
        New-Item -ItemType Directory -Force -Path (Join-Path $loGo 'd4.deleting-cafe0123') | Out-Null; Set-Content -LiteralPath (Join-Path $loGo 'd4.deleting-cafe0123\x') -Value '1'
        $null = Invoke-GoCacheClean -DoApply $true -LimitGB $lim -Running @() -Locations @([pscustomobject]@{ Label = 'logo'; Path = $loGo }) 6>$null
        Check ((-not (Test-Path (Join-Path $loGo '3f\x-d'))) -and (-not (Test-Path (Join-Path $loGo 'd4.deleting-cafe0123')))) 'go cache: after a successful go clean the leftovers of a killed fallback are swept'
    }

    if (Get-Command go -ErrorAction SilentlyContinue) {
        $envBefore = $env:GOCACHE
        $g = Invoke-GoCacheClean -DoApply $true -LimitGB $lim -Running @() -Locations @([pscustomobject]@{ Label = 'viago'; Path = $bigGo }) -ModCacheDir $modDir 6>$null
        Check (-not (Test-Path (Join-Path $bigGo '3f\x-d'))) 'go cache: go clean -cache with GOCACHE set to the location empties it'
        Check ($env:GOCACHE -eq $envBefore) 'go cache: GOCACHE is restored after the call'
    } else { Write-Host 'skip  go clean path (go is not installed)' }

    # a release between two builds has no go process: its lock alone stops the clean
    $relDir = Join-Path $base 'release-data'
    New-Item -ItemType Directory -Force -Path $relDir | Out-Null
    $savedRel = $env:UNRAVIS_RELEASE_DATA
    $env:UNRAVIS_RELEASE_DATA = $relDir
    try {
        foreach ($n in 'release.lock', 'run.lock') {
            New-FakeCache $big 8
            $held = [IO.File]::Open((Join-Path $relDir $n), 'OpenOrCreate', 'ReadWrite', 'None')
            try { $g = Invoke-GoCacheClean -DoApply $true -LimitGB $lim -Running @() -Locations @([pscustomobject]@{ Label = 'pkg-big'; Path = $big }) -UseGo $false 6>$null }
            finally { $held.Dispose() }
            Check ((Test-Path (Join-Path $big '3f\x-d')) -and (($g.Locations | Where-Object Label -eq 'pkg-big').Status -eq 'busy') -and $g.FreedBytes -eq 0) "go cache: nothing is cleaned while a release holds $n"
        }
        $g = Invoke-GoCacheClean -DoApply $true -LimitGB $lim -Running @() -Locations @([pscustomobject]@{ Label = 'pkg-big'; Path = $big }) -UseGo $false 6>$null
        Check (-not (Test-Path (Join-Path $big '3f\x-d'))) 'go cache: lock files nobody holds do not stop the clean'
    } finally { $env:UNRAVIS_RELEASE_DATA = $savedRel }

    New-FakeCache $big 8
    $goBusy = @('C:\Program Files\Go\bin\go.exe test ./...')
    $g = Invoke-GoCacheClean -DoApply $true -LimitGB $lim -Running $goBusy -Locations @([pscustomobject]@{ Label = 'pkg-big'; Path = $big }, [pscustomobject]@{ Label = 'pkg-huge'; Path = $huge }) -UseGo $false 6>$null
    Check ((Test-Path (Join-Path $big '3f\x-d')) -and (Test-Path (Join-Path $huge '3f\x-d'))) 'go cache: nothing is cleaned while a Go build runs'
    Check (@($g.Notes).Count -eq 1 -and ($g.Notes[0] -match 'go cache over limit but a build is running') -and ($g.Notes[0] -match 'pkg-huge')) 'go cache: a cache over 3x the limit with a build running is called out (one over 1x is not)'
    # the process list is taken again right before each delete: a build that started after the caller's list stops the clean
    New-FakeCache $big 8
    $savedOverride = $script:ProcessLinesOverride
    $script:ProcessLinesOverride = $goBusy
    $g = Invoke-GoCacheClean -DoApply $true -LimitGB $lim -Running @() -Locations @([pscustomobject]@{ Label = 'pkg-big'; Path = $big }) -UseGo $false 6>$null
    $script:ProcessLinesOverride = $savedOverride
    Check ((Test-Path (Join-Path $big '3f\x-d')) -and (($g.Locations | Where-Object Label -eq 'pkg-big').Status -eq 'busy') -and $g.FreedBytes -eq 0) 'go cache: a Go build that started after the caller took its process list stops the clean'
    $g = Invoke-GoCacheClean -DoApply $true -LimitGB 0 -Running @() -Locations @([pscustomobject]@{ Label = 'huge'; Path = $huge }) -UseGo $false 6>$null
    Check ((Test-Path (Join-Path $huge '3f\x-d')) -and $g.Locations.Count -eq 0) 'go cache: limit 0 turns the step off'

    $rg = Invoke-HousekeepingRun -Repo $repo -DoApply $true -Clock $clock -TempRoot $temp -ProjectsRoot $projects -ScratchRoots @($scratch) -Running $goBusy -GoCacheLimitGB $lim -GoLocations @([pscustomobject]@{ Label = 'pkg-huge'; Path = $huge }) -UseGo $false -ModCacheDir $modDir 6>$null
    $line = Format-RunLine -Ev 'periodic' -DoApply $true -R $rg
    Check ($line -match 'go cache over limit but a build is running' -and $line -match 'go \[pkg-huge 0\.02 GB over limit, build running\]' -and $line -match 'modcache 0\.0[0-9] GB') 'run line: names the blocked cache and its size (not a 0.00 GB freed), and the module cache size'
    $rg = Invoke-HousekeepingRun -Repo $repo -DoApply $true -Clock $clock -TempRoot $temp -ProjectsRoot $projects -ScratchRoots @($scratch) -Running @() -GoCacheLimitGB $lim -GoLocations @([pscustomobject]@{ Label = 'pkg-huge'; Path = $huge }) -UseGo $false 6>$null
    $line = Format-RunLine -Ev 'periodic' -DoApply $true -R $rg
    Check ((-not (Test-Path (Join-Path $huge '3f\x-d'))) -and $line -match 'go \[pkg-huge freed 0\.0[1-9] GB of 0\.02 GB\]') 'run line: a cleaned location shows its freed GB'
    $rg = Invoke-HousekeepingRun -Repo $repo -DoApply $true -Clock $clock -TempRoot $temp -ProjectsRoot $projects -ScratchRoots @($scratch) -Running @() -GoCacheLimitGB $lim -GoLocations @([pscustomobject]@{ Label = 'pkg-x'; Path = $nonCache }, [pscustomobject]@{ Label = 'go-env'; Path = $small }) -UseGo $false 6>$null
    $line = Format-RunLine -Ev 'periodic' -DoApply $true -R $rg
    Check ($line -match 'pkg-x skipped \(no Go README\)' -and $line -match 'go-env 0\.00 GB under limit') 'run line: a skipped or under-limit cache is named as such, never shown as a bare 0.00 GB'

    # ---- -Install refuses inside the Claude app sandbox (LocalAppData redirected to Packages); nothing is installed or registered
    $normalLocal = 'C:\Users\Someone\AppData\Local'
    $sandboxLocal = 'C:\Users\Someone\AppData\Local\Packages\Claude_pzs8sxrjxfjjc\LocalCache\Local'
    $selfOk = 'D:\Projects\unravis\tools\maint\Housekeeping.ps1'
    # the decision uses a direct redirection probe, not the package identity (the Store build of pwsh has one and is NOT redirected)
    $direct = { 'direct' }; $redirected = { 'redirected' }; $failed = { 'failed' }
    $storePwsh = 'Microsoft.PowerShell_7.7.0.0_x64__8wekyb3d8bbwe'
    Check ($null -eq (Get-InstallRefusal -Self $selfOk -LocalAppData $normalLocal -PackageName '' -Probe $direct)) 'install: a plain process whose probe sees no redirect is allowed'
    Check ($null -eq (Get-InstallRefusal -Self $selfOk -LocalAppData $normalLocal -PackageName $storePwsh -Probe $direct)) 'install: the Microsoft Store pwsh (a package identity, no redirect) is allowed'
    $why = Get-InstallRefusal -Self $selfOk -LocalAppData $normalLocal -PackageName 'Claude_1.2.3.0_x64__pzs8sxrjxfjjc' -Probe $direct
    Check ($why -and $why -match 'normal terminal' -and $why -match 'Claude desktop app') 'install: a Claude_* package identity is refused even when the probe sees nothing'
    $why = Get-InstallRefusal -Self $selfOk -LocalAppData $normalLocal -PackageName $storePwsh -Probe $redirected
    Check ($why -and $why -match 'normal terminal' -and $why -match 'redirected') 'install: a redirected marker is refused, whatever the package identity'
    $why = Get-InstallRefusal -Self $selfOk -LocalAppData $normalLocal -PackageName '' -Probe $failed
    Check ($why -and $why -match 'normal terminal' -and $why -match 'could not check') 'install: a probe that cannot complete is refused'
    Check ([bool](Get-InstallRefusal -Self $selfOk -LocalAppData $normalLocal -PackageName '' -Probe { 'something odd' })) 'install: an unexpected probe answer is refused'
    $why = Get-InstallRefusal -Self $selfOk -LocalAppData $sandboxLocal -PackageName '' -Probe $direct
    Check ($why -and $why -match 'normal terminal' -and $why -match 'redirected') 'install: LocalAppData inside a Packages\<name>\LocalCache redirect root is refused with a clear message'
    Check ([bool](Get-InstallRefusal -Self ($sandboxLocal + '\x\Housekeeping.ps1') -LocalAppData $normalLocal -PackageName '' -Probe $direct)) 'install: a script running from under the redirect root is refused'
    Check ($null -eq (Get-InstallRefusal -Self 'D:\src\Packages\repo\tools\maint\Housekeeping.ps1' -LocalAppData $normalLocal -PackageName '' -Probe $direct)) 'install: a repository in a folder that is merely named Packages is not refused'

    # the real probe, on fake folders: a marker that stays at the real path is 'direct'; one that also shows up in a Packages mirror is 'redirected'
    $pbLocal = Join-Path $base 'probe\Local'; $pbPkgs = Join-Path $base 'probe\Packages'
    New-Item -ItemType Directory -Force -Path $pbLocal, (Join-Path $pbPkgs 'Claude_x\LocalCache\Local'), (Join-Path $pbPkgs 'Microsoft.PowerShell_8wekyb3d8bbwe\LocalCache\Local') | Out-Null
    Check ((Test-LocalAppDataRedirect -LocalAppData $pbLocal -PackagesRoot $pbPkgs) -eq 'direct') 'redirect probe: a write that stays at the real path is direct'
    Check (@(Get-ChildItem -LiteralPath (Join-Path $pbLocal 'Unravis') -Force -ErrorAction SilentlyContinue).Count -eq 0) 'redirect probe: the marker folder is removed again'
    $mirrorHook = { param($rel) $d = Join-Path $pbPkgs ('Claude_x\LocalCache\Local\' + $rel); New-Item -ItemType Directory -Force -Path $d | Out-Null; Set-Content -LiteralPath (Join-Path $d 'marker.txt') -Value 'm' }
    Check ((Test-LocalAppDataRedirect -LocalAppData $pbLocal -PackagesRoot $pbPkgs -AfterWrite $mirrorHook) -eq 'redirected') 'redirect probe: a marker that shows up under Packages\*\LocalCache\Local is redirected'
    Check (@(Get-ChildItem -LiteralPath (Join-Path $pbPkgs 'Claude_x\LocalCache\Local\Unravis') -Force -ErrorAction SilentlyContinue).Count -eq 0) 'redirect probe: the mirror marker is removed again'
    $pbFile = Join-Path $base 'probe\afile'; Set-Content -LiteralPath $pbFile -Value 'x'
    Check ((Test-LocalAppDataRedirect -LocalAppData $pbFile -PackagesRoot $pbPkgs) -eq 'failed') 'redirect probe: a LocalAppData that cannot be written is failed, never direct'
    $dropHook = { param($rel) Remove-Item -LiteralPath (Join-Path $pbLocal $rel) -Recurse -Force }
    Check ((Test-LocalAppDataRedirect -LocalAppData $pbLocal -PackagesRoot $pbPkgs -AfterWrite $dropHook) -eq 'failed') 'redirect probe: a marker that cannot be read back at the real path is failed'
    Check ((Test-LocalAppDataRedirect -LocalAppData 'NoSuchDrive-bl744:\x' -PackagesRoot $pbPkgs) -eq 'failed') 'BL-744 redirect probe: a path Join-Path cannot use answers failed, it does not throw'
    # the question to Windows about the package identity can be asked (P/Invoke works); '' or a name, never $null
    Check ($null -ne (Get-PackageFullName)) 'install: the package identity can be asked of Windows (P/Invoke works)'

    # Register-HousekeepingTask must throw before it copies or registers anything; the task cmdlets are stubbed so a regression could never register a real task
    function Register-ScheduledTask { $script:registerCalled = $true }
    function Unregister-ScheduledTask { $script:registerCalled = $true }
    $script:registerCalled = $false
    $savedLocal = $env:LOCALAPPDATA; $thrown = $null
    try { $env:LOCALAPPDATA = $sandboxLocal; try { Register-HousekeepingTask -RepoFolder $repo } catch { $thrown = $_.Exception.Message } } finally { $env:LOCALAPPDATA = $savedLocal }
    Check ($thrown -and $thrown -match 'normal terminal' -and -not $script:registerCalled) 'install: Register-HousekeepingTask throws before registering a task (task cmdlets stubbed)'
    Remove-Item Function:\Register-ScheduledTask, Function:\Unregister-ScheduledTask -ErrorAction SilentlyContinue

    # ---- the installed files are replaced together or not at all
    $inst = Join-Path $base 'inst'; $src = Join-Path $base 'instsrc'
    New-Item -ItemType Directory -Force -Path $inst, $src | Out-Null
    foreach ($n in 'a.ps1', 'b.ps1', 'c.mjs') { Set-Content -LiteralPath (Join-Path $src $n) -Value "'new'"; Set-Content -LiteralPath (Join-Path $inst $n) -Value "'old'" }
    $files = [ordered]@{ 'a.ps1' = "$src\a.ps1"; 'b.ps1' = "$src\b.ps1"; 'c.mjs' = "$src\c.mjs"; 'sub\d.mjs' = "$src\c.mjs" }
    function Test-Old { -not (Test-Path "$inst\sub") -and -not (Get-ChildItem $inst -Filter '.install-*' -Force) -and -not (Get-Content "$inst\a.ps1", "$inst\b.ps1", "$inst\c.mjs" | Where-Object { $_ -ne "'old'" }) }
    function Try-Install { param([Collections.IDictionary]$F) try { Install-CleanupFiles -Dir $inst -Files $F -WaitSeconds 1; $null } catch { $_.Exception.Message } }
    $gone = [ordered]@{ 'a.ps1' = "$src\a.ps1"; 'b.ps1' = "$src\none.ps1" }
    Check ((Try-Install $gone) -and (Test-Old)) 'install: a missing source changes no installed file'
    Set-Content -LiteralPath "$src\b.ps1" -Value 'function {'
    Check ((Try-Install $files) -match 'b.ps1 is not a valid script' -and (Test-Old)) 'install: a broken script changes no installed file'
    Set-Content -LiteralPath "$src\b.ps1" -Value "'new'"
    $lk = [IO.File]::Open("$inst\housekeeping.lock", 'OpenOrCreate', 'ReadWrite', 'None')
    try { Check ((Try-Install $files) -match 'still running' -and (Test-Old)) 'install: waits for a running cleanup, then gives up unchanged' } finally { $lk.Dispose() }
    Check ($null -eq (Try-Install $files) -and @(Get-Content "$inst\a.ps1", "$inst\b.ps1", "$inst\c.mjs", "$inst\sub\d.mjs" | Where-Object { $_ -eq "'new'" }).Count -eq 4) 'install: all files are replaced'
    Set-Content -LiteralPath "$inst\housekeeping.json" -Value (@{ repo = "$base\away" } | ConvertTo-Json)
    Check ($null -eq (Get-RepoFolder -Dir $inst)) 'install: a saved repository that is away is not replaced by this checkout'
    Check ((Get-RepoFolder -Explicit $repo -Dir $inst) -eq $repo) 'install: an explicit repository wins'

    # ---- owner filter edge cases
    $script:ProcessLinesOverride = $null
    Check ([bool](Get-OwnerVerdict -Id 'x' -OwnerDirs @() -IdleMinutes 5 -Clock $clock)) 'an empty owner list keeps every session'
    Check ($null -eq (Get-OwnerVerdict -Id 'x' -OwnerDirs $null -IdleMinutes 5 -Clock $clock)) 'no owner list means no owner filter (Clean-Scratch alone)'

    # ---- the script itself: silence, exit 0, throttle, lock, real end-to-end run on the throwaway tree
    $pw = (Get-Command pwsh).Source
    $saveL = $env:LOCALAPPDATA; $saveU = $env:USERPROFILE
    $saveG = $env:GOCACHE; $env:GOCACHE = Join-Path $base 'no-go-cache'
    $env:LOCALAPPDATA = $local; $env:USERPROFILE = $home2
    try {
        $state = Join-Path $local 'Unravis\maint'
        New-Item -ItemType Directory -Force -Path $state | Out-Null
        Set-Content -LiteralPath (Join-Path $state 'housekeeping.state') -Value 'x'
        $before = (Get-Item (Join-Path $state 'housekeeping.state')).LastWriteTimeUtc
        $o = & $pw -NoProfile -NonInteractive -File $hk -GoCacheLimitGB 0 -Event stop 2>&1
        Check ($LASTEXITCODE -eq 0 -and -not $o) 'stop hook inside the throttle window: exit 0, prints nothing'
        Check ((Get-Item (Join-Path $state 'housekeeping.state')).LastWriteTimeUtc -eq $before) 'throttled hook does no work (state untouched)'
        Remove-Item (Join-Path $state 'housekeeping.state')

        # lock: a second run exits at once while the first holds the lock
        $lk = [IO.File]::Open((Join-Path $state 'housekeeping.lock'), 'OpenOrCreate', 'ReadWrite', 'None')
        try {
            $o = & $pw -NoProfile -NonInteractive -File $hk -GoCacheLimitGB 0 -Event periodic -Repo $repo 2>&1
            Check ($LASTEXITCODE -eq 0 -and -not $o) 'a second run while the lock is held exits 0 silently'
            Check (-not (Test-Path (Join-Path $state 'housekeeping.log'))) 'and does no work (no log line)'
            $o = & $pw -NoProfile -NonInteractive -File $hk -GoCacheLimitGB 0 -Event manual -Repo $repo 2>&1
            Check (($o -join ' ') -match 'in progress') 'manual run says another run is in progress'
        } finally { $lk.Dispose() }

        # end to end, real apply, on the throwaway tree: an old session of this repo and a merged worktree under Temp\claude
        $e2eSess = New-Session 'hashC' 'gggggggg-e2e' $true $now.AddDays(-3) $now.AddDays(-3)
        $e2eWt = Join-Path $claude 'wtroot\wt-e2e'; New-Item -ItemType Directory -Force -Path (Split-Path $e2eWt) | Out-Null
        G $repo worktree add -q -b b-e2e $e2eWt | Out-Null; Set-Worktree-Time $e2eWt $now.AddDays(-3)
        $e2eAg = Join-Path $repo '.claude\worktrees\agent-e2e'; New-Item -ItemType Directory -Force -Path (Split-Path $e2eAg) | Out-Null
        G $repo worktree add -q -b b-agent-e2e $e2eAg | Out-Null; Set-Worktree-Time $e2eAg $now.AddDays(-3)
        $o = & $pw -NoProfile -NonInteractive -File $hk -GoCacheLimitGB 0 -Event manual -Repo $repo 2>&1
        Check ($LASTEXITCODE -eq 0) 'manual apply run exits 0'
        Check (-not (Test-Path $e2eSess)) 'end to end: the old session of this repo is deleted'
        Check (-not (Test-Path $e2eWt)) 'end to end: the merged worktree is removed'
        Check (-not (Test-Path $e2eAg)) 'end to end: the merged agent worktree under <repo>\.claude\worktrees is removed (root added by the script)'
        Check (Test-Path $sLive) 'end to end: the live session is still there'
        $log = Get-Content -LiteralPath (Join-Path $state 'housekeeping.log') -Raw
        Check ($log -match 'manual apply: scratch') 'one summary line is logged'

        # dry run through the script
        $e2eSess2 = New-Session 'hashC' 'hhhhhhhh-e2e2' $true $now.AddDays(-3) $now.AddDays(-3)
        $o = & $pw -NoProfile -NonInteractive -File $hk -GoCacheLimitGB 0 -Event manual -DryRun -Repo $repo 2>&1
        Check ((Test-Path $e2eSess2) -and (($o -join ' ') -match 'dry run')) 'script -DryRun deletes nothing and says so'
        Remove-Item -LiteralPath (Join-Path $state 'housekeeping.state') -ErrorAction SilentlyContinue
        $null = & $pw -NoProfile -NonInteractive -File $hk -GoCacheLimitGB 0 -Event periodic -DryRun -Repo $repo 2>&1
        Check ((Test-Path $e2eSess2) -and ((Get-Content -LiteralPath (Join-Path $state 'housekeeping.log') -Raw) -match 'periodic dry run')) '-DryRun is honoured for a periodic run too'

        # log cap
        1..800 | ForEach-Object { Add-LogLine -Dir $state -Line ('line ' + $_ + ' ' + ('x' * 60)) }
        Check ((Get-Item (Join-Path $state 'housekeeping.log')).Length -lt 40KB) 'the log stays under its cap'

        # a hook outside the throttle window returns at once, silently, and the detached worker does the run
        Remove-Item -LiteralPath (Join-Path $state 'housekeeping.state') -ErrorAction SilentlyContinue
        $hookSess = New-Session 'hashC' 'iiiiiiii-hook' $true $now.AddDays(-3) $now.AddDays(-3)
        $sw = [Diagnostics.Stopwatch]::StartNew()
        $o = & $pw -NoProfile -NonInteractive -File $hk -GoCacheLimitGB 0 -Event stop -Repo $repo 2>&1
        $took = $sw.Elapsed.TotalSeconds
        Check ($LASTEXITCODE -eq 0 -and -not $o) 'stop hook: exit 0, prints nothing'
        Write-Host ("      (hook returned in {0:N1}s)" -f $took)
        $deadline = [datetime]::UtcNow.AddSeconds(90)
        while ((Test-Path -LiteralPath $hookSess) -and [datetime]::UtcNow -lt $deadline) { Start-Sleep -Milliseconds 500 }
        Check (-not (Test-Path -LiteralPath $hookSess)) 'stop hook: the background worker ran and deleted the old session'
        # The worker logs after the session step, the worktree step (a fetch) and the go step: wait for the line, do not guess a delay.
        $deadline = [datetime]::UtcNow.AddSeconds(60)
        while (-not ((Get-Content -LiteralPath (Join-Path $state 'housekeeping.log') -Raw) -match ' stop apply:') -and [datetime]::UtcNow -lt $deadline) { Start-Sleep -Milliseconds 500 }
        Check ((Get-Content -LiteralPath (Join-Path $state 'housekeeping.log') -Raw) -match ' stop apply:') 'stop hook: the worker logged its run'

        # a broken repo argument never makes a hook fail
        $o = & $pw -NoProfile -NonInteractive -File $hk -GoCacheLimitGB 0 -Event periodic -Repo (Join-Path $base 'no-such-repo') 2>&1
        Check ($LASTEXITCODE -eq 0 -and -not $o) 'periodic run with a bad repository: exit 0, silent'
    } finally { $env:LOCALAPPDATA = $saveL; $env:USERPROFILE = $saveU; $env:GOCACHE = $saveG }
} catch {
    Write-Host "FAIL  test crashed: $($_.Exception.Message)"; Write-Host $_.ScriptStackTrace; $fail++
} finally {
    # Windows keeps git's read-only object files: clear the attribute, then delete the throwaway tree (it is under %TEMP%, named hk-test-*).
    if ($base -and (Split-Path -Leaf $base) -like 'hk-test-*' -and (Test-Path -LiteralPath $base)) {
        Get-ChildItem -LiteralPath $base -Recurse -Force -ErrorAction SilentlyContinue | ForEach-Object { try { $_.Attributes = 'Normal' } catch { } }
        Remove-Item -LiteralPath $base -Recurse -Force -ErrorAction SilentlyContinue
    }
}
if ($fail -gt 0) { Write-Host "$fail check(s) failed"; exit 1 }
Write-Host 'all checks passed'
