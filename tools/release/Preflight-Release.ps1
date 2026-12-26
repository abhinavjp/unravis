<#
.SYNOPSIS
  One-pass deterministic pre-flight for a release (Q19).

.DESCRIPTION
  Runs all release-readiness checks WITHOUT stopping at the first failure, never starts Playwright or a test run,
  and never writes outside a temp directory and Go's build cache. Every check but one only reads and is quick. 'Markers in the programs' builds the two
  programs of the exact commit in a temp directory (about 15 s, up to 19 minutes with an empty build cache).
  Prints ONE summary table (GATE | OK/FAIL/INFO | what is wrong | exact action).
  Exit 0 when no check is FAIL; exit 1 when any check is FAIL; exit 2 when preflight itself could not run.
  Exit 6 when the ONLY FAIL is "there are no What's new notes" (nothing waiting, nothing newer than the newest release: nothing a person
  can see changed). Still a refusal; Promote-Develop.ps1 reads it so the rc slot can record a skip instead of a failure.
#>
[CmdletBinding()]
param(
    [string]$Version = '',
    [string]$Ref = '',
    [string]$Repo = 'abhinavjp/unravis',
    [string]$NoUserVisibleChange = '',
    [switch]$Json,
    [string]$Root = '',
    # The tree being judged when it is not the checkout this script runs from (a frozen release candidate judged by the factory runtime's current tooling).
    # Only the checks that READ that tree's files use it (drift, markers in sources); every checker stays this checkout's own. Do not pass -Root for this: it would
    # switch the checkers to the frozen tree's copies, and the runtime is a sparse checkout that has no web, cmd or internal folders.
    [string]$JudgedRoot = '',
    [hashtable]$CheckOverrides = $null,
    [int]$TimeoutSeconds = 120,
    [string]$LockId = ''
)

$ErrorActionPreference = 'Stop'
$DistNodeVersion = '22.23.5'

function New-GateResult([string]$Name, [string]$Status, [string]$Detail = '', [string]$Action = '') {
    return [pscustomobject]@{
        Name   = $Name
        Status = $Status
        Detail = $Detail
        Action = $Action
    }
}

# ReleaseLib.ps1 (loaded before any gate runs) owns the bounded run: a program, or a child of it that keeps the output open, cannot hang preflight.
function Invoke-ExternalWithTimeout {
    param(
        [string]$FilePath,
        [string[]]$Arguments = @(),
        [string]$WorkingDirectory = '',
        [int]$TimeoutSec = 120
    )
    $r = Invoke-BoundedProcess -Step 'preflight' -FilePath $FilePath -Arguments $Arguments -WorkingDirectory $WorkingDirectory -TimeoutSeconds $TimeoutSec
    # The node checks only read. One of them running out of time says the machine is busy, not that the release is wrong (rc.100, 23 Dec 2026: the completeness check needs
    # 36 to 69 s on a quiet machine), so it gets one longer try. An answer, good or bad, is never asked for again.
    if ($r.TimedOut -and $FilePath -eq 'node') {
        $r = Invoke-BoundedProcess -Step 'preflight' -FilePath $FilePath -Arguments $Arguments -WorkingDirectory $WorkingDirectory -TimeoutSeconds ($TimeoutSec * 3)
    }
    if ($r.TimedOut) {
        return [pscustomobject]@{ ExitCode = 124; StdOut = ''; StdErr = "timed out after $TimeoutSec s on a busy machine; rerun: $FilePath $($Arguments -join ' ')"; TimedOut = $true }
    }
    return [pscustomobject]@{ ExitCode = $r.ExitCode; StdOut = $r.StdOut; StdErr = $r.StdErr; TimedOut = $false }
}

function Read-FileAtRef {
    param([string]$RepoRoot, [string]$Sha, [string]$RelPath, [string]$RepoName, [int]$TimeoutSec)
    $r = Invoke-ExternalWithTimeout -FilePath 'git' -Arguments @('-C', $RepoRoot, 'show', "${Sha}:${RelPath}") -TimeoutSec $TimeoutSec
    if ($r.ExitCode -eq 0) { return $r.StdOut }
    $gh = Get-Command gh -CommandType Application -ErrorAction SilentlyContinue | Select-Object -First 1
    if ($gh -and $RepoName) {
        $g = Invoke-ExternalWithTimeout -FilePath $gh.Source -Arguments @('api', "repos/$RepoName/contents/${RelPath}?ref=$Sha", '-H', 'Accept: application/vnd.github.raw') -TimeoutSec $TimeoutSec
        if ($g.ExitCode -eq 0) { return $g.StdOut }
    }
    return $null
}

function Convert-GlobToRegex([string]$Glob) {
    $norm = ($Glob -replace '\\', '/').TrimStart('/')
    $sb = [System.Text.StringBuilder]::new('^')
    for ($i = 0; $i -lt $norm.Length; $i++) {
        $ch = $norm[$i]
        if ($ch -eq '*') {
            if (($i + 1) -lt $norm.Length -and $norm[$i + 1] -eq '*') {
                if (($i + 2) -lt $norm.Length -and $norm[$i + 2] -eq '/') {
                    $null = $sb.Append('(?:.*/)?')
                    $i += 2
                } else {
                    $null = $sb.Append('.*')
                    $i += 1
                }
            } else {
                $null = $sb.Append('[^/]*')
            }
        } elseif ($ch -eq '?') {
            $null = $sb.Append('[^/]')
        } else {
            $null = $sb.Append([regex]::Escape([string]$ch))
        }
    }
    $null = $sb.Append('$')
    return $sb.ToString()
}

function Test-PreflightTools {
    param([string]$RepoRoot, [string]$Sha, [string]$ExpectedNodeVersion, [int]$TimeoutSec)
    $problems = @()
    $actions = @()

    # 1. Node: a full version must be exactly that one (found anywhere Find-PinnedNode looks); a major-only .nvmrc checks PATH.
    $nodeCmd = Get-Command node -CommandType Application -ErrorAction SilentlyContinue | Select-Object -First 1
    $wantNode = $ExpectedNodeVersion
    $nvmrcPath = Join-Path $RepoRoot '.nvmrc'
    if (Test-Path -LiteralPath $nvmrcPath -PathType Leaf) {
        $nvmVal = (Get-Content -LiteralPath $nvmrcPath -Raw).Trim() -replace '^v', ''
        if ($nvmVal) { $wantNode = $nvmVal }
    } else {
        $nvmAtRef = Read-FileAtRef -RepoRoot $RepoRoot -Sha $Sha -RelPath '.nvmrc' -RepoName '' -TimeoutSec $TimeoutSec
        if ($nvmAtRef) {
            $nvmVal = $nvmAtRef.Trim() -replace '^v', ''
            if ($nvmVal) { $wantNode = $nvmVal }
        }
    }
    if ($wantNode -match '^\d+\.\d+\.\d+$') {
        if (-not (Find-PinnedNode $wantNode)) {
            $onPath = if ($nodeCmd) { (Invoke-ExternalWithTimeout -FilePath $nodeCmd.Source -Arguments @('--version') -TimeoutSec $TimeoutSec).StdOut.Trim() } else { 'none' }
            $problems += "Node $wantNode not found (PATH has $onPath)"
            $actions += "Install Node $wantNode or set UNRAVIS_NODE_DIR to its folder"
        }
    } elseif (-not $nodeCmd) {
        $problems += 'node is not on PATH'
        $actions += "Install Node $wantNode and put it on PATH"
    } else {
        $nv = Invoke-ExternalWithTimeout -FilePath $nodeCmd.Source -Arguments @('--version') -TimeoutSec $TimeoutSec
        $actualNode = ($nv.StdOut -replace '^v', '').Trim()
        if (-not $actualNode) {
            $problems += 'node --version returned empty'
            $actions += "Ensure Node $wantNode is working on PATH"
        } elseif ($wantNode -match '^\d+$') {
            if (($actualNode -split '\.')[0] -ne $wantNode) {
                $problems += "node is $actualNode (expected major $wantNode)"
                $actions += "Switch Node to $wantNode (nvm use $wantNode)"
            }
        } else {
            $problems += "node is $actualNode (expected $wantNode)"
            $actions += "Switch Node to $wantNode (nvm use $wantNode)"
        }
    }

    # 2. Go version >= go.mod go line, FIRST on PATH
    $goCmd = Get-Command go -CommandType Application -ErrorAction SilentlyContinue | Select-Object -First 1
    $goModText = if (Test-Path -LiteralPath (Join-Path $RepoRoot 'go.mod') -PathType Leaf) {
        Get-Content -LiteralPath (Join-Path $RepoRoot 'go.mod') -Raw
    } else {
        Read-FileAtRef -RepoRoot $RepoRoot -Sha $Sha -RelPath 'go.mod' -RepoName '' -TimeoutSec $TimeoutSec
    }
    $minGo = $null
    if ($goModText -and $goModText -match '(?m)^go\s+(\d+\.\d+(?:\.\d+)?)') {
        $minGo = $Matches[1]
    }
    if (-not $goCmd) {
        $problems += 'go is not on PATH'
        $actions += $(if ($minGo) { "Install Go >= $minGo first on PATH" } else { 'Install Go first on PATH' })
    } else {
        $gv = Invoke-ExternalWithTimeout -FilePath $goCmd.Source -Arguments @('version') -TimeoutSec $TimeoutSec
        if ($gv.ExitCode -ne 0 -or $gv.StdOut -notmatch 'go(\d+\.\d+(?:\.\d+)?)') {
            $problems += "go version failed at $($goCmd.Source)"
            $actions += 'Put a working Go toolchain first on PATH'
        } elseif ($minGo) {
            $actualGo = $Matches[1]
            $vActual = [version]($(if (($actualGo -split '\.').Count -eq 2) { "$actualGo.0" } else { $actualGo }))
            $vMin = [version]($(if (($minGo -split '\.').Count -eq 2) { "$minGo.0" } else { $minGo }))
            if ($vActual -lt $vMin) {
                $problems += "first go on PATH is $actualGo ($($goCmd.Source)), < go.mod $minGo"
                $actions += "Put Go >= $minGo FIRST on PATH"
            }
        }
    }

    # 3. gh logged in
    $ghCmd = Get-Command gh -CommandType Application -ErrorAction SilentlyContinue | Select-Object -First 1
    if (-not $ghCmd) {
        $problems += 'gh is not on PATH'
        $actions += 'Install GitHub CLI (gh) and run: gh auth login'
    } else {
        $gs = Invoke-ExternalWithTimeout -FilePath $ghCmd.Source -Arguments @('auth', 'status') -TimeoutSec $TimeoutSec
        if ($gs.ExitCode -ne 0) {
            $problems += 'gh is not logged in'
            $actions += 'gh auth login'
        }
    }

    if ($problems.Count -gt 0) {
        return New-GateResult 'Tools present' 'FAIL' ($problems -join '; ') ($actions -join '; ')
    }
    return New-GateResult 'Tools present' 'OK' 'node, go (first on PATH), gh auth ok' ''
}

function Test-PreflightLock {
    param([string]$RepoName, [string]$TargetVersion, [int]$TimeoutSec, [string]$LockId = '')
    $dataDir = if ($env:UNRAVIS_RELEASE_DATA) { $env:UNRAVIS_RELEASE_DATA } elseif ($IsWindows) { Join-Path ([Environment]::GetFolderPath('LocalApplicationData')) 'Unravis\release' } else { Join-Path $HOME '.local/share/unravis-release' }
    $problems = @()

    # Local lock read-only check (never create or take the lock)
    if (Test-Path -LiteralPath $dataDir -PathType Container) {
        $lockPath = Join-Path $dataDir 'release.lock'
        if (Test-Path -LiteralPath $lockPath -PathType Leaf) {
            $fs = $null
            try {
                $fs = [System.IO.File]::Open($lockPath, [System.IO.FileMode]::Open, [System.IO.FileAccess]::Read, [System.IO.FileShare]::None)
            } catch {
                $who = ''
                $heldBySelf = $false
                $infoPath = Join-Path $dataDir 'lock-info.json'
                if (Test-Path -LiteralPath $infoPath -PathType Leaf) {
                    try {
                        $i = Get-Content -Raw -LiteralPath $infoPath | ConvertFrom-Json
                        $who = " ($($i.requester), pid $($i.pid), stage $($i.stage))"
                        if ($LockId -and $i.id -and ([string]$i.id -eq $LockId)) {
                            $heldBySelf = $true
                        }
                    } catch {}
                }
                if (-not $heldBySelf) {
                    $problems += "local release.lock is held$who"
                }
            } finally {
                if ($fs) { $fs.Dispose() }
            }
        }
        $state = Get-ReleaseState $dataDir
        if ($state -and $state.version -and @('done', 'withdrawn') -notcontains $state.status) {
            if ($TargetVersion -and $state.version -ne $TargetVersion) {
                $problems += "unfinished release state for $($state.version) (stage '$($state.stage)', $($state.status))"
            }
        }
    }

    # Remote lock read-only check
    $ghCmd = Get-Command gh -CommandType Application -ErrorAction SilentlyContinue | Select-Object -First 1
    if ($ghCmd) {
        $rl = Invoke-ExternalWithTimeout -FilePath $ghCmd.Source -Arguments @('api', "repos/$RepoName/contents/lock.json?ref=$script:ReleaseLockBranch") -TimeoutSec $TimeoutSec
        if ($rl.ExitCode -eq 0 -and $rl.StdOut) {
            try {
                $obj = $rl.StdOut | ConvertFrom-Json
                if ($obj.content) {
                    $rec = [System.Text.Encoding]::UTF8.GetString([Convert]::FromBase64String(([string]$obj.content -replace '\s', ''))) | ConvertFrom-Json
                    $hostId = Get-HostId
                    $alive = [bool]$rec -and ($rec.host -eq $hostId) -and (Test-HolderAlive ([int]$rec.pid) $rec.started)
                    $b = Test-ReleaseLockBusy $rec $hostId (Get-Date) $true $alive
                    $heldBySelf = [bool]$LockId -and [bool]$rec -and ($rec.host -eq $hostId) -and [bool]$rec.id -and ([string]$rec.id -eq $LockId)
                    if ($b.Busy -and -not $heldBySelf) {
                        $problems += "remote release lock held by $($rec.requester) for $($rec.version) ($($b.Reason))"
                    }
                }
            } catch {
                $problems += "remote lock.json unreadable: $($_.Exception.Message)"
            }
        } elseif ($rl.TimedOut) {
            $problems += $rl.StdErr
        }
    }

    if ($problems.Count -gt 0) {
        return New-GateResult 'Release lock free' 'FAIL' ($problems -join '; ') 'pwsh tools/release/Release.ps1 -Status'
    }
    return New-GateResult 'Release lock free' 'OK' 'lock free and no conflicting unfinished release' ''
}

function Test-PreflightDrift {
    param([string]$RepoRoot, [int]$TimeoutSec, [string]$JudgedRoot = '')
    $script = Join-Path $RepoRoot 'tools/release/drift-gate.mjs'
    if (-not (Test-Path -LiteralPath $script -PathType Leaf)) {
        return New-GateResult 'Drift gate' 'FAIL' 'tools/release/drift-gate.mjs not found' 'Restore tools/release/drift-gate.mjs'
    }
    $r = Invoke-ExternalWithTimeout -FilePath 'node' -Arguments (@($script) + @(if ($JudgedRoot) { $JudgedRoot })) -WorkingDirectory $RepoRoot -TimeoutSec $TimeoutSec
    if ($r.ExitCode -eq 0) {
        return New-GateResult 'Drift gate' 'OK' 'no open drift strikes' ''
    }
    $msg = (($r.StdErr + ' ' + $r.StdOut).Trim() -replace '\s+', ' ')
    if ($msg.Length -gt 200) { $msg = $msg.Substring(0, 200) + '...' }
    return New-GateResult 'Drift gate' 'FAIL' $msg 'node tools/release/drift-gate.mjs'
}

function Test-PreflightReleaseScope {
    param([string]$RepoRoot, [string]$TargetVersion, [string]$NowBacklogFile, [string]$BaseBacklogFile, [int]$TimeoutSec)
    if ($TargetVersion -notmatch 'rc\.(\d+)$') {
        return New-GateResult 'Release scope' 'INFO' "stable version ($TargetVersion); rc scope gate skipped" ''
    }
    if (-not $NowBacklogFile -or -not (Test-Path -LiteralPath $NowBacklogFile -PathType Leaf)) {
        return New-GateResult 'Release scope' 'FAIL' 'docs/BACKLOG.md missing at Ref' 'Ensure docs/BACKLOG.md exists on Ref'
    }
    $script = Join-Path $RepoRoot 'tools/release/check-release-scope.mjs'
    $args = @($script, '--target', $TargetVersion, '--backlog', $NowBacklogFile)
    if ($BaseBacklogFile -and (Test-Path -LiteralPath $BaseBacklogFile -PathType Leaf)) {
        $args += @('--base-backlog', $BaseBacklogFile)
    }
    $r = Invoke-ExternalWithTimeout -FilePath 'node' -Arguments $args -WorkingDirectory $RepoRoot -TimeoutSec $TimeoutSec
    if ($r.ExitCode -eq 0) {
        return New-GateResult 'Release scope' 'OK' "scope reconciled for $TargetVersion" ''
    }
    $msg = (($r.StdErr + ' ' + $r.StdOut).Trim() -replace '\s+', ' ')
    if ($msg.Length -gt 220) { $msg = $msg.Substring(0, 220) + '...' }
    return New-GateResult 'Release scope' 'FAIL' $msg "node tools/release/check-release-scope.mjs --target $TargetVersion"
}

function Test-PreflightRequirementsChain {
    param([string]$RepoRoot, [string]$TargetVersion, [string]$Sha, [string]$ScopeFile, [string]$BacklogFile, [int]$TimeoutSec)
    if ($TargetVersion -notmatch 'rc\.(\d+)$') {
        return New-GateResult 'Requirements chain' 'INFO' "stable version ($TargetVersion); rc chain skipped" ''
    }
    $rcN = $Matches[1]
    if (-not $ScopeFile -or -not (Test-Path -LiteralPath $ScopeFile -PathType Leaf)) {
        return New-GateResult 'Requirements chain' 'FAIL' "docs/requirements/rc-scope.json missing at Ref" "Declare rc.$rcN in docs/requirements/rc-scope.json"
    }
    if (-not $BacklogFile -or -not (Test-Path -LiteralPath $BacklogFile -PathType Leaf)) {
        return New-GateResult 'Requirements chain' 'FAIL' 'docs/BACKLOG.md missing at Ref' 'Ensure docs/BACKLOG.md exists on Ref'
    }
    $script = Join-Path $RepoRoot 'tools/requirements/check.mjs'
    $r = Invoke-ExternalWithTimeout -FilePath 'node' -Arguments @($script, '--rc', $rcN, '--scope', $ScopeFile, '--backlog', $BacklogFile, '--ref', $Sha, '--only', 'S0,S1,S2,S4,S7') -WorkingDirectory $RepoRoot -TimeoutSec $TimeoutSec
    if ($r.ExitCode -eq 0) {
        return New-GateResult 'Requirements chain' 'OK' "S0,S1,S2,S4,S7 passed for rc.$rcN" ''
    }
    $msg = (($r.StdErr + ' ' + $r.StdOut).Trim() -replace '\s+', ' ')
    if ($msg.Length -gt 220) { $msg = $msg.Substring(0, 220) + '...' }
    return New-GateResult 'Requirements chain' 'FAIL' $msg "node tools/requirements/check.mjs --rc $rcN --only S0,S1,S2,S4,S7"
}

function Test-PreflightMarkersInSources {
    param([string]$RepoRoot, [string]$TargetVersion, [string]$ScopeFile, [int]$TimeoutSec, [string]$JudgedRoot = '')
    if ($TargetVersion -notmatch 'rc\.(\d+)$') {
        return New-GateResult 'Markers in sources' 'INFO' "stable version ($TargetVersion); source markers skipped" ''
    }
    $rcN = $Matches[1]
    $script = Join-Path $RepoRoot 'tools/requirements/markers-sources.mjs'
    if (-not (Test-Path -LiteralPath $script -PathType Leaf)) {
        return New-GateResult 'Markers in sources' 'FAIL' 'tools/requirements/markers-sources.mjs missing' 'Restore tools/requirements/markers-sources.mjs'
    }
    $args = @($script, '--rc', $rcN, '--root', $(if ($JudgedRoot) { $JudgedRoot } else { $RepoRoot }), '--json')
    if ($ScopeFile -and (Test-Path -LiteralPath $ScopeFile -PathType Leaf)) {
        $args += @('--scope', $ScopeFile)
    }
    $r = Invoke-ExternalWithTimeout -FilePath 'node' -Arguments $args -WorkingDirectory $RepoRoot -TimeoutSec $TimeoutSec
    if ($r.ExitCode -eq 0) {
        return New-GateResult 'Markers in sources' 'OK' "all rc.$rcN markers present in tracked sources" ''
    }
    if ($r.TimedOut) {
        return New-GateResult 'Markers in sources' 'FAIL' "markers-sources timed out after $TimeoutSec s on a busy machine; rerun" "node tools/requirements/markers-sources.mjs --rc $rcN"
    }
    $detail = ''
    if ($r.StdOut -and $r.StdOut.Trim()) {
        try {
            $parsed = $r.StdOut | ConvertFrom-Json -ErrorAction Stop
            $missing = @($parsed | Where-Object { $_ -and ($_.id -or $_.marker) })
            if ($missing.Count -gt 0) {
                $sample = ($missing | Select-Object -First 4 | ForEach-Object { "$($_.id): $($_.marker)" }) -join '; '
                $detail = "$($missing.Count) missing marker(s): $sample"
            }
        } catch {}
    }
    if (-not $detail) {
        $errPart = (($r.StdErr + ' ' + $r.StdOut).Trim() -replace '\s+', ' ')
        if ($errPart.Length -gt 180) { $errPart = $errPart.Substring(0, 180) + '...' }
        $detail = if ($errPart) { "markers-sources crashed (exit $($r.ExitCode)): $errPart" } else { "markers-sources crashed (exit $($r.ExitCode))" }
    }
    return New-GateResult 'Markers in sources' 'FAIL' $detail "node tools/requirements/markers-sources.mjs --rc $rcN"
}

# BL-1384: rc.106 failed twice at the release step, 40 minutes after the freeze, because its promised text stood in a source file but not in the program the release reads.
# This row builds the programs from the exact commit and asks the release's own question before anything is frozen.
function Test-PreflightMarkersBuilt {
    param([string]$RepoRoot, [string]$Sha, [string]$TargetVersion, [int]$TimeoutSec, [int]$BuildTimeoutSec = 900)
    $name = 'Markers in the programs'
    if ($TargetVersion -notmatch 'rc\.(\d+)$') {
        return New-GateResult $name 'INFO' "stable version ($TargetVersion); built markers skipped" ''
    }
    $rcN = $Matches[1]
    $script = Join-Path $RepoRoot 'tools/requirements/markers-built.mjs'
    if (-not (Test-Path -LiteralPath $script -PathType Leaf)) {
        return New-GateResult $name 'FAIL' 'could not run: tools/requirements/markers-built.mjs missing' 'Restore tools/requirements/markers-built.mjs'
    }
    $again = "node tools/requirements/markers-built.mjs --rc $rcN --ref $Sha"
    # One long limit instead of the short read-only limit with a retry: the first build after a cache cleanup compiles everything.
    $limit = $BuildTimeoutSec + 2 * $TimeoutSec
    $r = Invoke-BoundedProcess -Step 'preflight' -FilePath 'node' -Arguments @($script, '--rc', $rcN, '--ref', $Sha, '--root', $RepoRoot, '--build-timeout', "$BuildTimeoutSec", '--json') -WorkingDirectory $RepoRoot -TimeoutSeconds $limit
    if ($r.TimedOut) {
        return New-GateResult $name 'FAIL' "timed out after $limit s on a busy machine; rerun" $again
    }
    $answer = $null
    try { $answer = $r.StdOut | ConvertFrom-Json -ErrorAction Stop } catch { $answer = $null }
    $complete = $answer -and $answer.sha -eq $Sha -and $null -ne $answer.PSObject.Properties['missing'] -and $null -ne $answer.PSObject.Properties['later']
    if ($complete -and $r.ExitCode -eq 0 -and @($answer.missing).Count -eq 0) {
        $later = @($answer.later).Count
        $tail = if ($later) { "; $later screen text(s) wait for the promotion's web build" } else { '' }
        return New-GateResult $name 'OK' "$($answer.checked) promised text(s) checked in programs built from $($Sha.Substring(0, 9))$tail" ''
    }
    if ($complete -and $r.ExitCode -eq 1 -and @($answer.missing).Count -gt 0) {
        $sample = (@($answer.missing) | Select-Object -First 4 | ForEach-Object { "$($_.id): $($_.marker) ($(if ($_.why) { $_.why } else { "not in the $($_.program) program" }))" }) -join '; '
        return New-GateResult $name 'FAIL' "$(@($answer.missing).Count) promised text(s) missing: $sample" "Correct the marker or its artifact in docs/requirements/rc-scope.json, or ship the text; then $again"
    }
    $why = (($r.StdErr + ' ' + $r.StdOut).Trim() -replace '\s+', ' ')
    # The same words as any other timeout: release-stall.mjs gives such a commit one more try, a refusal gets none.
    if ($r.ExitCode -eq 2 -and $why -match 'did not finish in (\d+) s') {
        return New-GateResult $name 'FAIL' "timed out after $($Matches[1]) s on a busy machine; rerun" $again
    }
    if ($why.Length -gt 220) { $why = $why.Substring(0, 220) + '...' }
    return New-GateResult $name 'FAIL' "could not run (exit $($r.ExitCode)): $why" $again
}

function Test-PreflightUntaggedCommitments {
    param([string]$RepoRoot, [string]$TargetVersion, [string]$ScopeFile, [string]$BacklogFile, [int]$TimeoutSec)
    if ($TargetVersion -notmatch 'rc\.(\d+)$') {
        return New-GateResult 'Untagged commitments' 'INFO' "stable version ($TargetVersion); skipped" ''
    }
    $rcN = $Matches[1]
    if (-not $BacklogFile -or -not (Test-Path -LiteralPath $BacklogFile -PathType Leaf)) {
        return New-GateResult 'Untagged commitments' 'FAIL' 'docs/BACKLOG.md missing at Ref' 'Ensure docs/BACKLOG.md exists on Ref'
    }
    $script = Join-Path $RepoRoot 'tools/requirements/reconcile-untagged.mjs'
    $args = @($script, '--rc', $rcN, '--backlog', $BacklogFile, '--json')
    if ($ScopeFile -and (Test-Path -LiteralPath $ScopeFile -PathType Leaf)) {
        $args += @('--scope', $ScopeFile)
    }
    $r = Invoke-ExternalWithTimeout -FilePath 'node' -Arguments $args -WorkingDirectory $RepoRoot -TimeoutSec $TimeoutSec
    try {
        $parsed = $r.StdOut | ConvertFrom-Json -ErrorAction Stop
        if (-not $parsed.ok) {
            $ids = @($parsed.untaggedInScope | ForEach-Object { $_.id }) -join ', '
            return New-GateResult 'Untagged commitments' 'FAIL' "in rc-scope.json rc.$rcN without rc.$rcN tag in BACKLOG: $ids" "Add rc.$rcN tag in docs/BACKLOG.md or remove from rc-scope.json"
        }
        if ($parsed.mandatoryUntaggedCount -gt 0) {
            return New-GateResult 'Untagged commitments' 'INFO' $parsed.infoText 'Tag for an rc or defer/drop in docs/BACKLOG.md if targeted'
        }
        return New-GateResult 'Untagged commitments' 'OK' "all rc.$rcN scope items tagged; no untagged Must/owner-ask items" ''
    } catch {
        return New-GateResult 'Untagged commitments' 'FAIL' "reconcile-untagged failed (exit $($r.ExitCode)): $($r.StdErr)" "node tools/requirements/reconcile-untagged.mjs --rc $rcN"
    }
}

function Test-PreflightFeatureGroups {
    param([string]$RepoRoot, [string]$Sha, [string]$BacklogFile, [string]$AllowFile, [string]$NotesFile, [string]$NewestTag, [string[]]$FragmentFiles, [int]$TimeoutSec)
    if (-not $BacklogFile -or -not (Test-Path -LiteralPath $BacklogFile -PathType Leaf)) {
        return New-GateResult 'Feature groups' 'INFO' 'docs/BACKLOG.md not on Ref; skipped' ''
    }
    $script = Join-Path $RepoRoot 'tools/release/check-feature-groups.mjs'
    $args = @($script, '--ref', $Sha, '--backlog', $BacklogFile)
    if ($AllowFile -and (Test-Path -LiteralPath $AllowFile -PathType Leaf)) { $args += @('--allow', $AllowFile) }
    if ($NotesFile -and (Test-Path -LiteralPath $NotesFile -PathType Leaf)) {
        $args += @('--notes', $NotesFile)
        if ($NewestTag) { $args += @('--released', $NewestTag) }
    }
    foreach ($ff in $FragmentFiles) {
        if ($ff -and (Test-Path -LiteralPath $ff -PathType Leaf)) { $args += @('--whatsnew', $ff) }
    }
    $r = Invoke-ExternalWithTimeout -FilePath 'node' -Arguments $args -WorkingDirectory $RepoRoot -TimeoutSec $TimeoutSec
    if ($r.ExitCode -eq 0) {
        return New-GateResult 'Feature groups' 'OK' 'no partly merged feature groups' ''
    }
    $msg = (($r.StdErr + ' ' + $r.StdOut).Trim() -replace '\s+', ' ')
    if ($msg.Length -gt 220) { $msg = $msg.Substring(0, 220) + '...' }
    return New-GateResult 'Feature groups' 'FAIL' $msg 'Finish remaining group items or add off-by-default Flag / partial-groups.txt'
}

function Test-PreflightCachedTreeGate {
    param([string]$RepoRoot, [string]$CacheName, [string]$GateName, [string]$WillRunDetail, [string]$ManualCmd)
    $hours = Get-CompletenessCacheHours
    $cache = if ($hours -gt 0) { Get-CompletenessCacheKey $RepoRoot $CacheName } else { $null }
    if ($cache -and (Test-Path -LiteralPath $cache.File -PathType Leaf)) {
        try {
            $records = @(Get-Content -Raw -LiteralPath $cache.File | ConvertFrom-Json -ErrorAction Stop)
            $hit = $records | Where-Object { $_.key -eq $cache.Key } | Select-Object -First 1
            if ($hit) {
                $age = ([DateTime]::UtcNow - [DateTime]::Parse($hit.passedAt, [System.Globalization.CultureInfo]::InvariantCulture, [System.Globalization.DateTimeStyles]::AdjustToUniversal -bor [System.Globalization.DateTimeStyles]::AssumeUniversal)).TotalHours
                if ($age -ge 0 -and $age -lt $hours) {
                    return New-GateResult $GateName 'OK' "cached pass on tree $($cache.Tree) ($([Math]::Round($age * 60)) min ago)" ''
                }
            }
        } catch {}
    }
    return New-GateResult $GateName 'INFO' $WillRunDetail $ManualCmd
}

# BL-1171: the release check judges the whole tree of Blackbox collection expectations (the fast gate judges only the change).
function Test-PreflightBlackboxExpectations {
    param([string]$RepoRoot, [string]$Sha, [int]$TimeoutSec)
    $script = Join-Path $RepoRoot 'tools/ci/check-blackbox-expectations.mjs'
    if (-not (Test-Path -LiteralPath $script -PathType Leaf)) { return New-GateResult 'Blackbox expectations' 'FAIL' 'tools/ci/check-blackbox-expectations.mjs not found' 'Restore tools/ci/check-blackbox-expectations.mjs' }
    $r = Invoke-ExternalWithTimeout -FilePath 'node' -Arguments @($script, '--full', '--ref', $Sha) -WorkingDirectory $RepoRoot -TimeoutSec $TimeoutSec
    if ($r.ExitCode -eq 0) { return New-GateResult 'Blackbox expectations' 'OK' 'every expected collection cell is implemented or a known gap' '' }
    $msg = (($r.StdErr + ' ' + $r.StdOut).Trim() -replace '\s+', ' ')
    if ($msg.Length -gt 600) { $msg = $msg.Substring(0, 600) + '...' }
    return New-GateResult 'Blackbox expectations' 'FAIL' $msg "node tools/ci/check-blackbox-expectations.mjs --full --ref $Sha"
}

# The completeness rules that need no test run (backlog ids in the release notes, partly merged groups, ticked items without proof):
# seconds here instead of half an hour into the promotion.
function Test-PreflightCompletenessStatic {
    param([string]$RepoRoot, [string]$Sha, [int]$TimeoutSec)
    $script = Join-Path $RepoRoot 'tools/completeness/check.mjs'
    if (-not (Test-Path -LiteralPath $script -PathType Leaf)) { return New-GateResult 'Completeness static' 'FAIL' 'tools/completeness/check.mjs not found' 'Restore tools/completeness/check.mjs' }
    $r = Invoke-ExternalWithTimeout -FilePath 'node' -Arguments @($script, '--mode', 'release', '--static', '--head', $Sha, '--root', $RepoRoot) -WorkingDirectory $RepoRoot -TimeoutSec $TimeoutSec
    if ($r.ExitCode -eq 0) { return New-GateResult 'Completeness static' 'OK' 'no open static completeness question' '' }
    $msg = (($r.StdErr + ' ' + $r.StdOut).Trim() -replace '\s+', ' ')
    if ($msg.Length -gt 600) { $msg = $msg.Substring(0, 600) + '...' }
    return New-GateResult 'Completeness static' 'FAIL' $msg "node tools/completeness/check.mjs --mode release --static --head $Sha"
}

function Test-PreflightReliability {
    param([string]$RepoRoot, [string]$Sha, [string]$RefBranch, [string]$RepoName)
    $bb = Get-BlackboxReliabilityVerdict $RepoRoot $Sha $RefBranch $RepoName -NoDispatch
    if ($bb.Ok) {
        return New-GateResult 'Blackbox reliability' 'OK' $bb.Message ''
    }
    if ($bb.ExitCode -eq 1) {
        return New-GateResult 'Blackbox reliability' 'INFO' 'will run on promote (~55 min dispatch of blackbox-reliability.yml)' "gh workflow run blackbox-reliability.yml --ref $RefBranch"
    }
    return New-GateResult 'Blackbox reliability' 'FAIL' $bb.Message "node tools/release/check-blackbox-reliability.mjs --sha $Sha --ref $RefBranch --repo $RepoName --no-dispatch"
}

function Test-PreflightFidelity {
    param([string]$RepoRoot, [string]$Sha, [string]$BaseRef, [string]$RepoName, [int]$TimeoutSec)
    $regRaw = Read-FileAtRef -RepoRoot $RepoRoot -Sha $Sha -RelPath 'docs/prototypes/registry.json' -RepoName $RepoName -TimeoutSec $TimeoutSec
    if (-not $regRaw -and (Test-Path -LiteralPath (Join-Path $RepoRoot 'docs/prototypes/registry.json') -PathType Leaf)) {
        $regRaw = Get-Content -LiteralPath (Join-Path $RepoRoot 'docs/prototypes/registry.json') -Raw
    }
    if (-not $regRaw) {
        return New-GateResult 'Fidelity attestation' 'INFO' 'docs/prototypes/registry.json not found; skipped' ''
    }
    $reg = $regRaw | ConvertFrom-Json
    $screens = @($reg.screens)
    if (-not $screens.Count) {
        return New-GateResult 'Fidelity attestation' 'OK' 'no gated screens declared' ''
    }

    # Prefer tools/ci/check-fidelity-attest.mjs when tools/prototypes/treehash.mjs is present.
    $ciScript = Join-Path $RepoRoot 'tools/ci/check-fidelity-attest.mjs'
    $treeHashScript = Join-Path $RepoRoot 'tools/prototypes/treehash.mjs'
    if ((Test-Path -LiteralPath $ciScript -PathType Leaf) -and (Test-Path -LiteralPath $treeHashScript -PathType Leaf) -and $BaseRef) {
        $tmpBody = Join-Path ([System.IO.Path]::GetTempPath()) ("unravis-fidelity-body-" + [guid]::NewGuid().ToString('N') + ".txt")
        try {
            Set-Content -LiteralPath $tmpBody -Value 'specs-unchanged: release preflight attestation check' -Encoding utf8
            $r = Invoke-ExternalWithTimeout -FilePath 'node' -Arguments @($ciScript, '--base', $BaseRef, '--head', $Sha, '--pr-body-file', $tmpBody) -WorkingDirectory $RepoRoot -TimeoutSec $TimeoutSec
            if ($r.ExitCode -eq 0) {
                return New-GateResult 'Fidelity attestation' 'OK' 'all touched gated screens have fresh attestations' ''
            }
            $combined = ($r.StdErr + "`n" + $r.StdOut)
            $touched = @()
            foreach ($s in $screens) {
                if ($combined -match "(?m)^$([regex]::Escape($s.slug)):") { $touched += $s.slug }
            }
            $screenList = if ($touched.Count) { $touched -join ', ' } else { 'unknown screens' }
            return New-GateResult 'Fidelity attestation' 'FAIL' "a screen gate run (~2.5-4 h) and factory attestation are needed ($screenList)" "Run screen gate for $screenList, then: node tools/prototypes/attest.mjs --slug <slug> --report-dir <dir>"
        } finally {
            Remove-Item -LiteralPath $tmpBody -Force -ErrorAction SilentlyContinue
        }
    }

    # Read-only git diff fallback against each screen's last attested commit (or BaseRef)
    $staleScreens = @()
    foreach ($s in $screens) {
        $attRaw = Read-FileAtRef -RepoRoot $RepoRoot -Sha $Sha -RelPath $s.attestation -RepoName $RepoName -TimeoutSec $TimeoutSec
        $compareBase = $BaseRef
        if ($attRaw) {
            try {
                $att = $attRaw | ConvertFrom-Json
                if ($att.commit) { $compareBase = [string]$att.commit }
            } catch {}
        }
        if (-not $compareBase) { continue }
        $diff = Invoke-ExternalWithTimeout -FilePath 'git' -Arguments @('-C', $RepoRoot, 'diff', '--name-only', '--no-renames', "${compareBase}..${Sha}") -TimeoutSec $TimeoutSec
        if ($diff.ExitCode -ne 0) { continue }
        $changed = @($diff.StdOut -split "`r?`n" | Where-Object { $_ })
        $globs = @($s.builtGlobs) + @($s.prototype)
        $hit = $false
        foreach ($f in $changed) {
            foreach ($g in $globs) {
                if ($f -match (Convert-GlobToRegex $g)) { $hit = $true; break }
            }
            if ($hit) { break }
        }
        if ($hit -and -not $attRaw) {
            $staleScreens += $s.slug
        } elseif ($hit -and $attRaw) {
            # If the attestation file itself didn't change since compareBase, it is stale.
            if ($changed -notcontains $s.attestation) {
                $staleScreens += $s.slug
            }
        }
    }
    if ($staleScreens.Count -gt 0) {
        $screenList = $staleScreens -join ', '
        return New-GateResult 'Fidelity attestation' 'FAIL' "a screen gate run (~2.5-4 h) and factory attestation are needed ($screenList)" "Run screen gate for $screenList, then: node tools/prototypes/attest.mjs --slug <slug> --report-dir <dir>"
    }
    return New-GateResult 'Fidelity attestation' 'OK' 'no un-attested gated screen changes' ''
}

function Test-PreflightWhatsNew {
    param([string[]]$WaitingNotes, [string]$NotesJson, [string[]]$ReleaseTags, [string]$NoChangeReason = '')
    $verdict = Get-WhatsNewPromoteVerdict $WaitingNotes $NotesJson $ReleaseTags $NoChangeReason
    if ($verdict.Ok) {
        return New-GateResult "What's new" 'OK' $verdict.Message ''
    }
    $action = if ($verdict.State -eq 'waiting') {
        'pwsh tools/release/Prepare-WhatsNew.ps1'
    } else {
        "pwsh tools/release/Prepare-WhatsNew.ps1 (or pass -NoUserVisibleChange '<reason>' to Promote-Develop.ps1)"
    }
    return New-GateResult "What's new" 'FAIL' $verdict.Message $action
}

function Test-PreflightOwnerWords {
    param([string]$RepoRoot, [string]$Sha, [string]$BaseRef, [string]$TargetVersion, [string]$BacklogFile, [int]$TimeoutSec, [string]$RepoName)
    $problems = @()

    # S6: prototype/contract edits require cmsg_... / Owner-Cite
    $editScript = Join-Path $RepoRoot 'tools/requirements/check-approved-edits.mjs'
    # Not checked is not passed: with nothing to compare with, or no script, this gate used to say OK.
    if (-not (Test-Path -LiteralPath $editScript -PathType Leaf)) {
        return New-GateResult 'Owner words' 'FAIL' 'tools/requirements/check-approved-edits.mjs is missing, so nothing was checked' 'Restore the script and run again'
    }
    if (-not $BaseRef) {
        return New-GateResult 'Owner words' 'FAIL' 'no earlier release tag was found to compare with, so nothing was checked' 'git fetch --tags origin, then run again'
    }
    $r = Invoke-ExternalWithTimeout -FilePath 'node' -Arguments @($editScript, '--base', $BaseRef, '--head', $Sha, '--repo', $RepoName) -WorkingDirectory $RepoRoot -TimeoutSec $TimeoutSec
    if ($r.ExitCode -ne 0) {
        $out = (($r.StdErr + ' ' + $r.StdOut).Trim() -replace '\s+', ' ')
        $problems += $(if ($out) { $out } else { "check-approved-edits exited $($r.ExitCode) with no output" })
    }

    # Who may move an item between rcs is decided in ONE place, the "Release scope" gate
    # (check-release-scope.mjs: standing delegation, blockers, drops). Do not repeat that rule here.

    if ($problems.Count -gt 0) {
        $detail = ($problems -join '; ')
        if ($detail.Length -gt 220) { $detail = $detail.Substring(0, 220) + '...' }
        return New-GateResult 'Owner words' 'FAIL' $detail 'Add Owner-Cite: cmsg_... for contract/prototype edits'
    }
    return New-GateResult 'Owner words' 'OK' 'prototype/contract edits properly cited' ''
}

function Test-PreflightPassphraseLogging {
    $risks = Get-PassphraseLoggingRisks
    if ($risks.Count -gt 0) {
        return New-GateResult 'Passphrase logging' 'FAIL' ($risks -join '; ') 'Disable PowerShell transcription/module logging Group Policy before Release.ps1'
    }
    return New-GateResult 'Passphrase logging' 'OK' 'no PowerShell transcription/module logging policy active' ''
}

function Invoke-PreflightGate([string]$Name, [scriptblock]$Body, [hashtable]$Overrides) {
    try {
        $res = if ($Overrides -and $Overrides.ContainsKey($Name)) { & $Overrides[$Name] } else { & $Body }
        if (-not $res -or $res.Status -notin @('OK', 'FAIL', 'INFO')) {
            return New-GateResult $Name 'FAIL' 'Check returned invalid result' 'Fix preflight check implementation'
        }
        return $res
    } catch {
        return New-GateResult $Name 'FAIL' "Check threw: $($_.Exception.Message)" 'Inspect preflight check error and re-run'
    }
}

function Format-PreflightTable([object[]]$Results) {
    $headers = [pscustomobject]@{ Name = 'GATE'; Status = 'STATUS'; Detail = 'WHAT IS WRONG'; Action = 'EXACT ACTION' }
    $all = @($headers) + @($Results)
    $w1 = ($all | ForEach-Object { ([string]$_.Name).Length } | Measure-Object -Maximum).Maximum
    $w2 = ($all | ForEach-Object { ([string]$_.Status).Length } | Measure-Object -Maximum).Maximum
    $w3 = [Math]::Min(72, ($all | ForEach-Object { ([string]$_.Detail).Length } | Measure-Object -Maximum).Maximum)
    $lines = @()
    $sep = ('-' * $w1) + '-+-' + ('-' * $w2) + '-+-' + ('-' * $w3) + '-+-' + ('-' * 24)
    for ($i = 0; $i -lt $all.Count; $i++) {
        $r = $all[$i]
        $d = ([string]$r.Detail) -replace '\s+', ' '
        if ($d.Length -gt 72) { $d = $d.Substring(0, 69) + '...' }
        $a = ([string]$r.Action) -replace '\s+', ' '
        $lines += ("{0,-$w1} | {1,-$w2} | {2,-$w3} | {3}" -f $r.Name, $r.Status, $d, $a)
        if ($i -eq 0) { $lines += $sep }
    }
    return ($lines -join "`n")
}

function Get-WaitingWhatsNewFragments([string]$LsTreeOutput) {
    if (-not $LsTreeOutput) { return @() }
    return @($LsTreeOutput -split "`r?`n" |
        ForEach-Object { $_.Trim() } |
        Where-Object { $_ -and (Split-Path -Leaf $_) -clike '*.json' })
}

if ($MyInvocation.InvocationName -eq '.') { return }

# ---- Entry point ------------------------------------------------------------------------------------------------------
$libPath = Join-Path $PSScriptRoot 'ReleaseLib.ps1'
if (-not (Test-Path -LiteralPath $libPath -PathType Leaf)) {
    [Console]::Error.WriteLine("Preflight could not run: ReleaseLib.ps1 not found at $libPath")
    exit 2
}
. $libPath
# Before the cached-pass keys are computed: the pinned node first, so preflight asks the cache the same question the gates will.
$null = Use-PinnedNode $DistNodeVersion

$repoRoot = if ($Root) { (Resolve-Path -LiteralPath $Root).Path } else { (Resolve-Path -LiteralPath (Join-Path $PSScriptRoot '../..')).Path }
$judgedRoot = if ($JudgedRoot) { (Resolve-Path -LiteralPath $JudgedRoot).Path } else { '' }
$gitCmd = Get-Command git -CommandType Application -ErrorAction SilentlyContinue | Select-Object -First 1
if (-not $gitCmd) {
    [Console]::Error.WriteLine('Preflight could not run: git is not on PATH.')
    exit 2
}

$refArg = if ($Ref) { $Ref } else { 'origin/develop' }
if (-not $Ref) {
    $null = Invoke-ExternalWithTimeout -FilePath $gitCmd.Source -Arguments @('-C', $repoRoot, 'fetch', '-q', 'origin', 'develop', '--tags') -TimeoutSec $TimeoutSeconds
}
$rev = Invoke-ExternalWithTimeout -FilePath $gitCmd.Source -Arguments @('-C', $repoRoot, 'rev-parse', '--verify', "$refArg^{commit}") -TimeoutSec $TimeoutSeconds
if ($rev.ExitCode -ne 0 -or -not $rev.StdOut.Trim()) {
    [Console]::Error.WriteLine("Preflight could not run: cannot resolve Ref '$refArg' in $repoRoot.")
    exit 2
}
$sha = $rev.StdOut.Trim()

$tagsRes = Invoke-ExternalWithTimeout -FilePath $gitCmd.Source -Arguments @('-C', $repoRoot, 'tag', '-l', 'v*') -TimeoutSec $TimeoutSeconds
$releaseTags = @($tagsRes.StdOut -split "`r?`n" | Where-Object { $_ })
if (-not $releaseTags.Count) {
    $ghCmd = Get-Command gh -CommandType Application -ErrorAction SilentlyContinue | Select-Object -First 1
    if ($ghCmd) {
        $ghTags = Invoke-ExternalWithTimeout -FilePath $ghCmd.Source -Arguments @('api', "repos/$Repo/git/matching-refs/tags/v", '--paginate', '--jq', '.[].ref') -TimeoutSec $TimeoutSeconds
        if ($ghTags.ExitCode -eq 0) {
            $releaseTags = @($ghTags.StdOut -split "`r?`n" | Where-Object { $_ } | ForEach-Object { $_ -replace '^refs/tags/', '' })
        }
    }
}

$targetVersion = $Version
if (-not $targetVersion) {
    try {
        $targetVersion = Get-NextVersion @($releaseTags) 'rc'
    } catch {
        [Console]::Error.WriteLine("Preflight could not run: could not compute next rc version ($($_.Exception.Message)). Pass -Version explicitly.")
        exit 2
    }
}

$newestTag = Get-NewestVersion @($releaseTags)
$baseRef = if ($newestTag) { "v$newestTag" } else { '' }
$refBranch = if ($refArg -match '^origin/(.+)$') { $Matches[1] } elseif ($refArg -eq 'HEAD') { 'develop' } else { $refArg }

$tempDir = Join-Path ([System.IO.Path]::GetTempPath()) ('unravis-preflight-' + [guid]::NewGuid().ToString('N'))
$null = New-Item -ItemType Directory -Force -Path $tempDir

try {
    $backlogFile = Join-Path $tempDir 'BACKLOG.md'
    $baseBacklogFile = Join-Path $tempDir 'BACKLOG.base.md'
    $scopeFile = Join-Path $tempDir 'rc-scope.json'
    $allowFile = Join-Path $tempDir 'partial-groups.txt'
    $notesFile = Join-Path $tempDir 'notes.json'

    $backlogText = Read-FileAtRef -RepoRoot $repoRoot -Sha $sha -RelPath 'docs/BACKLOG.md' -RepoName $Repo -TimeoutSec $TimeoutSeconds
    if ($backlogText) { Set-Content -LiteralPath $backlogFile -Value $backlogText -Encoding utf8 } else { $backlogFile = '' }

    $baseBacklogText = if ($baseRef) { Read-FileAtRef -RepoRoot $repoRoot -Sha $baseRef -RelPath 'docs/BACKLOG.md' -RepoName $Repo -TimeoutSec $TimeoutSeconds } else { $null }
    if ($baseBacklogText) { Set-Content -LiteralPath $baseBacklogFile -Value $baseBacklogText -Encoding utf8 } else { $baseBacklogFile = '' }

    $scopeText = Read-FileAtRef -RepoRoot $repoRoot -Sha $sha -RelPath 'docs/requirements/rc-scope.json' -RepoName $Repo -TimeoutSec $TimeoutSeconds
    if ($scopeText) { Set-Content -LiteralPath $scopeFile -Value $scopeText -Encoding utf8 } else { $scopeFile = '' }

    $allowText = Read-FileAtRef -RepoRoot $repoRoot -Sha $sha -RelPath 'tools/release/partial-groups.txt' -RepoName $Repo -TimeoutSec $TimeoutSeconds
    if ($allowText) { Set-Content -LiteralPath $allowFile -Value $allowText -Encoding utf8 } else { $allowFile = '' }

    $notesText = Read-FileAtRef -RepoRoot $repoRoot -Sha $sha -RelPath 'web/public/releases/notes.json' -RepoName $Repo -TimeoutSec $TimeoutSeconds
    if ($notesText) { Set-Content -LiteralPath $notesFile -Value $notesText -Encoding utf8 } else { $notesFile = '' }

    # Waiting What's new fragments at $sha
    $waitingNotes = @()
    $fragmentFiles = @()
    $lsTree = Invoke-ExternalWithTimeout -FilePath $gitCmd.Source -Arguments @('-C', $repoRoot, 'ls-tree', '--name-only', $sha, 'docs/whatsnew/fragments/') -TimeoutSec $TimeoutSeconds
    if ($lsTree.ExitCode -eq 0) {
        foreach ($p in @(Get-WaitingWhatsNewFragments $lsTree.StdOut)) {
            $name = Split-Path -Leaf $p
            $waitingNotes += $name
            $fText = Read-FileAtRef -RepoRoot $repoRoot -Sha $sha -RelPath $p -RepoName $Repo -TimeoutSec $TimeoutSeconds
            if ($fText) {
                $fp = Join-Path $tempDir "frag-$name"
                Set-Content -LiteralPath $fp -Value $fText -Encoding utf8
                $fragmentFiles += $fp
            }
        }
    }

    $results = @(
        (Invoke-PreflightGate 'Tools present' { Test-PreflightTools $repoRoot $sha $DistNodeVersion $TimeoutSeconds } $CheckOverrides),
        (Invoke-PreflightGate 'Release lock free' { Test-PreflightLock $Repo $targetVersion $TimeoutSeconds -LockId $LockId } $CheckOverrides),
        (Invoke-PreflightGate 'Drift gate' { Test-PreflightDrift $repoRoot $TimeoutSeconds $judgedRoot } $CheckOverrides),
        (Invoke-PreflightGate 'Release scope' { Test-PreflightReleaseScope $repoRoot $targetVersion $backlogFile $baseBacklogFile $TimeoutSeconds } $CheckOverrides),
        (Invoke-PreflightGate 'Requirements chain' { Test-PreflightRequirementsChain $repoRoot $targetVersion $sha $scopeFile $backlogFile $TimeoutSeconds } $CheckOverrides),
        (Invoke-PreflightGate 'Markers in sources' { Test-PreflightMarkersInSources $repoRoot $targetVersion $scopeFile $TimeoutSeconds $judgedRoot } $CheckOverrides),
        (Invoke-PreflightGate 'Markers in the programs' { Test-PreflightMarkersBuilt $repoRoot $sha $targetVersion $TimeoutSeconds } $CheckOverrides),
        (Invoke-PreflightGate 'Untagged commitments' { Test-PreflightUntaggedCommitments $repoRoot $targetVersion $scopeFile $backlogFile $TimeoutSeconds } $CheckOverrides),
        (Invoke-PreflightGate 'Feature groups' { Test-PreflightFeatureGroups $repoRoot $sha $backlogFile $allowFile $notesFile $newestTag $fragmentFiles $TimeoutSeconds } $CheckOverrides),
        (Invoke-PreflightGate 'Completeness static' { Test-PreflightCompletenessStatic $repoRoot $sha $TimeoutSeconds } $CheckOverrides),
        (Invoke-PreflightGate 'Blackbox expectations' { Test-PreflightBlackboxExpectations $repoRoot $sha $TimeoutSeconds } $CheckOverrides),
        (Invoke-PreflightGate 'Completeness' { Test-PreflightCachedTreeGate $repoRoot 'completeness-release' 'Completeness' 'will run, about 30 minutes, on promote (unless cached in unravis-completeness-pass.json)' 'node tools/completeness/check.mjs --mode release --run-tests' } $CheckOverrides),
        (Invoke-PreflightGate 'Click matrix' { Test-PreflightCachedTreeGate $repoRoot 'click-matrix' 'Click matrix' 'will run on promote (unless cached in unravis-completeness-pass.json)' 'node tools/completeness/check-click-matrix.mjs' } $CheckOverrides),
        (Invoke-PreflightGate 'Blackbox reliability' { Test-PreflightReliability $repoRoot $sha $refBranch $Repo } $CheckOverrides),
        (Invoke-PreflightGate 'Fidelity attestation' { Test-PreflightFidelity $repoRoot $sha $baseRef $Repo $TimeoutSeconds } $CheckOverrides),
        (Invoke-PreflightGate "What's new" { Test-PreflightWhatsNew $waitingNotes ($notesText ?? '') $releaseTags $NoUserVisibleChange } $CheckOverrides),
        (Invoke-PreflightGate 'Owner words' { Test-PreflightOwnerWords $repoRoot $sha $baseRef $targetVersion $backlogFile $TimeoutSeconds $Repo } $CheckOverrides),
        (Invoke-PreflightGate 'Passphrase logging' { Test-PreflightPassphraseLogging } $CheckOverrides)
    )

    $hasFail = (@($results | Where-Object { $_.Status -eq 'FAIL' }).Count -gt 0)
    $fails = @($results | Where-Object { $_.Status -eq 'FAIL' })
    $onlyNoNotes = $fails.Count -eq 1 -and $fails[0].Name -eq "What's new" -and $fails[0].Detail -match "^There are no What's new notes"
    # "Nothing visible" must follow from what was merged since the newest release, not only from the notes being absent. Cannot check = FAIL.
    if ($onlyNoNotes -and $newestTag) {
        $changesGate = Invoke-PreflightGate "What's new changes" {
            Push-Location -LiteralPath $repoRoot
            try { $out = @(& node (Join-Path $PSScriptRoot '..\ci\check-whatsnew-note.mjs') --release --base $baseRef --head $sha --repo $Repo 2>&1) } finally { Pop-Location }
            if ($LASTEXITCODE -eq 0) { return New-GateResult "What's new" 'OK' '' '' }
            # The table cuts Detail at 72 characters (the slot's reason comes from it), so the names go first.
            $names = @([regex]::Matches(($out -join ' '), '(pull request #|commit )([0-9a-f]+)') | ForEach-Object { if ($_.Groups[1].Value -like 'pull*') { "#$($_.Groups[2].Value)" } else { $_.Groups[2].Value } })
            $why = if ($names.Count) { "$($names -join ', '): app changed, no What's new note or reason" } else { "cannot check changes: $($out -join '; ')" }
            New-GateResult "What's new" 'FAIL' $why 'add a note file in docs/whatsnew/fragments by pull request, or "No visible change: <reason>" in the named pull request'
        } $CheckOverrides
        if ($changesGate.Status -eq 'FAIL') {
            $fails[0].Detail = $changesGate.Detail; $fails[0].Action = $changesGate.Action
            $onlyNoNotes = $false
        }
    }
    $exitCode = if ($onlyNoNotes) { 6 } elseif ($hasFail) { 1 } else { 0 }

    if ($Json) {
        [pscustomobject]@{
            version  = $targetVersion
            ref      = $refArg
            sha      = $sha
            ok       = (-not $hasFail)
            exitCode = $exitCode
            checks   = $results
        } | ConvertTo-Json -Depth 6
    } else {
        Write-Output "Release pre-flight for $targetVersion at $($sha.Substring(0, 7)) ($refArg):"
        Write-Output (Format-PreflightTable $results)
    }
    exit $exitCode
} finally {
    Remove-Item -LiteralPath $tempDir -Recurse -Force -ErrorAction SilentlyContinue
}
