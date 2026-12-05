# Offline exercise of the release CI wait with a fake gh API and artifact download.
param()
$ErrorActionPreference = 'Stop'
. (Join-Path $PSScriptRoot 'ReleaseLib.ps1')

$ast = [System.Management.Automation.Language.Parser]::ParseFile(
    (Join-Path $PSScriptRoot 'Release.ps1'), [ref]$null, [ref]$null)
$wait = $ast.Find({ param($node) $node -is [System.Management.Automation.Language.FunctionDefinitionAst] -and $node.Name -eq 'Wait-CiGreen' }, $true)
if (-not $wait) { throw 'Wait-CiGreen is missing from Release.ps1.' }
. ([scriptblock]::Create($wait.Extent.Text))
function Fail([string]$message) { throw $message }

$root = (Resolve-Path -LiteralPath (Join-Path $PSScriptRoot '..\..')).Path
$Repo = 'fixture/unravis'
$commit = & git -C $root rev-parse HEAD
$tree = & git -C $root rev-parse 'HEAD^{tree}'
$base = & git -C $root rev-parse 'HEAD^1'
if ($LASTEXITCODE -ne 0) { throw 'The CI proof fixture needs the repository history.' }
$proofBase = @{
    schema = 1; tree = $tree; base = $base; run_attempt = 1
    workflow_sha256 = ('a' * 64); local_ci_sha256 = ('b' * 64)
}
$receipt = $proofBase + @{ commit = $commit; run_id = '42'; event = 'push'; ref = 'refs/heads/master'; full = $false; reused_from = '41' }
$full = $proofBase + @{ commit = ('c' * 40); run_id = '41'; event = 'pull_request'; ref = 'refs/pull/123/merge'; full = $true }
$runBase = @{ status = 'completed'; conclusion = 'success'; run_attempt = 1; path = '.github/workflows/ci.yml' }
$receiptRun = $runBase + @{ id = 42; event = 'push'; head_branch = 'master'; head_sha = $commit }
$sourceRun = $runBase + @{ id = 41; event = 'pull_request'; head_sha = ('d' * 40) }
$sourceCommit = @{ sha = $full.commit; tree = @{ sha = $tree }; parents = @(@{ sha = $base }, @{ sha = $sourceRun.head_sha }) }
$artifact = @{ name = 'tree-proof'; expired = $false; size_in_bytes = 700 }
$one = @{ total_count = 1; artifacts = @($artifact) }

function gh {
    $global:LASTEXITCODE = 0
    if ($args[0] -eq 'run') {
        if ($args[1] -ne 'list' -or $args[7] -ne $commit) { throw "Unexpected fake gh run invocation: $args" }
        return (ConvertTo-Json -InputObject @($script:ciRuns))
    }
    $key = [string]$args[1]
    if ($args[0] -ne 'api' -or -not $script:api.ContainsKey($key)) { throw "Unexpected fake gh API invocation: $args" }
    if ($null -eq $script:api[$key]) { $global:LASTEXITCODE = 1; return 'HTTP 503' }
    ConvertTo-Json -InputObject $script:api[$key] -Depth 6 -Compress
}

function Invoke-GhCapture([string[]]$GhArgs, [int]$TimeoutSec = 30) {
    if (($GhArgs[0..1] -join ' ') -ne 'run download' -or $GhArgs[4] -ne $Repo -or $GhArgs[6] -ne 'tree-proof') {
        throw "Unexpected fake artifact download: $GhArgs"
    }
    if ($null -eq $script:proofs[$GhArgs[2]]) { return $null }
    ConvertTo-Json -InputObject $script:proofs[$GhArgs[2]] -Depth 6 |
        Set-Content -LiteralPath (Join-Path $GhArgs[8] 'tree-proof.json')
    return ''
}

function Reset-Fixtures {
    $script:proofs = @{ '42' = $receipt.Clone(); '41' = $full.Clone() }
    $script:ciRuns = @(@{ databaseId = 42; status = 'completed'; conclusion = 'success' })
    $script:api = @{
        "repos/$Repo/actions/runs/42/artifacts?name=tree-proof&per_page=100" = $one
        "repos/$Repo/actions/runs/41/artifacts?name=tree-proof&per_page=100" = $one
        "repos/$Repo/actions/runs/42" = $receiptRun.Clone()
        "repos/$Repo/actions/runs/41" = $sourceRun.Clone()
        "repos/$Repo/git/commits/$($full.commit)" = $sourceCommit
    }
}

function Assert-Refuses([string]$case, [string]$message) {
    try { $null = Wait-CiGreen $commit 0 $root }
    catch {
        if ($_.Exception.Message -notmatch $message) { throw "${case}: $($_.Exception.Message)" }
        Write-Host "ok   $case"
        return
    }
    throw "${case}: release accepted invalid CI evidence."
}

Reset-Fixtures
$evidence = Wait-CiGreen $commit 0 $root
if ($evidence.ciRun -ne '42' -or $evidence.ciReusedFrom -ne '41') { throw 'Release did not return the matching proof run ID.' }
Write-Host 'ok   release returns the verified source run'

$artifactPath = "repos/$Repo/actions/runs/42/artifacts?name=tree-proof&per_page=100"
$script:api[$artifactPath] = @{ total_count = 0; artifacts = @() }
$evidence = Wait-CiGreen $commit 0 $root
if ($evidence.ciRun -ne '42' -or $evidence.ciReusedFrom) { throw 'Release should accept a normal green run with no artifact.' }
Write-Host 'ok   release accepts a green run with no artifact'

Reset-Fixtures
$script:proofs['42'].tree = '0' * 40
Assert-Refuses 'release rejects a different checked-out tree' 'does not match the release commit'
Reset-Fixtures
$script:proofs['41'].tree = '0' * 40
Assert-Refuses 'release rejects a different source tree' 'disagree on the tree'
Reset-Fixtures
$script:proofs['41'].full = $false
Assert-Refuses 'release rejects a reused source' 'no successful full CI proof'
Reset-Fixtures
$script:api["repos/$Repo/actions/runs/41"].conclusion = 'failure'
Assert-Refuses 'release rejects a source that is no longer green' 'no successful full CI proof'
Reset-Fixtures
$script:api[$artifactPath] = $null
Assert-Refuses 'release rejects API failure' 'Could not read CI evidence'
Reset-Fixtures
$script:proofs['42'] = $null
Assert-Refuses 'release rejects a failed download of a listed artifact' 'Could not download tree-proof'
Reset-Fixtures
$script:api["repos/$Repo/actions/runs/42"].run_attempt = 2
$attemptPath = "repos/$Repo/actions/runs/42/attempts/2/jobs?per_page=100"
$script:api[$attemptPath] = @{ total_count = 0; jobs = @() }
Assert-Refuses 'release rejects a stale receipt without a completed build in the new attempt' 'different attempt'
$step = @{ name = 'Verify reused CI or write full CI tree proof'; conclusion = 'skipped' }
$build = @{ name = 'build'; status = 'completed'; conclusion = 'success'; run_id = 42; head_sha = $commit; steps = @($step) }
$script:api[$attemptPath] = @{ total_count = 1; jobs = @($build) }
$evidence = Wait-CiGreen $commit 0 $root
if ($evidence.ciRun -ne '42' -or $evidence.ciReusedFrom) { throw 'Release should accept the completed full rerun.' }
Write-Host 'ok   release accepts a completed full rerun with an earlier reuse receipt'
Reset-Fixtures
$script:ciRuns += @{ databaseId = 43; status = 'completed'; conclusion = 'failure' }
Assert-Refuses 'release still refuses a newer red CI run' 'CI \(ci\.yml\) is failure'
