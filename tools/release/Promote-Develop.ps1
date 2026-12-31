<#
.SYNOPSIS
  Promotes develop (or develop up to a chosen commit) to master with ONE pull request and ONE full CI run.
  The release train, docs/ci/RELEASE-TRAIN.md.

.DESCRIPTION
  What it does, in order. Nothing is checked out or changed on this PC: branches and the merge are made on GitHub.
    0. Checks the holds (freeze windows): `homestretch hold check --project <Project>`. An active hold stops it with the hold's
       reason, owner and end (exit 5). Holds that cannot be read stop it too: not knowing is not "free". Checked again before the merge.
    1. Reads the release lock (read only, never written here). A held lock with merges on hold stops it (or waits, -WaitMinutes).
    2. Picks the commit: the tip of develop, or -UpTo <sha> (a commit that is on develop).
    3. Refuses when master already contains that commit ("nothing to promote").
    4. Creates the branch promote/<sha7> at that commit, merges master into it on GitHub (when master has commits it lacks).
    4b. Rebuilds the generated web files (web/dist, cmd/unravis-setup/ui, cmd/unravis-lite/ui) on THIS PC with Node 22.23.5 in a
       temporary clone of the promote branch (tools/release/promote-dist.mjs), and pushes ONE extra commit when they differ from what
       the branch holds. Pull requests into develop do not commit those files (docs/pipeline/dist-on-promotion.md). It builds twice and
       runs web/scripts/check-dist.cjs, so a build that does not give the same bytes stops the promotion before any pull request exists.
       Then opens a pull request into master listing every pull request being promoted.
    5. Waits for the required check `build` (the full ci.yml: Windows tests, race, exe build, screenshots, docs, ...).
    6. Merges with a MERGE commit, not a squash, so every develop commit stays in master's history (release notes read it).
  The release manager (Release.ps1) then cuts from master as before; its "CI green on master" wait is on the push run of the merge commit.

.PARAMETER UpTo       Promote develop up to this commit (full or short sha). Default: the tip of develop.
.PARAMETER DryRun     Do steps 0 to 3 and print the plan. Creates nothing.
.PARAMETER GatesOnly  Run every read-only check a real promotion runs (holds, notes, completeness, click matrix, blackbox reliability, feature groups, release scope, requirements, collection matrix) with REAL refusals (exit 7 for the three heavy gates, never the dry run's "would stop"), dispatching the reliability run when it is missing, then stop before anything is created (exit 0). Creates nothing, so the factory may retry it. The factory's `gates` step (tools/release/rc-cadence.mjs) runs this before the mutating `promote`; promote still runs every gate again (a pass on the same tree is remembered, not skipped).
.PARAMETER TreeRoot   The folder that holds the tree being judged (a frozen release candidate), when it is not the checkout this script runs from. The completeness, click-matrix and reliability CHECKERS come from this script's own checkout (the current tooling); only their content comes from -TreeRoot.
.PARAMETER NoMerge    Open the pull request and stop (the check runs; merge it yourself or run again).
.PARAMETER WaitMinutes  The lock is held with merges on hold: wait this long (checks every 30 s) instead of refusing. Default 0.
.PARAMETER CiWaitMinutes  How long to wait for `build`. Default 45.
.PARAMETER NoUserVisibleChange  A sentence saying why nothing a person can see changes in what is promoted (for example 'only CI and release scripts changed'). The only way to promote without What's new notes for the next release (see "What's new check" below). Not needed when the notes are in. It never lets note files that are still waiting through.
.PARAMETER SkipNotesCheck  RETIRED. It used to turn the notes check off, which is how rc.70 to rc.74 went out without notes. It now stops with a message pointing at -NoUserVisibleChange.
.PARAMETER Repo       owner/name. Default abhinavjp/unravis.
.PARAMETER Project    The project id the holds are checked for (a hold for "all" counts too). Default unravis.
.PARAMETER CiStore    The CI store folder that holds holds.json. Default: the one Homestretch uses (under LOCALAPPDATA).
.PARAMETER CiExe      The homestretch.exe (or the old unravis-ci.exe, same arguments) that runs the hold check. Default: built from this checkout (cmd/homestretch) into
                      %TEMP%, else homestretch.exe or unravis-ci.exe on PATH. Without one the promotion is refused.

.NOTES
  What's new check (read only, before anything is created): people-visible changes bring a small note file in docs/whatsnew/fragments/.
  tools/release/Prepare-WhatsNew.ps1 turns the waiting notes into the release's What's new entry and pictures and deletes them. It stops
  (and says what to run) when
    - note files are still waiting on the commit being promoted (the release would go out without its What's new), or
    - nothing is waiting but web/public/releases/notes.json on that commit has no entry NEWER than the newest release tag (notes were
      never written for the next release; "nothing waiting" used to count as fine, and rc.70 to rc.74 went out that way).
  It passes when the notes for the next release are in, or when -NoUserVisibleChange '<reason>' declares that nothing a person can see
  changes. Release.ps1 checks the same again at Preflight, in the tree it builds. docs/whatsnew/README.md.
  Exit codes: 0 done or nothing to promote, 1 refused (any reason not listed), 5 a hold (freeze window) covers the project, 6 refused ONLY
  because there are no What's new notes for the next release and no -NoUserVisibleChange (state 'missing': nothing a person can see changed
  since the last release; the rc slot records that as skipped). Waiting note files and unreadable notes stay exit 1.
  REFUSAL CONTRACT (read by the factory: tools/release/rc-cadence.mjs PROMOTE_PRE_MUTATION_EXITS, tested by test-rc-cadence.mjs):
  exit 7 is raised ONLY by the three read-only gates (completeness check, click matrix, blackbox reliability), all above the line
  "PRE-MUTATION LINE" below, before any branch, pull request, push or merge is made on GitHub (the reliability gate may dispatch a
  verification workflow run for the commit; that is a CI run, not a repository change). So exit 7 means "refused, nothing changed", and
  the factory may supersede the frozen packet and freeze a fresh one instead of waiting for a person. Nothing after that line may exit 7.
  Stop-Here enforces this in the script itself: after the line it turns code 7 into 1.
  Exit 7 also covers "the check could not run" (node missing, GitHub unreadable, the reliability run timed out): still before any change, so the
  factory freezes a fresh packet, and may try the same commit again under a suffixed packet id, within the same bound.
  Every other code is NOT such a promise: 1 is shared with failures after the pull request exists (build red, merge refused), 5 is also
  raised before the merge once the pull request is open. A timeout, a kill or a crash is never a refusal. Adding a new pre-mutation
  refusal means a new code, listed in rc-cadence.mjs and here, with the same test.
  Completeness check (docs/ci/COMPLETENESS-GATES.md): node tools/completeness/check.mjs --mode release --run-tests runs before anything is
  created; it fails closed (no node, or the checker cannot run, refuses). -NoUserVisibleChange does not skip it; -DryRun reports it and goes
  on. Exit 7 = refused ONLY by the completeness check (the questions are printed); the rc slot records that as a stop, not a skip.
  Click matrix (BBMX-1, docs/ci/THREAD-GATE.md): all three Blackbox click-matrix specs must exist and pass (tools/completeness/check-click-matrix.mjs). A failed check exits 7.
#>
[CmdletBinding()]
param(
    [string]$UpTo = '',
    [switch]$DryRun,
    [switch]$GatesOnly,
    [string]$TreeRoot = '',
    [switch]$NoMerge,
    [switch]$SkipNotesCheck,
    [string]$NoUserVisibleChange = '',
    [int]$WaitMinutes = 0,
    [int]$CiWaitMinutes = 45,
    [string]$Repo = 'abhinavjp/unravis',
    [string]$Project = 'unravis',
    [string]$CiStore = '',
    [string]$CiExe = ''
)
$ErrorActionPreference = 'Stop'
# The Node version CI builds the web files with (ci.yml, release.yml, fast-gate.yml: node-version). tools/ci/test-promote-dist.mjs checks they agree.
$DistNodeVersion = '22.23.5'
# $script:PastPreMutation is set at the PRE-MUTATION LINE below. From then on exit 7 (a declared refusal, see REFUSAL CONTRACT) is turned into 1, so the
# promise holds even for a Stop-Here reached through a called function: the factory must never read a failure after the merge began as a refusal.
$script:PastPreMutation = $false
function Stop-Here([string]$msg, [int]$Code = 1) { if ($script:PastPreMutation -and $Code -eq 7) { $Code = 1 }; Write-Host $msg -ForegroundColor Red; exit $Code }
if ($SkipNotesCheck) { Stop-Here "-SkipNotesCheck is retired: it is how rc.70 to rc.74 were promoted and released without What's new notes. Write the notes (tools\release\Prepare-WhatsNew.ps1, merge its pull request, promote again). If nothing a person can see changes in this promotion, say so on purpose: -NoUserVisibleChange 'what changed and why nobody sees it'." }
# One-pass pre-flight (Q19): run all release-readiness checks together before any other gate.
$preflightScript = Join-Path $PSScriptRoot 'Preflight-Release.ps1'
$preflightNoNotes = $false
# The tree being judged (see -TreeRoot): the checkers below are this checkout's, the files they read are the tree's.
$toolRoot = (Resolve-Path -LiteralPath (Join-Path $PSScriptRoot '..\..')).Path
$judgedRoot = if ($TreeRoot) { (Resolve-Path -LiteralPath $TreeRoot).Path } else { $toolRoot }
if (Test-Path -LiteralPath $preflightScript -PathType Leaf) {
    $pfArgs = @{ Repo = $Repo }
    if ($UpTo) { $pfArgs.Ref = $UpTo }
    if ($TreeRoot) { $pfArgs.JudgedRoot = $judgedRoot }
    if ($NoUserVisibleChange) { $pfArgs.NoUserVisibleChange = $NoUserVisibleChange }
    & $preflightScript @pfArgs
    # Exit 6 = only the What's new notes are missing. Carry on to the What's new check below, which reads GitHub itself and fails closed, and
    # refuses with that code itself. Stopping here with 1 made every slot with nothing visible to release report a failure.
    if ($LASTEXITCODE -eq 6) { $preflightNoNotes = $true }
    elseif ($LASTEXITCODE -ne 0) { Stop-Here 'Promote refused: pre-flight check failed (see table above).' 1 }
}
# Refuse before any promotion action if drift is open or cannot be checked.
$driftRoot = $toolRoot
if (-not (Get-Command node -CommandType Application -ErrorAction SilentlyContinue)) { Stop-Here 'Promote refused: node is required to check prototype drift.' }
Push-Location $driftRoot
try { & node tools/release/drift-gate.mjs $judgedRoot; $driftExit = $LASTEXITCODE } finally { Pop-Location }
if ($driftExit -ne 0) { Stop-Here 'Promote refused: prototype drift gate failed. Resolve the strikes and their checks before promoting.' }
# Not named Gh: PowerShell finds commands case-insensitively, so a function Gh made "& gh" call itself (call depth overflow).
function Invoke-Gh { $out = & gh @args 2>&1; if ($LASTEXITCODE -ne 0) { throw "gh $($args -join ' ') failed: $($out | Out-String)" }; ($out | Out-String).Trim() }

# --- 0. holds (freeze windows) -----------------------------------------------------------------------------------------
# The check is Homestretch's own (`homestretch hold check`, exit 5 while a hold covers the project), so the script and the CLI cannot disagree
# about what "active" means. It runs before anything on GitHub is read or made (so also in -DryRun), and again before the merge
# (a hold may be added while CI runs). Fail closed: an exit other than 0 (free) or 5 (held), or no checker at all, refuses.
function Resolve-HoldChecker {
    $ErrorActionPreference = 'Continue' # go build and the check write to stderr; their exit codes decide, not the stream
    if ($CiExe) {
        if (-not (Test-Path -LiteralPath $CiExe -PathType Leaf)) { Stop-Here "-CiExe $CiExe does not exist, so the holds cannot be checked. Promote is refused." }
        return (Resolve-Path -LiteralPath $CiExe).Path
    }
    $root = Split-Path -Parent (Split-Path -Parent $PSScriptRoot)
    $go = Get-Command go -CommandType Application -ErrorAction SilentlyContinue | Select-Object -First 1
    if ($go -and (Test-Path -LiteralPath (Join-Path $root 'cmd\homestretch\main.go'))) {
        $outDir = Join-Path ([System.IO.Path]::GetTempPath()) 'unravis-promote-hold'
        $null = New-Item -ItemType Directory -Force -Path $outDir
        $exe = Join-Path $outDir 'homestretch.exe'
        Push-Location $root
        try { $buildOut = & $go.Source build -o $exe ./cmd/homestretch 2>&1; $buildExit = $LASTEXITCODE } finally { Pop-Location }
        if ($buildExit -eq 0) { return $exe }
        Write-Host "Could not build homestretch from this checkout for the hold check: $($buildOut | Out-String)" -ForegroundColor Yellow
    }
    $onPath = $null; foreach ($n in 'homestretch', 'unravis-ci') { $onPath = Get-Command $n -CommandType Application -ErrorAction SilentlyContinue | Select-Object -First 1; if ($onPath) { break } }
    if ($onPath) { return $onPath.Source }
    Stop-Here 'No homestretch to check the holds with (no Go to build it from this checkout, none on PATH). Promote is refused until the holds can be checked; pass -CiExe <path to homestretch.exe>.'
}
$HoldChecker = Resolve-HoldChecker
function Assert-NotHeld([string]$When) {
    $ErrorActionPreference = 'Continue'
    $holdArgs = @('hold', 'check', '--project', $Project)
    if ($CiStore) { $holdArgs += @('--state-dir', $CiStore) }
    $holdOut = (& $HoldChecker @holdArgs 2>&1 | Out-String).Trim()
    $holdExit = $LASTEXITCODE
    if ($holdExit -eq 0) { Write-Host "Holds: none active for $Project ($When)."; return }
    if ($holdExit -eq 5) {
        Write-Host $holdOut -ForegroundColor Red
        Write-Host "Promote refused ($When): a hold is active for $Project. Wait until it ends, or have it lifted (homestretch hold lift <id> --reason ...)." -ForegroundColor Red
        exit 5
    }
    Stop-Here "Promote refused ($When): the holds could not be checked (homestretch hold check exit $holdExit): $holdOut"
}
Assert-NotHeld 'before start'

& gh auth status *> $null; if ($LASTEXITCODE -ne 0) { Stop-Here 'gh is not signed in (run: gh auth login).' }

# --- 1. the release lock (read only) ---------------------------------------------------------------------------------
. (Join-Path $PSScriptRoot 'ReleaseLib.ps1')
function Get-Lock {
    # Read-RemoteLock treats only "no lock branch" (404) as free and THROWS on any other failure (network, rate limit, token),
    # so a failed read can never look like a free lock.
    return (Read-RemoteLock $Repo).Record
}
$deadline = (Get-Date).AddMinutes($WaitMinutes); $said = $false
while ($true) {
    $lock = Get-Lock
    $holding = $lock -and $lock.state -eq 'held' -and $lock.holdMerges
    if (-not $holding) { break }
    if ((Get-Date) -ge $deadline) { Stop-Here "The release lock is held and merges to master are on hold (stage $($lock.stage)). A release is running; promote after it finishes, or pass -WaitMinutes." }
    if (-not $said) { Write-Host "Release lock is held (stage $($lock.stage)); waiting up to $WaitMinutes min."; $said = $true }
    Start-Sleep -Seconds 30
}
Write-Host 'Release lock: free for merges.'

# --- 2. the commit ---------------------------------------------------------------------------------------------------
$dev = Invoke-Gh api "repos/$Repo/git/ref/heads/develop" --jq '.object.sha'
$master = Invoke-Gh api "repos/$Repo/git/ref/heads/master" --jq '.object.sha'
if ($UpTo) {
    $sha = Invoke-Gh api "repos/$Repo/commits/$UpTo" --jq '.sha'
    $cmp = Invoke-Gh api "repos/$Repo/compare/${sha}...${dev}" --jq '.status'
    if ($cmp -notin 'identical', 'ahead') { Stop-Here "-UpTo $UpTo is not on develop (it is not an ancestor of the develop tip $($dev.Substring(0,7)))." }
} else { $sha = $dev }
$short = $sha.Substring(0, 7)

# --- 3. is there anything to promote? --------------------------------------------------------------------------------
$cmp = Invoke-Gh api "repos/$Repo/compare/${master}...${sha}" --jq '{ahead: .ahead_by, behind: .behind_by}' | ConvertFrom-Json
if ($cmp.ahead -eq 0) {
    # -GatesOnly must never report "gates passed" for a commit it did not judge: nothing to promote is not a pass (the factory records a pass only on exit 0).
    if ($GatesOnly) { Stop-Here "Gates not run: master already contains $short, so there is nothing to promote." 1 }
    Write-Host "Nothing to promote: master already contains $short."; exit 0
}
# Invoke-Gh returns ONE string; a command that prints several lines must be split, or a loop over it runs once on "a`nb".
function Split-Lines([string]$Text) { return @($Text -split "\r?\n" | Where-Object { $_ }) }
$lines = Split-Lines (Invoke-Gh api "repos/$Repo/compare/${master}...${sha}" --paginate --jq '.commits[] | "- " + (.commit.message | split("\n")[0]) + " (" + .sha[0:7] + ")"')
Write-Host "Promoting develop up to ${short}: $($cmp.ahead) commit(s) not on master; master is $($cmp.behind) commit(s) ahead of that point."
$lines | ForEach-Object { Write-Host "  $_" }

# Every commit on develop's first-parent line (the pull request merges) must be the merge commit of a pull request merged into
# develop: no direct push, no admin bypass. Only the first-parent line is judged, as ReleaseLib.ps1 does on master's side (BL-470),
# so a merge of master into develop, or a pull request branch that has a merge commit inside it, does not stop a promotion.
# This stops it before a promotion pull request exists. The walk ends at the first commit that master already contains.
$unreviewed = @(); $walked = 0; $c = $sha
while ($c) {
    if ([int](Invoke-Gh api "repos/$Repo/compare/master...$c" --jq '.ahead_by') -eq 0) { break }
    $walked++
    if ($walked -gt 500) { Stop-Here 'More than 500 commits to promote on the first-parent line: promote in steps with -UpTo.' }
    $n = Invoke-Gh api "repos/$Repo/commits/$c/pulls" --jq "[.[] | select(.merged_at != null and .merge_commit_sha == `"$c`" and .base.ref == `"develop`")] | length"
    if ([int]$n -lt 1) { $unreviewed += $c.Substring(0, 7) }
    $c = Invoke-Gh api "repos/$Repo/commits/$c" --jq '.parents[0].sha // empty'
}
if ($unreviewed.Count) { Stop-Here "These develop commits are not the merge of a pull request into develop: $($unreviewed -join ', '). Promote up to the last good commit with -UpTo, or fix develop by pull request." }
Write-Host "Every one of the $walked first-parent commit(s) is the merge of a pull request into develop."

$allowMerge = Invoke-Gh api "repos/$Repo" --jq '.allow_merge_commit'
if ($allowMerge -ne 'true') { Stop-Here 'This repository does not allow merge commits (Settings > General > Pull Requests > Allow merge commits). The promotion must be a merge commit so develop history stays in master. Turn it on once, then run again.' }

# The web files are rebuilt on this PC (step 4b): Node must be the pinned version and git and npm must be there. Checked now, before
# anything is created on GitHub, so a missing tool never leaves a half-made promotion.
$pin = Use-PinnedNode $DistNodeVersion
if (-not $pin.Ok) { Stop-Here $pin.Message }
Write-Host $pin.Message -ForegroundColor Gray
$goProblem = Get-GoForModuleProblem (Resolve-Path -LiteralPath (Join-Path $PSScriptRoot '..\..')).Path
if ($goProblem) { Stop-Here $goProblem }
foreach ($tool in 'git', 'npm') { if (-not (Get-Command $tool -ErrorAction SilentlyContinue)) { Stop-Here "$tool is needed to rebuild the web files for the promotion and was not found." } }
Write-Host "Web files: will be rebuilt with Node $DistNodeVersion and committed to the promote branch when they differ (docs/pipeline/dist-on-promotion.md)."
# What's new check: note files that nobody turned into the release's entry yet. Read only; a missing folder is just "none waiting".
$waitingNotes = @()
try { $waitingNotes = @(Split-Lines (Invoke-Gh api "repos/$Repo/contents/docs/whatsnew/fragments?ref=$sha" --jq '.[] | select(.type == "file" and (.name | endswith(".json"))) | .name')) } catch {
    # Only "the folder does not exist" (404) means nothing is waiting. Any other failure (rate limit, network, token) must not look like "none waiting".
    if ($_.Exception.Message -match 'HTTP 404|Not Found') { $waitingNotes = @() }
    else { Stop-Here "Could not check docs/whatsnew/fragments for waiting What's new notes: $($_.Exception.Message)" }
}
# The notes file itself and the release tags: "no note files waiting" is only good when the entry for the next release is really in.
$notesJson = ''
try { $notesJson = Invoke-Gh api "repos/$Repo/contents/web/public/releases/notes.json?ref=$sha" -H 'Accept: application/vnd.github.raw' } catch {
    if ($_.Exception.Message -match 'HTTP 404|Not Found') { $notesJson = '' }
    else { Stop-Here "Could not read web/public/releases/notes.json to check the What's new notes: $($_.Exception.Message)" }
}
$releaseTags = @()
try { $releaseTags = @(Split-Lines (Invoke-Gh api "repos/$Repo/git/matching-refs/tags/v" --paginate --jq '.[].ref') | ForEach-Object { $_ -replace '^refs/tags/', '' }) } catch { Stop-Here "Could not read the release tags to check the What's new notes: $($_.Exception.Message)" }
if ($NoUserVisibleChange -and -not (Get-NoUserVisibleChangeReason $NoUserVisibleChange)) { Stop-Here '-NoUserVisibleChange needs a real reason: a sentence of at least three words (at least 15 characters) saying why nobody sees a change in this promotion.' }
$notesVerdict = Get-WhatsNewPromoteVerdict $waitingNotes $notesJson $releaseTags $NoUserVisibleChange
# Exit 6 = the 'missing' refusal only (nothing waiting, no entry newer than the newest release, no -NoUserVisibleChange): nothing a person can
# see changed since the last release. The rc slot (Invoke-RcSlot.ps1) reads it as "skipped, no release cut". The text and the gate are
# unchanged; every other refusal (waiting notes, unreadable notes, ...) stays exit 1.
if (-not $notesVerdict.Ok) { Stop-Here $notesVerdict.Message $(if ($notesVerdict.State -eq 'missing') { 6 } else { 1 }) }
# A pre-flight FAIL never turns into a promotion: if this check disagrees with it, refuse.
if ($preflightNoNotes) { Stop-Here "Promote refused: the pre-flight found no What's new notes, but this check did not. Run it again." 1 }
Write-Host $notesVerdict.Message -ForegroundColor $(if ($notesVerdict.State -eq 'declared') { 'Yellow' } else { 'Gray' })
$notesLine = if ($notesVerdict.State -eq 'declared') { "What's new: none for this promotion. Declared as no user-visible change: $(Get-NoUserVisibleChangeReason $NoUserVisibleChange)" } else { '' }
# Completeness gate (tools/completeness/check.mjs --mode release, includes the feature-group check R6): before anything is created.
# Nothing skips it (not -NoUserVisibleChange, not a dry run's silence): a dry run reports it and goes on. Exit 7.
$completeness = Get-CompletenessVerdict $judgedRoot 'node' $toolRoot
if (-not $completeness.Ok) {
    if ($DryRun) { Write-Host "$($completeness.Message)`n(Dry run: this would stop a real promotion with exit 7.)" -ForegroundColor Yellow }
    else { Stop-Here $completeness.Message 7 }
} else { Write-Host $completeness.Message -ForegroundColor Gray }
# Click matrix (BBMX-1, docs/ci/THREAD-GATE.md "Every button is clicked"): all three Blackbox click-matrix specs must exist and pass.
# Same exit 7 and dry-run rule as the completeness check, so the rc slot stops on it too. Nothing skips it.
$clickMatrix = Get-ClickMatrixVerdict $judgedRoot 'node' $toolRoot
if (-not $clickMatrix.Ok) {
    if ($DryRun) { Write-Host "$($clickMatrix.Message)`n(Dry run: this would stop a real promotion with exit 7.)" -ForegroundColor Yellow }
    else { Stop-Here $clickMatrix.Message 7 }
} else { Write-Host $clickMatrix.Message -ForegroundColor Gray }
# Blackbox clean-VM reliability harness (BL-1102): prove a successful workflow_dispatch run for the exact tree at $sha.
# Same exit 7 and dry-run rule as the click matrix. In -DryRun, never dispatch (reports "would dispatch").
$bbReliability = Get-BlackboxReliabilityVerdict $judgedRoot $sha 'develop' $Repo -NoDispatch:$DryRun -ToolRoot $toolRoot
if (-not $bbReliability.Ok) {
    if ($DryRun) { Write-Host "$($bbReliability.Message)`n(Dry run: this would stop a real promotion with exit 7.)" -ForegroundColor Yellow }
    else { Stop-Here $bbReliability.Message 7 }
} else { Write-Host $bbReliability.Message -ForegroundColor Gray }

# Split features (BL "Group:" fields): a feature built in parts reaches master whole, or its backend waits behind an off-by-default flag with no
# What's new note. tools/release/check-feature-groups.mjs judges docs/BACKLOG.md as it is at $sha, with the waiting What's new notes and the
# release notes file; it needs only node (checked above). Read only; runs before any branch or pull request is made, so also in -DryRun and
# in the rc slot (Invoke-RcSlot.ps1 runs this script). Fails closed: a refusal or an error stops the promotion.
$groupDir = Join-Path ([System.IO.Path]::GetTempPath()) ("unravis-groups-" + [guid]::NewGuid().ToString('N'))
$null = New-Item -ItemType Directory -Force -Path $groupDir
try {
    $backlogRaw = ''
    try { $backlogRaw = Invoke-Gh api "repos/$Repo/contents/docs/BACKLOG.md?ref=$sha" -H 'Accept: application/vnd.github.raw' } catch {
        if ($_.Exception.Message -match 'HTTP 404|Not Found') { $backlogRaw = '' } else { Stop-Here "Could not read docs/BACKLOG.md to check the feature groups: $($_.Exception.Message)" }
    }
    if (-not $backlogRaw) { Write-Host 'Feature groups: docs/BACKLOG.md is not on this commit; group check skipped.' -ForegroundColor Yellow }
    else {
        $groupArgs = @((Join-Path $PSScriptRoot 'check-feature-groups.mjs'), '--ref', $sha)
        Set-Content -LiteralPath (Join-Path $groupDir 'BACKLOG.md') -Value $backlogRaw -Encoding utf8; $groupArgs += @('--backlog', (Join-Path $groupDir 'BACKLOG.md'))
        $allowRaw = ''
        try { $allowRaw = Invoke-Gh api "repos/$Repo/contents/tools/release/partial-groups.txt?ref=$sha" -H 'Accept: application/vnd.github.raw' } catch {
            if ($_.Exception.Message -notmatch 'HTTP 404|Not Found') { Stop-Here "Could not read tools/release/partial-groups.txt to check the feature groups: $($_.Exception.Message)" }
        }
        Set-Content -LiteralPath (Join-Path $groupDir 'partial-groups.txt') -Value $allowRaw -Encoding utf8; $groupArgs += @('--allow', (Join-Path $groupDir 'partial-groups.txt'))
        # Everything a person would read about this promotion: the waiting note files, and the release notes entries NEWER than the newest release tag
        # (older entries are history that says nothing about this promotion; the check reads only the newer ones).
        if ($notesJson) {
            Set-Content -LiteralPath (Join-Path $groupDir 'notes.json') -Value $notesJson -Encoding utf8; $groupArgs += @('--notes', (Join-Path $groupDir 'notes.json'))
            $releasedVersion = Get-NewestVersion @($releaseTags)
            if ($releasedVersion) { $groupArgs += @('--released', $releasedVersion) }
        }
        foreach ($wn in $waitingNotes) {
            $wnRaw = Invoke-Gh api "repos/$Repo/contents/docs/whatsnew/fragments/${wn}?ref=$sha" -H 'Accept: application/vnd.github.raw'
            Set-Content -LiteralPath (Join-Path $groupDir "frag-$wn") -Value $wnRaw -Encoding utf8; $groupArgs += @('--whatsnew', (Join-Path $groupDir "frag-$wn"))
        }
        $ErrorActionPreference = 'Continue'
        $groupOut = (& node @groupArgs 2>&1 | Out-String).Trim(); $groupExit = $LASTEXITCODE
        $ErrorActionPreference = 'Stop'
        # Exit 1 = a group is only partly merged. Any other failure (exit 2 = the check could not judge, for example the commit could not be read) is its own message.
        if ($groupExit -eq 1) { Stop-Here "Promote refused: a feature is only partly merged.`n$groupOut`nThe backend and the UI of one feature reach an rc together (docs/BACKLOG.md, 'Split features')." }
        if ($groupExit -ne 0) { Stop-Here "Promote stopped: the feature-group check could not judge (it failed, which is not the same as a feature being partly merged).`n$groupOut" }
        Write-Host $groupOut -ForegroundColor Gray
    }
} finally { Remove-Item -LiteralPath $groupDir -Recurse -Force -ErrorAction SilentlyContinue }
# Release scope: every backlog item promised to the next rc (or an earlier one) is merged or visibly moved with a reason, so an rc can never
# silently drop what it was promised (rc.90 shipped without BL-1089, BL-1090 and others tagged for it). tools/release/check-release-scope.mjs judges
# docs/BACKLOG.md at $sha against the backlog at the newest release tag. Read only, fails closed, also in -DryRun and in the rc slot.
$scopeDir = Join-Path ([System.IO.Path]::GetTempPath()) ("unravis-scope-" + [guid]::NewGuid().ToString('N'))
$null = New-Item -ItemType Directory -Force -Path $scopeDir
try {
    $newestTag = Get-NewestVersion @($releaseTags)
    if (-not $newestTag) { Write-Host 'Release scope: no earlier version tag; scope check skipped.' -ForegroundColor Yellow }
    else {
        $nextRc = Get-NextVersion @($releaseTags) 'rc'
        $scopeNow = ''; $scopeBase = ''
        try { $scopeNow = Invoke-Gh api "repos/$Repo/contents/docs/BACKLOG.md?ref=$sha" -H 'Accept: application/vnd.github.raw' } catch { Stop-Here "Could not read docs/BACKLOG.md to check the release scope: $($_.Exception.Message)" }
        try { $scopeBase = Invoke-Gh api "repos/$Repo/contents/docs/BACKLOG.md?ref=v$newestTag" -H 'Accept: application/vnd.github.raw' } catch { Stop-Here "Could not read docs/BACKLOG.md at v$newestTag to check the release scope: $($_.Exception.Message)" }
        Set-Content -LiteralPath (Join-Path $scopeDir 'now.md') -Value $scopeNow -Encoding utf8
        Set-Content -LiteralPath (Join-Path $scopeDir 'base.md') -Value $scopeBase -Encoding utf8
        $ErrorActionPreference = 'Continue'
        $scopeOut = (& node (Join-Path $PSScriptRoot 'check-release-scope.mjs') --target $nextRc --backlog (Join-Path $scopeDir 'now.md') --base-backlog (Join-Path $scopeDir 'base.md') 2>&1 | Out-String).Trim(); $scopeExit = $LASTEXITCODE
        $ErrorActionPreference = 'Stop'
        if ($scopeExit -eq 1) { Stop-Here "Promote refused: the release scope is not reconciled for $nextRc.`n$scopeOut`nEvery item promised to this rc is merged (tick it or add 'Merged: <PR>') or moved to a later rc with 'Moved: rc.M -> rc.K; <reason>' (a Must or owner ask also needs 'Owner-ack: <date>'). See docs/ci/RELEASE-SCOPE.md." }
        if ($scopeExit -ne 0) { Stop-Here "Promote stopped: the release-scope check could not judge.`n$scopeOut" }
        Write-Host $scopeOut -ForegroundColor Gray
    }
} finally { Remove-Item -LiteralPath $scopeDir -Recurse -Force -ErrorAction SilentlyContinue }
# Requirements chain (owner rule 2026-12-13, docs/requirements/README.md): judged from what SHOULD exist, not from what was built. Every item tagged for
# the next rc is in docs/requirements/rc-scope.json or deferred with the owner's message id (S1), has an implementing commit that names it (S2), cites the
# owner (S4), and nothing ticked done lacks markers or still carries a forbidden default (S7). The scope file and the backlog are read at $sha, the commits
# locally. The artifact rules (S3 markers in the built exe, S5 prototype text) run in Invoke-VerifyRelease.ps1 on the installed app. Fails closed.
$chainDir = Join-Path ([System.IO.Path]::GetTempPath()) ("unravis-chain-" + [guid]::NewGuid().ToString('N'))
$null = New-Item -ItemType Directory -Force -Path $chainDir
try {
    $chainRc = Get-NextVersion @($releaseTags) 'rc'
    if ($chainRc -match 'rc\.(\d+)$') {
        $chainN = $Matches[1]
        try {
            Set-Content -LiteralPath (Join-Path $chainDir 'BACKLOG.md') -Value (Invoke-Gh api "repos/$Repo/contents/docs/BACKLOG.md?ref=$sha" -H 'Accept: application/vnd.github.raw') -Encoding utf8
            Set-Content -LiteralPath (Join-Path $chainDir 'rc-scope.json') -Value (Invoke-Gh api "repos/$Repo/contents/docs/requirements/rc-scope.json?ref=$sha" -H 'Accept: application/vnd.github.raw') -Encoding utf8
        } catch { Stop-Here "Could not read the backlog or docs/requirements/rc-scope.json at $($sha.Substring(0, 7)) for the requirements check: $($_.Exception.Message)" }
        $repoRoot = (Resolve-Path -LiteralPath (Join-Path $PSScriptRoot '..\..')).Path
        $chainOut = ''; $chainExit = 2; $haveSha = $false
        Push-Location $repoRoot
        try {
            $ErrorActionPreference = 'Continue'
            & git fetch -q origin develop 2>$null
            & git cat-file -e "$sha^{commit}" 2>$null
            $haveSha = ($LASTEXITCODE -eq 0)
            if ($haveSha) {
                $chainOut = (& node (Join-Path $repoRoot 'tools/requirements/check.mjs') --rc $chainN --scope (Join-Path $chainDir 'rc-scope.json') --backlog (Join-Path $chainDir 'BACKLOG.md') --ref $sha --only S0,S1,S2,S4,S7 2>&1 | Out-String).Trim(); $chainExit = $LASTEXITCODE
            }
            $ErrorActionPreference = 'Stop'
        } finally { Pop-Location }
        if (-not $haveSha) { Stop-Here "Promote stopped: commit $($sha.Substring(0, 7)) is not in this clone, so the requirements check cannot read its history (git fetch origin develop)." }
        if ($chainExit -eq 1) { Stop-Here "Promote refused: the requirements chain is broken for rc.$chainN.`n$chainOut`nEach item is implemented (a commit that names it and changes code) or deferred in docs/requirements/rc-scope.json with the owner's message id. See docs/requirements/README.md." }
        if ($chainExit -ne 0) { Stop-Here "Promote stopped: the requirements check could not judge.`n$chainOut" }
        Write-Host $chainOut -ForegroundColor Gray
    }
} finally { Remove-Item -LiteralPath $chainDir -Recurse -Force -ErrorAction SilentlyContinue }
# Blackbox collection matrix (docs/blackbox/COLLECTION-MATRIX-CHECK.md): judges the whole tree at $sha through git (no network). Rules whose input does not exist
# yet report pending and pass, so this changes nothing until the matrix lands. Same fail-closed handling as the requirements check above.
$bbmRoot = (Resolve-Path -LiteralPath (Join-Path $PSScriptRoot '..\..')).Path
$bbmOut = ''; $bbmExit = 2
Push-Location $bbmRoot
try {
    $ErrorActionPreference = 'Continue'
    $bbmOut = (& node (Join-Path $bbmRoot 'tools/ci/check-blackbox-matrix.mjs') --full --ref $sha 2>&1 | Out-String).Trim(); $bbmExit = $LASTEXITCODE
    $ErrorActionPreference = 'Stop'
} finally { Pop-Location }
if ($bbmExit -eq 1) { Stop-Here "Promote refused: the blackbox collection matrix check failed at $($sha.Substring(0, 7)).`n$bbmOut`nSee docs/blackbox/COLLECTION-MATRIX-CHECK.md." }
if ($bbmExit -ne 0) { Stop-Here "Promote stopped: the blackbox collection matrix check could not judge.`n$bbmOut" }
Write-Host $bbmOut -ForegroundColor Gray
if ($DryRun) { Write-Host 'Dry run: nothing created.'; exit 0 }
if ($GatesOnly) { Write-Host "GATES-PASSED ${sha}: every read-only gate passed for this commit; nothing created (-GatesOnly)."; exit 0 }
# --- PRE-MUTATION LINE: everything above only reads. From here on GitHub is changed; no exit 7 may appear below (see REFUSAL CONTRACT). ---
$script:PastPreMutation = $true

# --- 4. branch, bring master in, pull request ------------------------------------------------------------------------
$branch = "promote/$short"
$existing = & gh api "repos/$Repo/git/ref/heads/$branch" --jq '.object.sha' 2>$null
if ($LASTEXITCODE -eq 0 -and $existing) {
    # Reuse only a branch that holds the chosen commit (it may also hold master merged in); anything else is somebody else's work.
    # Judged at the commit read above ($existing), not at the branch name, so a push that lands during these checks is not covered by them.
    $st = Invoke-Gh api "repos/$Repo/compare/${sha}...${existing}" --jq '.status'
    if ($st -notin 'identical', 'ahead') { Stop-Here "Branch $branch exists but does not contain $short. Delete it on GitHub (or use another -UpTo) and run again." }
    # What it holds beyond the chosen commit may be only commits master already has and this script's own "Merge master into ..."
    # commits; anything else is unreviewed code that would ride into master with the promotion.
    $extra = Split-Lines (Invoke-Gh api "repos/$Repo/compare/${sha}...${existing}" --paginate --jq '.commits[] | .sha + " " + (.commit.message | split("\n")[0])')
    $foreign = @()
    # The subject "Merge master into ..." is only a claim: anyone with a push token can write it on a commit that carries code. Such a
    # commit is accepted only when it is a CLEAN merge of master (its second parent is on master and its tree is what git's own merge
    # of its parents gives: Test-CleanMasterMerge, the rule Get-PromotionSideCommits applies when the release is signed). One fetch
    # into a throw-away bare repository judges them all.
    $mergeIns = @{}
    $claimed = @($extra | Where-Object { ($_ -split ' ', 2)[1] -like "Merge master into $branch*" } | ForEach-Object { ($_ -split ' ', 2)[0] })
    if ($claimed.Count) {
        $tok = (& gh auth token 2>$null | Out-String).Trim()
        if (-not $tok) { Stop-Here 'No GitHub token (gh auth token) to fetch the branch for the merge check.' }
        try { $mergeIns = Test-RemoteMergeIns "https://github.com/$Repo.git" $branch $claimed $tok } catch { Stop-Here "Could not check the 'Merge master into' commits of ${branch}: $($_.Exception.Message)" }
    }
    # The generated web files commit of an earlier run of this script (step 4b) is judged by the SAME rule as the release manager
    # (Get-PromotionSideCommits in ReleaseLib.ps1): fixed subject, one parent, only files under the three generated folders (case
    # sensitive: -cnotmatch), AND it sits at the tip end of the promote branch: only other generated commits and CLEAN merges of master
    # may come after it. So the first-parent line of the branch is walked from its tip ($existing) down to the chosen commit, and the
    # position rule is Get-BuriedGeneratedCommits (ReleaseLib.ps1, the same function the release manager's rule is written as). A
    # branch that fails it is refused here, before a pull request is opened or merged, instead of being promoted and then refused by
    # Release.ps1 as "Missing". A merge of master counts as one only when Test-RemoteMergeIns (above) found it clean. The commit API
    # pages its file list (read with --paginate) and holds at most 3000 files: more is not trusted.
    $readCommit = {
        param($c)
        $info = Invoke-Gh api "repos/$Repo/commits/$c" --jq '(.parents | map(.sha) | join(" ")) + "|" + (.commit.message | split("\n")[0])'
        $parentText, $subject = "$info" -split '\|', 2
        $isGenerated = $false
        if ("$subject" -clike 'Rebuild web files for promotion*') {
            $gfiles = Split-Lines (Invoke-Gh api "repos/$Repo/commits/$c" --paginate --jq '.files[] | .filename, (.previous_filename // empty)')
            $isGenerated = (Test-GeneratedFileList $gfiles).Ok
        }
        [pscustomobject]@{ Parents = @("$parentText" -split ' ' | Where-Object { $_ }); Subject = "$subject"; IsGenerated = $isGenerated }
    }
    try { $chain = @(Get-PromoteBranchChain ([string]$existing) $sha $readCommit $mergeIns) }
    catch { Stop-Here "Branch ${branch}: $($_.Exception.Message). Delete the branch on GitHub and run again." }
    $okDist = @{}   # sha -> true: generated-files commits on the first-parent line that pass the test, accepted in the loop below
    foreach ($ch in $chain) { if ($ch.Kind -eq 'dist') { $okDist[$ch.Sha] = $true } }
    $buried = @(Get-BuriedGeneratedCommits $chain)
    if ($buried.Count -gt 0) {
        Stop-Here "Branch $branch has the generated web files commit $(($buried | ForEach-Object { "$_".Substring(0, 7) }) -join ', ') BELOW another commit. The release manager accepts that commit only at the tip end of the promote branch (ReleaseLib.ps1 Get-PromotionSideCommits), so this promotion would merge and then be refused as Missing. Delete the branch $branch on GitHub and run again (a fresh branch gets the web files commit on top)."
    }
    foreach ($e in $extra) {
        $esha, $emsg = $e -split ' ', 2
        if ($emsg -like "Merge master into $branch*") {
            if ($mergeIns.ContainsKey($esha) -and $mergeIns[$esha].Ok) { continue }
            $foreign += "$($esha.Substring(0, 7)) ($(if ($mergeIns.ContainsKey($esha)) { $mergeIns[$esha].Why } else { 'not checked' }))"; continue
        }
        # A generated web files commit that passed the test AND the position rule above (it is on the first-parent line).
        if ($okDist.ContainsKey($esha)) { continue }
        if ([int](Invoke-Gh api "repos/$Repo/compare/master...$esha" --jq '.ahead_by') -eq 0) { continue }
        $foreign += $esha.Substring(0, 7)
    }
    if ($foreign.Count) { Stop-Here "Branch $branch has commits that are not on master and not 'Merge master into $branch': $($foreign -join ', '). Delete the branch on GitHub and run again." }
    Write-Host "Branch $branch already exists; reusing it."
    $headAfterMerge = $existing.Trim().ToLowerInvariant()
}
else { $null = Invoke-Gh api "repos/$Repo/git/refs" -f "ref=refs/heads/$branch" -f "sha=$sha"; $headAfterMerge = $sha.ToLowerInvariant() }
if ($cmp.behind -gt 0) {
    $mergeOut = & gh api "repos/$Repo/merges" -f "base=$branch" -f 'head=master' -f "commit_message=Merge master into $branch" 2>&1
    $mergeExit = $LASTEXITCODE
    if ($mergeExit -eq 0) {
        # 201 returns the new merge commit (its first parent must be the head this run checked); 204 (master already in) returns nothing.
        $mj = $null; try { $mj = ($mergeOut | Out-String) | ConvertFrom-Json } catch { $mj = $null }
        if ($mj -and $mj.sha) {
            if (@($mj.parents).Count -ne 2 -or "$($mj.parents[0].sha)".ToLowerInvariant() -ne $headAfterMerge) { Stop-Here "The merge of master into $branch did not build on the head this run checked ($($headAfterMerge.Substring(0, 7))): someone pushed to the branch meanwhile. Nothing was merged. Delete the branch on GitHub if it is not yours, and run again." }
            $headAfterMerge = "$($mj.sha)".ToLowerInvariant()
        }
    }
    if ($mergeExit -ne 0) { Stop-Here "master could not be merged into $branch on GitHub (a conflict, most likely). Merge origin/master into develop by pull request (a merge commit), resolve it there (for the three generated web folders take master's files: git restore --source=origin/master --staged --worktree -- web/dist cmd/unravis-setup/ui cmd/unravis-lite/ui; it also deletes the files master does not have), then run again. The branch $branch is left for you to delete." }
}
# $headAfterMerge: the head this run starts from (the branch as made or reused, with master merged in), tracked from the commits
# checked above. Nothing may be added to it except by this script's own web files commit (step 4b); the pull request is merged only
# at the head chosen below (SUP-1).
# --- 4b. the generated web files, built once for the whole promotion ------------------------------------------------------
# Runs before the pull request is opened, so its CI run starts once, on the final head. Idempotent: a branch that already holds the
# rebuilt files gets no new commit. A failure here stops the promotion (nothing is merged; the branch is left for the next run).
# The script's own output is shown as it comes and also read: it must end with DIST_COMMIT=none or DIST_COMMIT=<sha>. Without that line
# (Node exited 0 without doing the work) the promotion stops here instead of opening a pull request that check-dist would fail.
$dist = Invoke-BoundedProcess -Step 'web files rebuild' -FilePath (Join-Path $pin.Dir $(if ($IsWindows) { 'node.exe' } else { 'node' })) -Arguments @((Join-Path $PSScriptRoot 'promote-dist.mjs'), '--repo', $Repo, '--branch', $branch, '--node-version', $DistNodeVersion) -Echo
if ($dist.StdErr.Trim()) { Write-Host $dist.StdErr.TrimEnd() }
if ($dist.TimedOut) { Stop-Here "$($dist.Message) Nothing was merged; the branch $branch is reused." }
$distLines = @($dist.StdOut -split "`r?`n")
$distExit = $dist.ExitCode
if ($distExit -ne 0) { Stop-Here "Rebuilding the web files for $branch failed (see above). Nothing was merged. Fix the cause and run again; the branch $branch is reused." }
$distDone = @($distLines | Where-Object { "$_" -match '^DIST_COMMIT=(none|[0-9a-f]{40})\s*$' })
if ($distDone.Count -ne 1) { Stop-Here "promote-dist.mjs did not report DIST_COMMIT=none or DIST_COMMIT=<sha>, so it is not known that the web files were rebuilt. Nothing was merged. Run it again, or ask for help; the branch $branch is reused." }

# The one head this run may merge: the commit the web files step pushed, or (nothing to rebuild) the branch as it was before that step.
$distSha = (("$($distDone[0])" -replace '^DIST_COMMIT=', '').Trim())
$expectedHead = if ($distSha -ne 'none') { $distSha } else { $headAfterMerge }
if ($distSha -ne 'none') {
    # The web files commit must sit directly on the head this run checked (or a commit pushed during the build would ride under it) and
    # change only the three generated folders (a renamed file counts with its old name too): refused here, before a pull request, not
    # after the merge by Release.ps1. Assert-DistCommit (ReleaseLib.ps1) throws; there is no condition here to get the wrong way round.
    $distParents = @(Split-Lines (Invoke-Gh api "repos/$Repo/commits/$distSha" --jq '.parents[].sha'))
    $distFiles = Split-Lines (Invoke-Gh api "repos/$Repo/commits/$distSha" --paginate --jq '.files[] | .filename, (.previous_filename // empty)')
    try { Assert-DistCommit $distSha $headAfterMerge $distParents $distFiles $branch } catch { Stop-Here $_.Exception.Message }
}
function Assert-HeadIsExpected([string]$Actual) { try { Assert-PromotionHead $expectedHead $Actual $branch } catch { Stop-Here $_.Exception.Message } }
Assert-HeadIsExpected ((Invoke-Gh api "repos/$Repo/git/ref/heads/$branch" --jq '.object.sha').ToLowerInvariant())

$prList = & gh pr list --repo $Repo --head $branch --base master --state open --json number --jq '.[0].number' 2>$null
if ($prList) { $pr = [int]$prList; Write-Host "Pull request #$pr already open." }
else {
    $body = @"
Promotes develop up to ``$short`` to master (the release train, docs/ci/RELEASE-TRAIN.md). This is the one full CI run for these changes.

Merge it with a merge commit (not a squash): the promotion script does that.

The branch ends with one generated commit, "Rebuild web files for promotion", holding the rebuilt web/dist, cmd/unravis-setup/ui and cmd/unravis-lite/ui (pull requests into develop do not commit them). check-dist in this run proves they equal a fresh build.

$(if ($notesLine) { "$notesLine`n`n" })$($lines -join "`n")
"@
    $bodyFile = Join-Path ([IO.Path]::GetTempPath()) ("promote-body-$short.md"); [IO.File]::WriteAllText($bodyFile, $body, [Text.UTF8Encoding]::new($false))
    $url = Invoke-Gh pr create --repo $Repo --base master --head $branch --title "Promote develop $short to master" --body-file $bodyFile
    if ($url -notmatch '/pull/(\d+)') { Stop-Here "Could not read the pull request number from: $url" }
    $pr = [int]$Matches[1]   # gh may print warnings before the address
    Write-Host "Opened pull request #$pr ($url)."
}
if ($NoMerge) { Write-Host 'Stopped before merging (-NoMerge).'; exit 0 }

# --- 5. wait for `build` ---------------------------------------------------------------------------------------------
$until = (Get-Date).AddMinutes($CiWaitMinutes); $state = ''; $rerunId = $null
while ($true) {
    # Judge only the ci.yml run of THIS pull request (event pull_request, on the head commit), never the checks of other events or
    # workflows that happen to sit on the same commit (the push run of develop, the fast gate). Its job `build` is the gate.
    # GitHub moves a pull request's head a moment after a push: read again (3 reads, 5 s apart) before calling a difference a push by someone else.
    $head = Read-SettledPromotionHead { Invoke-Gh pr view $pr --repo $Repo --json headRefOid --jq '.headRefOid' } $expectedHead
    Assert-HeadIsExpected $head
    $runs = @(& gh run list --repo $Repo --workflow ci.yml --event pull_request --commit $head --json databaseId,status,createdAt,attempt | ConvertFrom-Json | Sort-Object createdAt -Descending)
    # Just after a re-run was asked for, GitHub can still list the first attempt as completed: that is not the answer to wait for.
    $stale = $runs.Count -and $runs[0].databaseId -eq $rerunId -and $runs[0].attempt -lt 2
    if ($runs.Count -and $runs[0].status -eq 'completed' -and -not $stale) {
        $jobs = (& gh run view $runs[0].databaseId --repo $Repo --json jobs | ConvertFrom-Json).jobs
        $b = @($jobs | Where-Object { $_.name -eq 'build' })
        if ($b.Count -and $b[0].conclusion -eq 'success') { break }
        # A job cut off by its time limit gives no verdict on the code. Ask for those jobs again, once: only on the run's first attempt,
        # and never when any job failed a check (BL-1299). `build` must still pass, on the same commit.
        if ($runs[0].attempt -eq 1 -and -not $rerunId) {
            $cut = @(Get-TimeLimitCuts $jobs { param($id) Invoke-Gh api "repos/$Repo/check-runs/$id/annotations" --jq '.[].message' } `
                { param($id) Invoke-Gh api "repos/$Repo/actions/jobs/$id/logs" --allow-escape-sequences })
            if ($cut.Count) {
                Write-Host "Ran out of time, no check failed: $($cut -join ', '). Running those jobs once more on #$pr (run $($runs[0].databaseId))." -ForegroundColor Yellow
                Invoke-Gh run rerun $runs[0].databaseId --repo $Repo --failed | Out-Null
                $rerunId = $runs[0].databaseId; $until = (Get-Date).AddMinutes($CiWaitMinutes); $state = ''
                Start-Sleep -Seconds 30; continue
            }
        }
        Stop-Here "build did not pass in the ci.yml run of pull request #$pr (run $($runs[0].databaseId), build: $(if ($b.Count) { $b[0].conclusion } else { 'missing' })). Fix it on develop (or revert the bad commit there), then run again."
    }
    if ((Get-Date) -ge $until) { Stop-Here "build did not finish within $CiWaitMinutes min. Pull request #$pr is left open; run again to carry on." }
    if ($state -ne 'waiting') { Write-Host "Waiting for build on #$pr ..."; $state = 'waiting' }
    Start-Sleep -Seconds 30
}
Write-Host 'build is green.'

# --- 6. lock again, then merge (a release may have started while CI ran) ---------------------------------------------
$lock = Get-Lock
if ($lock -and $lock.state -eq 'held' -and $lock.holdMerges) { Stop-Here "A release took the lock while CI ran (stage $($lock.stage)). Pull request #$pr stays open and green; run again after the release." }
Assert-NotHeld "before merging pull request #$pr; it stays open"
& gh pr merge $pr --repo $Repo --merge --match-head-commit $expectedHead 2>&1 | Out-Host
if ($LASTEXITCODE -ne 0) { Stop-Here "The merge was refused (master may have moved: run again, it brings master in and waits for build once more)." }
Write-Host "Promoted develop up to ${short} to master. The full CI run on master's new commit is the one the release manager waits for." -ForegroundColor Green
