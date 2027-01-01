# Shared helpers for the release scripts (docs/auto-updater/RELEASE-MANAGER.md). Dot-source it:  . ./tools/release/ReleaseLib.ps1
#
# Rules this file keeps:
#  - Nothing here reads, prints or stores a passphrase except Get-SigningPassphrase, which only returns a SecureString.
#  - Every check fails closed: when in doubt it throws, with a message that says what is wrong and what to do.
#  - Under -Yes (the owner's standing approval) nothing here ever waits for typed input. A check that would ask a person
#    either decides by a fixed rule or stops the run.
#  - The pure functions (no git, gh or file system writes) are tested by Test-ReleaseManager.ps1 in CI.

$script:ReleaseTrustedKeysPath = 'internal/update/trusted_keys.txt'
# Go settings outside git (go env -w, GOFLAGS overlays, a go.work) could swap the code the signing tool is built from. The release
# scripts build with none of them: module mode from the checkout only. GOTOOLCHAIN is reset to Go's default ('auto': the go.mod
# version, fetched and checked against the Go checksum database when the installed Go is older), so a stray setting cannot pick it.
$env:GOFLAGS = ''; $env:GOWORK = 'off'; $env:GOENV = 'off'; $env:GOTOOLCHAIN = 'auto'
# The code that sees the passphrase or decides what installed copies accept.
# All of tools/release: the PowerShell scripts read and pipe the passphrase too.
# Case-insensitive: on Windows Internal/Update/x.go lands in the same folder and is compiled in.
$script:ReleaseSigningPaths = @(':(icase)tools/release', ':(icase)internal/update', ':(icase,exclude)internal/update/trusted_keys.txt')
# Paths whose PRs are named in the release report (they change what is built, signed or trusted).
$script:ReleaseSensitivePaths = @(':(icase)tools/release', ':(icase)internal/update', ':(icase).github/workflows', ':(icase)go.mod', ':(icase)go.sum', ':(icase)installer')
# Proton Pass entries for each key (docs/auto-updater/RELEASING.md, vault "Work", item "Unravis Passphrases").
$script:ReleasePassRefs = @{
    'rc-1'     = 'pass://Work/Unravis Passphrases/rc.1 passphrase'
    'rc-2'     = 'pass://Work/Unravis Passphrases/rc.2 passphrase'
    'stable-1' = 'pass://Work/Unravis Passphrases/stable-1 passphrase'
    'stable-2' = 'pass://Work/Unravis Passphrases/stable-2 passphrase'
}

# ---- keys -------------------------------------------------------------------------------------------------------------------

# Lines "rc <64 hex>" / "stable <64 hex>" from a trusted_keys.txt text. Comments and blank lines are skipped.
function ConvertFrom-TrustedKeys([string]$Text) {
    $out = @()
    foreach ($line in ($Text -split "`r?`n")) {
        if ($line -match '^\s*(stable|rc)\s+([0-9a-fA-F]{64})\s*$') { $out += [pscustomobject]@{ Role = $Matches[1]; Pub = $Matches[2].ToLowerInvariant() } }
    }
    return , $out
}

# What one *.key.json says about itself without the passphrase: role and public key are stored in clear (and bound into the
# sealed part, so an edit breaks the file). Problem is set when the file cannot be used.
function Get-KeyFileInfo([string]$Path) {
    $name = [System.IO.Path]::GetFileName($Path) -replace '\.key\.json$', ''
    $info = [pscustomobject]@{ Name = $name; Path = $Path; Role = $null; Pub = $null; Problem = $null }
    try { $j = Get-Content -Raw -LiteralPath $Path | ConvertFrom-Json } catch { $info.Problem = 'not readable JSON (damaged or not a key file)'; return $info }
    if ($j.v -ne 1) { $info.Problem = 'not an Unravis key file (version is not 1)'; return $info }
    if ($j.role -ne 'rc' -and $j.role -ne 'stable') { $info.Problem = "has no valid role ('$($j.role)')"; return $info }
    try { $raw = [Convert]::FromBase64String([string]$j.pub) } catch { $info.Problem = 'public key field is damaged'; return $info }
    if ($raw.Length -ne 32) { $info.Problem = 'public key field is damaged'; return $info }
    if (-not $j.sealed -or -not $j.salt -or -not $j.nonce) { $info.Problem = 'encrypted part is missing'; return $info }
    $info.Role = [string]$j.role
    $info.Pub = ([System.BitConverter]::ToString($raw) -replace '-', '').ToLowerInvariant()
    return $info
}

# Every key file in the owner's key folder, plus a check that a .pub beside it (if any) says the same.
function Get-OwnerKeys([string]$Dir) {
    $out = @()
    if (-not $Dir -or -not (Test-Path -LiteralPath $Dir -PathType Container)) { return , $out }
    foreach ($f in (Get-ChildItem -LiteralPath $Dir -Filter '*.key.json' -File | Sort-Object Name)) {
        $k = Get-KeyFileInfo $f.FullName
        $pubFile = Join-Path $Dir "$($k.Name).pub"
        if (-not $k.Problem -and (Test-Path -LiteralPath $pubFile)) {
            $p = ("$(Get-Content -Raw -LiteralPath $pubFile)").Trim() -split '\s+'
            if ($p.Count -ne 2 -or $p[0] -ne $k.Role -or $p[1].ToLowerInvariant() -ne $k.Pub) { $k.Problem = "does not match $($k.Name).pub beside it (one of the two was changed or swapped)" }
        }
        $out += $k
    }
    return , $out
}

# Added and removed keys between two trusted_keys.txt texts. Foreign = added keys the owner holds no key file for.
function Compare-KeyLists([string]$OldText, [string]$NewText, $OwnerKeys) {
    $old = ConvertFrom-TrustedKeys $OldText
    $new = ConvertFrom-TrustedKeys $NewText
    $id = { param($k) "$($k.Role) $($k.Pub)" }
    $oldIds = @($old | ForEach-Object { & $id $_ })
    $newIds = @($new | ForEach-Object { & $id $_ })
    $ownIds = @($OwnerKeys | Where-Object { -not $_.Problem } | ForEach-Object { & $id $_ })
    $added = @($new | Where-Object { $oldIds -notcontains (& $id $_) })
    $removed = @($old | Where-Object { $newIds -notcontains (& $id $_) })
    $foreign = @($added | Where-Object { $ownIds -notcontains (& $id $_) })
    return [pscustomobject]@{ Added = $added; Removed = $removed; Foreign = $foreign }
}

# Picks the key to sign with and says exactly what is wrong with every key it could not use.
#  TrustedNew: keys built into the commit being released. TrustedOld: keys of the release on the feed (what installed copies
#  accept today), or $null for a channel's first release. Preferred: a key name or path the caller asked for.
function Select-SigningKey([string]$Channel, $OwnerKeys, $TrustedNew, $TrustedOld, [string]$Preferred) {
    $problems = @()
    $usable = @()
    $inList = { param($k, $list) @($list | Where-Object { $_.Role -eq $k.Role -and $_.Pub -eq $k.Pub }).Count -gt 0 }
    foreach ($k in $OwnerKeys) {
        $why = $null
        if ($k.Problem) { $why = $k.Problem }
        elseif ($k.Role -ne $Channel) { $why = $null; continue }   # a key of the other channel is not a problem, just not for this run
        elseif (-not (& $inList $k $TrustedNew)) { $why = "is not in $script:ReleaseTrustedKeysPath of the commit being released (that build would refuse its own update)" }
        elseif ($null -ne $TrustedOld -and -not (& $inList $k $TrustedOld)) { $why = 'is not trusted by the release now on the feed (installed copies would refuse the update)' }
        if ($why) { $problems += "$($k.Name): $why" } else { $usable += $k }
    }
    $pick = $null
    if ($Preferred) {
        $want = [System.IO.Path]::GetFileName($Preferred) -replace '\.key\.json$', ''
        $pick = $usable | Where-Object { $_.Name -eq $want } | Select-Object -First 1
        if (-not $pick) {
            $known = $OwnerKeys | Where-Object { $_.Name -eq $want } | Select-Object -First 1
            if (-not $known) { $problems = @("${want}: no such key file in the key folder") + $problems }
            elseif ($known.Role -ne $Channel -and -not $known.Problem) { $problems = @("${want}: is a $($known.Role) key, this is a $Channel release") + $problems }
        }
    } else {
        $pick = $usable | Select-Object -First 1
    }
    if (-not @($OwnerKeys | Where-Object { $_.Role -eq $Channel }).Count -and -not $problems.Count) { $problems += "no $Channel key file (*.key.json) in the key folder" }
    return [pscustomobject]@{ Key = $pick; Usable = $usable; Problems = $problems }
}

function Get-ProtonPassRefForKey([string]$Name) { return $script:ReleasePassRefs[$Name] }

# ---- versions ---------------------------------------------------------------------------------------------------------------

function ConvertTo-SemVer([string]$V) {
    $v2 = $V -replace '^v', ''
    if ($v2 -notmatch '^([0-9]+)\.([0-9]+)\.([0-9]+)(?:-([0-9a-z.]+))?$') { return $null }
    return [pscustomobject]@{ Text = $v2; Major = [int64]$Matches[1]; Minor = [int64]$Matches[2]; Patch = [int64]$Matches[3]; Pre = $Matches[4] }
}

# -1, 0 or 1. A release sorts after its own prereleases; prerelease parts compare as numbers when both are numbers.
function Compare-SemVer([string]$A, [string]$B) {
    $x = ConvertTo-SemVer $A; $y = ConvertTo-SemVer $B
    if (-not $x -or -not $y) { throw "Not a version: '$A' or '$B'." }
    foreach ($p in 'Major', 'Minor', 'Patch') { if ($x.$p -ne $y.$p) { return [Math]::Sign($x.$p - $y.$p) } }
    if (-not $x.Pre -and -not $y.Pre) { return 0 }
    if (-not $x.Pre) { return 1 }
    if (-not $y.Pre) { return -1 }
    $xs = $x.Pre -split '\.'; $ys = $y.Pre -split '\.'
    for ($i = 0; $i -lt [Math]::Max($xs.Count, $ys.Count); $i++) {
        if ($i -ge $xs.Count) { return -1 }
        if ($i -ge $ys.Count) { return 1 }
        $a1 = $xs[$i]; $b1 = $ys[$i]
        $an = $a1 -match '^[0-9]+$'; $bn = $b1 -match '^[0-9]+$'
        if ($an -and $bn) { $c = [Math]::Sign([int64]$a1 - [int64]$b1) }
        elseif ($an) { $c = -1 } elseif ($bn) { $c = 1 }
        else { $c = [Math]::Sign([string]::CompareOrdinal($a1, $b1)) }
        if ($c -ne 0) { return $c }
    }
    return 0
}

# The newest version among tags like v1.2.3 / v1.2.3-rc.4 (other tags, e.g. update-feed, are ignored).
function Get-NewestVersion([string[]]$Tags) {
    $best = $null
    foreach ($t in $Tags) { if ((ConvertTo-SemVer $t) -and $t -match '^v') { if (-not $best -or (Compare-SemVer $t $best) -gt 0) { $best = $t -replace '^v', '' } } }
    return $best
}

# The next version for a channel. rc: after X.Y.Z-rc.N comes X.Y.Z-rc.N+1, after X.Y.Z comes X.Y.(Z+1)-rc.1.
# stable: the X.Y.Z of the newest rc; refused if the newest version is already a stable one (say -Version then).
function Get-NextVersion([string[]]$Tags, [string]$Channel) {
    $n = Get-NewestVersion $Tags
    if (-not $n) { throw 'No earlier version tag found. Pass -Version for the first release.' }
    $s = ConvertTo-SemVer $n
    if ($Channel -eq 'rc') {
        if ($s.Pre -match '^rc\.([0-9]+)$') { return "$($s.Major).$($s.Minor).$($s.Patch)-rc.$([int64]$Matches[1] + 1)" }
        if (-not $s.Pre) { return "$($s.Major).$($s.Minor).$($s.Patch + 1)-rc.1" }
        throw "The newest tag v$n is not an rc. Pass -Version."
    }
    if (-not $s.Pre) { throw "The newest version v$n is already stable. Pass -Version for the next stable release." }
    return "$($s.Major).$($s.Minor).$($s.Patch)"
}

# The exact text a release version may have: X.Y.Z or X.Y.Z-rc.N, lower case, no leading v, no leading zeros. ConvertTo-SemVer is
# lenient (it drops a leading v and ignores case), but the tag is "v" + this text and the signing tool refuses anything else, so a
# looser text would only fail after the tag was pushed ("vv0.1.0-rc.5", "0.1.0-RC.5", "0.1.0-rc.05"). The pattern ends in \z, not $:
# in .NET $ also matches before a final newline, so "0.1.0-rc.5`n" would pass.
function Test-ReleaseVersionText([string]$Version) {
    return ($Version -cmatch '^(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)(-rc\.(0|[1-9][0-9]*))?\z')
}

# A new version must sort after every version already tagged, and must fit its channel.
function Assert-NextVersion([string]$Version, [string[]]$Tags) {
    if (-not (ConvertTo-SemVer $Version)) { throw "Version '$Version' is not X.Y.Z or X.Y.Z-rc.N (lower case, no leading v)." }
    if (-not (Test-ReleaseVersionText $Version)) { throw "Version '$Version' is not written as X.Y.Z or X.Y.Z-rc.N (lower case, no leading v, no leading zeros)." }
    $s = ConvertTo-SemVer $Version
    if ($s.Pre -and $s.Pre -notmatch '^rc\.[0-9]+$') { throw "Prerelease '$($s.Pre)' is not rc.N. Only rc and stable channels exist." }
    $n = Get-NewestVersion $Tags
    if ($n -and (Compare-SemVer $Version $n) -le 0) { throw "Version $Version is not newer than the newest tag v$n. Installed copies never go back, so it would never be offered." }
}

# ---- What's new notes ---------------------------------------------------------------------------------------------------------
# Owner rule 2026-11-30: a release goes out WITH its What's new entry, or with a written reason why nothing a person can see changed.
# rc.64, rc.67, rc.68 and rc.70 to rc.74 shipped without one because the only check lived in Promote-Develop and "no notes waiting"
# counted as fine. These functions are the shared rule (Release.ps1 Preflight, Promote-Develop.ps1) and are covered by
# Test-ReleaseManager.ps1.

# The reason given with -NoUserVisibleChange, trimmed, or $null when it says nothing ("x", "none", "n/a" do not count: it must be a
# sentence of at least three words and 15 characters, so a later reader can tell why a release had no notes).
function Get-NoUserVisibleChangeReason([string]$Reason) {
    if ([string]::IsNullOrWhiteSpace($Reason)) { return $null }
    $r = ($Reason -replace '\s+', ' ').Trim()
    if ($r.Length -lt 15 -or @($r -split ' ').Count -lt 3) { return $null }
    return $r
}

# How many lines of real text an entry has: highlights with a non-blank text plus non-blank change lines. A missing or null array,
# an empty string and a blank text count as nothing (the app drops them, so the reader would see no notes).
function Get-WhatsNewItemCount($Entry) {
    if (-not $Entry) { return 0 }
    $h = @($Entry.highlights | Where-Object { $_ -and ([string]$_.text).Trim() }).Count
    $c = @($Entry.changes | Where-Object { $_ -is [string] -and $_.Trim() }).Count
    return $h + $c
}

# One version's entry in a notes.json file. File = does the file exist, Error = it exists but cannot be read, Entry = the release entry or $null.
function Read-WhatsNewEntry([string]$Path, [string]$Version) {
    $v = $Version -replace '^v', ''
    if (-not (Test-Path -LiteralPath $Path -PathType Leaf)) { return [pscustomobject]@{ File = $false; Error = ''; Entry = $null } }
    try {
        $json = [System.IO.File]::ReadAllText($Path) | ConvertFrom-Json
        $entry = @($json.releases | Where-Object { [string]$_.version -eq $v }) | Select-Object -First 1
        return [pscustomobject]@{ File = $true; Error = ''; Entry = $entry }
    } catch { return [pscustomobject]@{ File = $true; Error = $_.Exception.Message; Entry = $null } }
}

# Does the tree at $Root ship a What's new entry for $Version? The copy that counts is the one the app is built with and reads,
# web/dist/releases/notes.json (Promote-Develop copies web/public/releases/notes.json there). Ok is true only for a non-empty entry
# (at least one highlight or one change line). State: present, empty, missing, not-promoted (written in web/public but not in web/dist),
# unreadable.
function Get-WhatsNewStatus([string]$Root, [string]$Version) {
    $v = $Version -replace '^v', ''
    $dist = Read-WhatsNewEntry (Join-Path $Root 'web\dist\releases\notes.json') $v
    $src = Read-WhatsNewEntry (Join-Path $Root 'web\public\releases\notes.json') $v
    if ($dist.Error) { return [pscustomobject]@{ Ok = $false; State = 'unreadable'; Message = "web/dist/releases/notes.json cannot be read: $($dist.Error)" } }
    if ($dist.Entry) {
        $n = Get-WhatsNewItemCount $dist.Entry
        if ($n -gt 0) { return [pscustomobject]@{ Ok = $true; State = 'present'; Message = "web/dist/releases/notes.json has the entry for $v ($n line(s) of notes)." } }
        return [pscustomobject]@{ Ok = $false; State = 'empty'; Message = "The entry for $v in web/dist/releases/notes.json has no highlights and no change lines." }
    }
    if ($src.Entry) { return [pscustomobject]@{ Ok = $false; State = 'not-promoted'; Message = "web/public/releases/notes.json has an entry for $v but web/dist/releases/notes.json (the copy the app reads) does not: the web files were not rebuilt after the notes were merged. Promote again." } }
    return [pscustomobject]@{ Ok = $false; State = 'missing'; Message = "There is no What's new entry for $v." }
}

# The text a person reads when the notes are missing; one place so Release.ps1 and the tests agree.
function Get-WhatsNewMissingHelp([string]$Version, [string]$State) {
    $why = if ($State -eq 'not-promoted') { '' } else { " Write it: run tools\release\Prepare-WhatsNew.ps1 (it turns the note files in docs/whatsnew/fragments into the entry and opens a pull request into develop), merge that, then promote develop to master again." }
    return "Release $Version has no What's new notes ($State).$why If this release really has NOTHING a person can see (no screen, wording, behaviour or fix a user would notice), say so on purpose and give the reason: -NoUserVisibleChange 'what changed and why nobody sees it'. The reason is written to the audit log."
}

# Prepare-WhatsNew.ps1 stops when its temporary folder is still there (an earlier -NoPush run, or a crash). This is the message: it says
# what the folder is and the ONE command that removes it. Nothing is deleted here or by the caller. $Registered are the paths that
# "git worktree list --porcelain" prints. Cases: a real worktree git knows (removing it keeps its branch and commits); a worktree git
# still lists whose folder is empty or has no .git (broken: the folder goes and git is told to forget it); a folder git does not know
# (not part of any repository: safe to delete), unless it carries its own .git (then look first).
function Get-WhatsNewLeftoverHelp([string]$Folder, [string[]]$Registered) {
    $norm = { param([string]$p) ($p -replace '\\', '/').TrimEnd('/').ToLowerInvariant() }
    $known = (@($Registered | Where-Object { $_ } | ForEach-Object { & $norm $_ }) -contains (& $norm $Folder))
    $hasGit = Test-Path -LiteralPath (Join-Path $Folder '.git')
    $isEmpty = -not (Get-ChildItem -LiteralPath $Folder -Force -ErrorAction SilentlyContinue | Select-Object -First 1)
    $remove = "Remove-Item -LiteralPath `"$Folder`" -Recurse -Force"
    if ($known -and $hasGit) {
        return "$Folder is left over from an earlier run (a -NoPush run keeps its folder). Git lists it as a worktree. Removing it keeps its branch and every commit on it; only files that were never committed are lost. To remove it: git worktree remove --force `"$Folder`""
    }
    if ($known) {
        return "$Folder is left over from an earlier run and is broken (git still lists it as a worktree, but the folder is $(if ($isEmpty) { 'empty' } else { 'not a working copy' })). Nothing in it can be lost. To remove it and make git forget it: $remove; git worktree prune"
    }
    if ($hasGit) {
        return "$Folder is left over from an earlier run, but git does not list it as a worktree here and it has its own .git, so it may hold work: look at it first. If you do not need it, remove it: $remove"
    }
    return "$Folder is left over from an earlier run: git does not list it as a worktree, so it is $(if ($isEmpty) { 'an empty folder' } else { 'only loose files, not a working copy' }) and no commit lives in it. It is safe to delete. To remove it: $remove"
}

# Promote-Develop's check, with no GitHub in it so it can be tested. $Waiting are note files still in docs/whatsnew/fragments on the
# commit being promoted; $NotesJson is web/public/releases/notes.json on that commit ('' when the file is missing); $Tags are the
# release tags (v0.1.0-rc.N); $Reason is -NoUserVisibleChange. Notes still waiting always stop it (waiting notes ARE a visible change).
# Otherwise the commit must carry an entry NEWER than the newest tag (the notes of the release this promotion leads to), or a reason.
function Get-WhatsNewPromoteVerdict([string[]]$Waiting, [string]$NotesJson, [string[]]$Tags, [string]$Reason) {
    $waitingList = @($Waiting | Where-Object { $_ })
    if ($waitingList.Count) { return [pscustomobject]@{ Ok = $false; State = 'waiting'; Message = "$($waitingList.Count) What's new note file(s) are still waiting in docs/whatsnew/fragments ($($waitingList -join ', ')). Run tools\release\Prepare-WhatsNew.ps1, merge the pull request it makes into develop, then promote again." } }
    $newestTag = Get-NewestVersion @($Tags)
    $newestEntry = $null
    if ($NotesJson) {
        try {
            foreach ($e in @(($NotesJson | ConvertFrom-Json).releases)) {
                $ev = [string]$e.version
                if ((ConvertTo-SemVer $ev) -and (Get-WhatsNewItemCount $e) -gt 0 -and (-not $newestEntry -or (Compare-SemVer $ev $newestEntry) -gt 0)) { $newestEntry = $ev }
            }
        } catch { return [pscustomobject]@{ Ok = $false; State = 'unreadable'; Message = "web/public/releases/notes.json on this commit cannot be read: $($_.Exception.Message)" } }
    }
    if ($newestEntry -and (-not $newestTag -or (Compare-SemVer $newestEntry $newestTag) -gt 0)) {
        return [pscustomobject]@{ Ok = $true; State = 'prepared'; Message = "What's new: the notes for $newestEntry are in, and it is newer than the newest release v$newestTag." }
    }
    $r = Get-NoUserVisibleChangeReason $Reason
    if ($r) { return [pscustomobject]@{ Ok = $true; State = 'declared'; Message = "What's new: no notes newer than v$newestTag; declared as no user-visible change: $r" } }
    return [pscustomobject]@{ Ok = $false; State = 'missing'; Message = "There are no What's new notes for the release this promotion leads to (the newest entry is $(if ($newestEntry) { "v$newestEntry" } else { 'none' }), the newest release is v$newestTag). Run tools\release\Prepare-WhatsNew.ps1, merge its pull request into develop and promote again. If nothing a person can see changed, say so on purpose: -NoUserVisibleChange 'what changed and why nobody sees it'." }
}

# ---- committing only what a step owns (BL-761) ------------------------------------------------------------------------------

# The files in $Files that are not one of $Owned (a path, or a folder: everything below it). Forward slashes, as git prints them.
function Get-PathsOutsideOwned([string[]]$Files, [string[]]$Owned) {
    return @($Files | Where-Object { $_ } | Where-Object { $f = $_; -not ($Owned | Where-Object { $f -eq $_ -or $f.StartsWith("$_/") }) })
}

# In the current git worktree: stage ONLY $Owned, refuse if anything else is staged, commit with the git hooks switched off, then read the
# commit back and refuse (and undo it) if it holds a file outside $Owned. A pre-commit hook can stage and commit generated web files
# (web/dist, cmd/*/ui) that the "generated web files" gate rejects (rc.69, PR 482); a check made only BEFORE the commit cannot see that.
# Returns State: committed, nothing, stray-staged or stray-committed; Stray lists the offending files.
function New-OwnedPathsCommit([string[]]$Owned, [string]$Message) {
    # A path that is neither on disk nor tracked (a pictures folder nobody made yet) would make git add fail; leave it out.
    $addable = @($Owned | Where-Object { (Test-Path -LiteralPath $_) -or (& git ls-files -- $_) })
    & git add --all -- @addable
    if ($LASTEXITCODE -ne 0) { throw 'git add failed.' }
    $stray = @(Get-PathsOutsideOwned @(& git diff --cached --name-only) $Owned)
    if ($stray.Count) { & git reset -q; return [pscustomobject]@{ State = 'stray-staged'; Stray = $stray } }
    & git diff --cached --quiet
    if ($LASTEXITCODE -eq 0) { return [pscustomobject]@{ State = 'nothing'; Stray = @() } }
    $noHooks = Join-Path ([System.IO.Path]::GetTempPath()) ('unravis-no-hooks-' + [Guid]::NewGuid().ToString('N'))
    $null = New-Item -ItemType Directory -Force -Path $noHooks
    try {
        # An empty hooks folder and no file-system monitor program: nothing from the repository's own configuration runs during the commit.
        & git -c commit.gpgsign=false -c "core.hooksPath=$noHooks" -c core.fsmonitor=false commit -q -m $Message
        if ($LASTEXITCODE -ne 0) { throw "git commit failed (exit $LASTEXITCODE)." }
    } finally { Remove-Item -LiteralPath $noHooks -Recurse -Force -ErrorAction SilentlyContinue }
    $made = @(Get-PathsOutsideOwned @(& git diff-tree --no-commit-id --name-only -r HEAD) $Owned)
    if ($made.Count) { & git reset -q --hard 'HEAD~1'; return [pscustomobject]@{ State = 'stray-committed'; Stray = $made } }
    return [pscustomobject]@{ State = 'committed'; Stray = @() }
}

# ---- signing-code checks ----------------------------------------------------------------------------------------------------

# Packages sigtool is built from must be the Go standard library or the two packages of this repository it is meant to use.
# Input: the NON-standard packages, as printed by Get-SigtoolNonStdDeps (go itself decides what is standard, so a module named
# without a dot cannot pass as standard). Output: the packages that are not allowed.
function Get-ForbiddenSigtoolDeps([string[]]$Lines) {
    # golang.org/x/sys/windows: internal/update uses it on Windows (version pinned in go.mod and go.sum, both sensitive paths).
    $ok = @('api-audit-explorer/internal/update', 'api-audit-explorer/tools/release/sigtool', 'golang.org/x/sys/windows')
    return , @($Lines | Where-Object { $_ } | ForEach-Object { $_.Trim() } | Where-Object { $_ -and -not ($ok -contains $_) })
}
function Get-SigtoolNonStdDeps([string]$Dir) {
    Push-Location $Dir
    try { $d = @(go list -mod=readonly -deps -f '{{if not .Standard}}{{.ImportPath}}{{end}}' ./tools/release/sigtool) } finally { Pop-Location }
    if ($LASTEXITCODE -ne 0 -or -not $d.Count) { throw 'go list could not read the signing tool''s dependencies. Not signing.' }
    return , $d
}

# SHA-256 of a text, lower-case hex.
function Get-TextSha256([string]$Text) {
    return ([System.BitConverter]::ToString([System.Security.Cryptography.SHA256]::HashData([System.Text.Encoding]::UTF8.GetBytes($Text))) -replace '-', '').ToLowerInvariant()
}
function Get-FileSha256([string]$Path) { return (Get-FileHash -Algorithm SHA256 -LiteralPath $Path).Hash.ToLowerInvariant() }

# The "clean merge of master" rule, shared by Get-PromotionSideCommits and Promote-Develop.ps1 (the re-run of a promotion): Sha is a
# two-parent merge whose second parent is already on MasterRef (an ancestor of it) and whose tree is exactly what git's own merge of
# its parents gives (git merge-tree), so it brings in nothing that was not on master or develop. One exception: conflicts that sit only inside
# the three generated web folders, with no difference from git's result outside them (the rebuild and check-dist own those bytes). Returns @{ Ok; Why }.
function Test-CleanMasterMerge([string]$RepoRoot, [string]$Sha, [string]$MasterRef) {
    $ok = $false; $why = 'merge commit that is not a clean merge of master'
    $sp = @((git -C $RepoRoot rev-list --parents -n 1 $Sha) -split ' ' | Select-Object -Skip 1)
    if ($sp.Count -eq 2) {
        git -C $RepoRoot merge-base --is-ancestor $sp[1] $MasterRef 2>$null
        if ($LASTEXITCODE -eq 0) {
            $mt = @(git -C $RepoRoot -c merge.renames=true -c diff.renames=true -c diff.renameLimit=0 merge-tree --write-tree $sp[0] $sp[1] 2>$null)   # all output first, so the exit code is git's
            $clean = ($LASTEXITCODE -eq 0)
            $tree = if ($mt.Count) { "$($mt[0])" } else { '' }
            $have = (git -C $RepoRoot rev-parse "$Sha^{tree}").Trim()
            if ($clean -and $tree -and $tree.Trim() -eq $have) { $ok = $true; $why = '' }
            elseif (-not $clean) {
                $why = 'merge of master that git cannot redo cleanly'
                # Develop does not keep the three generated web folders in step with master (docs/pipeline/dist-on-promotion.md), so GitHub's
                # "Merge master into promote/..." can carry conflicts that only touch those folders (hashed asset names renamed or deleted on
                # one side). Accepted only when EVERY conflicted path is inside the three folders AND the commit differs from git's own result
                # only inside them. The script's rebuild commit follows on the promote branch and check-dist proves those bytes against a
                # fresh build, so nothing hand-written can stay there. A conflict or a difference anywhere else is still refused.
                $gen = '^(web/dist|cmd/unravis-setup/ui|cmd/unravis-lite/ui)/'   # case sensitive: used with -cnotmatch
                $names = @(git -C $RepoRoot -c core.quotepath=off -c merge.renames=true -c diff.renames=true -c diff.renameLimit=0 merge-tree --write-tree --name-only --no-messages $sp[0] $sp[1] 2>$null)
                $mtExit = $LASTEXITCODE   # 1 = conflicts (the first line is the tree, the rest the conflicted paths); anything else is an error
                $t = "$tree".Trim()
                if ($mtExit -eq 1 -and $names.Count -gt 1 -and $t -match '^[0-9a-f]{40,64}$' -and "$($names[0])".Trim() -eq $t) {
                    $conflicted = @($names | Select-Object -Skip 1 | Where-Object { "$_".Trim() })
                    $diff = @(git -C $RepoRoot -c core.quotepath=off diff --no-renames --name-only $t $have)
                    if ($LASTEXITCODE -eq 0 -and $conflicted.Count -gt 0 -and @($conflicted | Where-Object { $_ -cnotmatch $gen }).Count -eq 0 -and @($diff | Where-Object { $_ -cnotmatch $gen }).Count -eq 0) {
                        $ok = $true; $why = ''
                    }
                }
            }
            else { $why = 'merge of master with extra changes' }
        } else { $why = 'merge whose second parent is not on master' }
    }
    return [pscustomobject]@{ Ok = $ok; Why = $why }
}

# Promote-Develop.ps1, re-run on a branch that already exists: the "Merge master into promote/<sha7>" commits the branch holds were
# accepted by subject alone, so anyone with a push token could hide code in one. This fetches master and the branch into a throw-away
# bare repository and applies Test-CleanMasterMerge to each. Returns a hashtable Sha -> @{ Ok; Why }. Token (GitHub remotes only) goes
# in as one git header for this process, never in a URL or on a command line.
function Test-RemoteMergeIns([string]$Remote, [string]$Branch, [string[]]$Shas, [string]$Token = '') {
    $dir = Join-Path ([System.IO.Path]::GetTempPath()) ('unravis-mergein-' + [guid]::NewGuid().ToString('N'))
    $saved = @{}; foreach ($k in 'GIT_TERMINAL_PROMPT', 'GIT_CONFIG_COUNT', 'GIT_CONFIG_KEY_0', 'GIT_CONFIG_VALUE_0') { $saved[$k] = [Environment]::GetEnvironmentVariable($k) }
    $res = @{}
    try {
        git init --bare -q $dir 2>&1 | Out-Null
        if ($LASTEXITCODE -ne 0) { throw 'git init for the merge check failed.' }
        $env:GIT_TERMINAL_PROMPT = '0'
        if ($Token -and $Remote.StartsWith('https://github.com/')) {
            $env:GIT_CONFIG_COUNT = '1'; $env:GIT_CONFIG_KEY_0 = 'http.https://github.com/.extraheader'
            $env:GIT_CONFIG_VALUE_0 = 'AUTHORIZATION: basic ' + [Convert]::ToBase64String([Text.Encoding]::ASCII.GetBytes("x-access-token:$Token"))
        }
        $out = git -C $dir fetch -q --no-tags $Remote '+refs/heads/master:refs/remotes/o/master' "+refs/heads/${Branch}:refs/remotes/o/promote" 2>&1
        if ($LASTEXITCODE -ne 0) { throw "git fetch of master and $Branch for the merge check failed: $(($out | Out-String).Trim())" }
        $master = (git -C $dir rev-parse refs/remotes/o/master).Trim()
        foreach ($sha in $Shas) {
            git -C $dir cat-file -e "$sha^{commit}" 2>$null
            if ($LASTEXITCODE -ne 0) { $res[$sha] = [pscustomobject]@{ Ok = $false; Why = 'commit not found on the fetched branch' }; continue }
            $res[$sha] = Test-CleanMasterMerge $dir $sha $master
        }
    } finally {
        foreach ($k in $saved.Keys) { [Environment]::SetEnvironmentVariable($k, $saved[$k]) }
        Remove-Item -LiteralPath $dir -Recurse -Force -ErrorAction SilentlyContinue
    }
    return $res
}

# Promote-Develop.ps1: GitHub updates a pull request's head after a push a moment later, so one read that differs from the expected
# head may only be stale. Reads (Read is a scriptblock giving the head sha) up to Reads times, PauseSeconds apart, and returns at once
# when a read equals Expected. A mismatch that persists through every read is returned (the last value) for Assert-PromotionHead.
function Read-SettledPromotionHead([scriptblock]$Read, [string]$Expected, [int]$Reads = 3, [int]$PauseSeconds = 5) {
    $got = ''
    for ($i = 1; $i -le $Reads; $i++) {
        $got = "$(& $Read)".Trim().ToLowerInvariant()
        if ($got -eq $Expected) { return $got }
        if ($i -lt $Reads -and $PauseSeconds -gt 0) { Start-Sleep -Seconds $PauseSeconds }
    }
    return $got
}

# Promote-Develop.ps1: which jobs of a finished ci.yml run stopped it, when EVERY one of them was cut off by its own time limit (BL-1299).
# Returns their names, or nothing. `build` only sums up the others, so it is left out. One job that failed a check, was cancelled by a
# person, or whose reason cannot be read makes the answer nothing: the run counts as failed. ReadMessages gets a job id and gives the
# messages GitHub keeps for that job. GitHub reports a job cut off by its limit as 'cancelled', so the message is what tells them apart.
# ReadLog gets a job id and gives its log: a test can fail before the limit ends the job, and then the step still says 'cancelled'. Any
# sign of a failure in the log, or a log that is empty or cannot be read, makes the answer nothing too. Only the go-tests shards count:
# they print each package's result to the log as it finishes, while go-race and linux-tests write theirs to a file the log never shows.
# A failure inside the package that was still running when the limit hit is not in any log; the second run tests that package again.
function Get-TimeLimitCuts([object[]]$Jobs, [scriptblock]$ReadMessages, [scriptblock]$ReadLog) {
    $bad = @($Jobs | Where-Object { $_.name -ne 'build' -and $_.conclusion -notin @('success', 'skipped') })
    foreach ($j in $bad) {
        if ($j.conclusion -notin @('cancelled', 'timed_out') -or $j.name -notmatch '^go-tests \(') { return }
        if (@($j.steps | Where-Object { $_.conclusion -eq 'failure' }).Count) { return }
        $said = try { @(& $ReadMessages $j.databaseId) -join "`n" } catch { '' }
        if ($said -notmatch 'exceeded the maximum execution time') { return }
        $log = try { @(& $ReadLog $j.databaseId) -join "`n" } catch { '' }
        if (-not $log.Trim() -or $log -cmatch '\bFAIL(ED|URE)?\b|\bnot ok\b|\bpanic:|\bfatal error:') { return }
    }
    $bad | ForEach-Object { $_.name }
}

# Promote-Develop.ps1: the head the script built and checked is the only head it may merge. Throws when the pull request head
# (headRefOid) is not the expected one, so a commit pushed to promote/* during the CI wait is never merged unseen.
function Assert-PromotionHead([string]$Expected, [string]$Actual, [string]$Branch) {
    if ($Expected -notmatch '^[0-9a-f]{40}$') { throw "Internal error: no expected head for $Branch. Nothing was merged." }
    if ($Actual -ne $Expected) {
        $e7 = $Expected.Substring(0, 7); $a7 = if ("$Actual".Length -ge 7) { "$Actual".Substring(0, 7) } else { "$Actual" }
        throw "The head of $Branch is $a7 but this run built and checked $e7. Someone pushed to the branch meanwhile. Nothing was merged. Look at what was pushed (git log $e7..$a7), delete the branch on GitHub if it is not yours, and run again."
    }
}

# The develop side of a promotion merge (docs/ci/RELEASE-TRAIN.md). Master's first-parent commit $Commit with two parents is a
# promotion: its second parent is promote/<sha>, which holds develop commits and, when master had moved, one "Merge master into
# promote/<sha>" made by GitHub. Returns one entry per first-parent commit on that side (Commit^1..Commit^2):
#   Kind 'pr'      : must be the squash or merge commit of a pull request merged into develop (checked against GitHub by the caller)
#   Kind 'dist'    : the generated web files commit of the promotion (subject "Rebuild web files for promotion ...", changes only the three
#                    generated folders, case sensitive, and sits above every develop pull request commit). Ok is true then; any
#                    other commit with that subject is Kind 'pr'.
#   Kind 'mergein' : a merge whose second parent is already on master (Commit^1) and whose tree is exactly what git's own merge of
#                    its parents gives (git merge-tree), so it brings in nothing that was not on master or develop. Ok tells.
# A commit with one parent returns nothing (not a promotion).
function Get-PromotionSideCommits([string]$RepoRoot, [string]$Commit) {
    $parents = @((git -C $RepoRoot rev-list --parents -n 1 $Commit) -split ' ' | Select-Object -Skip 1)
    if ($LASTEXITCODE -ne 0) { throw "git rev-list --parents $Commit failed." }
    if ($parents.Count -lt 2) { return , @() }
    if ($parents.Count -gt 2) { return , @([pscustomobject]@{ Sha = $Commit; Kind = 'mergein'; Ok = $false; Why = 'octopus merge' }) }
    $p1 = $parents[0]; $p2 = $parents[1]
    $side = @(git -C $RepoRoot rev-list --first-parent "$p1..$p2")
    if ($LASTEXITCODE -ne 0) { throw "git rev-list $p1..$p2 failed." }
    $out = @()
    $top = $true   # true while only generated/merge-in commits have been seen from the tip of the promote branch downwards
    foreach ($s in $side) {
        $sp = @((git -C $RepoRoot rev-list --parents -n 1 $s) -split ' ' | Select-Object -Skip 1)
        if ($sp.Count -eq 1) {
            # The one generated commit of a promotion (tools/release/promote-dist.mjs, docs/pipeline/dist-on-promotion.md): the web files
            # rebuilt on the promote branch. It is no pull request. It passes only when its subject is the fixed one AND it changes nothing
            # but the three generated folders. That the bytes equal a fresh build is proved by check-dist in ci.yml (promotion pull request)
            # and release.yml (the tag); a commit with that subject that touches anything else falls through to 'pr' and is refused.
            # It must also sit at the tip end of the promote branch: only other generated commits and CLEAN merges of master may come after
            # it (promote-dist.mjs runs last). Any other commit above it, a squash commit or a "Merge pull request" merge commit of develop
            # (a two-parent commit that is not a clean merge of master), ends the tip end, so a generated-looking commit buried below a
            # develop pull request is refused. The path
            # test is case sensitive (-cnotmatch): "UI" is not "ui". Names are read unquoted (core.quotepath=off).
            $subject = (git -C $RepoRoot log -n 1 --format=%s $s)
            if ($top -and $LASTEXITCODE -eq 0 -and "$subject".StartsWith('Rebuild web files for promotion', [StringComparison]::Ordinal)) {
                $names = @(git -C $RepoRoot -c core.quotepath=off diff --no-renames --name-only "$s^1" $s)
                if ($LASTEXITCODE -eq 0 -and $names.Count -gt 0 -and @($names | Where-Object { $_ -cnotmatch '^(web/dist|cmd/unravis-setup/ui|cmd/unravis-lite/ui)/' }).Count -eq 0) {
                    $out += [pscustomobject]@{ Sha = $s; Kind = 'dist'; Ok = $true; Why = '' }; continue
                }
            }
            $top = $false
            $out += [pscustomobject]@{ Sha = $s; Kind = 'pr'; Ok = $false; Why = '' }; continue
        }
        $v = Test-CleanMasterMerge $RepoRoot $s $p1
        $ok = $v.Ok; $why = $v.Why
        # A merge commit may also be a pull request merged into develop with "merge commit": the caller tries that first.
        # Such a merge (not a clean merge of master) ends the tip end: a generated-looking commit below it is not accepted.
        if (-not $ok) { $top = $false }
        $out += [pscustomobject]@{ Sha = $s; Kind = 'mergein'; Ok = $ok; Why = $why }
    }
    return , $out
}

# The position rule for the generated web files commit, as a pure function so Promote-Develop.ps1 (which reads the promote branch
# through the GitHub API and cannot run git) and Get-PromotionSideCommits above (which reads it with git) apply the SAME rule.
# $Chain is the first-parent line of the promote branch from its TIP DOWN to (not including) the chosen develop commit, one entry per
# commit with Sha and Kind: 'dist' (passes the generated-files test: fixed subject, one parent, only the three generated folders),
# 'mergein' (a clean merge of master) or anything else (a develop pull request commit, a merge that is not a clean merge of master, a
# commit with the generated subject that fails the test). A 'dist' commit is accepted only while every commit above it (towards the
# tip) is 'dist' or 'mergein'. Returns the Sha of every 'dist' commit that sits below another kind of commit (callers: @(Get-...));
# nothing when the branch is acceptable. Get-PromotionSideCommits keeps the same state in $top.
function Get-BuriedGeneratedCommits([object[]]$Chain) {
    $buried = @()
    $top = $true
    foreach ($c in $Chain) {
        if ($c.Kind -eq 'dist') { if (-not $top) { $buried += $c.Sha } }
        elseif ($c.Kind -ne 'mergein') { $top = $false }
    }
    return $buried   # plain return: callers wrap the call in @() so zero, one or many results all have a true .Count
}

# Promote-Develop.ps1: the file rule of the generated web files commit, on the list of names the GitHub commit API gives (every
# `filename`, and a renamed file's `previous_filename` too). Ok only when the list is not empty, has fewer than 3000 names (the API
# stops listing there, so more is not trusted) and every name is under one of the three generated folders (case sensitive). The same
# rule Get-PromotionSideCommits applies with git (`diff --no-renames --name-only`). Line ends are tolerated (a CRLF from gh on Windows).
function Test-GeneratedFileList([string[]]$Files) {
    $names = @($Files | ForEach-Object { "$_".TrimEnd("`r") } | Where-Object { $_ -ne '' })
    $outside = @($names | Where-Object { $_ -cnotmatch '^(web/dist|cmd/unravis-setup/ui|cmd/unravis-lite/ui)/' })
    return [pscustomobject]@{ Ok = ($names.Count -gt 0 -and $names.Count -lt 3000 -and $outside.Count -eq 0); Count = $names.Count; Outside = $outside }
}

# Promote-Develop.ps1, after promote-dist.mjs pushed the generated commit: throws (the message is shown as is) unless the commit sits
# directly on the head this run checked (exactly one parent, equal to $ExpectedParent) and changes only the generated folders
# (Test-GeneratedFileList on $Files, as the commit API lists them). A function that throws, so the call site has no condition to get wrong.
function Assert-DistCommit([string]$DistSha, [string]$ExpectedParent, [string[]]$Parents, [string[]]$Files, [string]$Branch) {
    $short = if ($DistSha.Length -ge 7) { $DistSha.Substring(0, 7) } else { $DistSha }
    $parents = @($Parents | ForEach-Object { "$_".Trim() } | Where-Object { $_ })
    if ($parents.Count -ne 1 -or $parents[0].ToLowerInvariant() -ne $ExpectedParent.Trim().ToLowerInvariant()) {
        throw "The web files commit $short is not directly on the head this run checked ($($ExpectedParent.Substring(0, [Math]::Min(7, $ExpectedParent.Length)))): someone pushed to $Branch meanwhile. Nothing was merged. Delete the branch on GitHub if it is not yours, and run again."
    }
    $check = Test-GeneratedFileList $Files
    if (-not $check.Ok) {
        throw "The web files commit $short changes files outside web/dist, cmd/unravis-setup/ui and cmd/unravis-lite/ui (or none, or too many to check): $(($check.Outside | Select-Object -First 5) -join ', '). Nothing was merged. Delete the branch $Branch on GitHub and run again."
    }
}

# Promote-Develop.ps1, re-run on a branch that already exists: the first-parent line of the promote branch from its tip ($Tip) down to
# the chosen develop commit ($Stop, not included), tip first, as the entries Get-BuriedGeneratedCommits reads. It is a function of its
# own so Test-ReleaseManager.ps1 can run the very code Promote-Develop runs, over real git, and compare it with Get-PromotionSideCommits.
#   $ReadCommit  scriptblock, called with a sha, returns @{ Parents = <shas>; Subject = <first line>; IsGenerated = <bool> }. IsGenerated
#                is only read for a commit with the generated subject: it means "changes only the three generated folders" (case sensitive).
#   $MergeIns    sha -> @{ Ok; Why } from Test-RemoteMergeIns / Test-CleanMasterMerge: only a CLEAN merge of master is kind 'mergein'.
# Throws when the line has more than $MaxSteps commits or does not reach $Stop. Callers wrap the call in @().
function Get-PromoteBranchChain([string]$Tip, [string]$Stop, [scriptblock]$ReadCommit, [hashtable]$MergeIns, [int]$MaxSteps = 200) {
    $chain = @()
    $cur = $Tip
    $steps = 0
    while ($cur -and $cur -ne $Stop) {
        $steps++
        if ($steps -gt $MaxSteps) { throw "it has more than $MaxSteps commits above the chosen commit on its first-parent line" }
        $c = & $ReadCommit $cur
        $parents = @($c.Parents | Where-Object { $_ })
        if ($parents.Count -eq 0) { throw 'it does not reach the chosen commit along its first-parent line' }
        $kind = 'other'
        if ("$($c.Subject)".StartsWith('Rebuild web files for promotion', [StringComparison]::Ordinal)) {
            if ($parents.Count -eq 1 -and $c.IsGenerated) { $kind = 'dist' }
        }
        elseif ($MergeIns.ContainsKey($cur) -and $MergeIns[$cur].Ok) { $kind = 'mergein' }
        $chain += [pscustomobject]@{ Sha = $cur; Kind = $kind }
        $cur = $parents[0]
    }
    if (-not $cur) { throw 'it does not reach the chosen commit along its first-parent line' }
    return $chain
}

# For each commit, the pull request merged into $Base whose merge (squash) commit IS that commit: @{ sha = @{ N; HeadRef } }.
# One gh call per commit, run side by side (a release since the last one is often 10 to 40 commits). Nothing is cached on disk: a
# cache file an agent could edit would let a direct push pass as "merged". Any gh error counts as "not shown to be a PR".
function Find-MergedPullRequests([string]$Repo, [string[]]$Shas, [string]$Base) {
    $map = @{}
    if (-not $Shas.Count) { return $map }
    $found = @($Shas | ForEach-Object -ThrottleLimit 8 -Parallel {
        $c = $_; $want = $using:Base
        # The commit must BE the PR's merge (squash) commit: a PR that GitHub marks merged only because its head was pushed straight
        # to the branch names another merge commit. (Checked live 21 Nov 2026: every first-parent commit since rc.53 matches.) Branch
        # rules on master and develop (BL-197) are the real stop for direct pushes. GitHub answers this only for commits on the
        # default branch, so master must stay the default branch.
        $json = gh api "repos/$($using:Repo)/commits/$c/pulls" 2>$null
        $hit = $null
        if ($LASTEXITCODE -eq 0 -and $json) {
            $hit = @(($json -join "`n") | ConvertFrom-Json | Where-Object { $_.merged_at -and $_.base.ref -eq $want -and $_.merge_commit_sha -eq $c } | Select-Object -First 1)[0]
        }
        [pscustomobject]@{ Sha = $c; N = $(if ($hit) { [int]$hit.number } else { $null }); HeadRef = $(if ($hit) { "$($hit.head.ref)" } else { '' }) }
    })
    foreach ($f in $found) { if ($f.N) { $map[$f.Sha] = $f } }
    return $map
}

# A pull request into master from develop or a promote/ branch is a promotion of the release train.
function Test-PromotionHeadRef([string]$HeadRef) { return ($HeadRef -ceq 'develop' -or $HeadRef.StartsWith('promote/', [StringComparison]::Ordinal)) }

# First-parent commits in Base..Head that are not the merge of a pull request on GitHub (a direct push to master), and, inside each
# promotion (a PR into master from develop or promote/...), develop commits that are not a pull request merged into develop (a direct
# push to develop) nor a clean merge of master. A promotion must be a merge commit: squashed or rebased, its develop commits could not
# be checked, so it counts as missing. Other PRs into master are not walked (their inner commits were the PR's own review).
# Returns @{ Missing = sha[]; Prs = @{ sha = number }; Develop = sha[] (develop-side commits that came through a PR) }.
function Get-CommitPullRequests([string]$RepoRoot, [string]$Repo, [string]$Base, [string]$Head) {
    $shas = @(git -C $RepoRoot rev-list --first-parent "$Base..$Head")
    if ($LASTEXITCODE -ne 0) { throw "git rev-list $Base..$Head failed." }
    $missing = [System.Collections.Generic.List[string]]::new(); $prs = @{}; $develop = [System.Collections.Generic.List[string]]::new()
    $onMaster = Find-MergedPullRequests $Repo $shas 'master'
    $side = [System.Collections.Generic.List[object]]::new()
    foreach ($c in $shas) {
        if (-not $onMaster.ContainsKey($c)) { $missing.Add($c); continue }
        $prs[$c] = $onMaster[$c].N
        if (Test-PromotionHeadRef $onMaster[$c].HeadRef) {
            $s = Get-PromotionSideCommits $RepoRoot $c
            if (-not $s.Count) { $missing.Add($c); continue }   # promotion squashed or rebased (or empty): its develop side cannot be checked
            foreach ($x in $s) { $side.Add($x) }
        }
    }
    $onDevelop = Find-MergedPullRequests $Repo @($side | ForEach-Object { $_.Sha }) 'develop'
    # GitHub may answer commits/{sha}/pulls for a develop squash commit with only the promotion PR. Then look the commit up in the
    # most recent closed PRs into develop (up to 300) by their merge commit. Same rule: the commit must BE that PR's merge commit.
    $open = @($side | Where-Object { -not $onDevelop.ContainsKey($_.Sha) -and $_.Kind -eq 'pr' })
    if ($open.Count) {
        for ($page = 1; $page -le 3; $page++) {
            $json = gh api "repos/$Repo/pulls?base=develop&state=closed&sort=updated&direction=desc&per_page=100&page=$page" 2>$null
            if ($LASTEXITCODE -ne 0 -or -not $json) { break }
            $list = @(($json -join "`n") | ConvertFrom-Json)
            foreach ($pr in $list) {
                if ($pr.merged_at -and $pr.base.ref -eq 'develop' -and $pr.merge_commit_sha -and -not $onDevelop.ContainsKey($pr.merge_commit_sha)) {
                    $onDevelop[$pr.merge_commit_sha] = [pscustomobject]@{ Sha = $pr.merge_commit_sha; N = [int]$pr.number; HeadRef = "$($pr.head.ref)" }
                }
            }
            if (@($open | Where-Object { -not $onDevelop.ContainsKey($_.Sha) }).Count -eq 0 -or $list.Count -lt 100) { break }
        }
    }
    foreach ($x in $side) {
        if ($onDevelop.ContainsKey($x.Sha)) { $prs[$x.Sha] = $onDevelop[$x.Sha].N; $develop.Add($x.Sha); continue }
        if ($x.Kind -eq 'dist' -and $x.Ok) { Write-Host "Generated web files commit $($x.Sha.Substring(0, 7)) in the promotion: accepted (subject, folders and position checked; check-dist proves the bytes)."; continue }
        if ($x.Kind -eq 'mergein' -and $x.Ok) { continue }   # clean merge of master, or the generated web files commit: nothing new, and not named in the report
        $missing.Add($x.Sha)
    }
    return [pscustomobject]@{ Missing = @($missing | Select-Object -Unique); Prs = $prs; Develop = @($develop) }
}

# PR numbers (from the map above) whose commit changed a sensitive path: master's first-parent commits, and the develop commits
# inside each promotion (so the report names the develop PR, not only "Promote develop ...").
function Get-SensitivePullRequests([string]$RepoRoot, [string]$Base, [string]$Head, $Prs, [string[]]$Develop = @()) {
    $hits = @(git -C $RepoRoot rev-list --first-parent "$Base..$Head" -- $script:ReleaseSensitivePaths)
    foreach ($d in $Develop) {
        git -C $RepoRoot diff --quiet "$d^1" $d -- $script:ReleaseSensitivePaths 2>$null
        if ($LASTEXITCODE -ne 0) { $hits += $d }   # 1 = changed; any git error also names it (report fails safe)
    }
    return , @($hits | ForEach-Object { if ($Prs.ContainsKey($_)) { "#$($Prs[$_])" } else { $_.Substring(0, 7) } } | Select-Object -Unique)
}

# The two signing gates, shared by Sign-Release.ps1, Set-Control.ps1 and Refresh-Feed.ps1.
#  Baseline: the tag of the release on the feed (what installed copies run), or $null for a channel's first release.
#  Commit:   the commit whose signing code and key list are about to be used.
# Without -Yes a person types 'reviewed' / 'keys ok', as before. With -Yes nobody is asked; the rules decide:
#  signing code changed -> the commit must be on GitHub's master, every first-parent commit since Baseline must be a merged PR,
#                          and sigtool may depend only on the standard library and internal/update. The diff hash is logged.
#  key list changed     -> every ADDED key must have its private key file in KeyDir (made by Make-Keys). Removed keys are fine.
#  first release        -> every listed key must have its key file in KeyDir.
function Invoke-SigningGates {
    param([string]$RepoRoot, [string]$Repo, [string]$Baseline, [string]$Commit, [string]$KeyDir, [switch]$Yes, [string]$Context, [string]$AuditPath, [string]$SourceDir, [string]$Tool)
    if (-not $SourceDir) { $SourceDir = $RepoRoot }
    $r = [ordered]@{ CodeChanged = $false; DiffSha256 = $null; KeysAdded = @(); KeysRemoved = @() }
    $owner = Get-OwnerKeys $KeyDir
    $ask = { param($word, $q) if ((Read-Host "$q Type '$word' to go on") -ne $word) { throw 'Stopped. Nothing was signed or published.' } }
    $newKeys = (git -C $RepoRoot show "${Commit}:$script:ReleaseTrustedKeysPath") -join "`n"
    if ($LASTEXITCODE -ne 0) { throw "Could not read $script:ReleaseTrustedKeysPath at $Commit." }
    if ($Yes) {
        # With nobody reading along, only code that is on GitHub's master through merged PRs is ever signed, whatever it changes.
        $cmp = gh api "repos/$Repo/compare/master...$Commit" --jq .status 2>$null
        if ($LASTEXITCODE -ne 0 -or ($cmp -ne 'behind' -and $cmp -ne 'identical')) { throw "$Context ($($Commit.Substring(0, 7))) is not part of GitHub's master (compare says '$cmp'). Not signing. Merge it through a pull request first." }
        if ($Baseline) {
            # The commit must come after the release on the feed; an older one would make the PR range empty and pass.
            git -C $RepoRoot merge-base --is-ancestor $Baseline $Commit
            if ($LASTEXITCODE -ne 0) { throw "$Context ($($Commit.Substring(0, 7))) does not contain $Baseline, the release on the feed. Not signing an older or side commit." }
            $pr = Get-CommitPullRequests $RepoRoot $Repo $Baseline $Commit
            if ($pr.Missing.Count) { throw "These commits on master since $Baseline (or, inside a promotion of develop, a pull request merged into develop or a clean merge of master) did not come through a merged pull request: $(($pr.Missing | ForEach-Object { $_.Substring(0, 7) }) -join ', '). Not signing." }
        }
        # SourceDir is a clean checkout of Commit (a throw-away worktree).
        $bad = Get-ForbiddenSigtoolDeps (Get-SigtoolNonStdDeps $SourceDir)
        if ($bad.Count) { throw "The signing tool depends on code outside the standard library and internal/update: $($bad -join ', '). Not signing." }
    }
    if (-not $Baseline) {
        Write-Host 'Trusted public keys in this release:'; $newKeys | Write-Host
        if ($Yes) {
            $c = Compare-KeyLists '' $newKeys $owner
            if ($c.Foreign.Count) { throw "The trusted key list holds keys you have no key file for in ${KeyDir}: $(($c.Foreign | ForEach-Object { "$($_.Role) $($_.Pub)" }) -join '; '). Not signing." }
            Assert-KeysOpen $c.Added $owner $Tool
            Write-Host "-Yes: every trusted key has its key file in $KeyDir and opens with its own passphrase." -ForegroundColor Yellow
            $r.KeysAdded = @($c.Added | ForEach-Object { "$($_.Role) $($_.Pub.Substring(0, 16))" })
        } else { & $ask 'keys ok' "These are your keys and nobody else's." }
        if ($AuditPath) { Write-AuditEntry $AuditPath @{ event = 'signing-gates'; context = $Context; baseline = 'first-release'; commit = $Commit; keys_added = $r.KeysAdded; mode = $(if ($Yes) { 'auto' } else { 'typed' }) } }
        return [pscustomobject]$r
    }
    $codeDiff = git -C $RepoRoot diff --stat $Baseline $Commit -- $script:ReleaseSigningPaths
    if ($LASTEXITCODE -ne 0) { throw "git diff $Baseline $Commit failed; cannot tell whether the signing code changed. Not signing." }
    if ($codeDiff) {
        $r.CodeChanged = $true
        Write-Host "Signing and verifying code changed since ${Baseline}:"; $codeDiff | Write-Host
        $diffText = (git -C $RepoRoot diff $Baseline $Commit -- $script:ReleaseSigningPaths) -join "`n"
        $r.DiffSha256 = Get-TextSha256 $diffText
        if ($Yes) { Write-Host "-Yes: the signing code is on master through merged PRs; diff sha256 $($r.DiffSha256)." -ForegroundColor Yellow }
        else { & $ask 'reviewed' 'You have read that diff (git diff) and it is yours.' }
    }
    $oldKeys = (git -C $RepoRoot show "${Baseline}:$script:ReleaseTrustedKeysPath") -join "`n"
    if ($LASTEXITCODE -ne 0) { throw "Could not read $script:ReleaseTrustedKeysPath at $Baseline." }
    $c = Compare-KeyLists $oldKeys $newKeys $owner
    $r.KeysAdded = @($c.Added | ForEach-Object { "$($_.Role) $($_.Pub.Substring(0, 16))" })
    $r.KeysRemoved = @($c.Removed | ForEach-Object { "$($_.Role) $($_.Pub.Substring(0, 16))" })
    if ($c.Added.Count -or $c.Removed.Count) {
        Write-Host "The list of trusted public keys CHANGED since ${Baseline}: $($c.Added.Count) added, $($c.Removed.Count) removed."
        if ($Yes) {
            if ($c.Foreign.Count) { throw "A trusted key was added that is not one of yours (no key file for it in $KeyDir): $(($c.Foreign | ForEach-Object { "$($_.Role) $($_.Pub)" }) -join '; '). Not signing." }
            Assert-KeysOpen $c.Added $owner $Tool
            Write-Host '-Yes: every added key has its key file and opens with its own passphrase; removed keys only narrow trust.' -ForegroundColor Yellow
        } else { & $ask 'keys ok' 'Every added or removed key is one you made or removed on purpose.' }
    }
    if ($AuditPath) { Write-AuditEntry $AuditPath @{ event = 'signing-gates'; context = $Context; baseline = $Baseline; commit = $Commit; code_changed = $r.CodeChanged; diff_sha256 = "$($r.DiffSha256)"; keys_added = $r.KeysAdded; keys_removed = $r.KeysRemoved; mode = $(if ($Yes) { 'auto' } else { 'typed' }) } }
    return [pscustomobject]$r
}

# A key file is proof of ownership only if it opens: its public key is in clear, so a look-alike JSON file would pass a file check.
# Every key in Keys must have its file in the owner's folder and open with its own Proton Pass entry (sigtool keycheck via Tool).
function Assert-KeysOpen($Keys, $OwnerKeys, [string]$Tool) {
    foreach ($a in @($Keys)) {
        if (-not $a) { continue }
        if (-not $Tool) { throw 'Internal error: no signing tool to check added keys with. Not signing.' }
        $f = $OwnerKeys | Where-Object { -not $_.Problem -and $_.Role -eq $a.Role -and $_.Pub -eq $a.Pub } | Select-Object -First 1
        $ref = if ($f) { Get-ProtonPassRefForKey $f.Name } else { $null }
        if (-not $f -or -not $ref) { throw "Trusted key $($a.Role) $($a.Pub.Substring(0, 16))... has no key file with a known Proton Pass entry. Not signing." }
        $sec = Get-SigningPassphrase -ProtonPassRef $ref -KeyFile $f.Path -Yes
        try { $null = Invoke-WithPassphrase $sec $Tool @('keycheck', '-key', $f.Path, '-role', $a.Role) 2>&1 } finally { $sec.Dispose() }
        if ($LASTEXITCODE -ne 0) { throw "Trusted key $($f.Name) does not open with its Proton Pass entry: not proven to be yours. Not signing." }
    }
}

# Builds sigtool from the current folder (a worktree of the commit being released) into Out. rc.126 (BL-1304): the build of a commit that
# had built a minute earlier failed once with Go's 'package ... is not in std' although the files were there, after Publish and before the
# feed moved, and the whole release stopped for a person. A compile changes nothing outside Out, so it is tried once more; twice is a stop.
function Build-Sigtool([string]$Out) {
    foreach ($try in 1, 2) {
        go build -mod=readonly -o $Out ./tools/release/sigtool
        if ($LASTEXITCODE -eq 0) { return }
        Write-Host "building the signing tool: try $try of 2 failed (exit $LASTEXITCODE); $(go version), GOROOT $(go env GOROOT), GOCACHE $(go env GOCACHE)"
    }
    throw 'building the signing tool failed.'
}

# Builds sigtool from a throw-away worktree of Commit (never the working folder: ignored or hidden files there do not count).
# Returns @{ Dir = worktree; Tool = exe }. The caller removes the worktree with Remove-ToolWorktree.
function New-ToolWorktree([string]$RepoRoot, [string]$Commit, [string]$Work) {
    $dir = Join-Path $Work 'src'
    git -C $RepoRoot worktree add --detach $dir $Commit 2>&1 | Out-Null
    if ($LASTEXITCODE -ne 0) { throw "git worktree add for $Commit failed." }
    $tool = Join-Path $Work 'sigtool.exe'
    # A failed build must not leave the worktree registered in the repository (the caller never gets $dir back to remove it).
    try {
        Push-Location $dir
        try { Build-Sigtool $tool } finally { Pop-Location }
    } catch {
        $err = $_
        Remove-ToolWorktree $RepoRoot $dir
        throw $err
    }
    return [pscustomobject]@{ Dir = $dir; Tool = $tool }
}
function Remove-ToolWorktree([string]$RepoRoot, [string]$Dir) {
    if ($Dir -and (Test-Path -LiteralPath $Dir)) { git -C $RepoRoot worktree remove --force $Dir 2>&1 | Out-Null }
    git -C $RepoRoot worktree prune 2>&1 | Out-Null
}

# ---- passphrase -------------------------------------------------------------------------------------------------------------

# The key passphrase as a SecureString. From Proton Pass when a reference is given. Under -Yes it never falls back to typing
# (a hidden prompt in a window nobody watches stalls the release); it throws with the reason instead.
function Get-SigningPassphrase([string]$ProtonPassRef, [string]$KeyFile, [switch]$Yes) {
    $risks = Get-PassphraseLoggingRisks
    if ($risks.Count) { throw "This PC could log the passphrase: $($risks -join '; '). Turn that policy off for release runs. Not reading it." }
    if ($ProtonPassRef) {
        try { $s = Get-ProtonPassSecret -Reference $ProtonPassRef; Write-Host 'Passphrase read from Proton Pass (not shown).'; return $s }
        catch {
            if ($Yes) { throw "Proton Pass: $($_.Exception.Message) Not asking for the passphrase under -Yes. Fix pass-cli (pass-cli info), then continue." }
            Write-Host "Proton Pass: $($_.Exception.Message)" -ForegroundColor Yellow; Write-Host 'Falling back to typing the passphrase.' -ForegroundColor Yellow
        }
    } elseif ($Yes) { throw 'No Proton Pass reference for this key, and -Yes never asks for a passphrase. Pass -PassphraseFromProtonPass.' }
    return (Read-Host "Passphrase for $KeyFile" -AsSecureString)
}

# Runs one sigtool command with the passphrase on its standard input. The plain text lives only for that call.
# (A scriptblock would not pass its pipeline input on to a program inside it, so the program and its arguments are given.)
function Invoke-WithPassphrase([System.Security.SecureString]$Secure, [string]$Tool, [string[]]$Arguments) {
    $plain = [System.Net.NetworkCredential]::new('', $Secure).Password
    try { $plain | & $Tool @Arguments } finally { $plain = $null }
}

# PowerShell settings that would write what a script pipes to a program into a log (Group Policy). Returns the reasons.
function Get-PassphraseLoggingRisks {
    $out = @()
    if (-not $IsWindows) { return , $out }
    $checks = @(@('Transcription', 'EnableTranscripting', 'PowerShell transcription'), @('ModuleLogging', 'EnableModuleLogging', 'PowerShell module logging'))
    # pwsh 7 reads PowerShellCore policies (and the Windows PowerShell ones when told to); check both, plus its config file.
    foreach ($hive in 'HKLM:', 'HKCU:') {
        foreach ($base in "$hive\SOFTWARE\Policies\Microsoft\Windows\PowerShell", "$hive\SOFTWARE\Policies\Microsoft\PowerShellCore") {
            foreach ($p in $checks) {
                $v = (Get-ItemProperty -LiteralPath "$base\$($p[0])" -Name $p[1] -ErrorAction SilentlyContinue).($p[1])
                if ($v -eq 1) { $out += "$($p[2]) is on ($base policy)" }
            }
        }
    }
    $cfg = Join-Path $PSHOME 'powershell.config.json'
    if (Test-Path -LiteralPath $cfg) {
        try {
            $j = Get-Content -Raw -LiteralPath $cfg | ConvertFrom-Json
            foreach ($scope in @($j.PowerShellPolicies, $j.'Microsoft.PowerShell:PowerShellPolicies')) {
                if (-not $scope) { continue }
                if ($scope.Transcription.EnableTranscripting) { $out += "PowerShell transcription is on ($cfg)" }
                if ($scope.ModuleLogging.EnableModuleLogging) { $out += "PowerShell module logging is on ($cfg)" }
            }
        } catch { $out += "$cfg cannot be read, so its logging settings are unknown" }
    }
    return , $out
}

# ---- audit log, state, lock -------------------------------------------------------------------------------------------------

function Get-ReleaseDataDir {
    $base = if ($env:UNRAVIS_RELEASE_DATA) { $env:UNRAVIS_RELEASE_DATA } elseif ($IsWindows) { Join-Path ([Environment]::GetFolderPath('LocalApplicationData')) 'Unravis\release' } else { Join-Path $HOME '.local/share/unravis-release' }
    New-Item -ItemType Directory -Force -Path $base | Out-Null
    return $base
}

# Appends one JSON line. Each line carries prev = SHA-256 of the line before it, so an edited or removed line breaks the chain.
# Only plain values are written; a field whose name mentions a pass or secret is refused (defence against a careless caller).
function Write-AuditEntry([string]$Path, [hashtable]$Fields) {
    foreach ($k in $Fields.Keys) { if ($k -match 'pass|secret|token') { throw "Audit field '$k' is not allowed." } }
    $prev = '0' * 64
    if (Test-Path -LiteralPath $Path) {
        $last = Get-Content -LiteralPath $Path -Tail 1
        if ($last) { $prev = Get-TextSha256 $last }
    }
    $e = [ordered]@{ ts = [DateTime]::UtcNow.ToString('o'); prev = $prev }
    foreach ($k in ($Fields.Keys | Sort-Object)) { $e[$k] = $Fields[$k] }
    $line = $e | ConvertTo-Json -Compress -Depth 4
    [System.IO.File]::AppendAllText($Path, $line + "`n", [System.Text.UTF8Encoding]::new($false))
}

# Checks the chain. Returns @{ Ok; Lines; BrokenAt (1-based line, 0 when fine) }.
function Test-AuditChain([string]$Path) {
    if (-not (Test-Path -LiteralPath $Path)) { return [pscustomobject]@{ Ok = $true; Lines = 0; BrokenAt = 0 } }
    $lines = @(Get-Content -LiteralPath $Path | Where-Object { $_ -ne '' })
    $prev = '0' * 64
    for ($i = 0; $i -lt $lines.Count; $i++) {
        try { $e = $lines[$i] | ConvertFrom-Json } catch { return [pscustomobject]@{ Ok = $false; Lines = $lines.Count; BrokenAt = $i + 1 } }
        if ($e.prev -ne $prev) { return [pscustomobject]@{ Ok = $false; Lines = $lines.Count; BrokenAt = $i + 1 } }
        $prev = Get-TextSha256 $lines[$i]
    }
    return [pscustomobject]@{ Ok = $true; Lines = $lines.Count; BrokenAt = 0 }
}

# One release at a time on this PC. The OS drops the lock if the process dies, so a crash never leaves it stuck.
# lock-info.json (beside it) says who holds it, so a second run can answer "busy: who, which step" instead of a bare refusal.
function Enter-ReleaseLock([string]$Dir) {
    $p = Join-Path $Dir 'release.lock'
    try { return [System.IO.File]::Open($p, [System.IO.FileMode]::OpenOrCreate, [System.IO.FileAccess]::ReadWrite, [System.IO.FileShare]::None) }
    catch {
        $who = ''
        try {
            $i = Get-Content -Raw -LiteralPath (Join-Path $Dir 'lock-info.json') | ConvertFrom-Json
            $who = " Held by $($i.requester) (pid $($i.pid)) for $(if ($i.version) { $i.version } else { '(choosing the version)' }), at '$($i.stage)', since $($i.started)."
        } catch {}
        throw "Another release is running on this PC (release.lock is held).$who Wait for it, or pass -WaitMinutes."
    }
}
# The running release process (the re-run from the worktree) holds its own lock for as long as it lives. A bootstrap that was killed
# leaves that process running: nobody may take the release over, or clean up its worktree, while it holds this.
function Enter-RunLock([string]$Dir) {
    return [System.IO.File]::Open((Join-Path $Dir 'run.lock'), [System.IO.FileMode]::OpenOrCreate, [System.IO.FileAccess]::ReadWrite, [System.IO.FileShare]::None)
}
function Set-LockInfo([string]$Dir, [hashtable]$Fields) {
    $tmp = Join-Path $Dir 'lock-info.json.tmp'
    [System.IO.File]::WriteAllText($tmp, ($Fields | ConvertTo-Json), [System.Text.UTF8Encoding]::new($false))
    Move-Item -LiteralPath $tmp -Destination (Join-Path $Dir 'lock-info.json') -Force
}

# ---- release lock on GitHub (one release at a time for everyone; readable from any session) ---------------------------------------
# A branch "release-lock" with one file, lock.json. Writes are compare-and-swap through the contents API (the file's blob sha must be
# the one that was read), so two claims at once cannot both win. It is advisory for everything except Release.ps1: other sessions
# read it to see "busy, who, which step" and whether merges to master should wait. It carries no secret and is never trusted for
# signing: every signing decision still comes from git, the feed and the checks.
$script:ReleaseLockBranch = 'release-lock'
$script:ReleaseLockLeaseMinutes = 180

function Invoke-GhApi([string[]]$Arguments, [string]$Body) {
    # Returns @{ Ok; Status; Json; Text }. Never throws; a transient failure is retried by the caller. Body (JSON) goes in on stdin.
    $out = if ($Body) { $Body | gh api @Arguments --input - 2>&1 } else { gh api @Arguments 2>&1 }
    $code = $LASTEXITCODE
    $text = ($out | ForEach-Object { "$_" }) -join "`n"
    $status = if ($text -match 'HTTP (\d{3})') { [int]$Matches[1] } else { 0 }
    $json = $null
    if ($code -eq 0 -and $text) { try { $json = $text | ConvertFrom-Json } catch {} }
    return [pscustomobject]@{ Ok = ($code -eq 0); Status = $status; Json = $json; Text = $text }
}

# What the lock says now: @{ Sha = blob sha ('' when the branch does not exist yet); Record = object or $null }.
function Read-RemoteLock([string]$Repo) {
    for ($try = 1; $try -le 3; $try++) {
        $r = Invoke-GhApi @("repos/$Repo/contents/lock.json?ref=$script:ReleaseLockBranch")
        if ($r.Ok -and $r.Json.content) {
            $rec = $null
            try { $rec = ([System.Text.Encoding]::UTF8.GetString([Convert]::FromBase64String(([string]$r.Json.content -replace '\s', ''))) | ConvertFrom-Json) } catch { throw "lock.json on the $script:ReleaseLockBranch branch is not readable. Fix or delete that branch." }
            return [pscustomobject]@{ Sha = [string]$r.Json.sha; Record = $rec }
        }
        if ($r.Status -eq 404 -or $r.Text -match 'Not Found') { return [pscustomobject]@{ Sha = ''; Record = $null } }
        Start-Sleep -Seconds (2 * $try)
    }
    throw 'Could not read the release lock from GitHub (network or token). A release needs GitHub anyway; try again.'
}

# Writes the record. ExpectSha is the blob sha that was read ('' to create the branch). Returns the new blob sha, or throws a message
# starting with LOCK-CONFLICT when somebody else wrote first.
function Write-RemoteLock([string]$Repo, $Record, [string]$ExpectSha, [string]$Message) {
    $json = ($Record | ConvertTo-Json -Depth 6)
    $b64 = [Convert]::ToBase64String([System.Text.Encoding]::UTF8.GetBytes($json + "`n"))
    for ($try = 1; $try -le 3; $try++) {
        if ($ExpectSha) {
            $r = Invoke-GhApi @('-X', 'PUT', "repos/$Repo/contents/lock.json", '-f', "message=$Message", '-f', "content=$b64", '-f', "branch=$script:ReleaseLockBranch", '-f', "sha=$ExpectSha")
            if ($r.Ok) { return [string]$r.Json.content.sha }
        } else {
            # First write ever: an orphan commit holding only lock.json. Creating the ref fails if it exists, which is the compare step.
            $blob = Invoke-GhApi @('-X', 'POST', "repos/$Repo/git/blobs", '-f', "content=$b64", '-f', 'encoding=base64')
            if (-not $blob.Ok) { Start-Sleep -Seconds (2 * $try); continue }
            $tree = Invoke-GhApi @('-X', 'POST', "repos/$Repo/git/trees") (@{ tree = @(@{ path = 'lock.json'; mode = '100644'; type = 'blob'; sha = [string]$blob.Json.sha }) } | ConvertTo-Json -Depth 4 -Compress)
            if (-not $tree.Ok) { Start-Sleep -Seconds (2 * $try); continue }
            $commit = Invoke-GhApi @('-X', 'POST', "repos/$Repo/git/commits", '-f', "message=$Message", '-f', "tree=$($tree.Json.sha)")
            if (-not $commit.Ok) { Start-Sleep -Seconds (2 * $try); continue }
            $ref = Invoke-GhApi @('-X', 'POST', "repos/$Repo/git/refs", '-f', "ref=refs/heads/$script:ReleaseLockBranch", '-f', "sha=$($commit.Json.sha)")
            if ($ref.Ok) { return [string]$blob.Json.sha }
            $r = $ref
            if ($ref.Status -eq 422 -and $ref.Text -match 'already exists') {
                # The branch is there but lock.json is gone (deleted by hand): create the file on it. Fails if it exists (somebody was first).
                $put = Invoke-GhApi @('-X', 'PUT', "repos/$Repo/contents/lock.json", '-f', "message=$Message", '-f', "content=$b64", '-f', "branch=$script:ReleaseLockBranch")
                if ($put.Ok) { return [string]$put.Json.content.sha }
                $r = $put
            }
        }
        if ($r.Status -eq 409 -or $r.Status -eq 422 -or $r.Text -match 'does not match|already exists') { throw "LOCK-CONFLICT: somebody else changed the release lock first ($($r.Status))." }
        Start-Sleep -Seconds (2 * $try)
    }
    throw 'Could not write the release lock to GitHub (network or token).'
}

# Pure. The lock record. No secret can be put in it.
function New-LockRecord([hashtable]$Fields) {
    $r = [ordered]@{ v = 1; state = 'held'; id = ''; host = ''; pid = 0; requester = ''; started = ''; heartbeat = ''
                     channel = ''; version = ''; stage = ''; commit = ''; holdMerges = $true; lease_minutes = $script:ReleaseLockLeaseMinutes; reason = ''; last = $null }
    foreach ($k in $Fields.Keys) {
        if ($k -match 'pass|secret|token|key') { throw "Lock field '$k' is not allowed." }
        $r[$k] = $Fields[$k]
    }
    return $r
}

# Pure. Is this record a live claim on the release? LocalFree = this process holds release.lock on this PC, so no other process
# here can be running a release: a "held" record from this PC is then a crashed run's.
function Test-ReleaseLockBusy($Rec, [string]$HostId, [datetime]$Now, [bool]$LocalFree, [bool]$HolderAlive = $false) {
    if (-not $Rec -or $Rec.state -ne 'held') { return [pscustomobject]@{ Busy = $false; Stale = $false; Reason = 'free' } }
    if ($Rec.host -eq $HostId) {
        # HolderAlive: the process named in the record still runs (it can hold a different release.lock when UNRAVIS_RELEASE_DATA differs).
        if ($HolderAlive) { return [pscustomobject]@{ Busy = $true; Stale = $false; Reason = 'running on this PC (its process is alive)' } }
        if ($LocalFree) { return [pscustomobject]@{ Busy = $false; Stale = $true; Reason = "stale: $($Rec.version) was started on this PC and its process is gone (crashed run); it is continued, not dropped" } }
        return [pscustomobject]@{ Busy = $true; Stale = $false; Reason = 'running on this PC' }
    }
    $lease = if ($Rec.lease_minutes) { [double]$Rec.lease_minutes } else { $script:ReleaseLockLeaseMinutes }
    $age = try { ($Now.ToUniversalTime() - ([datetime]$Rec.heartbeat).ToUniversalTime()).TotalMinutes } catch { [double]::MaxValue }   # damaged record = expired
    if ($age -gt $lease) { return [pscustomobject]@{ Busy = $false; Stale = $true; Reason = ("stale: no sign of life from the other PC for {0:N0} minutes (lease $lease)" -f $age) } }
    return [pscustomobject]@{ Busy = $true; Stale = $false; Reason = 'running on another PC' }
}

# Opaque id of this PC for the lock record (the record is on GitHub: no machine or user name goes there).
function Get-HostId { return (Get-TextSha256 ('unravis-release|' + [Environment]::MachineName.ToLowerInvariant())).Substring(0, 12) }

# Is the process named in a lock record still the one that started it? (A reused pid starts later than the record.)
function Test-HolderAlive([int]$ProcId, $Started) {
    if ($ProcId -le 0) { return $false }
    $p = try { Get-Process -Id $ProcId -ErrorAction Stop } catch { return $false }
    # A process whose start time cannot be read (access denied) still exists: counted as alive, so nothing is taken over from under it.
    try { return ($p.StartTime.ToUniversalTime() -le ([datetime]$Started).ToUniversalTime().AddSeconds(10)) } catch { return $true }
}

# The commit the audit log says was tagged for this version ('' if there is none). A resumed run must pin exactly that commit.
function Get-AuditTaggedCommit([string]$AuditPath, [string]$Version) {
    if (-not (Test-Path -LiteralPath $AuditPath)) { return '' }
    $c = ''
    foreach ($l in (Get-Content -LiteralPath $AuditPath)) {
        if (-not $l) { continue }
        try { $e = $l | ConvertFrom-Json } catch { continue }
        if (($e.event -eq 'tagged' -or $e.event -eq 'tagging') -and $e.version -eq $Version -and $e.commit) { $c = [string]$e.commit }
        elseif ($e.event -eq 'tag-failed' -and $e.version -eq $Version) { $c = '' }   # the push did not leave a tag on GitHub: that attempt vouches for nothing
    }
    return $c
}

# Pure. One line a person or an agent can act on.
# Text from the lock record is shown to people and agents: only printable characters, cut short, so it cannot carry instructions in bulk.
function Get-SafeText($Text, [int]$Max = 60) {
    $t = ([string]$Text -replace '[^\p{L}\p{N} ._:@/+\-]', '?')
    if ($t.Length -gt $Max) { $t = $t.Substring(0, $Max) + '...' }
    return $t
}
function Format-LockBusy($Rec, [datetime]$Now, [string]$HostId = '') {
    $age = ''
    try { $age = ', last sign of life {0:N0} min ago' -f ($Now.ToUniversalTime() - ([datetime]$Rec.heartbeat).ToUniversalTime()).TotalMinutes } catch {}
    $v = if ($Rec.version) { Get-SafeText $Rec.version 30 } else { '(choosing the version)' }
    return "BUSY: a release is running: $v ($(Get-SafeText $Rec.channel 10)), step '$(Get-SafeText $Rec.stage 20)', started $(Get-SafeText $Rec.started 30) by $(Get-SafeText $Rec.requester 40)$(if ($HostId) { if ($Rec.host -eq $HostId) { ' on this PC' } else { ' on another PC' } })$age. Hold merges to master: $([bool]$Rec.holdMerges). Pass -WaitMinutes N to queue behind it, or run -Status."
}

# Claims or changes the record while holding it. Throws 'lock lost' when the record now belongs to another run.
function Update-RemoteLock([string]$Repo, [string]$Id, [hashtable]$Fields, [string]$Message = 'release lock') {
    for ($try = 1; $try -le 2; $try++) {
        $cur = Read-RemoteLock $Repo
        if (-not $cur.Record -or $cur.Record.id -ne $Id) { throw 'lock lost: the release lock now belongs to another run (or was removed). Stopping.' }
        $rec = [ordered]@{}
        foreach ($p in $cur.Record.PSObject.Properties) { $rec[$p.Name] = $p.Value }
        foreach ($k in $Fields.Keys) {
            if ($k -match 'pass|secret|token|key') { throw "Lock field '$k' is not allowed." }
            $rec[$k] = $Fields[$k]
        }
        $rec['heartbeat'] = [DateTime]::UtcNow.ToString('o')
        try { return (Write-RemoteLock $Repo $rec $cur.Sha $Message) } catch { if ($_.Exception.Message -notmatch '^LOCK-CONFLICT' -or $try -eq 2) { throw } }
    }
}

# ---- choosing what to release -----------------------------------------------------------------------------------------------

# Pure. Which master commit to release, from the CI runs on master (newest run per commit decides). Commits are newest first
# (first-parent history of origin/master). Result.Status: green (Commit is set), waiting (head's CI is not finished), red (head's CI
# failed), none (LastGreen asked and no recent commit has a green run).
function Select-PinnedCommit([string[]]$Commits, $Runs, [switch]$LastGreen) {
    $verdict = {
        param($sha)
        $r = @($Runs | Where-Object { $_.headSha -eq $sha } | Sort-Object { [long]$_.databaseId } -Descending | Select-Object -First 1)
        if (-not $r.Count -or -not $r[0]) { return 'norun' }
        if ($r[0].status -ne 'completed') { return 'waiting' }
        if ($r[0].conclusion -eq 'success') { return 'green' }
        if ($r[0].conclusion -eq 'cancelled') { return 'cancelled' }
        return 'red'
    }
    if (-not $Commits.Count) { return [pscustomobject]@{ Status = 'none'; Commit = $null; Why = 'no commits' } }
    $head = & $verdict $Commits[0]
    if ($head -eq 'green') { return [pscustomobject]@{ Status = 'green'; Commit = $Commits[0]; Why = 'master head has green CI' } }
    if ($LastGreen) {
        foreach ($c in $Commits) { if ((& $verdict $c) -eq 'green') { return [pscustomobject]@{ Status = 'green'; Commit = $c; Why = "newest master commit with green CI (head is $head)" } } }
        return [pscustomobject]@{ Status = 'none'; Commit = $null; Why = 'no recent master commit has green CI' }
    }
    if ($head -eq 'red') { return [pscustomobject]@{ Status = 'red'; Commit = $null; Why = 'CI failed on master head' } }
    if ($head -eq 'cancelled') { return [pscustomobject]@{ Status = 'red'; Commit = $null; Why = 'CI on master head was cancelled (re-run it, or use -LastGreen)' } }
    return [pscustomobject]@{ Status = 'waiting'; Commit = $null; Why = "CI on master head is $head" }
}

function Get-CiEvidenceJson([string]$Repo, [string]$Path) {
    try { $result = Invoke-GhApi @("repos/$Repo/$Path") }
    catch { throw "Could not read CI evidence from GitHub ($Path)." }
    if (-not $result.Ok -or $null -eq $result.Json) { throw "Could not read CI evidence from GitHub ($Path)." }
    return $result.Json
}

# One pull request by number. Returns $null when it cannot be read or the answer is not a single JSON object.
function Get-CiPull([string]$Repo, [long]$Number) {
    if ($Number -lt 1) { return $null }
    try { $result = Invoke-GhApi @("repos/$Repo/pulls/$Number") } catch { return $null }
    if (-not $result.Ok -or [string]::IsNullOrWhiteSpace($result.Text)) { return $null }
    try { $pr = $result.Text | ConvertFrom-Json -NoEnumerate } catch { return $null }
    # [pscustomobject] matches any wrapped value, a JSON list included, so test the concrete type.
    if ($pr -isnot [System.Management.Automation.PSCustomObject]) { return $null }
    return $pr
}

function Get-CiTreeProof([string]$Repo, [string]$Run) {
    $list = Get-CiEvidenceJson $Repo "actions/runs/$Run/artifacts?name=tree-proof&per_page=100"
    if ($list.artifacts -isnot [array] -or $list.total_count -ne $list.artifacts.Count) { throw "CI run $Run returned an invalid artifact list." }
    $proof = @($list.artifacts | Where-Object { $_.name -ceq 'tree-proof' })
    if ($proof.Count -eq 0) { return $null }
    if ($proof.Count -ne 1 -or $proof[0].expired -isnot [bool]) {
        throw "CI run $Run has an ambiguous or invalid tree-proof artifact."
    }
    if ($proof[0].expired) {
        Write-Host "CI run $Run tree-proof artifact expired. GitHub retains tree proofs for 14 days."
        return $null
    }
    if ([string]$proof[0].size_in_bytes -notmatch '^\d{1,5}$' -or $proof[0].size_in_bytes -lt 1 -or $proof[0].size_in_bytes -gt 32768) {
        throw "CI run $Run has invalid tree-proof artifact size metadata."
    }
    $temp = [IO.Path]::GetFullPath([IO.Path]::GetTempPath())
    $dir = [IO.Path]::GetFullPath((Join-Path $temp ('unravis-tree-proof-' + [guid]::NewGuid().ToString('N'))))
    if ((Split-Path -Parent $dir).TrimEnd('\', '/') -ne $temp.TrimEnd('\', '/')) { throw 'Invalid CI proof download directory.' }
    New-Item -ItemType Directory -Path $dir | Out-Null
    try {
        $download = Invoke-GhCapture @('run', 'download', $Run, '--repo', $Repo, '--name', 'tree-proof', '--dir', $dir)
        if ($null -eq $download) { throw "Could not download tree-proof for CI run $Run." }
        try {
            $file = Get-Item -LiteralPath (Join-Path $dir 'tree-proof.json') -ErrorAction Stop
            if ($file.Length -gt 32768) { throw 'CI proof is too large.' }
            $text = Get-Content -LiteralPath $file.FullName -Raw -ErrorAction Stop
            if ($text -notmatch '^\s*\{') { throw 'CI proof must be a JSON object.' }
            $json = ConvertFrom-Json -InputObject $text -ErrorAction Stop
        } catch { throw "CI run $Run has an unreadable tree-proof.json." }
        if ($json.schema -ne 1 -or $json.full -isnot [bool]) {
            throw "CI run $Run has an invalid tree-proof.json."
        }
        return $json
    } finally {
        Remove-Item -LiteralPath $dir -Recurse -Force -ErrorAction SilentlyContinue
    }
}

function Assert-CiFullJobs($Attempt, [string]$Run, [string]$Commit) {
    if ($Attempt.jobs -isnot [array] -or $Attempt.total_count -ne $Attempt.jobs.Count) {
        throw "CI run $Run returned an incomplete or invalid job list."
    }
    $heavyJobs = @('go-tests', 'go-race', 'package', 'package-checks', 'web', 'linux-tests', 'linux-lint', 'desktop-sidecar', 'powershell-syntax')
    # Test-TreeGreen.ps1 builds its job list from the matrices in ci.yml, so it fails when a number here is out of date.
    $matrix = @{ 'go-tests' = 4; 'go-race' = 7; 'linux-tests' = 4; 'desktop-sidecar' = 2 }
    foreach ($name in $heavyJobs) {
        $expected = 1
        if ($matrix.ContainsKey($name)) { $expected = $matrix[$name] }
        $jobs = @($Attempt.jobs | Where-Object { $_.name -ceq $name -or $_.name -clike "$name (*)" })
        $names = @($jobs | Select-Object -ExpandProperty name -Unique)
        $bad = @($jobs | Where-Object {
            $_.status -cne 'completed' -or $_.conclusion -cne 'success' -or [string]$_.run_id -cne $Run -or $_.head_sha -cne $Commit
        })
        if ($jobs.Count -ne $expected -or $names.Count -ne $expected -or $bad.Count -ne 0) {
            throw "CI run $Run needs successful $name jobs from this attempt without a reuse receipt. Tree proofs are retained for 14 days."
        }
    }
}

# Returns the full source run ID when a green master run reused CI.
function Get-CiReuseEvidence([string]$Root, [string]$Repo, [string]$Run, [string]$Commit) {
    if ($Run -cnotmatch '^[1-9][0-9]{0,19}\z' -or $Commit -cnotmatch '^[0-9a-f]{40}\z') { throw 'Invalid CI run ID or release commit.' }
    $current = Get-CiEvidenceJson $Repo "actions/runs/$Run"
    if ([string]$current.id -cne $Run -or [string]$current.run_attempt -cnotmatch '^[1-9][0-9]*\z' -or
        $current.status -cne 'completed' -or $current.conclusion -cne 'success' -or $current.path -cnotmatch '^\.github/workflows/ci\.yml(?:@.+)?$' -or
        $current.head_sha -cne $Commit -or $current.event -cne 'push' -or $current.head_branch -cne 'master') {
        throw "CI run $Run does not identify the successful master push and attempt."
    }
    $attemptPath = "actions/runs/$Run/attempts/$($current.run_attempt)/jobs?per_page=100"
    $proof = Get-CiTreeProof $Repo $Run
    if ($null -eq $proof) {
        Assert-CiFullJobs (Get-CiEvidenceJson $Repo $attemptPath) $Run $Commit
        return $null
    }
    if ($proof.full -eq $true -and -not $proof.PSObject.Properties['reused_from']) { return $null }
    $source = [string]$proof.reused_from
    if ($proof.full -ne $false -or $source -cnotmatch '^[1-9][0-9]{0,19}\z' -or $source -eq $Run) {
        throw "CI run $Run has an invalid reused_from value."
    }
    try { $tree = & git -C $Root rev-parse "${Commit}^{tree}" 2>$null }
    catch { throw 'Could not read the release commit tree from Git.' }
    if ($LASTEXITCODE -ne 0 -or $tree -isnot [string] -or $tree -cnotmatch '^[0-9a-f]{40}\z' -or $proof.tree -cne $tree -or $proof.commit -cne $Commit) {
        throw "CI run $Run tree proof does not match the release commit $Commit."
    }
    try { $base = & git -C $Root rev-parse "${Commit}^1" 2>$null }
    catch { throw 'Could not read the release commit first parent from Git.' }
    if ($LASTEXITCODE -ne 0 -or $base -isnot [string] -or $base -cnotmatch '^[0-9a-f]{40}\z' -or $proof.base -cne $base) {
        throw "CI run $Run tree proof does not match the release commit's lint base."
    }
    if ([string]$proof.run_id -cne $Run -or [string]$proof.run_attempt -cnotmatch '^[1-9][0-9]*\z' -or
        $proof.event -cne 'push' -or $proof.ref -cne 'refs/heads/master') {
        throw "CI run $Run tree proof does not identify the successful master push and attempt."
    }
    if ($current.run_attempt -gt $proof.run_attempt) {
        # An all-jobs rerun with reuse disabled can leave the earlier receipt behind. The current attempt
        # must itself have passed build with the reuse step skipped. An inherited build proves nothing here.
        $attempt = Get-CiEvidenceJson $Repo $attemptPath
        $build = @($attempt.jobs | Where-Object {
            $_.name -ceq 'build' -and $_.status -ceq 'completed' -and $_.conclusion -ceq 'success' -and
            [string]$_.run_id -ceq $Run -and $_.head_sha -ceq $Commit
        })
        $verify = @($build | ForEach-Object { $_.steps } | Where-Object { $_.name -ceq 'Verify reused CI or write full CI tree proof' })
        if ($attempt.jobs -is [array] -and $attempt.total_count -eq $attempt.jobs.Count -and
            $build.Count -eq 1 -and $verify.Count -eq 1 -and $verify[0].conclusion -ceq 'skipped') {
            Assert-CiFullJobs $attempt $Run $Commit
            return $null
        }
    }
    if ($current.run_attempt -ne $proof.run_attempt) { throw "CI run $Run tree proof is from a different attempt." }
    $original = Get-CiTreeProof $Repo $source
    $runInfo = Get-CiEvidenceJson $Repo "actions/runs/$source"
    if (-not $original -or $original.full -ne $true -or $original.PSObject.Properties['reused_from'] -or
        [string]$original.run_id -cne $source -or [string]$runInfo.id -cne $source -or $original.run_attempt -ne 1 -or $runInfo.run_attempt -ne 1 -or
        $runInfo.status -cne 'completed' -or $runInfo.conclusion -cne 'success' -or $runInfo.path -cnotmatch '^\.github/workflows/ci\.yml(?:@.+)?$') {
        throw "CI run $Run reused run $source, which has no successful full CI proof."
    }
    if ($original.tree -cne "$tree" -or $original.base -cne "$base" -or
        $proof.workflow_sha256 -cnotmatch '^[0-9a-f]{64}$' -or $proof.local_ci_sha256 -cnotmatch '^[0-9a-f]{64}$' -or
        $original.workflow_sha256 -cne $proof.workflow_sha256 -or $original.local_ci_sha256 -cne $proof.local_ci_sha256) {
        throw "CI run $Run and full CI run $source disagree on the tree, workflow hashes or lint base."
    }
    if ($original.commit -cnotmatch '^[0-9a-f]{40}\z' -or $original.event -cne $runInfo.event) {
        throw "Full CI run $source has an invalid proof commit or event."
    }
    $sourceCommit = Get-CiEvidenceJson $Repo "git/commits/$($original.commit)"
    $parents = @($sourceCommit.parents)
    $sourcePush = $original.event -ceq 'push' -and $original.ref -ceq 'refs/heads/master' -and
        $runInfo.head_branch -ceq 'master' -and $runInfo.head_sha -ceq $original.commit
    $sourcePr = $original.event -ceq 'pull_request' -and $original.ref -cmatch '^refs/pull/\d+/merge$' -and
        $parents.Count -eq 2 -and $runInfo.head_sha -cin @($original.commit, $parents[1].sha)
    if ($sourceCommit.sha -cne $original.commit -or $sourceCommit.tree.sha -cne "$tree" -or
        $parents.Count -eq 0 -or $parents[0].sha -cne "$base" -or (-not $sourcePush -and -not $sourcePr)) {
        throw "Full CI run $source does not identify the checked-out commit and tree."
    }
    if ($sourcePr) {
        if (-not [object]::Equals($runInfo.head_repository.full_name, $Repo) -or [string]$runInfo.head_sha -cnotmatch '^[0-9a-f]{40}\z') {
            throw "Full CI run $source has a different or missing PR head repository or an invalid head SHA."
        }
        $repoId = $runInfo.repository.id
        $branch = $runInfo.head_branch
        $promotionError = "Full CI run $source does not identify a same-repository promotion PR into master."
        if ($branch -isnot [string] -or ($branch -cne 'develop' -and $branch -cnotmatch '^promote/[0-9a-f]{7,40}\z') -or
            -not [object]::Equals($runInfo.repository.full_name, $Repo) -or
            ($repoId -isnot [int] -and $repoId -isnot [long]) -or $repoId -lt 1) {
            throw $promotionError
        }
        # GitHub empties the run's pull_requests once the PR merges, and reuse is checked after the merge, so read the PR
        # named by the proof's refs/pull/N/merge directly. Other PRs at the same head SHA are never consulted, so nobody can
        # block a release by opening one. The base SHA is bound by the commit's first parent and the merge-tree recompute below.
        if ([string]$original.ref -cnotmatch '^refs/pull/([1-9][0-9]{0,15})/merge\z') { throw $promotionError }
        $number = [long]$Matches[1]
        if ($number -gt 9007199254740991) { throw $promotionError }
        $pr = Get-CiPull $Repo $number
        if ($null -eq $pr) { throw "Full CI run $source could not read its promotion PR." }
        $merged = $pr.merged_at
        $parsed = [datetimeoffset]::MinValue
        $mergedOk = $merged -is [datetime] -or $merged -is [datetimeoffset] -or
            ($merged -is [string] -and [datetimeoffset]::TryParse($merged, [ref]$parsed))
        if ($pr -isnot [System.Management.Automation.PSCustomObject] -or ($pr.number -isnot [int] -and $pr.number -isnot [long]) -or [long]$pr.number -ne $number -or
            -not [object]::Equals($pr.head.sha, $runInfo.head_sha) -or -not $mergedOk -or
            -not [object]::Equals($pr.base.ref, 'master') -or -not [object]::Equals($pr.base.repo.id, $repoId) -or
            -not [object]::Equals($pr.head.ref, $branch) -or -not [object]::Equals($pr.head.repo.id, $repoId)) {
            throw $promotionError
        }
        $ownerLogin = $runInfo.repository.owner.login
        $actorLogin = $runInfo.actor.login
        $triggeringActorLogin = $runInfo.triggering_actor.login
        $ignoreCase = [StringComparison]::OrdinalIgnoreCase
        if ($runInfo.repository.owner -isnot [pscustomobject] -or $ownerLogin -isnot [string] -or [string]::IsNullOrWhiteSpace($ownerLogin) -or
            $runInfo.actor -isnot [pscustomobject] -or $actorLogin -isnot [string] -or -not [string]::Equals($actorLogin, $ownerLogin, $ignoreCase) -or
            ($runInfo.PSObject.Properties['triggering_actor'] -and ($runInfo.triggering_actor -isnot [pscustomobject] -or
                $triggeringActorLogin -isnot [string] -or -not [string]::Equals($triggeringActorLogin, $ownerLogin, $ignoreCase)))) {
            throw "Full CI run $source requires the repository owner's login for PR evidence."
        }
        try {
            $shallow = & git -C $Root rev-parse --is-shallow-repository 2>$null
            if ($LASTEXITCODE -ne 0) { throw 'Could not read repository history.' }
            $history = @()
            if ($shallow -ceq 'true') { $history = @('--unshallow') }
            & git -C $Root --no-replace-objects fetch --quiet --no-tags --no-write-fetch-head @history origin $base $runInfo.head_sha 2>$null | Out-Null
            if ($LASTEXITCODE -ne 0) { throw 'Could not fetch PR history.' }
            if ($history.Count) {
                $stillShallow = & git -C $Root rev-parse --is-shallow-repository 2>$null
                if ($LASTEXITCODE -ne 0 -or $stillShallow -cne 'false') { throw 'PR history is incomplete.' }
            }
            $mergeTree = & git -C $Root --no-replace-objects -c merge.renames=true -c diff.renames=true -c diff.renameLimit=0 -c merge.renameLimit=0 `
                merge-tree --write-tree $base $runInfo.head_sha 2>$null
            if ($LASTEXITCODE -ne 0) { throw 'Could not merge PR history.' }
        } catch { throw "Full CI run $source PR merge tree could not be fetched or recomputed." }
        if ($mergeTree -isnot [string] -or $mergeTree -cne $original.tree -or $mergeTree -cne $tree) {
            throw "Full CI run $source has a different recomputed PR merge tree."
        }
    }
    return $source
}

# Pure. Is the unfinished release in state.json the one to continue? Same rule Release.ps1 always used, kept here so the bootstrap
# (which pins a commit) and the run (which chooses the version) cannot disagree.
function Get-ResumePlan($State, [string]$AskedChannel, [string]$Version, [string[]]$Tags, [bool]$CheckOnly) {
    $no = [pscustomobject]@{ Resuming = $false; Version = $null }
    if ($CheckOnly -or -not $State -or -not $State.version) { return $no }
    if (@('done', 'withdrawn') -contains $State.status) { return $no }
    if ($Version -and $Version -ne $State.version) { return $no }
    $sv = [string]$State.version
    $svChannel = if ($sv.Contains('-')) { 'rc' } else { 'stable' }
    $newest = Get-NewestVersion $Tags
    if ($AskedChannel -and $AskedChannel -ne $svChannel) { return $no }
    if ($newest -and (Compare-SemVer $sv $newest) -lt 0) { return $no }
    return [pscustomobject]@{ Resuming = $true; Version = $sv }
}

# Pure. "Nothing new to release": the newest tag of this kind already holds this commit and that release finished.
# Returns 'done' (say so and stop), 'withdrawn' (refuse: merge a fix first) or $null (go on).
function Get-AlreadyReleased([string]$Channel, [string]$NewestTagOfKind, [string]$NewestTagCommit, [string]$Pinned, $State) {
    if (-not $NewestTagOfKind -or $NewestTagCommit -ne $Pinned) { return $null }
    if ($State -and $State.version -eq ($NewestTagOfKind -replace '^v', '')) {
        if ($State.status -eq 'done') { return 'done' }
        if ($State.status -eq 'withdrawn') { return 'withdrawn' }
    }
    return $null
}

# Waits with a growing pause (5 s, 10 s, 15 s ... capped) instead of a fixed one: quick when the thing finishes soon, light when it does not.
function Get-BackoffSeconds([int]$Attempt, [int]$Cap = 30) { return [Math]::Min($Cap, 5 * [Math]::Max(1, $Attempt)) }

# One place to read where the release machinery is: the GitHub lock (who holds it, which step, whether merges should wait), this PC's
# state.json (the release being worked on) and the last audit entries (the same files the releases dashboard reads).
function Get-ReleaseStatus([string]$Repo, [string]$Dir) {
    $remote = $null; $err = $null
    try { $remote = (Read-RemoteLock $Repo).Record } catch { $err = $_.Exception.Message }
    $info = $null; try { $info = Get-Content -Raw -LiteralPath (Join-Path $Dir 'lock-info.json') | ConvertFrom-Json } catch {}
    $audit = Join-Path $Dir 'audit.jsonl'
    $tail = @()
    if (Test-Path -LiteralPath $audit) { $tail = @(Get-Content -LiteralPath $audit -Tail 8 | ForEach-Object { try { $_ | ConvertFrom-Json } catch { $null } } | Where-Object { $_ }) }
    return [pscustomobject]@{ Lock = $remote; LockError = $err; LocalLock = $info; State = (Get-ReleaseState $Dir); AuditTail = $tail; AuditOk = (Test-AuditChain $audit).Ok }
}
function Show-ReleaseStatus([string]$Repo, [string]$Dir, [bool]$AsJson) {
    $s = Get-ReleaseStatus $Repo $Dir
    if ($AsJson) { $s | ConvertTo-Json -Depth 8; return }
    $l = $s.Lock
    if ($s.LockError) { Write-Host "Lock: could not be read ($($s.LockError))" -ForegroundColor Yellow }
    elseif (-not $l) { Write-Host 'Lock: free (nobody has ever released with it).' -ForegroundColor Green }
    elseif ($l.state -eq 'held') { Write-Host (Format-LockBusy $l (Get-Date) (Get-HostId)) -ForegroundColor Yellow; Write-Host "  pinned commit: $(Get-SafeText $l.commit 40)" }
    else { Write-Host "Lock: free. Last: $(Get-SafeText $l.last.version 30) $(Get-SafeText $l.last.outcome 20) at $(Get-SafeText $l.last.at 30) (asked by $(Get-SafeText $l.last.requester 40))." -ForegroundColor Green }
    if ($s.State) { Write-Host "This PC: release $($s.State.version): last finished stage '$($s.State.stage)', $($s.State.status)$(if ($s.State.reason) { ': ' + $s.State.reason })  (updated $($s.State.updated))" }
    if ($s.LocalLock) { Write-Host "This PC's lock holder: $($s.LocalLock.requester), pid $($s.LocalLock.pid)" }
    Write-Host "Audit log: $(if ($s.AuditOk) { 'chain unbroken' } else { 'CHAIN BROKEN (run -CheckAudit)' }). Last entries:"
    foreach ($e in $s.AuditTail) { Write-Host ("  {0}  {1}  {2}" -f $e.ts, $e.event, $e.version) }
}

# Where a release got to: { version; stage (last stage that finished); status (running|stopped|done); reason; updated }.
function Get-ReleaseState([string]$Dir) {
    $p = Join-Path $Dir 'state.json'
    if (-not (Test-Path -LiteralPath $p)) { return $null }
    try { return Get-Content -Raw -LiteralPath $p | ConvertFrom-Json } catch { return $null }
}
# Extra: fields kept from one run to the next (key, Proton Pass reference, the feed's release before this one). Never secrets.
function Set-ReleaseState([string]$Dir, [string]$Version, [string]$Stage, [string]$Status, [string]$Reason = '', [hashtable]$Extra = @{}) {
    $s = [ordered]@{ version = $Version; stage = $Stage; status = $Status; reason = $Reason; updated = [DateTime]::UtcNow.ToString('o') }
    foreach ($k in $Extra.Keys) { if ($k -match 'pass(?!ref)|secret|token') { throw "State field '$k' is not allowed." }; $s[$k] = $Extra[$k] }
    $tmp = Join-Path $Dir 'state.json.tmp'
    [System.IO.File]::WriteAllText($tmp, ($s | ConvertTo-Json), [System.Text.UTF8Encoding]::new($false))
    Move-Item -LiteralPath $tmp -Destination (Join-Path $Dir 'state.json') -Force
}

# The stage after the last one that finished, in Release.ps1's order.
function Get-ResumeStage([string[]]$Order, [string]$LastDone) {
    $i = $Order.IndexOf($LastDone)
    if ($i -lt 0) { return $Order[0] }
    if ($i + 1 -ge $Order.Count) { return $null }
    return $Order[$i + 1]
}

# ---- run logs for the releases dashboard ------------------------------------------------------------------------------------------
# Release.ps1 keeps what a run printed, and the GitHub Actions logs of its runs, in <data>\logs so the dashboard can show each step's
# log and the tests that ran. Everything here is best effort: a failure only means there is no log, never a changed release. Every line
# is redacted before it is written, and again when the dashboard reads it (internal/releasedash/redact.go: same rules).

$script:LogRx = @{
    Ansi    = [regex]::new('\x1b\[[0-9;?]*[ -/]*[@-~]|\x1b\][^\x07]*\x07', 'Compiled')
    Ctrl    = [regex]::new('[\x00-\x08\x0a-\x1f\x7f]', 'Compiled')
    Token   = [regex]::new('\b(?:gh[pousr]_[A-Za-z0-9]{20,}|github_pat_[A-Za-z0-9_]{20,}|glpat-[A-Za-z0-9_-]{16,}|AKIA[0-9A-Z]{16}|xox[baprs]-[A-Za-z0-9-]{10,}|eyJ[A-Za-z0-9_-]{10,}\.[A-Za-z0-9_-]{10,}\.[A-Za-z0-9_-]{10,})', 'Compiled')
    Bearer  = [regex]::new('(?i)\b(bearer|basic)\s+[A-Za-z0-9._~+/=-]{12,}', 'Compiled')
    Pair    = [regex]::new('(?i)(?<![\w-])([\w-]*(?:pass(?:word|phrase)|nonce|seed[-_ ]?phrase|key[-_ ]?seed|_seed|mnemonic|pwd|secret|token|api[-_ ]?key|authorization|credential|private[-_ ]?key))(["'']?\s*[:=]\s*)("(?:[^"\\]|\\.)*"|''(?:[^''\\]|\\.)*''|.+)', 'Compiled')
    # More secret shapes, the same patterns as the Go reader (explicit [ \t] and [A-Za-z], not \s and \w, so the two agree): a flag with its value
    # after a space or =, an environment style name ending in _PASS or _PIN, and user:password in a URL or after curl -u / --user.
    Flag    = [regex]::new('(?i)((?:^|[ \t])--?(?:pass(?:word|phrase|wd)?|pwd|token|secret|nonce|pin)(?:[ \t]+|=))(?:"[^"]*"|''[^'']*''|[^ \t\r\n\f\v]+)', 'Compiled')
    EnvPass = [regex]::new('(?i)([A-Za-z0-9_]*_(?:pass|passwd|pin)[ \t]*=[ \t]*)[^ \t\r\n\f\v]+', 'Compiled')
    UrlCred = [regex]::new('(://)[^ \t\r\n\f\v/:@]+:[^ \t\r\n\f\v/]+@', 'Compiled')
    UserFlag = [regex]::new('((?:^|[ \t])--?(?:u|user)[ \t]+)[^ \t\r\n\f\v:]+:[^ \t\r\n\f\v]+', 'Compiled')
    KeyBeg  = [regex]::new('-----BEGIN [A-Z0-9 ]*(?:PRIVATE KEY|SECRET KEY|CERTIFICATE)[A-Z ]*-----', 'Compiled')
    KeyEnd  = [regex]::new('-----END [A-Z0-9 ]*(?:PRIVATE KEY|SECRET KEY|CERTIFICATE)[A-Z ]*-----', 'Compiled')
    # A line that can still belong to a key block (nothing, base64, or a header such as Proc-Type: ...), after the CI prefix and time stamp
    # are taken off. Anything else ends a block whose END line never came, so one stray BEGIN line cannot hide the rest of a log.
    # Explicit space characters and not \s, so this agrees with the Go reader (.NET counts more characters as \s). A * is a value GitHub masked.
    KeyBody = [regex]::new('^[ \t\r\f\v]*$|^[ \t\r\f\v]*[A-Za-z0-9+/=_*-]+[ \t\r\f\v]*$|^[ \t\r\f\v]*[A-Za-z][A-Za-z0-9-]{0,30}:[ \t\r\f\v].*$', 'Compiled')
    # What a tool puts in front of each line it echoes (BuildKit "#7 0.512 ", nl or cat -n "  12<TAB>", "> ", "+ "), and a long base64 run.
    KeyPfx  = [regex]::new('^(?:#\d+[ \t]+[\d.]+[ \t]+|[ \t]*\d+\t|[>+][ \t]?)', 'Compiled')
    KeyRun  = [regex]::new('[A-Za-z0-9+/=]{40,}', 'Compiled')
    StampPfx = [regex]::new('^\d{4}-\d\d-\d\dT[\d:.]+Z ?', 'Compiled')
    KeyFile = [regex]::new('(?i)[\w.-]+\.(?:key|pem|pfx|p12|ppk)\b', 'Compiled')
    UserDir = [regex]::new('(?i)([A-Za-z]:[\\/]+Users[\\/]+|/home/|/Users/)[^\\/\s"'']+', 'Compiled')
    # A secret key and its separator; the value after it is read by Open-LogCarry, which goes on to the next key on the line.
    SecretKey = [regex]::new('(?i)([A-Za-z0-9_.-]*(?:password|passwd|passphrase|pwd|secret|token|credential|api[-_]?key|access[-_]?key|private[-_]?key)(?:key|value|hash|string|str|text|data)?)(["'']?\s*[:=]\s*)', 'Compiled')
    SecretWord  = [regex]::new('(?i)password|passphrase|passwd|shared[-_]?access[-_]?key|private[-_]?key|access[-_]?key|account[-_]?key|api[-_]?key|auth[-_]?key|credential|secret|token|pwd|pass|pin', 'Compiled')
}

$script:LogKeyAttrNames = @{ key = $true; name = $true; id = $true; property = $true; setting = $true; param = $true; variable = $true; field = $true; keyname = $true }
$script:LogValueAttrNames = @{ value = $true; val = $true; data = $true; content = $true; text = $true; connectionstring = $true }
$script:LogBenignSecretTails = @{
    count = $true; counts = $true; length = $true; len = $true; size = $true; max = $true; min = $true; limit = $true
    expiry = $true; expires = $true; expiration = $true; ttl = $true; type = $true; name = $true; file = $true; path = $true
    policy = $true; required = $true; enabled = $true; age = $true; status = $true; url = $true; uri = $true; endpoint = $true
    header = $true; headers = $true; field = $true; label = $true; prompt = $true; format = $true; kind = $true; mode = $true
    version = $true; hint = $true; rule = $true; rules = $true; regex = $true; pattern = $true; complexity = $true
}

# One redactor per log: it remembers that it is inside a private key block, which spans many lines. Names (this PC and this user)
# are hidden too; names shorter than three characters are ignored.
function New-LogRedactor([string[]]$Names = @()) {
    $n = @(@($Names) + @([Environment]::MachineName, [Environment]::UserName) | Where-Object { $_ -and $_.Trim().Length -ge 3 } | ForEach-Object { $_.Trim() } | Select-Object -Unique)
    $carry = [pscustomobject]@{ Mode = ''; Indent = 0; Lines = 0; Comments = 0; Quote = ''; Nest = 0; Literal = $false; Depth = 0; Tag = ''; Colon = $false; Bare = $false; Class = ''; TagLines = 0; Sub = $null }
    return [pscustomobject]@{ InKey = $false; KeyLines = 0; Names = $n; Carry = $carry }
}

function Test-IdentChar([char]$Char) {
    return ($Char -ge 'a' -and $Char -le 'z') -or ($Char -ge 'A' -and $Char -le 'Z') -or ($Char -ge '0' -and $Char -le '9') -or $Char -eq '_' -or $Char -eq '.' -or $Char -eq '-'
}

function Test-SecretName([string]$Name, [int]$Limit = 512) {
    if ($Name.Length -eq 0 -or ($Limit -gt 0 -and $Name.Length -gt $Limit)) { return $false }
    foreach ($m in $script:LogRx.SecretWord.Matches($Name)) {
        $word = $m.Value.ToLowerInvariant()
        $tail = $Name.Substring($m.Index + $m.Length)
        if ($tail.Length -gt 128) { $tail = $tail.Substring(0, 128) }
        for ($n = 0; $n -lt $tail.Length; $n++) {
            if (-not (Test-IdentChar $tail[$n])) { $tail = $tail.Substring(0, $n); break }
        }
        if ($word -eq 'pass' -or $word -eq 'pin') {
            if ($tail.Length -eq 0 -and $m.Index -gt 0 -and ($Name[$m.Index - 1] -eq '_' -or $Name[$m.Index - 1] -eq '.' -or $Name[$m.Index - 1] -eq '-')) { return $true }
            continue
        }
        if ($tail.Length -eq 0) { return $true }
        if ($tail -eq 's' -or $tail -eq 'es') { continue }
        if ($tail[0] -eq '_' -or $tail[0] -eq '.' -or $tail[0] -eq '-') {
            $n = 1
            while ($n -lt $tail.Length -and $tail[$n] -ge 'a' -and $tail[$n] -le 'z') { $n++ }
            if (-not $script:LogBenignSecretTails.ContainsKey($tail.Substring(1, $n - 1).ToLowerInvariant())) { return $true }
            continue
        }
        if ($tail[0] -ge '0' -and $tail[0] -le '9') { return $true }
        if ($tail[0] -ge 'A' -and $tail[0] -le 'Z') {
            $n = 1
            while ($n -lt $tail.Length -and $tail[$n] -ge 'a' -and $tail[$n] -le 'z') { $n++ }
            if (-not $script:LogBenignSecretTails.ContainsKey($tail.Substring(0, $n).ToLowerInvariant())) { return $true }
            continue
        }
        if ($tail.StartsWith('key') -or $tail.StartsWith('value') -or $tail.StartsWith('hash') -or $tail.StartsWith('string') -or $tail.StartsWith('str') -or $tail.StartsWith('text') -or $tail.StartsWith('data')) { return $true }
    }
    return $false
}

function Test-SecretTagPrefix([string]$Name) {
    if (Test-SecretName $Name) { return $true }
    $low = $Name.ToLowerInvariant()
    $words = @('password', 'passwd', 'passphrase', 'pwd', 'secret', 'token', 'credential', 'api_key', 'api-key', 'apikey', 'access_key', 'access-key', 'accesskey', 'account_key', 'account-key', 'accountkey', 'shared_access_key', 'shared-access-key', 'sharedaccesskey', 'private_key', 'private-key', 'privatekey', 'auth_key', 'auth-key', 'authkey', 'pass', 'pin')
    foreach ($w in $words) {
        $n = [Math]::Min($w.Length, $low.Length)
        for ($k = 1; $k -le $n; $k++) {
            if ([string]::CompareOrdinal($low, $low.Length - $k, $w, 0, $k) -eq 0) { return $true }
        }
    }
    return $false
}

function Test-LogKeyLike([string]$Text) {
    $i = 0
    if ($i -lt $Text.Length -and ($Text[$i] -eq '"' -or $Text[$i] -eq "'")) { $i++ }
    $start = $i
    while ($i -lt $Text.Length -and $i - $start -le 128 -and (Test-IdentChar $Text[$i])) { $i++ }
    if ($i -eq $start -or $i - $start -gt 128) { return $false }
    if ($i -lt $Text.Length -and ($Text[$i] -eq '"' -or $Text[$i] -eq "'")) { $i++ }
    if ($i -ge $Text.Length -or $Text[$i] -ne ':') { return $false }
    $i++
    return $i -ge $Text.Length -or $Text[$i] -eq ' ' -or $Text[$i] -eq "`t" -or $Text[$i] -eq "`r" -or $Text[$i] -eq "`n"
}

function Find-ClosingQuote([string]$Text, [int]$At, [char]$Quote, [int]$Nest, [bool]$Literal) {
    $firstEscaped = -1
    for ($i = $At + 1; $i -lt $Text.Length; $i++) {
        if ($Text[$i] -ne $Quote) { continue }
        $slashes = 0
        for ($j = $i - 1; $j -gt $At -and $Text[$j] -eq '\'; $j--) { $slashes++ }
        if ($Nest -eq 0) {
            if ($slashes % 2 -eq 1) { if ($firstEscaped -lt 0) { $firstEscaped = $i }; continue }
            if ($i + 1 -lt $Text.Length -and $Text[$i + 1] -eq $Quote) { $i++; continue }
        } elseif ($slashes -ne $Nest) { continue }
        return $i
    }
    if ($Literal -and $firstEscaped -ge 0) { return $firstEscaped }
    return -1
}

function Test-XmlSpace([char]$Char) {
    return $Char -eq ' ' -or $Char -eq "`t" -or $Char -eq "`r" -or $Char -eq "`n" -or $Char -eq "`f" -or $Char -eq "`v"
}

function Read-LogXmlTag([string]$Text, [int]$NameEnd) {
    $limit = [Math]::Min($Text.Length, $NameEnd + 4096)
    $full = $NameEnd + 4096 -le $Text.Length
    $attrs = [System.Collections.Generic.List[object]]::new()
    $plain = $true; $rescan = 0; $i = $NameEnd
    while ($i -lt $limit) {
        while ($i -lt $limit -and (Test-XmlSpace $Text[$i])) { $i++ }
        if ($i -ge $limit) { break }
        if ($Text[$i] -eq '>') {
            return [pscustomobject]@{ Attrs = @($attrs); End = $i + 1; SelfClose = $false; Plain = $plain; Ok = $true; Truncated = $false; Rescan = $rescan; Read = $i - $NameEnd + 1 }
        }
        if ($Text[$i] -eq '/' -and $i + 1 -lt $Text.Length -and $Text[$i + 1] -eq '>') {
            return [pscustomobject]@{ Attrs = @($attrs); End = $i + 2; SelfClose = $true; Plain = $plain; Ok = $true; Truncated = $false; Rescan = $rescan; Read = $i - $NameEnd + 2 }
        }
        if ($Text[$i] -eq '<') {
            return [pscustomobject]@{ Attrs = @($attrs); End = 0; SelfClose = $false; Plain = $plain; Ok = $false; Truncated = $false; Rescan = $rescan; Read = $i - $NameEnd + 1 }
        }
        $a = [pscustomobject]@{ Name = ''; HasValue = $false; From = 0; To = 0; Open = $false }
        $start = $i
        while ($i -lt $limit -and -not (Test-XmlSpace $Text[$i]) -and $Text[$i] -ne '=' -and $Text[$i] -ne '>' -and $Text[$i] -ne '/' -and $Text[$i] -ne '"' -and $Text[$i] -ne "'" -and $Text[$i] -ne '<') { $i++ }
        if ($i -eq $start) { $i++; $plain = $false; continue }
        $a.Name = $Text.Substring($start, $i - $start)
        $j = $i
        while ($j -lt $limit -and (Test-XmlSpace $Text[$j])) { $j++ }
        if ($j -lt $limit -and $Text[$j] -eq '=') {
            $j++
            while ($j -lt $limit -and (Test-XmlSpace $Text[$j])) { $j++ }
            if ($j -lt $limit -and ($Text[$j] -eq '"' -or $Text[$j] -eq "'")) {
                $quote = $Text[$j]
                $value = $Text.Substring($j + 1, $limit - $j - 1)
                $close = $value.IndexOf([char]$quote)
                if ($close -lt 0) {
                    if (-not $full) {
                        $a.HasValue = $true; $a.From = $j + 1; $a.To = $limit; $a.Open = $true
                        [void]$attrs.Add($a)
                        return [pscustomobject]@{ Attrs = @($attrs); End = 0; SelfClose = $false; Plain = $plain; Ok = $false; Truncated = $false; Rescan = $rescan; Read = $limit - $NameEnd + 1 }
                    }
                    $i = $limit
                    return [pscustomobject]@{ Attrs = @($attrs); End = $start; SelfClose = $false; Plain = $plain; Ok = $true; Truncated = $true; Rescan = $rescan; Read = $i - $NameEnd + 1 }
                }
                $lt = $value.IndexOf('<')
                if ($lt -ge 0 -and $lt -lt $close -and $rescan -eq 0) { $rescan = $j + 1 + $lt }
                $a.HasValue = $true; $a.From = $j + 1; $a.To = $j + 1 + $close
                $i = $j + 2 + $close
            } else {
                $from = $j
                while ($j -lt $limit -and -not (Test-XmlSpace $Text[$j]) -and $Text[$j] -ne '>' -and $Text[$j] -ne '<' -and ($Text[$j] -ne '/' -or $j + 1 -ge $Text.Length -or $Text[$j + 1] -ne '>')) { $j++ }
                $a.HasValue = $true; $a.From = $from; $a.To = $j
                $i = $j
            }
        } else {
            $plain = $false
        }
        [void]$attrs.Add($a)
    }
    if (-not $full) {
        return [pscustomobject]@{ Attrs = @($attrs); End = 0; SelfClose = $false; Plain = $plain; Ok = $false; Truncated = $false; Rescan = $rescan; Read = $limit - $NameEnd + 1 }
    }
    return [pscustomobject]@{ Attrs = @($attrs); End = $i; SelfClose = $false; Plain = $plain; Ok = $true; Truncated = $true; Rescan = $rescan; Read = $i - $NameEnd + 1 }
}

function Test-PlainSettingName([string]$Value) {
    if ($Value.Length -eq 0 -or $Value.Length -gt 512) { return $false }
    foreach ($ch in $Value.ToCharArray()) { if (-not (Test-IdentChar $ch) -and $ch -ne ' ' -and $ch -ne ':') { return $false } }
    return $true
}

function Test-ConnectionStringName([string]$Name) {
    $low = $Name.ToLowerInvariant()
    return $low.Contains('connectionstring') -or $low.Contains('connection-string') -or $low.Contains('connection_string') -or $low.Contains('connstr') -or $low -eq 'conn' -or $low -eq 'dsn'
}

function Test-SecretfulConnectionString([string]$Value) {
    if (Test-SecretName $Value 0) { return $true }
    if ($Value.Contains('://') -and $Value.Contains('@')) { return $true }
    return $false
}

function Get-XmlAttributeSpans($Attrs, [string]$Text, [bool]$IncludeOpen) {
    $spans = [System.Collections.Generic.List[object]]::new()
    $keyHit = $false; $secretHit = $false; $keyAttr = $false
    foreach ($a in $Attrs) {
        if (-not $a.HasValue -or ($a.Open -and -not $IncludeOpen)) { continue }
        $name = $a.Name.ToLowerInvariant()
        $value = $Text.Substring($a.From, $a.To - $a.From)
        if ($script:LogKeyAttrNames.ContainsKey($name)) { $keyAttr = $true }
        if (Test-SecretName $a.Name) {
            [void]$spans.Add([pscustomobject]@{ From = $a.From; To = $a.To }); $secretHit = $true
        } elseif ((Test-ConnectionStringName $name) -and (Test-SecretfulConnectionString $value)) {
            [void]$spans.Add([pscustomobject]@{ From = $a.From; To = $a.To }); $secretHit = $true
        } elseif ($script:LogKeyAttrNames.ContainsKey($name) -and (Test-PlainSettingName $value) -and (Test-SecretName $value)) {
            $keyHit = $true
        }
    }
    return [pscustomobject]@{ Spans = @($spans); KeyHit = $keyHit; SecretHit = $secretHit; KeyAttr = $keyAttr }
}

function Find-LogXmlText([string]$Text, [int]$At) {
    $p = $At; $read = 0
    for ($depth = 0; $depth -lt 4; $depth++) {
        $q = $p
        while ($q -lt $Text.Length -and (Test-XmlSpace $Text[$q])) { $q++ }
        $read = [Math]::Max($read, $q - $At)
        if ($q -ge $Text.Length) { return [pscustomobject]@{ From = 0; To = 0; Found = $false; Read = $read } }
        if ($Text[$q] -ne '<') {
            $end = $Text.Length
            $next = $Text.IndexOf('<', $q)
            if ($next -ge 0) { $end = $next }
            while ($end -gt $q -and (Test-XmlSpace $Text[$end - 1])) { $end-- }
            $read = [Math]::Max($read, $end - $At)
            return [pscustomobject]@{ From = $q; To = $end; Found = $end -gt $q; Read = $read }
        }
        $rest = $Text.Substring($q)
        if ($rest.StartsWith('<![CDATA[')) {
            $close = $rest.IndexOf(']]>', 9)
            if ($close -ge 0) {
                $read = [Math]::Max($read, $q + $close - $At)
                return [pscustomobject]@{ From = $q + 9; To = $q + $close; Found = $close -gt 9; Read = $read }
            }
            return [pscustomobject]@{ From = $q + 9; To = $Text.Length; Found = $Text.Length -gt $q + 9; Read = $Text.Length - $At }
        }
        if ($rest.StartsWith('</')) { return [pscustomobject]@{ From = 0; To = 0; Found = $false; Read = $read } }
        if ($rest.StartsWith('<!--')) {
            $limit = [Math]::Min($rest.Length, 4096)
            $close = $rest.IndexOf('-->', 4, $limit - 4)
            if ($close -lt 0) { return [pscustomobject]@{ From = $q; To = $Text.Length; Found = $true; Read = [Math]::Max($read, $q + $limit - $At) } }
            $p = $q + $close + 3
            $read = [Math]::Max($read, $p - $At)
            continue
        }
        $limit = [Math]::Min($rest.Length, 4096)
        $close = $rest.IndexOf('>', 0, $limit)
        if ($close -lt 0) { return [pscustomobject]@{ From = 0; To = 0; Found = $false; Read = [Math]::Max($read, $q + $limit - $At) } }
        $p = $q + $close + 1
        $read = [Math]::Max($read, $p - $At)
    }
    return [pscustomobject]@{ From = 0; To = 0; Found = $false; Read = $read }
}

function Test-OnlyXmlSpace([string]$Text, [int]$At) {
    while ($At -lt $Text.Length -and (Test-XmlSpace $Text[$At])) { $At++ }
    return $At -ge $Text.Length
}

function Apply-LogXmlEdits([string]$Line, $Edits, [int]$Base) {
    if ($null -eq $Edits -or @($Edits).Count -eq 0) { return $Line }
    $clipped = [System.Collections.Generic.List[object]]::new()
    foreach ($e in $Edits) {
        $from = [Math]::Max($e.From, $Base)
        $to = [Math]::Min($e.To, $Base + $Line.Length)
        if ($to -gt $from) { [void]$clipped.Add([pscustomobject]@{ From = $from - $Base; To = $to - $Base }) }
    }
    if ($clipped.Count -eq 0) { return $Line }
    $sorted = @($clipped | Sort-Object -Property From, To)
    $merged = [System.Collections.Generic.List[object]]::new()
    foreach ($e in $sorted) {
        if ($merged.Count -gt 0 -and $e.From -lt $merged[$merged.Count - 1].To) {
            if ($e.To -gt $merged[$merged.Count - 1].To) { $merged[$merged.Count - 1].To = $e.To }
            continue
        }
        [void]$merged.Add($e)
    }
    $b = [System.Text.StringBuilder]::new(); $at = 0
    foreach ($e in $merged) {
        [void]$b.Append($Line.Substring($at, $e.From - $at)); [void]$b.Append('<hidden>'); $at = $e.To
    }
    [void]$b.Append($Line.Substring($at))
    return $b.ToString()
}

function Protect-LogXml([string]$Line, $Redactor) {
    $c = $Redactor.Carry
    $indent = 0
    while ($indent -lt $Line.Length -and ($Line[$indent] -eq ' ' -or $Line[$indent] -eq "`t")) { $indent++ }
    if ($c.Mode -eq 'Xml') {
        $at = $Line.IndexOf('</' + $c.Tag, [StringComparison]::OrdinalIgnoreCase)
        if ($at -ge 0) {
            $end = $Line.IndexOf('>', $at)
            if ($end -ge 0) {
                $c.Mode = ''; $c.Tag = ''
                $out = $Line
                if ($Line.Substring(0, $at).Trim().Length -gt 0) { $out = $Line.Substring(0, $indent) + '<hidden>' + $Line.Substring($at) }
                return Protect-LogCarry $out $Redactor
            }
        }
        $c.Lines++
        if ($c.Lines -gt 200) { $c.Mode = ''; $c.Tag = '' }   # one stray tag does not hide the rest of a log
        return $Line.Substring(0, $indent) + '<hidden>'
    }
    $prefix = ''; $prevLines = 0
    if ($c.Mode -eq 'Tag') {
        $prefix = $c.Tag; $prevLines = $c.TagLines; $c.Mode = ''; $c.Tag = ''; $c.TagLines = 0
        # The byte limit of a split tag (2 * 4096); a tag that goes on is not a tag, and the line that crosses it is hidden whole.
        if ($prefix.Length + $Line.Length + 1 -gt 8192) { return '<hidden>' }
    }
    if ($prefix.Length -eq 0 -and $Line.IndexOf('<') -lt 0) { return $Line }
    $combined = if ($prefix.Length -gt 0) { $prefix + "`n" + $Line } else { $Line }
    $base = if ($prefix.Length -gt 0) { $prefix.Length + 1 } else { 0 }
    $budget = 64 * $combined.Length + 65536
    $edits = [System.Collections.Generic.List[object]]::new()
    $pending = ''; $pendingTag = ''; $pos = 0
    while ($pos -lt $combined.Length) {
        $i = $combined.IndexOf('<', $pos)
        if ($i -lt 0) { break }
        if ($budget -lt 0) { [void]$edits.Add([pscustomobject]@{ From = $i; To = $combined.Length }); break }
        $budget -= 16
        if ($i + 1 -ge $combined.Length -or -not ($combined[$i + 1] -ge 'A' -and $combined[$i + 1] -le 'Z') -and -not ($combined[$i + 1] -ge 'a' -and $combined[$i + 1] -le 'z') -and $combined[$i + 1] -ne '_') {
            $pos = $i + 1; continue
        }
        $n = $i + 1
        while ($n -lt $combined.Length -and $n - $i -lt 128 -and ((Test-IdentChar $combined[$n]) -or $combined[$n] -eq ':')) { $n++ }
        $name = $combined.Substring($i + 1, $n - $i - 1)
        $tag = Read-LogXmlTag $combined $n
        $budget -= $tag.Read
        if (-not $tag.Ok) {
            $found = Get-XmlAttributeSpans $tag.Attrs $combined $true
            $firstEdit = $edits.Count
            foreach ($e in $found.Spans) { [void]$edits.Add($e) }
            $local = $name
            $colon = $local.LastIndexOf(':')
            if ($colon -ge 0) { $local = $local.Substring($colon + 1) }
            if ($found.KeyHit -or (Test-SecretName $local)) {
                foreach ($a in $tag.Attrs) { if ($a.HasValue -and $script:LogValueAttrNames.ContainsKey($a.Name.ToLowerInvariant())) { [void]$edits.Add([pscustomobject]@{ From = $a.From; To = $a.To }) } }
            }
            if ($edits.Count -gt $firstEdit) {
                # Fail closed: a secret attribute in an unfinished tag hides everything up to the end of what is read of the tag. Its value
                # can itself hold a secret key, and the key=value pass that runs next must not lose it.
                $to = $combined.Length
                $next = $combined.IndexOf('<', $n)
                if ($next -ge 0) { $to = $next }
                $from = $to
                for ($k = $firstEdit; $k -lt $edits.Count; $k++) { if ($edits[$k].To -gt $edits[$k].From -and $edits[$k].From -lt $from) { $from = $edits[$k].From } }
                if ($from -lt $to) { [void]$edits.Add([pscustomobject]@{ From = $from; To = $to }) }
            }
            # A line reader can see only an unfinished tag, and what the next line adds (a key="password" attribute, a value) decides what it
            # is, so every unfinished tag is carried (the same rule as the Go reader); the tag stops being carried after 16 lines.
            if ($name.Length -gt 0) {
                $stop = $combined.IndexOf('<', $n)
                if ($stop -lt 0) { $stop = $combined.Length }
                $pending = 'Tag'; $pendingTag = $combined.Substring($i, $stop - $i)
            }
            $pos = $n
            continue
        }
        $pos = $tag.End
        $resume = $tag.Rescan
        if ($tag.Truncated) {
            $to = $combined.Length
            $next = $combined.IndexOf('<', $tag.End)
            if ($next -ge 0) { $to = $next }
            $budget -= $to - $tag.End + 1
            if ($to -gt $tag.End) { [void]$edits.Add([pscustomobject]@{ From = $tag.End; To = $to }) }
            $pos = $to
        }
        $plain = $tag.Plain
        if (-not $plain -and ($tag.Attrs.Count -ne 1 -or $tag.Attrs[0].Name -ne 'hidden')) { $plain = $true }
        if (-not $plain) {
            if ($resume -gt 0 -and $resume -lt $pos) { $pos = $resume }
            continue
        }
        $local = $name
        $colon = $local.LastIndexOf(':')
        if ($colon -ge 0) { $local = $local.Substring($colon + 1) }
        $found = Get-XmlAttributeSpans $tag.Attrs $combined $false
        foreach ($e in $found.Spans) { [void]$edits.Add($e) }
        $elementHit = Test-SecretName $local
        if ($found.KeyHit -or $elementHit) {
            foreach ($a in $tag.Attrs) { if ($a.HasValue -and $script:LogValueAttrNames.ContainsKey($a.Name.ToLowerInvariant())) { [void]$edits.Add([pscustomobject]@{ From = $a.From; To = $a.To }) } }
        }
        if (($found.KeyHit -or $elementHit) -and -not $tag.SelfClose -and -not $tag.Truncated) {
            $node = Find-LogXmlText $combined $tag.End
            $budget -= $node.Read
            if ($node.Found) {
                [void]$edits.Add([pscustomobject]@{ From = $node.From; To = $node.To })
                if ($node.To -gt $pos) { $pos = $node.To }
                # The text runs to the end of the line: it goes on in the next line, up to the close tag.
                if (Test-OnlyXmlSpace $combined $node.To) { $pending = 'Xml'; $pendingTag = $name }
            } elseif ((Test-OnlyXmlSpace $combined $tag.End)) {
                $budget -= $combined.Length - $tag.End
                $pending = 'Xml'; $pendingTag = $name
            }
        }
        if ($resume -gt 0 -and $resume -lt $pos) { $pos = $resume }
    }
    if ($pending -eq 'Xml') { $c.Mode = 'Xml'; $c.Tag = $pendingTag; $c.Lines = 0 }
    elseif ($pending -eq 'Tag') {
        $c.Mode = 'Tag'; $c.Tag = $pendingTag; $c.TagLines = 0
        # The same tag going on counts its lines; a tag that ended and another one that opened on this line starts at none.
        if ($prefix.Length -gt 0 -and $pendingTag.StartsWith($prefix, [StringComparison]::Ordinal)) {
            $c.TagLines = $prevLines + 1
            if ($c.TagLines -ge 16) { $c.Mode = ''; $c.Tag = ''; $c.TagLines = 0 }
        }
    }
    else { $c.Mode = ''; $c.Tag = '' }
    return Apply-LogXmlEdits $Line $edits $base
}

# ---- the key=value carry: the helpers below are the PowerShell form of readValue and its helpers in internal/secretscrub/scrub.go ----

$script:LogSepChars = " `t`r`n;,}])><&/:|`"'"

# Whether the text at $I can follow a finished value: the end of the text, a space, or a mark that ends a setting.
function Test-LogValueSeparator([string]$S, [int]$I) {
    return $I -ge $S.Length -or $script:LogSepChars.IndexOf($S[$I]) -ge 0
}

# Whether the ";" at $I ends an XML entity that starts after $J (&quot; &apos; &amp; &lt; &gt; &#34; &#x22;).
function Test-LogEntityEnd([string]$S, [int]$I, [int]$J) {
    for ($k = $I - 1; $k -ge $J -and $I - $k -le 7; $k--) {
        $ch = $S[$k]
        if ($ch -eq '&') {
            $e = $S.Substring($k + 1, $I - $k - 1)
            if ($e -ieq 'quot' -or $e -ieq 'apos' -or $e -ieq 'amp' -or $e -ieq 'lt' -or $e -ieq 'gt') { return $true }
            return $e.Length -gt 1 -and $e[0] -eq '#'
        }
        if (-not (($ch -ge 'a' -and $ch -le 'z') -or ($ch -ge 'A' -and $ch -le 'Z') -or ($ch -ge '0' -and $ch -le '9') -or $ch -eq '#')) { return $false }
    }
    return $false
}

# Whether the text at $I starts another "name=" setting.
function Test-LogNextSetting([string]$S, [int]$I) {
    $j = $I
    while ($j -lt $S.Length -and $j - $I -lt 128 -and (Test-IdentChar $S[$j])) { $j++ }
    if ($j -le $I -or $j -ge $S.Length -or $S[$j] -ne '=') { return $false }
    $f = $S[$I]
    return ($f -ge 'a' -and $f -le 'z') -or ($f -ge 'A' -and $f -le 'Z') -or $f -eq '_'
}

# Whether the quote at $I closes a text the value sits in: an XML attribute or a JSON string.
function Test-LogQuoteEndsText([string]$S, [int]$I) {
    $j = $I + 1
    while ($j -lt $S.Length -and ($S[$j] -eq ' ' -or $S[$j] -eq "`t")) { $j++ }
    if ($j -ge $S.Length) { return $true }
    if (',}]>/`r`n;)'.IndexOf($S[$j]) -ge 0) { return $true }
    return $j -gt $I + 1 -and (Test-LogNextSetting $S $j)
}

# Where an unquoted value that starts at $J ends. $Password: a password may hold spaces, the others are one word.
function Get-LogUnquotedEnd([string]$S, [int]$J, [bool]$Password, [bool]$JsonKey, [bool]$InQuery) {
    $i = $J
    if (-not $Password) {
        while ($i -lt $S.Length -and " `t`r`n`f`v;,&`"'})<".IndexOf($S[$i]) -lt 0) { $i++ }
    } elseif ($InQuery -or $JsonKey) {
        $depth = 0
        while ($i -lt $S.Length) {
            $ch = $S[$i]
            if (" `t`r`n`f`v;,&}`"'".IndexOf($ch) -ge 0) { break }
            if ($ch -eq '[') { $depth++ } elseif ($ch -eq ']') { if ($depth -eq 0) { break }; $depth-- }
            $i++
        }
    } else {
        while ($i -lt $S.Length) {
            $ch = $S[$i]
            if (($ch -eq ';' -and -not (Test-LogEntityEnd $S $i $J)) -or $ch -eq "`r" -or $ch -eq "`n") { break }
            if (($ch -eq '"' -or $ch -eq "'") -and (Test-LogQuoteEndsText $S $i)) { break }
            if ($ch -eq '<' -and $i + 1 -lt $S.Length -and $S[$i + 1] -eq '/') { break }
            if ($ch -eq ' ' -and $i -gt $J -and (Test-LogNextSetting $S ($i + 1))) { break }
            $i++
        }
        while ($i -gt $J -and ($S[$i - 1] -eq ' ' -or $S[$i - 1] -eq "`t")) { $i-- }
    }
    return $i
}

# A Block or Next state: the lines that follow a key whose value is on the next line (or a YAML block scalar).
function New-LogNextState {
    return [pscustomobject]@{ Mode = ''; Indent = 0; Lines = 0; Comments = 0; Colon = $false; Bare = $false }
}

# Reads one line for a Block or Next state held by $St. Returns the line as it is to be shown when the state handled it, or $null when
# it did not (the state is over then, and the line is read as new text).
function Step-LogNext([string]$Line, $St, [int]$Indent) {
    $text = $Line.TrimEnd([char[]]@(' ', "`t", "`r"))
    if ($text.Length -eq 0) {
        if ($St.Mode -ne 'Block') { $St.Mode = '' }   # a blank line ends the search for a value on the next line; inside a block it is part of it
        return $Line
    }
    if ($St.Mode -eq 'Block') {
        if ($Indent -gt $St.Indent -and $St.Lines -lt 200) { $St.Lines++; return $Line.Substring(0, $Indent) + '<hidden>' }
        $St.Mode = ''
        return $null
    }
    $rest = $text.Substring($Indent)
    $quoted = $rest[0] -eq '"' -or $rest[0] -eq "'"
    $plausible = $rest.Length -gt 0 -and $rest.Length -le 512 -and ($quoted -or $rest -notmatch '[ \t]')
    $value = $false
    if ($rest.StartsWith('#') -and $St.Comments -lt 4) { $St.Comments++; return $Line }
    if ($St.Colon -and $Indent -le $St.Indent -and (Test-LogKeyLike $rest)) { $value = $false }
    elseif ($St.Mode -eq 'NextQuoted') { $value = $quoted }
    elseif ($St.Mode -eq 'NextIndented') { $value = $Indent -gt 0 }
    elseif ($St.Mode -eq 'NextStrong') { $value = $Indent -gt 0 -or $quoted -or $rest -eq '-' -or $rest.StartsWith('- ') -or $rest.Length -gt 512 -or $plausible }
    else { $value = $plausible }
    $St.Mode = ''
    if ($value) { return $Line.Substring(0, $Indent) + '<hidden>' }
    return $null
}

# Finds the secret keys of a line, in order, and opens the carry of the first one whose value goes on into the next line. A key whose value
# ends on the line is passed and the next key is read (the Go reader walks every key too). $XmlMode is the XML state the line left open
# ('', 'Tag' or 'Xml'): a quote or bracket left open wins over it (it swallows the lines that follow); a block or a next-line value is
# kept beside a split tag ($c.Sub) and dropped beside element text. Returns the line, with the start of an open value hidden.
function Open-LogCarry([string]$Line, $c, [int]$Indent, [string]$XmlMode) {
    $from = 0; $guard = 0
    while ($from -lt $Line.Length -and $guard -lt 64) {   # a line of more than 64 keys is not read further: nothing is carried from it
        $guard++
        $m = $script:LogRx.SecretKey.Match($Line, $from)
        if (-not $m.Success) { break }
        $key = $m.Groups[1].Value; $sep = $m.Groups[2].Value
        $vs = $m.Index + $m.Length
        $v = $Line.Substring($vs)
        $jsonKey = $sep.StartsWith('"') -or $sep.StartsWith("'")
        $password = $key -match '(?i)password|passwd|passphrase|pwd'
        $target = $c
        if ($XmlMode -eq 'Tag') { $target = New-LogNextState } elseif ($XmlMode -eq 'Xml') { $target = New-LogNextState }
        if ($sep.Contains(':') -and $v -match '^(?:[!&][^\s]+\s+)?[|>][+-]?[1-9]?\s*(?:#.*)?$') {
            $target.Mode = 'Block'; $target.Indent = $Indent; $target.Lines = 0; $target.Comments = 0
            if ($XmlMode -eq 'Tag') { $c.Sub = $target }
            return $Line
        }
        if ($v.Trim().Length -eq 0) {
            $bare = $key -notmatch '[_.:-]'
            $strong = $key -match '(?i)(?:password|passwd|passphrase|pwd)$'
            if ($jsonKey) { $target.Mode = 'NextStrong' }
            elseif ($bare -and $key -match '(?i)^(?:token|secret)$') { $target.Mode = 'NextQuoted' }
            elseif ($sep.Contains(':') -and -not $strong) { $target.Mode = 'NextIndented' }
            elseif (-not $bare) { $target.Mode = 'NextStrong' }
            else { $target.Mode = 'Next' }
            $target.Indent = $Indent; $target.Colon = $sep.Contains(':'); $target.Bare = $bare; $target.Comments = 0
            if ($XmlMode -eq 'Tag') { $c.Sub = $target }
            return $Line
        }
        $q = 0
        while ($q -lt $v.Length -and $v[$q] -eq '\') { $q++ }
        $end = -1
        if ($q -lt $v.Length -and ($v[$q] -eq '"' -or $v[$q] -eq "'")) {
            $nest = $q; $literal = -not $jsonKey
            $cq = Find-ClosingQuote $v $q $v[$q] $nest $literal
            if ($cq -lt 0) {
                $c.Mode = 'Quote'; $c.Quote = $v[$q]; $c.Nest = $nest; $c.Literal = $literal; $c.Lines = 0
                $c.Class = if ($password) { 'Password' } else { 'Token' }
                $c.Tag = ''; $c.TagLines = 0; $c.Sub = $null   # an open quote wins over a tag opened on the same line
                $at = $vs + $q
                return $Line.Substring(0, $at) + $v[$q] + '<hidden>'
            }
            $end = $cq + 1
            if ($nest -eq 0 -and -not (Test-LogValueSeparator $v $end)) {
                # "x"y: text sticks to the closing quote, so the quote was not the end of the value (fail closed: take the rest of it).
                $end = Get-LogUnquotedEnd $v $end $password $false $false
            }
        } else {
            $first = 0
            while ($first -lt $v.Length -and ($v[$first] -eq ' ' -or $v[$first] -eq "`t")) { $first++ }
            if ($jsonKey -and $first -lt $v.Length -and ($v[$first] -eq '[' -or $v[$first] -eq '{')) {
                $depth = 0; $quote = [char]0; $close = -1
                for ($i = $first; $i -lt $v.Length; $i++) {
                    if ($quote) { if ($v[$i] -eq '\') { $i++ } elseif ($v[$i] -eq $quote) { $quote = [char]0 }; continue }
                    if ($v[$i] -eq '[' -or $v[$i] -eq '{') { $depth++ }
                    elseif ($v[$i] -eq ']' -or $v[$i] -eq '}') { $depth--; if ($depth -eq 0) { $close = $i; break } }
                    elseif ($v[$i] -eq '"' -or $v[$i] -eq "'") { $quote = $v[$i] }
                }
                if ($depth -gt 0) {
                    $c.Mode = 'Bracket'; $c.Depth = $depth; $c.Quote = $quote; $c.Lines = 0
                    $c.Tag = ''; $c.TagLines = 0; $c.Sub = $null
                    return $Line.Substring(0, $vs + $first) + '<hidden>'
                }
                $end = $close + 1
            } else {
                $inQuery = $m.Groups[1].Index -gt 0 -and ($Line[$m.Groups[1].Index - 1] -eq '?' -or $Line[$m.Groups[1].Index - 1] -eq '&')
                $end = Get-LogUnquotedEnd $v $first $password $jsonKey $inQuery
            }
        }
        $from = $vs + [Math]::Max($end, 1)
    }
    return $Line
}

function Protect-LogCarry([string]$Line, $Redactor) {
    $c = $Redactor.Carry
    $indent = 0
    while ($indent -lt $Line.Length -and ($Line[$indent] -eq ' ' -or $Line[$indent] -eq "`t")) { $indent++ }
    if ($c.Mode -eq 'Xml') { return Protect-LogXml $Line $Redactor }
    if ($c.Mode -eq 'Quote') {
        $at = Find-ClosingQuote $Line -1 $c.Quote $c.Nest $c.Literal
        if ($at -lt 0) { $c.Lines++; if ($c.Lines -gt 200) { $c.Mode = '' }; return $Line.Substring(0, $indent) + '<hidden>' }
        $c.Mode = ''
        $tail = $Line.Substring($at)
        if ($c.Nest -eq 0 -and -not (Test-LogValueSeparator $Line ($at + 1))) {
            # "x"y: text sticks to the closing quote, so the quote was not the end of the value: it runs on to the end of the word.
            $tail = $Line.Substring((Get-LogUnquotedEnd $Line ($at + 1) ($c.Class -eq 'Password') $false $false))
        }
        return $Line.Substring(0, $indent) + '<hidden>' + (Protect-LogCarry $tail $Redactor)
    }
    if ($c.Mode -eq 'Bracket') {
        $depth = $c.Depth; $quote = $c.Quote; $closeAt = -1
        for ($i = 0; $i -lt $Line.Length; $i++) {
            if ($quote) {
                if ($Line[$i] -eq '\') { $i++ } elseif ($Line[$i] -eq $quote) { $quote = [char]0 }
                continue
            }
            if ($Line[$i] -eq '[' -or $Line[$i] -eq '{') { $depth++ }
            elseif ($Line[$i] -eq ']' -or $Line[$i] -eq '}') { $depth--; if ($depth -eq 0) { $closeAt = $i; break } }
            elseif ($Line[$i] -eq '"' -or $Line[$i] -eq "'") { $quote = $Line[$i] }
        }
        if ($closeAt -lt 0) { $c.Depth = $depth; $c.Quote = $quote; $c.Lines++; if ($c.Lines -gt 200) { $c.Mode = '' }; return $Line.Substring(0, $indent) + '<hidden>' }
        $c.Mode = ''
        return $Line.Substring(0, $indent) + '<hidden>' + (Protect-LogCarry $Line.Substring($closeAt) $Redactor)
    }
    # A split tag keeps a block or a next-line value of its own beside it ($c.Sub): the key=value reader runs under the tag too.
    $handled = $null
    if ($c.Mode -eq 'Tag') {
        if ($null -ne $c.Sub) { $handled = Step-LogNext $Line $c.Sub $indent; if (-not $c.Sub.Mode) { $c.Sub = $null } }
    } elseif ($c.Mode -eq 'Block' -or $c.Mode -like 'Next*') {
        $r = Step-LogNext $Line $c $indent
        if ($null -ne $r) { return $r }
    }

    $out = Protect-LogXml $Line $Redactor
    if ($c.Mode -ne 'Tag' -or $c.TagLines -eq 0) {
        if ($null -ne $handled -and $c.Mode -eq '' -and $null -ne $c.Sub) {
            # The tag ended on this line and its block (or next-line value) goes on as a carry of its own.
            $s = $c.Sub; $c.Mode = $s.Mode; $c.Indent = $s.Indent; $c.Lines = $s.Lines; $c.Comments = $s.Comments; $c.Colon = $s.Colon; $c.Bare = $s.Bare
        }
        if ($c.Mode -ne 'Tag' -or $c.TagLines -eq 0) { $c.Sub = $null }
    }
    if ($null -ne $handled) { return $handled }
    return Open-LogCarry $out $c $indent $c.Mode
}

# Pure apart from the redactor's key-block memory. -KeepTabs keeps the tab separators of a "gh run view --log" line.
function Protect-LogLine([string]$Line, $Redactor, [switch]$KeepTabs) {
    $rx = $script:LogRx
    $s = $Line.TrimStart([char]0xFEFF)
    $s = $rx.Ansi.Replace($s, '')
    $tp = $s.Split("`t", 3)
    $body = if ($tp.Count -eq 3) { $tp[2] } else { $s }
    $body = $rx.StampPfx.Replace($body.TrimEnd("`r"), '')
    if (-not $KeepTabs) { $s = $s.Replace("`t", ' ') }
    $s = $rx.Ctrl.Replace($s, '')
    if ($Redactor.InKey) {
        if ($rx.KeyEnd.IsMatch($s)) { $Redactor.InKey = $false; return '<private key hidden>' }
        if ($Redactor.KeyLines -lt 400 -and ($rx.KeyBody.IsMatch($rx.KeyPfx.Replace($body, '').Trim([char[]]@([char]34, [char]39, [char]44))) -or $rx.KeyRun.IsMatch($body))) { $Redactor.KeyLines++; return '<private key hidden>' }
        $Redactor.InKey = $false   # the block never closed: stop hiding
    }
    if ($rx.KeyBeg.IsMatch($s)) { if (-not $rx.KeyEnd.IsMatch($s)) { $Redactor.InKey = $true; $Redactor.KeyLines = 0 }; return '<private key hidden>' }
    $prefix = ''
    $carryLine = if ($tp.Count -eq 3) { $prefix = $tp[0] + "`t" + $tp[1] + "`t"; $tp[2] } else { $s }
    $stamp = $rx.StampPfx.Match($carryLine)
    if ($stamp.Success) { $prefix += $stamp.Value; $carryLine = $carryLine.Substring($stamp.Length) }
    $s = $prefix + (Protect-LogCarry $carryLine $Redactor)
    $s = $rx.Token.Replace($s, '<token hidden>')
    $s = $rx.Bearer.Replace($s, '$1 <hidden>')
    $s = $rx.Pair.Replace($s, '$1$2<hidden>')
    $s = $rx.Flag.Replace($s, '$1<hidden>')
    $s = $rx.EnvPass.Replace($s, '$1<hidden>')
    $s = $rx.UrlCred.Replace($s, '${1}<hidden>@')
    $s = $rx.UserFlag.Replace($s, '$1<hidden>')
    $s = $rx.KeyFile.Replace($s, '<key file>')
    $s = $rx.UserDir.Replace($s, '${1}<user>')
    foreach ($n in $Redactor.Names) { $s = [regex]::Replace($s, '(?<![A-Za-z0-9])' + [regex]::Escape($n) + '(?![A-Za-z0-9])', '<name>', 'IgnoreCase') }
    if ($s.Length -gt 2000) { $s = $s.Substring(0, 2000) + ' ...(line cut)' }
    return $s.TrimEnd(' ')
}

# A free text reason (the output of a failed command, often several lines) made safe to store: every line goes through the same redactor
# (so a private key block that spans lines is still hidden, and one hidden line hides only itself), empty lines are dropped and the
# lines are joined with a space. If the redaction itself fails the reason is replaced, so a redactor bug never stops the state write.
function Protect-ReasonText([string]$Text) {
    try {
        $red = New-LogRedactor
        $parts = foreach ($l in ($Text -split "\r\n|\n|\r")) { $p = Protect-LogLine $l $red; if ($p.Trim().Length -gt 0) { $p.Trim() } }
        $out = New-Object System.Collections.Generic.List[string]
        foreach ($p in @($parts)) { if (-not ($p -eq '<private key hidden>' -and $out.Count -gt 0 -and $out[$out.Count - 1] -eq $p)) { $out.Add($p) } }   # one marker for a whole key block
        return ($out -join ' ')
    } catch { return '(reason hidden: redaction failed)' }
}

function Get-ReleaseLogDir([string]$Dir) {
    $p = Join-Path $Dir 'logs'
    New-Item -ItemType Directory -Force -Path $p | Out-Null
    return $p
}

function New-RunLogPath([string]$LogDir) { return (Join-Path $LogDir ('run-' + [DateTime]::UtcNow.ToString("yyyyMMdd'T'HHmmss'Z'") + '.log')) }

# Keeps the newest $Keep log files (run logs and saved CI logs together) and removes the rest.
function Remove-OldReleaseLogs([string]$LogDir, [int]$Keep = 60) {
    $files = @(Get-ChildItem -LiteralPath $LogDir -File -ErrorAction SilentlyContinue | Where-Object { $_.Name -match '^(run-\d{8}T\d{6}Z\.log|ci-v[0-9A-Za-z.+-]+-(ci|release|verify)-\d+\.log\.gz)$' } | Sort-Object LastWriteTimeUtc -Descending)
    if ($files.Count -gt $Keep) { $files | Select-Object -Skip $Keep | Remove-Item -Force -ErrorAction SilentlyContinue }
}

# A pipeline step that passes every line through unchanged and writes a redacted, time-stamped copy to -Path as it goes (flushed per
# line, so the dashboard can show a run live). It starts no program, so $LASTEXITCODE of the command before it in the pipeline is
# untouched. If the file cannot be written it stops logging and carries on passing lines through. After MaxLines it writes one note.
function Write-ReleaseRunLog {
    [CmdletBinding()]
    param([Parameter(ValueFromPipeline = $true)] $InputObject, [Parameter(Mandatory)] [string]$Path, [string[]]$Names = @(), [int]$MaxLines = 20000)
    begin {
        $w = $null; $n = 0; $red = New-LogRedactor $Names
        try {
            $fs = [System.IO.FileStream]::new($Path, [System.IO.FileMode]::Append, [System.IO.FileAccess]::Write, [System.IO.FileShare]::ReadWrite -bor [System.IO.FileShare]::Delete)
            $w = [System.IO.StreamWriter]::new($fs, [System.Text.UTF8Encoding]::new($false)); $w.AutoFlush = $true
        } catch { $w = $null }
    }
    process {
        $InputObject
        if ($w) {
            try {
                if ($n -lt $MaxLines) {
                    $n++
                    $w.WriteLine([DateTime]::UtcNow.ToString("yyyy-MM-dd'T'HH:mm:ss'Z'") + ' ' + (Protect-LogLine ([string]$InputObject) $red))
                } elseif ($n -eq $MaxLines) {
                    $n++
                    $w.WriteLine([DateTime]::UtcNow.ToString("yyyy-MM-dd'T'HH:mm:ss'Z'") + " (the log stops here: $MaxLines lines; the release carried on)")
                }
            } catch { try { $w.Dispose() } catch {}; $w = $null }
        }
    }
    end { if ($w) { try { $w.Dispose() } catch {} } }
}

# Saves the log of one GitHub Actions run, redacted, as gzip: ci-<tag>-<ci|release|verify>-<run id>.log.gz. Needs the signed-in gh (the
# public API does not serve run logs). Gives up after $TimeoutSec and keeps nothing then. Returns $true when a file was written.
function Save-CiRunLog([string]$Repo, [string]$RunId, [string]$Tag, [string]$Kind, [string]$LogDir, [string[]]$Names = @(), [int]$TimeoutSec = 90, [long]$MaxBytes = 64MB) {
    if ($RunId -notmatch '^\d{1,20}$' -or $Tag -notmatch '^v\d[0-9A-Za-z.+-]{0,40}$' -or $Kind -notin 'ci', 'release', 'verify') { return $false }
    $dest = Join-Path $LogDir "ci-$Tag-$Kind-$RunId.log.gz"
    if (Test-Path -LiteralPath $dest) { return $true }
    $gh = (Get-Command gh -ErrorAction SilentlyContinue).Source
    if (-not $gh) { return $false }
    $tmp = "$dest.part"; $p = $null; $w = $null; $done = $false
    try {
        $psi = [System.Diagnostics.ProcessStartInfo]::new($gh)
        foreach ($a in 'run', 'view', $RunId, '--repo', $Repo, '--log') { $psi.ArgumentList.Add($a) }
        $psi.RedirectStandardOutput = $true; $psi.RedirectStandardError = $true; $psi.UseShellExecute = $false; $psi.CreateNoWindow = $true
        $psi.StandardOutputEncoding = [System.Text.UTF8Encoding]::new($false)
        $p = [System.Diagnostics.Process]::Start($psi)
        $null = $p.StandardError.ReadToEndAsync()   # drained so gh never blocks on it
        $fs = [System.IO.File]::Create($tmp)
        $w = [System.IO.StreamWriter]::new([System.IO.Compression.GZipStream]::new($fs, [System.IO.Compression.CompressionLevel]::Optimal), [System.Text.UTF8Encoding]::new($false))
        $w.WriteLine("# run $RunId $Kind https://github.com/$Repo/actions/runs/$RunId")
        $red = New-LogRedactor $Names
        $limit = [DateTime]::UtcNow.AddSeconds($TimeoutSec); $bytes = 0L; $count = 0; $eof = $false; $timedOut = $false; $capped = $false
        while ($true) {
            $t = $p.StandardOutput.ReadLineAsync()
            while (-not $t.IsCompleted) { if ([DateTime]::UtcNow -gt $limit) { $timedOut = $true; break }; $null = $t.Wait(500) }
            if ($timedOut) { break }
            $line = $t.Result
            if ($null -eq $line) { $eof = $true; break }
            $out = Protect-LogLine $line $red -KeepTabs
            $bytes += $out.Length + 1; $count++
            if ($bytes -gt $MaxBytes -or $count -gt 400000) { $capped = $true; break }
            $w.WriteLine($out)
        }
        if ($timedOut -or $capped) { try { $p.Kill($true) } catch {} } else { $null = $p.WaitForExit(10000) }
        $okExit = ($timedOut -or $capped) -or ($p.HasExited -and $p.ExitCode -eq 0)
        if ($capped) { $w.WriteLine('# the log was cut here (size limit)') }
        $w.Dispose(); $w = $null
        if ($eof -or $capped) { if ($okExit -and $count -gt 0) { Move-Item -LiteralPath $tmp -Destination $dest -Force; $done = $true } }
    } catch { $done = $false }
    finally {
        if ($w) { try { $w.Dispose() } catch {} }
        if ($p) { try { if (-not $p.HasExited) { $p.Kill($true) } } catch {}; $p.Dispose() }
        if (-not $done) { Remove-Item -LiteralPath $tmp -Force -ErrorAction SilentlyContinue }
    }
    return $done
}

# The GitHub Actions run ids this release's audit entries name (release.yml = built, verify-release.yml = verified or verify-failed),
# newest of each, for entries written since $Since. CI evidence must be for the released commit.
function Get-ReleaseAuditRuns([string]$AuditPath, [string]$Version, [datetime]$Since, [string]$Commit = '') {
    $r = @{ ci = ''; release = ''; verify = '' }
    if (-not $Version -or -not (Test-Path -LiteralPath $AuditPath)) { return $r }
    foreach ($l in (Get-Content -LiteralPath $AuditPath -Tail 600)) {
        if (-not $l) { continue }
        try { $e = $l | ConvertFrom-Json } catch { continue }
        if ($e.version -ne $Version) { continue }
        try { if (([datetime]$e.ts).ToUniversalTime() -lt $Since.ToUniversalTime()) { continue } } catch { continue }
        if ($e.event -eq 'ci-green' -and $Commit -and $e.commit -eq $Commit -and "$($e.ciRun)" -match '^\d{1,20}$') { $r.ci = "$($e.ciRun)" }
        if ("$($e.run)" -notmatch '^\d{1,20}$') { continue }
        if ($e.event -eq 'built') { $r.release = "$($e.run)" }
        elseif ($e.event -eq 'verified' -or $e.event -eq 'verify-failed') { $r.verify = "$($e.run)" }
    }
    return $r
}

# Runs gh with a time limit and returns its output, or $null when it failed or took too long. Never throws.
function Invoke-GhCapture([string[]]$GhArgs, [int]$TimeoutSec = 30) {
    $p = $null
    try {
        $gh = (Get-Command gh -ErrorAction SilentlyContinue).Source
        if (-not $gh) { return $null }
        $psi = [System.Diagnostics.ProcessStartInfo]::new($gh)
        foreach ($a in $GhArgs) { $psi.ArgumentList.Add($a) }
        $psi.RedirectStandardOutput = $true; $psi.RedirectStandardError = $true; $psi.UseShellExecute = $false; $psi.CreateNoWindow = $true
        $p = [System.Diagnostics.Process]::Start($psi)
        $err = $p.StandardError.ReadToEndAsync(); $out = $p.StandardOutput.ReadToEndAsync()
        if (-not $p.WaitForExit($TimeoutSec * 1000)) { try { $p.Kill($true) } catch {}; return $null }
        $null = $out.Wait(5000)
        if ($p.ExitCode -ne 0 -or -not $out.IsCompleted) { return $null }
        return $out.Result
    } catch { return $null }
}

# After a run: saves the logs of its CI run (on the released commit), its release.yml run and its verify run. Never throws, and never
# takes longer than $BudgetSec in all.
function Save-ReleaseRunLogs([string]$Repo, [string]$Dir, [string]$AuditPath, [string]$Version, [string]$Commit, [datetime]$Since, [string[]]$Names = @(), [int]$BudgetSec = 150) {
    try {
        if ($Version -notmatch '^\d[0-9A-Za-z.+-]{0,40}$') { return }
        $tag = "v$Version"; $logDir = Get-ReleaseLogDir $Dir; $end = [DateTime]::UtcNow.AddSeconds($BudgetSec)
        $ids = Get-ReleaseAuditRuns $AuditPath $Version $Since $Commit
        $todo = [System.Collections.Generic.List[object]]::new()
        if ($ids.ci) { $todo.Add(@{ kind = 'ci'; id = $ids.ci }) }
        elseif ($Commit -match '^[0-9a-f]{7,40}$') {
            $runs = @(); try { $js = Invoke-GhCapture @('run', 'list', '--repo', $Repo, '--workflow', 'ci.yml', '--commit', $Commit, '--limit', '10', '--json', 'databaseId,conclusion') 30; if ($js) { $runs = @($js | ConvertFrom-Json) } } catch {}
            $pick = $runs | Where-Object { $_.conclusion -eq 'success' } | Select-Object -First 1
            if (-not $pick) { $pick = $runs | Select-Object -First 1 }
            if ($pick) { $todo.Add(@{ kind = 'ci'; id = "$($pick.databaseId)" }) }
        }
        if ($ids.release) { $todo.Add(@{ kind = 'release'; id = $ids.release }) }
        if ($ids.verify) { $todo.Add(@{ kind = 'verify'; id = $ids.verify }) }
        foreach ($t in $todo) {
            $left = [int]($end - [DateTime]::UtcNow).TotalSeconds
            if ($left -lt 10) { break }
            if (Save-CiRunLog $Repo $t.id $tag $t.kind $logDir $Names ([Math]::Min($left, 90))) { Write-Host "Saved the $($t.kind) log of run $($t.id) for the releases dashboard." -ForegroundColor DarkGray }
        }
        Remove-OldReleaseLogs $logDir
    } catch {}
}

# ---- release prerequisites and bounded steps -------------------------------------------------------------------------------------
# rc.94: the release checks ran for 26 minutes and then failed only because web/dist was stale and UNRAVIS_EXE was unset. Every
# prerequisite is checked, and what the checks need is built here, BEFORE anything expensive starts.

# The Node version CI builds with. Preflight-Release.ps1, Promote-Develop.ps1 and promote-dist.mjs must agree (Test-Release.ps1 checks).
$script:ReleaseNodeVersion = '22.23.5'
# Minutes a long step may take before it is stopped. Set above a normal pass (completeness is about 30 minutes).
# UNRAVIS_RELEASE_TIMEOUT_FACTOR (for example 2) stretches all of them on a slow or busy PC.
$script:ReleaseStepMinutes = @{
    'git worktree' = 5; 'web install' = 10; 'web build' = 10; 'demo build' = 10; 'e2e install' = 10; 'go version' = 5
    'completeness check' = 60; 'click matrix' = 45; 'web files rebuild' = 30
}
$script:DemoExeProblem = ''

function Get-ReleaseStepSeconds([string]$Step) {
    $minutes = if ($script:ReleaseStepMinutes.ContainsKey($Step)) { [double]$script:ReleaseStepMinutes[$Step] } else { 30.0 }
    $factor = 1.0
    if ($env:UNRAVIS_RELEASE_TIMEOUT_FACTOR) {
        $f = 0.0
        if ([double]::TryParse($env:UNRAVIS_RELEASE_TIMEOUT_FACTOR, [System.Globalization.NumberStyles]::Float, [System.Globalization.CultureInfo]::InvariantCulture, [ref]$f) -and $f -gt 0) { $factor = $f }
    }
    return $minutes * 60 * $factor
}

# Runs one program with a time limit. On timeout (or Ctrl-C) it stops that process and its children, nothing else. A child that outlives
# the program and keeps its output open cannot hang the caller: the output is read for a few more seconds, then given up.
# -Echo shows complete lines while the step runs. -NoSecrets drops token/passphrase variables (for dependency code).
function Invoke-BoundedProcess {
    param([string]$Step, [string]$FilePath, [string[]]$Arguments = @(), [string]$WorkingDirectory = '', [double]$TimeoutSeconds = 0, [switch]$Echo, [switch]$NoSecrets)
    if ($TimeoutSeconds -le 0) { $TimeoutSeconds = Get-ReleaseStepSeconds $Step }
    $psi = [System.Diagnostics.ProcessStartInfo]::new()
    $psi.FileName = $FilePath
    foreach ($a in $Arguments) { $psi.ArgumentList.Add([string]$a) }
    if ($WorkingDirectory) { $psi.WorkingDirectory = $WorkingDirectory }
    $psi.RedirectStandardOutput = $true
    $psi.RedirectStandardError = $true
    $psi.UseShellExecute = $false
    $psi.CreateNoWindow = $true
    if ($NoSecrets) { foreach ($k in @($psi.Environment.Keys)) { if ($k -match 'TOKEN|SECRET|PASSWORD|PASSPHRASE') { $null = $psi.Environment.Remove($k) } } }
    $proc = [System.Diagnostics.Process]::new()
    $proc.StartInfo = $psi
    $out = [System.IO.MemoryStream]::new()
    $err = [System.IO.MemoryStream]::new()
    $shown = 0
    $timedOut = $false
    try {
        $null = $proc.Start()
        $copies = [System.Threading.Tasks.Task[]]@($proc.StandardOutput.BaseStream.CopyToAsync($out), $proc.StandardError.BaseStream.CopyToAsync($err))
        $clock = [System.Diagnostics.Stopwatch]::StartNew()
        while (-not $proc.WaitForExit(200)) {
            if ($Echo) {
                $bytes = $out.ToArray()
                $end = [Array]::LastIndexOf($bytes, [byte]10)
                if ($end -ge $shown) { Write-Host ([System.Text.Encoding]::UTF8.GetString($bytes, $shown, $end - $shown).TrimEnd("`r")); $shown = $end + 1 }
            }
            if ($clock.Elapsed.TotalSeconds -ge $TimeoutSeconds) { $timedOut = $true; break }
        }
        if ($timedOut) { try { $proc.Kill($true) } catch {}; $null = $proc.WaitForExit(10000) }
        try { $null = [System.Threading.Tasks.Task]::WaitAll($copies, 10000) } catch {}
        $bytes = $out.ToArray()
        if ($Echo -and $bytes.Length -gt $shown) { Write-Host ([System.Text.Encoding]::UTF8.GetString($bytes, $shown, $bytes.Length - $shown).TrimEnd()) }
        $stdout = [System.Text.Encoding]::UTF8.GetString($bytes)
        $stderr = [System.Text.Encoding]::UTF8.GetString($err.ToArray())
        $code = if ($timedOut) { 124 } else { $proc.ExitCode }
        $message = if ($timedOut) { "'$Step' did not finish in $([Math]::Round($TimeoutSeconds / 60, 1)) min and was stopped, together with the processes it started. Look for what hung, then run again (UNRAVIS_RELEASE_TIMEOUT_FACTOR=2 doubles the limits on a slow PC)." } else { '' }
        return [pscustomobject]@{ ExitCode = $code; StdOut = $stdout; StdErr = $stderr; TimedOut = $timedOut; Message = $message }
    } finally {
        try { if (-not $proc.HasExited) { $proc.Kill($true) } } catch {}
        $proc.Dispose()
    }
}

# The folder that holds exactly the pinned node, or $null. Looks at UNRAVIS_NODE_DIR, every node on PATH, nvm, fnm and the folder the
# rc slot uses. A different version is never accepted. -CandidateDirs replaces the list (tests).
function Find-PinnedNode([string]$Version = $script:ReleaseNodeVersion, [string[]]$CandidateDirs = $null) {
    if ($null -eq $CandidateDirs) {
        $CandidateDirs = @($env:UNRAVIS_NODE_DIR)
        $CandidateDirs += @(Get-Command node -CommandType Application -All -ErrorAction SilentlyContinue | ForEach-Object { Split-Path -Parent $_.Source })
        if ($env:NVM_HOME) { $CandidateDirs += (Join-Path $env:NVM_HOME "v$Version") }
        if ($env:APPDATA) { $CandidateDirs += (Join-Path $env:APPDATA "nvm\v$Version"); $CandidateDirs += (Join-Path $env:APPDATA "fnm\node-versions\v$Version\installation") }
        if ($env:FNM_DIR) { $CandidateDirs += (Join-Path $env:FNM_DIR "node-versions/v$Version/installation") }
        if ($HOME) { $CandidateDirs += (Join-Path $HOME ".nvm/versions/node/v$Version/bin") }
        if ($IsWindows) { $CandidateDirs += "D:\Scratch\node-dl\x\node-v$Version-win-x64" }
    }
    $name = if ($IsWindows) { 'node.exe' } else { 'node' }
    foreach ($dir in $CandidateDirs) {
        if (-not $dir) { continue }
        $exe = Join-Path $dir $name
        if (-not (Test-Path -LiteralPath $exe -PathType Leaf -ErrorAction SilentlyContinue)) { continue }
        try { if ("$(& $exe --version 2>$null)".Trim() -eq "v$Version") { return $dir } } catch {}
    }
    return $null
}

# Puts the pinned node first on PATH of this process (child scripts inherit it).
function Use-PinnedNode([string]$Version = $script:ReleaseNodeVersion, [string[]]$CandidateDirs = $null) {
    $dir = Find-PinnedNode $Version $CandidateDirs
    if (-not $dir) {
        $found = ''
        try { $found = "$(& node --version 2>$null)".Trim() } catch {}
        return [pscustomobject]@{ Ok = $false; Dir = ''; Message = "Node $Version is required and was not found (node on PATH: '$found'). Install it, or set UNRAVIS_NODE_DIR to its folder. No other version is used." }
    }
    $sep = [System.IO.Path]::PathSeparator
    if (($env:PATH -split [regex]::Escape($sep))[0] -ne $dir) { $env:PATH = $dir + $sep + $env:PATH }
    return [pscustomobject]@{ Ok = $true; Dir = $dir; Message = "Node $Version from $dir" }
}

# Is the go that would build this tree at least the version its go.mod asks for? $null when it is, else what is wrong.
function Get-GoForModuleProblem([string]$Root, [string]$GoCommand = 'go') {
    $mod = Join-Path $Root 'go.mod'
    if (-not (Test-Path -LiteralPath $mod -PathType Leaf)) { return $null }
    if ((Get-Content -Raw -LiteralPath $mod) -notmatch '(?m)^go\s+(\d+\.\d+(?:\.\d+)?)') { return $null }
    $want = $Matches[1]
    $go = Get-Command $GoCommand -ErrorAction SilentlyContinue | Select-Object -First 1
    if (-not $go) { return "go.mod needs Go $want and go is not on PATH." }
    $r = Invoke-BoundedProcess -Step 'go version' -FilePath $go.Source -Arguments @('version') -WorkingDirectory $Root
    if ($r.TimedOut) { return $r.Message }
    if ($r.ExitCode -ne 0 -or $r.StdOut -notmatch 'go(\d+\.\d+(?:\.\d+)?)') { return "go.mod needs Go $want and 'go version' failed: $(($r.StdErr + ' ' + $r.StdOut).Trim() -replace '\s+', ' ')" }
    $have = $Matches[1]
    if ([version]$have -lt [version]$want) { return "go.mod needs Go $want but '$($go.Source)' gives $have. Put Go $want first on PATH." }
    return $null
}

# Builds web and the demo exe from a clean checkout of HEAD in a temporary work tree, so the tracked web/dist of $Root is never touched.
function Invoke-DemoBuild([string]$Root, [string]$Exe) {
    $git = (Get-Command git -CommandType Application | Select-Object -First 1).Source
    $go = (Get-Command go -CommandType Application | Select-Object -First 1).Source
    $work = Join-Path ([System.IO.Path]::GetTempPath()) ('unravis-demo-build-' + [guid]::NewGuid().ToString('N'))
    $step = { param($name, $file, $argList, $dir)
        $r = Invoke-BoundedProcess -Step $name -FilePath $file -Arguments $argList -WorkingDirectory $dir -NoSecrets
        if ($r.TimedOut) { throw $r.Message }
        if ($r.ExitCode -ne 0) { $t = (($r.StdErr + ' ' + $r.StdOut).Trim() -replace '\s+', ' '); if ($t.Length -gt 400) { $t = $t.Substring($t.Length - 400) }; throw "'$name' failed (exit $($r.ExitCode)): $t" }
    }
    try {
        & $step 'git worktree' $git @('-C', $Root, '-c', "core.hooksPath=$(if ($IsWindows) { 'NUL' } else { '/dev/null' })", 'worktree', 'add', '--quiet', '--detach', $work, 'HEAD') $Root
        $web = Join-Path $work 'web'
        if (Test-Path -LiteralPath (Join-Path $web 'package.json')) {
            $npm = (Get-Command $(if ($IsWindows) { 'npm.cmd' } else { 'npm' }) -CommandType Application | Select-Object -First 1).Source
            Write-Host 'Release checks: building the web app from HEAD...'
            & $step 'web install' $npm @('ci', '--no-audit', '--no-fund') $web
            & $step 'web build' $npm @('run', 'build') $web
        }
        Write-Host 'Release checks: building the demo exe...'
        & $step 'demo build' $go @('build', '-mod=readonly', '-buildvcs=false', '-trimpath', '-o', $Exe, './cmd/audit-explorer') $work
    } finally {
        if (Test-Path -LiteralPath $work) {
            & $git -C $Root worktree remove --force $work 2>&1 | Out-Null
            if (Test-Path -LiteralPath $work) { Remove-Item -LiteralPath $work -Recurse -Force -ErrorAction SilentlyContinue; & $git -C $Root worktree prune 2>&1 | Out-Null }
        }
    }
}

# The demo app the release checks drive (tools/e2e/support/launcher.ts reads UNRAVIS_EXE). A person's own UNRAVIS_EXE that exists wins.
# Otherwise it is built from the tree being judged, and reused only for the same tree, node and go (and unchanged bytes). $null when the
# tree has no app; $null with $script:DemoExeProblem set when it cannot be built (the caller then refuses before the slow check).
function Get-CompletenessDemoExe([string]$Root, [scriptblock]$Builder = $null) {
    $script:DemoExeProblem = ''
    if ($env:UNRAVIS_EXE -and (Test-Path -LiteralPath $env:UNRAVIS_EXE -PathType Leaf)) { return [string]$env:UNRAVIS_EXE }
    if (-not (Test-Path -LiteralPath (Join-Path $Root 'cmd/audit-explorer') -PathType Container)) { return $null }
    try {
        $git = (Get-Command git -CommandType Application | Select-Object -First 1).Source
        $tree = "$(& $git -C $Root rev-parse 'HEAD^{tree}' 2>$null)".Trim()
        $gitDir = "$(& $git -C $Root rev-parse --path-format=absolute --git-common-dir 2>$null)".Trim()
        if ($tree -notmatch '^[0-9a-f]{40,64}$' -or -not $gitDir) { throw "$Root is not a git work tree." }
        # The generated folders are rebuilt here, so changes to them do not matter; any other uncommitted build input would not be in the build.
        $dirty = @(& $git -C $Root status --porcelain --untracked-files=all -- web cmd internal go.mod go.sum '*.go' ':(exclude)web/dist' ':(exclude)cmd/unravis-setup/ui' ':(exclude)cmd/unravis-lite/ui' 2>$null)
        if ($dirty.Count -gt 0) { throw "uncommitted changes in build inputs ($($dirty[0].Trim())). Commit or remove them, so the demo is built from the tree being released." }
        if (-not $Builder) {
            $goProblem = Get-GoForModuleProblem $Root
            if ($goProblem) { throw $goProblem }
        }
        $node = "$(& node --version 2>$null)".Trim()
        $goVersion = "$(& go version 2>$null)".Trim()
        $key = [System.Convert]::ToHexString([System.Security.Cryptography.SHA256]::HashData([System.Text.Encoding]::UTF8.GetBytes("demo-v1|$tree|$node|$goVersion"))).ToLowerInvariant().Substring(0, 24)
        $store = Join-Path $gitDir 'unravis-demo'
        $dir = Join-Path $store $key
        $exe = Join-Path $dir 'unravis-demo.exe'
        $record = "$exe.sha256"
        if ((Test-Path -LiteralPath $exe -PathType Leaf) -and (Test-Path -LiteralPath $record -PathType Leaf) -and
            (Get-FileHash -LiteralPath $exe -Algorithm SHA256).Hash -eq (Get-Content -Raw -LiteralPath $record).Trim()) { return $exe }
        New-Item -ItemType Directory -Force -Path $dir | Out-Null
        $partial = Join-Path $dir "partial-$PID.exe"
        if ($Builder) { & $Builder $Root $partial } else { Invoke-DemoBuild $Root $partial }
        if (-not (Test-Path -LiteralPath $partial -PathType Leaf)) { throw 'the build finished without making the demo exe.' }
        Move-Item -LiteralPath $partial -Destination $exe -Force
        Set-Content -LiteralPath $record -Value (Get-FileHash -LiteralPath $exe -Algorithm SHA256).Hash
        # Keep the three newest; one that is in use simply stays.
        Get-ChildItem -LiteralPath $store -Directory | Sort-Object LastWriteTimeUtc -Descending | Select-Object -Skip 3 | Where-Object FullName -ne $dir | ForEach-Object { Remove-Item -LiteralPath $_.FullName -Recurse -Force -ErrorAction SilentlyContinue }
        return $exe
    } catch {
        $script:DemoExeProblem = "the demo app for the release checks could not be built: $($_.Exception.Message)"
        return $null
    }
}

# The specs run from tools/e2e, which has no dependencies of its own: it runs on the Playwright that tools/uiaudit installs (one lock
# file), linked in as CI does (nightly-e2e.yml). $null when the runner and its browser are there, else what is wrong.
function Get-E2eRunnerProblem([string]$Root) {
    $e2e = Join-Path $Root 'tools/e2e'
    $audit = Join-Path $Root 'tools/uiaudit'
    if (-not (Test-Path -LiteralPath (Join-Path $audit 'package-lock.json') -PathType Leaf) -or -not (Test-Path -LiteralPath $e2e -PathType Container)) { return $null }
    $package = 'node_modules/@playwright/test/package.json'
    if (Test-Path -LiteralPath (Join-Path $e2e $package) -PathType Leaf) { return (Get-E2eBrowserProblem $e2e) }
    $modules = Join-Path $e2e 'node_modules'
    if (Get-Item -LiteralPath $modules -Force -ErrorAction SilentlyContinue) { return "$modules exists without @playwright/test. Remove that folder (or link) and run again." }
    if (-not (Test-Path -LiteralPath (Join-Path $audit $package) -PathType Leaf)) {
        $npm = Get-Command $(if ($IsWindows) { 'npm.cmd' } else { 'npm' }) -CommandType Application -ErrorAction SilentlyContinue | Select-Object -First 1
        if (-not $npm) { return 'npm is not on PATH, so Playwright cannot be installed in tools/uiaudit.' }
        Write-Host 'Release checks: installing Playwright in tools/uiaudit...'
        $r = Invoke-BoundedProcess -Step 'e2e install' -FilePath $npm.Source -Arguments @('ci', '--no-audit', '--no-fund') -WorkingDirectory $audit -NoSecrets
        if ($r.TimedOut) { return $r.Message }
        if ($r.ExitCode -ne 0) { return "npm ci in tools/uiaudit failed (exit $($r.ExitCode))." }
        if (-not (Test-Path -LiteralPath (Join-Path $audit $package) -PathType Leaf)) { return 'npm ci in tools/uiaudit finished but @playwright/test is still not there.' }
    }
    $null = New-Item -ItemType $(if ($IsWindows) { 'Junction' } else { 'SymbolicLink' }) -Path $modules -Target (Join-Path $audit 'node_modules')
    return (Get-E2eBrowserProblem $e2e)
}

# npm ci installs Playwright, not its browser. Asking it to install one that is there does nothing.
function Get-E2eBrowserProblem([string]$Dir) {
    $cli = Join-Path $Dir 'node_modules/@playwright/test/cli.js'
    if (-not (Test-Path -LiteralPath $cli -PathType Leaf)) { return $null }
    $node = (Get-Command node -CommandType Application | Select-Object -First 1).Source
    $r = Invoke-BoundedProcess -Step 'e2e install' -FilePath $node -Arguments @($cli, 'install', 'chromium') -WorkingDirectory $Dir -NoSecrets
    if ($r.TimedOut) { return $r.Message }
    if ($r.ExitCode -ne 0) { return "Playwright's chromium could not be installed (exit $($r.ExitCode)): $(($r.StdErr + ' ' + $r.StdOut).Trim() -replace '\s+', ' ')" }
    return $null
}

# Everything a release check needs, in order, cheapest first. Ok with the exe to set as UNRAVIS_EXE ($null: the tree has no app), or why not.
function Initialize-ReleaseCheck([string]$Root) {
    if (-not (Test-Path -LiteralPath (Join-Path $Root 'cmd/audit-explorer') -PathType Container)) { return [pscustomobject]@{ Ok = $true; Exe = (Get-CompletenessDemoExe $Root); Message = '' } }
    $problem = Get-GoForModuleProblem $Root
    if (-not $problem) { $problem = Get-E2eRunnerProblem $Root }
    $exe = $null
    if (-not $problem) { $exe = Get-CompletenessDemoExe $Root; $problem = $script:DemoExeProblem }
    return [pscustomobject]@{ Ok = (-not $problem); Exe = $exe; Message = "$problem" }
}

# Runs a check script of the tree with the pinned prerequisites in place and UNRAVIS_EXE set, within the step's time limit.
function Invoke-ReleaseCheckScript([string]$Step, [string]$Node, [string[]]$Arguments, [string]$Root, [switch]$NoTests) {
    # A check that runs no tests needs neither a browser nor a build of the program.
    $ready = if ($NoTests) { [pscustomobject]@{ Ok = $true; Message = ''; Exe = $null } } else { Initialize-ReleaseCheck $Root }
    if (-not $ready.Ok) { return [pscustomobject]@{ ExitCode = 2; StdOut = ''; StdErr = $ready.Message; TimedOut = $false; Message = '' } }
    $savedExe = $env:UNRAVIS_EXE
    try {
        if ($ready.Exe) { $env:UNRAVIS_EXE = $ready.Exe }
        $r = Invoke-BoundedProcess -Step $Step -FilePath $Node -Arguments $Arguments -WorkingDirectory (Get-Location).ProviderPath
        if ($r.TimedOut) { $r.StdErr = $r.Message }
        return $r
    } catch {
        return [pscustomobject]@{ ExitCode = 2; StdOut = ''; StdErr = "$_"; TimedOut = $false; Message = '' }
    } finally {
        if ($null -eq $savedExe) { Remove-Item Env:UNRAVIS_EXE -ErrorAction SilentlyContinue } else { $env:UNRAVIS_EXE = $savedExe }
    }
}

# Before the cache is asked (its key holds the node version), put the pinned node first. $null when fine, else why not.
function Get-PinnedNodeRefusal([string]$Root, [string]$NodeCommand) {
    if ($NodeCommand -ne 'node' -or -not (Test-Path -LiteralPath (Join-Path $Root 'cmd/audit-explorer') -PathType Container)) { return $null }
    $pin = Use-PinnedNode
    if ($pin.Ok) { return $null }
    return $pin.Message
}

# Completeness gate for the release stage (docs/ci/COMPLETENESS-GATES.md): tools/completeness/check.mjs in release mode, tests run.
# Fail closed: node missing, a checker that cannot run (exit 2) or output that cannot be read is NOT ok, and says why.
# -Yes, -SkipVerify and -NoUserVisibleChange never skip it. $NodeCommand exists so a test can point at a missing node.
# Should the What's new notes be prepared now? Prepare-WhatsNew is the slow step (a build and the pictures), so it is run as soon as a pull request that
# carries note files has merged, instead of at release time. This is only the decision, so it can be tested without GitHub.
#   nothing waiting | already prepared (a whatsnew/* pull request is open and will take the waiting notes) | a release holds the lock (it would
#   pick the version being released) | run.
function Get-WhatsNewWatchDecision([int]$WaitingNotes, [int]$OpenNotesPullRequests, [bool]$ReleaseLockHeld, [bool]$ReleaseLockUnknown) {
    if ($WaitingNotes -le 0) { return [pscustomobject]@{ Run = $false; Reason = 'No note files are waiting on the base branch.' } }
    if ($OpenNotesPullRequests -gt 0) { return [pscustomobject]@{ Run = $false; Reason = "A What's new pull request is already open ($OpenNotesPullRequests); it takes the waiting notes when it merges, and the next run adds any later ones." } }
    if ($ReleaseLockUnknown) { return [pscustomobject]@{ Run = $false; Reason = 'The release lock could not be read, so a release might be running. Not started (fail closed).' } }
    if ($ReleaseLockHeld) { return [pscustomobject]@{ Run = $false; Reason = 'A release holds the lock; its notes step would pick the version being released. Run again when it is done.' } }
    return [pscustomobject]@{ Run = $true; Reason = "$WaitingNotes note file(s) are waiting and nothing else is preparing them." }
}

# A completeness PASS is remembered per exact tree, because Promote-Develop and Release each ask the same question (release mode,
# every item's test run) and the answer cannot differ while nothing changed. A pass is reused only when ALL of this is the same: the committed tree
# (git tree hash), the commit date the feature-group rule reads as "today", the node and go versions, and the demo exe a person supplied; the work
# tree must be clean (a dirty or untracked file means the tree hash does not describe what the check would read); and it is under
# UNRAVIS_COMPLETENESS_CACHE_HOURS old (default 24; 0 turns this off). Only passes are remembered: a failure always runs again. Not a git work
# tree, or any doubt: no cache, the check runs. The record lives in the shared git folder, so every work tree of this clone sees it.
function Get-CompletenessCacheKey([string]$Root, [string]$Name = 'completeness-release') {
    try {
        $git = Get-Command git -CommandType Application -ErrorAction SilentlyContinue | Select-Object -First 1
        if (-not $git -or -not (Test-Path -LiteralPath $Root -PathType Container)) { return $null }
        $inside = (& $git.Source -C $Root rev-parse --is-inside-work-tree 2>$null)
        if ($LASTEXITCODE -ne 0 -or "$inside".Trim() -ne 'true') { return $null }
        $dirty = @(& $git.Source -C $Root status --porcelain --untracked-files=all 2>$null)
        if ($LASTEXITCODE -ne 0 -or $dirty.Count -gt 0) { return $null }
        $tree = "$(& $git.Source -C $Root rev-parse 'HEAD^{tree}' 2>$null)".Trim()
        $day = "$(& $git.Source -C $Root show -s --format=%cs HEAD 2>$null)".Trim()
        if ($tree -notmatch '^[0-9a-f]{40,64}$' -or $day -notmatch '^\d{4}-\d{2}-\d{2}$') { return $null }
        $node = Get-Command node -ErrorAction SilentlyContinue | Select-Object -First 1
        if (-not $node) { return $null }
        $nodeVersion = "$(& $node.Source --version 2>$null)".Trim()
        $go = Get-Command go -CommandType Application -ErrorAction SilentlyContinue | Select-Object -First 1
        $goVersion = if ($go) { "$(& $go.Source version 2>$null)".Trim() } else { 'no-go' }
        $exe = ''
        if ($env:UNRAVIS_EXE) {
            if (-not (Test-Path -LiteralPath $env:UNRAVIS_EXE -PathType Leaf)) { return $null }
            $exe = (Get-FileHash -LiteralPath $env:UNRAVIS_EXE -Algorithm SHA256).Hash
        }
        $text = "$Name-v1|$tree|$day|$nodeVersion|$goVersion|$exe"
        $bytes = [System.Security.Cryptography.SHA256]::HashData([System.Text.Encoding]::UTF8.GetBytes($text))
        $gitDir = "$(& $git.Source -C $Root rev-parse --path-format=absolute --git-common-dir 2>$null)".Trim()
        if (-not $gitDir -or -not (Test-Path -LiteralPath $gitDir -PathType Container)) { return $null }
        return [pscustomobject]@{ Key = ([System.BitConverter]::ToString($bytes) -replace '-', '').ToLowerInvariant(); Tree = $tree.Substring(0, 12); File = (Join-Path $gitDir 'unravis-completeness-pass.json') }
    } catch { return $null }
}

function Get-CompletenessCacheHours {
    $hours = 24.0
    if ($env:UNRAVIS_COMPLETENESS_CACHE_HOURS) { if (-not [double]::TryParse($env:UNRAVIS_COMPLETENESS_CACHE_HOURS, [System.Globalization.NumberStyles]::Float, [System.Globalization.CultureInfo]::InvariantCulture, [ref]$hours)) { return 0.0 } }
    if ($hours -lt 0) { return 0.0 }
    return [Math]::Min($hours, 168.0)
}

# The same remembered-pass rule for any whole-tree check that is a pure function of the tree: $Run is the real check, $Name keeps the questions apart.
# Who judged a remembered pass: the git tree hash of the checkers' own folder (HEAD:tools) in the checkout they ran from. A pass is a function of the judged tree
# AND the checker; the cache key is the tree only (the frozen promote must keep accepting a pass, so a repaired checker is never undone by running the old one
# again). When the gates run with a checker checkout other than the judged tree ($ToolRoot), a pass is reused only if the SAME checker made it, so a tightened
# checker is never answered from a pass an older or looser one recorded (for example the slot's dry run on the frozen tree).
function Get-CheckerIdentity([string]$Dir) {
    try {
        $git = Get-Command git -CommandType Application -ErrorAction SilentlyContinue | Select-Object -First 1
        if (-not $git -or -not $Dir) { return $null }
        $id = "$(& $git.Source -C $Dir rev-parse 'HEAD:tools' 2>$null)".Trim()
        if ($LASTEXITCODE -eq 0 -and $id -match '^[0-9a-f]{40,64}$') { return $id }
    } catch { }
    return $null
}
function Get-CachedTreeVerdict([string]$Name, [string]$What, [string]$Root, [string]$NodeCommand, [scriptblock]$Run, [string]$ToolRoot = '') {
    $hours = Get-CompletenessCacheHours
    $checkerDiffers = $false
    if ($ToolRoot) { try { $checkerDiffers = ((Resolve-Path -LiteralPath $ToolRoot).Path.TrimEnd('\', '/') -ine (Resolve-Path -LiteralPath $Root).Path.TrimEnd('\', '/')) } catch { $checkerDiffers = $true } }
    $checkerId = Get-CheckerIdentity $(if ($ToolRoot) { $ToolRoot } else { $Root })
    $cache = $null
    if ($hours -gt 0 -and $NodeCommand -eq 'node') { $cache = Get-CompletenessCacheKey $Root $Name }
    if ($cache -and (Test-Path -LiteralPath $cache.File -PathType Leaf)) {
        try {
            $records = @(Get-Content -Raw -LiteralPath $cache.File | ConvertFrom-Json -ErrorAction Stop)
            $hit = $records | Where-Object { $_.key -eq $cache.Key } | Select-Object -First 1
            if ($hit -and $checkerDiffers -and (-not $checkerId -or $hit.checker -ne $checkerId)) { $hit = $null }
            if ($hit) {
                $age = ([DateTime]::UtcNow - [DateTime]::Parse($hit.passedAt, [System.Globalization.CultureInfo]::InvariantCulture, [System.Globalization.DateTimeStyles]::AdjustToUniversal -bor [System.Globalization.DateTimeStyles]::AssumeUniversal)).TotalHours
                if ($age -ge 0 -and $age -lt $hours) {
                    return [pscustomobject]@{ Ok = $true; Questions = @(); Cached = $true
                        Message = "${What}: passed earlier on this exact tree ($($cache.Tree)), $([Math]::Round($age * 60)) min ago, with the same node and go and the same date; not run again (UNRAVIS_COMPLETENESS_CACHE_HOURS=0 runs it every time)." }
                }
            }
        } catch { }
    }
    $verdict = & $Run
    if ($verdict.Ok -and $cache) {
        try {
            $kept = @()
            # A record that cannot be read is replaced, not kept: it must not stop later passes from being remembered.
            if (Test-Path -LiteralPath $cache.File -PathType Leaf) { try { $kept = @(Get-Content -Raw -LiteralPath $cache.File | ConvertFrom-Json -ErrorAction Stop | Where-Object { $_.key -ne $cache.Key }) } catch { $kept = @() } }
            $kept = @($kept | Select-Object -Last 15) + [pscustomobject]@{ key = $cache.Key; tree = $cache.Tree; check = $Name; checker = $checkerId; passedAt = [DateTime]::UtcNow.ToString('o') }
            $tmp = $cache.File + '.tmp'
            Set-Content -LiteralPath $tmp -Value (ConvertTo-Json -InputObject @($kept) -Compress) -Encoding utf8
            Move-Item -LiteralPath $tmp -Destination $cache.File -Force
        } catch { }
    }
    return $verdict
}

# $ToolRoot (optional): where the CHECKER scripts come from when they differ from the tree being judged ($Root). The factory runs the gates
# of a frozen release candidate with the current tooling (a repaired checker reaches an already frozen snapshot); $Root stays the content. Empty = $Root.
function Get-CompletenessVerdict([string]$Root, [string]$NodeCommand = 'node', [string]$ToolRoot = '') {
    $refusal = Get-PinnedNodeRefusal $Root $NodeCommand
    if ($refusal) { return [pscustomobject]@{ Ok = $false; Message = "Completeness check could not run: $refusal A release is refused when the check cannot run (fail closed)."; Questions = @() } }
    return (Get-CachedTreeVerdict 'completeness-release' 'Completeness check' $Root $NodeCommand { Invoke-CompletenessCheck $Root $NodeCommand $ToolRoot } $ToolRoot)
}

# $StaticHead: judge that commit by the rules that need no test run (seconds). Only for the notes step: a promotion and a release run the tests.
function Invoke-CompletenessCheck([string]$Root, [string]$NodeCommand = 'node', [string]$ToolRoot = '', [string]$StaticHead = '') {
    $result = { param($ok, $msg, $q) [pscustomobject]@{ Ok = $ok; Message = $msg; Questions = @($q) } }
    $node = Get-Command $NodeCommand -ErrorAction SilentlyContinue
    if (-not $node) { return (& $result $false 'Completeness check could not run: node is not installed or not on PATH. A release is refused when the check cannot run (fail closed).' @()) }
    $script = Join-Path $(if ($ToolRoot) { $ToolRoot } else { $Root }) 'tools/completeness/check.mjs'
    if (-not (Test-Path -LiteralPath $script -PathType Leaf)) { return (& $result $false "Completeness check could not run: $script is missing. A release is refused when the check cannot run (fail closed)." @()) }
    $r = Invoke-ReleaseCheckScript 'completeness check' $node.Source (@($script, '--mode', 'release', '--json') + $(if ($StaticHead) { '--static', '--head', $StaticHead } else { , '--run-tests' }) + @('--root', $Root)) $Root -NoTests:([bool]$StaticHead)
    $code = $r.ExitCode
    $stdout = $r.StdOut.Trim()
    $stderr = $r.StdErr
    if ($code -eq 0) { return (& $result $true "Completeness check: every feature a person can reach (release mode, $(if ($StaticHead) { 'no tests run: the promotion runs them on the exact candidate' } else { 'tests run' }))." @()) }
    if ($code -ne 1) {
        $why = (($stderr + ' ' + $stdout).Trim() -replace '\s+', ' '); if ($why.Length -gt 300) { $why = $why.Substring(0, 300) }
        return (& $result $false "Completeness check could not run (exit $code): $why A release is refused when the check cannot run (fail closed)." @())
    }
    $questions = @()
    try {
        $json = $stdout | ConvertFrom-Json -ErrorAction Stop
        foreach ($f in @($json.questions)) { $questions += $(if ($f -is [string]) { $f } else { "$($f.question) [$($f.id)]$(if ($f.note) { " Why: $($f.note)" }) To close: $($f.close)" }) }
    } catch { return (& $result $false "Completeness check failed and its answer cannot be read: $stdout" @()) }
    if (-not $questions.Count) { return (& $result $false 'Completeness check failed (exit 1) but named no question. A release is refused (fail closed).' @()) }
    $lines = for ($i = 0; $i -lt $questions.Count; $i++) { '  ' + ($i + 1) + '. ' + $questions[$i] }
    return (& $result $false ("Completeness check: $($questions.Count) open question(s). A feature is done only when a person reaches it. Answer each one or fix it, then run this again:`n" + ($lines -join "`n")) $questions)
}

# Click-matrix gate for the release (docs/ci/THREAD-GATE.md, "Every button is clicked"; backlog item BBMX-1): all three matrix specs must
# exist, carry a test with a BBMX-1 group id and pass through tools/completeness/check-click-matrix.mjs.
# Fail closed: node missing, the script missing, a runner that cannot start (Playwright not installed), a missing or red spec are all NOT ok, and say why.
# Nothing skips it (-Yes, -SkipVerify, -NoUserVisibleChange). $NodeCommand exists so a test can point at a missing node.
function Get-ClickMatrixVerdict([string]$Root, [string]$NodeCommand = 'node', [string]$ToolRoot = '') {
    $refusal = Get-PinnedNodeRefusal $Root $NodeCommand
    if ($refusal) { return [pscustomobject]@{ Ok = $false; Message = "Click matrix could not run: $refusal A release is refused when the click matrix cannot run (fail closed)." } }
    return (Get-CachedTreeVerdict 'click-matrix' 'Click matrix' $Root $NodeCommand { Invoke-ClickMatrixCheck $Root $NodeCommand $ToolRoot } $ToolRoot)
}
function Invoke-ClickMatrixCheck([string]$Root, [string]$NodeCommand = 'node', [string]$ToolRoot = '') {
    $result = { param($ok, $msg) [pscustomobject]@{ Ok = $ok; Message = $msg } }
    $node = Get-Command $NodeCommand -ErrorAction SilentlyContinue
    if (-not $node) { return (& $result $false 'Click matrix could not run: node is not installed or not on PATH. A release is refused when the click matrix cannot run (fail closed).') }
    $script = Join-Path $(if ($ToolRoot) { $ToolRoot } else { $Root }) 'tools/completeness/check-click-matrix.mjs'
    if (-not (Test-Path -LiteralPath $script -PathType Leaf)) { return (& $result $false "Click matrix could not run: $script is missing. A release is refused when the click matrix cannot run (fail closed).") }
    $r = Invoke-ReleaseCheckScript 'click matrix' $node.Source @($script, '--root', $Root, '--json') $Root
    $code = $r.ExitCode
    $stdout = $r.StdOut.Trim()
    $stderr = $r.StdErr
    if ($code -eq 0) { return (& $result $true 'Click matrix: every Blackbox control the matrix sees is clicked (all three specs passed).') }
    $why = ''
    if ($code -eq 1) { try { $why = [string]($stdout | ConvertFrom-Json -ErrorAction Stop).message } catch { $why = '' } }
    if (-not $why) { $why = (($stderr + ' ' + $stdout).Trim() -replace '\s+', ' '); if ($why.Length -gt 300) { $why = $why.Substring(0, 300) } }
    if ($code -ne 1) { return (& $result $false "Click matrix could not run (exit $code): $why A release is refused when the click matrix cannot run (fail closed).") }
    return (& $result $false ("Click matrix is not green. Make the Blackbox click-matrix specs pass (every control clicked, each lead to the right place), then run this again:$([char]10)  1. $why"))
}

# Hosted clean-VM Blackbox reliability harness gate (BL-1102): proves a successful workflow_dispatch run of
# blackbox-reliability.yml for the exact git tree being released, via tools/release/check-blackbox-reliability.mjs.
# Fail closed: node missing, script missing, or any non-zero exit is NOT ok. Nothing skips it.
# $NoDispatch passes --no-dispatch (dry run / -CheckOnly). $NodeCommand exists so tests can point at a missing node.
function Get-BlackboxReliabilityVerdict(
    [string]$Root,
    [string]$Sha,
    [string]$Ref,
    [string]$Repo = 'abhinavjp/unravis',
    [switch]$NoDispatch,
    [int]$WaitMinutes = 55,
    [string]$NodeCommand = 'node',
    [string]$ToolRoot = ''
) {
    $result = { param($ok, $code, $msg, $runId, $runUrl, $tree) [pscustomobject]@{ Ok = $ok; ExitCode = $code; Message = $msg; RunId = $runId; RunUrl = $runUrl; Tree = $tree } }
    $node = Get-Command $NodeCommand -ErrorAction SilentlyContinue
    if (-not $node) { return (& $result $false 2 'Blackbox reliability check could not run: node is not installed or not on PATH. A release is refused when it cannot run (fail closed).' $null $null $null) }
    $script = Join-Path $(if ($ToolRoot) { $ToolRoot } else { $Root }) 'tools/release/check-blackbox-reliability.mjs'
    if (-not (Test-Path -LiteralPath $script -PathType Leaf)) { return (& $result $false 2 "Blackbox reliability check could not run: $script is missing. A release is refused when it cannot run (fail closed)." $null $null $null) }
    $cliArgs = @($script, '--sha', $Sha, '--ref', $Ref, '--repo', $Repo, '--wait-minutes', [string]$WaitMinutes, '--json')
    if ($NoDispatch) { $cliArgs += '--no-dispatch' }
    $prevPref = $ErrorActionPreference; $ErrorActionPreference = 'Continue'
    try { $raw = @(& $node.Source @cliArgs 2>&1); $code = $LASTEXITCODE } catch { $raw = @("$_"); $code = 2 } finally { $ErrorActionPreference = $prevPref }
    $stdout = ($raw | Where-Object { $_ -isnot [System.Management.Automation.ErrorRecord] } | ForEach-Object { "$_" }) -join "$([char]10)"
    $stderr = ($raw | Where-Object { $_ -is [System.Management.Automation.ErrorRecord] } | ForEach-Object { "$_" }) -join ' '
    $parsed = $null
    try { $parsed = $stdout | ConvertFrom-Json -ErrorAction Stop } catch { $parsed = $null }
    $runId = if ($parsed -and $parsed.runId) { [string]$parsed.runId } else { $null }
    $runUrl = if ($parsed -and $parsed.runUrl) { [string]$parsed.runUrl } else { $null }
    $tree = if ($parsed -and $parsed.tree) { [string]$parsed.tree } else { $null }
    $reason = if ($parsed -and $parsed.reason) { [string]$parsed.reason } else { '' }
    if ($code -eq 0 -and $parsed -and $parsed.verified -eq $true) {
        return (& $result $true 0 "Blackbox reliability: $reason" $runId $runUrl $tree)
    }
    if (-not $reason) { $reason = (($stderr + ' ' + $stdout).Trim() -replace '\s+', ' '); if ($reason.Length -gt 300) { $reason = $reason.Substring(0, 300) } }
    if ($code -eq 0) { $code = 2; if (-not $reason) { $reason = 'checker exited 0 without verified=true' } }
    if ($code -eq 1) { return (& $result $false 1 "Blackbox reliability refused (exit 1): $reason" $runId $runUrl $tree) }
    return (& $result $false $code "Blackbox reliability check could not run (exit $code): $reason A release is refused when it cannot run (fail closed)." $runId $runUrl $tree)
}

# Scope marker pre-flight (Q17): for an rc version, builds ./cmd/audit-explorer from the tree being released (with
# committed web/dist embedded) and runs tools/requirements/check.mjs with the same arguments as VerifyRelease B3a
# against docs/requirements/rc-scope.json of the tree, then deletes the temp exe.
# Fail closed: node missing, go missing, build failure, or check.mjs failure are all NOT ok. Nothing skips it.
function Get-ScopeMarkerVerdict(
    [string]$Root,
    [string]$Version,
    [string]$NodeCommand = 'node',
    [string]$GoCommand = 'go',
    [string]$ExePath = '',
    [string]$BlackboxExePath = ''
) {
    $result = { param($ok, $msg) [pscustomobject]@{ Ok = $ok; Message = $msg } }
    if ($Version -notmatch 'rc\.(\d+)$') {
        return (& $result $true "Scope markers: not an rc ($Version); no rc scope to check.")
    }
    $rcN = $Matches[1]
    $node = Get-Command $NodeCommand -ErrorAction SilentlyContinue
    if (-not $node) { return (& $result $false 'Scope marker check could not run: node is not installed or not on PATH. A release is refused when the check cannot run (fail closed).') }
    $script = Join-Path $Root 'tools/requirements/check.mjs'
    if (-not (Test-Path -LiteralPath $script -PathType Leaf)) { return (& $result $false "Scope marker check could not run: $script is missing. A release is refused when the check cannot run (fail closed).") }

    $scopeFile = Join-Path $Root 'docs/requirements/rc-scope.json'
    $screensFile = Join-Path $Root 'docs/requirements/screens.json'
    $backlogFile = Join-Path $Root 'docs/BACKLOG.md'

    $tempDir = $null
    $exeToScan = $ExePath
    try {
        if (-not $exeToScan) {
            $go = Get-Command $GoCommand -ErrorAction SilentlyContinue
            if (-not $go) { return (& $result $false 'Scope marker check could not run: go is not installed or not on PATH. A release is refused when the check cannot run (fail closed).') }
            $tempDir = Join-Path ([System.IO.Path]::GetTempPath()) ('unravis-scope-scan-' + [guid]::NewGuid().ToString('N'))
            New-Item -ItemType Directory -Force -Path $tempDir | Out-Null
            $tempExe = Join-Path $tempDir 'unravis-scan.exe'
            $prevPref = $ErrorActionPreference; $ErrorActionPreference = 'Continue'
            $buildCode = 1
            $buildRaw = @()
            try {
                Push-Location -LiteralPath $Root
                try {
                    if ($go.Source) { $buildRaw = @(& $go.Source build -mod=readonly -o $tempExe ./cmd/audit-explorer 2>&1) }
                    else { $buildRaw = @(& $go build -mod=readonly -o $tempExe ./cmd/audit-explorer 2>&1) }
                    $buildCode = $LASTEXITCODE
                } finally { Pop-Location }
            } catch { $buildRaw = @("$_"); $buildCode = 1 } finally { $ErrorActionPreference = $prevPref }
            if ($buildCode -ne 0 -or -not (Test-Path -LiteralPath $tempExe -PathType Leaf)) {
                $why = (($buildRaw | ForEach-Object { "$_" }) -join ' ').Trim() -replace '\s+', ' '
                if ($why.Length -gt 300) { $why = $why.Substring(0, 300) }
                return (& $result $false "Scope marker check could not build ./cmd/audit-explorer (exit $buildCode): $why A release is refused when the build fails (fail closed).")
            }
            $exeToScan = $tempExe
        }

        # Items marked "artifact": "blackbox" are read in the recorder's own program, so it is built too.
        $bbArgs = @()
        $needsBb = @($scopeFile, (Join-Path $Root 'docs/requirements/shipped-markers.json')) | Where-Object { (Test-Path -LiteralPath $_ -PathType Leaf) -and (Get-Content -LiteralPath $_ -Raw) -match '"artifact"\s*:\s*"blackbox"' }
        if ($needsBb) {
            $bbExe = $BlackboxExePath
            if (-not $bbExe) {
                $go = Get-Command $GoCommand -ErrorAction SilentlyContinue
                if (-not $go) { return (& $result $false 'Scope marker check could not run: go is not installed or not on PATH. A release is refused when the check cannot run (fail closed).') }
                if (-not $tempDir) {
                    $tempDir = Join-Path ([System.IO.Path]::GetTempPath()) ('unravis-scope-scan-' + [guid]::NewGuid().ToString('N'))
                    New-Item -ItemType Directory -Force -Path $tempDir | Out-Null
                }
                $bbExe = Join-Path $tempDir 'unravis-blackbox-scan.exe'
                $prevPref = $ErrorActionPreference; $ErrorActionPreference = 'Continue'
                $buildCode = 1
                $buildRaw = @()
                try {
                    Push-Location -LiteralPath $Root
                    try {
                        $goRun = if ($go.Source) { $go.Source } else { $go }
                        $buildRaw = @(& $goRun build -mod=readonly -o $bbExe ./cmd/unravis-blackbox 2>&1)
                        $buildCode = $LASTEXITCODE
                    } finally { Pop-Location }
                } catch { $buildRaw = @("$_"); $buildCode = 1 } finally { $ErrorActionPreference = $prevPref }
                if ($buildCode -ne 0 -or -not (Test-Path -LiteralPath $bbExe -PathType Leaf)) {
                    $why = (($buildRaw | ForEach-Object { "$_" }) -join ' ').Trim() -replace '\s+', ' '
                    if ($why.Length -gt 300) { $why = $why.Substring(0, 300) }
                    return (& $result $false "Scope marker check could not build ./cmd/unravis-blackbox (exit $buildCode): $why A release is refused when the build fails (fail closed).")
                }
            }
            $bbArgs = @('--blackbox-exe', $bbExe)
        }

        $prevPref = $ErrorActionPreference; $ErrorActionPreference = 'Continue'
        $code = 2
        $raw = @()
        try {
            Push-Location -LiteralPath $Root
            try {
                $raw = @(& $node.Source $script --rc $rcN --exe $exeToScan @bbArgs --require-artifact --only S0,S3,S5,S7,S8 --scope $scopeFile --screens $screensFile --backlog $backlogFile 2>&1)
                $code = $LASTEXITCODE
            } finally { Pop-Location }
        } catch { $raw = @("$_"); $code = 2 } finally { $ErrorActionPreference = $prevPref }

        $out = (($raw | ForEach-Object { "$_" }) -join "`n").Trim()
        if ($code -eq 0) {
            return (& $result $true "Scope markers: all rc.$rcN markers and approved prototype text are in the built app.")
        }
        return (& $result $false "Scope marker check failed for rc.$rcN (exit $code):`n$out`nFix rc-scope.json markers to text the app really shows, or build the item; never remove a marker to hide a missing feature.")
    } finally {
        if ($tempDir -and (Test-Path -LiteralPath $tempDir)) {
            Remove-Item -LiteralPath $tempDir -Recurse -Force -ErrorAction SilentlyContinue
        }
    }
}
