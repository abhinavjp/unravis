#Requires -Version 7.2
<#
.SYNOPSIS
  Runs the full fidelity gate of one registered screen on one develop commit and sorts the differences. Started by screen-check.mjs (BL-1323).

.DESCRIPTION
  Works in its own private work tree of the commit, builds the demo program the way the release checks do, and runs the gate under a
  machine-wide heavy-work slot at below-normal priority. Leaves report.json, the pictures and triage.json in OutDir and removes the work tree.
  Older runs of the same screen beside OutDir then lose their pictures; the run given as Baseline keeps its own.
  Exit 0 means the check finished, with or without differences. It never writes an attestation.
#>
[CmdletBinding()]
param(
    [Parameter(Mandatory)][string]$RepoFolder,
    [Parameter(Mandatory)][ValidatePattern('^[0-9a-f]{40}$')][string]$Commit,
    [Parameter(Mandatory)][ValidatePattern('^[a-z0-9][a-z0-9-]*$')][string]$Slug,
    [Parameter(Mandatory)][string]$OutDir,
    [Parameter(Mandatory)][string]$CacheDir,
    [string]$Baseline,
    [string]$NodeDir = 'D:\Scratch\node-dl\x\node-v22.23.5-win-x64',
    [string]$GoDir = 'D:\Scratch\go1.27.5\go\bin'
)
$ErrorActionPreference = 'Stop'
function Write-CheckLine([string]$Text) { Write-Host ("{0:u} screen-check: {1}" -f (Get-Date).ToUniversalTime(), $Text) }

$workTree = Join-Path $env:LOCALAPPDATA 'Unravis\release\screen-check\wt'
$mutex = [System.Threading.Mutex]::new($false, 'Local\Unravis-ScreenCheck')
$owned = $false
try { $owned = $mutex.WaitOne(0) } catch [System.Threading.AbandonedMutexException] { $owned = $true }
if (-not $owned) { Write-CheckLine 'another screen check is running'; exit 1 }
$code = 1
try {
    $env:GIT_TERMINAL_PROMPT = '0'; $env:GH_PROMPT_DISABLED = '1'
    Remove-Item Env:UNRAVIS_EXE -ErrorAction SilentlyContinue # Else the check would judge that program, not this commit's.
    (Get-Process -Id $PID).PriorityClass = 'BelowNormal'
    $env:PATH = "$NodeDir;$GoDir;$env:PATH"; $env:GOTOOLCHAIN = 'local'
    if ("$(node --version)".Trim() -ne 'v22.23.5') { throw "node 22.23.5 was not found in $NodeDir" }
    if ("$(go version)" -notmatch 'go1\.27\.5') { throw "go 1.27.5 was not found in $GoDir" }

    # What a broken-off run left behind goes first.
    git -C $RepoFolder worktree remove --force $workTree 2>&1 | Out-Null
    if (Test-Path -LiteralPath $workTree) { Remove-Item -LiteralPath $workTree -Recurse -Force }
    git -C $RepoFolder worktree prune 2>&1 | Out-Null
    New-Item -ItemType Directory -Force -Path (Split-Path $workTree), $OutDir, $CacheDir | Out-Null
    git -C $RepoFolder -c core.hooksPath=NUL -c core.longpaths=true worktree add --detach $workTree $Commit 2>&1 | Out-Null
    if ($LASTEXITCODE -ne 0) { throw 'could not make the work tree' }
    git -C $workTree sparse-checkout disable 2>&1 | Out-Null
    if ($LASTEXITCODE -ne 0) { throw 'git sparse-checkout disable failed in the work tree' }

    . (Join-Path $workTree 'tools\release\ReleaseLib.ps1')
    $ready = Initialize-ReleaseCheck $workTree
    if (-not $ready.Ok -or -not $ready.Exe) { throw "the demo program could not be built: $($ready.Message)" }
    $env:PRECHECK_PLAYWRIGHT = Join-Path $workTree 'tools\uiaudit\node_modules\playwright'

    $reuse = if ($Baseline) { @('--baseline', $Baseline) } else { @() }
    Push-Location $workTree
    try {
        $hs = Join-Path (Split-Path $workTree) 'homestretch.exe'
        $env:CGO_ENABLED = '0'
        go build -o $hs ./cmd/homestretch
        if ($LASTEXITCODE -ne 0) { throw 'the heavy-work limiter could not be built' }
        $env:PREPUSH_HEAVY_WAIT_SECS = '10800'
        Set-Content -LiteralPath (Join-Path $OutDir 'screen-check-run.txt') -Value $Slug
        Write-CheckLine "checking $Slug at $($Commit.Substring(0, 8))"
        # This script's own copy: the commit under check may be older than it.
        $check = Join-Path $PSScriptRoot 'screen-check.mjs'
        do {
            node $check wait-release
            if ($LASTEXITCODE -ne 0) { throw 'a release still runs' }
            node tools/ci/heavy-slot.mjs --hs $hs --what "screen check $Slug" --caller $PID -- node $check when-free -- tools/prototypes/fidelity-gate.mjs --gate $Slug --built-exe $ready.Exe --out $OutDir --cache $CacheDir @reuse
            $gate = $LASTEXITCODE
            if ($gate -eq 75) { Write-CheckLine 'a release started first; the slot was given back' }
        } while ($gate -eq 75)
        # 0 is clean and 1 is differences found; anything else (no slot, cut off, a crash) is not a finished check.
        if ($gate -notin 0, 1 -or -not (Test-Path -LiteralPath (Join-Path $OutDir 'report.json'))) { throw "the gate did not finish (exit $gate)" }
        node tools/prototypes/gate/triage.mjs $OutDir --out (Join-Path $OutDir 'triage.json')
        if ($LASTEXITCODE -notin 0, 1) { throw "the differences could not be sorted (exit $LASTEXITCODE)" }
        $old = if ($Baseline) { @('--baseline', $Baseline) } else { @() }
        node $check drop-superseded --out $OutDir @old
        if ($LASTEXITCODE -ne 0) { Write-CheckLine 'older pictures could not be removed; the check itself is finished' }
    } finally { Pop-Location }
    $code = 0
} catch {
    Write-CheckLine "error: $($_.Exception.Message)"
} finally {
    git -C $RepoFolder worktree remove --force $workTree 2>&1 | Out-Null
    if (Test-Path -LiteralPath $workTree) { Remove-Item -LiteralPath $workTree -Recurse -Force -ErrorAction SilentlyContinue }
    git -C $RepoFolder worktree prune 2>&1 | Out-Null
    $mutex.ReleaseMutex()
}
exit $code
