<#
.SYNOPSIS
  Self-test for the release scripts: the checksum scripts (New-Sha256Sums.ps1 and step 1 of
  Invoke-Smoke.ps1) and the release-notes generator (New-ReleaseNotes.ps1).

.DESCRIPTION
  Builds throw-away asset folders under the temp directory and shows that the checksum check
  passes a good folder and fails a changed file, a missing SHA256SUMS.txt, a listed file that was
  not downloaded, a file that is not listed, and a malformed line. Also checks the format that
  New-Sha256Sums.ps1 writes and the mistakes it refuses. No installer is ever present in the test
  folders, so Invoke-Smoke.ps1 stops after its checksum step and installs nothing.

  The notes checks build a throw-away git repository under the temp directory (never this one)
  and run New-ReleaseNotes.ps1 for a first tag, a normal tag, a prerelease tag and a stable tag
  after prereleases, in Windows PowerShell 5.1 (powershell.exe -File), in PowerShell 7 when pwsh
  is installed, and in the host running this test.

  Run from anywhere:  ./tools/release/Test-Release.ps1
  Exit code 0 when every check holds, 1 otherwise.
#>
param()

$ErrorActionPreference = 'Stop'
$sumsScript = Join-Path $PSScriptRoot 'New-Sha256Sums.ps1'
$smokeScript = Join-Path $PSScriptRoot 'Invoke-Smoke.ps1'
$notesScript = Join-Path $PSScriptRoot 'New-ReleaseNotes.ps1'
$templateFile = (Resolve-Path -LiteralPath (Join-Path $PSScriptRoot '..\..\.github\release-notes-template.md')).Path
$hostExe = (Get-Process -Id $PID).Path
$tag = 'v0.0.0-selftest'
$logName = "smoke-$tag.log"
$names = @('unravis-v0.0.0-windows-x64.zip', 'unravis-blackbox-v0.0.0-windows-x64.zip', 'unravis-notes-v0.0.0.bin')
$root = Join-Path ([System.IO.Path]::GetTempPath()) ('unravis-release-selftest-' + [guid]::NewGuid().ToString('N'))
$script:checks = 0
$script:failures = [System.Collections.Generic.List[string]]::new()

function Assert-That {
    param([string]$Name, [bool]$Condition, [string]$Detail = '')
    $script:checks++
    if ($Condition) { Write-Host "ok   $Name" }
    else { Write-Host "FAIL $Name $Detail"; $script:failures.Add($Name) }
}

# The message a block throws, or $null when it does not throw.
function Get-ThrownMessage {
    param([scriptblock]$Block)
    try { & $Block | Out-Null; return $null } catch { return $_.Exception.Message }
}

# A folder with three small files and a SHA256SUMS.txt made by the real script.
function New-AssetFolder {
    param([string]$Label)
    $dir = Join-Path $root $Label
    New-Item -ItemType Directory -Force -Path $dir | Out-Null
    $i = 0
    foreach ($n in $names) {
        $i++
        $bytes = [byte[]](1..(20 + $i) | ForEach-Object { ($_ * $i) % 251 })
        [System.IO.File]::WriteAllBytes((Join-Path $dir $n), $bytes)
    }
    & $sumsScript -AssetDir $dir -Names $names -OutFile (Join-Path $dir 'SHA256SUMS.txt') | Out-Null
    return $dir
}

# Runs Invoke-Smoke.ps1 in its own process (it calls exit and throws) and returns the exit code and its log text.
function Invoke-SmokeOn {
    param([string]$Dir)
    $installers = @(Get-ChildItem -LiteralPath $Dir -Filter 'unravis-setup-*-windows-x64.exe' -File -ErrorAction SilentlyContinue)
    if ($installers.Count -ne 0) { throw "Test folder $Dir has an installer; the self-test must never install anything." }
    # The child's output goes beside the asset folder, never into it: Invoke-Smoke.ps1 rejects files it does not know.
    $leaf = Split-Path -Leaf $Dir
    $stdout = Join-Path $root "$leaf.child.out.txt"
    $stderr = Join-Path $root "$leaf.child.err.txt"
    $argumentList = @('-NoProfile', '-NonInteractive', '-ExecutionPolicy', 'Bypass', '-File', ('"' + $smokeScript + '"'),
        '-AssetDir', ('"' + $Dir + '"'), '-Tag', $tag)
    $proc = Start-Process -FilePath $hostExe -ArgumentList $argumentList -Wait -PassThru -NoNewWindow -RedirectStandardOutput $stdout -RedirectStandardError $stderr
    $log = Join-Path $Dir $logName
    $text = ''
    if (Test-Path -LiteralPath $log) { $text = Get-Content -LiteralPath $log -Raw }
    return [pscustomobject]@{ Code = $proc.ExitCode; Log = $text }
}

# Runs git in a throw-away repository. Windows PowerShell 5.1 treats git's stderr chatter (hints, "fatal:") as an
# error under 'Stop', so the preference is relaxed here and the exit code is what counts.
function Invoke-TestGit {
    param([string]$Repo, [string[]]$GitArgs)
    $ErrorActionPreference = 'Continue'
    $config = @('-c', 'user.name=Release Test', '-c', 'user.email=release-test@example.invalid', '-c', 'commit.gpgsign=false',
        '-c', 'tag.gpgsign=false', '-c', 'core.autocrlf=false', '-c', ('core.hooksPath=' + (Join-Path $root 'no-hooks')))
    $out = & git -C $Repo @config @GitArgs 2>&1
    if ($LASTEXITCODE -ne 0) { throw "git $($GitArgs -join ' ') failed in ${Repo}: $out" }
}

$script:commitNo = 0
function Add-TestCommit {
    param([string]$Repo, [string]$Subject)
    $script:commitNo++
    [System.IO.File]::WriteAllText((Join-Path $Repo 'file.txt'), "change $($script:commitNo)`n")
    Invoke-TestGit $Repo @('add', 'file.txt')
    Invoke-TestGit $Repo @('commit', '-m', $Subject)
}

function New-TestRepo {
    param([string]$Label)
    $repo = Join-Path $root $Label
    New-Item -ItemType Directory -Force -Path $repo | Out-Null
    New-Item -ItemType Directory -Force -Path (Join-Path $root 'no-hooks') | Out-Null
    Invoke-TestGit $repo @('init')
    return $repo
}

# Runs New-ReleaseNotes.ps1 in its own process under the given host and returns the exit code, its output and the notes text.
function Invoke-NotesOn {
    param([string]$HostPath, [string]$Repo, [string]$Tag, [switch]$Signed, [string]$Repository = '')
    $leaf = (Split-Path -Leaf $Repo) + '-' + $Tag + '-' + [guid]::NewGuid().ToString('N').Substring(0, 6)
    $notes = Join-Path $root "$leaf.notes.md"
    $stdout = Join-Path $root "$leaf.child.out.txt"
    $stderr = Join-Path $root "$leaf.child.err.txt"
    $argumentList = @('-NoProfile', '-NonInteractive', '-ExecutionPolicy', 'Bypass', '-File', ('"' + $notesScript + '"'),
        '-Tag', $Tag, '-Version', $Tag.Substring(1), '-TemplatePath', ('"' + $templateFile + '"'),
        '-OutFile', ('"' + $notes + '"'), '-RepoRoot', ('"' + $Repo + '"'))
    if ($Signed) { $argumentList += '-Signed' }
    if ($Repository) { $argumentList += @('-Repository', $Repository) }
    $proc = Start-Process -FilePath $HostPath -ArgumentList $argumentList -Wait -PassThru -NoNewWindow -RedirectStandardOutput $stdout -RedirectStandardError $stderr
    $text = ''
    if (Test-Path -LiteralPath $notes) { $text = [System.IO.File]::ReadAllText($notes) }
    $log = ''
    foreach ($f in @($stdout, $stderr)) { if (Test-Path -LiteralPath $f) { $log += [System.IO.File]::ReadAllText($f) } }
    return [pscustomobject]@{ Code = $proc.ExitCode; Notes = $text; Log = $log; Path = $notes }
}

# Windows PowerShell 5.1 and PowerShell 7 (when installed), then the host running this test if it is neither.
function Get-NotesHosts {
    $found = [ordered]@{}
    $ps51 = Join-Path $env:SystemRoot 'System32\WindowsPowerShell\v1.0\powershell.exe'
    if (Test-Path -LiteralPath $ps51) { $found['powershell 5.1'] = $ps51 }
    $pwsh = Get-Command pwsh -ErrorAction SilentlyContinue | Select-Object -First 1
    if ($pwsh) { $found['pwsh 7'] = $pwsh.Source }
    if ($found.Values -notcontains $hostExe) { $found['this host'] = $hostExe }
    return $found
}

$savedCleanVm = $env:CLEAN_VM_VERIFIED

try {
    New-Item -ItemType Directory -Force -Path $root | Out-Null

    # 1. A good folder passes and installs nothing.
    $dir = New-AssetFolder 'good'
    $r = Invoke-SmokeOn $dir
    Assert-That 'good folder: smoke exits 0' ($r.Code -eq 0) "(exit $($r.Code))"
    Assert-That 'good folder: all assets match' ($r.Log -match 'All 3 asset\(s\) match SHA256SUMS\.txt') $r.Log
    Assert-That 'good folder: no install was attempted' ($r.Log -match 'No installer asset in this release') $r.Log

    # 2. A changed asset fails with a mismatch for that file.
    $dir = New-AssetFolder 'tampered'
    $stream = [System.IO.File]::Open((Join-Path $dir $names[0]), [System.IO.FileMode]::Append)
    $stream.WriteByte(7)
    $stream.Close()
    $r = Invoke-SmokeOn $dir
    Assert-That 'changed asset: smoke fails' ($r.Code -ne 0) "(exit $($r.Code))"
    Assert-That 'changed asset: names the file' ($r.Log -match ('Checksum mismatch for ' + [regex]::Escape($names[0]))) $r.Log

    # 3. A missing SHA256SUMS.txt fails.
    $dir = New-AssetFolder 'no-sums'
    Remove-Item -LiteralPath (Join-Path $dir 'SHA256SUMS.txt')
    $r = Invoke-SmokeOn $dir
    Assert-That 'missing checksum file: smoke fails' ($r.Code -ne 0) "(exit $($r.Code))"
    Assert-That 'missing checksum file: says it is missing' ($r.Log -match 'FAILED: Missing .*SHA256SUMS\.txt') $r.Log

    # 4. A file that is listed but was not downloaded fails.
    $dir = New-AssetFolder 'not-downloaded'
    Remove-Item -LiteralPath (Join-Path $dir $names[1])
    $r = Invoke-SmokeOn $dir
    Assert-That 'listed but not downloaded: smoke fails' ($r.Code -ne 0) "(exit $($r.Code))"
    Assert-That 'listed but not downloaded: names the file' ($r.Log -match ([regex]::Escape($names[1]) + '.* was not downloaded')) $r.Log

    # 5. A file that is not listed fails.
    $dir = New-AssetFolder 'unlisted'
    [System.IO.File]::WriteAllBytes((Join-Path $dir 'extra.zip'), [byte[]](1, 2, 3))
    $r = Invoke-SmokeOn $dir
    Assert-That 'unlisted file: smoke fails' ($r.Code -ne 0) "(exit $($r.Code))"
    Assert-That 'unlisted file: names the file' ($r.Log -match 'extra\.zip was downloaded but is not in SHA256SUMS\.txt') $r.Log

    # 6. A malformed line fails.
    $dir = New-AssetFolder 'malformed'
    [System.IO.File]::WriteAllText((Join-Path $dir 'SHA256SUMS.txt'), "this is not a checksum line`n", (New-Object System.Text.UTF8Encoding($false)))
    $r = Invoke-SmokeOn $dir
    Assert-That 'malformed line: smoke fails' ($r.Code -ne 0) "(exit $($r.Code))"
    Assert-That 'malformed line: says so' ($r.Log -match 'Malformed SHA256SUMS\.txt line') $r.Log

    # 6b. The app is gone, not only told to go, before the uninstall starts (rc.100 stopped on this race).
    $smokeAst = [System.Management.Automation.Language.Parser]::ParseFile($smokeScript, [ref]$null, [ref]$null)
    $stopApp = $smokeAst.Find({ param($n) $n -is [System.Management.Automation.Language.FunctionDefinitionAst] -and $n.Name -eq 'Stop-SmokeApp' }, $true)
    . ([scriptblock]::Create($stopApp.Extent.Text))
    $child = Start-Process -FilePath $hostExe -ArgumentList '-NoProfile', '-NonInteractive', '-Command', 'Start-Sleep -Seconds 120' -PassThru -WindowStyle Hidden
    Stop-SmokeApp $child
    Assert-That 'stop app: the process has exited when it returns' ($child.HasExited -and -not (Get-Process -Id $child.Id -ErrorAction SilentlyContinue))
    $stuck = [pscustomobject]@{ Id = 0; HasExited = $true }
    $stuck | Add-Member -MemberType ScriptMethod -Name WaitForExit -Value { param($ms) $false }
    $said = ''
    try { Stop-SmokeApp $stuck -TimeoutSeconds 1 } catch { $said = $_.Exception.Message }
    Assert-That 'stop app: a process that will not go is a failure' ($said -match 'was still running 1 seconds after') $said
    $smokeText = Get-Content -LiteralPath $smokeScript -Raw
    Assert-That 'stop app: the smoke test uses it before the uninstall' ($smokeText -match '(?s)try \{ Stop-SmokeApp \$proc \} catch \{.*if \(\$startFault\) \{ throw \$startFault \}.*Uninstalling silently')

    # 7. The file New-Sha256Sums.ps1 writes: one lower-case hash, two spaces and a bare name per line, LF endings, no byte order mark.
    $dir = New-AssetFolder 'format'
    $bytes = [System.IO.File]::ReadAllBytes((Join-Path $dir 'SHA256SUMS.txt'))
    $text = [System.Text.Encoding]::UTF8.GetString($bytes)
    Assert-That 'format: no byte order mark' (-not ($bytes.Length -ge 3 -and $bytes[0] -eq 0xEF -and $bytes[1] -eq 0xBB -and $bytes[2] -eq 0xBF))
    Assert-That 'format: LF endings only, ends with a newline' (($text -notmatch "`r") -and $text.EndsWith("`n"))
    $lines = @($text.TrimEnd("`n") -split "`n")
    Assert-That 'format: one line per name' ($lines.Count -eq $names.Count) "($($lines.Count) lines)"
    for ($i = 0; $i -lt $names.Count; $i++) {
        $expected = (Get-FileHash -LiteralPath (Join-Path $dir $names[$i]) -Algorithm SHA256).Hash.ToLowerInvariant() + '  ' + $names[$i]
        Assert-That "format: line $($i + 1) is hash, two spaces, name, in the given order" ($lines[$i] -ceq $expected) $lines[$i]
    }

    # 8. New-Sha256Sums.ps1 refuses what it should.
    $out = Join-Path $dir 'refused.txt'
    $m = Get-ThrownMessage { & $sumsScript -AssetDir $dir -Names @('does-not-exist.zip') -OutFile $out }
    Assert-That 'refuses a missing file' ($m -match 'missing file') "($m)"
    $m = Get-ThrownMessage { & $sumsScript -AssetDir $dir -Names @('sub\' + $names[0]) -OutFile $out }
    Assert-That 'refuses a path instead of a bare name' ($m -match 'bare file name') "($m)"
    $m = Get-ThrownMessage { & $sumsScript -AssetDir $dir -Names @() -OutFile $out }
    Assert-That 'refuses an empty name list' ($null -ne $m) '(it did not throw)'
    Assert-That 'writes nothing when it refuses' (-not (Test-Path -LiteralPath $out))

    # 9. Release notes. A throw-away repository with: a first tag on a root commit, a normal tag, a prerelease tag,
    #    a second prerelease and a stable tag after the prereleases.
    Remove-Item Env:CLEAN_VM_VERIFIED -ErrorAction SilentlyContinue
    $hosts = Get-NotesHosts
    $ps51Path = Join-Path $env:SystemRoot 'System32\WindowsPowerShell\v1.0\powershell.exe'
    Assert-That 'notes: Windows PowerShell 5.1 (powershell.exe -File) is among the hosts tested' ($hosts.Contains('powershell 5.1') -or -not (Test-Path -LiteralPath $ps51Path)) 'powershell.exe was not used'

    $repo = New-TestRepo 'notes-repo'
    Add-TestCommit $repo 'Add the first thing'
    Invoke-TestGit $repo @('tag', 'v1.0.0')   # first tag, on the root commit: no tag before it, no commit before it
    Add-TestCommit $repo 'Fix the second thing'
    Add-TestCommit $repo 'CI: pin the runner image'
    Invoke-TestGit $repo @('tag', 'v1.1.0')
    Add-TestCommit $repo 'Add the third thing'
    Invoke-TestGit $repo @('tag', 'v1.2.0-rc.1')
    Add-TestCommit $repo 'CI: retry the flaky test'
    Add-TestCommit $repo 'Fix the fourth thing'
    Invoke-TestGit $repo @('tag', 'v1.2.0-rc.2')
    Add-TestCommit $repo 'Polish the fifth thing'
    Invoke-TestGit $repo @('tag', 'v1.2.0')

    # A first tag that has earlier commits but no earlier tag, so `git describe` has nothing to find.
    $firstRepo = New-TestRepo 'notes-first'
    Add-TestCommit $firstRepo 'Start the project'
    Add-TestCommit $firstRepo 'CI: add the build job'
    Add-TestCommit $firstRepo 'Add the thing'
    Invoke-TestGit $firstRepo @('tag', 'v0.1.0')

    # A tag that carries web/public/releases/notes.json with an entry for its version gets a Highlights section.
    $hiRepo = New-TestRepo 'notes-highlights'
    Add-TestCommit $hiRepo 'Add the base'
    Invoke-TestGit $hiRepo @('tag', 'v1.2.9')
    $notesDir = Join-Path $hiRepo 'web\public\releases'
    New-Item -ItemType Directory -Force -Path $notesDir | Out-Null
    $notesJson = @'
{ "schema": 1, "releases": [
  { "version": "1.3.0", "date": "2026-11-27", "headline": "A clearer charts screen", "changes": ["x"],
    "highlights": [
      { "text": "Charts now explain themselves in plain words.", "label": "Charts", "image": "/whatsnew/rc99/charts.jpg", "alt": "The charts screen" },
      { "text": "The slow-call list reads better.", "image": "/whatsnew/rc99/slow-after.jpg", "before": "/whatsnew/rc99/slow-before.jpg", "alt": "Slow calls" },
      { "text": "Fixed a crash when the file is empty." },
      { "text": "A path that must not become a link.", "image": "/whatsnew/../secret.jpg" }
    ] },
  { "version": "1.2.9", "date": "2026-11-01", "headline": "Older", "changes": ["y"], "highlights": [{ "text": "Older note." }] }
] }
'@
    [System.IO.File]::WriteAllText((Join-Path $notesDir 'notes.json'), $notesJson)
    Invoke-TestGit $hiRepo @('add', '-A')
    Invoke-TestGit $hiRepo @('commit', '-m', 'Add the notes for 1.3.0')
    Invoke-TestGit $hiRepo @('tag', 'v1.3.0')
    Add-TestCommit $hiRepo 'Add something with no notes entry'
    Invoke-TestGit $hiRepo @('tag', 'v1.3.1')

    foreach ($h in $hosts.Keys) {
        $hp = $hosts[$h]

        $r = Invoke-NotesOn $hp $hiRepo 'v1.3.0' -Repository 'example/unravis'
        Assert-That "notes [$h] highlights: exits 0 and every placeholder is filled" (($r.Code -eq 0) -and ($r.Notes -notmatch '\{\{')) "(exit $($r.Code)) $($r.Log)"
        $hiAt = $r.Notes.IndexOf('## Highlights')
        $whatAtHi = $r.Notes.IndexOf('## What changed')
        Assert-That "notes [$h] highlights: section comes before 'What changed' and has the headline" (($hiAt -ge 0) -and ($whatAtHi -gt $hiAt) -and ($r.Notes -match '\*\*A clearer charts screen\*\*')) $r.Notes
        Assert-That "notes [$h] highlights: label, plain note and a picture link at the tag" (($r.Notes -match '- \*\*Charts\.\*\* Charts now explain themselves') -and ($r.Notes -match '- Fixed a crash when the file is empty\.') -and ($r.Notes -match '!\[The charts screen\]\(https://github\.com/example/unravis/blob/v1\.3\.0/web/public/whatsnew/rc99/charts\.jpg\?raw=true\)')) $r.Notes
        Assert-That "notes [$h] highlights: before and after sit side by side" (($r.Notes -match '\| Before \| After \|') -and ($r.Notes -match 'slow-before\.jpg\?raw=true\) \| !\[Slow calls\]\(.*slow-after\.jpg')) $r.Notes
        Assert-That "notes [$h] highlights: an unsafe picture path keeps its words and loses the picture" (($r.Notes -match 'A path that must not become a link\.') -and ($r.Notes -notmatch 'secret\.jpg')) $r.Notes
        Assert-That "notes [$h] highlights: other versions' notes are not mixed in" ($r.Notes -notmatch 'Older note') $r.Notes
        $savedRepoEnv = $env:GITHUB_REPOSITORY
        Remove-Item Env:GITHUB_REPOSITORY -ErrorAction SilentlyContinue
        $r = Invoke-NotesOn $hp $hiRepo 'v1.3.0'
        if ($null -ne $savedRepoEnv) { $env:GITHUB_REPOSITORY = $savedRepoEnv }
        Assert-That "notes [$h] highlights: with no GitHub name known the words stay and the pictures are left out" (($r.Code -eq 0) -and ($r.Notes -match 'Charts now explain themselves') -and ($r.Notes -notmatch 'charts\.jpg')) $r.Notes
        $r = Invoke-NotesOn $hp $hiRepo 'v1.3.1'
        Assert-That "notes [$h] highlights: no entry for the version means no section" (($r.Code -eq 0) -and ($r.Notes -notmatch '## Highlights') -and ($r.Notes -match '## What changed')) $r.Notes
        $r = Invoke-NotesOn $hp $hiRepo 'v1.2.9'
        Assert-That "notes [$h] highlights: no notes file at the tag means no section" (($r.Code -eq 0) -and ($r.Notes -notmatch '## Highlights')) $r.Notes

        $r = Invoke-NotesOn $hp $firstRepo 'v0.1.0'
        Assert-That "notes [$h] first tag (no earlier tag): exits 0" ($r.Code -eq 0) "(exit $($r.Code)) $($r.Log)"
        Assert-That "notes [$h] first tag (no earlier tag): says first release" ($r.Notes -match 'Upgrading from the first release') $r.Notes
        Assert-That "notes [$h] first tag (no earlier tag): lists the whole log" (($r.Notes -match '- Start the project \([0-9a-f]+\)') -and ($r.Notes -match '- Add the thing \([0-9a-f]+\)'))

        $r = Invoke-NotesOn $hp $repo 'v1.0.0'
        Assert-That "notes [$h] first tag on the root commit: exits 0" ($r.Code -eq 0) "(exit $($r.Code)) $($r.Log)"
        Assert-That "notes [$h] first tag on the root commit: lists its commit" ($r.Notes -match '- Add the first thing \(') $r.Notes

        $r = Invoke-NotesOn $hp $repo 'v1.1.0'
        Assert-That "notes [$h] normal tag: exits 0" ($r.Code -eq 0) "(exit $($r.Code)) $($r.Log)"
        Assert-That "notes [$h] normal tag: compares with v1.0.0" ($r.Notes -match 'Upgrading from v1\.0\.0 ') $r.Notes
        Assert-That "notes [$h] normal tag: only commits since v1.0.0" (($r.Notes -match '- Fix the second thing \(') -and ($r.Notes -notmatch 'Add the first thing'))
        Assert-That "notes [$h] normal tag: every placeholder is filled" ($r.Notes -notmatch '\{\{') $r.Notes
        Assert-That "notes [$h] normal tag: title and date" (($r.Notes -match '(?m)^# Unravis 1\.1\.0\r?$') -and ($r.Notes -match 'Released \d{4}-\d{2}-\d{2}\.'))
        $bytes = [System.IO.File]::ReadAllBytes($r.Path)
        Assert-That "notes [$h] normal tag: no byte order mark" (-not ($bytes.Length -ge 3 -and $bytes[0] -eq 0xEF -and $bytes[1] -eq 0xBB -and $bytes[2] -eq 0xBF))

        # Grouping: CI: commits sit in a collapsed block after the other bullets, inside the "What changed" section.
        $whatAt = $r.Notes.IndexOf('## What changed')
        $fixAt = $r.Notes.IndexOf('Fix the second thing')
        $detailsAt = $r.Notes.IndexOf('<details>')
        $ciAt = $r.Notes.IndexOf('CI: pin the runner image')
        $upgradeAt = $r.Notes.IndexOf('## Upgrade notes')
        Assert-That "notes [$h] grouping: CI commit is under 'Build and test changes'" (($r.Notes -match '<summary>Build and test changes \(1\)</summary>') -and $detailsAt -ge 0 -and $ciAt -gt $detailsAt)
        Assert-That "notes [$h] grouping: other commits first, CI block last, before Upgrade notes" (($whatAt -ge 0) -and ($fixAt -gt $whatAt) -and ($detailsAt -gt $fixAt) -and ($upgradeAt -gt $ciAt))

        $r = Invoke-NotesOn $hp $repo 'v1.2.0-rc.1'
        Assert-That "notes [$h] prerelease tag: exits 0" ($r.Code -eq 0) "(exit $($r.Code)) $($r.Log)"
        Assert-That "notes [$h] prerelease tag: compares with v1.1.0" (($r.Notes -match 'Upgrading from v1\.1\.0 ') -and ($r.Notes -match '- Add the third thing \(')) $r.Notes
        Assert-That "notes [$h] prerelease tag: no CI block when there is no CI commit" ($r.Notes -notmatch '<details>')

        $r = Invoke-NotesOn $hp $repo 'v1.2.0-rc.2'
        Assert-That "notes [$h] second prerelease: compares with the nearest tag (rc.1)" (($r.Code -eq 0) -and ($r.Notes -match 'Upgrading from v1\.2\.0-rc\.1 ') -and ($r.Notes -notmatch 'Add the third thing')) "$($r.Log) $($r.Notes)"

        $r = Invoke-NotesOn $hp $repo 'v1.2.0'
        Assert-That "notes [$h] stable tag after prereleases: compares with the previous stable tag" (($r.Code -eq 0) -and ($r.Notes -match 'Upgrading from v1\.1\.0 ') -and ($r.Notes -match '- Add the third thing \(') -and ($r.Notes -match '- Polish the fifth thing \(')) "$($r.Log) $($r.Notes)"
        Assert-That "notes [$h] stable tag after prereleases: the CI commit is collapsed" (($r.Notes -match '<summary>Build and test changes \(1\)</summary>') -and ($r.Notes -match 'CI: retry the flaky test') -and ($r.Notes -notmatch 'CI: pin the runner image'))
    }

    # 10. Signing notice and the clean-PC line (host-independent, so run once in this host).
    $r = Invoke-NotesOn $hostExe $repo 'v1.1.0'
    Assert-That 'notes: unsigned notice is kept' ($r.Notes -match 'This release is not signed') $r.Notes
    Assert-That 'notes: "Not yet verified on a clean PC." is added by default' ($r.Notes -match 'Not yet verified on a clean PC\.') $r.Notes
    $r = Invoke-NotesOn $hostExe $repo 'v1.1.0' -Signed
    Assert-That 'notes: signed notice names the installer for the tag' ($r.Notes -match 'Get-AuthenticodeSignature \.\\unravis-setup-v1\.1\.0-windows-x64\.exe') $r.Notes
    Assert-That 'notes: signed notice still says not yet verified on a clean PC' ($r.Notes -match 'Not yet verified on a clean PC\.')
    $env:CLEAN_VM_VERIFIED = 'true'
    $r = Invoke-NotesOn $hostExe $repo 'v1.1.0'
    Assert-That 'notes: CLEAN_VM_VERIFIED=true removes the clean-PC line' (($r.Code -eq 0) -and ($r.Notes -notmatch 'Not yet verified on a clean PC') -and ($r.Notes -match 'This release is not signed')) "$($r.Log) $($r.Notes)"
    $env:CLEAN_VM_VERIFIED = 'false'
    $r = Invoke-NotesOn $hostExe $repo 'v1.1.0'
    Assert-That 'notes: CLEAN_VM_VERIFIED=false keeps the clean-PC line' ($r.Notes -match 'Not yet verified on a clean PC\.') $r.Notes
    Remove-Item Env:CLEAN_VM_VERIFIED -ErrorAction SilentlyContinue
}
finally {
    if ($null -eq $savedCleanVm) { Remove-Item Env:CLEAN_VM_VERIFIED -ErrorAction SilentlyContinue } else { $env:CLEAN_VM_VERIFIED = $savedCleanVm }
    if (Test-Path -LiteralPath $root) { Remove-Item -LiteralPath $root -Recurse -Force -ErrorAction SilentlyContinue }
}

# Get-CompletenessVerdict (ReleaseLib.ps1): a fake tools/completeness/check.mjs in a temp root stands in for the real checker.
$cvRoot = Join-Path ([System.IO.Path]::GetTempPath()) ('unravis-completeness-selftest-' + [guid]::NewGuid().ToString('N'))
try {
    . (Join-Path $PSScriptRoot 'ReleaseLib.ps1')
    New-Item -ItemType Directory -Force -Path (Join-Path $cvRoot 'tools/completeness') | Out-Null
    $fake = Join-Path $cvRoot 'tools/completeness/check.mjs'
    $setFake = { param($code, $stdout, $stderr) Set-Content -LiteralPath $fake -Encoding utf8 -Value "process.stdout.write(JSON.stringify($stdout));process.stderr.write('$stderr');process.exit($code);" }
    & $setFake 0 '{questions:[]}' ''
    $v = Get-CompletenessVerdict $cvRoot
    Assert-That 'completeness: exit 0 is ok' ($v.Ok -eq $true -and $v.Questions.Count -eq 0) $v.Message
    & $setFake 1 '{questions:[{id:"R1:BL-9",question:"Where is the button?",close:"add a path"}]}' ''
    $v = Get-CompletenessVerdict $cvRoot
    Assert-That 'completeness: questions are not ok and are listed' ($v.Ok -eq $false -and $v.Questions.Count -eq 1 -and $v.Message -match 'Where is the button\? \[R1:BL-9\]' -and $v.Message -match 'To close: add a path') $v.Message
    & $setFake 1 '{questions:[]}' ''
    $v = Get-CompletenessVerdict $cvRoot
    Assert-That 'completeness: exit 1 with no question still fails closed' ($v.Ok -eq $false) $v.Message
    & $setFake 2 '{}' 'bad base ref'
    $v = Get-CompletenessVerdict $cvRoot
    Assert-That 'completeness: exit 2 is not ok and says why' ($v.Ok -eq $false -and $v.Message -match 'exit 2' -and $v.Message -match 'bad base ref' -and $v.Message -match 'fail closed') $v.Message
    # The notes step asks only the rules that need no test run; promotion and release always run the tests.
    Set-Content -LiteralPath $fake -Encoding utf8 -Value "const a=process.argv.slice(2).join(' ');process.stdout.write(JSON.stringify({questions:[{id:'args',question:a,close:'-'}]}));process.exit(1);"
    $v = Invoke-CompletenessCheck $cvRoot -StaticHead 'abc123'
    Assert-That 'completeness: the static check judges the named commit and runs no tests' ($v.Ok -eq $false -and $v.Message -match '--mode release --json --static --head abc123 --root ' -and $v.Message -notmatch '--run-tests') $v.Message
    $v = Get-CompletenessVerdict $cvRoot
    Assert-That 'completeness: the release verdict always runs the tests' ($v.Message -match '--mode release --json --run-tests --root ' -and $v.Message -notmatch '--static') $v.Message
    & $setFake 2 '{}' 'bad base ref'
    $v = Invoke-CompletenessCheck $cvRoot -StaticHead 'abc123'
    Assert-That 'completeness: a static check that cannot run is not ok' ($v.Ok -eq $false -and $v.Message -match 'exit 2') $v.Message
    $v = Get-CompletenessVerdict $cvRoot 'no-such-node-command-for-selftest'
    Assert-That 'completeness: node missing is not ok and says why' ($v.Ok -eq $false -and $v.Message -match 'node is not installed') $v.Message
    $v = Get-CompletenessVerdict (Join-Path $cvRoot 'nowhere')
    Assert-That 'completeness: a missing checker is not ok' ($v.Ok -eq $false -and $v.Message -match 'is missing') $v.Message
    $savedUe = $env:UNRAVIS_EXE
    try {
        Remove-Item Env:UNRAVIS_EXE -ErrorAction SilentlyContinue
        Assert-That 'completeness: a tree with no cmd/audit-explorer builds no demo exe' ($null -eq (Get-CompletenessDemoExe $cvRoot))
        $own = Join-Path $cvRoot 'own-demo.exe'; Set-Content -LiteralPath $own -Value 'x'
        $env:UNRAVIS_EXE = $own
        Assert-That 'completeness: a UNRAVIS_EXE that exists is used as it is' ((Get-CompletenessDemoExe $cvRoot) -eq $own)
        Remove-Item Env:UNRAVIS_EXE -ErrorAction SilentlyContinue
        & $setFake 0 '{questions:[]}' ''
        $null = Get-CompletenessVerdict $cvRoot
        Assert-That 'completeness: the verdict leaves UNRAVIS_EXE as it found it' (-not $env:UNRAVIS_EXE)
    }
    finally { if ($null -eq $savedUe) { Remove-Item Env:UNRAVIS_EXE -ErrorAction SilentlyContinue } else { $env:UNRAVIS_EXE = $savedUe } }
    foreach ($f in 'Promote-Develop.ps1', 'Release.ps1', 'Prepare-WhatsNew.ps1', 'Invoke-RcSlot.ps1') {
        $text = Get-Content -LiteralPath (Join-Path $PSScriptRoot $f) -Raw
        $hit = switch ($f) { 'Invoke-RcSlot.ps1' { $text -match 'PromoteCompletenessExit' } 'Prepare-WhatsNew.ps1' { $text -match 'Invoke-CompletenessCheck \$repoRoot -StaticHead \$baseSha' } default { $text -match 'Get-CompletenessVerdict' -and $text -notmatch '-StaticHead' } }
        Assert-That "completeness: $f is wired" $hit
    }
}
finally { if (Test-Path -LiteralPath $cvRoot) { Remove-Item -LiteralPath $cvRoot -Recurse -Force -ErrorAction SilentlyContinue } }

# Invoke-VerifyAhead.ps1: the decision is a pure function; the script makes no push, merge, tag or promotion.
. (Join-Path $PSScriptRoot 'Invoke-VerifyAhead.ps1')
$va = [pscustomobject]@{ g = 'abc'; completeness = [pscustomobject]@{ ok = $true }; click = [pscustomobject]@{ ok = $true } }
Assert-That 'verify-ahead: a commit with both passes is not run again' ((Get-VerifyAheadDecision $va 'abc' $false) -eq 'none')
Assert-That 'verify-ahead: -Force runs it again' ((Get-VerifyAheadDecision $va 'abc' $true) -eq 'run')
Assert-That 'verify-ahead: another commit runs' ((Get-VerifyAheadDecision $va 'def' $false) -eq 'run')
$va.click.ok = $false
Assert-That 'verify-ahead: a failed check runs again' ((Get-VerifyAheadDecision $va 'abc' $false) -eq 'run')
Assert-That 'verify-ahead: no record runs' ((Get-VerifyAheadDecision $null 'abc' $false) -eq 'run')
# The factory calls it with its runtime folder, a real sparse checkout: the work tree must still hold every file (web/ is what the build needs).
$vaTmp = Join-Path ([IO.Path]::GetTempPath()) ('va-sparse-' + [guid]::NewGuid().ToString('N').Substring(0, 8))
try {
    $vaSrc = Join-Path $vaTmp 'src'; $vaRun = Join-Path $vaTmp 'runtime'; $vaWt = Join-Path $vaTmp 'wt'
    New-Item -ItemType Directory -Force -Path (Join-Path $vaSrc 'tools'), (Join-Path $vaSrc 'web') | Out-Null
    Set-Content -LiteralPath (Join-Path $vaSrc 'tools/a.txt') -Value 'a'; Set-Content -LiteralPath (Join-Path $vaSrc 'web/package.json') -Value '{}'
    git -C $vaSrc init -q 2>&1 | Out-Null; git -C $vaSrc add -A 2>&1 | Out-Null
    git -C $vaSrc -c user.name=t -c user.email=t@localhost -c commit.gpgsign=false commit -q -m one 2>&1 | Out-Null
    git -C $vaSrc worktree add --detach $vaRun HEAD 2>&1 | Out-Null
    git -C $vaRun sparse-checkout set tools 2>&1 | Out-Null
    Assert-That 'verify-ahead: the test runtime folder really is sparse' (-not (Test-Path -LiteralPath (Join-Path $vaRun 'web/package.json')))
    New-VerifyAheadWorkTree $vaRun $vaWt "$(git -C $vaSrc rev-parse HEAD)".Trim()
    Assert-That 'verify-ahead: a work tree made from a sparse folder holds every file' (Test-Path -LiteralPath (Join-Path $vaWt 'web/package.json'))
    Assert-That 'verify-ahead: the sparse folder itself stays sparse' (-not (Test-Path -LiteralPath (Join-Path $vaRun 'web/package.json')))
} finally { Remove-Item -LiteralPath $vaTmp -Recurse -Force -ErrorAction SilentlyContinue }
$vaText = Get-Content -Raw -LiteralPath (Join-Path $PSScriptRoot 'Invoke-VerifyAhead.ps1')
Assert-That 'verify-ahead: it pushes, merges, tags and promotes nothing' ($vaText -notmatch 'git[^\n]* push|pr merge|git[^\n]* tag |Promote-Develop\.ps1 -')
$rlText = Get-Content -Raw -LiteralPath (Join-Path $PSScriptRoot 'ReleaseLib.ps1')
Assert-That 'click matrix: it builds its demo exe like the completeness check' (($rlText -match '(?s)function Invoke-ClickMatrixCheck\b.*?Invoke-ReleaseCheckScript') -and ($rlText -match '(?s)function Initialize-ReleaseCheck\b.*?Get-CompletenessDemoExe'))
Assert-That 'verify-ahead: it puts go 1.27.5 first on PATH' ($vaText -match 'GoDir' -and $vaText -match 'go1\\.27\\.5')

# Get-WhatsNewWatchDecision (ReleaseLib.ps1): prepare the notes as soon as they wait, unless that would be wrong.
. (Join-Path $PSScriptRoot 'ReleaseLib.ps1')
$wd = Get-WhatsNewWatchDecision 0 0 $false $false
Assert-That 'whatsnew watch: nothing waiting means nothing to do' (-not $wd.Run -and $wd.Reason -match 'No note files')
$wd = Get-WhatsNewWatchDecision 3 1 $false $false
Assert-That 'whatsnew watch: an open notes pull request already takes them' (-not $wd.Run -and $wd.Reason -match 'already open')
$wd = Get-WhatsNewWatchDecision 3 0 $true $false
Assert-That 'whatsnew watch: a release in progress is never raced' (-not $wd.Run -and $wd.Reason -match 'holds the lock')
$wd = Get-WhatsNewWatchDecision 3 0 $false $true
Assert-That 'whatsnew watch: an unreadable lock fails closed' (-not $wd.Run -and $wd.Reason -match 'fail closed')
$wd = Get-WhatsNewWatchDecision 3 0 $false $false
Assert-That 'whatsnew watch: waiting notes, nothing else preparing them, no release: run' ($wd.Run -and $wd.Reason -match '3 note file')
$wdText = Get-Content -Raw -LiteralPath (Join-Path $PSScriptRoot 'Invoke-WhatsNewWatch.ps1')
Assert-That 'whatsnew watch: it merges nothing and asks the lock before it runs' ($wdText -notmatch 'pr merge' -and $wdText -match 'Release\.ps1' -and $wdText -match 'Get-WhatsNewWatchDecision')

# Build-Sigtool (ReleaseLib.ps1): one more try after a failed compile, then a stop. go is a stand-in that fails the first $goFails builds.
foreach ($case in @(@{ Fails = 1; Builds = 2; Stops = $false }, @{ Fails = 2; Builds = 2; Stops = $true })) {
    $r = & {
        $script:goFails = $case.Fails; $script:goBuilds = 0
        function go { $global:LASTEXITCODE = 0; if ($args[0] -eq 'build') { $script:goBuilds++; if ($script:goBuilds -le $script:goFails) { $global:LASTEXITCODE = 1 } } }
        $stopped = $false
        try { Build-Sigtool 'unused.exe' *> $null } catch { $stopped = $_.Exception.Message -eq 'building the signing tool failed.' }
        @{ Builds = $script:goBuilds; Stopped = $stopped }
    }
    Assert-That "signing tool build: $($case.Fails) failure(s) give $($case.Builds) builds, stop=$($case.Stops)" ($r.Builds -eq $case.Builds -and $r.Stopped -eq $case.Stops) "(builds $($r.Builds), stopped $($r.Stopped))"
}
$global:LASTEXITCODE = 0
foreach ($f in 'Release.ps1', 'Sign-Release.ps1') { Assert-That "signing tool build: $f builds it through Build-Sigtool" ((Get-Content -Raw -LiteralPath (Join-Path $PSScriptRoot $f)) -notmatch 'go build[^\n]*tools/release/sigtool') }

# Completeness cache (ReleaseLib.ps1 Get-CompletenessVerdict): a PASS is remembered for the exact tree and reused by the next step that asks.
# A real git repo with a fake checker that counts its runs in a file outside the tree.
$ccRoot = Join-Path ([System.IO.Path]::GetTempPath()) ('unravis-completeness-cache-selftest-' + [guid]::NewGuid().ToString('N'))
$ccSaved = @{ hours = $env:UNRAVIS_COMPLETENESS_CACHE_HOURS; count = $env:CC_SELFTEST_COUNT; exe = $env:UNRAVIS_EXE }
try {
    . (Join-Path $PSScriptRoot 'ReleaseLib.ps1')
    $ccRepo = Join-Path $ccRoot 'repo'
    New-Item -ItemType Directory -Force -Path (Join-Path $ccRepo 'tools/completeness') | Out-Null
    $ccCount = Join-Path $ccRoot 'runs.txt'
    $env:CC_SELFTEST_COUNT = $ccCount
    Remove-Item Env:UNRAVIS_COMPLETENESS_CACHE_HOURS, Env:UNRAVIS_EXE -ErrorAction SilentlyContinue
    $ccGit = { param([string[]]$a) & git -C $ccRepo -c user.email=t@example.invalid -c user.name=t -c commit.gpgsign=false -c core.autocrlf=false @a 2>&1 | Out-Null }
    $ccWrite = { param($code) Set-Content -LiteralPath (Join-Path $ccRepo 'tools/completeness/check.mjs') -Encoding utf8 -Value "import fs from 'node:fs';fs.appendFileSync(process.env.CC_SELFTEST_COUNT,'x');process.stdout.write(JSON.stringify({questions:$(if ($code -eq 1) { '[{id:"R1",question:"q",close:"c"}]' } else { '[]' })}));process.exit($code);" }
    $ccRuns = { if (Test-Path -LiteralPath $ccCount) { (Get-Content -Raw -LiteralPath $ccCount).Length } else { 0 } }
    & $ccGit @('init', '-q', '-b', 'main'); & $ccWrite 0; & $ccGit @('add', '-A'); & $ccGit @('commit', '-q', '-m', 'one')
    $v = Get-CompletenessVerdict $ccRepo
    Assert-That 'completeness cache: the first ask runs the checker' ($v.Ok -and (& $ccRuns) -eq 1 -and -not $v.Cached) $v.Message
    $v = Get-CompletenessVerdict $ccRepo
    Assert-That 'completeness cache: the same tree is not checked again' ($v.Ok -and (& $ccRuns) -eq 1 -and $v.Cached -eq $true -and $v.Message -match 'not run again') $v.Message
    $env:UNRAVIS_COMPLETENESS_CACHE_HOURS = '0'
    $v = Get-CompletenessVerdict $ccRepo
    Assert-That 'completeness cache: 0 hours turns it off' ($v.Ok -and (& $ccRuns) -eq 2) $v.Message
    $env:UNRAVIS_COMPLETENESS_CACHE_HOURS = 'nonsense'
    $v = Get-CompletenessVerdict $ccRepo
    Assert-That 'completeness cache: an unreadable setting turns it off' ($v.Ok -and (& $ccRuns) -eq 3) $v.Message
    Remove-Item Env:UNRAVIS_COMPLETENESS_CACHE_HOURS -ErrorAction SilentlyContinue
    Set-Content -LiteralPath (Join-Path $ccRepo 'note.txt') -Value 'dirty'
    $v = Get-CompletenessVerdict $ccRepo
    Assert-That 'completeness cache: an untracked file means the tree is not what was checked, so it runs' ($v.Ok -and (& $ccRuns) -eq 4) $v.Message
    & $ccGit @('add', '-A'); & $ccGit @('commit', '-q', '-m', 'two')
    $v = Get-CompletenessVerdict $ccRepo
    Assert-That 'completeness cache: a different tree runs the checker' ($v.Ok -and (& $ccRuns) -eq 5 -and -not $v.Cached) $v.Message
    $v = Get-CompletenessVerdict $ccRepo
    Assert-That 'completeness cache: and its pass is remembered too' ($v.Ok -and (& $ccRuns) -eq 5 -and $v.Cached -eq $true) $v.Message
    $own = Join-Path $ccRoot 'own.exe'; Set-Content -LiteralPath $own -Value 'a'
    $env:UNRAVIS_EXE = $own
    $v = Get-CompletenessVerdict $ccRepo
    Assert-That 'completeness cache: a different demo exe is a different question' ($v.Ok -and (& $ccRuns) -eq 6) $v.Message
    Set-Content -LiteralPath $own -Value 'b'
    $v = Get-CompletenessVerdict $ccRepo
    Assert-That 'completeness cache: and so is a changed one' ($v.Ok -and (& $ccRuns) -eq 7) $v.Message
    Remove-Item Env:UNRAVIS_EXE -ErrorAction SilentlyContinue
    $file = Join-Path (& git -C $ccRepo rev-parse --path-format=absolute --git-common-dir) 'unravis-completeness-pass.json'
    $records = @(Get-Content -Raw -LiteralPath $file | ConvertFrom-Json)
    $old = $records | ForEach-Object { $_.passedAt = [DateTime]::UtcNow.AddHours(-30).ToString('o'); $_ }
    Set-Content -LiteralPath $file -Value (ConvertTo-Json -InputObject @($old) -Compress) -Encoding utf8
    $v = Get-CompletenessVerdict $ccRepo
    Assert-That 'completeness cache: a pass older than 24 hours is not reused' ($v.Ok -and (& $ccRuns) -eq 8) $v.Message
    Set-Content -LiteralPath $file -Value 'not json at all'
    $v = Get-CompletenessVerdict $ccRepo
    Assert-That 'completeness cache: a corrupt record means run it' ($v.Ok -and (& $ccRuns) -eq 9) $v.Message
    & $ccWrite 1; & $ccGit @('add', '-A'); & $ccGit @('commit', '-q', '-m', 'three')
    $before = & $ccRuns
    $v = Get-CompletenessVerdict $ccRepo
    $v2 = Get-CompletenessVerdict $ccRepo
    Assert-That 'completeness cache: a failure is never remembered' (-not $v.Ok -and -not $v2.Ok -and (& $ccRuns) -eq ($before + 2))
    # The click matrix uses the same rule, kept apart from completeness by its name.
    $fakeCm = Join-Path $ccRepo 'tools/completeness/check-click-matrix.mjs'
    Set-Content -LiteralPath $fakeCm -Encoding utf8 -Value "import fs from 'node:fs';fs.appendFileSync(process.env.CC_SELFTEST_COUNT,'m');process.stdout.write('{}');process.exit(0);"
    & $ccGit @('add', '-A'); & $ccGit @('commit', '-q', '-m', 'matrix'); & $ccWrite 0; & $ccGit @('add', '-A'); & $ccGit @('commit', '-q', '-m', 'ok')
    $before = & $ccRuns
    $m1 = Get-ClickMatrixVerdict $ccRepo; $m2 = Get-ClickMatrixVerdict $ccRepo
    Assert-That 'click matrix cache: the same tree is checked once' ($m1.Ok -and $m2.Ok -and $m2.Cached -eq $true -and (& $ccRuns) -eq ($before + 1) -and $m2.Message -match '^Click matrix: passed earlier') $m2.Message
    $c1 = Get-CompletenessVerdict $ccRepo
    Assert-That 'click matrix cache: its pass does not stand in for the completeness check' ($c1.Ok -and -not $c1.Cached) $c1.Message
    # Checker identity: a pass made by another checker is not reused when the gates run with a checker checkout of their own (ToolRoot), but the frozen promote still accepts it.
    $ccTool = Join-Path $ccRoot 'tool'
    New-Item -ItemType Directory -Force -Path (Join-Path $ccTool 'tools/completeness') | Out-Null
    $ccToolGit = { param([string[]]$a) & git -C $ccTool -c user.email=t@example.invalid -c user.name=t -c commit.gpgsign=false -c core.autocrlf=false @a 2>&1 | Out-Null }
    $ccToolWrite = { param($code) Set-Content -LiteralPath (Join-Path $ccTool 'tools/completeness/check.mjs') -Encoding utf8 -Value "import fs from 'node:fs';fs.appendFileSync(process.env.CC_SELFTEST_COUNT,'t');process.stdout.write(JSON.stringify({questions:$(if ($code -eq 1) { '[{id:"R1",question:"tight",close:"c"}]' } else { '[]' })}));process.exit($code);" }
    & $ccToolGit @('init', '-q', '-b', 'main'); & $ccToolWrite 0; & $ccToolGit @('add', '-A'); & $ccToolGit @('commit', '-q', '-m', 'tool one')
    Set-Content -LiteralPath (Join-Path $ccRepo 'note.txt') -Value 'identity'; & $ccGit @('add', '-A'); & $ccGit @('commit', '-q', '-m', 'identity tree')
    $before = & $ccRuns
    $v = Get-CompletenessVerdict $ccRepo
    Assert-That 'checker identity: the frozen tree''s own checker runs and its pass is remembered' ($v.Ok -and (& $ccRuns) -eq ($before + 1) -and -not $v.Cached) $v.Message
    $v = Get-CompletenessVerdict $ccRepo 'node' $ccTool
    Assert-That 'checker identity: another checker does not take over the first one''s pass' ($v.Ok -and (& $ccRuns) -eq ($before + 2) -and -not $v.Cached) $v.Message
    $v = Get-CompletenessVerdict $ccRepo 'node' $ccTool
    Assert-That 'checker identity: the same checker reuses its own pass' ($v.Ok -and (& $ccRuns) -eq ($before + 2) -and $v.Cached -eq $true) $v.Message
    $v = Get-CompletenessVerdict $ccRepo
    Assert-That 'checker identity: the frozen promote still accepts a pass another checker made (a repaired checker is not undone)' ($v.Ok -and (& $ccRuns) -eq ($before + 2) -and $v.Cached -eq $true) $v.Message
    & $ccToolWrite 1; & $ccToolGit @('add', '-A'); & $ccToolGit @('commit', '-q', '-m', 'tightened')
    $v = Get-CompletenessVerdict $ccRepo 'node' $ccTool
    Assert-That 'checker identity: a tightened checker is not answered from the pass a looser one recorded' (-not $v.Ok -and (& $ccRuns) -eq ($before + 3)) $v.Message
    $nodeGit = Join-Path $ccRoot 'not-a-repo'
    New-Item -ItemType Directory -Force -Path (Join-Path $nodeGit 'tools/completeness') | Out-Null
    Copy-Item (Join-Path $ccRepo 'tools/completeness/check.mjs') (Join-Path $nodeGit 'tools/completeness/check.mjs')
    & $ccWrite 0
    Copy-Item (Join-Path $ccRepo 'tools/completeness/check.mjs') (Join-Path $nodeGit 'tools/completeness/check.mjs') -Force
    $before = & $ccRuns
    $null = Get-CompletenessVerdict $nodeGit; $null = Get-CompletenessVerdict $nodeGit
    Assert-That 'completeness cache: outside a git work tree it always runs' ((& $ccRuns) -eq ($before + 2))
}
finally {
    foreach ($pair in @(@('UNRAVIS_COMPLETENESS_CACHE_HOURS', $ccSaved.hours), @('CC_SELFTEST_COUNT', $ccSaved.count), @('UNRAVIS_EXE', $ccSaved.exe))) {
        if ($null -eq $pair[1]) { Remove-Item "Env:$($pair[0])" -ErrorAction SilentlyContinue } else { Set-Item "Env:$($pair[0])" $pair[1] }
    }
    if (Test-Path -LiteralPath $ccRoot) { Remove-Item -LiteralPath $ccRoot -Recurse -Force -ErrorAction SilentlyContinue }
}

# Get-ClickMatrixVerdict (ReleaseLib.ps1): a fake tools/completeness/check-click-matrix.mjs in a temp root stands in for the real one
# (tools/completeness/test-click-matrix.mjs tests the real one). BBMX-1: a release is refused while the click matrix is missing or red.
$cmRoot = Join-Path ([System.IO.Path]::GetTempPath()) ('unravis-clickmatrix-selftest-' + [guid]::NewGuid().ToString('N'))
try {
    . (Join-Path $PSScriptRoot 'ReleaseLib.ps1')
    New-Item -ItemType Directory -Force -Path (Join-Path $cmRoot 'tools/completeness') | Out-Null
    $fakeCm = Join-Path $cmRoot 'tools/completeness/check-click-matrix.mjs'
    $setFakeCm = { param($code, $stdout, $stderr) Set-Content -LiteralPath $fakeCm -Encoding utf8 -Value "process.stdout.write(JSON.stringify($stdout));process.stderr.write('$stderr');process.exit($code);" }
    & $setFakeCm 0 '{ok:true,message:"passed"}' ''
    $v = Get-ClickMatrixVerdict $cmRoot
    Assert-That 'click matrix: exit 0 is ok' ($v.Ok -eq $true) $v.Message
    & $setFakeCm 1 '{ok:false,message:"Click matrix (BBMX-1): tools/e2e/specs/bb-click-matrix-status.spec.ts failed."}' ''
    $v = Get-ClickMatrixVerdict $cmRoot
    Assert-That 'click matrix: a red spec is not ok and the reason is listed' ($v.Ok -eq $false -and $v.Message -match 'not green' -and $v.Message -match 'BBMX-1' -and $v.Message -match '(?m)^  1\. ') $v.Message
    & $setFakeCm 1 '{ok:false,message:"Click matrix (BBMX-1): name an existing Playwright spec or Go test file."}' ''
    $v = Get-ClickMatrixVerdict $cmRoot
    Assert-That 'click matrix: a missing spec is not ok' ($v.Ok -eq $false -and $v.Message -match 'existing Playwright spec') $v.Message
    & $setFakeCm 1 '"not an object"' ''
    $v = Get-ClickMatrixVerdict $cmRoot
    Assert-That 'click matrix: an answer with no message still fails closed' ($v.Ok -eq $false) $v.Message
    & $setFakeCm 2 '{}' 'boom'
    $v = Get-ClickMatrixVerdict $cmRoot
    Assert-That 'click matrix: exit 2 is not ok and says why' ($v.Ok -eq $false -and $v.Message -match 'exit 2' -and $v.Message -match 'boom' -and $v.Message -match 'fail closed') $v.Message
    $v = Get-ClickMatrixVerdict $cmRoot 'no-such-node-command-for-selftest'
    Assert-That 'click matrix: node missing is not ok and says why' ($v.Ok -eq $false -and $v.Message -match 'node is not installed') $v.Message
    $v = Get-ClickMatrixVerdict (Join-Path $cmRoot 'nowhere')
    Assert-That 'click matrix: a missing checker is not ok' ($v.Ok -eq $false -and $v.Message -match 'is missing') $v.Message
    foreach ($f in 'Promote-Develop.ps1', 'Release.ps1') {
        $text = Get-Content -LiteralPath (Join-Path $PSScriptRoot $f) -Raw
        Assert-That "click matrix: $f is wired" ($text -match 'Get-ClickMatrixVerdict')
    }
    $promote = Get-Content -LiteralPath (Join-Path $PSScriptRoot 'Promote-Develop.ps1') -Raw
    Assert-That 'click matrix: a refused promotion exits 7 (the rc slot stops on it)' ($promote -match 'Stop-Here \$clickMatrix\.Message 7')
    $realCheck = Join-Path $PSScriptRoot '../completeness/check-click-matrix.mjs'
    Assert-That 'click matrix: the real checker is in the repo' (Test-Path -LiteralPath $realCheck -PathType Leaf)
}
finally { if (Test-Path -LiteralPath $cmRoot) { Remove-Item -LiteralPath $cmRoot -Recurse -Force -ErrorAction SilentlyContinue } }

# Get-BlackboxReliabilityVerdict (ReleaseLib.ps1): BL-1102 release gate using a fake checker in a temp root.
$bbRoot = Join-Path ([System.IO.Path]::GetTempPath()) ('unravis-bbrel-selftest-' + [guid]::NewGuid().ToString('N'))
try {
    . (Join-Path $PSScriptRoot 'ReleaseLib.ps1')
    New-Item -ItemType Directory -Force -Path (Join-Path $bbRoot 'tools/release') | Out-Null
    $fakeBb = Join-Path $bbRoot 'tools/release/check-blackbox-reliability.mjs'
    $setFakeBb = { param($code, $stdout, $stderr) Set-Content -LiteralPath $fakeBb -Encoding utf8 -Value "process.stdout.write(JSON.stringify($stdout));process.stderr.write('$stderr');process.exit($code);" }
    $fakeSha = 'a' * 40
    & $setFakeBb 0 '{verified:true,runId:"1234",runUrl:"https://example/runs/1234",tree:"bbbb",reason:"verified run 1234"}' ''
    $v = Get-BlackboxReliabilityVerdict $bbRoot $fakeSha 'develop'
    Assert-That 'blackbox reliability: exit 0 verified is ok' ($v.Ok -eq $true -and $v.RunId -eq '1234') $v.Message
    & $setFakeBb 1 '{verified:false,runId:null,runUrl:null,tree:"bbbb",reason:"no usable run; would dispatch"}' ''
    $v = Get-BlackboxReliabilityVerdict $bbRoot $fakeSha 'develop' -NoDispatch
    Assert-That 'blackbox reliability: exit 1 refused passes exit code and reason through' ($v.Ok -eq $false -and $v.ExitCode -eq 1 -and $v.Message -match 'would dispatch') $v.Message
    & $setFakeBb 2 '{verified:false,runId:null,runUrl:null,tree:null,reason:"dispatch failed"}' 'boom'
    $v = Get-BlackboxReliabilityVerdict $bbRoot $fakeSha 'develop'
    Assert-That 'blackbox reliability: exit 2 fails closed with exit code and reason' ($v.Ok -eq $false -and $v.ExitCode -eq 2 -and $v.Message -match 'exit 2' -and $v.Message -match 'fail closed') $v.Message
    $v = Get-BlackboxReliabilityVerdict $bbRoot $fakeSha 'develop' -NodeCommand 'no-such-node-command-for-selftest'
    Assert-That 'blackbox reliability: node missing fails closed' ($v.Ok -eq $false -and $v.Message -match 'node is not installed') $v.Message
    $v = Get-BlackboxReliabilityVerdict (Join-Path $bbRoot 'nowhere') $fakeSha 'develop'
    Assert-That 'blackbox reliability: missing checker fails closed' ($v.Ok -eq $false -and $v.Message -match 'is missing') $v.Message
    foreach ($f in 'Promote-Develop.ps1', 'Release.ps1') {
        $text = Get-Content -LiteralPath (Join-Path $PSScriptRoot $f) -Raw
        Assert-That "blackbox reliability: $f is wired" ($text -match 'Get-BlackboxReliabilityVerdict')
    }
    $promote = Get-Content -LiteralPath (Join-Path $PSScriptRoot 'Promote-Develop.ps1') -Raw
    Assert-That 'blackbox reliability: refused promotion exits 7' ($promote -match 'Stop-Here \$bbReliability\.Message 7')
    $realBb = Join-Path $PSScriptRoot 'check-blackbox-reliability.mjs'
    Assert-That 'blackbox reliability: real checker is in the repo' (Test-Path -LiteralPath $realBb -PathType Leaf)
}
finally { if (Test-Path -LiteralPath $bbRoot) { Remove-Item -LiteralPath $bbRoot -Recurse -Force -ErrorAction SilentlyContinue } }

# The published release must verify before the feed can move, including on a resumed run.
$releaseText = Get-Content -LiteralPath (Join-Path $PSScriptRoot 'Release.ps1') -Raw
$feedStart = $releaseText.IndexOf("if (Reach 'Feed')")
$feedEnd = if ($feedStart -ge 0) { $releaseText.IndexOf('# 7 Verify', $feedStart) } else { -1 }
$feedText = if ($feedStart -ge 0 -and $feedEnd -gt $feedStart) { $releaseText.Substring($feedStart, $feedEnd - $feedStart) } else { '' }
$verifyAt = $feedText.IndexOf('Invoke-PreFeedVerify')
$confirmAt = $feedText.IndexOf("Confirm-Typed 'feed'")
$feedCallAt = $feedText.IndexOf("'Sign-Release.ps1'")
Assert-That 'pre-feed: verification precedes confirmation and feed signing' ($verifyAt -ge 0 -and $confirmAt -gt $verifyAt -and $feedCallAt -gt $verifyAt)
$functionStart = $releaseText.IndexOf('function Invoke-PreFeedVerify {')
$functionText = if ($functionStart -ge 0 -and $feedStart -gt $functionStart) { $releaseText.Substring($functionStart, $feedStart - $functionStart) } else { '' }
Assert-That 'pre-feed: downloaded setup runs offline verification' ($functionText -match '--verify\s+\$work')
Assert-That 'pre-feed: no switch skips verification' ($releaseText -notmatch '(?i)\[switch\]\s*\$\w*(?:skip|no)\w*(?:pre.?feed|offline)' -and $feedText -notmatch '(?i)if\s*\([^\r\n]*(?:\$Yes|\$SkipVerify)')
Assert-That 'pre-feed: temp folder is removed in finally' ($functionText -match '(?s)finally\s*\{\s*Remove-Item -LiteralPath \$work -Recurse -Force')
Assert-That 'pre-feed: success and failure are audited' ($feedText -match "event = 'pre-feed-verified'" -and $feedText -match "event = 'pre-feed-verify-failed'")

# Get-ScopeMarkerVerdict (ReleaseLib.ps1): Q17 pre-flight gate using a tiny fake exe and real check.mjs in a temp root.
$smRoot = Join-Path ([System.IO.Path]::GetTempPath()) ('unravis-scopemarker-selftest-' + [guid]::NewGuid().ToString('N'))
try {
    . (Join-Path $PSScriptRoot 'ReleaseLib.ps1')
    New-Item -ItemType Directory -Force -Path (Join-Path $smRoot 'tools/requirements/lib') | Out-Null
    New-Item -ItemType Directory -Force -Path (Join-Path $smRoot 'docs/requirements') | Out-Null
    New-Item -ItemType Directory -Force -Path (Join-Path $smRoot 'tools/release') | Out-Null
    # Whole folders, not a list of files: a list went stale on 20 Dec 2026 when sources.mjs got a new import, and develop stayed red for 21 hours.
    Copy-Item -Path (Join-Path $PSScriptRoot '../requirements/*.mjs') -Destination (Join-Path $smRoot 'tools/requirements')
    Copy-Item -Path (Join-Path $PSScriptRoot '../requirements/lib/*.mjs') -Destination (Join-Path $smRoot 'tools/requirements/lib')
    Copy-Item -Path (Join-Path $PSScriptRoot '*.mjs') -Destination (Join-Path $smRoot 'tools/release')
    Set-Content -LiteralPath (Join-Path $smRoot 'docs/BACKLOG.md') -Encoding utf8 -Value ''
    Set-Content -LiteralPath (Join-Path $smRoot 'docs/requirements/screens.json') -Encoding utf8 -Value '{"screens":[]}'
    Set-Content -LiteralPath (Join-Path $smRoot 'docs/requirements/rc-scope.json') -Encoding utf8 -Value '{"rc.99":{"items":[{"id":"BL-9999","kind":"ui","markers":["Alpha Beta Marker"]}],"deferrals":[]}}'

    $v = Get-ScopeMarkerVerdict $smRoot '0.1.0'
    Assert-That 'scope marker: non-rc is ok and says so' ($v.Ok -eq $true -and $v.Message -match 'not an rc') $v.Message

    $goodExe = Join-Path $smRoot 'fake-good.exe'
    Set-Content -LiteralPath $goodExe -Encoding utf8 -Value 'binary-header Alpha Beta Marker binary-footer'
    $v = Get-ScopeMarkerVerdict $smRoot '0.1.0-rc.99' 'node' 'go' $goodExe
    Assert-That 'scope marker: exe containing marker is ok' ($v.Ok -eq $true) $v.Message

    $badExe = Join-Path $smRoot 'fake-bad.exe'
    Set-Content -LiteralPath $badExe -Encoding utf8 -Value 'binary-header Something Else binary-footer'
    $v = Get-ScopeMarkerVerdict $smRoot '0.1.0-rc.99' 'node' 'go' $badExe
    Assert-That 'scope marker: exe missing marker is not ok and lists problem + guidance' ($v.Ok -eq $false -and $v.Message -match 'Alpha Beta Marker' -and $v.Message -match 'Fix rc-scope\.json markers') $v.Message

    Set-Content -LiteralPath (Join-Path $smRoot 'docs/requirements/rc-scope.json') -Encoding utf8 -Value '{"rc.99":{"items":[{"id":"BL-9999","kind":"ui","artifact":"blackbox","markers":["Alpha Beta Marker"]}],"deferrals":[]}}'
    $v = Get-ScopeMarkerVerdict $smRoot '0.1.0-rc.99' 'node' 'go' $badExe $goodExe
    Assert-That 'scope marker: a recorder item is read in the recorder exe' ($v.Ok -eq $true) $v.Message
    $v = Get-ScopeMarkerVerdict $smRoot '0.1.0-rc.99' 'node' 'go' $goodExe $badExe
    Assert-That 'scope marker: a recorder item missing from the recorder exe is not ok' ($v.Ok -eq $false -and $v.Message -match 'Alpha Beta Marker') $v.Message
    Set-Content -LiteralPath (Join-Path $smRoot 'docs/requirements/rc-scope.json') -Encoding utf8 -Value '{"rc.99":{"items":[{"id":"BL-9999","kind":"ui","markers":["Alpha Beta Marker"]}],"deferrals":[]}}'

    function Test-ScopeMarkerFakeGoFail { Write-Output 'compile failed'; $global:LASTEXITCODE = 1 }
    $v = Get-ScopeMarkerVerdict $smRoot '0.1.0-rc.99' 'node' 'Test-ScopeMarkerFakeGoFail'
    Assert-That 'scope marker: go build failure is not ok and says why' ($v.Ok -eq $false -and $v.Message -match 'could not build' -and $v.Message -match 'compile failed') $v.Message

    $v = Get-ScopeMarkerVerdict $smRoot '0.1.0-rc.99' 'node' 'no-such-go-command-for-selftest'
    Assert-That 'scope marker: go missing is not ok and says why' ($v.Ok -eq $false -and $v.Message -match 'go is not installed') $v.Message

    $v = Get-ScopeMarkerVerdict $smRoot '0.1.0-rc.99' 'no-such-node-command-for-selftest'
    Assert-That 'scope marker: node missing is not ok and says why' ($v.Ok -eq $false -and $v.Message -match 'node is not installed') $v.Message

    $releaseText = Get-Content -LiteralPath (Join-Path $PSScriptRoot 'Release.ps1') -Raw
    Assert-That 'scope marker: Release.ps1 is wired' ($releaseText -match 'Get-ScopeMarkerVerdict')
}
finally { if (Test-Path -LiteralPath $smRoot) { Remove-Item -LiteralPath $smRoot -Recurse -Force -ErrorAction SilentlyContinue } }

# --- Release prerequisites and bounded steps (rc.94) ---
$rpRoot = Join-Path ([System.IO.Path]::GetTempPath()) ('unravis-prereq-selftest-' + [guid]::NewGuid().ToString('N'))
$rpSaved = @{ exe = $env:UNRAVIS_EXE; path = $env:PATH }
try {
    . (Join-Path $PSScriptRoot 'ReleaseLib.ps1')
    Remove-Item Env:UNRAVIS_EXE -ErrorAction SilentlyContinue
    New-Item -ItemType Directory -Force -Path $rpRoot | Out-Null
    $pwshExe = (Get-Process -Id $PID).Path

    foreach ($f in 'Preflight-Release.ps1', 'Promote-Develop.ps1') {
        $text = Get-Content -Raw -LiteralPath (Join-Path $PSScriptRoot $f)
        Assert-That "prereq: $f pins the same Node as ReleaseLib" ($text -match "\`$DistNodeVersion = '$([regex]::Escape($script:ReleaseNodeVersion))'")
    }
    $here = "$(& node --version)".Trim().TrimStart('v')
    $hereDir = Split-Path -Parent (Get-Command node -CommandType Application | Select-Object -First 1).Source
    Assert-That 'prereq: the folder holding the wanted node is found' ((Find-PinnedNode $here @($rpRoot, $hereDir)) -eq $hereDir)
    Assert-That 'prereq: another node version is never accepted' ($null -eq (Find-PinnedNode '0.0.1' @($hereDir)))
    $pin = Use-PinnedNode '0.0.1' @($hereDir)
    Assert-That 'prereq: a missing pinned node says so and leaves PATH alone' (-not $pin.Ok -and $pin.Message -match 'Node 0\.0\.1 is required' -and $env:PATH -eq $rpSaved.path) $pin.Message

    Set-Content -LiteralPath (Join-Path $rpRoot 'go.mod') -Value "module x`n`ngo 99.0.0"
    Assert-That 'prereq: go missing is named with the go.mod version' ((Get-GoForModuleProblem $rpRoot 'no-such-go-for-selftest') -match 'needs Go 99\.0\.0 and go is not on PATH')

    $r = Invoke-BoundedProcess -Step 'selftest' -FilePath $pwshExe -Arguments @('-NoProfile', '-Command', 'Write-Output hello; exit 3')
    Assert-That 'bounded: exit code and output come back' ($r.ExitCode -eq 3 -and $r.StdOut -match 'hello' -and -not $r.TimedOut) "$($r.ExitCode) $($r.StdOut)"
    $bystander = Start-Process $pwshExe -ArgumentList '-NoProfile', '-Command', 'Start-Sleep 120' -PassThru -WindowStyle Hidden
    try {
        $pidFile = Join-Path $rpRoot 'child.pid'
        $script = "`$c = Start-Process '$pwshExe' -ArgumentList '-NoProfile','-Command','Start-Sleep 120' -PassThru -NoNewWindow; Set-Content '$pidFile' `$c.Id; Start-Sleep 120"
        $clock = [System.Diagnostics.Stopwatch]::StartNew()
        $r = Invoke-BoundedProcess -Step 'selftest hang' -FilePath $pwshExe -Arguments @('-NoProfile', '-Command', $script) -TimeoutSeconds 15
        Assert-That 'bounded: a hung step is stopped with a plain message' ($r.TimedOut -and $r.ExitCode -eq 124 -and $r.Message -match "'selftest hang' did not finish" -and $clock.Elapsed.TotalSeconds -lt 60) $r.Message
        $childId = if (Test-Path -LiteralPath $pidFile) { [int](Get-Content -LiteralPath $pidFile) } else { 0 }
        Start-Sleep -Milliseconds 500
        Assert-That 'bounded: the processes the step started are stopped' ($childId -gt 0 -and -not (Get-Process -Id $childId -ErrorAction SilentlyContinue)) "child $childId"
        Assert-That 'bounded: other processes are left alone' (-not $bystander.HasExited)
    } finally { if (-not $bystander.HasExited) { $bystander.Kill() } }

    $e2e = Join-Path $rpRoot 'e2eroot/tools/e2e'
    $audit = Join-Path $rpRoot 'e2eroot/tools/uiaudit'
    New-Item -ItemType Directory -Force -Path $e2e, $audit | Out-Null
    Set-Content -LiteralPath (Join-Path $audit 'package.json') -Value '{"name":"x","version":"1.0.0"}'
    Set-Content -LiteralPath (Join-Path $audit 'package-lock.json') -Value '{"name":"x","version":"1.0.0","lockfileVersion":3,"requires":true,"packages":{"":{"name":"x","version":"1.0.0"}}}'
    $problem = Get-E2eRunnerProblem (Join-Path $rpRoot 'e2eroot')
    Assert-That 'e2e: an install that leaves Playwright missing is refused before the checks' ($problem -match 'still not there') "$problem"
    New-Item -ItemType Directory -Force -Path (Join-Path $audit 'node_modules/@playwright/test') | Out-Null
    Set-Content -LiteralPath (Join-Path $audit 'node_modules/@playwright/test/package.json') -Value '{}'
    $problem = Get-E2eRunnerProblem (Join-Path $rpRoot 'e2eroot')
    Assert-That 'e2e: tools/e2e gets the Playwright of tools/uiaudit, as in CI' ($null -eq $problem -and (Test-Path -LiteralPath (Join-Path $e2e 'node_modules/@playwright/test/package.json'))) "$problem"
    Set-Content -LiteralPath (Join-Path $e2e 'node_modules/@playwright/test/cli.js') -Value "console.error('no browser for you'); process.exit(1);"
    $problem = Get-E2eRunnerProblem (Join-Path $rpRoot 'e2eroot')
    Assert-That 'e2e: a browser that cannot be installed is refused before the checks' ($problem -match 'chromium could not be installed' -and $problem -match 'no browser for you') "$problem"
    (Get-Item -LiteralPath (Join-Path $e2e 'node_modules') -Force).Delete()
    Assert-That 'whatsnew: the written notes are judged by the release check before they are committed' ((Get-Content -Raw -LiteralPath (Join-Path $PSScriptRoot 'Prepare-WhatsNew.ps1')) -match '(?s)compile-notes\.mjs.*?check\.mjs --mode release --static --head WORKTREE.*?New-OwnedPathsCommit')

    . (Join-Path $PSScriptRoot 'Preflight-Release.ps1')
    $fake = Join-Path $rpRoot 'pfstatic'
    New-Item -ItemType Directory -Force -Path (Join-Path $fake 'tools/completeness') | Out-Null
    Set-Content -LiteralPath (Join-Path $fake 'tools/completeness/check.mjs') -Value "const a=process.argv.slice(2).join(' '); if(!a.startsWith('--mode release --static --head abc123 --root ')) process.exit(2); if(process.env.PF_FAKE==='1'){console.log('Why is BL-9 in the notes? [R5]');process.exit(1)}"
    $ok = Test-PreflightCompletenessStatic $fake 'abc123' 60
    $env:PF_FAKE = '1'
    $bad = try { Test-PreflightCompletenessStatic $fake 'abc123' 60 } finally { Remove-Item Env:PF_FAKE }
    Assert-That 'preflight: the static completeness gate judges the Ref and passes a clean one' ($ok.Status -eq 'OK') "$($ok.Status) $($ok.Detail)"
    Assert-That 'preflight: a static completeness question fails the gate with its text' ($bad.Status -eq 'FAIL' -and $bad.Detail -match 'Why is BL-9 in the notes') "$($bad.Status) $($bad.Detail)"

    # A frozen tree judged by the runtime's checkers: the runtime is a sparse checkout (tools, docs), so markers and drift must read the JUDGED tree, never the runtime.
    $judged = Join-Path $rpRoot 'judged'; $tool = Join-Path $rpRoot 'toolsparse'
    New-Item -ItemType Directory -Force -Path (Join-Path $judged 'internal/x'), (Join-Path $judged 'docs/prototypes/drift'), (Join-Path $tool 'tools/release') | Out-Null
    Set-Content -LiteralPath (Join-Path $judged 'internal/x/x.go') -Value 'package x // Marker sentence for rc 93'
    $pfScope = Join-Path $rpRoot 'pf-scope.json'
    Set-Content -LiteralPath $pfScope -Value '{"rc.93":{"items":[{"id":"BL-1","title":"t","markers":["Marker sentence for rc 93"]}]}}'
    & git -C $judged init -q; & git -C $judged add -A
    Copy-Item -Recurse -LiteralPath (Join-Path $PSScriptRoot '../requirements') -Destination (Join-Path $tool 'tools/requirements')
    Copy-Item -Path (Join-Path $PSScriptRoot '*.mjs') -Destination (Join-Path $tool 'tools/release')
    & git -C $tool init -q
    $mk = Test-PreflightMarkersInSources $tool '0.1.0-rc.93' $pfScope 60
    $mkJudged = Test-PreflightMarkersInSources $tool '0.1.0-rc.93' $pfScope 60 $judged
    Assert-That 'preflight: markers are read from the judged tree, not the sparse runtime' ($mk.Status -eq 'FAIL' -and $mkJudged.Status -eq 'OK') "runtime-only: $($mk.Status) $($mk.Detail); judged: $($mkJudged.Status) $($mkJudged.Detail)"
    $dr = Test-PreflightDrift $tool 60 $judged
    Assert-That 'preflight: the drift gate reads the judged tree' ($dr.Status -eq 'OK') "$($dr.Status) $($dr.Detail)"
    foreach ($f in 'Preflight-Release.ps1', 'Promote-Develop.ps1') { $t = Get-Content -Raw -LiteralPath (Join-Path $PSScriptRoot $f); Assert-That "preflight: $f judges the tree it was given" ($t -match 'JudgedRoot|judgedRoot') }
    $repo = Join-Path $rpRoot 'repo'
    New-Item -ItemType Directory -Force -Path (Join-Path $repo 'cmd/audit-explorer'), (Join-Path $repo 'web/dist') | Out-Null
    Set-Content -LiteralPath (Join-Path $repo 'cmd/audit-explorer/main.go') -Value 'package main'
    Set-Content -LiteralPath (Join-Path $repo 'web/dist/index.html') -Value 'committed'
    $rpGit = { param([string[]]$a) & git -C $repo -c user.email=t@example.invalid -c user.name=t -c commit.gpgsign=false -c core.autocrlf=false @a 2>&1 | Out-Null }
    & $rpGit @('init', '-q'); & $rpGit @('add', '-A'); & $rpGit @('commit', '-q', '-m', 'one')
    $script:rpBuilds = 0
    $builder = { param($root, $exe) $script:rpBuilds++; Set-Content -LiteralPath $exe -Value "build $script:rpBuilds" }
    $first = Get-CompletenessDemoExe $repo $builder
    $again = Get-CompletenessDemoExe $repo $builder
    Assert-That 'demo: built once and reused for the same tree' ($first -and $first -eq $again -and $script:rpBuilds -eq 1) "$first builds=$script:rpBuilds $script:DemoExeProblem"
    Set-Content -LiteralPath (Join-Path $repo 'web/dist/index.html') -Value 'stale local build'
    $again = Get-CompletenessDemoExe $repo $builder
    Assert-That 'demo: a changed generated folder does not matter' ($again -eq $first -and $script:rpBuilds -eq 1) $script:DemoExeProblem
    Set-Content -LiteralPath (Join-Path $repo 'cmd/audit-explorer/main.go') -Value 'package main // edited'
    Assert-That 'demo: uncommitted build inputs are refused, not built from another tree' ($null -eq (Get-CompletenessDemoExe $repo $builder) -and $script:DemoExeProblem -match 'uncommitted changes' -and $script:rpBuilds -eq 1) $script:DemoExeProblem
    & $rpGit @('add', '-A'); & $rpGit @('commit', '-q', '-m', 'two')
    $second = Get-CompletenessDemoExe $repo $builder
    Assert-That 'demo: a changed tree is built again' ($second -and $second -ne $first -and $script:rpBuilds -eq 2) $script:DemoExeProblem
    Set-Content -LiteralPath $second -Value 'tampered'
    $null = Get-CompletenessDemoExe $repo $builder
    Assert-That 'demo: an exe whose bytes changed is built again' ($script:rpBuilds -eq 3) $script:DemoExeProblem
    & $rpGit @('commit', '-q', '--allow-empty', '-m', 'three')
    Set-Content -LiteralPath (Join-Path $repo 'cmd/audit-explorer/other.go') -Value 'package main'
    & $rpGit @('add', '-A'); & $rpGit @('commit', '-q', '-m', 'four')
    Assert-That 'demo: a build that makes no exe is a refusal' ($null -eq (Get-CompletenessDemoExe $repo { param($root, $exe) }) -and $script:DemoExeProblem -match 'could not be built') $script:DemoExeProblem
}
finally {
    $env:PATH = $rpSaved.path
    if ($null -eq $rpSaved.exe) { Remove-Item Env:UNRAVIS_EXE -ErrorAction SilentlyContinue } else { $env:UNRAVIS_EXE = $rpSaved.exe }
    if (Test-Path -LiteralPath $rpRoot) { Remove-Item -LiteralPath $rpRoot -Recurse -Force -ErrorAction SilentlyContinue }
}

# --- One-pass pre-flight (Preflight-Release.ps1, Q19) ---
$pfScript = Join-Path $PSScriptRoot 'Preflight-Release.ps1'
$pfRoot = Join-Path ([System.IO.Path]::GetTempPath()) ('unravis-preflight-selftest-' + [guid]::NewGuid().ToString('N'))
try {
    New-Item -ItemType Directory -Force -Path $pfRoot | Out-Null
    & git -C $pfRoot init -q
    & git -C $pfRoot config user.email 'selftest@example.com'
    & git -C $pfRoot config user.name 'Selftest'
    Set-Content -LiteralPath (Join-Path $pfRoot 'README.md') -Value 'init' -Encoding utf8
    & git -C $pfRoot add README.md
    & git -C $pfRoot commit -q -m 'init'
    & git -C $pfRoot tag v0.1.0-rc.1

    $okMap = @{}
    foreach ($g in 'Tools present', 'Release lock free', 'Drift gate', 'Release scope', 'Requirements chain', 'Markers in sources', 'Markers in the programs', 'Untagged commitments', 'Feature groups', 'Completeness static', 'Blackbox expectations', 'Completeness', 'Click matrix', 'Blackbox reliability', 'Fidelity attestation', "What's new", 'Owner words', 'Passphrase logging') {
        $name = $g
        $okMap[$name] = { [pscustomobject]@{ Name = $name; Status = 'OK'; Detail = 'ok'; Action = '' } }.GetNewClosure()
    }

    # 1. All checks pass -> exit 0
    $jsonOut = (& $pfScript -Version '0.1.0-rc.2' -Ref 'HEAD' -Root $pfRoot -CheckOverrides $okMap -Json | Out-String)
    Assert-That 'preflight: all OK exits 0' ($LASTEXITCODE -eq 0) "exit=$LASTEXITCODE"
    $parsed = $jsonOut | ConvertFrom-Json
    Assert-That 'preflight: json reports 18 gates' (@($parsed.checks).Count -eq 18 -and $parsed.ok -eq $true) "count=$(@($parsed.checks).Count)"

    # 2. Two checks fail -> both appear in ONE table, exit 1
    $twoFail = $okMap.Clone()
    $twoFail['Drift gate'] = { [pscustomobject]@{ Name = 'Drift gate'; Status = 'FAIL'; Detail = 'open strike 1'; Action = 'fix drift' } }
    $twoFail['Release scope'] = { [pscustomobject]@{ Name = 'Release scope'; Status = 'FAIL'; Detail = 'BL-999 open'; Action = 'merge BL-999' } }
    $tableOut = (& $pfScript -Version '0.1.0-rc.2' -Ref 'HEAD' -Root $pfRoot -CheckOverrides $twoFail 2>&1 | Out-String)
    Assert-That 'preflight: two failures exit 1' ($LASTEXITCODE -eq 1) "exit=$LASTEXITCODE"
    Assert-That 'preflight: both failures appear in ONE table' ($tableOut -match 'Drift gate\s*\|\s*FAIL' -and $tableOut -match 'Release scope\s*\|\s*FAIL' -and $tableOut -match 'Passphrase logging\s*\|\s*OK') $tableOut

    # 2b. Only the What's new notes are missing -> exit 6 (Promote-Develop and the rc slot read it as "nothing to release"); anything else -> 1
    $noNotes = $okMap.Clone()
    $noNotes["What's new"] = { [pscustomobject]@{ Name = "What's new"; Status = 'FAIL'; Detail = "There are no What's new notes for the release this promotion leads to (the newest entry is none)."; Action = 'write notes' } }
    $noNotes["What's new changes"] = { [pscustomobject]@{ Name = "What's new"; Status = 'OK'; Detail = ''; Action = '' } }
    $null = (& $pfScript -Version '0.1.0-rc.2' -Ref 'HEAD' -Root $pfRoot -CheckOverrides $noNotes -Json | Out-String)
    Assert-That 'preflight: only the notes missing exits 6' ($LASTEXITCODE -eq 6) "exit=$LASTEXITCODE"
    $unexplained = $noNotes.Clone()
    $unexplained["What's new changes"] = { [pscustomobject]@{ Name = "What's new"; Status = 'FAIL'; Detail = 'pull request #9 changed the app'; Action = 'add a note' } }
    & git -C $pfRoot tag v0.1.0-rc.1
    $unexplainedOut = (& $pfScript -Version '0.1.0-rc.2' -Ref 'HEAD' -Root $pfRoot -CheckOverrides $unexplained -Json | Out-String)
    Assert-That 'preflight: an unexplained app change is a failure, not a skip' ($LASTEXITCODE -eq 1 -and $unexplainedOut -match 'pull request #9') "exit=$LASTEXITCODE"
    & git -C $pfRoot tag -d v0.1.0-rc.1 | Out-Null
    $noNotes['Drift gate'] = $twoFail['Drift gate']
    $null = (& $pfScript -Version '0.1.0-rc.2' -Ref 'HEAD' -Root $pfRoot -CheckOverrides $noNotes -Json | Out-String)
    Assert-That 'preflight: notes missing plus another failure exits 1' ($LASTEXITCODE -eq 1) "exit=$LASTEXITCODE"
    $waitingMap = $okMap.Clone()
    $waitingMap["What's new"] = { [pscustomobject]@{ Name = "What's new"; Status = 'FAIL'; Detail = "1 What's new note file(s) are still waiting in docs/whatsnew/fragments (a.json)."; Action = 'prepare' } }
    $null = (& $pfScript -Version '0.1.0-rc.2' -Ref 'HEAD' -Root $pfRoot -CheckOverrides $waitingMap -Json | Out-String)
    Assert-That 'preflight: waiting note files exit 1' ($LASTEXITCODE -eq 1) "exit=$LASTEXITCODE"

    # 3. Throwing check -> becomes FAIL, not a crash, exit 1
    $throwMap = $okMap.Clone()
    $throwMap['Markers in sources'] = { throw 'boom in marker scan' }
    $throwOut = (& $pfScript -Version '0.1.0-rc.2' -Ref 'HEAD' -Root $pfRoot -CheckOverrides $throwMap -Json 2>&1 | Out-String)
    Assert-That 'preflight: throwing check exits 1' ($LASTEXITCODE -eq 1) "exit=$LASTEXITCODE"
    $throwParsed = $throwOut | ConvertFrom-Json
    $mGate = $throwParsed.checks | Where-Object { $_.Name -eq 'Markers in sources' } | Select-Object -First 1
    Assert-That 'preflight: throwing check becomes FAIL with message' ($mGate.Status -eq 'FAIL' -and $mGate.Detail -match 'boom in marker scan') $mGate.Detail

    # 4. Unresolvable Ref -> exit 2 (fail closed)
    $null = (& $pfScript -Version '0.1.0-rc.2' -Ref 'refs/heads/no-such-branch-selftest' -Root $pfRoot 2>&1)
    Assert-That 'preflight: bad ref exits 2' ($LASTEXITCODE -eq 2) "exit=$LASTEXITCODE"

    # 5. Wiring checks
    Assert-That 'preflight: Promote-Develop carries exit 6 to its own notes check and never promotes past it' ((Get-Content -Raw -LiteralPath (Join-Path $PSScriptRoot 'Promote-Develop.ps1')) -match '(?s)\$LASTEXITCODE -eq 6\) \{ \$preflightNoNotes = \$true \}.*\$notesVerdict\.State -eq ''missing''.*if \(\$preflightNoNotes\) \{ Stop-Here')
    foreach ($caller in 'Promote-Develop.ps1', 'Invoke-RcSlot.ps1', 'Release.ps1') {
        $txt = Get-Content -LiteralPath (Join-Path $PSScriptRoot $caller) -Raw
        Assert-That "preflight: $caller is wired" ($txt -match 'Preflight-Release\.ps1')
        if ($caller -eq 'Release.ps1') {
            Assert-That 'preflight: Release.ps1 passes LockId' ($txt -match 'pfArgs\.LockId\s*=\s*\$LockId')
        }
    }

    # 5b. Markers in the programs (BL-1384): only a complete answer about this exact commit passes; every other answer is a FAIL that says which kind it is
    . $pfScript
    $mbRoot = Join-Path $pfRoot 'markers-built'
    New-Item -ItemType Directory -Force -Path (Join-Path $mbRoot 'tools/requirements') | Out-Null
    $mbScript = Join-Path $mbRoot 'tools/requirements/markers-built.mjs'
    $mbSha = 'a' * 40
    $mbAsk = { param([string]$Body) Set-Content -LiteralPath $mbScript -Value $Body -Encoding utf8; Test-PreflightMarkersBuilt $mbRoot $mbSha '0.1.0-rc.106' 5 20 }
    $mb = & $mbAsk "console.log(JSON.stringify({ sha: '$mbSha', checked: 3, missing: [], later: [{ id: 'BL-2' }] }))"
    Assert-That 'markers built: a full answer passes and names what waits' ($mb.Status -eq 'OK' -and $mb.Detail -match '3 promised' -and $mb.Detail -match '1 screen text') $mb.Detail
    $mb = & $mbAsk "console.log(JSON.stringify({ sha: '$mbSha', checked: 1, missing: [{ id: 'BL-1350', marker: 'No SQL Server', program: 'app' }], later: [] })); process.exitCode = 1"
    Assert-That 'markers built: a missing text names the item and the program' ($mb.Status -eq 'FAIL' -and $mb.Detail -match 'BL-1350: No SQL Server \(not in the app program\)') $mb.Detail
    foreach ($bad in @(
            @{ n = 'another commit'; b = "console.log(JSON.stringify({ sha: 'b', checked: 1, missing: [], later: [] }))" },
            @{ n = 'no answer at all'; b = '' },
            @{ n = 'an answer without its lists'; b = "console.log(JSON.stringify({ sha: '$mbSha' }))" },
            @{ n = 'a failed build'; b = "console.error('could not run: go build failed'); process.exitCode = 2" },
            @{ n = 'missing text with exit 0'; b = "console.log(JSON.stringify({ sha: '$mbSha', checked: 1, missing: [{ id: 'BL-1' }], later: [] }))" })) {
        $mb = & $mbAsk $bad.b
        Assert-That "markers built: $($bad.n) is could not run, never a pass" ($mb.Status -eq 'FAIL' -and $mb.Detail -match 'could not run') $mb.Detail
    }
    Set-Content -LiteralPath $mbScript -Value 'setInterval(() => {}, 1000)' -Encoding utf8
    $mb = Test-PreflightMarkersBuilt $mbRoot $mbSha '0.1.0-rc.106' 1 1
    Assert-That 'markers built: a timeout is a FAIL that says so' ($mb.Status -eq 'FAIL' -and $mb.Detail -match '^timed out after 3 s on a busy machine; rerun') $mb.Detail
    $mb = & $mbAsk "console.error('could not run: go build did not finish in 900 s'); process.exit(2);"
    Assert-That 'markers built: a build that ran out of time uses the wording of a timeout, so the commit gets its second try' ($mb.Status -eq 'FAIL' -and $mb.Detail -match '^timed out after 900 s on a busy machine; rerun') $mb.Detail
    $mb = Test-PreflightMarkersBuilt $mbRoot $mbSha '0.1.0' 1 1
    Assert-That 'markers built: a stable version is skipped' ($mb.Status -eq 'INFO') $mb.Detail

    # 6. Waiting What's new fragments only count .json files (not .gitkeep or README.md)
    . $pfScript
    $noneWaiting = @(Get-WaitingWhatsNewFragments "docs/whatsnew/fragments/.gitkeep`ndocs/whatsnew/fragments/README.md")
    Assert-That 'preflight: fragments listing with only .gitkeep and README.md gives no waiting note' ($noneWaiting.Count -eq 0) "count=$($noneWaiting.Count)"
    $oneWaiting = @(Get-WaitingWhatsNewFragments "docs/whatsnew/fragments/.gitkeep`ndocs/whatsnew/fragments/README.md`ndocs/whatsnew/fragments/x.json")
    Assert-That 'preflight: fragments listing with x.json gives one waiting note' ($oneWaiting.Count -eq 1 -and (Split-Path -Leaf $oneWaiting[0]) -eq 'x.json') "got=$($oneWaiting -join ',')"

    # 6b. Owner words: a check that could not run is a refusal, never an OK
    $owDir = Join-Path $pfRoot 'tools/requirements'
    $noScript = Test-PreflightOwnerWords $pfRoot 'HEAD' 'v0.1.0-rc.1' '0.1.0-rc.2' '' 60 'x/y'
    Assert-That 'preflight: owner words fails when its check script is missing' ($noScript.Status -eq 'FAIL' -and $noScript.Detail -match 'check-approved-edits') $noScript.Detail
    New-Item -ItemType Directory -Force -Path $owDir | Out-Null
    Set-Content -LiteralPath (Join-Path $owDir 'check-approved-edits.mjs') -Value 'process.exit(0)' -Encoding utf8
    $noBase = Test-PreflightOwnerWords $pfRoot 'HEAD' '' '0.1.0-rc.2' '' 60 'x/y'
    Assert-That 'preflight: owner words fails when there is no earlier release to compare with' ($noBase.Status -eq 'FAIL' -and $noBase.Detail -match 'no earlier release tag') $noBase.Detail
    $owOk = Test-PreflightOwnerWords $pfRoot 'HEAD' 'v0.1.0-rc.1' '0.1.0-rc.2' '' 60 'x/y'
    Assert-That 'preflight: owner words passes when the check ran and passed' ($owOk.Status -eq 'OK') $owOk.Detail

    # 7. Markers in sources: crash without missing markers and timeout report exit/timeout, never "1 missing marker(s):"
    $msDir = Join-Path $pfRoot 'tools/requirements'
    New-Item -ItemType Directory -Force -Path $msDir | Out-Null
    $msScript = Join-Path $msDir 'markers-sources.mjs'
    $msMap = $okMap.Clone()
    $msMap.Remove('Markers in sources')

    Set-Content -LiteralPath $msScript -Value 'process.exit(2);' -Encoding utf8
    $crashOut = (& $pfScript -Version '0.1.0-rc.2' -Ref 'HEAD' -Root $pfRoot -CheckOverrides $msMap -Json 2>&1 | Out-String)
    Assert-That 'preflight: markers-sources crash exits 1' ($LASTEXITCODE -eq 1) "exit=$LASTEXITCODE"
    $crashGate = ($crashOut | ConvertFrom-Json).checks | Where-Object { $_.Name -eq 'Markers in sources' } | Select-Object -First 1
    Assert-That 'preflight: markers-sources crash reports exit code, not missing markers' ($crashGate.Status -eq 'FAIL' -and $crashGate.Detail -match 'exit 2' -and $crashGate.Detail -notmatch 'missing marker') $crashGate.Detail

    Set-Content -LiteralPath $msScript -Value 'setTimeout(() => {}, 10000);' -Encoding utf8
    $toOut = (& $pfScript -Version '0.1.0-rc.2' -Ref 'HEAD' -Root $pfRoot -CheckOverrides $msMap -TimeoutSeconds 1 -Json 2>&1 | Out-String)
    Assert-That 'preflight: markers-sources timeout exits 1' ($LASTEXITCODE -eq 1) "exit=$LASTEXITCODE"
    $toGate = ($toOut | ConvertFrom-Json).checks | Where-Object { $_.Name -eq 'Markers in sources' } | Select-Object -First 1
    Assert-That 'preflight: markers-sources timeout reports timed out message, not missing markers' ($toGate.Status -eq 'FAIL' -and $toGate.Detail -match 'timed out after 1 s on a busy machine; rerun' -and $toGate.Detail -notmatch 'missing marker') $toGate.Detail

    # The first run ran out of time, the second answered: the answer counts.
    Set-Content -LiteralPath $msScript -Value "import fs from 'node:fs'; if (!fs.existsSync(process.argv[1] + '.once')) { fs.writeFileSync(process.argv[1] + '.once', ''); setTimeout(() => {}, 20000); } else process.exit(2);" -Encoding utf8
    $againOut = (& $pfScript -Version '0.1.0-rc.2' -Ref 'HEAD' -Root $pfRoot -CheckOverrides $msMap -TimeoutSeconds 2 -Json 2>&1 | Out-String)
    $againGate = ($againOut | ConvertFrom-Json).checks | Where-Object { $_.Name -eq 'Markers in sources' } | Select-Object -First 1
    Assert-That 'preflight: a check that ran out of time once is asked again, with a longer limit' ($againGate.Status -eq 'FAIL' -and $againGate.Detail -match 'exit 2' -and $againGate.Detail -notmatch 'timed out') $againGate.Detail

    # 8. Release lock free + -LockId
    $lockDataDir = Join-Path $pfRoot 'release-data'
    New-Item -ItemType Directory -Force -Path $lockDataDir | Out-Null
    $lockFile = Join-Path $lockDataDir 'release.lock'
    $infoFile = Join-Path $lockDataDir 'lock-info.json'
    $lockMap = $okMap.Clone()
    $lockMap.Remove('Release lock free')
    $prevDataDir = $env:UNRAVIS_RELEASE_DATA
    $lockStream = $null
    try {
        $env:UNRAVIS_RELEASE_DATA = $lockDataDir
        $lockStream = [System.IO.File]::Open($lockFile, [System.IO.FileMode]::OpenOrCreate, [System.IO.FileAccess]::ReadWrite, [System.IO.FileShare]::None)

        @{ id = 'abc'; requester = 'selftest'; pid = $PID; stage = 'Preflight' } | ConvertTo-Json | Set-Content -LiteralPath $infoFile -Encoding utf8
        $selfOkOut = (& $pfScript -Version '0.1.0-rc.2' -Ref 'HEAD' -Repo 'invalid/selftest-no-repo' -Root $pfRoot -CheckOverrides $lockMap -LockId 'abc' -Json 2>&1 | Out-String)
        Assert-That 'preflight: held lock with matching id and -LockId exits 0' ($LASTEXITCODE -eq 0) "exit=$LASTEXITCODE"
        $selfOkGate = ($selfOkOut | ConvertFrom-Json).checks | Where-Object { $_.Name -eq 'Release lock free' } | Select-Object -First 1
        Assert-That 'preflight: held lock with matching id and -LockId is OK' ($selfOkGate.Status -eq 'OK') $selfOkGate.Detail

        $noSwitchOut = (& $pfScript -Version '0.1.0-rc.2' -Ref 'HEAD' -Repo 'invalid/selftest-no-repo' -Root $pfRoot -CheckOverrides $lockMap -Json 2>&1 | Out-String)
        Assert-That 'preflight: held lock without -LockId exits 1' ($LASTEXITCODE -eq 1) "exit=$LASTEXITCODE"
        $noSwitchGate = ($noSwitchOut | ConvertFrom-Json).checks | Where-Object { $_.Name -eq 'Release lock free' } | Select-Object -First 1
        Assert-That 'preflight: held lock without -LockId is FAIL' ($noSwitchGate.Status -eq 'FAIL' -and $noSwitchGate.Detail -match 'local release\.lock is held') $noSwitchGate.Detail

        @{ id = 'other'; requester = 'other'; pid = $PID; stage = 'Build' } | ConvertTo-Json | Set-Content -LiteralPath $infoFile -Encoding utf8
        $otherIdOut = (& $pfScript -Version '0.1.0-rc.2' -Ref 'HEAD' -Repo 'invalid/selftest-no-repo' -Root $pfRoot -CheckOverrides $lockMap -LockId 'abc' -Json 2>&1 | Out-String)
        Assert-That 'preflight: held lock with different id and -LockId exits 1' ($LASTEXITCODE -eq 1) "exit=$LASTEXITCODE"
        $otherIdGate = ($otherIdOut | ConvertFrom-Json).checks | Where-Object { $_.Name -eq 'Release lock free' } | Select-Object -First 1
        Assert-That 'preflight: held lock with different id and -LockId is FAIL' ($otherIdGate.Status -eq 'FAIL' -and $otherIdGate.Detail -match 'local release\.lock is held') $otherIdGate.Detail

        @{ id = 'abc'; requester = 'selftest'; pid = $PID; stage = 'Preflight' } | ConvertTo-Json | Set-Content -LiteralPath $infoFile -Encoding utf8
        $childOut = (& $hostExe -NoProfile -File $pfScript -Version '0.1.0-rc.2' -Ref 'HEAD' -Repo 'invalid/selftest-no-repo' -Root $pfRoot -LockId 'abc' -Json 2>&1 | Out-String)
        $childGate = ($childOut | ConvertFrom-Json).checks | Where-Object { $_.Name -eq 'Release lock free' } | Select-Object -First 1
        Assert-That 'preflight: child process with matching -LockId has Release lock free OK' ($childGate.Status -eq 'OK') $childGate.Detail
    }
    finally {
        if ($lockStream) { $lockStream.Dispose() }
        if ($null -eq $prevDataDir) { Remove-Item Env:UNRAVIS_RELEASE_DATA -ErrorAction SilentlyContinue } else { $env:UNRAVIS_RELEASE_DATA = $prevDataDir }
    }
}
finally { if (Test-Path -LiteralPath $pfRoot) { Remove-Item -LiteralPath $pfRoot -Recurse -Force -ErrorAction SilentlyContinue } }

& (Join-Path $PSScriptRoot 'Test-TreeGreen.ps1')

if ($script:failures.Count -gt 0) {
    Write-Host ''
    Write-Host "Release self-test FAILED: $($script:failures.Count) of $($script:checks) check(s)."
    $script:failures | ForEach-Object { Write-Host "  $_" }
    exit 1
}
Write-Host ''
Write-Host "Release self-test passed ($($script:checks) checks)."
exit 0
