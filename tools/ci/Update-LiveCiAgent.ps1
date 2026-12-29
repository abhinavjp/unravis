# Rebuilds unravis-ci from origin/develop when develop moved, drains the running agent, swaps the binary, restarts it.
# Runs from a scheduled task every 5 minutes. Safe to run by hand. Also starts Docker Desktop when it is not running.
# Installed copy: D:\Projects\unravis-ci-live\auto-redeploy.ps1. A merged change installs itself;
# -Install is only for the first time, or when an installed version cannot run.
# A swap makes the agent take no new work until its running jobs end, so it happens only when the agent's own source changed (BL-1271)
# and waits until no job runs, at most six hours (BL-1370, BL-1661).
param([string]$PlanFrom, [string]$PlanTo, [string]$PlanSrc, [string]$HealthFile, [string]$HealthStarted, [string]$LockFile, [string]$ProbeExe, [string]$ProbeArgs, [int]$ProbeSeconds = 60, [string]$WaitFile, [string]$WaitSince, [string]$GoRoot, [string]$GoCopy, [string]$SelfFrom, [string]$SelfTo, [switch]$Install)
$ErrorActionPreference = 'Stop'

# 'same' when nothing the agent is built from differs between two commits (a test file is not built into it), 'later' when only
# the app's own updater differs, else 'swap'. The agent links that package through the release page and never updates the app
# with it. Both 'later' and 'swap' wait for a moment without jobs. $repo must be checked out at $to.
# Any doubt (no earlier commit, git or go fails) is 'swap', as before.
function Get-AgentPlan($repo, $from, $to) {
  if (-not $from) { return 'swap' }
  Push-Location $repo
  try {
    $root = (Resolve-Path -LiteralPath $repo).Path.TrimEnd('\')
    $dirs = @(& go list -deps -f '{{if .Module}}{{if .Module.Main}}{{.Dir}}{{end}}{{end}}' ./cmd/unravis-ci 2>$null | Where-Object { $_ })
    if ($LASTEXITCODE -ne 0 -or $dirs.Count -eq 0) { return 'swap' }
    $paths = @($dirs | ForEach-Object { $_.Substring($root.Length).TrimStart('\', '/').Replace('\', '/') }) + 'go.mod', 'go.sum'
    $changed = @(& git diff --name-only --no-renames $from $to -- $paths 2>$null)
    if ($LASTEXITCODE -ne 0) { return 'swap' }
    $changed = @($changed | Where-Object { $_ -and $_ -notmatch '_test\.go$' })
    if ($changed.Count -eq 0) { return 'same' }
    if (@($changed | Where-Object { $_ -notmatch '^internal/update/' }).Count -eq 0) { return 'later' }
    return 'swap'
  } catch { return 'swap' } finally { Pop-Location }
}
# 'hung' when the process is up but its heartbeat (written about every 10 s) has been silent for 15 minutes; a process that
# started less than 15 minutes ago is never hung. No heartbeat file, or one that cannot be read, proves nothing: 'ok'.
function Get-AgentHealth($beatFile, [datetime]$startedUtc, [datetime]$nowUtc) {
  $limit = [timespan]::FromMinutes(15)
  if (($nowUtc - $startedUtc) -lt $limit) { return 'ok' }
  try {
    $seen = (Get-Content -LiteralPath $beatFile -Raw | ConvertFrom-Json).lastSeen
    if ($seen -isnot [datetime]) { $seen = [datetimeoffset]::Parse([string]$seen, [cultureinfo]::InvariantCulture).UtcDateTime }
    if (($nowUtc - $seen.ToUniversalTime()) -lt $limit) { return 'ok' }
    return 'hung'
  } catch { return 'ok' }
}
# Whether a swap keeps waiting: the agent has a job, and the change has waited less than six hours. A heartbeat that
# cannot be read does not wait.
function Test-SwapWaits($beatFile, [datetime]$sinceUtc, [datetime]$nowUtc) {
  if (($nowUtc - $sinceUtc).TotalHours -ge 6) { return $false }
  try { return @((Get-Content -LiteralPath $beatFile -Raw | ConvertFrom-Json).jobs | Where-Object { $_ }).Count -gt 0 } catch { return $false }
}
# Held while the pass that wrote it still runs and it is under two hours old. A file with no readable pid (an older pass
# wrote the time) is held by age alone.
function Test-LockHeld($lockFile) {
  if (-not (Test-Path -LiteralPath $lockFile)) { return $false }
  if (((Get-Date) - (Get-Item -LiteralPath $lockFile).LastWriteTime).TotalHours -ge 2) { return $false }
  $holder = 0
  if (-not [int]::TryParse(([string](Get-Content -LiteralPath $lockFile -TotalCount 1 -ErrorAction SilentlyContinue)).Trim(), [ref]$holder)) { return $true }
  return [bool](Get-Process -Id $holder -ErrorAction SilentlyContinue | Where-Object { $_.ProcessName -match '^(powershell|pwsh)$' })
}
# Whether a command exits 0 within the limit. 'docker info' on a stuck engine never returns, and the agent check comes after it.
function Test-Answers($exe, $arguments, [int]$seconds) {
  try {
    $info = New-Object System.Diagnostics.ProcessStartInfo -Property @{ FileName = $exe; Arguments = $arguments; UseShellExecute = $false; CreateNoWindow = $true; RedirectStandardOutput = $true; RedirectStandardError = $true }
    $p = [System.Diagnostics.Process]::Start($info)
    $null = $p.StandardOutput.ReadToEndAsync(); $null = $p.StandardError.ReadToEndAsync()
    if (-not $p.WaitForExit($seconds * 1000)) { $p.Kill(); return $false }
    return $p.ExitCode -eq 0
  } catch { return $false }
}
# Puts back files missing (or left empty) in the Go this agent runs on, from the checksum-verified copy in the module cache. A file
# with content is never replaced. A file cleanup removed the compiler on 29 Dec 2026 and every Go job failed until a person looked.
# Each file arrives under a temporary name and is renamed when it is complete, so a pass killed half way leaves nothing that looks
# whole. It stops after $seconds and goes on in the next pass. Never throws: 'whole', 'restored N', or 'damaged: <why>'.
function Repair-GoTree($root, $copy, $seconds = 60) {
  $clock = [Diagnostics.Stopwatch]::StartNew(); $done = 0
  try {
    $root = [IO.Path]::GetFullPath($root).TrimEnd('\'); $copy = [IO.Path]::GetFullPath($copy).TrimEnd('\')
    if (-not [IO.Directory]::Exists($copy)) { return "damaged: cannot be checked, the verified copy $copy is gone" }
    $have = @{}
    if ([IO.Directory]::Exists($root)) { foreach ($f in ([IO.DirectoryInfo]$root).EnumerateFiles('*', 'AllDirectories')) { $have[$f.FullName.Substring($root.Length)] = $f.Length } }
    # The module cache stores go.mod files as _go.mod
    $gone = @(foreach ($f in ([IO.DirectoryInfo]$copy).EnumerateFiles('*', 'AllDirectories')) {
      $name = $f.FullName.Substring($copy.Length)
      if ($f.Name -ne '_go.mod' -and $f.Length -gt 0 -and -not $have[$name]) { $name }
    })
    if ($gone.Count -eq 0) { return 'whole' }
    $version = { param($d) try { (Get-Content -LiteralPath (Join-Path $d 'VERSION') -TotalCount 1 -ErrorAction Stop).Trim() } catch { '' } }
    $is = & $version $root; $from = & $version $copy
    if (-not $is -or $is -ne $from) { return "damaged: $($gone.Count) files missing, and no copy of the same version ('$is', copy '$from')" }
    foreach ($name in $gone) {
      if ($clock.Elapsed.TotalSeconds -gt $seconds) { return "damaged: restored $done of $($gone.Count) files in $seconds seconds, the next pass goes on" }
      $to = $root + $name; $part = "$to.restoring"
      $null = [IO.Directory]::CreateDirectory([IO.Path]::GetDirectoryName($to))
      $in = [IO.File]::OpenRead($copy + $name)
      try { $out = [IO.File]::Create($part); try { $in.CopyTo($out); $out.Flush($true) } finally { $out.Dispose() } } finally { $in.Dispose() }
      if ([IO.File]::Exists($to)) { [IO.File]::Delete($to) }
      [IO.File]::Move($part, $to); $done++
    }
    return "restored $done"
  } catch { return "damaged: restored $done files, then: $($_.Exception.Message)" }
}
# Installs the merged version of this script for the next pass, so that nobody has to run -Install after a merge. It comes from the
# same develop checkout the agent is built from. A version that does not parse,
# or that could not update itself again, is refused, and the one it replaces is kept.
# Never throws: 'same', 'updated', or 'refused: <why>'.
function Update-Self($from, $to) {
  try {
    if (-not [IO.File]::Exists($from)) { return "refused: $from is not there" }
    $new = [IO.File]::ReadAllText($from)
    if ([IO.File]::Exists($to) -and $new.Replace("`r`n", "`n") -ceq [IO.File]::ReadAllText($to).Replace("`r`n", "`n")) { return 'same' }
    $errors = $null; $null = [Management.Automation.Language.Parser]::ParseFile([IO.Path]::GetFullPath($from), [ref]$null, [ref]$errors)
    if ($errors.Count -or -not $new.Trim()) { return "refused: the new version does not parse: $($errors | Select-Object -First 1)" }
    if (-not $new.Contains('function Update-Self')) { return 'refused: that version cannot update itself' }
    $out = [IO.File]::Create("$to.new"); try { $bytes = [IO.File]::ReadAllBytes($from); $out.Write($bytes, 0, $bytes.Length); $out.Flush($true) } finally { $out.Dispose() }
    if ([IO.File]::Exists($to)) { [IO.File]::Replace("$to.new", $to, "$to.previous") } else { [IO.File]::Move("$to.new", $to) }
    return 'updated'
  } catch { return "refused: $($_.Exception.Message)" }
}
if ($SelfFrom) { Update-Self $SelfFrom $SelfTo; exit 0 }
if ($GoRoot) { Repair-GoTree $GoRoot $GoCopy; exit 0 }
if ($ProbeExe) { if (Test-Answers $ProbeExe $ProbeArgs $ProbeSeconds) { 'answers' } else { 'silent' }; exit 0 }
if ($LockFile) { if (Test-LockHeld $LockFile) { 'held' } else { 'free' }; exit 0 }
if ($HealthFile) { Get-AgentHealth $HealthFile ([datetimeoffset]::Parse($HealthStarted, [cultureinfo]::InvariantCulture).UtcDateTime) ([datetime]::UtcNow); exit 0 }
if ($WaitFile) { if (Test-SwapWaits $WaitFile ([datetimeoffset]::Parse($WaitSince, [cultureinfo]::InvariantCulture).UtcDateTime) ([datetime]::UtcNow)) { 'waits' } else { 'swaps' }; exit 0 }
if ($PlanSrc) { Get-AgentPlan $PlanSrc $PlanFrom $PlanTo; exit 0 }
if ($Install) { Copy-Item $PSCommandPath 'D:\Projects\unravis-ci-live\auto-redeploy.ps1' -Force; 'installed'; exit 0 }

$dir = 'D:\Projects\unravis-ci-live'
$src = "$dir\src"
$agents = Join-Path $env:LOCALAPPDATA 'Unravis\ci\store\agents'
$log = "$dir\auto-redeploy.log"
function Log($m) { "$(Get-Date -Format 'yyyy-MM-dd HH:mm:ss') $m" | Add-Content $log }
# go.mod needs go 1.27.5 and the installed Go is 1.27.4 (no admin to upgrade it): use the verified 1.27.5 tree (its go.exe is byte-identical to
# the checksum-database-verified module-cache toolchain) for the build and for the agent this script starts.
$goBin = 'D:\Scratch\go1.27.5\go\bin'
$lock = "$dir\redeploy.lock"
# The lock names its pass. A pass that was killed leaves the file behind: it must not block restarts for two hours.
if (Test-LockHeld $lock) { exit 0 }
Set-Content $lock "$PID"
try {
  # First and on every pass, so that a refusal (a file held by a virus scanner) is tried again.
  $self = Update-Self "$src\tools\ci\Update-LiveCiAgent.ps1" "$dir\auto-redeploy.ps1"
  if ($self -ne 'same') { Log "this updater: $self" }
  $goState = Repair-GoTree (Split-Path $goBin) (Join-Path $env:USERPROFILE 'go\pkg\mod\golang.org\toolchain@v0.0.1-go1.27.5.windows-amd64')
  if ($goState -ne 'whole') { Log "Go installation: $goState" }
  if ((Test-Path "$goBin\go.exe") -and ((& "$goBin\go.exe" version) -match 'go1\.27\.5')) { $env:Path = "$goBin;$env:Path"; $env:GOTOOLCHAIN = 'local' }
  # Docker Desktop must stay up (Runner Hub and the Linux leg share it)
  if (-not (Test-Answers 'docker' 'info' $ProbeSeconds) -and -not (Get-Process 'Docker Desktop' -ErrorAction SilentlyContinue)) {
    Log 'Docker Desktop not running: starting it'
    # hidden-windows: allow Docker Desktop is a windowed app, not a console
    Start-Process 'C:\Program Files\Docker\Docker\Docker Desktop.exe'
  }
  git -C $src fetch -q origin develop
  $sha = (git -C $src rev-parse origin/develop).Trim()
  $shaFile = "$dir\deployed.sha"
  $deployed = if (Test-Path $shaFile) { (Get-Content $shaFile -Raw).Trim() } else { '' }
  $agentProc = Get-Process unravis-ci -ErrorAction SilentlyContinue | Where-Object { $_.Path -eq "$dir\unravis-ci.exe" -and (Get-CimInstance Win32_Process -Filter "ProcessId=$($_.Id)").CommandLine -match ' serve' } | Select-Object -First 1
  # A process that is up but no longer beating is not doing CI: stop it (its own process only) so that it is started again below.
  # Seen twice, 5 minutes apart, so that a PC just back from sleep has time to beat.
  $suspect = "$dir\hung.suspect"
  if ($agentProc -and (Get-AgentHealth (Join-Path $agents 'local.json') $agentProc.StartTime.ToUniversalTime() ([datetime]::UtcNow)) -eq 'hung') {
    if (Test-Path $suspect) {
      Log "agent $($agentProc.Id) has not beaten for 15 minutes: stopping it"
      Stop-Process -Id $agentProc.Id -Force
      Wait-Process -Id $agentProc.Id -Timeout 30 -ErrorAction SilentlyContinue
      $agentProc = $null
      Remove-Item $suspect -ErrorAction SilentlyContinue
    } else { Set-Content $suspect ([datetime]::UtcNow.ToString('o')) }
  } else { Remove-Item $suspect -ErrorAction SilentlyContinue }
  if ($sha -eq $deployed -and $agentProc) { exit 0 }
  if ($sha -ne $deployed) {
    git -C $src checkout -q --detach $sha
    if ($LASTEXITCODE -ne 0) { throw "could not check out $sha" }
    $plan = if ($agentProc) { Get-AgentPlan $src $deployed $sha } else { 'swap' }
    $laterFile = "$dir\swap-later.since"
    if ($plan -eq 'same') {
      Remove-Item $laterFile -ErrorAction SilentlyContinue
      Set-Content $shaFile $sha
      Log "develop moved $deployed -> ${sha}: agent source unchanged, kept running"
      exit 0
    }
    # A CI run outlasts the drain below, and a draining agent takes nothing new: so never drain while it has a job (BL-1661).
    if ($agentProc) {
      if (-not (Test-Path $laterFile)) {
        Set-Content $laterFile ([datetime]::UtcNow.ToString('o'))
        $why = if ($plan -eq 'later') { "only the app's updater changed" } else { 'the agent changed' }
        Log "develop moved $deployed -> ${sha}: $why, the swap waits until no job runs"
      }
      if (Test-SwapWaits (Join-Path $agents 'local.json') (Get-Item $laterFile).LastWriteTimeUtc ([datetime]::UtcNow)) { exit 0 }
    }
    Log "develop moved $deployed -> ${sha}: building"
    New-Item -ItemType Directory -Force "$dir\new" | Out-Null
    Push-Location $src
    try { & go build -o "$dir\new\unravis-ci.exe" ./cmd/unravis-ci; if ($LASTEXITCODE -ne 0) { throw 'go build failed' } } finally { Pop-Location }
    if ($agentProc) {
      Set-Content (Join-Path $agents 'local.drain') 'swap'
      $t = 0
      while ((Get-Process -Id $agentProc.Id -ErrorAction SilentlyContinue) -and $t -lt 1080) { Start-Sleep -Seconds 5; $t++ }
      if (Get-Process -Id $agentProc.Id -ErrorAction SilentlyContinue) {
        Remove-Item (Join-Path $agents 'local.drain') -ErrorAction SilentlyContinue
        throw 'agent did not drain in 90 minutes; kept the old one, will retry'
      }
    }
    Copy-Item "$dir\unravis-ci.exe" "$dir\unravis-ci-prev.exe" -Force
    Copy-Item "$dir\new\unravis-ci.exe" "$dir\unravis-ci.exe" -Force
    Remove-Item (Join-Path $agents 'local.drain') -ErrorAction SilentlyContinue
    Remove-Item $laterFile -ErrorAction SilentlyContinue # only now: a build or drain that failed must not start a new wait
    Set-Content $shaFile $sha
  }
  Remove-Item (Join-Path $agents 'local.drain') -ErrorAction SilentlyContinue
  # A start overwrites the logs; keep the last run's, or why it stopped is lost.
  foreach ($f in 'serve.log', 'serve.err.log') { if (Test-Path "$dir\$f") { Copy-Item "$dir\$f" "$dir\$f.prev" -Force -ErrorAction SilentlyContinue } }
  Start-Process -FilePath "$dir\unravis-ci.exe" -ArgumentList 'serve','--repo','abhinavjp/unravis' -WorkingDirectory $dir -WindowStyle Hidden -RedirectStandardOutput "$dir\serve.log" -RedirectStandardError "$dir\serve.err.log"
  Log "agent started on $sha"
} catch { Log "ERROR: $_" } finally { Remove-Item $lock -ErrorAction SilentlyContinue }
