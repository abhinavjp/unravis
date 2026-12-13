#Requires -Version 7.2
<#
.SYNOPSIS
  The "rc slot" of docs/ci/RC-CADENCE.md as a plain script: no model, nothing to type. A Windows scheduled task runs it every 4 hours (-Install; the interval is $script:SlotHours below).

.DESCRIPTION
  One run is one slot. The first "no" below ends it: one line in rc-slot.log, a fresh status.json, exit 0 and no console output (-DryRun prints
  the decision instead and changes nothing). Missing tools and failed promotions or releases exit 1.
    1 Single instance (lock file in the state folder; a second run says "busy").
    2 Tools: git, gh (signed in), pwsh, and Node exactly 22.23.5 in -NodeDir (put first on PATH for the child scripts).
    3 git fetch --tags --force origin; the last release tag is the newest v<x.y.z> or v<x.y.z>-rc.<n> in SemVer order (version first; a stable tag
      is above any rc of its version; rcs by number).
    4 Newest green develop: the newest completed ci.yml push run on develop that succeeded; its commit G must be on origin/develop.
    5 Product change between the tag and G (git diff <tag>...<G>): internal/, cmd/, web/src/, tools/release/, go.mod, go.sum, root *.go;
      tests, test data and *.md do not count.
    6 No release in flight: no open promote/* pull request into master, release lock not held (the lock branch is only read, never written).
    7 Something left to release: master does not contain G (full path), or it does but the newest release tag does not (a release failed
      after its promotion: "release-only", Promote-Develop.ps1 is skipped). Both contain G: nothing to do.
  All seven passed: Promote-Develop.ps1 -UpTo G from a detached work tree (-WorkTree) (not in release-only mode), then Release.ps1 -Channel rc -Yes from a work tree at
  origin/master, then the new rc tag and the "carries" list are read back and written to status.json. After a release (only then) the
  housekeeping script runs if it is installed. Nothing is ever installed on this PC. A signing passphrase, Proton Pass or UAC stop shows up as
  a "failed" run with that text as the reason.

  A held release lock or an open promote/* pull request older than 3 hours is a failed run (stuck?), not a skip. The new rc tag must contain G.

  Waiting What's new notes: when the commit being promoted has .json note files in docs/whatsnew/fragments (Promote-Develop.ps1 would refuse), the
  slot first runs Prepare-WhatsNew.ps1 from its work tree (one pull request into develop, branch whatsnew/<version>), waits up to 30 minutes for
  that pull request's required check 'fast-build' to be green, squash-merges exactly that pull request (never --admin, never auto-merge), re-reads
  origin/develop and promotes up to the new tip. Prepare failing, a red or late check or a refused merge is "failed", no release.

  Nothing a person can see changed: when Promote-Develop.ps1 refuses ONLY because there are no What's new notes for the next release (its exit
  code 6; waiting note files and every other refusal stay exit 1 = failed), the slot is "skipped" ("Nothing a person can see has changed since
  <last release>; no release cut."), exit 0, silent, no Release.ps1. This script never passes -NoUserVisibleChange: that declaration is a person's.

  status.json: { at (UTC), outcome running|released|skipped|failed|busy, reason, rc, previous, gSha, carries[] }. It is written for EVERY run; 'running' is written before the promote/release and overwritten at the end (a killed run leaves it).

.PARAMETER Repo        GitHub repository (default abhinavjp/unravis).
.PARAMETER RepoFolder  The checkout used to read git. Default: "repo" in <StateDir>\rcslot.json, else the checkout this script is in.
.PARAMETER WorkTree    Detached work tree the scripts run from (default D:\Scratch\relwt). Created and refreshed here, cleaned after every run.
.PARAMETER NodeDir     Folder of node.exe 22.23.5.
.PARAMETER StateDir    Log, status.json and lock (default %LOCALAPPDATA%\Unravis\rcslot).
.PARAMETER DryRun      Decide and print; no promotion, no release, no log, no status.json (git fetch and read-only gh calls still run).
.PARAMETER Install     Copy this script to <StateDir>, save the repository folder and register the user-level task 'Unravis rc slot' (every 4 hours,
                       only while the user is logged on, so the user's gh and Proton Pass sessions work; no admin). Same refusals as
                       tools/maint/Housekeeping.ps1 -Install (Claude desktop app sandbox, redirected %LOCALAPPDATA%).
.PARAMETER Uninstall   Remove that task. Nothing else.
.PARAMETER Requester   Name shown to others in "busy" messages of the release lock (default rc-slot).
#>
[CmdletBinding()]
param(
    [string]$Repo = 'abhinavjp/unravis',
    [string]$RepoFolder = '',
    [string]$WorkTree = 'D:\Scratch\relwt',
    [string]$NodeDir = 'D:\Scratch\node-dl\x\node-v22.23.5-win-x64',
    [string]$StateDir = '',
    [switch]$DryRun,
    [switch]$Install,
    [switch]$Uninstall,
    [string]$Requester = 'rc-slot'
)

# HiddenTask.ps1 (hidden, logged tasks and child processes): next to this script when installed, else in tools/factory/tasklog.
$script:HiddenTaskScript = @((Join-Path $PSScriptRoot 'HiddenTask.ps1'), (Join-Path $PSScriptRoot '..\factory\tasklog\HiddenTask.ps1')) |
    Where-Object { Test-Path -LiteralPath $_ -PathType Leaf } | Select-Object -First 1
if ($script:HiddenTaskScript) { . $script:HiddenTaskScript }

$script:RcTask = 'Unravis rc slot'
$script:NodeVersion = 'v22.23.5'
$script:LogKeep = 500
$script:PromoteCompletenessExit = 7   # Promote-Develop.ps1's exit code for "the completeness check refused" (see its .NOTES)
$script:PromoteNoNotesExit = 6  # Promote-Develop.ps1's exit code for "no What's new notes for the next release" (see its .NOTES)
$script:SlotHours = 4   # the rc slot interval: the scheduled task repeats every this many hours (docs/ci/RC-CADENCE.md)
$script:WhatsNewCheck = 'fast-build'      # the required check of the What's new pull request
$script:WhatsNewWaitMinutes = 30
$script:WhatsNewPollSeconds = 30
$script:FragmentsPath = 'docs/whatsnew/fragments'
$script:Cfg = @{}

# ---- Small pure helpers -------------------------------------------------------------------------------------------------------

function Get-UtcStamp { param([datetime]$At = [datetime]::UtcNow) return $At.ToUniversalTime().ToString("yyyy-MM-dd'T'HH:mm:ss'Z'", [Globalization.CultureInfo]::InvariantCulture) }

# Token-like text never reaches the log, status.json or the console; a Proton Pass or passphrase stop keeps its words.
function Protect-Text {
    param([string]$Text)
    $t = [string]$Text
    $t = $t -replace '\b(gh[pousr]_[A-Za-z0-9]{16,}|github_pat_[A-Za-z0-9_]{16,})', '***'
    $t = $t -replace '(authorization:\s*)(bearer|token|basic)?\s*\S+', '$1***'
    $t = $t -replace '\b(passphrase|password|passwd|token|secret|api[_-]?key)(\s*=\s*)\S+', '$1$2***'
    return $t
}

# Remote text (commit subjects, a lock requester, tool output) becomes one short, plain line before it is stored.
function Format-OneLine {
    param([string]$Text, [int]$Max = 200)
    $t = ([regex]::Replace((Protect-Text $Text), '[\x00-\x1f\x7f]+', ' ')).Trim()
    if ($t.Length -gt $Max) { $t = $t.Substring(0, $Max) }
    return $t
}

function Get-ShortSha { param([string]$Sha) if ($Sha.Length -ge 7) { return $Sha.Substring(0, 7) } return $Sha }

# Product = what ships in a build. Tests, test data and every *.md are not.
function Test-ProductPath {
    param([string]$Path)
    $p = ([string]$Path).Trim().Trim('"').Replace('\', '/')
    if (-not $p) { return $false }
    if ($p -match '\.md$') { return $false }
    if ($p -match '_test\.go$|\.test\.ts$|\.spec\.ts$|\.test\.js$') { return $false }
    if ($p -match '(^|/)(testdata|tests|__tests__)/') { return $false }
    if ($p -match '^tools/release/Test-[^/]*\.ps1$') { return $false }
    if ($p -match '^(internal|cmd|web/src|tools/release)/') { return $true }
    if ($p -match '^go\.(mod|sum)$') { return $true }
    return ($p -match '^[^/]+\.go$')
}

# git diff runs with --no-renames, so a file moved out of a product folder lists its old path and still counts. Callers wrap the result in @().
function Get-ProductPaths {
    param([string[]]$Paths)
    return @($Paths | Where-Object { Test-ProductPath $_ })
}

# Release tags (stable vX.Y.Z and rc vX.Y.Z-rc.N) are ordered like SemVer: version first; for the same version a stable tag is above any rc,
# and rcs go by number. After a stable X.Y.Z numbering restarts at X.Y.(Z+1)-rc.1, so the rc number alone says nothing across versions.
function Get-ReleaseKey {
    param([string]$Tag)
    $m = [regex]::Match(([string]$Tag).Trim(), '^v(\d+\.\d+\.\d+)(-rc\.(\d+))?$')
    if (-not $m.Success) { return $null }
    try {
        $rc = if ($m.Groups[3].Success) { [long]$m.Groups[3].Value } else { [long]::MaxValue }
        return [pscustomobject]@{ Rc = $rc; Version = [version]$m.Groups[1].Value }
    } catch { return $null }
}

function Test-RcTag { param([string]$Tag) return ([string]$Tag).Trim() -match '^v\d+\.\d+\.\d+-rc\.\d+$' }

function Compare-ReleaseKey {
    param($A, $B)
    $c = $A.Version.CompareTo($B.Version)
    if ($c -ne 0) { return $c }
    if ($A.Rc -ne $B.Rc) { return $(if ($A.Rc -gt $B.Rc) { 1 } else { -1 }) }
    return 0
}

function Get-LastReleaseTag {
    param([string[]]$Tags)
    $best = $null
    foreach ($t in $Tags) {
        $k = Get-ReleaseKey $t
        if (-not $k) { continue }
        if (-not $best -or (Compare-ReleaseKey $k $best.Key) -gt 0) { $best = @{ Tag = ([string]$t).Trim(); Key = $k } }
    }
    if ($best) { return $best.Tag }
    return $null
}

function Test-RcNewer {
    param([string]$Tag, [string]$Than)
    $a = Get-ReleaseKey $Tag; $b = Get-ReleaseKey $Than
    if (-not $a) { return $false }
    if (-not $b) { return $true }
    return ((Compare-ReleaseKey $a $b) -gt 0)
}

# A time from a lock record or gh output. ConvertFrom-Json may already have turned an ISO string into a [datetime]. $null when unreadable.
function ConvertTo-UtcTime {
    param($Value)
    if ($null -eq $Value) { return $null }
    if ($Value -is [datetime]) { return $Value.ToUniversalTime() }
    $t = [datetime]::MinValue
    $st = [Globalization.DateTimeStyles]::AssumeUniversal -bor [Globalization.DateTimeStyles]::AdjustToUniversal
    if ([datetime]::TryParse([string]$Value, [Globalization.CultureInfo]::InvariantCulture, $st, [ref]$t)) { return $t }
    return $null
}

$script:StuckHours = 3

# What the rc carries: first-parent subjects from develop, one line each, no repeats, at most $Max.
function Get-Carries {
    param([string[]]$Subjects, [int]$Max = 8, [int]$Width = 120)
    $seen = [Collections.Generic.HashSet[string]]::new([StringComparer]::Ordinal)
    $out = [Collections.Generic.List[string]]::new()
    foreach ($s in $Subjects) {
        $t = Format-OneLine ([string]$s) $Width
        if (-not $t -or -not $seen.Add($t)) { continue }
        $out.Add($t)
        if ($out.Count -ge $Max) { break }
    }
    return $out.ToArray()
}

function New-Refusal { param([string]$Outcome, [string]$Reason) return [pscustomobject]@{ Outcome = $Outcome; Reason = $Reason } }

function Get-NoVisibleChangeReason { param([string]$LastRelease) return "Nothing a person can see has changed since $LastRelease; no release cut." }

function New-SlotResult {
    param([string]$Outcome, [string]$Reason, [string]$Rc = '', [string]$Previous = '', [string]$GSha = '', [string[]]$Carries = @())
    return [pscustomobject]@{ Outcome = $Outcome; Reason = $Reason; Rc = $Rc; Previous = $Previous; GSha = $GSha; Carries = @($Carries) }
}

# Reads the release-lock answer (a gh api result). $null = free to go, else why not. Anything odd is a skip: never a guess that it is free.
function Get-LockRefusal {
    param($Api, [datetime]$Now = [datetime]::UtcNow)
    $text = ($Api.Lines -join "`n")
    $unreadable = New-Refusal 'skipped' 'release lock unreadable'
    if ($Api.Code -ne 0) {
        if ($text -match 'HTTP 404|Not Found') { return $null }
        return $unreadable
    }
    $rec = $null
    try {
        $j = $text | ConvertFrom-Json -ErrorAction Stop
        $b64 = ([string]$j.content) -replace '\s', ''
        if (-not $b64) { return $unreadable }
        $rec = [Text.Encoding]::UTF8.GetString([Convert]::FromBase64String($b64)) | ConvertFrom-Json -ErrorAction Stop
    } catch { return $unreadable }
    if ($null -eq $rec) { return $unreadable }
    $state = [string]$rec.state
    if ($state -eq 'free') { return $null }
    if ($state -ne 'held') { return $unreadable }
    # Held with merges explicitly allowed (the release is past tagging): go. Missing or odd holdMerges counts as "on hold".
    if ($rec.holdMerges -is [bool] -and -not $rec.holdMerges) { return $null }
    $who = Format-OneLine ([string]$rec.requester) 40
    if (-not $who) { $who = 'unknown' }
    # The freshest sign of life in the record (heartbeat, started ...). Held for over 3 hours is a stuck release, not a normal wait. Unparsable: plain skip.
    $latest = $null
    foreach ($f in 'heartbeat', 'updated', 'at', 'started') {
        $p = $rec.PSObject.Properties[$f]
        if (-not $p) { continue }
        $t = ConvertTo-UtcTime $p.Value
        if ($t -and (-not $latest -or $t -gt $latest)) { $latest = $t }
    }
    if ($latest -and ($Now.ToUniversalTime() - $latest).TotalHours -gt $script:StuckHours) {
        return (New-Refusal 'failed' "release lock held by $who for over $($script:StuckHours) hours (stuck?): run Release.ps1 -Status")
    }
    return (New-Refusal 'skipped' "release lock held by $who")
}

# ---- Decision ---------------------------------------------------------------------------------------------------------------------

# Runs the steps in order; the first step that returns a refusal ends it. Steps are scriptblocks (param($ctx)) so tests can inject any.
function Get-SlotDecision {
    param([scriptblock[]]$Steps, [hashtable]$Ctx)
    foreach ($s in $Steps) {
        $r = @(& $s $Ctx) | Where-Object { $_ -and $_.PSObject.Properties['Outcome'] } | Select-Object -First 1
        if ($r) { return [pscustomobject]@{ Go = $false; Outcome = $r.Outcome; Reason = $r.Reason } }
    }
    return [pscustomobject]@{ Go = $true; Outcome = 'go'; Reason = 'all checks passed' }
}

function Get-SlotSteps {
    return @(
        { param($c) Step-Busy $c },
        { param($c) Step-Tools $c },
        { param($c) Step-LastTag $c },
        { param($c) Step-Green $c },
        { param($c) Step-Product $c },
        { param($c) Step-InFlight $c },
        { param($c) Step-NotOnMaster $c }
    )
}

# ---- Wrappers around everything outside this process (the tests replace these) ------------------------------------------------

function Invoke-RcNative {
    param([string]$Exe, [string[]]$CmdArgs, [string]$Dir = '')
    $ErrorActionPreference = 'Continue'
    $lines = @(); $code = 127
    if ($Dir) { Push-Location -LiteralPath $Dir }
    try {
        $out = & $Exe @CmdArgs 2>&1
        $code = $LASTEXITCODE
        foreach ($x in @($out)) { if ($null -ne $x) { $lines += [string]$x } }
    } catch { $lines = @([string]$_.Exception.Message); $code = 127 } finally { if ($Dir) { Pop-Location } }
    return [pscustomobject]@{ Code = $code; Lines = $lines }
}

function Invoke-RcGit { param([string]$Dir, [string[]]$GitArgs) return (Invoke-RcNative -Exe 'git' -CmdArgs (@('--no-optional-locks', '-c', 'core.fsmonitor=false', '-C', $Dir) + $GitArgs)) }

function Invoke-RcGh { param([string[]]$GhArgs) return (Invoke-RcNative -Exe 'gh' -CmdArgs $GhArgs) }

function Start-RcSleep { param([int]$Seconds) Start-Sleep -Seconds $Seconds }

function Test-RcCommand { param([string]$Name) return [bool](Get-Command $Name -CommandType Application -ErrorAction SilentlyContinue) }

function Invoke-RcNode { param([string[]]$NodeArgs) return (Invoke-RcNative -Exe (Join-Path $script:Cfg.NodeDir 'node.exe') -CmdArgs $NodeArgs) }

function Set-NodePath {
    $dir = $script:Cfg.NodeDir
    $sep = [IO.Path]::PathSeparator
    if (($env:PATH -split [regex]::Escape($sep)) -notcontains $dir) { $env:PATH = $dir + $sep + $env:PATH }
}

# Runs one of the release scripts in a work tree and keeps only the last 40 output lines (redacted). Code, Tail, Last (last non-empty line).
function Invoke-RcScript {
    param([string]$Dir, [string]$Script, [string[]]$ScriptArgs)
    $r = Invoke-RcNative -Exe 'pwsh' -CmdArgs (@('-NoProfile', '-File', $Script) + $ScriptArgs) -Dir $Dir
    $tail = @($r.Lines | Select-Object -Last 40 | ForEach-Object { Protect-Text $_ })
    $last = ($tail | Where-Object { $_.Trim() } | Select-Object -Last 1)
    return [pscustomobject]@{ Code = $r.Code; Tail = $tail; Last = [string]$last }
}

# ---- Lock file (one slot at a time) -------------------------------------------------------------------------------------------

# The OS drops the lock with the process, so a crash leaves nothing stale. Returns the open stream, or $null when another run holds it.
function Enter-SlotLock {
    param([string]$Dir)
    New-Item -ItemType Directory -Force -Path $Dir | Out-Null
    try {
        $fs = [IO.FileStream]::new((Join-Path $Dir 'rc-slot.lock'), 'OpenOrCreate', 'ReadWrite', 'None')
    } catch { return $null }
    $b = [Text.Encoding]::UTF8.GetBytes("$PID $(Get-UtcStamp)")
    $fs.SetLength(0); $fs.Write($b, 0, $b.Length); $fs.Flush()
    return $fs
}

# Dry runs must not create anything: look at the lock without taking it.
function Test-SlotLockHeld {
    param([string]$Dir)
    $p = Join-Path $Dir 'rc-slot.lock'
    if (-not (Test-Path -LiteralPath $p -PathType Leaf)) { return $false }
    try { [IO.FileStream]::new($p, 'Open', 'Read', 'None').Dispose(); return $false } catch { return $true }
}

function Get-LockAgeText {
    param([string]$Dir)
    try { return ('{0:N0} min' -f ([datetime]::UtcNow - (Get-Item -LiteralPath (Join-Path $Dir 'rc-slot.lock') -ErrorAction Stop).LastWriteTimeUtc).TotalMinutes) } catch { return 'unknown age' }
}

# ---- The seven checks ---------------------------------------------------------------------------------------------------------

function Step-Busy {
    param($c)
    $dir = $script:Cfg.StateDir
    $busy = New-Refusal 'busy' ('another rc slot is running (lock held, started {0} ago)' -f (Get-LockAgeText $dir))
    if ($script:Cfg.DryRun) { if (Test-SlotLockHeld $dir) { return $busy }; return $null }
    $c.Lock = Enter-SlotLock $dir
    if (-not $c.Lock) { return $busy }
}

function Step-Tools {
    param($c)
    foreach ($t in 'git', 'gh', 'pwsh') { if (-not (Test-RcCommand $t)) { return (New-Refusal 'failed' "$t not found") } }
    if ((Invoke-RcGh @('auth', 'status')).Code -ne 0) { return (New-Refusal 'failed' 'gh is not signed in (gh auth status failed)') }
    $n = Invoke-RcNode @('--version')
    $got = [string]($n.Lines | Select-Object -First 1)
    if ($n.Code -ne 0 -or $got.Trim() -ne $script:NodeVersion) {
        return (New-Refusal 'failed' ("Node $($script:NodeVersion.TrimStart('v')) not found in $($script:Cfg.NodeDir) (got '" + (Format-OneLine $got 40) + "')"))
    }
    Set-NodePath
}

function Step-LastTag {
    param($c)
    $rf = $script:Cfg.RepoFolder
    if ((Invoke-RcGit $rf @('fetch', '--tags', '--force', 'origin')).Code -ne 0) { return (New-Refusal 'failed' 'git fetch origin failed') }
    $t = Invoke-RcGit $rf @('tag', '--list', 'v*')
    if ($t.Code -ne 0) { return (New-Refusal 'failed' 'git tag --list failed') }
    $tag = Get-LastReleaseTag $t.Lines
    if (-not $tag) { return (New-Refusal 'skipped' 'no release tag found (the first rc is released by hand)') }
    $c.Tag = $tag
}

function Test-GitAncestor {
    param([string]$Sha, [string]$Ref)
    $r = Invoke-RcGit $script:Cfg.RepoFolder @('merge-base', '--is-ancestor', $Sha, $Ref)
    if ($r.Code -eq 0) { return $true }
    if ($r.Code -eq 1) { return $false }
    return $null
}

function Step-Green {
    param($c)
    $r = Invoke-RcGh @('run', 'list', '-R', $script:Cfg.Repo, '--workflow', 'ci.yml', '--branch', 'develop', '--event', 'push', '--status', 'completed', '--limit', '30', '--json', 'databaseId,headSha,conclusion')
    if ($r.Code -ne 0) { return (New-Refusal 'failed' 'gh run list failed') }
    try { $runs = @(($r.Lines -join "`n") | ConvertFrom-Json -ErrorAction Stop) } catch { return (New-Refusal 'failed' 'gh run list gave unreadable output') }
    $ok = @($runs | Where-Object { $_.conclusion -eq 'success' -and ([string]$_.headSha) -match '^[0-9a-f]{40}$' } | Sort-Object { [long]$_.databaseId } -Descending)
    if ($ok.Count -eq 0) { return (New-Refusal 'skipped' 'no green develop run') }
    $g = [string]$ok[0].headSha
    $c.GSha = $g
    $on = Test-GitAncestor $g 'origin/develop'
    if ($null -eq $on) { return (New-Refusal 'failed' 'git merge-base against origin/develop failed') }
    if (-not $on) { return (New-Refusal 'skipped' "green run commit $(Get-ShortSha $g) is not on origin/develop") }
}

function Step-Product {
    param($c)
    $d = Invoke-RcGit $script:Cfg.RepoFolder @('-c', 'core.quotepath=off', 'diff', '--name-only', '--no-renames', "$($c.Tag)...$($c.GSha)")
    if ($d.Code -ne 0) { return (New-Refusal 'failed' "git diff $($c.Tag)...$(Get-ShortSha $c.GSha) failed") }
    if (@(Get-ProductPaths $d.Lines).Count -eq 0) { return (New-Refusal 'skipped' "only docs/tests changed since $($c.Tag)") }
}

function Step-InFlight {
    param($c)
    $pr = Invoke-RcGh @('pr', 'list', '-R', $script:Cfg.Repo, '--base', 'master', '--state', 'open', '--limit', '100', '--json', 'headRefName,createdAt')
    if ($pr.Code -ne 0) { return (New-Refusal 'failed' 'gh pr list failed') }
    try { $prs = @(($pr.Lines -join "`n") | ConvertFrom-Json -ErrorAction Stop) } catch { return (New-Refusal 'failed' 'gh pr list gave unreadable output') }
    $open = @($prs | Where-Object { ([string]$_.headRefName) -like 'promote/*' } | Select-Object -First 1)
    if ($open.Count -gt 0) {
        $branch = Format-OneLine ([string]$open[0].headRefName) 60
        $made = ConvertTo-UtcTime $open[0].createdAt
        if ($made -and ([datetime]::UtcNow - $made).TotalHours -gt $script:StuckHours) {
            return (New-Refusal 'failed' "promotion pull request $branch open for over $($script:StuckHours) hours (red or stuck build?)")
        }
        return (New-Refusal 'skipped' "promotion pull request open ($branch)")
    }
    return (Get-LockRefusal (Invoke-RcGh @('api', "repos/$($script:Cfg.Repo)/contents/lock.json?ref=release-lock")))
}

function Step-NotOnMaster {
    param($c)
    $on = Test-GitAncestor $c.GSha 'origin/master'
    if ($null -eq $on) { return (New-Refusal 'failed' 'git merge-base against origin/master failed') }
    if (-not $on) { return }
    # Master has G. If the newest release tag has it too, the release is done. If not, a release failed after its promotion: release only.
    $tagHas = Test-GitAncestor $c.GSha $c.Tag
    if ($null -eq $tagHas) { return (New-Refusal 'failed' "git merge-base against $($c.Tag) failed") }
    if ($tagHas) { return (New-Refusal 'skipped' 'nothing to promote (master already contains the green commit and the newest release tag has it)') }
    $c.ReleaseOnly = $true
}

# ---- Work tree ----------------------------------------------------------------------------------------------------------------

function Test-SamePath {
    param([string]$A, [string]$B)
    $cmp = if ($IsWindows) { [StringComparison]::OrdinalIgnoreCase } else { [StringComparison]::Ordinal }
    $x = [IO.Path]::GetFullPath($A).TrimEnd('\', '/'); $y = [IO.Path]::GetFullPath($B).TrimEnd('\', '/')
    return [string]::Equals($x, $y, $cmp)
}

# Reset and clean ONLY when git says the work tree's own top folder is exactly -WorkTree (and not the main checkout): git clean must never
# reach a parent repository. Returns $null when clean or when the folder is gone, else why not.
function Clear-WorkTree {
    $wt = $script:Cfg.WorkTree
    if (-not (Test-Path -LiteralPath $wt -PathType Container)) { return $null }
    $top = Invoke-RcGit $wt @('rev-parse', '--show-toplevel')
    $t = [string]($top.Lines | Select-Object -First 1)
    if ($top.Code -ne 0 -or -not $t -or -not (Test-SamePath $t $wt) -or (Test-SamePath $t $script:Cfg.RepoFolder)) { return "refusing to clean $wt (it is not a work tree of its own)" }
    if ((Invoke-RcGit $wt @('symbolic-ref', '-q', 'HEAD')).Code -eq 0) { return "refusing to clean $wt (it is on a branch)" }
    foreach ($a in @('reset', '--hard', '-q'), @('clean', '-fdxq'), @('checkout', '--detach', '-q')) {
        if ((Invoke-RcGit $wt $a).Code -ne 0) { return "could not clean the work tree ($($a[0]) failed)" }
    }
    return $null
}

# Puts the work tree on exactly $Sha, detached. Returns $null on success, else why not.
function Update-WorkTree {
    param([string]$Sha)
    $wt = $script:Cfg.WorkTree; $rf = $script:Cfg.RepoFolder
    if (-not (Test-Path -LiteralPath (Join-Path $wt '.git'))) {
        if ((Test-Path -LiteralPath $wt) -and (Get-ChildItem -LiteralPath $wt -Force | Select-Object -First 1)) { return "work tree folder $wt exists and is not a work tree" }
        New-Item -ItemType Directory -Force -Path (Split-Path -Parent $wt) | Out-Null
        $null = Invoke-RcGit $rf @('worktree', 'prune')
        if ((Invoke-RcGit $rf @('worktree', 'add', '--detach', $wt, $Sha)).Code -ne 0) { return 'git worktree add failed' }
    } else {
        $why = Clear-WorkTree
        if ($why) { return $why }
        if ((Invoke-RcGit $wt @('checkout', '--detach', $Sha)).Code -ne 0) { return "git checkout --detach $(Get-ShortSha $Sha) failed" }
    }
    $head = Invoke-RcGit $wt @('rev-parse', 'HEAD')
    if ($head.Code -ne 0 -or [string]($head.Lines | Select-Object -First 1) -ne $Sha) { return 'the work tree is not at the expected commit' }
    return $null
}

function Get-RefSha {
    param([string]$Ref)
    $r = Invoke-RcGit $script:Cfg.RepoFolder @('rev-parse', '--verify', '--quiet', ('{0}^{{commit}}' -f $Ref))
    $s = [string]($r.Lines | Select-Object -First 1)
    if ($r.Code -eq 0 -and $s -match '^[0-9a-f]{40}$') { return $s }
    return $null
}

# ---- The release itself ---------------------------------------------------------------------------------------------------------

function Save-LastOutput {
    param([string]$Name, $Run)
    try {
        New-Item -ItemType Directory -Force -Path $script:Cfg.StateDir | Out-Null
        Set-Content -LiteralPath (Join-Path $script:Cfg.StateDir 'last-output.txt') -Value (@("$(Get-UtcStamp) $Name exit $($Run.Code)") + @($Run.Tail)) -Encoding utf8
    } catch { }
}

function Get-RunFailure {
    param([string]$Name, $Run)
    $why = if ($Run.Last) { Format-OneLine $Run.Last 300 } else { "exit code $($Run.Code)" }
    return "${Name}: $why"
}

# The .json note files in docs/whatsnew/fragments on a commit. $null when git cannot say (callers fail closed).
function Get-WaitingNoteFiles {
    param([string]$Sha)
    $r = Invoke-RcGit $script:Cfg.RepoFolder @('ls-tree', '-r', '--name-only', $Sha, '--', $script:FragmentsPath)
    if ($r.Code -ne 0) { return $null }
    $files = @($r.Lines | Where-Object { ([string]$_).Trim() -match '\.json$' })
    return ,$files   # the comma keeps an empty list from turning into $null
}

# Pull request number from Prepare-WhatsNew.ps1 output (a URL of this repository). $null when there is none or when there are two different ones.
function Get-PrNumberFromOutput {
    param([string[]]$Lines, [string]$Repo)
    $nums = @($Lines | ForEach-Object { [regex]::Matches([string]$_, ('(?i)github\.com/' + [regex]::Escape($Repo) + '/pull/(\d+)')) } | ForEach-Object { $_.Groups[1].Value } | Select-Object -Unique)
    if ($nums.Count -ne 1) { return $null }
    return [int]$nums[0]
}

# One reading of `gh pr checks --json`: green (the named check passed), red (failed or cancelled), pending (not reported yet or still running).
function Get-CheckState {
    param($Api, [string]$Name)
    try { $all = @(($Api.Lines -join "`n") | ConvertFrom-Json -ErrorAction Stop) } catch { return 'pending' }
    $mine = @($all | Where-Object { $_ -and [string]$_.name -eq $Name })
    if ($mine.Count -eq 0) { return 'pending' }
    if (@($mine | Where-Object { [string]$_.bucket -in 'fail', 'cancel' }).Count -gt 0) { return 'red' }
    if (@($mine | Where-Object { [string]$_.bucket -ne 'pass' }).Count -eq 0) { return 'green' }
    return 'pending'
}

# Waits for the required check of ONE pull request. $null = green, else why not.
function Wait-WhatsNewCheck {
    param([int]$Pr)
    $name = $script:WhatsNewCheck
    $tries = [math]::Ceiling($script:WhatsNewWaitMinutes * 60 / $script:WhatsNewPollSeconds)
    for ($i = 0; $i -lt $tries; $i++) {
        $api = Invoke-RcGh @('pr', 'checks', [string]$Pr, '-R', $script:Cfg.Repo, '--required', '--json', 'name,bucket')
        switch (Get-CheckState $api $name) {
            'green' { return $null }
            'red' { return "What's new pull request #${Pr}: check $name is red" }
        }
        Start-RcSleep $script:WhatsNewPollSeconds
    }
    return "What's new pull request #${Pr}: check $name not green after $($script:WhatsNewWaitMinutes) minutes"
}

# Squash-merges exactly this pull request after confirming it is an open whatsnew/* pull request into develop. Never --admin, never --auto.
function Merge-WhatsNewPr {
    param([int]$Pr)
    $v = Invoke-RcGh @('pr', 'view', [string]$Pr, '-R', $script:Cfg.Repo, '--json', 'headRefName,baseRefName,state')
    try { $info = ($v.Lines -join "`n") | ConvertFrom-Json -ErrorAction Stop } catch { $info = $null }
    if ($v.Code -ne 0 -or -not $info -or [string]$info.state -ne 'OPEN' -or [string]$info.baseRefName -ne 'develop' -or ([string]$info.headRefName) -notlike 'whatsnew/*') {
        return "pull request #$Pr is not an open whatsnew/* pull request into develop"
    }
    $m = Invoke-RcGh @('pr', 'merge', [string]$Pr, '--squash', '-R', $script:Cfg.Repo)
    if ($m.Code -ne 0) { return "merge of What's new pull request #$Pr refused: $(Format-OneLine ([string]($m.Lines | Select-Object -Last 1)) 200)" }
    return $null
}

# Prepare-WhatsNew.ps1, wait for fast-build, merge. $null = merged, else why not.
function Publish-WhatsNewNotes {
    param([string]$Wt)
    $run = Invoke-RcScript $Wt (Join-Path $Wt 'tools\release\Prepare-WhatsNew.ps1') @()
    Save-LastOutput 'whatsnew' $run
    if ($run.Code -ne 0) { return (Get-RunFailure 'Prepare-WhatsNew' $run) }
    $pr = Get-PrNumberFromOutput $run.Tail $script:Cfg.Repo
    if (-not $pr) { return 'Prepare-WhatsNew finished but its pull request number could not be read from the output' }
    $why = Wait-WhatsNewCheck $pr
    if ($why) { return $why }
    return (Merge-WhatsNewPr $pr)
}

function Invoke-SlotAct {
    param([hashtable]$Ctx)
    $prev = [string]$Ctx.Tag; $g = [string]$Ctx.GSha
    $fail = { param($why) New-SlotResult 'failed' $why '' $prev $g }
    $wt = $script:Cfg.WorkTree
    try {
        if (-not $Ctx.ReleaseOnly) {
            $dev = Get-RefSha 'origin/develop'
            if (-not $dev) { return (& $fail 'origin/develop cannot be read') }
            $why = Update-WorkTree $dev
            if ($why) { return (& $fail $why) }
            # Note files waiting on the commit to promote: Promote-Develop.ps1 would refuse. Turn them into a merged What's new pull request first.
            $waitingNotes = Get-WaitingNoteFiles $g
            if ($null -eq $waitingNotes) { return (& $fail "cannot read $($script:FragmentsPath) on $(Get-ShortSha $g)") }
            if ($waitingNotes.Count -gt 0) {
                $why = Publish-WhatsNewNotes $wt
                if ($why) { return (& $fail $why) }
                # develop moved (the merge): the commit to promote is the new tip.
                if ((Invoke-RcGit $script:Cfg.RepoFolder @('fetch', 'origin', 'develop')).Code -ne 0) { return (& $fail 'git fetch origin develop failed after the What''s new merge') }
                $dev = Get-RefSha 'origin/develop'
                if (-not $dev) { return (& $fail 'origin/develop cannot be read after the What''s new merge') }
                $why = Update-WorkTree $dev
                if ($why) { return (& $fail $why) }
                $g = $dev
            }
            $run = Invoke-RcScript $wt (Join-Path $wt 'tools\release\Promote-Develop.ps1') @('-UpTo', $g, '-CiWaitMinutes', '60', '-Repo', $script:Cfg.Repo)
            Save-LastOutput 'promote' $run
            # Promote-Develop.ps1 exits 6 ONLY when it refused for "no What's new notes for the release this promotion leads to": nothing a person can
            # see changed since the last release. That is not a failure of the slot: record a skip, raise no failure. This script never passes
            # -NoUserVisibleChange (that declaration is a person's), and every other refusal, including waiting note files, stays "failed".
            if ($run.Code -eq $script:PromoteNoNotesExit) { return (New-SlotResult 'skipped' (Get-NoVisibleChangeReason $prev) '' $prev $g) }
            # Exit 7 = the completeness check (docs/ci/COMPLETENESS-GATES.md) refused: a feature a person cannot reach. A stop, not a skip: the
            # questions are the reason, so the next person sees them in the log and status.json. The slot never overrides it.
            if ($run.Code -eq $script:PromoteCompletenessExit) {
                $qs = @($run.Tail | Where-Object { $_ -match '^\s+\d+\. ' } | ForEach-Object { $_.Trim() })
                return (& $fail ('completeness check refused the promotion: ' + $(if ($qs.Count) { $qs -join ' | ' } else { Get-RunFailure 'promote' $run })))
            }
            if ($run.Code -ne 0) { return (& $fail (Get-RunFailure 'promote' $run)) }
        }

        # Drift gate (owner rule 2026-12-05, docs/prototypes/drift/README.md): an open strike, or a closed one with no check, blocks the release.
        # The promote path runs it inside Promote-Develop.ps1; the release-only path (a promotion already done) must run it here.
        if ($Ctx.ReleaseOnly) {
            $drift = Invoke-RcNative -Exe 'node' -CmdArgs @('tools/release/drift-gate.mjs') -Dir $script:Cfg.RepoFolder
            if ($drift.Code -ne 0) { return (& $fail ('prototype drift gate refused the release: ' + (($drift.Lines | Select-Object -Last 3 | ForEach-Object { Protect-Text $_ }) -join ' | '))) }
        }
        if ((Invoke-RcGit $script:Cfg.RepoFolder @('fetch', 'origin', 'master')).Code -ne 0) { return (& $fail 'git fetch origin master failed') }
        if ((Test-GitAncestor $g 'origin/master') -ne $true) { return (& $fail "promote finished but master does not contain $(Get-ShortSha $g)") }
        $master = Get-RefSha 'origin/master'
        if (-not $master) { return (& $fail 'origin/master cannot be read') }
        $why = Update-WorkTree $master
        if ($why) { return (& $fail $why) }
        $run = Invoke-RcScript $wt (Join-Path $wt 'tools\release\Release.ps1') @('-Channel', 'rc', '-Yes', '-Requester', $script:Cfg.Requester, '-WaitMinutes', '30', '-CiWaitMinutes', '60', '-Repo', $script:Cfg.Repo)
        Save-LastOutput 'release' $run
        if ($run.Code -ne 0) { return (& $fail (Get-RunFailure 'release' $run)) }
        return (Read-ReleaseResult -Previous $prev -GSha $g -Wt $wt)
    } finally {
        $null = Invoke-RcGit $script:Cfg.RepoFolder @('worktree', 'prune')
        $left = Clear-WorkTree
        if ($left) { Add-SlotLog -Dir $script:Cfg.StateDir -Outcome 'note' -Reason $left }
    }
}

function Read-ReleaseResult {
    param([string]$Previous, [string]$GSha, [string]$Wt)
    $note = ''
    $st = Invoke-RcScript $Wt (Join-Path $Wt 'tools\release\Release.ps1') @('-Status', '-Json', '-Repo', $script:Cfg.Repo)
    if ($st.Code -ne 0) { $note = '; Release.ps1 -Status failed' }
    $rl = Invoke-RcGh @('release', 'list', '-R', $script:Cfg.Repo, '--limit', '30', '--json', 'tagName,isDraft')
    $new = $null
    if ($rl.Code -eq 0) {
        try { $new = Get-LastReleaseTag @(($rl.Lines -join "`n" | ConvertFrom-Json -ErrorAction Stop) | Where-Object { -not $_.isDraft } | ForEach-Object { [string]$_.tagName }) } catch { $new = $null }
    }
    if (-not $new -or -not (Test-RcTag $new) -or -not (Test-RcNewer $new $Previous)) { return (New-SlotResult 'failed' 'no new tag' '' $Previous $GSha) }
    # Release.ps1 may have resumed an older unfinished version: the new rc must carry G, else this slot failed and the next one retries.
    if ((Invoke-RcGit $script:Cfg.RepoFolder @('fetch', '--tags', '--force', 'origin')).Code -ne 0) { return (New-SlotResult 'failed' 'git fetch origin failed' '' $Previous $GSha) }
    $has = Test-GitAncestor $GSha $new
    if ($has -ne $true) { return (New-SlotResult 'failed' "release finished $new which does not contain $(Get-ShortSha $GSha)" '' $Previous $GSha) }
    $log = Invoke-RcGit $script:Cfg.RepoFolder @('log', '--first-parent', '--pretty=%s', "$Previous..$GSha")
    $carries = if ($log.Code -eq 0) { @(Get-Carries $log.Lines) } else { @() }
    return (New-SlotResult 'released' "released $new$note" $new $Previous $GSha $carries)
}

# ---- Log and status -------------------------------------------------------------------------------------------------------------

# One line per run, newest last; the file keeps its last 500 lines.
function Add-SlotLog {
    param([string]$Dir, [string]$Outcome, [string]$Reason)
    try {
        New-Item -ItemType Directory -Force -Path $Dir | Out-Null
        $f = Join-Path $Dir 'rc-slot.log'
        Add-Content -LiteralPath $f -Value ('{0} {1} {2}' -f (Get-UtcStamp), $Outcome, (Format-OneLine $Reason 300)) -Encoding utf8
        $all = @(Get-Content -LiteralPath $f)
        if ($all.Count -gt $script:LogKeep) { Set-Content -LiteralPath $f -Value $all[($all.Count - $script:LogKeep)..($all.Count - 1)] -Encoding utf8 }
    } catch { }
}

function Write-SlotStatus {
    param([string]$Dir, $Result)
    New-Item -ItemType Directory -Force -Path $Dir | Out-Null
    $s = [ordered]@{
        at = (Get-UtcStamp); outcome = [string]$Result.Outcome; reason = (Format-OneLine ([string]$Result.Reason) 300)
        rc = [string]$Result.Rc; previous = [string]$Result.Previous; gSha = [string]$Result.GSha; carries = @($Result.Carries)
    }
    $tmp = Join-Path $Dir 'status.json.tmp'
    [IO.File]::WriteAllText($tmp, ($s | ConvertTo-Json), [Text.UTF8Encoding]::new($false))
    Move-Item -LiteralPath $tmp -Destination (Join-Path $Dir 'status.json') -Force
}

function Invoke-PostReleaseHousekeeping {
    $hk = Join-Path $env:LOCALAPPDATA 'Unravis\maint\Housekeeping.ps1'
    if (-not (Test-Path -LiteralPath $hk -PathType Leaf)) { return }
    try {
        # No console can be created; the process tree is killed after the 10 minute limit.
        $null = Start-HiddenProcess -FilePath 'pwsh' -ArgumentList @('-NoProfile', '-File', $hk, '-Event', 'periodic') -WaitMs 600000
    } catch { }   # housekeeping is a courtesy: its failure never changes the slot
}

# ---- One slot ---------------------------------------------------------------------------------------------------------------------

# Returns the exit code. Steps, Act and AfterRelease can be injected (tests).
function Invoke-SlotRun {
    param([hashtable]$Cfg, [scriptblock[]]$Steps = $null, [scriptblock]$Act = $null, [scriptblock]$AfterRelease = $null)
    $script:Cfg = $Cfg
    if (-not $Steps) { $Steps = Get-SlotSteps }
    if (-not $Act) { $Act = { param($c) Invoke-SlotAct $c } }
    if (-not $AfterRelease) { $AfterRelease = { Invoke-PostReleaseHousekeeping } }
    $ctx = @{ Tag = ''; GSha = ''; Lock = $null; ReleaseOnly = $false }
    try {
        try {
            $d = Get-SlotDecision -Steps $Steps -Ctx $ctx
            if ($d.Go -and $Cfg.DryRun) {
                $what = if ($ctx.ReleaseOnly) { "release an rc only (master already has $(Get-ShortSha $ctx.GSha), the newest tag $($ctx.Tag) does not)" } else { "promote up to $(Get-ShortSha $ctx.GSha) and release an rc (last tag $($ctx.Tag))" }
                $res = New-SlotResult 'go' "would $what" '' $ctx.Tag $ctx.GSha
            } elseif ($d.Go) {
                # A killed run leaves this trace; the final status overwrites it.
                Write-SlotStatus -Dir $Cfg.StateDir -Result (New-SlotResult 'running' "started $(Get-UtcStamp)" '' $ctx.Tag $ctx.GSha)
                $res = @(& $Act $ctx) | Select-Object -Last 1
            } else {
                $res = New-SlotResult $d.Outcome $d.Reason '' $ctx.Tag $ctx.GSha
            }
        } catch {
            $res = New-SlotResult 'failed' ('error: ' + $_.Exception.Message) '' $ctx.Tag $ctx.GSha
        }
        if ($Cfg.DryRun) { Write-Host "rc slot dry run: $($res.Outcome): $(Format-OneLine $res.Reason 300)"; return $(if ($res.Outcome -eq 'failed') { 1 } else { 0 }) }
        try { Add-SlotLog -Dir $Cfg.StateDir -Outcome $res.Outcome -Reason $res.Reason; Write-SlotStatus -Dir $Cfg.StateDir -Result $res } catch { }
        if ($res.Outcome -eq 'released') { try { & $AfterRelease } catch { } }
        if ($res.Outcome -in 'released', 'failed') { Write-Host "rc slot: $($res.Outcome): $(Format-OneLine $res.Reason 300)" }
        return $(if ($res.Outcome -eq 'failed') { 1 } else { 0 })
    } finally { if ($ctx.Lock) { $ctx.Lock.Dispose() } }
}

# ---- Install / Uninstall ------------------------------------------------------------------------------------------------------------

# Same refusals as Housekeeping -Install (the Claude desktop app sandbox redirects %LOCALAPPDATA% writes). Housekeeping.ps1 is dot-sourced
# INSIDE this function: it has parameters of its own (Install, DryRun, Repo ...) that must not overwrite ours, and its main block does not
# run when dot-sourced. Its wording is adjusted to this script.
function Test-TempClaudePath { param([string]$Path) return ([string]$Path -match '(?i)\\Temp\\claude\\') }

function Get-RcInstallRefusal {
    param([string]$Self, [string]$LocalAppData, [object]$PackageName = $null, [scriptblock]$Probe = $null)
    if (Test-TempClaudePath $Self) { return 'Run -Install from the repository checkout, not from a Temp\claude folder: the housekeeping cleanup prunes it.' }
    $hk = Join-Path $PSScriptRoot '..\maint\Housekeeping.ps1'
    if (-not (Test-Path -LiteralPath $hk -PathType Leaf)) { return 'tools/maint/Housekeeping.ps1 was not found next to this script, so the install checks cannot run. Run -Install from the repository checkout.' }
    . $hk
    $m = Get-InstallRefusal -Self $Self -LocalAppData $LocalAppData -PackageName $PackageName -Probe $Probe
    if (-not $m) { return $null }
    return ($m -replace 'Housekeeping\.ps1', 'Invoke-RcSlot.ps1' -replace '%LOCALAPPDATA%\\Unravis\\maint', '%LOCALAPPDATA%\Unravis\rcslot' -replace 'hourly task', "$($script:SlotHours)-hourly task")
}

function Resolve-RepoFolder {
    param([string]$Explicit, [string]$Dir)
    if ($Explicit) { return [IO.Path]::GetFullPath($Explicit) }
    $cfg = Join-Path $Dir 'rcslot.json'
    if (Test-Path -LiteralPath $cfg) {
        try { $c = Get-Content -LiteralPath $cfg -Raw | ConvertFrom-Json; if ($c.repo -and (Test-Path -LiteralPath $c.repo -PathType Container)) { return [string]$c.repo } } catch { }
    }
    $top = & git -C $PSScriptRoot rev-parse --show-toplevel 2>$null
    if ($LASTEXITCODE -eq 0 -and $top) { return [IO.Path]::GetFullPath([string]($top | Select-Object -First 1)) }
    return $PSScriptRoot
}

function New-RcSlotTrigger {
    return (New-ScheduledTaskTrigger -Once -At (Get-Date).AddMinutes(5) -RepetitionInterval (New-TimeSpan -Hours $script:SlotHours) -RepetitionDuration (New-TimeSpan -Days 3650))
}

function Register-RcSlotTask {
    param([string]$RepoFolder, [string]$StateDir)
    if (Test-TempClaudePath $PSCommandPath) { throw 'Run -Install from the repository checkout, not from a Temp\claude folder: the housekeeping cleanup prunes it.' }
    & git -C $RepoFolder rev-parse --git-dir 2>&1 | Out-Null
    if ($LASTEXITCODE -ne 0) { throw "$RepoFolder is not a git checkout" }
    New-Item -ItemType Directory -Force -Path $StateDir | Out-Null
    $dest = Join-Path $StateDir 'Invoke-RcSlot.ps1'
    if (-not (Test-SamePath $PSCommandPath $dest)) { Copy-Item -LiteralPath $PSCommandPath -Destination $dest -Force }
    @{ repo = $RepoFolder } | ConvertTo-Json | Set-Content -LiteralPath (Join-Path $StateDir 'rcslot.json') -Encoding utf8
    if (-not $script:HiddenTaskScript) { throw 'HiddenTask.ps1 was not found next to this script or in tools/factory/tasklog, so the task cannot be registered hidden.' }
    if (-not (Test-SamePath $script:HiddenTaskScript (Join-Path $StateDir 'HiddenTask.ps1'))) { Copy-Item -LiteralPath $script:HiddenTaskScript -Destination (Join-Path $StateDir 'HiddenTask.ps1') -Force }
    $launcher = Install-HiddenLauncher
    $pwsh = (Get-Command pwsh -ErrorAction Stop).Source
    # Hidden and logged (log task name rc-slot): wscript runs the wrapper without a console, the output goes to the factory logs folder.
    $taskArgs = @('-NoProfile', '-NonInteractive', '-WindowStyle', 'Hidden', '-ExecutionPolicy', 'Bypass', '-File', $dest)
    $action = New-HiddenTaskAction -Task 'rc-slot' -Exe $pwsh -ArgumentList $taskArgs -Launcher $launcher
    $trigger = New-RcSlotTrigger
    # StartWhenAvailable: after sleep one catch-up slot runs, never two. Interactive logon: the user's gh and Proton Pass sessions are needed.
    $settings = New-ScheduledTaskSettingsSet -StartWhenAvailable -ExecutionTimeLimit (New-TimeSpan -Hours 6) -MultipleInstances IgnoreNew -Hidden
    $principal = New-ScheduledTaskPrincipal -UserId ([Security.Principal.WindowsIdentity]::GetCurrent().Name) -LogonType Interactive -RunLevel Limited
    Register-ScheduledTask -TaskName $script:RcTask -Action $action -Trigger $trigger -Settings $settings -Principal $principal -Force | Out-Null
    Write-Host "registered '$($script:RcTask)' (every $($script:SlotHours) hours, user level), script copied to $StateDir, repository $RepoFolder"
}

# ---- Main. Dot-sourcing (the tests) only defines the functions.
if ($MyInvocation.InvocationName -ne '.') {
    if (-not $IsWindows) { Write-Host 'Windows only.'; exit 0 }
    try {
        $state = if ($StateDir) { $StateDir } else { Join-Path $env:LOCALAPPDATA 'Unravis\rcslot' }
        if ($Uninstall) { Unregister-ScheduledTask -TaskName $script:RcTask -Confirm:$false -ErrorAction SilentlyContinue; Write-Host 'task removed'; exit 0 }
        $folder = Resolve-RepoFolder -Explicit $RepoFolder -Dir $state
        if ($Install) {
            $refusal = Get-RcInstallRefusal -Self $PSCommandPath -LocalAppData $env:LOCALAPPDATA
            if ($refusal) { Write-Host $refusal; exit 1 }
            Register-RcSlotTask -RepoFolder $folder -StateDir $state
            exit 0
        }
        $env:GIT_TERMINAL_PROMPT = '0'; $env:GH_PROMPT_DISABLED = '1'
        $code = Invoke-SlotRun -Cfg @{ Repo = $Repo; RepoFolder = $folder; WorkTree = $WorkTree; NodeDir = $NodeDir; StateDir = $state; Requester = $Requester; DryRun = [bool]$DryRun }
        exit ([int]($code | Select-Object -Last 1))
    } catch {
        Write-Host "error: $(Format-OneLine $_.Exception.Message 300)"
        exit 1
    }
}
