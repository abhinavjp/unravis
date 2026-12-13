#Requires -Version 7.3
<#
.SYNOPSIS
  Prepares the What's new notes as soon as notes are waiting on develop, so the slow step is not left to release time.

.DESCRIPTION
  One idempotent pass, safe to run as often as you like (after merging a pull request that carries note files, from a scheduler, by hand):
    1. Fetches the base branch and counts the note files waiting in docs/whatsnew/fragments.
    2. Stops when none are waiting, when a What's new pull request is already open, or when a release holds the release lock.
    3. Otherwise runs tools/release/Prepare-WhatsNew.ps1 (notes made of words only skip the build; pictures need it) at below-normal priority.
  Nothing is merged. A second copy running on this PC at the same time is refused. -DryRun says what it would do and does nothing.
  It does not start itself: run it after a merge or from a scheduler. docs/whatsnew/README.md.

.PARAMETER Base     Branch the notes are made for. Default develop.
.PARAMETER Repo     owner/name. Default abhinavjp/unravis.
.PARAMETER DryRun   Decide and print only.
#>
[CmdletBinding()]
param([string]$Base = 'develop', [string]$Repo = 'abhinavjp/unravis', [switch]$DryRun)
$ErrorActionPreference = 'Stop'
. (Join-Path $PSScriptRoot 'ReleaseLib.ps1')
$repoRoot = (Resolve-Path -LiteralPath (Join-Path $PSScriptRoot '..\..')).Path
foreach ($t in 'git', 'gh') { if (-not (Get-Command $t -ErrorAction SilentlyContinue)) { Write-Host "$t is needed and was not found." -ForegroundColor Red; exit 1 } }
$mutex = $null
try {
    $mutex = [System.Threading.Mutex]::new($false, 'Local\Unravis-WhatsNewWatch')
    if (-not $mutex.WaitOne(0)) { Write-Host 'Another What''s new watch is running on this PC. Nothing started.'; exit 0 }
    & git -C $repoRoot fetch origin $Base --quiet
    if ($LASTEXITCODE -ne 0) { Write-Host "git fetch of $Base failed." -ForegroundColor Red; exit 1 }
    $waiting = @(& git -C $repoRoot ls-tree --name-only "origin/$Base" 'docs/whatsnew/fragments/' | Where-Object { $_ -like '*.json' }).Count
    $open = 0
    $prs = & gh pr list --repo $Repo --state open --base $Base --json headRefName --limit 100 2>$null
    if ($LASTEXITCODE -ne 0) { Write-Host 'gh could not list the open pull requests. Nothing started.' -ForegroundColor Red; exit 1 }
    $open = @(($prs | ConvertFrom-Json) | Where-Object { $_.headRefName -like 'whatsnew/*' }).Count
    $held = $false; $unknown = $false
    try {
        $status = (& pwsh -NoProfile -File (Join-Path $PSScriptRoot 'Release.ps1') -Status -Json 2>$null) -join "`n" | ConvertFrom-Json
        if ($status.LockError) { $unknown = $true } elseif ($status.Lock -and $status.Lock.state -eq 'held') { $held = $true }
    } catch { $unknown = $true }
    $decision = Get-WhatsNewWatchDecision $waiting $open $held $unknown
    Write-Host $decision.Reason
    if (-not $decision.Run -or $DryRun) { if ($decision.Run) { Write-Host '(Dry run: would run Prepare-WhatsNew.ps1.)' }; exit 0 }
    try { (Get-Process -Id $PID).PriorityClass = 'BelowNormal' } catch { }
    & pwsh -NoProfile -File (Join-Path $PSScriptRoot 'Prepare-WhatsNew.ps1') -Base $Base -Repo $Repo
    exit $LASTEXITCODE
} finally { if ($mutex) { try { $mutex.ReleaseMutex() } catch { }; $mutex.Dispose() } }
