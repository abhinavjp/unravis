# Failure tests for StorageGuard.ps1, on throwaway folders with fake drive sizes. Run: pwsh tools/maint/Test-StorageGuard.ps1
$ErrorActionPreference = 'Stop'
$guard = Join-Path $PSScriptRoot 'StorageGuard.ps1'
$root = Join-Path ([IO.Path]::GetTempPath()) ('sg-test-' + [guid]::NewGuid().ToString('N'))
$script:failed = 0

function Check([string]$Name, [bool]$Pass) { if ($Pass) { "ok   $Name" } else { "FAIL $Name"; $script:failed++ } }
function New-File([string]$Path, [int]$AgeHours, [int]$Size = 1000) {
    New-Item -ItemType Directory -Force -Path (Split-Path $Path) | Out-Null
    [IO.File]::WriteAllBytes($Path, [byte[]]::new($Size))
    (Get-Item -LiteralPath $Path).LastWriteTimeUtc = [DateTime]::UtcNow.AddHours(-$AgeHours)
    (Get-Item -LiteralPath $Path).CreationTimeUtc = [DateTime]::UtcNow.AddHours(-$AgeHours)
}
# total 500 GB on both drives; free in GB
function New-Run([string]$Run, [int]$AgeHours, [string]$Gate = 'g', [string]$Verdict = 'matches') {
    New-Item -ItemType Directory -Force -Path "$Run\shots" | Out-Null
    Set-Content "$Run\report.json" "{ `"gate`": `"$Gate`", `"protoSha256`": `"x`", `"incomplete`": false, `"summary`": { `"states`": 1, `"tooling-error`": 0 } }"
    Set-Content "$Run\verdicts.json" "{ `"a|dark`": { `"verdict`": `"$Verdict`" } }"
    New-File "$Run\shots\p.png" $AgeHours
    foreach ($n in 'report.json', 'verdicts.json') { $i = Get-Item "$Run\$n"; $i.CreationTimeUtc = $i.LastWriteTimeUtc = [DateTime]::UtcNow.AddHours(-$AgeHours) }
}
# Pretend the last cleanup was 40 minutes ago, past the back-off.
function Skip-Backoff([string]$Case) {
    $file = "$root\$Case\state\storage-state.json"
    $j = Get-Content $file -Raw | ConvertFrom-Json
    $j.cleanup.endedAt = [DateTime]::UtcNow.AddMinutes(-40).ToString('o')
    $j | ConvertTo-Json -Depth 6 | Set-Content $file
}
function Invoke-Guard([string]$Case, [int]$FreeC = 200, [int]$FreeD = 200, [string[]]$Extra = @(), [int]$OutputAge = 0) {
    $drives = @{ C = @{ free = $FreeC * 1GB; total = 500GB }; D = @{ free = $FreeD * 1GB; total = 500GB } } | ConvertTo-Json -Compress
    & pwsh -NoProfile -File $guard -StateDir "$root\$Case\state" -ScratchRoot "$root\$Case\scratch" -GoCacheDirs "$root\$Case\go" -FakeDrives $drives -GoCacheLimit 1500 -NoTasks -OutputAgeDays $OutputAge @Extra | Out-Null
    Get-Content "$root\$Case\state\storage-state.json" -Raw | ConvertFrom-Json
}

try {
    # Old output (BL-1650): age is judged on the whole folder, reports and protected folders stay.
    $o = "$root\out\scratch"
    foreach ($n in 'old\run', 'live\run', 'kept\run', 'used\run') { foreach ($f in 'a.png', 'a.log', 'notes.txt', 'unravis-demo.exe', 'other.exe', 'clip.mp4') { New-File "$o\$n\$f" 200 } }
    New-File "$o\live\run\new.json" 1
    New-File "$o\repo\run\tracked.png" 200
    New-File "$o\resumed\shots\a.png" 200
    foreach ($f in 'gotool\go\bin\go.exe', 'gotool\go\doc\a.png', 'deps\run\node_modules\x\a.png', 'deps\run\cache\mod\x\a.png') { New-File "$o\$f" 200 }
    New-File "$o\resumed\journal.jsonl" 1
    New-File "$o\base\shots\a.png" 200
    New-File "$o\copied\run\a.png" 200
    (Get-Item "$o\copied\run\a.png").CreationTimeUtc = [DateTime]::UtcNow
    git -C "$o\repo" init -q; git -C "$o\repo" add -A; git -C "$o\repo" -c user.name=t -c user.email=t@t commit -qm t
    New-Item -ItemType Directory -Force "$root\out\state" | Out-Null
    foreach ($f in 'gate\run\shots\a.png', 'gate\run\report.json', 'snap\one\logs\01-server.log', 'snap\one\bb-20261201-10.ndjson', 'case\logs\a.log', 'case\case.db', 'inside\run\shots\a.png', 'inside\run\notes\n.txt') { New-File "$o\$f" 200 }
    Set-Content "$root\out\state\storage-keep.txt" "$o\kept", "$o\inside\run\notes"
    foreach ($f in 'multi\logs\server.log', 'multi\cases\c1\case.db', 'export\logs\a.log', 'export\demo.unravis-case', 'denied\logs\a.log', 'denied\locked\x.txt', 'bash\run\a.png') { New-File "$o\$f" 200 }
    $acl = "$o\denied\locked"; icacls $acl /deny "$($env:USERNAME):(RD)" | Out-Null
    $null = Invoke-Guard out -OutputAge 7 -Extra '-RunningLines', "tool.exe --baseline $o\used\run --cache `"$o\base`" --out x; node s.mjs $('/' + $o.Substring(0,1).ToLower() + $o.Substring(2).Replace('\','/'))/bash"
    Check 'old pictures, logs and own builds removed' (-not (Test-Path "$o\old\run\a.png") -and -not (Test-Path "$o\old\run\a.log") -and -not (Test-Path "$o\old\run\unravis-demo.exe"))
    Check 'a gate run keeps its pictures for the gate rules' (Test-Path "$o\gate\run\shots\a.png")
    Check 'logs beside a recording or saved case stay' ((Test-Path "$o\snap\one\logs\01-server.log") -and (Test-Path "$o\case\logs\a.log"))
    Check 'a kept folder inside a run protects the run' (Test-Path "$o\inside\run\shots\a.png")
    Check 'notes, tools and recordings stay' ((Test-Path "$o\old\run\notes.txt") -and (Test-Path "$o\old\run\other.exe") -and (Test-Path "$o\old\run\clip.mp4"))
    Check 'a folder with one new file keeps everything' (Test-Path "$o\live\run\a.png")
    Check 'keep-listed old output stays' (Test-Path "$o\kept\run\a.png")
    Check 'a folder a process names stays' (Test-Path "$o\used\run\a.png")
    Check 'a resumed run keeps its older pictures' (Test-Path "$o\resumed\shots\a.png")
    Check 'a folder inside one a process names stays' (Test-Path "$o\base\shots\a.png")
    Check 'a fresh copy of an old picture stays' (Test-Path "$o\copied\run\a.png")
    Check 'an installed Go stays whole' (Test-Path "$o\gotool\go\doc\a.png")
    Check 'dependency trees stay' ((Test-Path "$o\deps\run\node_modules\x\a.png") -and (Test-Path "$o\deps\run\cache\mod\x\a.png"))
    Check 'tracked old output stays' (Test-Path "$o\repo\run\tracked.png")
    icacls $acl /remove:d $env:USERNAME | Out-Null
    Check 'a case anywhere in a run folder keeps all of it' ((Test-Path "$o\multi\logs\server.log") -and (Test-Path "$o\export\logs\a.log"))
    Check 'an unreadable folder keeps the run' (Test-Path "$o\denied\logs\a.log")
    Check 'a Git Bash path counts as in use' (Test-Path "$o\bash\run\a.png")
    Remove-Item "$root\out\state\storage-keep.txt"; New-File "$o\nokeep\run\a.png" 200; Skip-Backoff out
    $null = Invoke-Guard out -OutputAge 7 -Extra '-RunningLines', 'x'
    Check 'no keep list, no output removal' (Test-Path "$o\nokeep\run\a.png")

    # A run's own Go build cache goes once idle for a day; anything in use, kept, or only looking like one stays.
    $g = "$root\gocaches\scratch"
    $entry = ('ab' * 32) + '-a'
    $marker = '# This directory holds cached build artifacts from the Go build system.'
    foreach ($n in 'idle', 'warm', 'used', 'kept', 'plain') {
        New-File "$g\$n\cache\trim.txt" 200; New-File "$g\$n\cache\ab\$entry" 200; New-File "$g\$n\cache\notes.txt" 200
        Set-Content "$g\$n\cache\README" $(if ($n -eq 'plain') { 'mine' } else { $marker })
    }
    New-File "$g\warm\cache\cd\$entry" 1
    # Where real runs put them: deep, in an ignored folder of a checkout.
    $deep = "$g\checkout\.dev\toolchains\cache\build"
    New-File "$deep\trim.txt" 200; New-File "$deep\ab\$entry" 200; Set-Content "$deep\README" $marker
    Set-Content "$g\checkout\.gitignore" '.dev/'; git -C "$g\checkout" init -q; git -C "$g\checkout" add -A; git -C "$g\checkout" -c user.name=t -c user.email=t@t commit -qm t
    New-File "$g\idle\cache\repo\.git\objects\ab\$entry" 200
    New-File "$g\copied\cache\trim.txt" 200; New-File "$g\copied\cache\ab\$entry" 200; Set-Content "$g\copied\cache\README" $marker
    (Get-Item -LiteralPath "$g\copied\cache\ab\$entry").CreationTimeUtc = [DateTime]::UtcNow
    New-Item -ItemType Directory -Force "$root\gocaches\state" | Out-Null
    Set-Content "$root\gocaches\state\storage-keep.txt" "$g\kept"
    $null = Invoke-Guard gocaches -Extra '-RunningLines', "go test $g\used\x"
    Check 'a two-hex folder deeper in a cache stays' (Test-Path "$g\idle\cache\repo\.git\objects\ab\$entry")
    Check 'a freshly copied Go cache stays' (Test-Path "$g\copied\cache\ab\$entry")
    Check 'an idle scratch Go cache loses its entries' (-not (Test-Path "$g\idle\cache\ab\$entry"))
    Check 'an idle cache deep in a checkout''s ignored folder loses its entries' (-not (Test-Path "$deep\ab\$entry"))
    Check 'other files beside the entries stay' (Test-Path "$g\idle\cache\notes.txt")
    Check 'a Go cache used in the last day stays' (Test-Path "$g\warm\cache\ab\$entry")
    Check 'a Go cache a process names stays' (Test-Path "$g\used\cache\ab\$entry")
    Check 'a keep-listed Go cache stays' (Test-Path "$g\kept\cache\ab\$entry")
    Check 'a folder without the Go marker stays' (Test-Path "$g\plain\cache\ab\$entry")

    # A project's temporary folder: only entries with nothing new for two days, no evidence, not kept or named.
    $w = "$root\ptmp\work"
    foreach ($f in 'p\tmp\old\a\x.bin', 'p\tmp\old.txt', 'p\tmp\fresh\x.bin', 'p\tmp\mixed\x.bin', 'p\tmp\case\case.db', 'p\tmp\case\x.bin', 'p\tmp\used\x.bin', 'p\tmp\kept\x.bin', 'p\tmp\repo\x.bin', 'p\evidence\x.bin', 'p\tmp\crash\crashes\a.dmp', 'p\tmp\bb-1\data.ndjson', 'p\tmp\b.unravis-case\x.bin', 'p\tmp\bundle\b.zip', 'p\tmp\sql\case.db-wal', 'p\tmp\rep\report.json.gz', 'q\tmp\old\x.bin') { New-File "$w\$f" 200 }
    New-File "$w\p\tmp\mixed\new.bin" 1
    New-File "$w\p\tmp\fresh\x.bin" 1
    git -C "$w\p\tmp\repo" init -q
    foreach ($d in Get-ChildItem "$w\p\tmp" -Recurse -Directory -Force) { $d.CreationTimeUtc = $d.LastWriteTimeUtc = [DateTime]::UtcNow.AddHours(-200) }
    foreach ($d in Get-ChildItem "$w\p\tmp" -Directory) { $d.CreationTimeUtc = $d.LastWriteTimeUtc = [DateTime]::UtcNow.AddHours(-200) }
    New-Item -ItemType Directory -Force "$root\ptmp\state" | Out-Null
    Set-Content "$root\ptmp\state\storage-keep.txt" "$w\p\tmp\kept"
    @{ root = $w } | ConvertTo-Json | Set-Content "$root\ptmp\state\storage-policy.json"
    $null = Invoke-Guard ptmp -Extra '-RunningLines', "go test $w\p\tmp\used\x", "app --data $w\q\tmp"
    Check 'an idle temporary folder and file go' (-not (Test-Path "$w\p\tmp\old") -and -not (Test-Path "$w\p\tmp\old.txt"))
    Check 'anything with a new file stays whole' ((Test-Path "$w\p\tmp\mixed\x.bin") -and (Test-Path "$w\p\tmp\fresh\x.bin"))
    Check 'a saved case, a repository, a kept and a named folder stay' ((Test-Path "$w\p\tmp\case\x.bin") -and (Test-Path "$w\p\tmp\repo\x.bin") -and (Test-Path "$w\p\tmp\kept\x.bin") -and (Test-Path "$w\p\tmp\used\x.bin"))
    Check 'dumps, bundles, databases and evidence-named folders stay' (-not ('crash\crashes\a.dmp', 'bb-1\data.ndjson', 'b.unravis-case\x.bin', 'bundle\b.zip', 'sql\case.db-wal' | Where-Object { -not (Test-Path "$w\p\tmp\$_") }))
    Check 'a process given the tmp folder keeps it' (Test-Path "$w\q\tmp\old\x.bin")
    Check 'the tmp folder and other kinds stay' ((Test-Path "$w\p\tmp") -and (Test-Path "$w\p\evidence\x.bin"))

    $s = "$root\clean\scratch"
    New-Run "$s\done" 80
    New-File "$s\done\delta\d.png" 80
    New-File "$s\done\delta\d.json" 80
    New-File "$s\unreviewed\delta\d.png" 100
    New-Run "$s\unreviewed-old" 200 -Verdict ''
    New-Run "$s\unreviewed" 100 -Verdict ''
    New-Run "$s\recent" 30
    New-Run "$s\in-use" 200
    New-Run "$s\copied" 200
    (Get-Item "$s\copied\shots\p.png").CreationTimeUtc = [DateTime]::UtcNow
    New-Run "$s\kept" 200
    New-Run "$s\kept-inside" 200
    New-Run "$s\latest-of-other-gate" 200 -Gate other
    New-Run "$s\live" 100
    New-File "$s\live\journal.jsonl" 1          # still being written, even though the folders look old
    New-File "$s\notarun\shots\keep.png" 500
    New-Run "$s\repo\tracked" 80
    git -C "$s\repo" init -q; git -C "$s\repo" add -A; git -C "$s\repo" -c user.name=t -c user.email=t@t commit -qm t
    New-Run "$s\repo\uncommitted" 80
    Set-Content "$s\repo\.gitignore" 'out/'
    New-Run "$s\repo\out" 80
    New-Run "$s\newest" 1
    New-Run "$s\full" 100 -Gate part
    Set-Content "$s\full\verdicts.json" '{ "a|dark": { "verdict": "matches" }, "b|dark": { "verdict": "matches" } }'
    (Get-Item "$s\full\verdicts.json").CreationTimeUtc = (Get-Item "$s\full\verdicts.json").LastWriteTimeUtc = [DateTime]::UtcNow.AddHours(-100)
    New-Run "$s\one-screen-rerun" 1 -Gate part
    New-Item -ItemType Directory -Force "$root\clean\state" | Out-Null
    Set-Content "$root\clean\state\storage-keep.txt" "$s\kept", "$s\kept-inside\shots"
    New-File "$root\clean\go\ab\old-a" 48
    New-File "$root\clean\go\cd\old-b" 48
    New-File "$root\clean\go\ef\fresh" 0
    New-Run "$s\solo" 100 -Gate alone
    New-Run "$s\failed-old" 100 -Gate broken
    New-Run "$s\failed-new" 1 -Gate broken
    (Get-Content "$s\failed-new\report.json") -replace '"tooling-error": 0', '"tooling-error": 1' | Set-Content "$s\failed-new\report.json"
    New-Run "$s\parent\inside" 200
    New-Run "$s\other-tool" 200
    Set-Content "$s\other-tool\report.json" '{ "gate": "owner-approved" }'
    (Get-Item "$s\other-tool\report.json").CreationTimeUtc = (Get-Item "$s\other-tool\report.json").LastWriteTimeUtc = [DateTime]::UtcNow.AddHours(-200)
    $state = Invoke-Guard clean -FreeD 60 -Extra '-RunningLines', "node gate.mjs --run $s\in-use --root $s\parent --x"   # D critical (floor 50), C fine
    Check 'D-only pressure is detected' ($state.drives.D.level -eq 'critical' -and $state.drives.C.level -eq 'ok')
    Check 'heavy work is held' ($state.admitHeavy -eq $false)
    Check 'replaced, reviewed, idle run loses its pictures' (-not (Test-Path "$s\done\shots\p.png"))
    Check 'reports kept' (Test-Path "$s\done\report.json")
    Check 'its difference pictures go too, their data stays' (-not (Test-Path "$s\done\delta\d.png") -and (Test-Path "$s\done\delta\d.json"))
    Check 'a replaced run goes after 3 days, reviewed or not' (-not (Test-Path "$s\unreviewed\shots\p.png") -and -not (Test-Path "$s\unreviewed\delta\d.png"))
    Check 'any run goes after 7 days' (-not (Test-Path "$s\unreviewed-old\shots\p.png") -and -not (Test-Path "$s\latest-of-other-gate\shots\p.png"))
    Check 'a run with no replacement stays before 7 days' (Test-Path "$s\solo\shots\p.png")
    Check 'a newer run that failed to capture replaces nothing' (Test-Path "$s\failed-old\shots\p.png")
    Check 'a run under a folder a process names stays' (Test-Path "$s\parent\inside\shots\p.png")
    Check 'a gate folder of another tool stays' (Test-Path "$s\other-tool\shots\p.png")
    New-Run "$root\nokeep\scratch\old" 200
    $null = Invoke-Guard nokeep -FreeD 60
    Check 'without a keep list no run loses pictures' (Test-Path "$root\nokeep\scratch\old\shots\p.png")
    Check 'a run a process names and a freshly copied run stay' ((Test-Path "$s\in-use\shots\p.png") -and (Test-Path "$s\copied\shots\p.png"))
    Check 'a re-run of one screen does not replace a full run' (Test-Path "$s\full\shots\p.png")
    Check 'recent run kept even when critical' (Test-Path "$s\recent\shots\p.png")
    Check 'run on the keep list untouched' (Test-Path "$s\kept\shots\p.png")
    Check 'run with a kept folder inside untouched' (Test-Path "$s\kept-inside\shots\p.png")
    Check 'active run untouched (newest file rule)' (Test-Path "$s\live\shots\p.png")
    Check 'folder that is not a gate run untouched' (Test-Path "$s\notarun\shots\keep.png")
    Check 'git-tracked screenshot untouched' (Test-Path "$s\repo\tracked\shots\p.png")
    Check 'uncommitted screenshot in a checkout untouched' (Test-Path "$s\repo\uncommitted\shots\p.png")
    Check 'git-ignored screenshot in a checkout removed' (-not (Test-Path "$s\repo\out\shots\p.png"))
    Check 'old build cache trimmed during builds' (-not (Test-Path "$root\clean\go\ab\old-a") -or -not (Test-Path "$root\clean\go\cd\old-b"))
    Check 'build cache entry in use kept' (Test-Path "$root\clean\go\ef\fresh")
    Check 'reclaimed bytes reported' ($state.cleanup.reclaimedBytes -ge 2000 -and $state.cleanup.freedBytes.D -ge 0)

    $state = Invoke-Guard clean -FreeD 68         # just above critical (65): still held by hysteresis
    Check 'held until 5 GB of margin' ($state.drives.D.level -eq 'warn' -and $state.admitHeavy -eq $false)
    $state = Invoke-Guard clean -FreeD 200
    Check 'resumes when space is back' ($state.admitHeavy -eq $true -and $state.drives.D.level -eq 'ok')

    $state = Invoke-Guard empty -FreeD 60
    Check 'cleanup that frees nothing under pressure is ineffective' ($state.cleanup.result -eq 'ineffective' -and $state.cleanup.ineffectiveRuns -eq 1)
    $state = Invoke-Guard empty -FreeD 60
    Check 'no rescan straight after a cleanup that found nothing' ($state.cleanup.ineffectiveRuns -eq 1)
    Skip-Backoff empty
    $state = Invoke-Guard empty -FreeD 60
    Check 'ineffective runs are counted' ($state.cleanup.ineffectiveRuns -eq 2)

    $drives = @{ C = @{ free = 200GB; total = 500GB }; D = @{ free = 58GB; freeAfter = 62GB; total = 500GB } } | ConvertTo-Json -Compress
    & pwsh -NoProfile -File $guard -StateDir "$root\trimmed\state" -ScratchRoot "$root\trimmed\scratch" -GoCacheDirs "$root\trimmed\go" -FakeDrives $drives -GoCacheLimit 1500 -NoTasks | Out-Null
    $state = Get-Content "$root\trimmed\state\storage-state.json" -Raw | ConvertFrom-Json
    Check 'space others freed under pressure is not ineffective' ($state.cleanup.result -eq 'none' -and $state.cleanup.ineffectiveRuns -eq 0)

    # The Docker build cache, against a stand-in for the docker command that records what it was asked.
    Set-Content "$root\docker.ps1" @'
Add-Content "$PSScriptRoot\docker.log" ($args -join ' ')
if ($args[0] -eq 'images') { 'localci-linux:t' }
if ($args[0] -eq 'run') { if (Test-Path "$PSScriptRoot\docker.fail") { [Console]::Error.WriteLine('boom'); exit 1 }; '3000 1000' }
'@
    Set-Content "$root\owner.mjs" 'import fs from "node:fs"; import path from "node:path"; process.exit(fs.existsSync(path.join(import.meta.dirname, "owner.other")) ? 1 : 0)'
    $dockerArgs = '-Docker', "$root\docker.ps1", '-DockerOwnerScript', "$root\owner.mjs"
    Set-Content "$root\owner.other" 1
    $state = Invoke-Guard docker -FreeD 60 -Extra $dockerArgs
    Check 'a Docker that is not this account''s gets no call' ($state.cleanup.dockerCacheError -like '*Docker not used*' -and -not (Test-Path "$root\docker.log"))
    Remove-Item "$root\owner.other"
    Skip-Backoff docker
    $state = Invoke-Guard docker -FreeD 60 -Extra $dockerArgs
    $asked = Get-Content "$root\docker.log" -Raw
    Check 'docker build cache trimmed and reported apart from drive space' ($state.cleanup.dockerCacheFreedBytes -eq 2000KB -and $state.cleanup.reclaimedBytes -eq 0 -and $state.cleanup.result -eq 'ineffective')
    Check 'docker trim downloads nothing, has no network and keeps recent entries' ($asked -match '--pull never' -and $asked -match '--network none' -and $asked -match 'localci-gocache:/c' -and $asked -match 'for h in 96 48 24;')
    Check 'docker trim removes only old entries below the top folder, down to the limit, as the test user' ($asked.Contains('find /c -mindepth 2 -type f -mmin +$((h*60)) -delete') -and $asked.Contains('[ $(k) -gt 1 ] || break') -and $asked -match '--user 1001:1001')
    Set-Content "$root\docker.fail" 1
    Skip-Backoff docker
    $state = Invoke-Guard docker -FreeD 60 -Extra $dockerArgs
    Check 'docker trim failure is reported' ($state.cleanup.dockerCacheError -like '*boom*' -and $state.cleanup.result -eq 'ineffective')

    $s = "$root\locked\scratch"
    New-Item -ItemType Directory -Force "$root\locked\state" | Out-Null; Set-Content "$root\locked\state\storage-keep.txt" "# none"
    New-Run "$s\g" 100
    New-Run "$s\n" 1
    Rename-Item "$s\g\shots\p.png" locked.png
    $lock = [IO.File]::Open("$s\g\shots\locked.png", 'Open', 'Read', 'None')
    try { $state = Invoke-Guard locked } finally { $lock.Dispose() }
    Check 'locked file is reported as failed, run completes' ($state.cleanup.result -eq 'failed' -and [bool]$state.cleanup.error)
    $state = Invoke-Guard locked
    Check 'failed cleanup is retried at once and recovers' ($state.cleanup.result -eq 'ok' -and -not (Test-Path "$s\g\shots\locked.png"))

    # Session scratchpads: pictures of finished, idle runs go; everything doubtful stays.
    $pads = "$root\pads\claude"; $sp = "$pads\s\123\scratchpad"
    New-Run "$sp\done" 30
    New-File "$sp\done\delta\d.png" 30
    New-File "$sp\done\sheets\c.png" 30
    New-Run "$sp\fresh" 2
    New-Run "$sp\reviewing" 30
    New-File "$sp\reviewing\notes.json" 1
    New-Run "$sp\kept" 30
    New-File "$sp\bare\shots\p.png" 300
    New-Run "$sp\repo\tracked" 30
    git -C "$sp\repo" init -q; git -C "$sp\repo" add -A; git -C "$sp\repo" -c user.name=t -c user.email=t@t commit -qm t
    New-Item -ItemType Directory -Force "$root\pads\state" | Out-Null
    Set-Content "$root\pads\state\storage-keep.txt" ('"' + ("$sp\kept" -replace '\\', '/') + '"')
    $null = Invoke-Guard pads -FreeD 60 -Extra '-ClaudeScratch', $pads
    Check 'scratchpad: old finished run loses shots and delta' (-not (Test-Path "$sp\done\shots\p.png") -and -not (Test-Path "$sp\done\delta\d.png"))
    Check 'scratchpad: report, verdicts and contact sheets stay' ((Test-Path "$sp\done\report.json") -and (Test-Path "$sp\done\verdicts.json") -and (Test-Path "$sp\done\sheets\c.png"))
    Check 'scratchpad: recent, still-reviewed, kept, report-less and tracked runs stay' (@('fresh', 'reviewing', 'kept', 'bare', 'repo\tracked' | Where-Object { -not (Test-Path "$sp\$_\shots\p.png") }).Count -eq 0)

    $s = "$root\slow\scratch"
    New-Run "$s\g" 100
    New-Run "$s\n" 1
    $state = Invoke-Guard slow -FreeD 60 -Extra '-BudgetSeconds', '0'
    Check 'overrunning cleanup still writes readings and deletes nothing unproven' ($state.drives.D.level -eq 'critical' -and (Test-Path "$s\g\shots\p.png"))
    $state = Invoke-Guard cut -FreeD 60 -Extra '-BudgetSeconds', '0', '-ClaudeScratch', "$root\pads\claude"
    Check 'a step cut off by the time budget is recorded' ($state.cleanup.cutOff -like 'scratchpads*')
    $written = (Get-Item "$root\slow\state\storage-state.json").LastWriteTimeUtc
    $null = Invoke-Guard slow -FreeD 60 -Extra '-DryRun'
    Check 'dry run deletes nothing and writes no state' ((Test-Path "$s\g\shots\p.png") -and (Get-Item "$root\slow\state\storage-state.json").LastWriteTimeUtc -eq $written)

    $s = "$root\keep\scratch"
    New-Run "$s\g" 100
    New-Run "$s\n" 1
    New-Item -ItemType Directory -Force "$root\keep\state" | Out-Null
    Set-Content "$root\keep\state\storage-keep.txt" 'relative\path'
    $state = Invoke-Guard keep -FreeD 60
    Check 'unreadable keep list removes no screenshots and says so' ((Test-Path "$s\g\shots\p.png") -and $state.cleanup.result -eq 'failed')
    Set-Content "$root\keep\state\storage-keep.txt" ('"' + ("$s\g" -replace '\\', '/') + '"')
    $null = Invoke-Guard keep -FreeD 60
    Check 'quoted forward-slash keep line protects' (Test-Path "$s\g\shots\p.png")

    Set-Content "$root\locked\state\storage-state.json" '{ broken'
    $state = Invoke-Guard locked
    Check 'corrupt state file is replaced' ($state.schema -eq 1)

    $old = [DateTime]::UtcNow.AddHours(-1).ToString('o')
    Set-Content "$root\locked\state\storage-history.csv" "$old,D,$(100GB)"
    $state = Invoke-Guard locked -FreeD 80
    Check 'forecast: 20 GB/h toward the floor is critical' ($state.drives.D.gbPerHour -gt 19 -and $state.drives.D.hoursToFloor -lt 2 -and $state.admitHeavy -eq $false)

    # A fall of the last minutes, too short for the long rate: warn (cleanup starts early), work is not held.
    New-Item -ItemType Directory -Force "$root\burst\state" | Out-Null
    Set-Content "$root\burst\state\storage-history.csv" "$([DateTime]::UtcNow.AddMinutes(-10).ToString('o')),C,$(23GB)"
    $state = Invoke-Guard burst -FreeC 20
    Check 'burst: a fast fall of 10 minutes is warn, not a hold' ($null -eq $state.drives.C.gbPerHour -and $state.drives.C.burstGbPerHour -gt 15 -and $state.drives.C.level -eq 'warn' -and $state.admitHeavy -eq $true)

    # A run killed midway leaves the named lock abandoned; the next run must still work.
    $holder = Start-Process pwsh -PassThru -WindowStyle Hidden -ArgumentList '-NoProfile', '-Command', "`$m=[Threading.Mutex]::new(`$false,'Global\UnravisStorageGuard-test'); [void]`$m.WaitOne(); Set-Content '$root\held' 1; Start-Sleep 60"
    while (-not (Test-Path "$root\held")) { Start-Sleep -Milliseconds 100 }
    $stamp = (Get-Item "$root\locked\state\storage-state.json").LastWriteTimeUtc
    $null = Invoke-Guard locked
    Check 'second run does not overlap a running one (state goes stale)' ((Get-Item "$root\locked\state\storage-state.json").LastWriteTimeUtc -eq $stamp)
    Stop-Process -Id $holder.Id -Force; $holder.WaitForExit()
    $state = Invoke-Guard locked
    Check 'recovers after a killed run' (([DateTime]$state.ts).ToUniversalTime() -gt $stamp)
} finally {
    Remove-Item -LiteralPath $root -Recurse -Force -ErrorAction SilentlyContinue
}
if ($script:failed) { "$($script:failed) failed"; exit 1 }
'all passed'
