#Requires -Version 7.2
<#
.SYNOPSIS
  The "rc slot" of docs/ci/RC-CADENCE.md as a plain script: no model, nothing to type. A Windows scheduled task runs it every 2 hours (-Install).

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

  Nothing a person can see changed: when Promote-Develop.ps1 refuses ONLY because there are no What's new notes for the next release (its exit
  code 6; waiting note files and every other refusal stay exit 1 = failed), the slot is "skipped" ("Nothing a person can see has changed since
  <last release>; no release cut."), exit 0, silent, no Release.ps1. This script never passes -NoUserVisibleChange: that declaration is a person's.

  BL-1214: the act phase is OFF unless <StateDir>\rc-auto.json says { "enabled": true } (outcome 'off', nothing promoted or released). On, mode
  "packet" (default) freezes G into a factory work packet (tools/release/rc-cadence.mjs: snapshot, promote, release, verify; outcome 'frozen'),
  mode "inline" runs the old in-process promote and release. An open rc packet makes the slot 'busy'; an escalated one makes it 'failed' until a
  person settles it, so a failed release is never retried by the slot. docs/ci/RC-CADENCE.md "Automatic rc as factory packets".

  status.json: { at (UTC), outcome running|released|frozen|off|skipped|failed|busy, reason, rc, previous, gSha, carries[] }. It is written for EVERY run; 'running' is written before the promote/release and overwritten at the end (a killed run leaves it).

.PARAMETER Repo        GitHub repository (default abhinavjp/unravis).
.PARAMETER RepoFolder  The checkout used to read git. Default: "repo" in <StateDir>\rcslot.json, else the checkout this script is in.
.PARAMETER WorkTree    Detached work tree the scripts run from (default D:\Scratch\relwt). Created and refreshed here, cleaned after every run.
.PARAMETER NodeDir     Folder of node.exe 22.23.5.
.PARAMETER StateDir    Log, status.json and lock (default %LOCALAPPDATA%\Unravis\rcslot).
.PARAMETER DryRun      Decide and print; no promotion, no release, no log, no status.json (git fetch and read-only gh calls still run).
.PARAMETER Install     Copy this script to <StateDir>, save the repository folder and register the user-level task 'Unravis rc slot' (every 2 hours,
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
$script:Cfg = @{}
$script:Auto = $null

# ---- Small pure helpers -------------------------------------------------------------------------------------------------------

function Get-UtcStamp { param([datetime]$At = [datetime]::UtcNow) return $At.ToUniversalTime().ToString("yyyy-MM-dd'T'HH:mm:ss'Z'", [Globalization.CultureInfo]::InvariantCulture) }

# Token-like text never reaches the log, status.json or the console; a Proton Pass or passphrase stop keeps its words.
function Protect-Text {
    param([string]$Text)
    $t = [string]$Text
    $t = $t -replace '\b(gh[pousr]_[A-Za-z0-9]{16,}|github_pat_[A-Za-z0-9_]{16,})', '***'
    $t = $t -replace '(?s)-----BEGIN [A-Z ]*PRIVATE KEY-----.*?(-----END [A-Z ]*PRIVATE KEY-----|$)', '***'
    $t = $t -replace '(authorization["'']?\s*[:=]\s*["'']?)(bearer\s+|token\s+|basic\s+)?[^\s"'']+', '$1***'
    $t = $t -replace '\b(bearer\s+)[A-Za-z0-9._~+/=-]{8,}', '$1***'
    $t = $t -replace '(://)[^/\s@]+@', '$1***@'
    $t = $t -replace '(?<![A-Za-z])(passphrase|password|passwd|token|secret|api[_-]?key)(["'']?\s*[=:]\s*)("[^"]*"|''[^'']*''|\S+)', '$1$2***'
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
    return [pscustomobject]@{ Outcome = $Outcome; Reason = $Reason; Rc = $Rc; Previous = $Previous; GSha = $GSha; Carries = @($Carries); Again = $false; Contains = '' }
}

# Reads the release-lock answer (a gh api result). $null = free to go, else why not. Anything odd is a skip: never a guess that it is free.
function Get-LockRefusal {
    param($Api, [datetime]$Now = [datetime]::UtcNow, [switch]$AnyHeld)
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
    # -AnyHeld (release-only mode): a release past tagging blocks too, its tag may have landed after this slot's fetch (BL-744).
    if (-not $AnyHeld -and $rec.holdMerges -is [bool] -and -not $rec.holdMerges) { return $null }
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
        if ($r) { return [pscustomobject]@{ Go = $false; Outcome = $r.Outcome; Reason = $r.Reason; Contains = $(if ($r.PSObject.Properties['Contains']) { [string]$r.Contains } else { '' }) } }
    }
    return [pscustomobject]@{ Go = $true; Outcome = 'go'; Reason = 'all checks passed' }
}

function Get-SlotSteps {
    return @(
        { param($c) Step-Busy $c },
        { param($c) Step-Tools $c },
        { param($c) Step-Cadence $c },
        { param($c) Step-LastTag $c },
        { param($c) Step-Green $c },
        { param($c) Step-Scope $c },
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

# A fetch is tried three times: one failed on 26 Dec, cause unknown (git's text was not recorded), and cost a two hour slot.
function Invoke-RcGit {
    param([string]$Dir, [string[]]$GitArgs)
    $all = @('--no-optional-locks', '-c', 'core.fsmonitor=false', '-C', $Dir) + $GitArgs
    $tries = if ($GitArgs[0] -ceq 'fetch') { 3 } else { 1 }
    for ($i = 1; ; $i++) {
        $r = Invoke-RcNative -Exe 'git' -CmdArgs $all
        if ($r.Code -eq 0 -or $i -ge $tries) { return $r }
        Wait-RcSeconds (10 * $i)
    }
}

function Invoke-RcGh { param([string[]]$GhArgs) return (Invoke-RcNative -Exe 'gh' -CmdArgs $GhArgs) }

function Test-RcCommand { param([string]$Name) return [bool](Get-Command $Name -CommandType Application -ErrorAction SilentlyContinue) }

function Invoke-RcNode { param([string[]]$NodeArgs, [string]$Dir = '') return (Invoke-RcNative -Exe (Join-Path $script:Cfg.NodeDir 'node.exe') -CmdArgs $NodeArgs -Dir $Dir) }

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
    if ($c.Lock) { return }   # a later round of the same run already holds it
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

# ---- Automatic rc through factory packets (BL-1214) ------------------------------------------------------------------------------

# rc-auto.json in the state folder turns the act phase on. Missing, unreadable or not exactly { "enabled": true }: OFF. Then the slot still
# decides (and logs what it would do) but promotes and releases nothing. mode "packet" (default when on): the decision is frozen into a
# BL-1212 work packet (tools/release/rc-cadence.mjs) that the factory advances step by step; mode "inline": the old in-process run.
function Get-AutoConfig {
    param([string]$Dir)
    $file = Join-Path $Dir 'rc-auto.json'
    $off = { param($why) [pscustomobject]@{ Enabled = $false; Mode = ''; File = $file; Why = $why; FactoryStateDir = ''; WorkRoot = ''; AutoRoll = $false } }
    if (-not (Test-Path -LiteralPath $file -PathType Leaf)) { return (& $off "$file does not exist") }
    try { $j = Get-Content -LiteralPath $file -Raw -ErrorAction Stop | ConvertFrom-Json -ErrorAction Stop } catch { return (& $off "$file is not readable JSON") }
    if ($null -eq $j -or -not ($j.PSObject.Properties['enabled'] -and $j.enabled -is [bool] -and $j.enabled)) { return (& $off "$file does not say `"enabled`": true") }
    $mode = if ($j.PSObject.Properties['mode'] -and $j.mode) { [string]$j.mode } else { 'packet' }
    if ($mode -notin 'packet', 'inline') { return (& $off "$file has an unknown mode '$(Format-OneLine $mode 20)'") }
    $fs = if ($j.PSObject.Properties['factoryStateDir'] -and $j.factoryStateDir) { [string]$j.factoryStateDir } else { Get-FactoryStateDir }
    $wr = if ($j.PSObject.Properties['workRoot'] -and $j.workRoot) { [string]$j.workRoot } else { 'D:\Scratch\rc-cadence' }
    # Rolling scope (owner standing policy 20 Dec 2026, tools/release/rc-roll.mjs): OFF unless the file also says "autoRoll": true.
    $roll = [bool]($j.PSObject.Properties['autoRoll'] -and $j.autoRoll -is [bool] -and $j.autoRoll)
    return [pscustomobject]@{ Enabled = $true; Mode = $mode; File = $file; Why = ''; FactoryStateDir = $fs; WorkRoot = $wr; AutoRoll = $roll }
}

function Get-FactoryStateDir { if ($env:WATCHDOG_STATE_DIR) { return $env:WATCHDOG_STATE_DIR } return (Join-Path $env:LOCALAPPDATA 'Unravis\factory') }

# Open rc packets (rc-*/packet.json with an rcCadence block, not completed, no owner stop file). Same rule as activeRcPackets in rc-cadence.mjs.
function Get-OpenRcPackets {
    param([string]$PacketsDir)
    $open = @()
    if (-not $PacketsDir -or -not (Test-Path -LiteralPath $PacketsDir -PathType Container)) { return $open }
    foreach ($d in Get-ChildItem -LiteralPath $PacketsDir -Directory -ErrorAction SilentlyContinue | Where-Object { $_.Name -match '^rc-[a-z0-9-]+$' }) {
        $p = $null; $g = $null
        try { $p = Get-Content -LiteralPath (Join-Path $d.FullName 'packet.json') -Raw -ErrorAction Stop | ConvertFrom-Json -ErrorAction Stop } catch { continue }
        if (-not $p.PSObject.Properties['rcCadence']) { continue }
        if (Test-Path -LiteralPath (Join-Path $d.FullName 'stop')) { continue }
        try { $g = Get-Content -LiteralPath (Join-Path $d.FullName 'progress.json') -Raw -ErrorAction Stop | ConvertFrom-Json -ErrorAction Stop } catch { $g = $null }
        if ($g -and $g.PSObject.Properties['completedAt'] -and $g.completedAt) { continue }
        # Superseded by the factory after a declared pre-change refusal (packets.mjs refuse): finished, a newer packet carries the work.
        if ($g -and $g.PSObject.Properties['supersededAt'] -and $g.supersededAt) { continue }
        $at = $null; $stuck = $null
        foreach ($s in @($p.steps)) {
            $st = if ($g -and $g.steps -and $g.steps.PSObject.Properties[$s.name]) { $g.steps.($s.name) } else { [pscustomobject]@{ status = 'pending'; reason = $null } }
            if ($st.status -eq 'escalated' -and -not $stuck) { $stuck = [pscustomobject]@{ Step = $s.name; Status = 'escalated'; Reason = [string]$st.reason } }
            if ($st.status -ne 'done' -and -not $at) { $at = [pscustomobject]@{ Step = $s.name; Status = [string]$st.status; Reason = [string]$st.reason } }
        }
        $pick = if ($stuck) { $stuck } elseif ($at) { $at } else { [pscustomobject]@{ Step = ''; Status = 'finishing'; Reason = '' } }
        $open += [pscustomobject]@{ Id = $d.Name; Version = [string]$p.rcCadence.version; Step = $pick.Step; Status = $pick.Status; Reason = $pick.Reason; NeedsPerson = [bool]$stuck }
    }
    return $open
}

# One release at a time across the slot and the packets: an open rc packet means busy; one that escalated means a person looks first (no
# new rc packet for a newer commit, so a failed release is never retried by the slot). Skipped when no factory state folder is configured.
function Step-Cadence {
    param($c)
    $fs = [string]$script:Cfg.FactoryStateDir
    if (-not $fs) { return }
    $open = @(Get-OpenRcPackets (Join-Path $fs 'packets'))
    if ($open.Count -eq 0) { return }
    $o = $open[0]
    if ($o.NeedsPerson) { return (New-Refusal 'failed' ("rc packet $($o.Id) ($($o.Version)) needs a person at step $($o.Step): " + (Format-OneLine $o.Reason 240) + " (node tools/factory/watchdog/packet.mjs status $($o.Id))")) }
    return (New-Refusal 'busy' "rc packet $($o.Id) ($($o.Version)) is in progress at step $($o.Step) ($($o.Status))")
}

# Freezes the decision: a detached work tree at exactly G (one per snapshot), the promotion's own read-only check, then the packet. Returns a
# slot result. Exit codes of Promote-Develop.ps1 -DryRun: 6 = nothing a person can see changed (skipped), 5 = a hold covers the project
# (skipped); any other refusal is failed. The packet is made by rc-cadence.mjs from the frozen tree itself.
function Invoke-SlotHandOff {
    param([hashtable]$Ctx, $Auto)
    $prev = [string]$Ctx.Tag; $g = [string]$Ctx.GSha
    $wt = Join-Path $Auto.WorkRoot (Get-ShortSha $g)
    $rf = $script:Cfg.RepoFolder
    if (Test-Path -LiteralPath (Join-Path $wt '.git')) {
        $h = Invoke-RcGit $wt @('rev-parse', 'HEAD')
        $dirty = Invoke-RcGit $wt @('status', '--porcelain')
        if ($h.Code -ne 0 -or [string]($h.Lines | Select-Object -First 1) -ne $g -or $dirty.Code -ne 0 -or @($dirty.Lines | Where-Object { $_ }).Count) { return (New-SlotResult 'failed' "work tree $wt exists but is not a clean tree at $(Get-ShortSha $g)" '' $prev $g) }
    } else {
        if ((Test-Path -LiteralPath $wt) -and (Get-ChildItem -LiteralPath $wt -Force | Select-Object -First 1)) { return (New-SlotResult 'failed' "work tree folder $wt exists and is not a work tree" '' $prev $g) }
        New-Item -ItemType Directory -Force -Path $Auto.WorkRoot | Out-Null
        $null = Invoke-RcGit $rf @('worktree', 'prune')
        if ((Invoke-RcGit $rf @('-c', 'core.longpaths=true', 'worktree', 'add', '--detach', $wt, $g)).Code -ne 0) { return (New-SlotResult 'failed' "git worktree add of $(Get-ShortSha $g) failed" '' $prev $g) }
        # A work tree added from a sparse checkout (the factory runtime is one) is sparse too: the release needs every file.
        if ((Invoke-RcGit $wt @('sparse-checkout', 'disable')).Code -ne 0) { return (New-SlotResult 'failed' "git sparse-checkout disable in $wt failed" '' $prev $g) }
    }
    $cad = Join-Path $wt 'tools\release\rc-cadence.mjs'
    if (-not (Test-Path -LiteralPath $cad -PathType Leaf)) { return (New-SlotResult 'failed' "the snapshot $(Get-ShortSha $g) has no tools/release/rc-cadence.mjs (older than BL-1214)" '' $prev $g) }
    # A commit whose packet the factory just superseded after a refused promote waits out its cooldown: say so now, without the expensive promote
    # dry run (exit 7 can mean "the check could not run", so after the cooldown the same commit is tried again under a new packet id).
    $rf2 = Invoke-RcNode @('tools/release/rc-cadence.mjs', 'refused', '--sha', $g, '--previous', $prev, '--state-dir', $Auto.FactoryStateDir) $wt
    if ($rf2.Code -eq 1) {
        $rj = $null; try { $rj = (@($rf2.Lines | Where-Object { $_ -match '^\{' }) | Select-Object -Last 1) | ConvertFrom-Json -ErrorAction Stop } catch { $rj = $null }
        if ($rj -and $rj.refused) { return (New-SlotResult 'skipped' (Format-OneLine ([string]$rj.reason) 300) '' $prev $g) }
    }
    if (-not $Ctx.ReleaseOnly) {
        $chk = Invoke-RcScript $wt (Join-Path $wt 'tools\release\Promote-Develop.ps1') @('-UpTo', $g, '-DryRun', '-Repo', $script:Cfg.Repo)
        Save-LastOutput 'promote check' $chk
        if ($chk.Code -eq $script:PromoteNoNotesExit) { return (New-SlotResult 'skipped' (Get-NoVisibleChangeReason $prev) '' $prev $g) }
        if ($chk.Code -eq 5) { return (New-SlotResult 'skipped' ('a hold covers the project: ' + (Format-OneLine $chk.Last 200)) '' $prev $g) }
        # The pre-flight prints this refusal inside a table whose cell is cut with '...' after 72 characters, wherever that falls once the count has two digits, so match only the words before the path.
        # Not when another row of the table fails too: the notes pull request takes the better part of an hour and that row would still refuse the commit after it.
        $waiting = @($chk.Tail | Where-Object { $_ -match 'note file\(s\) are still waiting' })
        $others = @($chk.Tail | Where-Object { $_ -match '^[^|]+\| FAIL ' -and $_ -notmatch 'note file\(s\) are still waiting' })
        if ($chk.Code -eq 1 -and $Auto.AutoRoll -and $waiting.Count -and -not $others.Count) { return (Invoke-NotesPr $wt $prev $g) }
        if ($chk.Code -ne 0) {
            $why = if ($others.Count) { 'promote check: ' + (Format-OneLine (($others | ForEach-Object { $_ -replace '\s+', ' ' }) -join '; ') 400) } else { Get-RunFailure 'promote check' $chk }
            if ($chk.Code -ne 1) { return (New-SlotResult 'failed' $why '' $prev $g) }
            # Step-Scope asked the scope checks first, but the promote check's own can still refuse. Only such a refusal goes to the roll tool:
            # on a moving develop it answers 'already rolled, wait', which would hide any other failure and check the same thing again.
            # Every failing row must be about scope: another failure in the same table is not cured by a roll.
            $scopeRow = '^(Requirements chain|Release scope)\s*\|\s*FAIL'
            $notScope = @($others | Where-Object { $_ -notmatch $scopeRow })
            $scope = @($chk.Tail | Where-Object { $_ -match "$scopeRow|requirements chain is broken|release scope is not reconciled|docs/ci/RELEASE-SCOPE\.md" })
            if ($notScope.Count -or -not $scope.Count) { return (New-SlotResult 'failed' $why '' $prev $g) }
            $next = if ($prev -match '-rc\.(\d+)$') { [long]$Matches[1] + 1 } else { 1 }
            $no = Invoke-ScopeRoll $Ctx $next (New-Refusal 'failed' $why)
            $res = New-SlotResult $no.Outcome $no.Reason '' $prev $g
            if ($no.PSObject.Properties['Contains']) { $res.Contains = [string]$no.Contains }
            return $res
        }
    }
    $fArgs = @('tools/release/rc-cadence.mjs', 'freeze', '--sha', $g, '--previous', $prev, '--work-tree', $wt, '--repo', $script:Cfg.Repo, '--state-dir', $Auto.FactoryStateDir)
    if ($Ctx.ReleaseOnly) { $fArgs += '--release-only' }
    $fr = Invoke-RcNode $fArgs $wt
    $j = $null
    try { $j = (@($fr.Lines | Where-Object { $_ -match '^\{' }) | Select-Object -Last 1) | ConvertFrom-Json -ErrorAction Stop } catch { $j = $null }
    # A commit whose packet was refused and superseded is not frozen again: it would be refused the same way. Not a failure: wait for a newer one.
    if ($fr.Code -ne 0 -and $j -and $j.PSObject.Properties['waiting'] -and $j.waiting) { return (New-SlotResult 'skipped' (Format-OneLine ([string]$j.reason) 300) '' $prev $g) }
    if ($fr.Code -ne 0 -or -not $j -or -not $j.frozen) {
        $why = if ($j -and $j.reason) { [string]$j.reason } else { ($fr.Lines | Select-Object -Last 2) -join ' ' }
        return (New-SlotResult 'failed' ('freeze refused: ' + (Format-OneLine $why 240)) '' $prev $g)
    }
    return (New-SlotResult 'frozen' "froze $(Get-ShortSha $g) as v$($j.version) in packet $($j.packet); the factory runs promote, release and verify" '' $prev $g)
}

# The next rc version after a release tag (same rule as nextRcVersion in rc-cadence.mjs).
function Get-NextRcVersion {
    param([string]$Tag)
    if ($Tag -match '^v(\d+)\.(\d+)\.(\d+)-rc\.(\d+)$') { return "$($Matches[1]).$($Matches[2]).$($Matches[3])-rc.$([long]$Matches[4] + 1)" }
    if ($Tag -match '^v(\d+)\.(\d+)\.(\d+)$') { return "$($Matches[1]).$($Matches[2]).$([long]$Matches[3] + 1)-rc.1" }
    return ''
}

# ---- One run carries the notes to the freeze -------------------------------------------------------------------------------------------
# INVARIANT: once a green develop commit holds the next version's notes and has no waiting note file of its own, a later merge can neither
# invalidate it nor push it out: Step-Green keeps offering it until it is frozen or refused once. Note files that land later belong to the
# next rc. One exception: a commit no newer than a set-aside (stopped) rc packet of the same version is not offered, because it cannot hold
# the fix for what was set aside (rc.106, 25 Dec 2026: an untried commit between the refused one and the fix was frozen). Reaching such a commit still needs one notes pull request during which no other note file lands; a run tries that up to
# $NotesTries times, back to back. No gate changes: every check of the slot and of the promotion judges the chosen commit.
$script:ChainMinutes = 150; $script:GreenWaitMinutes = 45; $script:NotesTries = 3; $script:RoundLimit = 6
$script:ChainEnd = [datetime]::MaxValue
function Get-SlotNow { return [datetime]::UtcNow }
function Wait-RcSeconds { param([int]$Seconds) Start-Sleep -Seconds $Seconds }
# May this run go on by itself? Not past its time, and not after somebody switched automatic rc off.
function Test-ChainOpen { return ((Get-SlotNow) -lt $script:ChainEnd -and (Get-AutoConfig $script:Cfg.StateDir).Enabled) }

# Note files waiting at a commit: $true, $false, or $null when git cannot say.
function Test-NotesWaiting {
    param([string]$Ref)
    $r = Invoke-RcGit $script:Cfg.RepoFolder @('ls-tree', '--name-only', $Ref, 'docs/whatsnew/fragments/')
    if ($r.Code -ne 0) { return $null }
    return [bool]@($r.Lines | Where-Object { $_ -like '*.json' }).Count
}

# Covered: no waiting note file at the commit, and its notes.json has the next version's entry.
function Test-NotesCovered {
    param([string]$Sha, [string]$Version)
    if ((Test-NotesWaiting $Sha) -ne $false) { return $false }
    $n = Invoke-RcGit $script:Cfg.RepoFolder @('show', "${Sha}:web/public/releases/notes.json")
    if ($n.Code -ne 0) { return $false }
    try { return [bool]@((($n.Lines -join "`n") | ConvertFrom-Json -ErrorAction Stop).releases | Where-Object { [string]$_.version -ceq $Version }).Count } catch { return $false }
}

# Was this commit already frozen as this version (packetIdFor in rc-cadence.mjs)? Then it had its try.
function Test-PacketMade {
    param([string]$Sha, [string]$Version)
    $id = 'rc-' + ($Version -creplace '[^0-9a-z]+', '-') + '-' + (Get-ShortSha $Sha)
    return [bool]@(Get-ChildItem -LiteralPath (Join-Path $script:Auto.FactoryStateDir 'packets') -Directory -ErrorAction SilentlyContinue | Where-Object { $_.Name -eq $id -or $_.Name -like "$id-r*" }).Count
}

# When the newest rc packet of this version was set aside (its stop file), in unix seconds; 0 when none was. A time that cannot be read
# from the file's first word is the file's write time.
function Get-SetAsideTime {
    param([string]$Version)
    $slug = $Version -creplace '[^0-9a-z]+', '-'
    $last = [long]0
    foreach ($d in @(Get-ChildItem -LiteralPath (Join-Path $script:Auto.FactoryStateDir 'packets') -Directory -Filter "rc-$slug-*" -ErrorAction SilentlyContinue)) {
        $f = Get-Item -LiteralPath (Join-Path $d.FullName 'stop') -ErrorAction SilentlyContinue
        if (-not $f) { continue }
        $at = [datetimeoffset]::MinValue
        $word = [string](([string](Get-Content -LiteralPath $f.FullName -TotalCount 1 -ErrorAction SilentlyContinue)) -split ' ')[0]
        if (-not [datetimeoffset]::TryParse($word, [cultureinfo]::InvariantCulture, [System.Globalization.DateTimeStyles]::AssumeUniversal, [ref]$at)) { $at = [datetimeoffset]$f.LastWriteTimeUtc }
        $last = [math]::Max($last, $at.ToUnixTimeSeconds())
    }
    return $last
}

# Was the commit made at or before that time? Also true when git cannot say.
function Test-CommitNotAfter {
    param([string]$Sha, [long]$Time)
    $r = Invoke-RcGit $script:Cfg.RepoFolder @('show', '-s', '--format=%ct', $Sha)
    $made = [long]0
    if ($r.Code -ne 0 -or -not [long]::TryParse([string]($r.Lines | Select-Object -First 1), [ref]$made)) { return $true }
    return ($made -le $Time)
}

# The first covered commit of a list (newest first) that is on develop and not on master, or ''. The walk ends at a commit that
# already had a packet or was refused earlier in this run ($Refused): anything older lacks whatever fixes that refusal, so a refused commit costs one try, not one per ancestor.
function Find-CoveredCommit {
    param([string[]]$Shas, [string]$Version, [string[]]$Refused = @())
    $setAside = Get-SetAsideTime $Version
    foreach ($s in $Shas) {
        if ($Refused -contains $s -or (Test-PacketMade $s $Version)) { return '' }
        if ($setAside -and (Test-CommitNotAfter $s $setAside)) { return '' }
        if (-not (Test-NotesCovered $s $Version)) { continue }
        if ((Test-GitAncestor $s 'origin/develop') -eq $true -and (Test-GitAncestor $s 'origin/master') -eq $false) { return $s }
    }
    return ''
}

# Waits (bounded) until Step-Green offers a covered commit.
function Wait-CoveredGreen {
    param([string]$Tag, [string[]]$Refused = @())
    $end = (Get-SlotNow).AddMinutes($script:GreenWaitMinutes)
    while ((Test-ChainOpen) -and (Get-SlotNow) -lt $end) {
        $p = @{ Tag = $Tag; GSha = ''; Refused = $Refused }
        if ((Invoke-RcGit $script:Cfg.RepoFolder @('fetch', '--tags', '--force', 'origin')).Code -eq 0 -and -not (Step-Green $p) -and $p.Covered) { return $true }
        Wait-RcSeconds 60
    }
    return $false
}

# Waits (bounded) until the newest green develop commit contains $Sha (a scope roll this run just merged). Its notes may still be missing: the
# next round writes them.
function Wait-GreenWith {
    param([string]$Tag, [string]$Sha, [string[]]$Refused = @())
    $end = (Get-SlotNow).AddMinutes($script:GreenWaitMinutes)
    while ((Test-ChainOpen) -and (Get-SlotNow) -lt $end) {
        $p = @{ Tag = $Tag; GSha = ''; Refused = $Refused }
        if ((Invoke-RcGit $script:Cfg.RepoFolder @('fetch', '--tags', '--force', 'origin')).Code -eq 0 -and -not (Step-Green $p) -and (Test-GitAncestor $Sha $p.GSha) -eq $true) { return $true }
        Wait-RcSeconds 60
    }
    return $false
}

# The merge commit of a pull request, or '' when GitHub cannot say.
function Get-MergeSha {
    param([string]$Pr)
    if ($Pr -notmatch '^\d+$') { return '' }
    $r = Invoke-RcGh @('pr', 'view', $Pr, '-R', $script:Cfg.Repo, '--json', 'mergeCommit')
    if ($r.Code -ne 0) { return '' }
    try { $s = [string](($r.Lines -join "`n") | ConvertFrom-Json -ErrorAction Stop).mergeCommit.oid } catch { return '' }
    if ($s -match '^[0-9a-f]{40}$') { return $s }
    return ''
}

# The run's own checks are old by the time a notes try starts (one wait is up to 45 minutes): may it still write or merge notes? $null = yes.
function Get-NotesStop {
    param([string]$Version, [string]$Prev, [string]$G)
    if (-not (Test-ChainOpen)) { return (New-SlotResult 'skipped' "What's new notes for ${Version}: this run stopped before the next step (its time is over or automatic rc was switched off)" '' $Prev $G) }
    $no = Step-InFlight @{ Tag = $Prev; GSha = $G }
    if ($no) { return (New-SlotResult $no.Outcome "What's new notes for ${Version} wait: $($no.Reason)" '' $Prev $G) }
    return $null
}

# Release notes through a pull request (rolling rc, no AI): note files wait in docs/whatsnew/fragments, so the existing
# Prepare-WhatsNew.ps1 writes the version's entry and opens ONE pull request whatsnew/<version> into develop, and rc-roll.mjs merge-green
# merges it once develop's required checks pass. A note file that landed meanwhile starts the next try at once. The What's new gate itself
# is unchanged: the freeze waits for a green develop commit that holds the notes (Again: the same run goes on to it).
function Invoke-NotesPr {
    param([string]$Wt, [string]$Prev, [string]$G)
    $v = Get-NextRcVersion $Prev
    if (-not $v) { return (New-SlotResult 'failed' "cannot work out the next rc version after $Prev" '' $Prev $G) }
    $tries = 0; $open = $false
    while ($true) {
        $stop = Get-NotesStop $v $Prev $G
        if ($stop) { return $stop }
        $tip = [string](@((Invoke-RcGit $script:Cfg.RepoFolder @('rev-parse', 'origin/develop')).Lines) | Select-Object -Last 1)
        $m = Invoke-RcNode @('tools/release/rc-roll.mjs', 'merge-green', '--head', "whatsnew/$v", '--repo', $script:Cfg.Repo, '--wait-minutes', '45') $Wt
        $j = $null
        try { $j = (@($m.Lines | Where-Object { $_ -match '^\{' }) | Select-Object -Last 1) | ConvertFrom-Json -ErrorAction Stop } catch { $j = $null }
        if (-not $j) { return (New-SlotResult 'failed' ('release notes pull request could not be read: ' + (Format-OneLine (($m.Lines | Select-Object -Last 2) -join ' ') 200)) '' $Prev $G) }
        switch ([string]$j.state) {
            'merged' {
                $f = Invoke-RcGit $script:Cfg.RepoFolder @('fetch', '--tags', '--force', 'origin')
                if ($f.Code -ne 0) { return (New-SlotResult 'failed' ("What's new notes for $v merged (pull request #$($j.pr)); git fetch origin failed: " + (Format-OneLine ([string](@($f.Lines) | Select-Object -Last 1)) 200)) '' $Prev $G) }
                $done = New-SlotResult 'skipped' "What's new notes for $v merged (pull request #$($j.pr)); the next slot freezes at a green develop commit that holds them" '' $Prev $G
                if ((Test-NotesWaiting 'origin/develop') -ne $true) { $done.Again = $true; return $done }
                # A note file that landed after the merge leaves the merge commit itself covered: go on to that one, not to more notes.
                # Only commits newer than this merge attempt count: an older covered one had its chance (its run may never go green).
                $line = Invoke-RcGit $script:Cfg.RepoFolder @('rev-list', '--first-parent', "$tip..origin/develop")
                if ($line.Code -eq 0 -and (Find-CoveredCommit $line.Lines $v)) { $done.Again = $true; return $done }
                if ($tries -ge $script:NotesTries -or -not (Test-ChainOpen)) { $done.Reason = "What's new notes for $v merged (pull request #$($j.pr)), but more note files landed meanwhile; the next slot adds them"; return $done }
                $open = $false
            }
            'waiting' { return (New-SlotResult 'busy' "What's new notes for $v wait for develop's required checks (pull request #$($j.pr))" '' $Prev $G) }
            'none' { }
            default { return (New-SlotResult 'failed' ("What's new notes pull request for ${v}: " + (Format-OneLine ([string]$j.reason) 240)) '' $Prev $G) }
        }
        if ($open) { return (New-SlotResult 'skipped' "What's new notes for ${v}: pull request whatsnew/$v opened by Prepare-WhatsNew.ps1; merged by a later slot once develop's required checks pass" '' $Prev $G) }
        $stop = Get-NotesStop $v $Prev $G
        if ($stop) { return $stop }
        $run = Invoke-RcScript $Wt (Join-Path $Wt 'tools\release\Prepare-WhatsNew.ps1') @('-Version', $v, '-Repo', $script:Cfg.Repo)
        Save-LastOutput 'prepare notes' $run
        if ($run.Code -ne 0) { return (New-SlotResult 'failed' (Get-RunFailure 'prepare notes' $run) '' $Prev $G) }
        $tries++; $open = $true
    }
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
    # Automatic packets only: the newest green commit may hold note files nobody wrote up yet, while an older green one is complete.
    $c.Covered = $false; $c.Older = $false
    $v = if ($script:Auto -and $script:Auto.Enabled -and $script:Auto.Mode -eq 'packet' -and $script:Auto.AutoRoll) { Get-NextRcVersion $c.Tag } else { '' }
    if ($v) {
        $c.Covered = Test-NotesCovered $g $v
        if (-not $c.Covered -and (Test-NotesWaiting $g) -and (Test-GitAncestor $g 'origin/master') -eq $false) {
            $old = Find-CoveredCommit @($ok | Select-Object -Skip 1 | ForEach-Object { [string]$_.headSha }) $v $c.Refused
            if ($old) { $g = $old; $c.Covered = $true; $c.Older = $true }
        }
    }
    $c.GSha = $g
    $on = Test-GitAncestor $g 'origin/develop'
    if ($null -eq $on) { return (New-Refusal 'failed' 'git merge-base against origin/develop failed') }
    if (-not $on) { return (New-Refusal 'skipped' "green run commit $(Get-ShortSha $g) is not on origin/develop") }
}

function Step-Scope {
    param($c)
    $key = Get-ReleaseKey $c.Tag
    $next = if ($key.Rc -eq [long]::MaxValue) { 1 } else { $key.Rc + 1 }
    $dir = $script:Cfg.RepoFolder
    Write-Host 'marker/check scan skipped: no exe yet'
    $statusArgs = @('tools/release/rc-status.mjs', '--target', "$next", '--ref', $c.GSha, '--files-from-ref', $c.GSha, '--preflight', '--base-ref', $c.Tag, '--slot-at', (Get-UtcStamp))
    # Written next to the slot's log, never into the checkout (it is somebody's working copy).
    $statusFile = Join-Path $script:Cfg.StateDir 'RC-STATUS.md'
    if (-not $script:Cfg.DryRun) {
        New-Item -ItemType Directory -Force -Path $script:Cfg.StateDir | Out-Null
        $statusArgs += @('--write', $statusFile)
    }
    $r = Invoke-RcNode $statusArgs $dir
    $preflight = (@($r.Lines | Select-Object -First 10) -join "`n")
    $reportNote = if ($script:Cfg.DryRun) { "full report would be written to $statusFile (dry run)" } else { "full report: $statusFile" }
    # Exit 1 is "constraints" only when rc-status said so. A node crash (a module missing in an old checkout) also exits 1, and must not read as scope.
    if ($r.Code -eq 1 -and -not @($r.Lines | Where-Object { $_ -match '^(Blockers without a commit:|## Preflight approvals)' }).Count) {
        return (New-Refusal 'failed' ('release scope status could not judge (exit 1 without its report): ' + (Format-OneLine (($r.Lines | Select-Object -First 3) -join ' ') 300)))
    }
    if ($r.Code -eq 1) { return (Invoke-ScopeRoll $c $next (New-Refusal 'skipped' "release status constraints:`n$preflight`n$reportNote")) }
    if ($r.Code -ne 0) { return (New-Refusal 'failed' ('release scope status could not judge: ' + ($r.Lines -join ' '))) }
    $gate = Invoke-RcNode @('tools/release/check-release-scope.mjs', '--target', "$next", '--ref', $c.GSha, '--base-ref', $c.Tag) $dir
    if ($gate.Code -eq 1) { return (Invoke-ScopeRoll $c $next (New-Refusal 'skipped' ("release scope is not reconciled: $($gate.Lines -join ' ')`n$preflight`n$reportNote"))) }
    if ($gate.Code -ne 0) { return (New-Refusal 'failed' ('release scope check could not judge: ' + ($gate.Lines -join ' '))) }
    # The promotion's own requirements chain, read at the same commit. It used to be asked only after the notes pull request (over an hour in),
    # and a tagged item outside the scope then failed the slot instead of being carried forward like every other scope gap (rc.99, 23 Dec 2026).
    $chain = Invoke-RcNode @('tools/requirements/check.mjs', '--rc', "$next", '--ref', $c.GSha, '--files-from-ref', $c.GSha, '--only', 'S0,S1,S2,S4,S7') $dir
    if ($chain.Code -eq 0) { return }
    # Exit 1 is "broken" only with the checker's own verdict line: a node crash also exits 1.
    if ($chain.Code -ne 1 -or -not @($chain.Lines | Where-Object { $_ -match 'scope check FAILED' }).Count) { return (New-Refusal 'failed' ('requirements chain could not judge: ' + (Format-OneLine (($chain.Lines | Select-Object -First 3) -join ' ') 300))) }
    $broken = @($chain.Lines | Where-Object { $_ -match '^S\d+ ' })
    return (Invoke-ScopeRoll $c $next (New-Refusal 'failed' ("requirements chain is broken for rc.${next}: $($broken.Count) problem(s): " + (Format-OneLine (($broken | Select-Object -First 3) -join '; ') 400))))
}

# Rolling scope (owner standing policy, 20 Dec 2026, cmsg_01VVUHoHEyyvssnDwyqE3iAcXGq5JjWTvBHaZh9UN3JqNT): when the scope gates refuse rc.N
# and automatic rc is on, tools/release/rc-roll.mjs carries every unfinished non-blocker item forward to rc.(N+1) through ONE pull request
# into develop that develop's required checks judge; it merges it when they pass (bounded wait). The gates are never weakened: the same run
# (or the next slot, when its time is over) reads them all again at a green develop commit that contains the roll (Contains). Designated blockers (Blocker: true) are never moved and still hold.
function Save-RollCrash {
    param([long]$Next, [int]$Try, $Run)
    try {
        $f = Join-Path $script:Cfg.StateDir 'roll-crash.txt'
        New-Item -ItemType Directory -Force -Path $script:Cfg.StateDir | Out-Null
        $text = @("$(Get-UtcStamp) rc-roll.mjs ensure --target $Next, run $Try, exit $($Run.Code)") + @(Protect-Text (@($Run.Lines | Select-Object -Last 400) -join "`n"))   # as one text: a private key spans lines
        if ($Try -eq 1) { Set-Content -LiteralPath $f -Value $text -Encoding utf8 } else { Add-Content -LiteralPath $f -Value $text -Encoding utf8 }
    } catch { }
}

function Invoke-ScopeRoll {
    param($c, [long]$Next, $Refusal)
    $auto = $script:Auto
    if (-not $auto -or -not $auto.Enabled -or -not $auto.AutoRoll) { return $Refusal }
    if ($c.Older) { return $Refusal }   # a roll merged now can never reach an older commit: this run goes on with the newest one
    # Never roll while a release is in flight (open promote/* pull request, held release lock) or when nothing a release would carry changed:
    # the later checks of the slot say so first.
    foreach ($first in @({ param($x) Step-InFlight $x }, { param($x) Step-Product $x })) {
        $no = @(& $first $c) | Where-Object { $_ -and $_.PSObject.Properties['Outcome'] } | Select-Object -First 1
        if ($no) { return $no }
    }
    if ($script:Cfg.DryRun) { return (New-Refusal $Refusal.Outcome ("$($Refusal.Reason)`n(automatic rc is on: a real slot carries the unfinished items forward with tools/release/rc-roll.mjs ensure --target $Next)")) }
    # A crash (no answer at all) is run once more: ensure looks for its own open pull request first, so a second run never opens another one.
    # What the crash printed is kept (last 400 lines) in roll-crash.txt (BL-1304): the log line below only has room for the end of it.
    $j = $null
    foreach ($try in 1, 2) {
        $r = Invoke-RcNode @('tools/release/rc-roll.mjs', 'ensure', '--target', "$Next", '--repo', $script:Cfg.Repo, '--wait-minutes', '30') $script:Cfg.RepoFolder
        try { $j = (@($r.Lines | Where-Object { $_ -match '^\{' }) | Select-Object -Last 1) | ConvertFrom-Json -ErrorAction Stop } catch { $j = $null }
        if ($j -and $j.state) { break }
        Save-RollCrash $Next $try $r
    }
    if (-not $j -or -not $j.state) { return (New-Refusal 'failed' ('rolling scope could not run (tools/release/rc-roll.mjs ensure; tried twice, its output is in roll-crash.txt): ' + (Format-OneLine (($r.Lines | Select-Object -Last 3) -join ' ') 300) + "`n$($Refusal.Reason)")) }
    $pr = if ($j.PSObject.Properties['pr'] -and $j.pr) { " #$($j.pr)" } else { '' }
    $moved = if ($j.PSObject.Properties['moves']) { [int]$j.moves } else { 0 }
    switch ([string]$j.state) {
        'merged' {
            $no = New-Refusal 'skipped' "release scope rolled forward: pull request$pr merged ($moved item(s) carried to rc.$($Next + 1)); a green develop commit that contains it comes next`n$($Refusal.Reason)"
            $no | Add-Member -NotePropertyName Contains -NotePropertyValue (Get-MergeSha ([string]$j.pr))
            return $no
        }
        'opened' { return (New-Refusal 'skipped' "release scope roll: pull request$pr opened ($moved item(s) to rc.$($Next + 1)); merged by the next slot once develop's required checks pass`n$($Refusal.Reason)") }
        'waiting' { return (New-Refusal 'busy' "release scope roll: pull request$pr waits for develop's required checks ($(Format-OneLine ([string]$j.reason) 120))`n$($Refusal.Reason)") }
        'clean' {
            $tip = [string]$j.tip
            if ($tip -and $tip -ne $c.GSha) {
                $no = New-Refusal 'skipped' "release scope is already rolled on develop $(Get-ShortSha $tip); waiting for a green develop run that contains it (newest green: $(Get-ShortSha $c.GSha))`n$($Refusal.Reason)"
                $no | Add-Member -NotePropertyName Contains -NotePropertyValue $tip
                return $no
            }
            return $Refusal
        }
        'blocked' { return (New-Refusal 'skipped' ("designated release blockers hold rc.${Next}: " + (Format-OneLine ([string]$j.reason) 300) + "`n$($Refusal.Reason)")) }
        default { return (New-Refusal 'failed' ("rolling scope $($j.state): " + (Format-OneLine ([string]$j.reason) 300) + "`n$($Refusal.Reason)")) }
    }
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
    # Release only: any held lock is a skip, also one that lets merges through, else one extra rc could be cut (BL-744).
    $no = Get-LockRefusal (Invoke-RcGh @('api', "repos/$($script:Cfg.Repo)/contents/lock.json?ref=release-lock")) -AnyHeld
    if ($no) { return $no }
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
        if ((Invoke-RcGit $wt @('sparse-checkout', 'disable')).Code -ne 0) { return 'git sparse-checkout disable failed' }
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
    # A pre-flight table ends with "see table above": name the failing check rows instead, so the status says what failed.
    $rows = @($Run.Tail | Where-Object { $_ -match '^\S.*\|\s*FAIL\s*\|' } | Select-Object -First 3)
    if ($rows.Count) { $why = Format-OneLine (($rows | ForEach-Object { ($_ -replace '\s*\|\s*', ': ' -replace ': FAIL: ', ' failed: ') }) -join ' ; ') 300 }
    # Completeness questions span several lines when a test's own output is quoted, so the last line names no item: list the questions instead.
    $asked = @($Run.Tail | Where-Object { $_ -match '^\s*\d+\. .+ \[R\d+:' } | Select-Object -First 3)
    if ($asked.Count) { $why = 'completeness check: ' + (($asked | ForEach-Object { Format-OneLine ($_ -replace '\s+', ' ').Trim() 240 }) -join ' | ') }
    return "${Name}: $why"
}

function Invoke-SlotAct {
    param([hashtable]$Ctx)
    $prev = [string]$Ctx.Tag; $g = [string]$Ctx.GSha
    $fail = { param($why) New-SlotResult 'failed' $why '' $prev $g }
    $wt = $script:Cfg.WorkTree
    try {
        $preflightPath = Join-Path $wt 'tools\release\Preflight-Release.ps1'
        if (Test-Path -LiteralPath $preflightPath -PathType Leaf) {
            $pfRun = Invoke-RcScript $wt $preflightPath @('-Ref', $g, '-Repo', $script:Cfg.Repo)
            Save-LastOutput 'preflight' $pfRun
            # Only the What's new notes missing: Promote-Develop.ps1 below refuses that itself, and it is recorded as a skip.
            $noNotesOnly = $pfRun.Code -eq $script:PromoteNoNotesExit -and -not $Ctx.ReleaseOnly
            if ($pfRun.Code -ne 0 -and -not $noNotesOnly) { return (& $fail (Get-RunFailure 'preflight' $pfRun)) }
        }
        if (-not $Ctx.ReleaseOnly) {
            $dev = Get-RefSha 'origin/develop'
            if (-not $dev) { return (& $fail 'origin/develop cannot be read') }
            $why = Update-WorkTree $dev
            if ($why) { return (& $fail $why) }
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
# A repeat of the previous slot's outcome and reason (failed or skipped) does not add a line: the previous line is replaced by
# "<time> <outcome> unchanged since <first time>, N slots (stuck <duration>): <reason>", so a stuck packet is one line, not one per slot.
function Format-Stuck {
    param([datetime]$Since, [datetime]$Now = [datetime]::UtcNow)
    $d = $Now - $Since; if ($d.TotalMinutes -lt 1) { return '0m' }
    if ($d.TotalHours -lt 1) { return ('{0}m' -f [int]$d.TotalMinutes) }
    if ($d.TotalDays -lt 1) { return ('{0}h {1}m' -f [int][math]::Floor($d.TotalHours), $d.Minutes) }
    return ('{0}d {1}h' -f [int][math]::Floor($d.TotalDays), $d.Hours)
}
# The streak this result continues: same outcome (failed or skipped) and same reason as the status.json the previous slot wrote.
function Get-SlotStreak {
    param([string]$Dir, $Result)
    $now = Get-UtcStamp
    $fresh = [pscustomobject]@{ Since = $now; Repeats = 1 }
    if ([string]$Result.Outcome -notin 'failed', 'skipped') { return $fresh }
    try {
        $f = Join-Path $Dir 'status.json'
        if (-not (Test-Path -LiteralPath $f -PathType Leaf)) { return $fresh }
        $raw = Get-Content -LiteralPath $f -Raw -ErrorAction Stop
        $old = $raw | ConvertFrom-Json -ErrorAction Stop
        if ([string]$old.outcome -ne [string]$Result.Outcome -or [string]$old.reason -ne (Protect-Text ([string]$Result.Reason))) { return $fresh }
        # The times are read as text (ConvertFrom-Json would turn them into local dates).
        $since = if ($raw -match '"since":\s*"([^"]+)"') { $Matches[1] } elseif ($raw -match '"at":\s*"([^"]+)"') { $Matches[1] } else { $now }
        $n = if ($old.PSObject.Properties['repeats'] -and $old.repeats) { [int]$old.repeats } else { 1 }
        return [pscustomobject]@{ Since = $since; Repeats = $n + 1 }
    } catch { return $fresh }
}

function Add-SlotLog {
    param([string]$Dir, [string]$Outcome, [string]$Reason, [string]$Since = '', [int]$Repeats = 1)
    try {
        New-Item -ItemType Directory -Force -Path $Dir | Out-Null
        $f = Join-Path $Dir 'rc-slot.log'
        if ($Repeats -gt 1 -and $Since -and (Test-Path -LiteralPath $f -PathType Leaf)) {
            $all = @(Get-Content -LiteralPath $f)
            # Only the previous slot's own line is replaced (the same outcome and reason); anything else stays and the repeat is a new line.
            if ($all.Count -and $all[-1] -match (' {0} (?:unchanged since .*?: )?{1}$' -f [regex]::Escape($Outcome), [regex]::Escape((Protect-Text $Reason)))) {
                $stuck = try { Format-Stuck ([datetime]::Parse($Since, [Globalization.CultureInfo]::InvariantCulture, [Globalization.DateTimeStyles]::AdjustToUniversal)) } catch { '?' }
                $line = '{0} {1} unchanged since {2}, {3} slots (stuck {4}): {5}' -f (Get-UtcStamp), $Outcome, $Since, $Repeats, $stuck, (Protect-Text $Reason)
                $keep = if ($all.Count -gt 1) { $all[0..($all.Count - 2)] } else { @() }
                Set-Content -LiteralPath $f -Value (@($keep) + $line) -Encoding utf8
                return
            }
        }
        Add-Content -LiteralPath $f -Value ('{0} {1} {2}' -f (Get-UtcStamp), $Outcome, (Protect-Text $Reason)) -Encoding utf8
        $all = @(Get-Content -LiteralPath $f)
        if ($all.Count -gt $script:LogKeep) { Set-Content -LiteralPath $f -Value $all[($all.Count - $script:LogKeep)..($all.Count - 1)] -Encoding utf8 }
    } catch { }
}

function Write-SlotStatus {
    param([string]$Dir, $Result, [string]$Since = '', [int]$Repeats = 1)
    New-Item -ItemType Directory -Force -Path $Dir | Out-Null
    $s = [ordered]@{
        at = (Get-UtcStamp); outcome = [string]$Result.Outcome; reason = (Protect-Text ([string]$Result.Reason))
        rc = [string]$Result.Rc; previous = [string]$Result.Previous; gSha = [string]$Result.GSha; carries = @($Result.Carries)
    }
    if ($Repeats -gt 1 -and $Since) { $s['since'] = $Since; $s['repeats'] = $Repeats; $st = '?'; try { $st = Format-Stuck ([datetime]::Parse($Since, [Globalization.CultureInfo]::InvariantCulture, [Globalization.DateTimeStyles]::AdjustToUniversal)) } catch { }; $s['stuck'] = $st }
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

function Get-GoText {
    param($Ctx)
    if ($Ctx.ReleaseOnly) { return "release an rc only (master already has $(Get-ShortSha $Ctx.GSha), the newest tag $($Ctx.Tag) does not)" }
    return "promote up to $(Get-ShortSha $Ctx.GSha) and release an rc (last tag $($Ctx.Tag))"
}

# Returns the exit code. Steps, Act and AfterRelease can be injected (tests).
function Invoke-SlotRun {
    param([hashtable]$Cfg, [scriptblock[]]$Steps = $null, [scriptblock]$Act = $null, [scriptblock]$AfterRelease = $null)
    $script:Cfg = $Cfg
    if (-not $Steps) { $Steps = Get-SlotSteps }
    # The act phase is chosen by rc-auto.json (BL-1214) unless a test injects one. OFF unless the file enables it.
    $auto = $null
    if (-not $Act) {
        $auto = Get-AutoConfig $Cfg.StateDir
        if (-not $auto.Enabled) { $Act = { param($c) New-SlotResult 'off' "would $(Get-GoText $c); automatic rc is off ($($auto.Why))" '' $c.Tag $c.GSha } }
        elseif ($auto.Mode -eq 'packet') { $Act = { param($c) Invoke-SlotHandOff $c $auto } }
        else { $Act = { param($c) Invoke-SlotAct $c } }
    }
    if (-not $AfterRelease) { $AfterRelease = { Invoke-PostReleaseHousekeeping } }
    $script:Auto = $auto
    $ctx = @{ Tag = ''; GSha = ''; Lock = $null; ReleaseOnly = $false; Refused = @() }
    $script:ChainEnd = (Get-SlotNow).AddMinutes($script:ChainMinutes)
    try {
        for ($round = 1; ; $round++) {
            try {
                $d = Get-SlotDecision -Steps $Steps -Ctx $ctx
                if ($d.Go -and $Cfg.DryRun) {
                    $how = if (-not $auto) { '' } elseif (-not $auto.Enabled) { " (automatic rc is off: $($auto.Why))" } elseif ($auto.Mode -eq 'packet') { ' (as a factory packet: snapshot, promote, release, verify)' } else { ' (inline)' }
                    $res = New-SlotResult 'go' "would $(Get-GoText $ctx)$how" '' $ctx.Tag $ctx.GSha
                } elseif ($d.Go) {
                    # A killed run leaves this trace; the final status overwrites it. Nothing runs while automation is off, so nothing to trace.
                    if (-not $auto -or $auto.Enabled) { Write-SlotStatus -Dir $Cfg.StateDir -Result (New-SlotResult 'running' "started $(Get-UtcStamp)" '' $ctx.Tag $ctx.GSha) }
                    $res = @(& $Act $ctx) | Select-Object -Last 1
                } else {
                    $res = New-SlotResult $d.Outcome $d.Reason '' $ctx.Tag $ctx.GSha
                    $res.Contains = $d.Contains
                }
            } catch {
                $res = New-SlotResult 'failed' ('error: ' + $_.Exception.Message) '' $ctx.Tag $ctx.GSha
            }
            # Go on in the same run, with every check from the start: with the newest green commit when the older covered one was refused, or
            # with the commit that now holds the merged notes or the merged scope roll. Anything else ends the run; the next one resumes from what is on GitHub.
            if ($round -ge $script:RoundLimit) { break }
            $refused = $ctx.Older -and $res.Outcome -in 'skipped', 'failed'
            if (-not $refused) {
                $rolled = if ($res.PSObject.Properties['Contains']) { [string]$res.Contains } else { '' }
                if ($Cfg.DryRun -or -not ($rolled -or ($res.PSObject.Properties['Again'] -and $res.Again))) { break }
                # The commit just judged lacks the roll: as an older covered commit it must not be offered again, or the wait never sees the roll.
                if ($rolled) { $ctx.Refused = @($ctx.Refused) + $ctx.GSha; if (-not (Wait-GreenWith $ctx.Tag $rolled $ctx.Refused)) { break } }
                elseif (-not (Wait-CoveredGreen $ctx.Tag $ctx.Refused)) { break }
            }
            if ($auto -and -not (Get-AutoConfig $Cfg.StateDir).Enabled) { break }
            if (-not $Cfg.DryRun) { Add-SlotLog -Dir $Cfg.StateDir -Outcome $res.Outcome -Reason $res.Reason }
            $no = @($ctx.Refused) + $(if ($refused) { $ctx.GSha })
            $ctx = @{ Tag = ''; GSha = ''; Lock = $ctx.Lock; ReleaseOnly = $false; Refused = $no }
        }
        if ($Cfg.DryRun) {
            Write-Host "rc slot dry run: $($res.Outcome): $(Protect-Text $res.Reason)"
            if ($auto) { Write-Host ('automatic rc: ' + $(if ($auto.Enabled) { "on, mode $($auto.Mode) ($($auto.File))" } else { "off ($($auto.Why))" })) }
            return $(if ($res.Outcome -eq 'failed') { 1 } else { 0 })
        }
        $streak = Get-SlotStreak -Dir $Cfg.StateDir -Result $res
        try { Add-SlotLog -Dir $Cfg.StateDir -Outcome $res.Outcome -Reason $res.Reason -Since $streak.Since -Repeats $streak.Repeats; Write-SlotStatus -Dir $Cfg.StateDir -Result $res -Since $streak.Since -Repeats $streak.Repeats } catch { }
        if ($res.Outcome -eq 'released') { try { & $AfterRelease } catch { } }
        if ($res.Outcome -in 'released', 'failed', 'frozen') {
            $same = if ($streak.Repeats -gt 1) { "unchanged since $($streak.Since), $($streak.Repeats) slots (stuck $(Format-Stuck ([datetime]::Parse($streak.Since, [Globalization.CultureInfo]::InvariantCulture, [Globalization.DateTimeStyles]::AdjustToUniversal)))): " } else { '' }
            Write-Host "rc slot: $($res.Outcome): $same$(Format-OneLine $res.Reason 300)"
        }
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
    return ($m -replace 'Housekeeping\.ps1', 'Invoke-RcSlot.ps1' -replace '%LOCALAPPDATA%\\Unravis\\maint', '%LOCALAPPDATA%\Unravis\rcslot' -replace 'hourly task', '2-hourly task')
}

# A repository folder without the release tooling (an old or stale checkout) would make every later slot fail at its first node step.
function Get-RcRepoRefusal {
    param([string]$RepoFolder)
    foreach ($tool in 'tools/release/rc-status.mjs', 'tools/release/rc-cadence.mjs') {
        if (-not (Test-Path -LiteralPath (Join-Path $RepoFolder $tool) -PathType Leaf)) {
            return "$RepoFolder has no $tool, so the slot could not run from it. Nothing was changed. Run -Install with -RepoFolder set to an up-to-date checkout (the factory runtime: %LOCALAPPDATA%\Unravis\factory\runtime)."
        }
    }
    return $null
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
    $trigger = New-ScheduledTaskTrigger -Once -At (Get-Date).AddMinutes(5) -RepetitionInterval (New-TimeSpan -Hours 2) -RepetitionDuration (New-TimeSpan -Days 3650)
    # StartWhenAvailable: after sleep one catch-up slot runs, never two. Interactive logon: the user's gh and Proton Pass sessions are needed.
    $settings = New-ScheduledTaskSettingsSet -StartWhenAvailable -ExecutionTimeLimit (New-TimeSpan -Hours 6) -MultipleInstances IgnoreNew -Hidden
    $principal = New-ScheduledTaskPrincipal -UserId ([Security.Principal.WindowsIdentity]::GetCurrent().Name) -LogonType Interactive -RunLevel Limited
    Register-ScheduledTask -TaskName $script:RcTask -Action $action -Trigger $trigger -Settings $settings -Principal $principal -Force | Out-Null
    Write-Host "registered '$($script:RcTask)' (every 2 hours, user level), script copied to $StateDir, repository $RepoFolder"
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
            if (-not $refusal) { $refusal = Get-RcRepoRefusal $folder }
            if ($refusal) { Write-Host $refusal; exit 1 }
            Register-RcSlotTask -RepoFolder $folder -StateDir $state
            exit 0
        }
        $env:GIT_TERMINAL_PROMPT = '0'; $env:GH_PROMPT_DISABLED = '1'
        $autoCfg = Get-AutoConfig $state
        $factory = if ($autoCfg.FactoryStateDir) { $autoCfg.FactoryStateDir } else { Get-FactoryStateDir }
        $code = Invoke-SlotRun -Cfg @{ Repo = $Repo; RepoFolder = $folder; WorkTree = $WorkTree; NodeDir = $NodeDir; StateDir = $state; Requester = $Requester; DryRun = [bool]$DryRun; FactoryStateDir = $factory }
        exit ([int]($code | Select-Object -Last 1))
    } catch {
        Write-Host "error: $(Format-OneLine $_.Exception.Message 300)"
        exit 1
    }
}
