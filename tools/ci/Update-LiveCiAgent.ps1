# Rebuilds unravis-ci from origin/develop when develop moved, drains the running agent, swaps the binary, restarts it.
# Runs from a scheduled task every 5 minutes. Safe to run by hand. Also starts Docker Desktop when it is not running.
# Installed copy: D:\Projects\unravis-ci-live\auto-redeploy.ps1. Change this file, then run it with -Install.
# A swap makes the agent take no new work until its running jobs end, so it happens only when the agent's own source changed (BL-1271).
param([string]$PlanFrom, [string]$PlanTo, [string]$PlanSrc, [switch]$Install)
$ErrorActionPreference = 'Stop'

# 'same' when nothing the agent is built from differs between two commits, else 'swap'. $repo must be checked out at $to.
# Any doubt (no earlier commit, git or go fails) is 'swap', as before.
function Get-AgentPlan($repo, $from, $to) {
  if (-not $from) { return 'swap' }
  Push-Location $repo
  try {
    $root = (Resolve-Path -LiteralPath $repo).Path.TrimEnd('\')
    $dirs = @(& go list -deps -f '{{if .Module}}{{if .Module.Main}}{{.Dir}}{{end}}{{end}}' ./cmd/unravis-ci 2>$null | Where-Object { $_ })
    if ($LASTEXITCODE -ne 0 -or $dirs.Count -eq 0) { return 'swap' }
    $paths = @($dirs | ForEach-Object { $_.Substring($root.Length).TrimStart('\', '/').Replace('\', '/') }) + 'go.mod', 'go.sum'
    & git diff --quiet $from $to -- $paths 2>$null
    if ($LASTEXITCODE -eq 0) { return 'same' }
    return 'swap'
  } catch { return 'swap' } finally { Pop-Location }
}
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
if ((Test-Path "$goBin\go.exe") -and ((& "$goBin\go.exe" version) -match 'go1\.27\.5')) { $env:Path = "$goBin;$env:Path"; $env:GOTOOLCHAIN = 'local' }
$lock = "$dir\redeploy.lock"
if ((Test-Path $lock) -and ((Get-Date) - (Get-Item $lock).LastWriteTime).TotalHours -lt 2) { exit 0 }
Set-Content $lock (Get-Date).ToString('o')
try {
  # Docker Desktop must stay up (Runner Hub and the Linux leg share it)
  & docker info 2>$null | Out-Null
  if ($LASTEXITCODE -ne 0 -and -not (Get-Process 'Docker Desktop' -ErrorAction SilentlyContinue)) {
    Log 'Docker Desktop not running: starting it'
    # hidden-windows: allow Docker Desktop is a windowed app, not a console
    Start-Process 'C:\Program Files\Docker\Docker\Docker Desktop.exe'
  }
  git -C $src fetch -q origin develop
  $sha = (git -C $src rev-parse origin/develop).Trim()
  $shaFile = "$dir\deployed.sha"
  $deployed = if (Test-Path $shaFile) { (Get-Content $shaFile -Raw).Trim() } else { '' }
  $agentProc = Get-Process unravis-ci -ErrorAction SilentlyContinue | Where-Object { $_.Path -eq "$dir\unravis-ci.exe" -and (Get-CimInstance Win32_Process -Filter "ProcessId=$($_.Id)").CommandLine -match ' serve' } | Select-Object -First 1
  if ($sha -eq $deployed -and $agentProc) { exit 0 }
  if ($sha -ne $deployed) {
    git -C $src checkout -q --detach $sha
    if ($LASTEXITCODE -ne 0) { throw "could not check out $sha" }
    if ($agentProc -and (Get-AgentPlan $src $deployed $sha) -eq 'same') {
      Set-Content $shaFile $sha
      Log "develop moved $deployed -> ${sha}: agent source unchanged, kept running"
      exit 0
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
    Set-Content $shaFile $sha
  }
  Remove-Item (Join-Path $agents 'local.drain') -ErrorAction SilentlyContinue
  Start-Process -FilePath "$dir\unravis-ci.exe" -ArgumentList 'serve','--repo','abhinavjp/unravis' -WorkingDirectory $dir -WindowStyle Hidden -RedirectStandardOutput "$dir\serve.log" -RedirectStandardError "$dir\serve.err.log"
  Log "agent started on $sha"
} catch { Log "ERROR: $_" } finally { Remove-Item $lock -ErrorAction SilentlyContinue }
