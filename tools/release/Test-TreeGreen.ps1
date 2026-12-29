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

function Invoke-FixtureGit([string]$Directory) {
    $ErrorActionPreference = 'Continue'
    $output = & git -C $Directory @args 2>$null
    if ($LASTEXITCODE -ne 0) { throw "Git fixture failed: $args" }
    return $output
}

$temp = [IO.Path]::GetFullPath([IO.Path]::GetTempPath())
$scratch = Join-Path $temp ('test-release-tree-green-' + [guid]::NewGuid().ToString('N'))
New-Item -ItemType Directory -Path $scratch | Out-Null
try {
    $origin = Join-Path $scratch 'origin'
    $root = Join-Path $scratch 'checkout'
    Invoke-FixtureGit $scratch init -q -b master origin
    Invoke-FixtureGit $origin config user.email fixture@example.invalid
    Invoke-FixtureGit $origin config user.name 'CI fixture'
    Invoke-FixtureGit $origin config commit.gpgsign false
    Set-Content (Join-Path $origin 'initial.txt') 'ancestor'
    Invoke-FixtureGit $origin add initial.txt
    Invoke-FixtureGit $origin commit -qm 'ancestor'
    $ancestor = Invoke-FixtureGit $origin rev-parse HEAD
    Set-Content (Join-Path $origin 'initial.txt') 'master edit'
    Invoke-FixtureGit $origin add initial.txt
    Invoke-FixtureGit $origin commit -qm 'base'
    $base = Invoke-FixtureGit $origin rev-parse HEAD
    Invoke-FixtureGit $origin switch -qc develop $ancestor
    Invoke-FixtureGit $origin mv initial.txt renamed.txt
    Set-Content (Join-Path $origin 'pr.txt') 'one byte: x'
    Invoke-FixtureGit $origin add pr.txt
    Invoke-FixtureGit $origin commit -qm 'genuine head'
    $head = Invoke-FixtureGit $origin rev-parse HEAD
    Set-Content (Join-Path $origin 'pr.txt') 'one byte: y'
    Invoke-FixtureGit $origin add pr.txt
    Invoke-FixtureGit $origin commit -qm 'different head'
    $otherHead = Invoke-FixtureGit $origin rev-parse HEAD
    $promoteBranch = 'promote/abc1234'
    Invoke-FixtureGit $origin switch -qc $promoteBranch $head
    Invoke-FixtureGit $origin merge -q --no-ff -m 'merge master into promotion branch' $base
    $promoteHead = Invoke-FixtureGit $origin rev-parse HEAD
    Invoke-FixtureGit $origin switch -q master
    Invoke-FixtureGit $origin merge -q --no-ff -m 'genuine merge' $head
    $merge = Invoke-FixtureGit $origin rev-parse HEAD
    $tree = Invoke-FixtureGit $origin rev-parse 'HEAD^{tree}'
    $promoteMerge = Invoke-FixtureGit $origin commit-tree $tree -p $base -p $promoteHead -m 'promotion PR test merge'
    $forged = Invoke-FixtureGit $origin commit-tree $tree -p $base -p $otherHead -m 'other test merge'
    $commit = Invoke-FixtureGit $origin commit-tree $tree -p $base -m 'master push'
    Invoke-FixtureGit $origin reset -q --hard $commit
    $originUri = [uri]::new($origin).AbsoluteUri
    Invoke-FixtureGit $scratch clone -q --depth 2 $originUri checkout
    Invoke-FixtureGit $root config merge.renames false
    $Repo = 'fixture/unravis'
    $repository = @{ id = 123; full_name = $Repo; owner = @{ login = 'fixture' } }
    $proofBase = @{
        schema = 1; tree = $tree; base = $base; run_attempt = 1
        workflow_sha256 = ('a' * 64); local_ci_sha256 = ('b' * 64)
    }
    $receipt = $proofBase + @{ commit = $commit; run_id = '42'; event = 'push'; ref = 'refs/heads/master'; full = $false; reused_from = '41' }
    $full = $proofBase + @{ commit = $merge; run_id = '41'; event = 'pull_request'; ref = 'refs/pull/123/merge'; full = $true }
    $runBase = @{ status = 'completed'; conclusion = 'success'; run_attempt = 1; path = '.github/workflows/ci.yml' }
    $receiptRun = $runBase + @{ id = 42; event = 'push'; head_branch = 'master'; head_sha = $commit }
    $sourceRun = $runBase + @{
        id = 41; event = 'pull_request'; head_branch = 'develop'; head_sha = $head
        repository = $repository; head_repository = $repository
        actor = @{ login = 'Fixture' }; triggering_actor = @{ login = 'FIXTURE' }
    }
    $sourceCommit = @{ sha = $merge; tree = @{ sha = $tree }; parents = @(@{ sha = $base }, @{ sha = $head }) }
    $artifact = @{ name = 'tree-proof'; expired = $false; size_in_bytes = 700 }
    $one = @{ total_count = 1; artifacts = @($artifact) }
    $artifactPath = "repos/$Repo/actions/runs/42/artifacts?name=tree-proof&per_page=100"
    $jobsPath = "repos/$Repo/actions/runs/42/attempts/1/jobs?per_page=100"
    $sourcePath = "repos/$Repo/actions/runs/41"
    $heavy = @('package', 'package-checks', 'web', 'linux-lint', 'powershell-syntax', 'desktop-sidecar (windows-2022)', 'desktop-sidecar (windows-2025)')
    # The shard counts come from ci.yml itself: go-race went from 4 to 5 shards while the release check still asked for 4 (29 Dec 2026).
    $workflow = (Get-Content -LiteralPath (Join-Path $PSScriptRoot '../../.github/workflows/ci.yml') -Raw) -replace "`r", ''
    foreach ($job in 'go-tests', 'go-race', 'linux-tests') {
        $block = [regex]::Match($workflow, "(?ms)^  ${job}:\n.*?(?=^  [a-z][a-z-]*:\n|\z)").Value
        $shards = [regex]::Match($block, '(?m)^        shard: \[([0-9, ]+)\]$').Groups[1].Value
        if (-not $shards) { throw "ci.yml: no shard matrix found for $job" }
        $count = @($shards -split ',').Count
        $heavy += @(1..$count | ForEach-Object { "$job ($_/$count)" })
    }

    function New-Job([string]$Name, [string]$Conclusion = 'success') {
        return @{ name = $Name; status = 'completed'; conclusion = $Conclusion; run_id = 42; head_sha = $commit }
    }

    function Set-JobList([string]$Path, [array]$Jobs) {
        $script:api[$Path] = @{ total_count = $Jobs.Count; jobs = $Jobs }
    }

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

    # The shape of GET /repos/{repo}/pulls/N after the merge (live: PR 653, run 47056372326). N comes from the proof ref.
    function New-PromotionPr([string]$HeadSha, [string]$HeadRef = 'develop', [long]$Number = 123) {
        return @{
            number = $Number
            merged_at = '2026-12-06T10:00:00Z'
            base = @{ ref = 'master'; sha = $base; repo = @{ id = $repository.id } }
            head = @{ ref = $HeadRef; sha = $HeadSha; repo = @{ id = $repository.id } }
        }
    }

    function Get-PullPath([long]$Number) { return "repos/$Repo/pulls/$Number" }
    $pullPath = Get-PullPath 123

    function Reset-Fixtures([switch]$Promote) {
        $script:proofs = @{ '42' = $receipt.Clone(); '41' = $full.Clone() }
        $script:ciRuns = @(@{ databaseId = 42; status = 'completed'; conclusion = 'success' })
        $script:api = @{
            "repos/$Repo/actions/runs/42/artifacts?name=tree-proof&per_page=100" = $one
            "repos/$Repo/actions/runs/41/artifacts?name=tree-proof&per_page=100" = $one
            "repos/$Repo/actions/runs/42" = $receiptRun.Clone()
            "repos/$Repo/actions/runs/41" = $sourceRun.Clone()
            "repos/$Repo/git/commits/$($full.commit)" = $sourceCommit
        }
        # Live runs carry an empty pull_requests array once their PR has merged; the PR is read by its number instead.
        $script:api[$sourcePath].pull_requests = @()
        $script:api[$pullPath] = New-PromotionPr $head
        if ($Promote) {
            $script:proofs['41'].commit = $promoteMerge
            $script:api[$sourcePath].head_branch = $promoteBranch
            $script:api[$sourcePath].head_sha = $promoteHead
            $script:api[$pullPath] = New-PromotionPr $promoteHead $promoteBranch
            $script:api["repos/$Repo/git/commits/$promoteMerge"] = @{
                sha = $promoteMerge; tree = @{ sha = $tree }; parents = @(@{ sha = $base }, @{ sha = $promoteHead })
            }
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
    if ($evidence.ciRun -ne '42' -or $evidence.ciReusedFrom -ne '41') { throw 'Release did not return the matching develop proof run ID.' }
    Write-Host 'ok   release verifies a develop promotion from shallow history with local rename detection disabled'

    Reset-Fixtures -Promote
    $evidence = Wait-CiGreen $commit 0 $root
    if ($evidence.ciRun -ne '42' -or $evidence.ciReusedFrom -ne '41') { throw 'Release did not accept promote/abc1234 by the owner.' }
    Write-Host 'ok   release verifies promote/abc1234 by the owner, ignoring login case'
    $script:api[$sourcePath].Remove('triggering_actor')
    $evidence = Wait-CiGreen $commit 0 $root
    if ($evidence.ciReusedFrom -ne '41') { throw 'Release should accept an omitted triggering_actor.' }
    Write-Host 'ok   release accepts an omitted triggering_actor'
    $script:api[$sourcePath].head_branch = "promote/$head"
    $script:api[$pullPath].head.ref = "promote/$head"
    $evidence = Wait-CiGreen $commit 0 $root
    if ($evidence.ciReusedFrom -ne '41') { throw 'Release should accept a full SHA suffix.' }
    Write-Host 'ok   release accepts a full SHA suffix'

    Reset-Fixtures -Promote
    $script:api[$sourcePath].actor = @{ login = 'collaborator' }
    $script:api[$sourcePath].triggering_actor = @{ login = 'collaborator' }
    Assert-Refuses 'release rejects promotion by a collaborator' "owner's login"
    Reset-Fixtures -Promote
    $script:api[$sourcePath].triggering_actor = @{ login = 'collaborator' }
    Assert-Refuses 'release rejects an owner actor with a collaborator triggering actor' "owner's login"
    Reset-Fixtures -Promote
    $script:api[$sourcePath].actor = @{ login = 'collaborator' }
    Assert-Refuses 'release rejects a collaborator actor with an owner triggering actor' "owner's login"
    Reset-Fixtures -Promote
    $script:api[$sourcePath].repository = @{ id = $repository.id; full_name = $Repo; owner = @{} }
    Assert-Refuses 'release rejects a missing owner login' "owner's login"
    Reset-Fixtures -Promote
    $script:api[$sourcePath].actor = @{}
    Assert-Refuses 'release rejects a missing actor login' "owner's login"
    Reset-Fixtures -Promote
    $script:api[$sourcePath].triggering_actor = @{}
    Assert-Refuses 'release rejects a missing triggering actor login' "owner's login"
    Reset-Fixtures -Promote
    $script:api[$sourcePath].triggering_actor = @(@{ login = 'fixture' })
    Assert-Refuses 'release rejects a malformed triggering actor' "owner's login"

    $noPromotion = 'does not identify a same-repository promotion PR'
    $unreadable = 'could not read its promotion PR'
    foreach ($branch in 'feature/x', 'promote/abc123g', 'promote/ABC1234', 'promote/abc123', ('promote/' + ('a' * 41)), 'Develop') {
        Reset-Fixtures -Promote
        $script:api[$sourcePath].head_branch = $branch
        $script:api[$pullPath].head.ref = $branch
        Assert-Refuses "release rejects ineligible head branch $branch" $noPromotion
    }
    # After the merge GitHub's PR base SHA is not reliable; the first parent and the merge-tree recompute bind the base.
    Reset-Fixtures -Promote
    $script:api[$pullPath].base.sha = $ancestor
    $evidence = Wait-CiGreen $commit 0 $root
    if ($evidence.ciReusedFrom -ne '41') { throw 'Release should not compare the PR base SHA.' }
    Write-Host 'ok   release does not compare the PR base SHA'
    # Anyone can open a PR at a public head SHA; only PR N from the proof ref counts, so these must not block a release.
    Reset-Fixtures
    $forkPr = New-PromotionPr $head 'develop' 124
    $forkPr.base.repo.id = 999
    $forkPr.head.repo.id = 999
    $forkPr.merged_at = $null
    $intoDevelop = New-PromotionPr $head 'develop' 125
    $intoDevelop.base.ref = 'develop'
    $script:api[(Get-PullPath 124)] = $forkPr
    $script:api[(Get-PullPath 125)] = $intoDevelop
    $evidence = Wait-CiGreen $commit 0 $root
    if ($evidence.ciReusedFrom -ne '41') { throw 'Release should ignore PRs other than N at the same head.' }
    Write-Host 'ok   release ignores PRs other than N at the same head'

    foreach ($ref in 'refs/pull/012/merge', 'refs/pull/0/merge', 'refs/pull/99999999999999999/merge', 'refs/pull/9999999999999999/merge') {
        Reset-Fixtures
        $script:proofs['41'].ref = $ref
        Assert-Refuses "release rejects proof ref $ref that does not name a usable PR number" $noPromotion
    }
    Reset-Fixtures
    $script:proofs['41'].ref = 'refs/pull/abc/merge'
    Assert-Refuses 'release rejects a non-numeric PR number in the proof ref' 'does not identify the checked-out commit and tree'
    Reset-Fixtures
    $script:api[$pullPath].base.ref = 'other-base'
    Assert-Refuses 'release rejects a non-master base with the same commit and tree' $noPromotion
    Reset-Fixtures
    $script:api[$pullPath].head.ref = 'feature'
    Assert-Refuses 'release rejects a PR head ref that differs from the run head branch' $noPromotion
    Reset-Fixtures
    $script:api[$pullPath] = $null
    Assert-Refuses 'release rejects a proof whose PR N cannot be read' $unreadable
    Reset-Fixtures
    $script:api[$pullPath] = $null
    $script:api[(Get-PullPath 124)] = New-PromotionPr $head 'develop' 124
    Assert-Refuses 'release does not accept another merged PR at the head when PR N is absent' $unreadable
    Reset-Fixtures
    $script:api[$sourcePath].pull_requests = @((New-PromotionPr $head))
    $script:api[$pullPath] = $null
    Assert-Refuses 'release does not fall back to the run pull_requests when PR N cannot be read' $unreadable
    Reset-Fixtures
    $script:api[$pullPath] = New-PromotionPr $head 'develop' 124
    Assert-Refuses 'release rejects an answer for PR N that names a different number' $noPromotion
    Reset-Fixtures
    $script:api[$pullPath].number = '123'
    Assert-Refuses 'release rejects a PR number given as text' $noPromotion
    Reset-Fixtures
    $script:api[$pullPath] = @((New-PromotionPr $head))
    Assert-Refuses 'release rejects a PR answer that is a list' $unreadable
    Reset-Fixtures
    $script:api[$pullPath] = @{ number = 123 }
    Assert-Refuses 'release rejects a PR answer without a head' $noPromotion
    Reset-Fixtures
    $script:api[$pullPath].head.sha = $ancestor
    Assert-Refuses 'release rejects a PR whose head SHA differs from the run' $noPromotion
    Reset-Fixtures
    $script:api[$pullPath].merged_at = $null
    Assert-Refuses 'release rejects a PR that is not merged' $noPromotion
    Reset-Fixtures
    $script:api[$pullPath].merged_at = 'soon'
    Assert-Refuses 'release rejects a PR merge time that is not a time' $noPromotion
    Reset-Fixtures
    $script:api[$sourcePath].head_sha = $merge
    Assert-Refuses 'release rejects a run SHA that differs from the PR head SHA' $noPromotion
    Reset-Fixtures
    $script:api[$pullPath].base.repo.id = 999
    Assert-Refuses 'release rejects a mismatched PR base repository ID' $noPromotion
    Reset-Fixtures
    $script:api[$pullPath].head.repo.id = 999
    Assert-Refuses 'release rejects a mismatched PR head repository ID' $noPromotion
    Reset-Fixtures
    $script:api[$pullPath].head.repo = $null
    Assert-Refuses 'release rejects a PR whose head repository is gone' $noPromotion
    Reset-Fixtures
    $script:api[$pullPath].base.repo.id = 999
    $script:api[$pullPath].head.repo.id = 999
    Assert-Refuses 'release rejects a PR into master from another repository' $noPromotion
    Reset-Fixtures
    $script:api[$sourcePath].repository = @{ id = 999; full_name = $Repo }
    Assert-Refuses 'release requires both PR repository IDs to match the run repository' $noPromotion

    Reset-Fixtures
    $script:proofs['41'].commit = $forged
    $script:api[$sourcePath].head_sha = $otherHead
    $script:api[$pullPath].head.sha = $otherHead
    $script:api["repos/$Repo/git/commits/$forged"] = @{ sha = $forged; tree = @{ sha = $tree }; parents = @(@{ sha = $base }, @{ sha = $otherHead }) }
    Assert-Refuses 'release rejects a forged PR merge with API-consistent metadata' 'different recomputed PR merge tree'
    Reset-Fixtures
    $script:api[$sourcePath].head_repository = @{ full_name = 'fork/unravis' }
    Assert-Refuses 'release rejects a fork head repository' 'PR head repository'
    Reset-Fixtures
    $missingHead = 'd' * 40
    $script:api[$sourcePath].head_sha = $missingHead
    $script:api[$pullPath].head.sha = $missingHead
    $script:api["repos/$Repo/git/commits/$merge"] = @{ sha = $merge; tree = @{ sha = $tree }; parents = @(@{ sha = $base }, @{ sha = $missingHead }) }
    Assert-Refuses 'release rejects missing PR history' 'could not be fetched or recomputed'

    Reset-Fixtures
    $script:proofs['41'].event = 'push'
    $script:proofs['41'].ref = 'refs/heads/master'
    $script:proofs['41'].commit = $commit
    $script:api[$sourcePath] = $runBase + @{ id = 41; event = 'push'; head_branch = 'master'; head_sha = $commit }
    $script:api["repos/$Repo/git/commits/$commit"] = @{ sha = $commit; tree = @{ sha = $tree }; parents = @(@{ sha = $base }) }
    $evidence = Wait-CiGreen $commit 0 $root
    if ($evidence.ciReusedFrom -ne '41') { throw 'Release should accept a master push source without PR metadata.' }
    Write-Host 'ok   release accepts a full master push source without PR metadata'
    $script:api[$sourcePath].run_attempt = 2
    Assert-Refuses 'release rejects a master push source from a later attempt' 'no successful full CI proof'
    $script:api[$sourcePath].run_attempt = 1
    $script:api[$sourcePath].head_branch = 'develop'
    $script:proofs['41'].ref = 'refs/heads/develop'
    Assert-Refuses 'release rejects a develop push source' 'does not identify the checked-out commit and tree'

    Reset-Fixtures
    $script:api[$artifactPath] = @{ total_count = 0; artifacts = @() }
    Set-JobList $jobsPath @($heavy | ForEach-Object { New-Job $_ 'skipped' })
    Assert-Refuses 'release rejects reused CI with a deleted receipt' 'needs successful .* without a reuse receipt'
    foreach ($name in $heavy) {
        Set-JobList $jobsPath @($heavy | ForEach-Object { if ($_ -ceq $name) { New-Job $_ 'failure' } else { New-Job $_ } })
        Assert-Refuses "release rejects a failed $name without a receipt" 'needs successful .* without a reuse receipt'
    }
    Set-JobList $jobsPath @($heavy | Where-Object { $_ -cne 'go-tests (4/4)' } | ForEach-Object { New-Job $_ })
    Assert-Refuses 'release rejects a missing matrix shard without a receipt' 'needs successful go-tests'
    Set-JobList $jobsPath @($heavy | ForEach-Object { New-Job $_ })
    $script:api[$jobsPath].total_count++
    Assert-Refuses 'release rejects a truncated job list' 'incomplete or invalid job list'
    Set-JobList $jobsPath @($heavy | ForEach-Object { New-Job $_ })
    $evidence = Wait-CiGreen $commit 0 $root
    if ($evidence.ciRun -ne '42' -or $evidence.ciReusedFrom) { throw 'Release should accept a normal green run with no artifact.' }
    Write-Host 'ok   release accepts a green run with successful heavy jobs and no artifact'
    $expired = $artifact.Clone()
    $expired.expired = $true
    $script:api[$artifactPath] = @{ total_count = 1; artifacts = @($expired) }
    $output = @(Wait-CiGreen $commit 0 $root 6>&1)
    if (($output -join ' ') -notmatch 'retains tree proofs for 14 days' -or $output[-1].ciRun -ne '42' -or $output[-1].ciReusedFrom) {
        throw 'Release should report expiry and accept a full run with an expired proof.'
    }
    Write-Host 'ok   release accepts a full run after its proof expires at 14 days'
    Set-JobList $jobsPath @($heavy | ForEach-Object { New-Job $_ 'skipped' })
    Assert-Refuses 'release rejects reused CI with an expired receipt' 'needs successful .* without a reuse receipt'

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
    Set-JobList $attemptPath @($build)
    Assert-Refuses 'a successful build alone cannot override an earlier reuse receipt' 'needs successful .* without a reuse receipt'
    Set-JobList $attemptPath (@($build) + @($heavy | ForEach-Object { New-Job $_ }))
    $evidence = Wait-CiGreen $commit 0 $root
    if ($evidence.ciRun -ne '42' -or $evidence.ciReusedFrom) { throw 'Release should accept the completed full rerun.' }
    Write-Host 'ok   release accepts a completed full rerun with an earlier reuse receipt'
    Reset-Fixtures
    $script:ciRuns += @{ databaseId = 43; status = 'completed'; conclusion = 'failure' }
    Assert-Refuses 'release still refuses a newer red CI run' 'CI \(ci\.yml\) is failure'
} finally {
    if ((Split-Path -Parent $scratch).TrimEnd('\', '/') -ne $temp.TrimEnd('\', '/')) { throw 'Invalid fixture directory.' }
    Remove-Item -LiteralPath $scratch -Recurse -Force
}
