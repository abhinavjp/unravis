#Requires -Version 7.2
<#
.SYNOPSIS  Tests Invoke-RcSlot.ps1 with fake data only: no network, no gh, no git against a real repository. Everything outside the process is replaced
           by small fakes; files go to a throwaway folder under %TEMP%. Prints PASS or FAIL per case, exit 1 on any failure.
#>
$ErrorActionPreference = 'Stop'
$here = Split-Path -Parent $MyInvocation.MyCommand.Path
$script:RcSlotPath = Join-Path $here 'Invoke-RcSlot.ps1'
. $script:RcSlotPath

$fail = 0
function Check { param([bool]$Cond, [string]$Name) if ($Cond) { Write-Host "PASS  $Name" } else { Write-Host "FAIL  $Name"; $script:fail++ } }
function Same { param($A, $B, [string]$Name) $ok = ($A -ceq $B); Check $ok $Name; if (-not $ok) { Write-Host "      got '$A', want '$B'" } }

$base = Join-Path ([IO.Path]::GetTempPath()) ('rcslot-test-' + [guid]::NewGuid().ToString('N').Substring(0, 8))
$sha = 'a' * 40
$sha2 = 'b' * 40
function New-StateDir { $d = Join-Path $base ([guid]::NewGuid().ToString('N').Substring(0, 6)); return $d }
function New-LockApi {
    param([string]$Json, [int]$Code = 0)
    $c = [Convert]::ToBase64String([Text.Encoding]::UTF8.GetBytes($Json))
    return [pscustomobject]@{ Code = $Code; Lines = @((@{ content = $c; sha = 'x' } | ConvertTo-Json -Compress)) }
}
function Ok { param([string[]]$Lines = @()) return [pscustomobject]@{ Code = 0; Lines = $Lines } }
function Bad { param([string[]]$Lines = @('boom'), [int]$Code = 1) return [pscustomobject]@{ Code = $Code; Lines = $Lines } }

try {
    New-Item -ItemType Directory -Force -Path $base | Out-Null

    # ---- product vs docs/test paths
    foreach ($p in 'internal/a/b.go', 'cmd/homestretch/main.go', 'web/src/App.svelte', 'web/src/lib/a.ts', 'tools/release/Release.ps1', 'tools/release/promote-dist.mjs',
                   'go.mod', 'go.sum', 'main.go', 'internal/my pkg/file name.go', 'internal\a.go', '"internal/q r.go"') {
        Check (Test-ProductPath $p) "product: $p"
    }
    foreach ($p in 'internal/a/b_test.go', 'web/src/a.test.ts', 'web/src/a.spec.ts', 'web/src/a.test.js', 'internal/x/testdata/f.go', 'internal/x/tests/f.go',
                   'web/src/__tests__/a.ts', 'tools/release/Test-Release.ps1', 'tools/release/Test-NoUpx.Tests.ps1', 'docs/ci/RC-CADENCE.md', 'internal/x/README.md',
                   'web/src/readme.md', 'tools/release/README.md', 'internal/my pkg/a b_test.go', 'docs/my notes.md', 'docs/a.go', '.github/workflows/ci.yml',
                   'web/package.json', 'tools/ci/x.mjs', 'go.work', '') {
        Check (-not (Test-ProductPath $p)) "not product: '$p'"
    }
    Check (@(Get-ProductPaths @('internal/old.go', 'docs/new.md')).Count -eq 1) 'rename out of a product folder still counts (old path is listed)'
    Check (@(Get-ProductPaths @('docs/a.md', 'docs/b.md')).Count -eq 0) 'rename inside docs is not a product change'
    Check (@(Get-ProductPaths @('docs/a.md', 'internal/my pkg/x y.go')).Count -eq 1) 'mixed list with a space in a path: one product path'
    Check (@(Get-ProductPaths @()).Count -eq 0) 'empty diff has no product path'

    # ---- release tag ordering (SemVer: version first, stable above its rcs, rcs by number)
    Same (Get-LastReleaseTag @('v0.1.0-rc.9', 'v0.1.0-rc.10', 'v0.1.0-rc.2')) 'v0.1.0-rc.10' 'rc.9 < rc.10'
    Same (Get-LastReleaseTag @('v0.1.0-rc.66', 'v0.1.1-rc.1')) 'v0.1.1-rc.1' 'v0.1.0-rc.66 < v0.1.1-rc.1 (numbering restarts after a stable)'
    Same (Get-LastReleaseTag @('v0.1.1-rc.1', 'v0.1.0-rc.66')) 'v0.1.1-rc.1' 'order of the input does not matter'
    Same (Get-LastReleaseTag @('v0.1.0-rc.99', 'v0.1.0')) 'v0.1.0' 'stable v0.1.0 > v0.1.0-rc.99'
    Same (Get-LastReleaseTag @('v0.1.0', 'v0.1.1-rc.1', 'v0.1.0-rc.5')) 'v0.1.1-rc.1' 'rc of the next version is above the stable'
    Same (Get-LastReleaseTag @('v0.9.0', 'v0.10.0')) 'v0.10.0' 'versions compare numerically'
    Same (Get-LastReleaseTag @('v0.1.0-beta.1', 'junk', 'v0.1.0-rc.x', 'v0.1.0-rc.5-extra', 'v0.1.0-rc.3 ', 'x0.1.0')) 'v0.1.0-rc.3' 'garbage is ignored, whitespace trimmed'
    Check ($null -eq (Get-LastReleaseTag @('x', 'v1.0', 'v1.0.0-beta.1'))) 'no release tag gives $null'
    Check ($null -eq (Get-LastReleaseTag @())) 'empty tag list gives $null'
    Check ((Test-RcNewer 'v0.1.0-rc.10' 'v0.1.0-rc.9') -and -not (Test-RcNewer 'v0.1.0-rc.9' 'v0.1.0-rc.10') -and -not (Test-RcNewer 'v0.1.0-rc.9' 'v0.1.0-rc.9')) 'Test-RcNewer compares numbers, not text'
    Check ((Test-RcNewer 'v0.1.1-rc.1' 'v0.1.0-rc.66') -and -not (Test-RcNewer 'v0.1.0-rc.66' 'v0.1.1-rc.1') -and -not (Test-RcNewer 'v0.1.0-rc.99' 'v0.1.0')) 'Test-RcNewer: version first, an rc is not newer than its stable'
    Check ((Test-RcTag 'v0.1.1-rc.1') -and -not (Test-RcTag 'v0.1.1') -and -not (Test-RcTag 'v0.1.1-rc.x')) 'Test-RcTag: only rc tags'

    # ---- decision: order, first "no" wins, later steps never run
    $calls = [Collections.Generic.List[string]]::new()
    function New-FakeSteps { param([int]$FailAt = 0, [int[]]$AlsoFail = @())
        $steps = @()
        foreach ($i in 1..7) {
            $n = $i; $f = ($i -eq $FailAt) -or ($AlsoFail -contains $i)
            $steps += { param($c) $calls.Add("s$n"); if ($f) { return (New-Refusal 'skipped' "reason $n") } }.GetNewClosure()
        }
        return $steps
    }
    foreach ($i in 1..7) {
        $calls.Clear()
        $d = Get-SlotDecision -Steps (New-FakeSteps -FailAt $i) -Ctx @{}
        Check ((-not $d.Go) -and $d.Reason -eq "reason $i" -and $calls.Count -eq $i) "decision: step $i says no with its own reason and later steps do not run"
    }
    $calls.Clear(); $d = Get-SlotDecision -Steps (New-FakeSteps -FailAt 3 -AlsoFail 2, 5) -Ctx @{}
    Check ($d.Reason -eq 'reason 2') 'decision: with several "no" the first one wins'
    $d = Get-SlotDecision -Steps (New-FakeSteps) -Ctx @{}
    Check ($d.Go -and $calls.Count -ge 7) 'decision: all seven yes gives go'
    Check ((Get-SlotSteps).Count -eq 9) 'the real decision has nine steps (BL-1214 added the open rc packet check)'

    # ---- BL-1214: rc-auto.json (automation OFF unless it says so) and open rc packets
    function Write-Auto { param([string]$Dir, [string]$Text) New-Item -ItemType Directory -Force -Path $Dir | Out-Null; Set-Content -LiteralPath (Join-Path $Dir 'rc-auto.json') -Value $Text -Encoding utf8 }
    $ad = New-StateDir
    Check (-not (Get-AutoConfig $ad).Enabled -and (Get-AutoConfig $ad).Why -match 'does not exist') 'auto: no rc-auto.json is OFF'
    Write-Auto $ad '{ not json'
    Check (-not (Get-AutoConfig $ad).Enabled -and (Get-AutoConfig $ad).Why -match 'not readable') 'auto: unreadable rc-auto.json is OFF'
    foreach ($t in '{"enabled":"true"}', '{"enabled":1}', '{"enabled":false}', '{}', 'null', '{"enabled":true,"mode":"yolo"}') {
        Write-Auto $ad $t
        Check (-not (Get-AutoConfig $ad).Enabled) "auto: $t is OFF"
    }
    Write-Auto $ad '{"enabled":true}'
    $a = Get-AutoConfig $ad
    Check ($a.Enabled -and $a.Mode -eq 'packet' -and $a.WorkRoot -eq 'D:\Scratch\rc-cadence') 'auto: {"enabled":true} is ON in packet mode with the default work root'
    Write-Auto $ad '{"enabled":true,"mode":"inline","factoryStateDir":"X:\\f","workRoot":"X:\\w"}'
    $a = Get-AutoConfig $ad
    Check ($a.Enabled -and $a.Mode -eq 'inline' -and $a.FactoryStateDir -eq 'X:\f' -and $a.WorkRoot -eq 'X:\w') 'auto: inline mode and folders are read'
    Check (-not $a.AutoRoll) 'auto: rolling scope is OFF unless rc-auto.json also says "autoRoll": true'
    Write-Auto $ad '{"enabled":true,"autoRoll":true}'
    Check ((Get-AutoConfig $ad).Enabled -and (Get-AutoConfig $ad).AutoRoll) 'auto: "autoRoll": true turns the scope roll on'
    foreach ($t in '{"enabled":true,"autoRoll":false}', '{"enabled":true,"autoRoll":"yes"}', '{"enabled":false,"autoRoll":true}') { Write-Auto $ad $t; Check (-not (Get-AutoConfig $ad).AutoRoll) "auto: $t has no scope roll" }

    function New-RcPacket {
        param([string]$Packets, [string]$Id, [hashtable]$Steps, [string]$CompletedAt = '', [switch]$Stop, [switch]$NoCadence)
        $d = Join-Path $Packets $Id; New-Item -ItemType Directory -Force -Path $d | Out-Null
        $p = @{ schema = 1; id = $Id; cwd = 'C:\x'; steps = @(@{ name = 'snapshot' }, @{ name = 'promote' }, @{ name = 'release' }, @{ name = 'verify' }) }
        if (-not $NoCadence) { $p.rcCadence = @{ version = '0.1.0-rc.97'; sha = $sha } }
        $p | ConvertTo-Json -Depth 5 | Set-Content -LiteralPath (Join-Path $d 'packet.json') -Encoding utf8
        $g = @{ schema = 1; id = $Id; steps = $Steps; history = @() }
        if ($CompletedAt) { $g.completedAt = $CompletedAt }
        $g | ConvertTo-Json -Depth 5 | Set-Content -LiteralPath (Join-Path $d 'progress.json') -Encoding utf8
        if ($Stop) { Set-Content -LiteralPath (Join-Path $d 'stop') -Value 'owner' }
    }
    $fs = New-StateDir; $pk = Join-Path $fs 'packets'
    function Cadence-Refusal { $script:Cfg = @{ FactoryStateDir = $fs }; return (Step-Cadence @{}) }
    Check ($null -eq (Cadence-Refusal)) 'cadence: no packets folder, no refusal'
    New-RcPacket $pk 'rc-0-1-0-rc-96-aaaaaaa' @{ snapshot = @{ status = 'done' }; promote = @{ status = 'done' }; release = @{ status = 'done' }; verify = @{ status = 'done' } } -CompletedAt '2026-12-19T10:00:00Z'
    New-RcPacket $pk 'rc-0-1-0-rc-95-bbbbbbb' @{ snapshot = @{ status = 'done' }; promote = @{ status = 'escalated'; reason = 'x' } } -Stop
    New-RcPacket $pk 'bl1212-other' @{ a = @{ status = 'escalated' } }
    New-RcPacket $pk 'rc-not-cadence' @{ snapshot = @{ status = 'running' } } -NoCadence
    Check ($null -eq (Cadence-Refusal)) 'cadence: completed, owner-stopped, non-rc and non-cadence packets do not block'
    New-RcPacket $pk 'rc-0-1-0-rc-97-ccccccc' @{ snapshot = @{ status = 'done' }; promote = @{ status = 'running' } }
    $r = Cadence-Refusal
    Check ($r.Outcome -eq 'busy' -and $r.Reason -match 'rc-0-1-0-rc-97-ccccccc' -and $r.Reason -match 'promote \(running\)') 'cadence: an rc packet in progress makes the slot busy (one release at a time)'
    New-RcPacket $pk 'rc-0-1-0-rc-97-ccccccc' @{ snapshot = @{ status = 'done' }; promote = @{ status = 'done' }; release = @{ status = 'escalated'; reason = "step release failed 2 time(s); last: exit code 1`nsecond line" } }
    $r = Cadence-Refusal
    Check ($r.Outcome -eq 'failed' -and $r.Reason -match 'needs a person at step release' -and $r.Reason -notmatch "`n" -and $r.Reason -match 'packet.mjs status') 'cadence: an escalated rc packet stops the slot as failed (no retry, no newer packet) and names the command'
    # A packet the factory superseded after a declared pre-change refusal (packets.mjs refuse) is finished: it must not block, nor ask for a person.
    $fs2 = New-StateDir; $pk2 = Join-Path $fs2 'packets'
    New-RcPacket $pk2 'rc-0-1-0-rc-98-ddddddd' @{ snapshot = @{ status = 'done' }; promote = @{ status = 'refused'; reason = 'promote refused (exit 7)' } }
    $sp = Join-Path $pk2 'rc-0-1-0-rc-98-ddddddd\progress.json'
    $g2 = Get-Content -LiteralPath $sp -Raw | ConvertFrom-Json -AsHashtable; $g2.supersededAt = '2026-12-21T22:00:00Z'; $g2.superseded = @{ by = 'factory'; step = 'promote'; exitCode = 7 }
    $g2 | ConvertTo-Json -Depth 6 | Set-Content -LiteralPath $sp -Encoding utf8
    $script:Cfg = @{ FactoryStateDir = $fs2 }
    Check ($null -eq (Step-Cadence @{}) -and @(Get-OpenRcPackets $pk2).Count -eq 0) 'cadence: a superseded rc packet is not open and does not need a person (the slot can freeze a newer one)'
    New-RcPacket $pk2 'rc-0-1-0-rc-98-eeeeeee' @{ snapshot = @{ status = 'done' }; promote = @{ status = 'escalated'; reason = 'refused 3 times' } }
    Check ((Step-Cadence @{}).Outcome -eq 'failed') 'cadence: the packet that reached the bound still needs a person'
    $script:Cfg = @{}; Check ($null -eq (Step-Cadence @{})) 'cadence: no factory state configured (tests, old callers) skips the check'

    # The act phase follows rc-auto.json when no Act is injected: OFF never promotes or releases, ON hands off to the packet.
    $goOnly = { param($c) $c.Tag = 'v0.1.0-rc.96'; $c.GSha = $sha }
    $od = New-StateDir
    $out = & { Invoke-SlotRun -Cfg @{ Repo = 'o/r'; RepoFolder = 'R'; WorkTree = 'W'; NodeDir = 'N'; StateDir = $od; Requester = 'x'; DryRun = $false } -Steps @($goOnly) -AfterRelease { throw 'no' } } 6>&1
    $st = Get-Content -LiteralPath (Join-Path $od 'status.json') -Raw | ConvertFrom-Json
    Check ($st.outcome -eq 'off' -and $st.reason -match 'would promote up to aaaaaaa' -and $st.reason -match 'automatic rc is off' -and [int]($out | Where-Object { $_ -is [int] } | Select-Object -Last 1) -eq 0) 'auto off: go decision is recorded as off, exit 0, nothing run'
    $script:HandOff = 0
    function Invoke-SlotHandOff { param($Ctx, $Auto) $script:HandOff++; $script:HandOffAuto = $Auto; return (New-SlotResult 'frozen' 'froze aaaaaaa as v0.1.0-rc.97 in packet p' '' $Ctx.Tag $Ctx.GSha) }
    Write-Auto $od '{"enabled":true}'
    $null = & { Invoke-SlotRun -Cfg @{ Repo = 'o/r'; RepoFolder = 'R'; WorkTree = 'W'; NodeDir = 'N'; StateDir = $od; Requester = 'x'; DryRun = $false } -Steps @($goOnly) } 6>&1
    $st = Get-Content -LiteralPath (Join-Path $od 'status.json') -Raw | ConvertFrom-Json
    Check ($script:HandOff -eq 1 -and $script:HandOffAuto.Mode -eq 'packet' -and $st.outcome -eq 'frozen') 'auto on (packet): the go decision is handed to the packet once'
    $null = & { Invoke-SlotRun -Cfg @{ Repo = 'o/r'; RepoFolder = 'R'; WorkTree = 'W'; NodeDir = 'N'; StateDir = $od; Requester = 'x'; DryRun = $false } -Steps @({ param($c) New-Refusal 'skipped' 'nothing' }) } 6>&1
    Check ($script:HandOff -eq 1) 'auto on: a refused decision never hands off'
    $dOut = & { Invoke-SlotRun -Cfg @{ Repo = 'o/r'; RepoFolder = 'R'; WorkTree = 'W'; NodeDir = 'N'; StateDir = $od; Requester = 'x'; DryRun = $true } -Steps @($goOnly) } 6>&1
    Check ($script:HandOff -eq 1 -and (($dOut | Out-String) -match 'as a factory packet') -and (($dOut | Out-String) -match 'automatic rc: on, mode packet')) 'auto on, -DryRun: says it would make a packet, hands off nothing'
    Remove-Item Function:\Invoke-SlotHandOff
    . $script:RcSlotPath

    # ---- the real steps against a fake world (git/gh/node/tool wrappers replaced)
    $script:W = $null
    function Reset-World {
        $script:W = @{
            Tools = @('git', 'gh', 'pwsh'); AuthCode = 0; Node = 'v22.23.5'; FetchCode = 0
            Tags = @('v0.1.0-rc.9', 'v0.1.0-rc.10'); OnDevelop = 0; OnMaster = 1
            Runs = (@(@{ databaseId = 3; headSha = $sha; conclusion = 'failure' }, @{ databaseId = 2; headSha = $sha2; conclusion = 'success' }, @{ databaseId = 1; headSha = $sha; conclusion = 'success' }) | ConvertTo-Json -Compress)
            ScopeCode = 0; ScopeLines = @('Blockers without a commit: none'); Calls = [System.Collections.Generic.List[string]]::new(); RunsCode = 0; TagHas = 1; Diff = @('internal/x/a.go', 'docs/a.md'); Prs = '[]'; Lock = (New-LockApi '{"state":"free"}')
        }
        $script:W.Runs = (@(@{ databaseId = 3; headSha = $sha; conclusion = 'failure' }, @{ databaseId = 7; headSha = $sha2; conclusion = 'success' }, @{ databaseId = 1; headSha = $sha; conclusion = 'success' }) | ConvertTo-Json -Compress)
    }
    function Test-RcCommand { param([string]$Name) return ($script:W.Tools -contains $Name) }
    function Set-NodePath { }
    function Invoke-RcNode { param([string[]]$NodeArgs, [string]$Dir = '') if ($NodeArgs[0] -eq '--version') { if ($script:W.Node) { return (Ok @($script:W.Node)) }; return (Bad @('not found') 127) }; $script:W.Calls.Add($NodeArgs[0]); if ($NodeArgs[0] -like '*rc-status.mjs') { return [pscustomobject]@{ Code = $script:W.ScopeCode; Lines = $script:W.ScopeLines } }; return (Ok @()) }
    function Invoke-RcGh {
        param([string[]]$GhArgs)
        $j = $GhArgs -join ' '
        if ($j -eq 'auth status') { return [pscustomobject]@{ Code = $script:W.AuthCode; Lines = @('x') } }
        if ($j -like 'run list*') { return [pscustomobject]@{ Code = $script:W.RunsCode; Lines = @($script:W.Runs) } }
        if ($j -like 'pr list*') { return (Ok @($script:W.Prs)) }
        if ($j -like 'api *lock.json?ref=release-lock') { return $script:W.Lock }
        throw "unexpected gh call: $j"
    }
    function Invoke-RcGit {
        param([string]$Dir, [string[]]$GitArgs)
        $j = $GitArgs -join ' '
        if ($j -eq 'fetch --tags --force origin') { return [pscustomobject]@{ Code = $script:W.FetchCode; Lines = @() } }
        if ($j -like 'tag --list*') { return (Ok $script:W.Tags) }
        if ($j -like 'merge-base --is-ancestor * origin/develop') { return [pscustomobject]@{ Code = $script:W.OnDevelop; Lines = @() } }
        if ($j -like 'merge-base --is-ancestor * origin/master') { return [pscustomobject]@{ Code = $script:W.OnMaster; Lines = @() } }
        if ($j -like 'merge-base --is-ancestor * v0.*') { return [pscustomobject]@{ Code = $script:W.TagHas; Lines = @() } }
        if ($j -like '-c core.quotepath=off diff --name-only --no-renames v0.*...*') { return (Ok $script:W.Diff) }
        throw "unexpected git call: $j"
    }
    function Get-Decision {
        param([switch]$DryRun, [string]$Dir = (New-StateDir))
        $script:Cfg = @{ Repo = 'o/r'; RepoFolder = 'R'; WorkTree = 'W'; NodeDir = 'N'; StateDir = $Dir; Requester = 'rc-slot'; DryRun = [bool]$DryRun }
        $ctx = @{ Tag = ''; GSha = ''; Lock = $null }
        try { $d = Get-SlotDecision -Steps (Get-SlotSteps) -Ctx $ctx } finally { if ($ctx.Lock) { $ctx.Lock.Dispose() } }
        return [pscustomobject]@{ D = $d; Ctx = $ctx }
    }
    function Expect-No { param($R, [string]$Outcome, [string]$Pattern, [string]$Name) Check ((-not $R.D.Go) -and $R.D.Outcome -eq $Outcome -and $R.D.Reason -match $Pattern) $Name; if (-not ((-not $R.D.Go) -and $R.D.Outcome -eq $Outcome -and $R.D.Reason -match $Pattern)) { Write-Host "      got $($R.D.Outcome): $($R.D.Reason)" } }

    Reset-World
    $r = Get-Decision
    Check ($r.D.Go -and $r.Ctx.Tag -eq 'v0.1.0-rc.10' -and $r.Ctx.GSha -eq $sha2) 'world: all seven pass, newest green run (by id) and newest rc tag are picked'

    Reset-World; $script:W.ScopeCode = 1; $script:W.ScopeLines = @('Blockers without a commit: BL-1, BL-2'); $script:W.Diff = @()
    Expect-No (Get-Decision) 'skipped' 'BL-1, BL-2' 'scope: missing blockers refuse before product'
    Check ($script:W.Calls.Count -eq 1) 'scope refusal stops later checks'
    Reset-World; $script:W.ScopeCode = 1; $script:W.ScopeLines = @('## Preflight approvals', '1. BL-1: Owner-ack', '2. BL-2: Owner-ack') + @(4..12 | ForEach-Object { "line $_" })
    $r = Get-Decision
    Check ($r.D.Reason -match '1\. BL-1: Owner-ack' -and $r.D.Reason -match 'RC-STATUS.md' -and $r.D.Reason -notmatch 'line 12') 'scope: refusal contains preflight and report path, limited to ten lines'
    Reset-World; $script:W.ScopeCode = 1; $script:W.ScopeLines = @('node:internal/modules/cjs/loader:1433', "Error: Cannot find module 'x'")
    Expect-No (Get-Decision) 'failed' 'could not judge' 'scope: a crash with exit 1 is not a scope refusal'
    Reset-World; $script:W.ScopeCode = 2; $script:W.ScopeLines = @('unreadable ref')
    Expect-No (Get-Decision) 'failed' 'unreadable ref' 'scope: cannot judge fails closed'
    Reset-World; $r = Get-Decision
    Check ($r.D.Go -and $script:W.Calls.Count -eq 3) 'scope, release scope gate and requirements chain pass'

    Reset-World; $held = Enter-SlotLock ($d1 = New-StateDir)
    try { $r = Get-Decision -Dir $d1; Expect-No $r 'busy' 'another rc slot is running' '1 busy: the lock is held' } finally { $held.Dispose() }
    Reset-World; $script:W.Tools = @('git', 'pwsh'); Expect-No (Get-Decision) 'failed' '^gh not found' '2 tools: gh missing is a failure'
    Reset-World; $script:W.Tools = @('gh', 'pwsh'); Expect-No (Get-Decision) 'failed' '^git not found' '2 tools: git missing'
    Reset-World; $script:W.Tools = @('git', 'gh'); Expect-No (Get-Decision) 'failed' '^pwsh not found' '2 tools: pwsh missing'
    Reset-World; $script:W.AuthCode = 1; Expect-No (Get-Decision) 'failed' 'not signed in' '2 tools: gh not authenticated'
    Reset-World; $script:W.Node = 'v22.23.4'; Expect-No (Get-Decision) 'failed' 'Node 22\.23\.5 not found' '2 tools: wrong Node version'
    Reset-World; $script:W.Node = $null; Expect-No (Get-Decision) 'failed' 'Node 22\.23\.5 not found' '2 tools: no Node'
    Reset-World; $script:W.FetchCode = 1; Expect-No (Get-Decision) 'failed' 'git fetch origin failed' '3 fetch failure is a failure'
    Reset-World; $script:W.Tags = @('x'); Expect-No (Get-Decision) 'skipped' 'no release tag' '3 no release tag: skip'
    Reset-World; $script:W.Tags = @('v0.1.0-rc.66', 'v0.1.0', 'v0.1.1-rc.1', 'v0.1.0-rc.99'); $script:W.Diff = @('docs/a.md')
    Expect-No (Get-Decision) 'skipped' '^only docs/tests changed since v0\.1\.1-rc\.1$' '3 baseline is the SemVer-newest tag, not the highest rc number'
    Reset-World; $script:W.Runs = (@(@{ databaseId = 3; headSha = $sha; conclusion = 'failure' }) | ConvertTo-Json -Compress); Expect-No (Get-Decision) 'skipped' '^no green develop run$' '4 no green run'
    Reset-World; $script:W.Runs = '[]'; Expect-No (Get-Decision) 'skipped' '^no green develop run$' '4 empty run list'
    Reset-World; $script:W.Runs = 'not json'; Expect-No (Get-Decision) 'failed' 'unreadable' '4 unreadable run list fails closed'
    Reset-World; $script:W.RunsCode = 1; Expect-No (Get-Decision) 'failed' 'gh run list failed' '4 gh failure'
    Reset-World; $script:W.OnDevelop = 1; Expect-No (Get-Decision) 'skipped' 'not on origin/develop' '4 green commit not on develop'
    Reset-World; $script:W.OnDevelop = 128; Expect-No (Get-Decision) 'failed' 'merge-base' '4 git error on the ancestor check fails closed'
    Reset-World; $script:W.Diff = @('docs/a.md', 'internal/a_test.go'); Expect-No (Get-Decision) 'skipped' '^only docs/tests changed since v0\.1\.0-rc\.10$' '5 only docs and tests changed'
    Reset-World; $script:W.Diff = @(); Expect-No (Get-Decision) 'skipped' '^only docs/tests changed' '5 empty diff'
    Reset-World; $script:W.Prs = (@(@{ headRefName = 'feature/x'; createdAt = '2020-01-01T00:00:00Z' }, @{ headRefName = 'promote/abc1234'; createdAt = (Get-UtcStamp ([datetime]::UtcNow.AddMinutes(-20))) }) | ConvertTo-Json -Compress); Expect-No (Get-Decision) 'skipped' 'promotion pull request open \(promote/abc1234\)' '6 open promote PR'
    Reset-World; $script:W.Prs = (@(@{ headRefName = 'promote/abc1234'; createdAt = (Get-UtcStamp ([datetime]::UtcNow.AddHours(-4))) }) | ConvertTo-Json -Compress)
    Expect-No (Get-Decision) 'failed' '^promotion pull request promote/abc1234 open for over 3 hours \(red or stuck build\?\)$' '6 old open promote PR is a failure, not a skip'
    Reset-World; $script:W.Prs = '[{"headRefName":"promote/abc1234","createdAt":"not a time"}]'; Expect-No (Get-Decision) 'skipped' 'promotion pull request open \(promote/abc1234\)' '6 promote PR with an unreadable time stays a skip'
    Reset-World; $script:W.Prs = '[{"headRefName":"feature/x"}]'; Check ((Get-Decision).D.Go) '6 an unrelated open PR does not block'
    Reset-World; $script:W.Prs = '<html>'; Expect-No (Get-Decision) 'failed' 'unreadable' '6 unreadable PR list fails closed'
    Reset-World; $script:W.Lock = New-LockApi '{"state":"held","requester":"nachi-thread","holdMerges":true}'; Expect-No (Get-Decision) 'skipped' '^release lock held by nachi-thread$' '6 lock held'
    Reset-World; $script:W.OnMaster = 0; $script:W.TagHas = 1; $r = Get-Decision
    Check ($r.D.Go -and $r.Ctx.ReleaseOnly) '7 master has G but the newest tag does not: go, release-only'
    Reset-World; $r = Get-Decision; Check ($r.D.Go -and -not $r.Ctx.ReleaseOnly) '7 master lacks G: go, full path'
    $past = New-LockApi '{"state":"held","requester":"alice","holdMerges":false}'
    Reset-World; $script:W.OnMaster = 0; $script:W.TagHas = 1; $script:W.Lock = $past
    Expect-No (Get-Decision) 'skipped' '^release lock held by alice$' 'BL-744: release-only treats any held lock as a skip, holdMerges false too'
    Reset-World; $script:W.Lock = $past; Check ((Get-Decision).D.Go) 'BL-744: the full path still goes past a lock that lets merges through'
    Reset-World; $script:W.OnMaster = 0; $script:W.TagHas = 1; $script:W.Tags = @('v0.1.0-rc.9', 'v0.1.0-rc.10'); $script:W.OnDevelop = 0
    $script:W.OnMaster = 0; $script:W.TagHas = 0; Expect-No (Get-Decision) 'skipped' 'nothing to promote' '7 master and the newest tag both have G: nothing to promote'
    Reset-World; $script:W.OnMaster = 0; $script:W.TagHas = 128; Expect-No (Get-Decision) 'failed' 'merge-base against v0\.1\.0-rc\.10' '7 git error on the tag check fails closed'
    Reset-World; $script:W.OnMaster = 128; Expect-No (Get-Decision) 'failed' 'merge-base' '7 git error fails closed'
    Reset-World; $script:W.Diff = @('docs/a.md'); $script:W.Lock = New-LockApi '{"state":"held","holdMerges":true}'; $script:W.OnMaster = 0; $script:W.TagHas = 1
    Expect-No (Get-Decision) 'skipped' 'only docs/tests' 'order: with docs-only, lock held and master containing G, the docs reason (earliest) wins'
    Reset-World; $script:W.Tools = @('git'); $held = Enter-SlotLock ($d1 = New-StateDir)
    try { Expect-No (Get-Decision -Dir $d1) 'busy' 'another rc slot' 'order: busy beats missing tools' } finally { $held.Dispose() }

    # ---- lock states
    Check ($null -eq (Get-LockRefusal (Bad @('gh: Not Found (HTTP 404)')))) 'lock: 404 is free'
    Check ($null -eq (Get-LockRefusal (New-LockApi '{"state":"free","holdMerges":false}'))) 'lock: free'
    $x = Get-LockRefusal (New-LockApi '{"state":"held","requester":"alice","holdMerges":true}')
    Check ($x -and $x.Outcome -eq 'skipped' -and $x.Reason -eq 'release lock held by alice') 'lock: held with holdMerges true is a skip naming the requester'
    Check ($null -eq (Get-LockRefusal (New-LockApi '{"state":"held","requester":"alice","holdMerges":false}'))) 'lock: held with holdMerges false (past tagging) is not a block'
    $x = Get-LockRefusal (New-LockApi '{"state":"held","requester":"alice"}')
    Check ($x -and $x.Reason -match 'held by alice') 'lock: held without holdMerges counts as on hold'
    $x = Get-LockRefusal (New-LockApi '{"state":"held","requester":"alice","holdMerges":"false"}')
    Check ($x -and $x.Reason -match 'held by alice') 'lock: holdMerges as a string is not trusted'
    $fresh = (Get-UtcStamp ([datetime]::UtcNow.AddMinutes(-30))); $old = (Get-UtcStamp ([datetime]::UtcNow.AddHours(-5)))
    $x = Get-LockRefusal (New-LockApi (@{ state = 'held'; requester = 'alice'; holdMerges = $true; started = $old; heartbeat = $fresh } | ConvertTo-Json))
    Check ($x -and $x.Outcome -eq 'skipped' -and $x.Reason -eq 'release lock held by alice') 'lock: old start but a fresh heartbeat is a normal skip (freshest field wins)'
    $x = Get-LockRefusal (New-LockApi (@{ state = 'held'; requester = 'alice'; holdMerges = $true; started = $fresh } | ConvertTo-Json))
    Check ($x -and $x.Outcome -eq 'skipped') 'lock: held for 30 minutes is a skip'
    $x = Get-LockRefusal (New-LockApi (@{ state = 'held'; requester = 'alice'; holdMerges = $true; started = $old; heartbeat = $old } | ConvertTo-Json))
    Check ($x -and $x.Outcome -eq 'failed' -and $x.Reason -eq 'release lock held by alice for over 3 hours (stuck?): run Release.ps1 -Status') 'lock: held for over 3 hours is a failure naming Release.ps1 -Status'
    $x = Get-LockRefusal (New-LockApi (@{ state = 'held'; requester = 'alice'; holdMerges = $true; started = 'yesterday-ish'; heartbeat = '' } | ConvertTo-Json))
    Check ($x -and $x.Outcome -eq 'skipped' -and $x.Reason -eq 'release lock held by alice') 'lock: unparsable time keeps the plain skip'
    $x = Get-LockRefusal (New-LockApi '{"state":"held","requester":"alice","holdMerges":true,"heartbeat":"2020-01-01T00:00:00Z"}')
    Check ($x -and $x.Outcome -eq 'failed') 'lock: an ISO time that ConvertFrom-Json turns into a datetime is read too'
    $x = Get-LockRefusal (New-LockApi (@{ state = 'held'; requester = 'alice'; holdMerges = $false; started = $old } | ConvertTo-Json))
    Check ($null -eq $x) 'lock: holdMerges false stays free even when old'
    foreach ($case in @(@('garbage json', (New-LockApi 'this is {not json')), @('empty content', (New-LockApi '')), @('json null', (New-LockApi 'null')), @('unknown state', (New-LockApi '{"state":"banana"}')),
                        @('not base64', [pscustomobject]@{ Code = 0; Lines = @('{"content":"!!!","sha":"x"}') }), @('not json at all', [pscustomobject]@{ Code = 0; Lines = @('<html>') }),
                        @('other gh error', (Bad @('gh: HTTP 502 Bad Gateway'))))) {
        $x = Get-LockRefusal $case[1]
        Check ($x -and $x.Outcome -eq 'skipped' -and $x.Reason -eq 'release lock unreadable') "lock: $($case[0]) is a skip, never free"
    }
    $x = Get-LockRefusal (New-LockApi (@{ state = 'held'; holdMerges = $true; requester = ("x`n" + ('y' * 200)) } | ConvertTo-Json))
    Check ($x.Reason.Length -lt 80 -and $x.Reason -notmatch "`n") 'lock: a long requester with a newline is cut to one short line'

    # ---- single instance
    $sd = New-StateDir
    $h1 = Enter-SlotLock $sd; $h2 = Enter-SlotLock $sd
    Check ($h1 -and -not $h2) 'single instance: the second lock attempt is refused'
    Check (Test-SlotLockHeld $sd) 'single instance: a held lock is seen without taking it'
    $h1.Dispose()
    Check (-not (Test-SlotLockHeld $sd)) 'single instance: released lock is free again'
    $h3 = Enter-SlotLock $sd; Check ([bool]$h3) 'single instance: the lock can be taken again after release'; $h3.Dispose()
    Check (-not (Test-SlotLockHeld (New-StateDir))) 'single instance: no lock file means free'

    # ---- log trim, status shape, run outcomes
    $ld = New-StateDir
    foreach ($i in 1..650) { Add-SlotLog -Dir $ld -Outcome 'skipped' -Reason "line $i" }
    $lines = @(Get-Content -LiteralPath (Join-Path $ld 'rc-slot.log'))
    Check ($lines.Count -eq 500 -and $lines[0] -match 'line 151$' -and $lines[-1] -match 'line 650$') 'log: trimmed to the last 500 lines'
    Check ($lines[-1] -match '^\d{4}-\d\d-\d\dT\d\d:\d\d:\d\dZ skipped line 650$') 'log: one line is timestamp, outcome, reason'
    Add-SlotLog -Dir $ld -Outcome 'failed' -Reason "two`nlines  token=abc123SECRET and ghp_0123456789abcdefABCDEF0123"
    $last = (Get-Content -LiteralPath (Join-Path $ld 'rc-slot.log') -Tail 1)
    Check ($last -notmatch 'abc123SECRET' -and $last -notmatch 'ghp_0123' -and $last -match 'token=\*\*\*') 'log: a token-like value is masked and a newline cannot split the line'
    foreach ($secret in 'GH_TOKEN=abcSECRET1', 'UNRAVIS_PASSPHRASE: abcSECRET1', '{"Authorization":"Basic abcSECRET1"}', 'Authorization: Bearer abcSECRET1', 'https://abcSECRET1@github.com/x', 'https://u:abcSECRET1@github.com/x', 'passphrase="two words abcSECRET1"') {
        Check ((Protect-Text $secret) -notmatch 'SECRET1') "log: masked: $($secret -replace 'abcSECRET1', '<value>')"
    }
    Check ((Protect-Text 'https://github.com/a/b/pull/1 passphrase prompt needed') -eq 'https://github.com/a/b/pull/1 passphrase prompt needed') 'log: a plain link and plain words stay'

    # The same failed outcome every slot is ONE log line that counts up, and status.json keeps the first time (no spam, still truthful).
    $rd = New-StateDir
    $rc = @{ Repo = 'o/r'; RepoFolder = 'R'; WorkTree = 'W'; NodeDir = 'N'; StateDir = $rd; Requester = 'rc-slot'; DryRun = $false }
    $stuckStep = { param($c) $c.Tag = 'v0.1.0-rc.97'; $c.GSha = $sha; return (New-Refusal 'failed' 'rc packet rc-x needs a person at step promote: refused') }
    foreach ($i in 1..3) { $null = & { Invoke-SlotRun -Cfg $rc -Steps @($stuckStep) -Act { throw 'no' } -AfterRelease { } } 6>&1 }
    $rl = @(Get-Content -LiteralPath (Join-Path $rd 'rc-slot.log'))
    Check ($rl.Count -eq 1 -and $rl[0] -match 'failed unchanged since \d{4}-.*, 3 slots \(stuck [^)]+\): rc packet rc-x needs a person') 'repeats: three identical failed slots are one log line that says unchanged since, N slots and the stuck time'
    $rs = Get-Content -LiteralPath (Join-Path $rd 'status.json') -Raw | ConvertFrom-Json
    $rsRaw = Get-Content -LiteralPath (Join-Path $rd 'status.json') -Raw
    Check ($rs.outcome -eq 'failed' -and $rs.repeats -eq 3 -and $rsRaw -match '"since":\s*"\d{4}-' -and $rs.stuck) 'repeats: status.json stays failed and carries since, repeats and stuck'
    $other = { param($c) $c.Tag = 'v0.1.0-rc.97'; $c.GSha = $sha; return (New-Refusal 'failed' 'a different reason') }
    $null = & { Invoke-SlotRun -Cfg $rc -Steps @($other) -Act { throw 'no' } -AfterRelease { } } 6>&1
    $rl = @(Get-Content -LiteralPath (Join-Path $rd 'rc-slot.log')); $rs = Get-Content -LiteralPath (Join-Path $rd 'status.json') -Raw | ConvertFrom-Json
    Check ($rl.Count -eq 2 -and $rl[1] -notmatch 'unchanged' -and -not $rs.PSObject.Properties['repeats']) 'repeats: a different reason starts a new streak with a normal line'

    function Read-Status { param([string]$Dir) return (Get-Content -LiteralPath (Join-Path $Dir 'status.json') -Raw | ConvertFrom-Json) }
    $names = 'at,outcome,reason,rc,previous,gSha,carries'
    function Run-Slot {
        param([scriptblock]$Step, [scriptblock]$Act = { throw 'act must not run' }, [string]$Dir = (New-StateDir), [switch]$DryRun)
        $script:AfterCalls = 0
        $cfg = @{ Repo = 'o/r'; RepoFolder = 'R'; WorkTree = 'W'; NodeDir = 'N'; StateDir = $Dir; Requester = 'rc-slot'; DryRun = [bool]$DryRun }
        $out = & { Invoke-SlotRun -Cfg $cfg -Steps @($Step) -Act $Act -AfterRelease { $script:AfterCalls++ } } 6>&1
        $code = [int]($out | Where-Object { $_ -is [int] } | Select-Object -Last 1)
        $text = (@($out | Where-Object { $_ -isnot [int] } | ForEach-Object { "$_" }) -join "`n")
        return [pscustomobject]@{ Code = $code; Text = $text; Dir = $Dir }
    }
    $skipStep = { param($c) $c.Tag = 'v0.1.0-rc.10'; $c.GSha = $sha; return (New-Refusal 'skipped' 'only docs/tests changed since v0.1.0-rc.10') }
    $x = Run-Slot $skipStep
    $s = Read-Status $x.Dir
    Check ($x.Code -eq 0 -and -not $x.Text) 'skipped run: exit 0 and silent'
    Check ((($s.PSObject.Properties.Name) -join ',') -eq $names -and $s.outcome -eq 'skipped' -and $s.reason -match 'only docs' -and $s.previous -eq 'v0.1.0-rc.10' -and $s.gSha -eq $sha -and $s.rc -eq '') 'status.json (skipped): shape and values'
    $raw = Get-Content -LiteralPath (Join-Path $x.Dir 'status.json') -Raw   # ConvertFrom-Json turns the time into a [datetime], so the text is checked
    Check ($raw -match '"at": "\d{4}-\d\d-\d\dT\d\d:\d\d:\d\dZ"' -and $raw -match '"carries":\s*\[\s*\]') 'status.json (skipped): UTC time and an empty carries array'
    Check (@(Get-Content -LiteralPath (Join-Path $x.Dir 'rc-slot.log')).Count -eq 1 -and -not (Test-Path (Join-Path $x.Dir 'status.json.tmp')) -and $script:AfterCalls -eq 0) 'skipped run: one log line, no temp file, no housekeeping'

    $x = Run-Slot { param($c) return (New-Refusal 'busy' 'another rc slot is running') }
    $s = Read-Status $x.Dir
    Check ($x.Code -eq 0 -and -not $x.Text -and $s.outcome -eq 'busy' -and ((Get-Content -LiteralPath (Join-Path $x.Dir 'rc-slot.log') -Raw) -match ' busy ')) 'busy run: exit 0, silent, logged, status written'

    $x = Run-Slot { param($c) return (New-Refusal 'failed' 'gh not found') }
    $s = Read-Status $x.Dir
    Check ($x.Code -eq 1 -and $s.outcome -eq 'failed' -and $s.reason -eq 'gh not found') 'failed run (missing tool): exit 1, status failed'

    $goStep = { param($c) $c.Tag = 'v0.1.0-rc.66'; $c.GSha = $sha }
    $x = Run-Slot $goStep -Act { param($c) New-SlotResult 'released' 'released v0.1.0-rc.67' 'v0.1.0-rc.67' $c.Tag $c.GSha @('Add thing', 'Fix other') }
    $s = Read-Status $x.Dir
    Check ($x.Code -eq 0 -and $script:AfterCalls -eq 1) 'released run: exit 0 and housekeeping runs once'
    Check ((($s.PSObject.Properties.Name) -join ',') -eq $names -and $s.outcome -eq 'released' -and $s.rc -eq 'v0.1.0-rc.67' -and $s.previous -eq 'v0.1.0-rc.66' -and $s.gSha -eq $sha -and @($s.carries).Count -eq 2 -and $s.carries[0] -eq 'Add thing') 'status.json (released): shape and values'
    $x = Run-Slot $goStep -Act { param($c) New-SlotResult 'released' 'released v0.1.0-rc.67' 'v0.1.0-rc.67' $c.Tag $c.GSha @('Only one') }
    Check ((Get-Content -LiteralPath (Join-Path $x.Dir 'status.json') -Raw) -match '"carries":\s*\[\s*"Only one"\s*\]') 'status.json: a single carry is still an array'
    $x = Run-Slot $goStep -Act { param($c) New-SlotResult 'failed' 'release: Proton Pass needs the passphrase' '' $c.Tag $c.GSha } -Dir (New-StateDir)
    $s = Read-Status $x.Dir
    Check ($x.Code -eq 1 -and $s.outcome -eq 'failed' -and $s.reason -match 'Proton Pass' -and $script:AfterCalls -eq 0) 'failed run (release stop): exit 1, the Proton Pass text is kept, no housekeeping'
    $x = Run-Slot $goStep -Act { param($c) throw 'kaboom' }
    $s = Read-Status $x.Dir
    Check ($x.Code -eq 1 -and $s.outcome -eq 'failed' -and $s.reason -match 'kaboom') 'an exception in the release is a failed run, not a crash'
    $script:Seen = $null
    $x = Run-Slot $goStep -Act { param($c) $script:Seen = Read-Status $script:CurDir; New-SlotResult 'released' 'ok' 'v0.1.0-rc.67' $c.Tag $c.GSha } -Dir ($script:CurDir = New-StateDir)
    Check ($script:Seen -and $script:Seen.outcome -eq 'running' -and $script:Seen.reason -match '^started \d{4}-' -and $script:Seen.gSha -eq $sha -and $script:Seen.previous -eq 'v0.1.0-rc.66') "status.json: 'running' with gSha and previous exists while the act phase runs"
    Check ((Read-Status $x.Dir).outcome -eq 'released') "status.json: the final status overwrites 'running'"
    $x = Run-Slot $goStep -Act { throw 'killed' } -Dir ($script:CurDir = New-StateDir)
    Check ((Read-Status $x.Dir).outcome -eq 'failed') "status.json: a failed act overwrites 'running'"
    $x = Run-Slot $skipStep
    Check ((Read-Status $x.Dir).outcome -eq 'skipped') "status.json: a skipped run never writes 'running'"
    $hd = New-StateDir; $held = Enter-SlotLock $hd; $held.Dispose()
    $ran = $false
    $x = Run-Slot { param($c) $c.Lock = Enter-SlotLock $hd } -Act { param($c) New-SlotResult 'skipped' 'x' } -Dir $hd
    Check (-not (Test-SlotLockHeld $hd)) 'the lock is released at the end of a run'

    # ---- -DryRun: prints the decision, writes nothing
    $dd = New-StateDir
    $x = Run-Slot { param($c) return (New-Refusal 'skipped' 'no green develop run') } -Dir $dd -DryRun
    Check ($x.Code -eq 0 -and $x.Text -match 'dry run: skipped: no green develop run' -and -not (Test-Path -LiteralPath $dd)) '-DryRun (skip): prints the decision, creates nothing (not even the state folder)'
    $x = Run-Slot $goStep -Dir $dd -DryRun
    Check ($x.Code -eq 0 -and $x.Text -match 'would promote up to aaaaaaa' -and -not (Test-Path -LiteralPath $dd) -and $script:AfterCalls -eq 0) '-DryRun (go): says what it would do; act and housekeeping never run, nothing written'
    Reset-World
    $script:Cfg = @{ Repo = 'o/r'; RepoFolder = 'R'; WorkTree = 'W'; NodeDir = 'N'; StateDir = $dd; Requester = 'x'; DryRun = $true }
    $out = & { Invoke-SlotRun -Cfg $script:Cfg -Act { throw 'act must not run' } } 6>&1
    Check ((($out | Out-String) -match 'dry run: go: would promote') -and -not (Test-Path -LiteralPath $dd)) '-DryRun with the real steps: decision printed, state folder not created'

    # ---- carries
    $c = @(Get-Carries @('A', 'B', 'A', '', '  ', 'C'))
    Check (($c -join '|') -eq 'A|B|C') 'carries: de-duplicated, blanks dropped, order kept'
    $c = @(Get-Carries @(('x' * 200)))
    Check ($c.Count -eq 1 -and $c[0].Length -eq 120) 'carries: truncated to 120 characters'
    $c = @(Get-Carries @((('x' * 130) + '1'), (('x' * 130) + '2')))
    Check ($c.Count -eq 1) 'carries: two subjects equal after truncation count once'
    $c = @(Get-Carries @(1..12 | ForEach-Object { "subject $_" }))
    Check ($c.Count -eq 8 -and $c[7] -eq 'subject 8') 'carries: at most 8'
    Check (@(Get-Carries @()).Count -eq 0 -and @(Get-Carries $null).Count -eq 0) 'carries: nothing gives an empty list'

    # ---- work tree: it only ever cleans a folder git says is its own top level
    $script:GitLog = [Collections.Generic.List[string]]::new()
    $wtDir = Join-Path $base 'wt'; $repoDir = Join-Path $base 'repo'
    $script:Cfg = @{ Repo = 'o/r'; RepoFolder = $repoDir; WorkTree = $wtDir; NodeDir = 'N'; StateDir = (New-StateDir); Requester = 'rc-slot'; DryRun = $false }
    $script:Top = $wtDir; $script:Head = $sha; $script:OnBranch = $false
    function Invoke-RcGit {
        param([string]$Dir, [string[]]$GitArgs)
        $j = $GitArgs -join ' '; $script:GitLog.Add("$Dir :: $j")
        if ($j -eq 'rev-parse --show-toplevel') { return (Ok @($script:Top)) }
        if ($j -eq 'rev-parse HEAD') { return (Ok @($script:Head)) }
        if ($j -eq 'symbolic-ref -q HEAD') { return [pscustomobject]@{ Code = $(if ($script:OnBranch) { 0 } else { 1 }); Lines = @() } }
        return (Ok)
    }
    New-Item -ItemType Directory -Force -Path $wtDir | Out-Null
    $script:Top = $repoDir
    Check ((Clear-WorkTree) -match 'refusing to clean' -and -not ($script:GitLog | Where-Object { $_ -match 'clean' })) 'work tree: not cleaned when git says its top level is the main checkout'
    $script:Top = $base
    Check ((Clear-WorkTree) -match 'refusing to clean' -and -not ($script:GitLog | Where-Object { $_ -match 'clean' })) 'work tree: not cleaned when git says its top level is a parent folder'
    $script:Top = $wtDir; $script:GitLog.Clear(); $script:OnBranch = $true
    Check ((Clear-WorkTree) -match 'refusing to clean .* \(it is on a branch\)$' -and -not ($script:GitLog | Where-Object { $_ -match 'reset|clean -f|checkout' })) 'work tree: not cleaned when HEAD is on a branch'
    $script:OnBranch = $false; $script:GitLog.Clear()
    Check ($null -eq (Clear-WorkTree) -and ($script:GitLog | Where-Object { $_ -match 'reset --hard' }) -and ($script:GitLog | Where-Object { $_ -match 'clean -fdxq' }) -and ($script:GitLog | Where-Object { $_ -match 'checkout --detach' })) 'work tree: reset, clean -fdx and detach when it is its own top level'
    Check ($script:GitLog.Count -gt 0 -and -not ($script:GitLog | Where-Object { $_ -notlike "$wtDir ::*" })) 'work tree: every clean command runs inside the work tree folder'
    Remove-Item -LiteralPath $wtDir -Recurse -Force
    $script:GitLog.Clear()
    Check ($null -eq (Clear-WorkTree) -and $script:GitLog.Count -eq 0) 'work tree: a missing folder needs no cleaning and runs no git'
    $script:GitLog.Clear()
    Check ($null -eq (Update-WorkTree $sha) -and ($script:GitLog | Where-Object { $_ -like "$repoDir :: worktree add --detach $wtDir $sha" })) 'work tree: created with worktree add --detach when missing'
    Check ([bool]@($script:GitLog | Where-Object { $_ -like "$wtDir :: sparse-checkout disable" }).Count) 'work tree: sparse checkout turned off in a new work tree'
    New-Item -ItemType Directory -Force -Path $wtDir | Out-Null; Set-Content -LiteralPath (Join-Path $wtDir 'stray.txt') -Value 'x'
    Check ((Update-WorkTree $sha) -match 'is not a work tree') 'work tree: a non-empty folder that is not a work tree is left alone'
    Set-Content -LiteralPath (Join-Path $wtDir '.git') -Value 'gitdir: x'
    $script:GitLog.Clear()
    Check ($null -eq (Update-WorkTree $sha) -and ($script:GitLog | Where-Object { $_ -like "$wtDir :: checkout --detach $sha" })) 'work tree: an existing one is refreshed with checkout --detach <sha>'
    $script:Head = $sha2
    Check ((Update-WorkTree $sha) -match 'not at the expected commit') 'work tree: a wrong HEAD after the refresh is an error'
    $script:Head = $sha

    # ---- the release itself (scripts and git faked)
    $script:Runs = [Collections.Generic.List[object]]::new()
    $script:Promote = Ok; $script:Release = Ok; $script:RelList = '[{"tagName":"v0.1.0-rc.67","isDraft":false}]'; $script:MasterHas = 0; $script:NewTagHas = 0
    $script:Cleared = 0
    function Update-WorkTree { param([string]$Sha) $script:Runs.Add("wt $Sha"); return $null }
    function Clear-WorkTree { $script:Cleared++; return $null }
    function Invoke-RcScript {
        param([string]$Dir, [string]$Script, [string[]]$ScriptArgs)
        $script:Runs.Add((Split-Path -Leaf $Script) + ' ' + ($ScriptArgs -join ' '))
        $r = if ($Script -like '*Promote-Develop*') { $script:Promote } elseif ($ScriptArgs -contains '-Status') { Ok } else { $script:Release }
        return [pscustomobject]@{ Code = $r.Code; Tail = $r.Lines; Last = [string]($r.Lines | Select-Object -Last 1) }
    }
    function Invoke-RcGit {
        param([string]$Dir, [string[]]$GitArgs)
        $j = $GitArgs -join ' '
        if ($j -like 'rev-parse --verify --quiet origin/develop*') { return (Ok @($sha2)) }
        if ($j -like 'rev-parse --verify --quiet origin/master*') { return (Ok @($sha)) }
        if ($j -eq 'fetch origin master') { return (Ok) }
        if ($j -eq 'fetch --tags --force origin') { return (Ok) }
        if ($j -like 'merge-base --is-ancestor * v0.*') { return [pscustomobject]@{ Code = $script:NewTagHas; Lines = @() } }
        if ($j -like 'merge-base --is-ancestor * origin/master') { return [pscustomobject]@{ Code = $script:MasterHas; Lines = @() } }
        if ($j -like 'log --first-parent --pretty=%s v0.1.0-rc.66..*') { return (Ok @('Add thing', 'Add thing', 'Fix other')) }
        if ($j -eq 'worktree prune') { return (Ok) }
        throw "unexpected git call: $j"
    }
    function Invoke-RcGh { param([string[]]$GhArgs) if (($GhArgs -join ' ') -like 'release list*') { return (Ok @($script:RelList)) }; throw 'unexpected gh' }
    $script:Cfg = @{ Repo = 'o/r'; RepoFolder = 'R'; WorkTree = $wtDir; NodeDir = 'N'; StateDir = (New-StateDir); Requester = 'rc-slot'; DryRun = $false }
    $ctx = @{ Tag = 'v0.1.0-rc.66'; GSha = $sha }
    # The drift gate is faked too: the real one reads the folder the test happens to be started from.
    $script:Drift = Ok @('drift gate: no blocking strikes')
    function Invoke-RcNative { param([string]$Exe, [string[]]$CmdArgs, [string]$Dir = '') if ($Exe -eq 'node' -and $CmdArgs[0] -eq 'tools/release/drift-gate.mjs' -and $Dir -eq 'R') { return $script:Drift }; throw "unexpected native call: $Exe $CmdArgs" }
    function Act { $script:Runs.Clear(); $script:Cleared = 0; return (Invoke-SlotAct $ctx) }

    $r = Act
    Check ($r.Outcome -eq 'released' -and $r.Rc -eq 'v0.1.0-rc.67' -and $r.Previous -eq 'v0.1.0-rc.66' -and $r.GSha -eq $sha -and ($r.Carries -join '|') -eq 'Add thing|Fix other') 'act: released, rc number read back, carries from the log'
    Check ($script:Runs[0] -eq "wt $sha2" -and $script:Runs[1] -eq "Promote-Develop.ps1 -UpTo $sha -CiWaitMinutes 60 -Repo o/r") 'act: promote runs from a work tree at the origin/develop tip with -UpTo G -CiWaitMinutes 60'
    Check ($script:Runs[2] -eq "wt $sha" -and $script:Runs[3] -eq 'Release.ps1 -Channel rc -Yes -Requester rc-slot -WaitMinutes 30 -CiWaitMinutes 60 -Repo o/r') 'act: release runs from a work tree at the origin/master tip with -Channel rc -Yes'
    Check (-not ($script:Runs | Where-Object { $_ -match 'Install|Setup' }) -and $script:Cleared -ge 1) 'act: no installer is run and the work tree is cleaned afterwards'
    $script:Promote = Bad @('x', 'promote said: CI build red') 1
    $r = Act
    Check ($r.Outcome -eq 'failed' -and $r.Reason -eq 'promote: promote said: CI build red' -and -not ($script:Runs | Where-Object { $_ -like 'Release.ps1*' }) -and $script:Cleared -ge 1) 'act: a failed promotion stops there, reason is its last line, work tree still cleaned'
    $script:Promote = Ok; $script:Release = Bad @('Proton Pass: passphrase prompt needed (token=abc123SECRET)') 1
    $r = Act
    Check ($r.Outcome -eq 'failed' -and $r.Reason -match '^release: Proton Pass: passphrase prompt needed' -and $r.Reason -notmatch 'abc123SECRET') 'act: a release stop keeps its Proton Pass text but never a secret'
    $script:Release = Ok; $script:RelList = '[{"tagName":"v0.1.0-rc.66","isDraft":false},{"tagName":"v0.1.0-rc.68","isDraft":true}]'
    $r = Act
    Check ($r.Outcome -eq 'failed' -and $r.Reason -eq 'no new tag') 'act: no newer rc tag (a draft does not count) is a failure'
    $script:RelList = 'garbage'
    Check ((Act).Reason -eq 'no new tag') 'act: an unreadable release list is a failure'
    $script:RelList = '[{"tagName":"v0.1.0-rc.67","isDraft":false}]'; $script:MasterHas = 1
    $r = Act
    Check ($r.Outcome -eq 'failed' -and $r.Reason -match 'master does not contain aaaaaaa|master does not contain' -and -not ($script:Runs | Where-Object { $_ -like 'Release.ps1*' })) 'act: promotion exited 0 but master lacks the commit: no release'
    $script:MasterHas = 0

    # release-only: master already has G, Promote-Develop.ps1 is never called and the release still runs
    $script:RelList = '[{"tagName":"v0.1.0-rc.67","isDraft":false}]'
    $ctx = @{ Tag = 'v0.1.0-rc.66'; GSha = $sha; ReleaseOnly = $true }
    $script:MasterHas = 0
    $r = Act
    Check ($r.Outcome -eq 'released' -and -not ($script:Runs | Where-Object { $_ -like 'Promote-Develop*' }) -and ($script:Runs | Where-Object { $_ -like 'Release.ps1 -Channel rc*' }) -and $script:Runs[0] -eq "wt $sha") 'act: release-only never runs Promote-Develop.ps1 and runs Release.ps1 from origin/master'
    $script:Drift = Bad @('drift gate: 1 blocking strike')
    $r = Act
    Check ($r.Outcome -eq 'failed' -and $r.Reason -match 'drift gate refused the release' -and -not ($script:Runs | Where-Object { $_ -like 'Release.ps1*' })) 'act: release-only is refused by the drift gate'
    $script:Drift = Ok
    $script:MasterHas = 1
    Check ((Act).Outcome -eq 'failed' -and -not ($script:Runs | Where-Object { $_ -like 'Release.ps1*' })) 'act: release-only still requires master to contain G'
    $script:MasterHas = 0
    $ctx = @{ Tag = 'v0.1.0-rc.66'; GSha = $sha; ReleaseOnly = $false }
    $null = Act
    Check ([bool]($script:Runs | Where-Object { $_ -like 'Promote-Develop*' })) 'act: full path (not on master) runs Promote-Develop.ps1'

    # Promote-Develop.ps1 refuses with exit 6 when there are no What's new notes for the next release: nothing a person can see changed. A skip, not a failure.
    $noNotes = "There are no What's new notes for the release this promotion leads to (the newest entry is v0.1.0-rc.66, the newest release is v0.1.0-rc.66). Run tools\release\Prepare-WhatsNew.ps1, merge its pull request into develop and promote again."
    $script:Release = Ok; $script:RelList = '[{"tagName":"v0.1.0-rc.67","isDraft":false}]'; $script:MasterHas = 0; $script:NewTagHas = 0
    $ctx = @{ Tag = 'v0.1.0-rc.66'; GSha = $sha; ReleaseOnly = $false }
    $script:Promote = Bad @($noNotes) 6
    $r = Act
    Check ($r.Outcome -eq 'skipped' -and $r.Reason -eq 'Nothing a person can see has changed since v0.1.0-rc.66; no release cut.' -and $r.Rc -eq '' -and $r.Previous -eq 'v0.1.0-rc.66' -and $r.GSha -eq $sha -and @($r.Carries).Count -eq 0) 'no notes (promote exit 6): outcome skipped with the plain reason naming the last release'
    Check (-not ($script:Runs | Where-Object { $_ -like 'Release.ps1*' }) -and $script:Cleared -ge 1) 'no notes (promote exit 6): no release is run and the work tree is still cleaned'
    $script:Promote = Bad @($noNotes) 1
    $r = Act
    Check ($r.Outcome -eq 'failed' -and $r.Reason -match '^promote: There are no What''s new notes') 'no notes: the same text with exit 1 stays failed (the exit code decides, not the words)'
    $waiting = "2 What's new note file(s) are still waiting in docs/whatsnew/fragments (a.json, b.json). Run tools\release\Prepare-WhatsNew.ps1, merge the pull request it makes into develop, then promote again."
    $script:Promote = Bad @($waiting) 1
    $r = Act
    Check ($r.Outcome -eq 'failed' -and $r.Reason -match '^promote: 2 What''s new note file\(s\) are still waiting' -and -not ($script:Runs | Where-Object { $_ -like 'Release.ps1*' })) 'waiting notes refusal stays failed'
    $script:Promote = Bad @("Release scope         | OK     | fine | ", "Fidelity attestation | FAIL   | screen x has no fresh attestation | node y", "Promote refused: pre-flight check failed (see table above).") 1
    $r = Act
    Check ($r.Outcome -eq 'failed' -and $r.Reason -match 'Fidelity attestation failed: screen x has no fresh attestation' -and $r.Reason -notmatch 'see table above') 'a refusal names the failing check row, not just see table above'
    foreach ($code in 2, 5, 127, -1) {
        $script:Promote = Bad @('promote said: other refusal') $code
        $r = Act
        Check ($r.Outcome -eq 'failed' -and $r.Reason -eq 'promote: promote said: other refusal') "other promote refusal (exit $code) stays failed"
    }
    # Exit 7 is the completeness check (Invoke-SlotAct names it, and lists the numbered questions when the tail has them): failed, never skipped.
    $script:Promote = Bad @('promote said: other refusal') 7
    $r = Act
    Check ($r.Outcome -eq 'failed' -and $r.Reason -eq 'completeness check refused the promotion: promote: promote said: other refusal' -and -not ($script:Runs | Where-Object { $_ -like 'Release.ps1*' })) 'completeness refusal (exit 7) stays failed and names the completeness check'
    $script:Promote = Bad @('Completeness refused:', '  1. Where does a person click Save?', '  2. Which screen shows it?') 7
    $r = Act
    Check ($r.Outcome -eq 'failed' -and $r.Reason -eq 'completeness check refused the promotion: 1. Where does a person click Save? | 2. Which screen shows it?') 'completeness refusal (exit 7) carries its questions'
    # The real shape of the slot failures of 23 Dec: the question's first line names the item, the last line is the test tool's own text.
    $asked = @('Completeness check: 2 open question(s). Answer each one:', '  1. Which passing test proves BL-1240? [R4:BL-1240] Why: tools/e2e/specs/bb-charts-range.spec.ts failed: Error: No tests found.', 'Make sure that arguments are regular expressions matching test files.', 'You may need to escape symbols like "$" or "*" and quote the arguments. To close: Name an existing spec.', '  2. Which passing test proves BL-7? [R4:BL-7] Why: none', 'To close: Name an existing spec.')
    $why = Get-RunFailure 'prepare notes' ([pscustomobject]@{ Code = 1; Tail = $asked; Last = $asked[-1] })
    Check ($why -like 'prepare notes: completeness check: 1. Which passing test proves BL-1240?*No tests found*| 2. Which passing test proves BL-7?*' -and $why -notlike '*escape symbols*') 'a refused notes step names each completeness question, not the last output line'
    Check ((Get-RunFailure 'prepare notes' ([pscustomobject]@{ Code = 1; Tail = @('1. fetch', 'gh said no'); Last = 'gh said no' })) -eq 'prepare notes: gh said no') 'other numbered output keeps the last line as the reason'
    $script:Promote = Bad @($noNotes) 6
    $null = Act
    Check (-not ($script:Runs | Where-Object { $_ -match 'NoUserVisibleChange' })) 'no notes: the slot never passes -NoUserVisibleChange'
    # Whole run: exit 0, silent, status skipped, one log line, no housekeeping; a failure still exits 1 and prints.
    $x = Run-Slot $goStep -Act { param($c) Invoke-SlotAct $c } -Dir ($script:CurDir = New-StateDir)
    $s = Read-Status $x.Dir
    Check ($x.Code -eq 0 -and -not $x.Text -and $s.outcome -eq 'skipped' -and $s.reason -eq 'Nothing a person can see has changed since v0.1.0-rc.66; no release cut.' -and $s.rc -eq '' -and $s.previous -eq 'v0.1.0-rc.66' -and $s.gSha -eq $sha) 'no notes, whole run: exit 0, silent, status.json skipped with the reason'
    Check ((Get-Content -LiteralPath (Join-Path $x.Dir 'rc-slot.log') -Raw) -match ' skipped Nothing a person can see has changed since v0\.1\.0-rc\.66; no release cut\.' -and @(Get-Content -LiteralPath (Join-Path $x.Dir 'rc-slot.log')).Count -eq 1 -and $script:AfterCalls -eq 0) 'no notes, whole run: logged as skipped, no housekeeping'
    $script:Promote = Bad @($waiting) 1
    $x = Run-Slot $goStep -Act { param($c) Invoke-SlotAct $c } -Dir ($script:CurDir = New-StateDir)
    $s = Read-Status $x.Dir
    Check ($x.Code -eq 1 -and $x.Text -match 'rc slot: failed: promote: 2 What''s new note' -and $s.outcome -eq 'failed') 'waiting notes, whole run: exit 1, printed, status.json failed'
    $script:Promote = Ok
    $src = Get-Content -LiteralPath $script:RcSlotPath -Raw
    $code = [regex]::Replace($src, "(?s)<#.*?#>", "")
    Check (-not (@($code -split "`n" | Where-Object { $_ -match "NoUserVisibleChange" -and $_.TrimStart() -notmatch "^#" }).Count)) "Invoke-RcSlot.ps1: -NoUserVisibleChange appears only in comments and help text"
    $pdSrc = (Get-Content -LiteralPath (Join-Path $here 'Promote-Develop.ps1') -Raw) -replace "`r`n", "`n"
    Check ($pdSrc -match [regex]::Escape('Stop-Here $notesVerdict.Message $(if ($notesVerdict.State -eq ''missing'') { 6 } else { 1 })') -and $script:PromoteNoNotesExit -eq 6) 'Promote-Develop.ps1 exits 6 only for the "missing" notes verdict, the number the slot reads'
    Check ([regex]::Matches($pdSrc, 'Stop-Here [^\n]*\b6\b').Count -eq 1 -and [regex]::Matches($pdSrc, '\bexit 6\b').Count -eq 0) 'Promote-Develop.ps1: exit code 6 is used in exactly one place'

    # the new rc must contain G
    $script:NewTagHas = 1
    $r = Act
    Check ($r.Outcome -eq 'failed' -and $r.Reason -eq 'release finished v0.1.0-rc.67 which does not contain aaaaaaa' -and $r.Rc -eq '') 'act: a new rc that lacks G (Release.ps1 resumed an older version) is failed'
    $script:NewTagHas = 128
    Check ((Act).Outcome -eq 'failed') 'act: a git error on the contains-G check fails closed'
    $script:NewTagHas = 0
    $script:RelList = '[{"tagName":"v0.1.0","isDraft":false}]'
    Check ((Act).Reason -eq 'no new tag') 'act: a stable tag as newest is not a new rc'
    $script:RelList = '[{"tagName":"v0.1.0-rc.67","isDraft":false}]'

    # ---- -Install refusal (Housekeeping's seam), and that dot-sourcing Housekeeping defines functions only
    $self = 'C:\Users\u\src\unravis\tools\release\Invoke-RcSlot.ps1'; $localOk = 'C:\Users\u\AppData\Local'
    $why = Get-RcInstallRefusal -Self $self -LocalAppData $localOk -PackageName '' -Probe { 'redirected' }
    Check ($why -match 'redirected' -and $why -match 'Invoke-RcSlot\.ps1' -and $why -notmatch 'Housekeeping\.ps1' -and $why -match 'rcslot') 'install: refused when the probe says redirected (message names this script and folder)'
    Check ([bool](Get-RcInstallRefusal -Self $self -LocalAppData $localOk -PackageName '' -Probe { 'failed' })) 'install: refused when the probe cannot finish'
    Check ((Get-RcInstallRefusal -Self $self -LocalAppData $localOk -PackageName 'Claude_1.2.3.0_x64__abc' -Probe { 'direct' }) -match 'Claude desktop app') 'install: refused inside the Claude desktop app'
    Check ($null -eq (Get-RcInstallRefusal -Self $self -LocalAppData $localOk -PackageName '' -Probe { 'direct' })) 'install: allowed when the probe sees no redirect'
    $stale = New-StateDir; New-Item -ItemType Directory -Force -Path (Join-Path $stale 'tools\release') | Out-Null
    Check ((Get-RcRepoRefusal $stale) -match 'rc-status\.mjs') 'install: refused for a checkout without the release tooling (27 Dec: the slot pointed at a stale clone)'
    Set-Content -LiteralPath (Join-Path $stale 'tools\release\rc-status.mjs') -Value '//'; Set-Content -LiteralPath (Join-Path $stale 'tools\release\rc-cadence.mjs') -Value '//'
    Check ($null -eq (Get-RcRepoRefusal $stale)) 'install: allowed for a folder that has the release tooling'
    $tmpSelf = 'C:\Users\u\AppData\Local\Temp\claude\abc\sess\Invoke-RcSlot.ps1'
    Check ((Get-RcInstallRefusal -Self $tmpSelf -LocalAppData $localOk -PackageName '' -Probe { 'direct' }) -match 'Temp\\claude folder') 'install: refused from a Temp\claude folder'
    Check ((Test-TempClaudePath 'c:\x\temp\CLAUDE\y.ps1') -and -not (Test-TempClaudePath $self)) 'install: Temp\claude check is case-insensitive and does not hit the checkout'
    $Repo = 'mine'
    $null = Get-RcInstallRefusal -Self $self -LocalAppData $localOk -PackageName '' -Probe { 'direct' }
    Check ($Repo -eq 'mine' -and -not $Install.IsPresent -and -not (Get-Variable -Name Event -ErrorAction SilentlyContinue) -and -not (Get-Variable -Name Worker -ErrorAction SilentlyContinue)) 'install: the Housekeeping parameters do not leak into this script'
    $o = @(& { . (Join-Path $here '..\maint\Housekeeping.ps1'); (Get-Command Get-InstallRefusal -CommandType Function).Name })
    Check ($o.Count -eq 1 -and $o[0] -eq 'Get-InstallRefusal') 'dot-sourcing Housekeeping.ps1 defines functions only (no output, no side effects, no exit)'
    # ---- BL-1214 hand-off (freeze) with git, the promote dry run and node faked: each refusal, and the one success
    $script:H = $null
    function Reset-HandOff {
        param([switch]$Existing, [string]$Head = $sha, [string[]]$Dirty = @(), [switch]$NoCadence, [int]$DryCode = 0, [string[]]$FreezeLines = @('{"frozen":true,"packet":"rc-0-1-0-rc-97-aaaaaaa","version":"0.1.0-rc.97"}'), [int]$FreezeCode = 0)
        $wr = Join-Path (New-StateDir) 'wr'
        $script:H = @{ RefusedCode = 0; RefusedLines = @('{"refused":false}'); RefusedCalls = 0; Wr = $wr; Wt = (Join-Path $wr 'aaaaaaa'); Head = $Head; Dirty = $Dirty; NoCadence = [bool]$NoCadence; DryCode = $DryCode; FreezeLines = $FreezeLines; FreezeCode = $FreezeCode; Scripts = [System.Collections.Generic.List[string]]::new(); Node = [System.Collections.Generic.List[string]]::new(); Added = 0; Unsparse = 0 }
        if ($Existing) { New-Item -ItemType Directory -Force -Path $script:H.Wt | Out-Null; Set-Content -LiteralPath (Join-Path $script:H.Wt '.git') -Value 'gitdir: x'; if (-not $NoCadence) { New-Item -ItemType Directory -Force -Path (Join-Path $script:H.Wt 'tools\release') | Out-Null; Set-Content -LiteralPath (Join-Path $script:H.Wt 'tools\release\rc-cadence.mjs') -Value '//' } }
        $script:Cfg = @{ Repo = 'o/r'; RepoFolder = 'R'; WorkTree = 'W'; NodeDir = 'N'; StateDir = (New-StateDir); Requester = 'x'; DryRun = $false }
        return [pscustomobject]@{ Enabled = $true; Mode = 'packet'; WorkRoot = $wr; FactoryStateDir = 'F' }
    }
    function Invoke-RcGit {
        param([string]$Dir, [string[]]$GitArgs)
        $j = $GitArgs -join ' '
        if ($j -eq 'rev-parse HEAD') { return (Ok @($script:H.Head)) }
        if ($j -eq 'status --porcelain') { return (Ok $script:H.Dirty) }
        if ($j -eq 'worktree prune' -or $j -eq 'fetch --tags --force origin' -or $j -eq 'rev-parse origin/develop' -or $j -like 'ls-tree --name-only origin/develop *') { return (Ok) }
        if ($j -like '-c core.longpaths=true worktree add --detach *') {
            $script:H.Added++; New-Item -ItemType Directory -Force -Path $script:H.Wt | Out-Null; Set-Content -LiteralPath (Join-Path $script:H.Wt '.git') -Value 'gitdir: x'
            if (-not $script:H.NoCadence) { New-Item -ItemType Directory -Force -Path (Join-Path $script:H.Wt 'tools\release') | Out-Null; Set-Content -LiteralPath (Join-Path $script:H.Wt 'tools\release\rc-cadence.mjs') -Value '//' }
            return (Ok)
        }
        if ($j -eq 'sparse-checkout disable' -and $Dir -eq $script:H.Wt) { $script:H.Unsparse++; return (Ok) }
        throw "unexpected git call: $j"
    }
    function Invoke-RcScript { param([string]$Dir, [string]$Script, [string[]]$ScriptArgs) $script:H.Scripts.Add("$(Split-Path -Leaf $Script) $($ScriptArgs -join ' ')"); return [pscustomobject]@{ Code = $script:H.DryCode; Tail = if ($script:H['Table']) { $script:H.Table } else { @('dry') }; Last = 'a hold: freeze until Monday' } }
    function Invoke-RcNode { param([string[]]$NodeArgs, [string]$Dir = '') if ($NodeArgs[1] -eq 'refused') { $script:H.RefusedCalls++; return [pscustomobject]@{ Code = $script:H.RefusedCode; Lines = @($script:H.RefusedLines) } }; $script:H.Node.Add($NodeArgs -join ' '); return [pscustomobject]@{ Code = $script:H.FreezeCode; Lines = $script:H.FreezeLines } }
    $hctx = @{ Tag = 'v0.1.0-rc.96'; GSha = $sha; ReleaseOnly = $false }

    $auto = Reset-HandOff
    $script:H.RefusedCode = 1; $script:H.RefusedLines = @('{"refused":true,"reason":"this commit was refused (promote exit 7); trying it again after later"}')
    $r = Invoke-SlotHandOff $hctx $auto
    Check ($r.Outcome -eq 'skipped' -and $r.Reason -match 'trying it again after' -and $script:H.Scripts.Count -eq 0 -and $script:H.Node.Count -eq 0) 'hand-off: a commit in its refusal cooldown is skipped BEFORE the promote dry run, nothing frozen'
    $auto = Reset-HandOff
    $r = Invoke-SlotHandOff $hctx $auto
    Check ($r.Outcome -eq 'frozen' -and $r.Reason -match 'v0\.1\.0-rc\.97' -and $script:H.Added -eq 1) 'hand-off: new work tree at G, promote dry run, packet frozen'
    Check ($script:H.Unsparse -eq 1) 'hand-off: the new work tree is never sparse (a sparse repository folder makes sparse work trees)'
    Check ($script:H.Scripts.Count -eq 1 -and $script:H.Scripts[0] -eq "Promote-Develop.ps1 -UpTo $sha -DryRun -Repo o/r") 'hand-off: the promotion is checked with -DryRun and nothing else'
    Check ($script:H.Node[0] -match "^tools/release/rc-cadence\.mjs freeze --sha $sha --previous v0\.1\.0-rc\.96 --work-tree .+aaaaaaa --repo o/r --state-dir F$") 'hand-off: freeze gets the snapshot, previous tag, work tree and factory state'
    $auto = Reset-HandOff -Existing
    Check ((Invoke-SlotHandOff $hctx $auto).Outcome -eq 'frozen' -and $script:H.Added -eq 0) 'hand-off: a clean existing tree at G is reused'
    $auto = Reset-HandOff -Existing -Head $sha2
    $r = Invoke-SlotHandOff $hctx $auto
    Check ($r.Outcome -eq 'failed' -and $r.Reason -match 'not a clean tree' -and $script:H.Scripts.Count -eq 0 -and $script:H.Node.Count -eq 0) 'hand-off: an existing tree at another commit is refused, nothing run'
    $auto = Reset-HandOff -Existing -Dirty @(' M a.go')
    Check ((Invoke-SlotHandOff $hctx $auto).Outcome -eq 'failed' -and $script:H.Node.Count -eq 0) 'hand-off: an existing tree with changes is refused'
    $auto = Reset-HandOff -NoCadence
    $r = Invoke-SlotHandOff $hctx $auto
    Check ($r.Outcome -eq 'failed' -and $r.Reason -match 'no tools/release/rc-cadence\.mjs' -and $script:H.Scripts.Count -eq 0) 'hand-off: a snapshot older than BL-1214 is refused'
    $auto = Reset-HandOff -DryCode 6
    $r = Invoke-SlotHandOff $hctx $auto
    Check ($r.Outcome -eq 'skipped' -and $r.Reason -match 'Nothing a person can see' -and $script:H.Node.Count -eq 0) 'hand-off: promote dry run exit 6 is skipped, no packet'
    $auto = Reset-HandOff -DryCode 5
    $r = Invoke-SlotHandOff $hctx $auto
    Check ($r.Outcome -eq 'skipped' -and $r.Reason -match 'hold' -and $script:H.Node.Count -eq 0) 'hand-off: promote dry run exit 5 (hold) is skipped, no packet'
    $auto = Reset-HandOff -DryCode 1
    Check ((Invoke-SlotHandOff $hctx $auto).Outcome -eq 'failed' -and $script:H.Node.Count -eq 0) 'hand-off: any other promote refusal is failed, no packet'
    & {
        $chainRow = @('Requirements chain    | FAIL   | S1 BL-1068 is tagged rc.97 | node x')
        $auto = Reset-HandOff -DryCode 1; $script:H.Table = $chainRow
        function Invoke-ScopeRoll { param($c, [long]$Next, $Refusal) $script:H.Rolled = "$($c.GSha) $Next"; return (New-Refusal 'skipped' 'release scope roll: pull request #12 opened') }
        $r = Invoke-SlotHandOff $hctx $auto
        Check ($script:H.Rolled -eq "$sha 97" -and $r.Outcome -eq 'skipped' -and $r.Reason -match 'pull request #12' -and $script:H.Node.Count -eq 0) 'hand-off: a promote refusal is offered to the scope roll, which answers when it has something to move'
        $auto = Reset-HandOff -DryCode 1; $script:H.Table = $chainRow
        function Invoke-ScopeRoll { param($c, [long]$Next, $Refusal) $no = New-Refusal 'skipped' 'release scope rolled forward: pull request #12 merged'; $no | Add-Member -NotePropertyName Contains -NotePropertyValue ('d' * 40); return $no }
        $r = Invoke-SlotHandOff $hctx $auto
        Check ($r.Outcome -eq 'skipped' -and $r.Contains -eq ('d' * 40)) 'hand-off: a roll merged after a promote refusal is waited for in the same run'
        function Invoke-ScopeRoll { param($c, [long]$Next, $Refusal) $script:H.Rolled = "$($c.GSha) $Next"; return (New-Refusal 'skipped' 'release scope roll: pull request #12 opened') }
        foreach ($line in 'Promote refused: the release scope is not reconciled for 0.1.0-rc.97.', 'Promote refused: the requirements chain is broken for rc.97.', 'Release scope         | FAIL   | 2 items promised to rc.97 are not merged | node x', 'See docs/ci/RELEASE-SCOPE.md.') {
            $auto = Reset-HandOff -DryCode 1; $script:H.Table = @($line)
            $null = Invoke-SlotHandOff $hctx $auto
            Check ($script:H.Rolled -eq "$sha 97") "hand-off: offered to the scope roll: $line"
        }
        $auto = Reset-HandOff -DryCode 1; $script:H.Table = @('Drift gate            | FAIL   | the click matrix moved | node y') + $chainRow
        $r = Invoke-SlotHandOff $hctx $auto
        Check ($r.Outcome -eq 'failed' -and $r.Reason -match 'Drift gate' -and -not $script:H.Rolled) 'hand-off: a scope failure beside another failure is failed with no roll'
        $auto = Reset-HandOff -DryCode 1; $script:H.Table = @('Promote refused: a feature is only partly merged.')
        $r = Invoke-SlotHandOff $hctx $auto
        Check ($r.Outcome -eq 'failed' -and -not $r.Contains -and -not $script:H.Rolled) 'hand-off: a refusal that is not about scope is failed with no roll, also while develop moves'
        $auto = Reset-HandOff -DryCode 2
        $r = Invoke-SlotHandOff $hctx $auto
        Check ($r.Outcome -eq 'failed' -and -not $script:H.Rolled) 'hand-off: a promote check that could not run (exit 2) is failed, no roll'
    }
    $auto = Reset-HandOff -FreezeCode 1 -FreezeLines @('{"frozen":false,"reason":"rc packet rc-x is still open"}')
    $r = Invoke-SlotHandOff $hctx $auto
    Check ($r.Outcome -eq 'failed' -and $r.Reason -match 'freeze refused: rc packet rc-x is still open') 'hand-off: a refused freeze is failed with its reason'
    $auto = Reset-HandOff -FreezeLines @('not json')
    Check ((Invoke-SlotHandOff $hctx $auto).Outcome -eq 'failed') 'hand-off: unreadable freeze output is failed'
    $auto = Reset-HandOff
    $r = Invoke-SlotHandOff @{ Tag = 'v0.1.0-rc.96'; GSha = $sha; ReleaseOnly = $true } $auto
    Check ($r.Outcome -eq 'frozen' -and $script:H.Scripts.Count -eq 0 -and $script:H.Node[0] -match '--release-only$') 'hand-off: release-only skips the promote check and freezes a release-only packet'

    # ---- rolling scope (owner standing policy 20 Dec 2026): a refused scope gate becomes ONE roll pull request, never a weaker gate
    $refusal = New-Refusal 'skipped' 'release scope is not reconciled: BL-1 is promised to rc.97'
    $rctx = @{ Tag = 'v0.1.0-rc.96'; GSha = $sha; ReleaseOnly = $false }
    function Set-Roll { param([string]$Json, [int]$Code = 0, $Auto = [pscustomobject]@{ Enabled = $true; AutoRoll = $true }, [switch]$Dry)
        $script:RollCalls = [System.Collections.Generic.List[string]]::new(); $script:RollOut = [pscustomobject]@{ Code = $Code; Lines = @($Json) }; $script:Auto = $Auto
        $script:Cfg = @{ Repo = 'o/r'; RepoFolder = 'R'; NodeDir = 'N'; StateDir = (New-StateDir); DryRun = [bool]$Dry }
    }
    function Invoke-RcNode { param([string[]]$NodeArgs, [string]$Dir = '') $script:RollCalls.Add("$Dir|$($NodeArgs -join ' ')"); return $script:RollOut }
    $script:InFlightNo = $null; $script:ProductNo = $null
    function Step-InFlight { param($c) $script:RollCalls.Add('inflight'); return $script:InFlightNo }
    function Step-Product { param($c) $script:RollCalls.Add('product'); return $script:ProductNo }
    Set-Roll '{"state":"opened","pr":1,"moves":1}'
    $script:InFlightNo = New-Refusal 'skipped' 'promotion pull request open (promote/abc)'
    $r = Invoke-ScopeRoll $rctx 97 $refusal
    Check ($r.Reason -eq 'promotion pull request open (promote/abc)' -and -not ($script:RollCalls -match 'rc-roll')) 'roll: never while a release is in flight (open promote pull request or held lock)'
    $script:InFlightNo = $null; $script:ProductNo = New-Refusal 'skipped' 'only docs/tests changed since v0.1.0-rc.96'
    Set-Roll '{"state":"opened","pr":1,"moves":1}'
    $r = Invoke-ScopeRoll $rctx 97 $refusal
    Check ($r.Reason -match 'only docs/tests changed' -and -not ($script:RollCalls -match 'rc-roll')) 'roll: never when no product change waits for a release'
    $script:ProductNo = $null
    Set-Roll '{}' -Auto $null
    Check ((Invoke-ScopeRoll $rctx 97 $refusal) -eq $refusal -and $script:RollCalls.Count -eq 0) 'roll: automatic rc off (no rc-auto.json) keeps the refusal, runs nothing'
    Set-Roll '{}' -Auto ([pscustomobject]@{ Enabled = $true; AutoRoll = $false })
    Check ((Invoke-ScopeRoll $rctx 97 $refusal) -eq $refusal -and $script:RollCalls.Count -eq 0) 'roll: "autoRoll": false keeps the refusal'
    Set-Roll '{}' -Dry
    $r = Invoke-ScopeRoll $rctx 97 $refusal
    Check ($r.Outcome -eq 'skipped' -and $r.Reason -match 'rc-roll\.mjs ensure --target 97' -and -not ($script:RollCalls -match 'rc-roll')) 'roll: a dry run says what it would do and runs nothing'
    Set-Roll '{"state":"opened","pr":12,"moves":58}'
    $r = Invoke-ScopeRoll $rctx 97 $refusal
    Check ($r.Outcome -eq 'skipped' -and $r.Reason -match 'pull request #12 opened \(58 item\(s\) to rc\.98\)' -and $script:RollCalls[-1] -eq 'R|tools/release/rc-roll.mjs ensure --target 97 --repo o/r --wait-minutes 30') 'roll: opened is skipped with the pull request, run from the repository folder'
    function Invoke-RcGh { param([string[]]$GhArgs) $script:RollCalls.Add("gh $($GhArgs -join ' ')"); return (Ok @("{`"mergeCommit`":{`"oid`":`"$sha2`"}}")) }
    Set-Roll '{"state":"merged","pr":12,"moves":58}'
    Check ((Invoke-ScopeRoll $rctx 97 $refusal).Reason -match 'merged .* a green develop commit that contains it comes next') 'roll: merged says what comes next'
    $r = Invoke-ScopeRoll $rctx 97 $refusal
    Check ($r.Contains -eq $sha2 -and $script:RollCalls[-1] -eq 'gh pr view 12 -R o/r --json mergeCommit') 'roll: merged names the merge commit the same run waits for'
    function Invoke-RcGh { param([string[]]$GhArgs) return (Bad) }
    Check ((Invoke-ScopeRoll $rctx 97 $refusal).Contains -eq '') 'roll: an unreadable merge commit leaves the retry to the next slot'
    Set-Roll '{"state":"waiting","pr":12,"reason":"fast-build"}'
    Check ((Invoke-ScopeRoll $rctx 97 $refusal).Outcome -eq 'busy') 'roll: checks still running is busy'
    Set-Roll ('{"state":"clean","tip":"' + $sha2 + '"}')
    $r = Invoke-ScopeRoll $rctx 97 $refusal
    Check ($r.Outcome -eq 'skipped' -and $r.Reason -match 'already rolled on develop bbbbbbb; waiting for a green develop run' -and $r.Contains -eq $sha2) 'roll: rolled on develop but not yet green is a skip that says so'
    Set-Roll ('{"state":"clean","tip":"' + $sha + '"}')
    Check ((Invoke-ScopeRoll $rctx 97 $refusal) -eq $refusal) 'roll: nothing to roll at G keeps the real refusal (not rollable: a failed check)'
    Set-Roll '{"state":"blocked","reason":"Designated blockers (not moved; they hold the release): BL-9 (rc.97)","blockers":["BL-9"]}'
    $r = Invoke-ScopeRoll $rctx 97 $refusal
    Check ($r.Outcome -eq 'skipped' -and $r.Reason -match 'designated release blockers hold rc\.97: .*BL-9') 'roll: designated blockers hold the release and are named'
    foreach ($st in 'failed', 'refused') {
        Set-Roll ('{"state":"' + $st + '","reason":"why ' + $st + '"}') -Code 1
        $r = Invoke-ScopeRoll $rctx 97 $refusal
        Check ($r.Outcome -eq 'failed' -and $r.Reason -match "rolling scope ${st}: why $st") "roll: $st is a failed run with its reason"
    }
    Set-Roll 'Error: Cannot find module rc-roll.mjs' -Code 1
    Check ((Invoke-ScopeRoll $rctx 97 $refusal).Outcome -eq 'failed') 'roll: a crashed roll (old checkout without rc-roll.mjs) is failed, never a pass'
    $crash = Get-Content -Raw -LiteralPath (Join-Path $script:Cfg.StateDir 'roll-crash.txt')
    Check (@($script:RollCalls -match 'rc-roll').Count -eq 2 -and $crash -match 'run 1, exit 1' -and $crash -match 'run 2, exit 1' -and $crash -match 'Cannot find module') 'roll: a crash runs once more, not more often, and its output is kept'
    $made = 'made' + 'UpValue123'
    Set-Roll "token: $made`nBearer $made`nhttps://u:$made@host/x`n-----BEGIN PRIVATE KEY-----`n$made`n-----END PRIVATE KEY-----`nlast line" -Code 1
    $null = Invoke-ScopeRoll $rctx 97 $refusal
    $crash = Get-Content -Raw -LiteralPath (Join-Path $script:Cfg.StateDir 'roll-crash.txt')
    Check ($crash -notmatch $made -and $crash -match 'last line' -and $crash -match 'host/x') 'roll: a crash file never keeps a token, a password in a web address or a private key'
    function Invoke-RcNode { param([string[]]$NodeArgs, [string]$Dir = '') $script:RollCalls.Add("$Dir|$($NodeArgs -join ' ')"); if (@($script:RollCalls -match 'rc-roll').Count -eq 1) { return [pscustomobject]@{ Code = 1; Lines = @('}', 'Node.js v22') } }; return $script:RollOut }
    Set-Roll '{"state":"opened","pr":13,"moves":2}'
    $r = Invoke-ScopeRoll $rctx 97 $refusal
    Check ($r.Outcome -eq 'skipped' -and $r.Reason -match 'pull request #13 opened') 'roll: the second run after one crash is used'
    function Invoke-RcNode { param([string[]]$NodeArgs, [string]$Dir = '') $script:RollCalls.Add("$Dir|$($NodeArgs -join ' ')"); return $script:RollOut }

    # ---- release notes through a pull request: waiting note files make ONE whatsnew/<version> pull request; a later slot merges it on green
    Same (Get-NextRcVersion 'v0.1.0-rc.96') '0.1.0-rc.97' 'notes: next rc version'
    Same (Get-NextRcVersion 'v0.1.0') '0.1.1-rc.1' 'notes: next rc after a stable'
    $auto = Reset-HandOff -DryCode 1
    $auto | Add-Member -NotePropertyName AutoRoll -NotePropertyValue $true
    function Invoke-RcScript { param([string]$Dir, [string]$Script, [string[]]$ScriptArgs) $script:H.Scripts.Add("$(Split-Path -Leaf $Script) $($ScriptArgs -join ' ')"); if ($Script -like '*Prepare-WhatsNew.ps1') { return [pscustomobject]@{ Code = $script:H.PrepCode; Tail = @('Pull request: x'); Last = 'Pull request: x' } }; return [pscustomobject]@{ Code = $script:H.DryCode; Tail = if ($script:H['Table']) { $script:H.Table } else { @("What's new            | FAIL   | 3 What's new note file(s) are still waiting in docs/whatsnew/fragment... | pwsh tools/release/Prepare-WhatsNew.ps1", $script:H['ExtraRow']) }; Last = 'waiting' } }
    function Invoke-RcNode { param([string[]]$NodeArgs, [string]$Dir = '') $script:H.Node.Add($NodeArgs -join ' '); return [pscustomobject]@{ Code = 0; Lines = @($script:H.MergeJson) } }
    function Test-ChainOpen { return $true }
    function Step-InFlight { param($c) return $null }
    $script:H.MergeJson = '{"state":"none"}'; $script:H.PrepCode = 0
    $script:H.ExtraRow = 'Requirements chain    | FAIL   | S1 BL-1068 is tagged rc.97 | node x'
    $r = Invoke-SlotHandOff $hctx $auto
    Check ($r.Outcome -eq 'failed' -and $r.Reason -match 'S1 BL-1068' -and -not ($script:H.Scripts -match 'Prepare-WhatsNew')) 'notes: no notes pull request while another release check fails too'
    $script:H.ExtraRow = ''
    # The rows as the real pre-flight table prints them: the cut falls elsewhere once the count has two or three digits.
    $ast = [System.Management.Automation.Language.Parser]::ParseFile((Join-Path $PSScriptRoot 'Preflight-Release.ps1'), [ref]$null, [ref]$null)
    . ([scriptblock]::Create($ast.Find({ param($n) $n -is [System.Management.Automation.Language.FunctionDefinitionAst] -and $n.Name -eq 'Format-PreflightTable' }, $true).Extent.Text))
    foreach ($count in 1, 10, 28, 100) {
        $script:H.Table = @((Format-PreflightTable @([pscustomobject]@{ Name = "What's new"; Status = 'FAIL'; Detail = "$count What's new note file(s) are still waiting in docs/whatsnew/fragments (a.json, b.json)"; Action = 'pwsh tools/release/Prepare-WhatsNew.ps1' }, [pscustomobject]@{ Name = 'Release scope'; Status = 'OK'; Detail = 'fine'; Action = '' })) -split "`n")
        $script:H.Scripts.Clear()
        $r = Invoke-SlotHandOff $hctx $auto
        Check ($r.Outcome -eq 'skipped' -and $script:H.Scripts -match 'Prepare-WhatsNew') "notes: $count waiting note file(s) in the real pre-flight table open the notes pull request"
    }
    $script:H.Remove('Table')
    $r = Invoke-SlotHandOff $hctx $auto
    Check ($r.Outcome -eq 'skipped' -and $r.Reason -match 'whatsnew/0\.1\.0-rc\.97 opened' -and $script:H.Scripts[-1] -eq 'Prepare-WhatsNew.ps1 -Version 0.1.0-rc.97 -Repo o/r' -and -not ($script:H.Node -match 'freeze')) 'notes: waiting note files run Prepare-WhatsNew for the next version, no packet'
    $auto = Reset-HandOff -DryCode 1; $auto | Add-Member -NotePropertyName AutoRoll -NotePropertyValue $true
    $script:H.MergeJson = '{"state":"merged","pr":5}'; $script:H.PrepCode = 0
    $r = Invoke-SlotHandOff $hctx $auto
    Check ($r.Outcome -eq 'skipped' -and $r.Reason -match 'merged \(pull request #5\)' -and -not ($script:H.Scripts -match 'Prepare-WhatsNew')) 'notes: an open notes pull request is merged on green, not made twice'
    $auto = Reset-HandOff -DryCode 1; $auto | Add-Member -NotePropertyName AutoRoll -NotePropertyValue $true
    $script:H.MergeJson = '{"state":"waiting","pr":5}'
    Check ((Invoke-SlotHandOff $hctx $auto).Outcome -eq 'busy') 'notes: checks still running is busy'
    $auto = Reset-HandOff -DryCode 1; $auto | Add-Member -NotePropertyName AutoRoll -NotePropertyValue $true
    $script:H.MergeJson = '{"state":"none"}'; $script:H.PrepCode = 1
    Check ((Invoke-SlotHandOff $hctx $auto).Outcome -eq 'failed') 'notes: a failed Prepare-WhatsNew is failed'

    # ---- release starvation: the whole run against a small moving develop. A note file lands at every stage; the clock is fake.
    # INVARIANT: a commit that is green, holds the next version's notes and has no waiting note file stays freezable whatever lands later.
    . $script:RcSlotPath
    function New-Sim {
        param([string[]]$Land = @())
        $d = New-StateDir; New-Item -ItemType Directory -Force -Path (Join-Path $d 'packets') | Out-Null
        @{ enabled = $true; autoRoll = $true; factoryStateDir = $d; workRoot = (Join-Path $d 'wr') } | ConvertTo-Json | Set-Content -LiteralPath (Join-Path $d 'rc-auto.json')
        $script:S = @{ Dir = $d; Now = [datetime]::new(2026, 12, 22); Commits = [System.Collections.Generic.List[object]]::new(); Land = $Land; Pr = $null; Frozen = @(); Prepares = 0; Merges = 0; Promote = $false; StopAt = $null; ScopeBad = @(); ChainBad = @(); ChainCrash = $false; Roll = ''; RollSha = ''; Rolls = 0; Checked = @() }
    }
    # A merge into develop. Its run takes 10 minutes; a later push replaces the unfinished run of an ordinary commit, not of a notes merge (ci.yml).
    function Push-Sim {
        param([string[]]$Frags, [bool]$Notes, [switch]$NotesMerge, [switch]$Green)
        foreach ($c in $script:S.Commits) { if ($c.GreenAt -gt $script:S.Now -and -not $c.NotesMerge) { $c.GreenAt = [datetime]::MaxValue } }
        $n = $script:S.Commits.Count + 1
        $script:S.Commits.Add([pscustomobject]@{ N = $n; Sha = ('{0:d7}' -f $n) + ('0' * 33); Frags = @($Frags); Notes = $Notes; NotesMerge = [bool]$NotesMerge; At = $script:S.Now; GreenAt = $(if ($Green) { $script:S.Now } else { $script:S.Now.AddMinutes(10) }) })
    }
    function Get-Sim { param([string]$Ref) if ($Ref -eq 'origin/develop') { return $script:S.Commits[-1] } return ($script:S.Commits | Where-Object { $_.Sha -eq $Ref -or $_.Sha.StartsWith($Ref) } | Select-Object -First 1) }
    function Invoke-Land { param([string]$Stage) if ($script:S.Land -contains "$Stage-once") { $script:S.Land = @($script:S.Land | Where-Object { $_ -ne "$Stage-once" }) + $Stage; Invoke-Land $Stage; $script:S.Land = @($script:S.Land | Where-Object { $_ -ne $Stage }); return }; if ($script:S.Land -contains $Stage) { $t = $script:S.Commits[-1]; Push-Sim -Frags (@($t.Frags) + "f$($t.N)-$Stage.json") -Notes $t.Notes } }
    # What can change while a notes try runs: S.StopAt = '<prepare|merge>:<promote|off|time>'.
    function Invoke-SimStop {
        param([string]$After)
        switch ($script:S.StopAt) {
            "${After}:promote" { $script:S.Promote = $true }
            "${After}:off" { Set-Content -LiteralPath (Join-Path $script:S.Dir 'rc-auto.json') -Value '{"enabled":false}' }
            "${After}:time" { $script:S.Now = $script:S.Now.AddMinutes(200) }
        }
    }
    function Get-SlotNow { return $script:S.Now }
    function Wait-RcSeconds { param([int]$Seconds) $script:S.Now = $script:S.Now.AddSeconds($Seconds) }
    function Test-RcCommand { param([string]$Name) return $true }
    function Set-NodePath { }
    function Invoke-RcGh {
        param([string[]]$GhArgs)
        $j = $GhArgs -join ' '
        if ($j -eq 'auth status') { return (Ok) }
        if ($j -like 'run list*') { return (Ok @(ConvertTo-Json -Compress -InputObject @($script:S.Commits | Where-Object { $_.GreenAt -le $script:S.Now } | ForEach-Object { @{ databaseId = $_.N; headSha = $_.Sha; conclusion = 'success' } }))) }
        if ($j -like 'pr list*') { return (Ok @($(if ($script:S.Promote) { '[{"headRefName":"promote/x","createdAt":"' + (Get-UtcStamp) + '"}]' } else { '[]' }))) }
        if ($j -like 'pr view 7 *--json mergeCommit') { return (Ok @("{`"mergeCommit`":{`"oid`":`"$($script:S.RollSha)`"}}")) }
        if ($j -like 'api *lock.json?ref=release-lock') { return (New-LockApi '{"state":"free"}') }
        throw "unexpected gh call: $j"
    }
    function Invoke-RcGit {
        param([string]$Dir, [string[]]$GitArgs)
        $j = $GitArgs -join ' '
        if ($j -like 'tag --list*') { return (Ok @('v0.1.0-rc.96')) }
        if ($j -like 'show -s --format=%ct *') { return (Ok @([string]([datetimeoffset]::new((Get-Sim $GitArgs[-1]).At, [timespan]::Zero)).ToUnixTimeSeconds())) }
        if ($j -like 'merge-base --is-ancestor * origin/develop') { return (Ok) }
        if ($j -like 'merge-base --is-ancestor * origin/master') { return (Bad @() 1) }
        if ($j -match '^merge-base --is-ancestor ([0-9a-f]{40}) ([0-9a-f]{40})$') { if ((Get-Sim $Matches[1]).N -le (Get-Sim $Matches[2]).N) { return (Ok) }; return (Bad @() 1) }
        if ($j -like '*diff --name-only*') { return (Ok @('internal/x/a.go')) }
        if ($j -eq 'rev-parse origin/develop') { return (Ok @($script:S.Commits[-1].Sha)) }
        if ($j -like 'rev-list --first-parent *') { $from = if ($j -match '([0-9a-f]{40})\.\.origin/develop$') { (Get-Sim $Matches[1]).N } else { 0 }; $l = @($script:S.Commits | Where-Object { $_.N -gt $from } | ForEach-Object { $_.Sha }); [array]::Reverse($l); return (Ok $l) }
        if ($j -like 'ls-tree --name-only *') { return (Ok (@('docs/whatsnew/fragments/.gitkeep') + @((Get-Sim $GitArgs[2]).Frags | ForEach-Object { "docs/whatsnew/fragments/$_" }))) }
        if ($j -like 'show *:web/public/releases/notes.json') { $v = if ((Get-Sim ($GitArgs[1] -split ':')[0]).Notes) { '0.1.0-rc.97' } else { '0.1.0-rc.96' }; return (Ok @("{`"releases`":[{`"version`":`"$v`"}]}")) }
        if ($j -eq 'rev-parse HEAD') { return (Ok @((Get-Sim (Split-Path -Leaf $Dir)).Sha)) }
        if ($j -like '*worktree add --detach *') { $w = $GitArgs[-2]; New-Item -ItemType Directory -Force -Path (Join-Path $w 'tools\release') | Out-Null; Set-Content -LiteralPath (Join-Path $w '.git') -Value 'x'; Set-Content -LiteralPath (Join-Path $w 'tools\release\rc-cadence.mjs') -Value '//'; return (Ok) }
        if ($j -like 'fetch *' -or $j -like 'worktree prune' -or $j -like 'sparse-checkout *' -or $j -like 'status *') { return (Ok) }
        throw "unexpected git call: $j"
    }
    function Invoke-RcScript {
        param([string]$Dir, [string]$Script, [string[]]$ScriptArgs)
        if ($Script -like '*Prepare-WhatsNew.ps1') {
            Invoke-Land 'before-prepare'
            $script:S.Prepares++; $script:S.Pr = @{ Covers = @($script:S.Commits[-1].Frags) }
            Invoke-Land 'before-merge'
            Invoke-SimStop 'prepare'
            return [pscustomobject]@{ Code = 0; Tail = @('ok'); Last = 'ok' }
        }
        $c = Get-Sim $ScriptArgs[1]; $script:S.Checked += $c.N
        if ($c.Frags.Count) { return [pscustomobject]@{ Code = 1; Tail = @("$($c.Frags.Count) note file(s) are still waiting in docs/whatsnew/fragment..."); Last = 'refused' } }
        Invoke-Land 'before-freeze'
        return [pscustomobject]@{ Code = 0; Tail = @('ok'); Last = 'ok' }
    }
    function Invoke-RcNode {
        param([string[]]$NodeArgs, [string]$Dir = '')
        $j = $NodeArgs -join ' '
        if ($j -eq '--version') { return (Ok @('v22.23.5')) }
        if ($j -like '*rc-status.mjs*') { if ($script:S.ScopeBad -contains (Get-Sim $NodeArgs[4]).N) { return (Bad @('Blockers without a commit: BL-1') 1) }; return (Ok @('Blockers without a commit: none')) }
        if ($j -like '*check-release-scope.mjs*') { return (Ok) }
        if ($j -like '*requirements/check.mjs*') {
            if ($script:S.ChainCrash) { return (Bad @('Error: Cannot find module') 1) }
            $n = (Get-Sim $NodeArgs[4]).N
            if ($NodeArgs[6] -ne $NodeArgs[4] -or $NodeArgs[8] -ne 'S0,S1,S2,S4,S7') { throw "chain not read at the judged commit: $j" }
            if ($script:S.ChainBad -contains $n) { return (Bad @('S1 BL-1068 is tagged rc.97 in the backlog but is neither in the scope nor deferred', 'rc.97 scope check FAILED: 1 problem(s)') 1) }
            return (Ok @('rc.97 scope check passed'))
        }
        if ($j -like '*rc-roll.mjs ensure*' -and $script:S.Roll -eq 'merged') {
            $script:S.Rolls++; $script:S.Now = $script:S.Now.AddMinutes(10); $t = $script:S.Commits[-1]; Push-Sim -Frags $t.Frags -Notes $t.Notes; $script:S.RollSha = $script:S.Commits[-1].Sha
            Invoke-Land 'after-roll'
            return (Ok @('{"state":"merged","pr":7,"moves":2}'))
        }
        if ($j -like '*rc-roll.mjs ensure*' -and $script:S.Roll) { $script:S.Rolls++; return (Ok @($script:S.Roll)) }
        if ($j -like '*rc-roll.mjs ensure*') { $script:S.Rolls++; return (Ok @('{"state":"failed","reason":"must not run"}')) }
        if ($j -like '*rc-cadence.mjs refused*') { return (Ok @('{"refused":false}')) }
        if ($j -like '*rc-cadence.mjs freeze*') {
            $c = Get-Sim $NodeArgs[3]; $script:S.Frozen += $c; $id = "rc-0-1-0-rc-97-$($c.Sha.Substring(0, 7))"
            New-Item -ItemType Directory -Force -Path (Join-Path $script:S.Dir "packets\$id") | Out-Null
            Invoke-Land 'after-freeze'
            return (Ok @("{`"frozen`":true,`"packet`":`"$id`",`"version`":`"0.1.0-rc.97`"}"))
        }
        if ($j -like '*rc-roll.mjs merge-green*') {
            if (-not $script:S.Pr) { return (Ok @('{"state":"none"}')) }
            $script:S.Now = $script:S.Now.AddMinutes(10); $cov = $script:S.Pr.Covers; $script:S.Pr = $null; $script:S.Merges++
            Push-Sim -Frags @($script:S.Commits[-1].Frags | Where-Object { $_ -notin $cov }) -Notes $true -NotesMerge
            Invoke-Land 'after-merge'
            Invoke-SimStop 'merge'
            return (Ok @('{"state":"merged","pr":5}'))
        }
        throw "unexpected node call: $j"
    }
    function Invoke-SimRun {
        $null = Invoke-SlotRun -Cfg @{ Repo = 'o/r'; RepoFolder = 'R'; WorkTree = 'W'; NodeDir = 'N'; StateDir = $script:S.Dir; Requester = 'x'; DryRun = $false; FactoryStateDir = $script:S.Dir } 6>$null
        return (Get-Content -LiteralPath (Join-Path $script:S.Dir 'status.json') -Raw | ConvertFrom-Json)
    }
    function Test-SimFrozen { return ($script:S.Frozen.Count -eq 1 -and $script:S.Frozen[0].Notes -and $script:S.Frozen[0].Frags.Count -eq 0) }

    foreach ($stage in 'nothing', 'before-prepare', 'after-merge', 'before-freeze', 'after-freeze') {
        New-Sim @($stage); Push-Sim -Frags @('a.json') -Notes $false -Green
        $st = Invoke-SimRun
        Check ($st.outcome -eq 'frozen' -and (Test-SimFrozen) -and $script:S.Prepares -eq 1) "starvation: a note file landing at '$stage' does not hold the rc (one run, one notes pull request)"
    }
    New-Sim @('before-prepare', 'after-merge', 'before-freeze', 'after-freeze'); Push-Sim -Frags @('a.json') -Notes $false -Green
    $st = Invoke-SimRun
    Check ($st.outcome -eq 'frozen' -and (Test-SimFrozen)) 'starvation: a note file landing at all of those stages does not hold the rc'

    # The one stage that makes the merge itself incomplete: tried again at once, and bounded when it happens every time.
    New-Sim @('before-merge'); Push-Sim -Frags @('a.json') -Notes $false -Green
    $st = Invoke-SimRun
    Check ($st.outcome -eq 'skipped' -and $st.reason -match 'more note files landed meanwhile' -and $script:S.Frozen.Count -eq 0 -and $script:S.Prepares -eq 3) 'starvation: a note file inside every notes pull request ends the run after 3 tries, nothing frozen'
    $script:S.Land = @(); $script:S.Now = $script:S.Now.AddMinutes(20)
    $st = Invoke-SimRun
    Check ($st.outcome -eq 'frozen' -and (Test-SimFrozen) -and $script:S.Prepares -eq 4) 'starvation: the next run resumes from there and freezes'

    # Every notes step looks again first: a promotion that opened, the switch or the run's time limit stops the next merge and the next prepare.
    foreach ($why in 'promote', 'off', 'time') {
        New-Sim; Push-Sim -Frags @('a.json') -Notes $false -Green; $script:S.StopAt = "prepare:$why"
        $st = Invoke-SimRun
        Check ($st.outcome -eq 'skipped' -and $script:S.Prepares -eq 1 -and $script:S.Merges -eq 0 -and $script:S.Frozen.Count -eq 0) "notes: '$why' after Prepare-WhatsNew merges nothing"
        New-Sim @('before-merge'); Push-Sim -Frags @('a.json') -Notes $false -Green; $script:S.StopAt = "merge:$why"
        $st = Invoke-SimRun
        Check ($st.outcome -eq 'skipped' -and $script:S.Prepares -eq 1 -and $script:S.Merges -eq 1 -and $script:S.Frozen.Count -eq 0) "notes: '$why' after a merge starts no further try"
    }

    # A broken requirements chain (rc.99, 23 Dec 2026) is found before any notes work, carried forward, and the SAME run goes on to the freeze.
    foreach ($covered in $true, $false) {
        New-Sim; $script:S.Roll = 'merged'; $script:S.ChainBad = @(1)
        if ($covered) { Push-Sim -Frags @() -Notes $true -Green } else { Push-Sim -Frags @('a.json') -Notes $false -Green }; $t0 = $script:S.Now
        $st = Invoke-SimRun
        $want = if ($covered) { 0 } else { 1 }
        Check ($st.outcome -eq 'frozen' -and (Test-SimFrozen) -and $script:S.Rolls -eq 1 -and $script:S.Prepares -eq $want -and $script:S.Checked -notcontains 1 -and ($script:S.Now - $t0).TotalMinutes -lt 60) "chain: a tagged item outside the scope is rolled and the same run freezes (notes already written: $covered)"
    }
    New-Sim @('after-roll'); $script:S.Roll = 'merged'; $script:S.ChainBad = @(1); Push-Sim -Frags @() -Notes $true -Green; $t0 = $script:S.Now
    $st = Invoke-SimRun
    Check ($st.outcome -eq 'frozen' -and (Test-SimFrozen) -and $script:S.Rolls -eq 1 -and $script:S.Checked -notcontains 1 -and ($script:S.Now - $t0).TotalMinutes -lt 60) 'chain: a note file landing right after the roll does not make the run wait for the commit without the roll'
    New-Sim; $script:S.ChainBad = @(1); $script:S.Roll = '{"state":"clean","tip":"' + ('0000001' + '0' * 33) + '"}'; Push-Sim -Frags @('a.json') -Notes $false -Green
    $st = Invoke-SimRun
    Check ($st.outcome -eq 'failed' -and $st.reason -match 'requirements chain is broken for rc\.97: 1 problem\(s\): S1 BL-1068' -and $script:S.Prepares -eq 0) 'chain: a problem the roll cannot carry forward is a failed run that names it, before any notes pull request'
    New-Sim; $script:S.ChainCrash = $true; $script:S.Roll = 'merged'; Push-Sim -Frags @() -Notes $true -Green
    $st = Invoke-SimRun
    Check ($st.outcome -eq 'failed' -and $st.reason -match 'could not judge' -and $script:S.Rolls -eq 0) 'chain: a checker that crashed is never read as a broken chain, and rolls nothing'
    New-Sim; $script:S.Roll = 'merged'; $script:S.ChainBad = 1..20; Push-Sim -Frags @() -Notes $true -Green
    $st = Invoke-SimRun
    Check ($script:S.Frozen.Count -eq 0 -and $script:S.Rolls -le $script:RoundLimit) 'chain: a roll that never helps ends within the round limit, nothing frozen'

    # An older covered commit is offered while newer ones hold note files, whatever keeps landing.
    New-Sim; Push-Sim -Frags @() -Notes $true -NotesMerge -Green; foreach ($i in 1..8) { Push-Sim -Frags @("n$i.json") -Notes $true -Green }
    $st = Invoke-SimRun
    Check ($st.outcome -eq 'frozen' -and $script:S.Frozen[0].N -eq 1 -and $script:S.Prepares -eq 0) 'starvation: the covered commit is frozen although eight newer green commits hold note files'
    # ... but never for a second try, and never an ancestor of a refused one.
    New-Sim; Push-Sim -Frags @() -Notes $true -Green; Push-Sim -Frags @() -Notes $true -NotesMerge -Green; Push-Sim -Frags @('fix.json') -Notes $true -Green
    New-Item -ItemType Directory -Force -Path (Join-Path $script:S.Dir 'packets\rc-0-1-0-rc-97-0000002') | Out-Null
    $st = Invoke-SimRun
    Check ($st.outcome -eq 'frozen' -and $script:S.Frozen[0].N -eq 4 -and (Test-SimFrozen) -and $script:S.Checked -notcontains 1 -and $script:S.Checked -notcontains 2) 'starvation: a commit that already had a packet is not offered again, nor anything older; the fix gets its notes and is frozen'
    New-Sim; Push-Sim -Frags @() -Notes $true -Green; Push-Sim -Frags @('b.json') -Notes $true -Green; $script:S.ScopeBad = @(1)
    $st = Invoke-SimRun
    Check ($st.outcome -eq 'frozen' -and $script:S.Frozen[0].N -eq 3 -and $script:S.Rolls -eq 0 -and $script:S.Prepares -eq 1) 'starvation: an older commit refused by scope starts no roll and is not offered again; the run goes on with the newest green commit and one notes pull request'
    # A covered commit no newer than a set-aside packet cannot hold the fix, even when it is newer than the failed one and never had a packet.
    foreach ($land in 'nothing', 'after-merge') {
        New-Sim @($land); Push-Sim -Frags @() -Notes $true -Green
        $script:S.Now = $script:S.Now.AddMinutes(20); Push-Sim -Frags @() -Notes $true -NotesMerge -Green
        $pkt = Join-Path $script:S.Dir 'packets\rc-0-1-0-rc-97-0000001'; New-Item -ItemType Directory -Force -Path $pkt | Out-Null
        Set-Content -LiteralPath (Join-Path $pkt 'stop') -Value "$($script:S.Now.AddMinutes(20).ToString('yyyy-MM-ddTHH:mm:ss.fffZ')) set aside"
        $script:S.Now = $script:S.Now.AddMinutes(40); Push-Sim -Frags @('fix.json') -Notes $true -Green
        $st = Invoke-SimRun
        Check ($st.outcome -eq 'frozen' -and $script:S.Frozen[0].N -ge 4 -and (Test-SimFrozen) -and $script:S.Checked -notcontains 2) "set aside: an untried covered commit older than the stop is not frozen; the fix is (note file landing at '$land')"
    }
    # An older covered commit whose run never went green is no reason to stop writing notes.
    New-Sim @('before-merge-once'); Push-Sim -Frags @() -Notes $true; Push-Sim -Frags @('b.json') -Notes $true -Green
    $st = Invoke-SimRun
    Check ($st.outcome -eq 'frozen' -and (Test-SimFrozen) -and $script:S.Prepares -eq 2) 'starvation: a covered commit without a green run does not stop the second notes pull request in the same run'
    # Nothing waits for ever, and the switch still stops it.
    New-Sim; Push-Sim -Frags @('a.json') -Notes $false -Green; $t0 = $script:S.Now
    function Step-NotOnMaster { param($c) }
    function Wait-RcSeconds { param([int]$Seconds) $script:S.Now = $script:S.Now.AddSeconds($Seconds); foreach ($c in $script:S.Commits) { if ($c.GreenAt -gt $script:S.Now.AddMinutes(-2)) { $c.GreenAt = [datetime]::MaxValue } } }
    $st = Invoke-SimRun
    Check ($st.outcome -eq 'skipped' -and $script:S.Frozen.Count -eq 0 -and ($script:S.Now - $t0).TotalMinutes -le 60) 'starvation: no green run for the notes commit ends the run within its limit, nothing frozen'
    New-Sim; Push-Sim -Frags @('a.json') -Notes $false -Green
    function Wait-RcSeconds { param([int]$Seconds) $script:S.Now = $script:S.Now.AddMinutes(11); Set-Content -LiteralPath (Join-Path $script:S.Dir 'rc-auto.json') -Value '{"enabled":false}' }
    $st = Invoke-SimRun
    Check ($script:S.Frozen.Count -eq 0) 'starvation: automatic rc switched off during the wait freezes nothing'

    # A fetch that fails once is tried again; other git commands are not.
    . $script:RcSlotPath
    $script:Tries = 0
    function Wait-RcSeconds { param([int]$Seconds) }
    function Invoke-RcNative { param([string]$Exe, [string[]]$CmdArgs, [string]$Dir = '') $script:Tries++; if ($script:Tries -eq 1) { return (Bad) }; return (Ok) }
    Check ((Invoke-RcGit 'x' @('fetch', 'origin')).Code -eq 0 -and $script:Tries -eq 2) 'a fetch that fails once is tried again'
    $script:Tries = 0
    Check ((Invoke-RcGit 'x' @('rev-parse', 'HEAD')).Code -ne 0 -and $script:Tries -eq 1) 'another git command is not tried again'

    $src = Get-Content -LiteralPath $script:RcSlotPath -Raw
    Check ($src -match [regex]::Escape('if ($MyInvocation.InvocationName -ne ''.'')')) 'Invoke-RcSlot.ps1 has the dot-source guard'
    Check ($src -notmatch "'PUT'|'POST'|Write-RemoteLock|--method|-X'") 'Invoke-RcSlot.ps1 has no write call to GitHub (the lock branch is only read)'
    Check ($src -notmatch 'Remove-Item') 'Invoke-RcSlot.ps1 deletes nothing itself'
} catch {
    Write-Host "FAIL  test crashed: $($_.Exception.Message)"; Write-Host $_.ScriptStackTrace; $fail++
} finally {
    if ($base -and (Split-Path -Leaf $base) -like 'rcslot-test-*' -and (Test-Path -LiteralPath $base)) { Remove-Item -LiteralPath $base -Recurse -Force -ErrorAction SilentlyContinue }
}
if ($fail -gt 0) { Write-Host "$fail check(s) failed"; exit 1 }
Write-Host 'all checks passed'
