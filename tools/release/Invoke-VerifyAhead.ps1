#Requires -Version 7.2
<#
.SYNOPSIS
  Runs the slow, tree-pure release checks on the newest green develop commit BEFORE anyone asks for a release, so Promote-Develop.ps1 and
  Release.ps1 find the pass already stored and only look it up.

.DESCRIPTION
  A release is checked on a tree that is not the develop tree: the promotion adds one commit with the rebuilt web files (web/dist,
  cmd/unravis-setup/ui, cmd/unravis-lite/ui), and Release.ps1 judges that tree. A pass stored for the plain develop tree can therefore
  never be found by the release. This script builds the same tree: it checks out the commit in a private work tree, rebuilds the three
  generated folders with the pinned Node (check-dist proves a release's folders equal a fresh build, so the bytes are the same), commits
  them locally (never pushed) and runs the completeness check and the click matrix there. Both store their pass under that tree's hash
  (Get-CachedTreeVerdict in ReleaseLib.ps1, record in the shared git folder). If the release's tree is byte for byte the same, its checks
  hit and take seconds; if anything differs (a different commit date, a different file) the key differs and the release runs the check
  itself, exactly as before. Nothing here can make a release pass: the evidence is looked up by the hash of what is being released.

  One pass is idempotent: the same commit again does nothing. It does not merge, push, tag or promote anything. It runs at below-normal
  priority, one at a time (a mutex), never while a release holds the lock, and removes its work tree when it is done.

.PARAMETER Repo        GitHub repository (default abhinavjp/unravis).
.PARAMETER RepoFolder  The checkout whose git folder holds the stored passes: the one Release.ps1 and Promote-Develop.ps1 run from.
.PARAMETER Commit      Commit to verify (default: the newest develop commit whose ci.yml push run succeeded).
.PARAMETER WorkTree    Private work tree (default %LOCALAPPDATA%\Unravis\release\verify-ahead\wt: under the same folder tree as a release's work trees, so the
                       Playwright the specs use is found the same way, in %LOCALAPPDATA%\node_modules). Created and removed by this script.
.PARAMETER NodeDir     Folder of the pinned node.exe (default D:\Scratch\node-dl\x\node-v22.23.5-win-x64), put first on PATH.
.PARAMETER GoDir       Folder of the go.exe 1.27.5 the release checks need; put first on PATH
.PARAMETER Force       Run again even when this commit was verified before (the stored passes still make the checks themselves instant).
.PARAMETER DryRun      Say what would run; change nothing.
#>
[CmdletBinding()]
param(
    [string]$Repo = 'abhinavjp/unravis',
    [string]$RepoFolder = '',
    [string]$Commit = '',
    [string]$WorkTree = '',
    [string]$NodeDir = 'D:\Scratch\node-dl\x\node-v22.23.5-win-x64',
    [string]$GoDir = 'D:\Scratch\go1.27.5\go\bin',
    [switch]$Force,
    [switch]$DryRun
)
$ErrorActionPreference = 'Stop'
$script:Gen = @('web/dist', 'cmd/unravis-setup/ui', 'cmd/unravis-lite/ui')

# What is left to do for a commit: 'none' when its record says both checks passed, else 'run'. Pure, so it is tested without a build.
function Get-VerifyAheadDecision([object]$Record, [string]$Sha, [bool]$Force) {
    if ($Force) { return 'run' }
    if ($Record -and "$($Record.g)" -eq $Sha -and $Record.completeness.ok -and $Record.click.ok) { return 'none' }
    return 'run'
}

# A private work tree of the commit with every file in it. One added from a sparse checkout (the factory runtime is one) starts sparse, without web/.
function New-VerifyAheadWorkTree([string]$Folder, [string]$Path, [string]$Sha) {
    git -C $Folder -c core.hooksPath=NUL -c core.longpaths=true worktree add --detach $Path $Sha 2>&1 | Out-Null
    if ($LASTEXITCODE -ne 0) { throw 'could not make the work tree' }
    git -C $Path sparse-checkout disable 2>&1 | Out-Null
    if ($LASTEXITCODE -ne 0) { throw 'git sparse-checkout disable failed in the work tree' }
}

function Write-VerifyLine([string]$Text) { Write-Host ("{0:u} verify-ahead: {1}" -f (Get-Date).ToUniversalTime(), $Text) }

if ($MyInvocation.InvocationName -ne '.') {
    if (-not $IsWindows) { Write-Host 'Windows only.'; exit 0 }
    $mutex = [System.Threading.Mutex]::new($false, 'Local\Unravis-VerifyAhead')
    if (-not $mutex.WaitOne(0)) { Write-VerifyLine 'another pass is running'; exit 0 }
    $wtMade = $false; $folder = $null
    try {
        $env:GIT_TERMINAL_PROMPT = '0'; $env:GH_PROMPT_DISABLED = '1'
        $folder = if ($RepoFolder) { [IO.Path]::GetFullPath($RepoFolder) } else { "$(git -C $PSScriptRoot rev-parse --show-toplevel)".Trim() }
        if (-not (Test-Path -LiteralPath $folder -PathType Container)) { throw "no repository at $folder" }
        $common = "$(git -C $folder rev-parse --path-format=absolute --git-common-dir)".Trim()
        $recordFile = Join-Path $common 'unravis-verify-ahead.json'
        git -C $folder fetch --quiet origin develop 2>&1 | Out-Null
        if ($LASTEXITCODE -ne 0) { throw 'git fetch failed' }

        # A release holds the lock: this PC is busy with it; nothing to verify ahead now (and the checks would compete for the CPU).
        $lockScript = Join-Path $folder 'tools\release\Release.ps1'
        if (Test-Path -LiteralPath $lockScript) {
            $st = $null
            try { $st = (& pwsh -NoProfile -File $lockScript -Status -Json 2>$null | Out-String | ConvertFrom-Json) } catch { $st = $null }
            if (-not $st -or "$($st.Lock.state)" -eq 'held' -or $st.LockError) { Write-VerifyLine "release lock is held or unreadable; not started"; exit 0 }
        }

        $sha = $Commit
        if (-not $sha) {
            $sha = "$(gh run list --repo $Repo --workflow ci.yml --branch develop --event push --status success --limit 1 --json headSha --jq '.[0].headSha')".Trim()
            if ($sha -notmatch '^[0-9a-f]{40}$') { throw 'no green develop run found' }
        }
        $sha = "$(git -C $folder rev-parse --verify "$sha^{commit}")".Trim()
        git -C $folder merge-base --is-ancestor $sha origin/develop 2>$null
        if ($LASTEXITCODE -ne 0) { throw "$($sha.Substring(0,8)) is not on origin/develop" }
        $record = $null; if (Test-Path -LiteralPath $recordFile) { try { $record = Get-Content -LiteralPath $recordFile -Raw | ConvertFrom-Json } catch { $record = $null } }
        if ((Get-VerifyAheadDecision $record $sha ([bool]$Force)) -eq 'none') { Write-VerifyLine "$($sha.Substring(0,8)) already verified (tree $($record.finalTree.Substring(0,12)))"; exit 0 }
        if ($DryRun) { Write-VerifyLine "would verify $($sha.Substring(0,8))"; exit 0 }

        (Get-Process -Id $PID).PriorityClass = 'BelowNormal'
        $env:PATH = "$NodeDir;$env:PATH"
        $nodeVersion = "$(node --version)".Trim()
        if ($nodeVersion -ne 'v22.23.5') { throw "node is $nodeVersion; the web files are built with v22.23.5 (NodeDir)" }
        if ((Test-Path -LiteralPath (Join-Path $GoDir 'go.exe')) -and (& (Join-Path $GoDir 'go.exe') version) -match 'go1\.27\.5') { $env:PATH = "$GoDir;$env:PATH" }
        else { throw "go 1.27.5 was not found in $GoDir; the release checks run Go tests with GOTOOLCHAIN=local" }
        $clock = [Diagnostics.Stopwatch]::StartNew()
        if (-not $WorkTree) { $WorkTree = Join-Path $env:LOCALAPPDATA 'Unravis\release\verify-ahead\wt' }

        # 1. a private work tree of the commit, hooks off (a hook of the shared clone must not run here).
        if (Test-Path -LiteralPath $WorkTree) { git -C $folder worktree remove --force $WorkTree 2>&1 | Out-Null; Remove-Item -LiteralPath $WorkTree -Recurse -Force -ErrorAction SilentlyContinue }
        git -C $folder worktree prune 2>&1 | Out-Null
        New-Item -ItemType Directory -Force -Path (Split-Path $WorkTree) | Out-Null
        $wtMade = $true
        New-VerifyAheadWorkTree $folder $WorkTree $sha

        # 2. the generated web files, as the promotion makes them, committed locally so the tree is the tree a release will judge.
        Push-Location (Join-Path $WorkTree 'web')
        try {
            & npm ci --prefer-offline --no-audit --no-fund 2>&1 | Out-Null
            if ($LASTEXITCODE -ne 0) { throw 'npm ci failed in web' }
            & npm run build 2>&1 | Out-Null
            if ($LASTEXITCODE -ne 0) { throw 'npm run build failed in web' }
        } finally { Pop-Location }
        $buildSecs = [int]$clock.Elapsed.TotalSeconds
        & git -C $WorkTree add -A -- @script:Gen
        git -C $WorkTree -c core.hooksPath=NUL -c user.name=verify-ahead -c user.email=verify-ahead@localhost -c commit.gpgsign=false commit --quiet --allow-empty -m "Rebuild web files for promotion (verify-ahead, local only)" 2>&1 | Out-Null
        $finalTree = "$(git -C $WorkTree rev-parse 'HEAD^{tree}')".Trim()

        # 3. the checks of that release tree. Their own pass store does the remembering.
        . (Join-Path $WorkTree 'tools\release\ReleaseLib.ps1')
        $t0 = $clock.Elapsed.TotalSeconds
        $cv = Get-CompletenessVerdict $WorkTree
        $t1 = $clock.Elapsed.TotalSeconds
        $cm = Get-ClickMatrixVerdict $WorkTree
        $t2 = $clock.Elapsed.TotalSeconds
        $rec = [ordered]@{
            at = (Get-Date).ToUniversalTime().ToString('o'); g = $sha; finalTree = $finalTree
            completeness = [ordered]@{ ok = [bool]$cv.Ok; seconds = [int]($t1 - $t0); message = "$($cv.Message)".Split("`n")[0] }
            click = [ordered]@{ ok = [bool]$cm.Ok; seconds = [int]($t2 - $t1); message = "$($cm.Message)".Split("`n")[0] }
            buildSeconds = $buildSecs; totalSeconds = [int]$clock.Elapsed.TotalSeconds
        }
        ($rec | ConvertTo-Json -Depth 4) | Set-Content -LiteralPath $recordFile -Encoding utf8
        Write-VerifyLine ("{0}: completeness {1} ({2}s), click matrix {3} ({4}s), web build {5}s, tree {6}" -f $sha.Substring(0, 8),
            $(if ($cv.Ok) { 'pass' } else { 'FAIL' }), $rec.completeness.seconds, $(if ($cm.Ok) { 'pass' } else { 'FAIL' }), $rec.click.seconds, $buildSecs, $finalTree.Substring(0, 12))
        if (-not ($cv.Ok -and $cm.Ok)) { Write-VerifyLine "$($cv.Message)`n$($cm.Message)"; exit 1 }
        exit 0
    } catch {
        Write-VerifyLine "error: $($_.Exception.Message)"
        exit 1
    } finally {
        if ($wtMade -and $folder) {
            git -C $folder worktree remove --force $WorkTree 2>&1 | Out-Null
            if (Test-Path -LiteralPath $WorkTree) { Remove-Item -LiteralPath $WorkTree -Recurse -Force -ErrorAction SilentlyContinue }
            git -C $folder worktree prune 2>&1 | Out-Null
        }
        try { $mutex.ReleaseMutex() } catch { }
    }
}
