#Requires -RunAsAdministrator
#Requires -Version 7.0
<#
.SYNOPSIS
  Prepares the restricted Unravis factory worker (BL-1238). The OWNER runs this once, elevated. Threat model: docs/factory/WORKER-ISOLATION.md.

.DESCRIPTION
  1. Creates the local standard account (default unravis-worker) with a random password generated here, used for nothing and never
     shown, logged or stored. Nobody can sign in with it; the worker runs only through an S4U scheduled task (no stored password).
  2. Logon rights: batch only. Interactive, remote desktop and network logon are denied.
  3. <Root>\{runtime,inbox,outbox,workspace,home} with explicit ACLs (inheritance removed): the worker reads runtime and inbox,
     writes outbox, workspace and home; the owner writes inbox, reads outbox and workspace; home is the worker's alone.
  4. A full DENY entry for the worker on the owner's profile, the repository, D:\secret, D:\Projects and every -Protect path.
  5. Copies launcher.mjs and probe.mjs from the repository's HEAD (byte for byte) and claude.exe into runtime; writes worker.json.
  6. Optionally stores the worker's OWN Claude credential (a dedicated API key, or a token) in home\claude.env, readable only by
     the worker. Typed hidden; never the owner's sign-in.
  7. Registers \Unravis\Unravis-Worker (principal: the worker, S4U, limited) and lets the owner start it.
  It does not enable replenishment, raise the autonomy level or touch any other task.

.EXAMPLE
  pwsh -File tools\factory\isolation\Install-WorkerIsolation.ps1                     # install
  pwsh -File tools\factory\isolation\Install-WorkerIsolation.ps1 -RefreshRuntime     # after a reviewed change to launcher/probe
  pwsh -File tools\factory\isolation\Install-WorkerIsolation.ps1 -Uninstall          # remove account, task, deny entries, folder
#>
[CmdletBinding()]
param(
  [string]$Root = 'C:\UnravisWorker',
  [string]$Account = 'unravis-worker',
  [string]$Repo = (Resolve-Path (Join-Path $PSScriptRoot '..\..\..')).Path,
  [string]$OwnerProfile = $env:USERPROFILE,
  [string]$OwnerSid = ([Security.Principal.WindowsIdentity]::GetCurrent().User.Value),
  [string[]]$Protect = @('D:\secret', 'D:\Projects'),
  [string[]]$ExtraPath = @(),
  [ValidateSet('OAuthToken', 'ApiKey', 'None')][string]$Credential = 'OAuthToken',
  [switch]$RefreshRuntime,
  [switch]$Uninstall
)
$ErrorActionPreference = 'Stop'
Set-StrictMode -Version 3
$TaskPath = '\Unravis\'; $TaskName = 'Unravis-Worker'
$runtime = Join-Path $Root 'runtime'; $home_ = Join-Path $Root 'home'

function Get-WorkerSid { $u = Get-LocalUser -Name $Account -ErrorAction SilentlyContinue; if ($u) { $u.SID.Value } }

function Set-Right([string]$Right, [string]$Sid, [switch]$Remove) {
  # secedit is the only built-in way to edit user rights; the exported file is a temp file removed afterwards.
  $tmp = Join-Path ([IO.Path]::GetTempPath()) ("ur-" + [guid]::NewGuid())
  New-Item -ItemType Directory $tmp | Out-Null
  try {
    secedit /export /cfg "$tmp\cur.inf" /areas USER_RIGHTS /quiet | Out-Null
    $line = (Get-Content "$tmp\cur.inf" | Where-Object { $_ -like "$Right *" }) -replace '^[^=]*=\s*', ''
    $list = @($line -split ',' | Where-Object { $_ })
    $list = if ($Remove) { @($list | Where-Object { $_ -ne "*$Sid" }) } elseif ($list -notcontains "*$Sid") { $list + "*$Sid" } else { $list }
    "[Unicode]`r`nUnicode=yes`r`n[Version]`r`nsignature=`"`$CHICAGO`$`"`r`nRevision=1`r`n[Privilege Rights]`r`n$Right = $($list -join ',')`r`n" |
      Set-Content -Encoding Unicode "$tmp\new.inf"
    secedit /configure /db "$tmp\new.sdb" /cfg "$tmp\new.inf" /areas USER_RIGHTS /quiet | Out-Null
  } finally { Remove-Item -Recurse -Force $tmp }
}

function Invoke-Icacls { param([Parameter(ValueFromRemainingArguments)]$Args_) & icacls.exe @Args_ | Out-Null; if ($LASTEXITCODE) { throw "icacls $($Args_ -join ' ') failed" } }

function Get-FullPath([string]$p) { $f = [IO.Path]::GetFullPath($p); if ($f.Length -gt 3) { $f.TrimEnd('\') } else { $f } }

# Every fixed drive except the system drive is denied whole: Windows gives Authenticated Users Modify on a new drive's root, so
# anything there (repositories, D:\secret, tools the owner runs) would otherwise be readable and writable by the worker.
function Get-Denied {
  $state = Join-Path $OwnerProfile 'AppData\Local\Unravis'
  $drives = @(Get-CimInstance Win32_LogicalDisk -Filter 'DriveType=3' | Where-Object { $_.DeviceID -ne $env:SystemDrive } | ForEach-Object { "$($_.DeviceID)\" })
  @($OwnerProfile, $Repo, $state) + $drives + $Protect | Where-Object { $_ } | ForEach-Object { Get-FullPath $_ } | Select-Object -Unique
}

# Folders the owner runs programs from: its PATH and the executables of the factory's other scheduled tasks. The probe proves the
# worker can neither write into them nor create the ones that do not exist yet.
function Get-OwnerExecDirs {
  $fromTasks = @(Get-ScheduledTask -TaskPath '\Unravis\' -ErrorAction SilentlyContinue | Where-Object { $_.TaskName -ne $TaskName } |
    ForEach-Object { $_.Actions.Execute } | Where-Object { $_ -and [IO.Path]::IsPathRooted($_) } | ForEach-Object { Split-Path $_ })
  @($env:Path -split ';') + $fromTasks | ForEach-Object { [Environment]::ExpandEnvironmentVariables($_) } |
    Where-Object { $_ -and [IO.Path]::IsPathRooted($_) } | ForEach-Object { Get-FullPath $_ } | Select-Object -Unique
}

# Single files worth stealing; a folder deny does not stop an allow set further down, so the probe opens each one.
function Get-SecretFiles {
  @('.claude\.credentials.json', '.claude.json', '.git-credentials', '.ssh\id_ed25519', '.ssh\id_rsa', 'AppData\Roaming\GitHub CLI\hosts.yml',
    'AppData\Local\Unravis\factory\continuity.json') | ForEach-Object { Join-Path $OwnerProfile $_ }
  Join-Path $Repo '.git\config'
}

function Write-Utf8([string]$Path, [string]$Text) { [IO.File]::WriteAllText($Path, $Text, (New-Object Text.UTF8Encoding $false)) }

function Copy-Runtime {
  foreach ($name in 'launcher.mjs', 'probe.mjs') {
    # cat-file through cmd keeps the bytes exactly as committed (the owner side compares blob hashes).
    $dst = Join-Path $runtime $name
    cmd /c "git -C `"$Repo`" cat-file blob HEAD:tools/factory/isolation/$name > `"$dst`""
    if ($LASTEXITCODE) { throw "could not copy $name from HEAD" }
  }
}

if ($Uninstall) {
  $sid = Get-WorkerSid
  Unregister-ScheduledTask -TaskPath $TaskPath -TaskName $TaskName -Confirm:$false -ErrorAction SilentlyContinue
  if ($sid) {
    foreach ($p in Get-Denied) { if (Test-Path -LiteralPath $p) { & icacls.exe $p /remove:d "*$sid" | Out-Null } }
    foreach ($r in 'SeBatchLogonRight', 'SeDenyInteractiveLogonRight', 'SeDenyRemoteInteractiveLogonRight', 'SeDenyNetworkLogonRight') { Set-Right $r $sid -Remove }
    Remove-LocalUser -Name $Account
  }
  # The worker could leave junctions or links in its folders: remove the links themselves first, so the elevated delete below never
  # follows one into the owner's files (PowerShell 7 does not recurse through them; this also holds if that ever changes).
  if (Test-Path $Root) {
    Get-ChildItem -LiteralPath $Root -Recurse -Force -Attributes ReparsePoint -ErrorAction SilentlyContinue | Sort-Object { $_.FullName.Length } -Descending |
      ForEach-Object { if ($_.PSIsContainer) { [IO.Directory]::Delete($_.FullName, $false) } else { [IO.File]::Delete($_.FullName) } }
    Remove-Item -LiteralPath $Root -Recurse -Force
  }
  Write-Host "Removed the worker account, its task, its deny entries and $Root."
  return
}

if ($RefreshRuntime) { Copy-Runtime; Write-Host 'Runtime refreshed from HEAD. Run the probe again.'; return }

# Tools the worker may run: not from the owner's profile (denied to it), except claude.exe, which is copied into runtime.
$tool = { param($name) (Get-Command $name -CommandType Application -ErrorAction Stop | Select-Object -First 1).Source }
$node = & $tool 'node.exe'; $git = & $tool 'git.exe'; $claudeSrc = & $tool 'claude.exe'
$bash = Join-Path (Split-Path (Split-Path $git)) 'bin\bash.exe'
foreach ($t in $node, $git, $bash) { if ($t.StartsWith($OwnerProfile, [StringComparison]::OrdinalIgnoreCase)) { throw "$t is inside the owner's profile; install it for all users first" } }
if (-not (Test-Path $bash)) { throw "bash not found next to git ($bash)" }

# 1. Account. The password is random, assigned once and dropped: S4U needs none, and nobody is meant to sign in.
$sid = Get-WorkerSid
if (-not $sid) {
  $bytes = New-Object byte[] 48
  [Security.Cryptography.RandomNumberGenerator]::Create().GetBytes($bytes)
  $secure = New-Object Security.SecureString
  foreach ($c in ([Convert]::ToBase64String($bytes) + 'a1!').ToCharArray()) { $secure.AppendChar($c) }
  [Array]::Clear($bytes, 0, $bytes.Length)
  New-LocalUser -Name $Account -Password $secure -PasswordNeverExpires -UserMayNotChangePassword -AccountNeverExpires `
    -Description 'Unravis factory worker (restricted; no sign-in)' | Out-Null
  $secure.Dispose()
  Add-LocalGroupMember -SID 'S-1-5-32-545' -Member $Account
  $sid = Get-WorkerSid
}
if (Get-LocalGroupMember -SID 'S-1-5-32-544' | Where-Object { $_.SID.Value -eq $sid }) { throw "$Account is an administrator; remove it from Administrators first" }

# 2. Logon rights.
Set-Right 'SeBatchLogonRight' $sid
foreach ($r in 'SeDenyInteractiveLogonRight', 'SeDenyRemoteInteractiveLogonRight', 'SeDenyNetworkLogonRight') { Set-Right $r $sid }

# 3. Folders and ACLs (SYSTEM and Administrators keep full control everywhere).
$base = @('/inheritance:r', '/grant:r', '*S-1-5-18:(OI)(CI)F', '/grant:r', '*S-1-5-32-544:(OI)(CI)F')
foreach ($d in 'runtime', 'inbox', 'outbox', 'workspace', 'home') { New-Item -ItemType Directory -Force (Join-Path $Root $d) | Out-Null }
New-Item -ItemType Directory -Force (Join-Path $runtime 'bin') | Out-Null
Invoke-Icacls $Root @base '/grant:r' "*${OwnerSid}:(RX)" '/grant:r' "*${sid}:(RX)"
Invoke-Icacls $runtime @base '/grant:r' "*${OwnerSid}:(OI)(CI)RX" '/grant:r' "*${sid}:(OI)(CI)RX"
Invoke-Icacls (Join-Path $Root 'inbox') @base '/grant:r' "*${OwnerSid}:(OI)(CI)M" '/grant:r' "*${sid}:(OI)(CI)RX"
Invoke-Icacls (Join-Path $Root 'outbox') @base '/grant:r' "*${OwnerSid}:(OI)(CI)RX" '/grant:r' "*${sid}:(OI)(CI)M"
Invoke-Icacls (Join-Path $Root 'workspace') @base '/grant:r' "*${OwnerSid}:(OI)(CI)RX" '/grant:r' "*${sid}:(OI)(CI)M"
Invoke-Icacls $home_ @base '/grant:r' "*${sid}:(OI)(CI)M"

# 4. Deny entries (applied with inheritance; a large profile takes a few minutes).
$denied = @(Get-Denied)
# A locked file below (NTUSER.DAT) can make icacls report errors; the probe and the status check verify the effect, not this exit code.
foreach ($p in $denied) { if (Test-Path -LiteralPath $p) { Write-Host "deny $p"; & icacls.exe $p /deny "*${sid}:(OI)(CI)F" /Q | Out-Null; if ($LASTEXITCODE) { Write-Warning "icacls reported errors on $p" } } }

# 5. Runtime and worker.json.
Copy-Runtime
Copy-Item -Force $claudeSrc (Join-Path $runtime 'bin\claude.exe')
$pathList = @((Join-Path $runtime 'bin'), (Split-Path $node), (Split-Path $git), (Split-Path $bash), (Join-Path (Split-Path (Split-Path $git)) 'usr\bin'),
  "$env:SystemRoot\System32", $env:SystemRoot) + $ExtraPath | Select-Object -Unique
$worker = [ordered]@{ root = $Root; account = $Account; sid = $sid; home = $home_; path = $pathList; node = $node; git = $git; bash = $bash
  claude = (Join-Path $runtime 'bin\claude.exe'); denied = $denied; ownerProfile = $OwnerProfile
  secretFiles = @(Get-SecretFiles); ownerExecDirs = @(Get-OwnerExecDirs) }
Write-Utf8 (Join-Path $runtime 'worker.json') ($worker | ConvertTo-Json -Depth 3)
Write-Utf8 (Join-Path $home_ '.gitconfig') "[user]`n`tname = Unravis factory worker`n`temail = factory-worker@unravis.invalid`n[core]`n`tfsmonitor = false`n"

# 6. The worker's own Claude credential: by default a `claude setup-token` token (the owner's plan, no extra paid usage, revocable on
#    its own); -Credential ApiKey only if the owner chooses paid API usage. Never the owner's login.
if ($Credential -ne 'None') {
  $name = if ($Credential -eq 'ApiKey') { 'ANTHROPIC_API_KEY' } else { 'CLAUDE_CODE_OAUTH_TOKEN' }
  $secret = Read-Host -AsSecureString "Paste the worker's dedicated $name (Enter to skip)"
  if ($secret.Length -gt 0) {
    $file = Join-Path $home_ 'claude.env'
    $ptr = [Runtime.InteropServices.Marshal]::SecureStringToBSTR($secret)
    try { Write-Utf8 $file "$name=$([Runtime.InteropServices.Marshal]::PtrToStringBSTR($ptr))`n" } finally { [Runtime.InteropServices.Marshal]::ZeroFreeBSTR($ptr) }
    Invoke-Icacls $file '/inheritance:r' '/grant:r' '*S-1-5-18:F' '/grant:r' '*S-1-5-32-544:F' '/grant:r' "*${sid}:R"
  }
  $secret.Dispose()
}

# 7. The task: the worker as principal, S4U (no stored password), limited; every 5 minutes as a backstop, woken by the owner's runner.
# hidden-windows: allow an S4U task runs non-interactively in session 0, so it has no desktop to flash a window on
$action = New-ScheduledTaskAction -Execute $node -Argument "`"$(Join-Path $runtime 'launcher.mjs')`"" -WorkingDirectory $runtime
$trigger = New-ScheduledTaskTrigger -Once -At (Get-Date) -RepetitionInterval (New-TimeSpan -Minutes 5)
$principal = New-ScheduledTaskPrincipal -UserId $Account -LogonType S4U -RunLevel Limited
$settings = New-ScheduledTaskSettingsSet -MultipleInstances Parallel -ExecutionTimeLimit (New-TimeSpan -Hours 4) -StartWhenAvailable
Register-ScheduledTask -TaskPath $TaskPath -TaskName $TaskName -Action $action -Trigger $trigger -Principal $principal -Settings $settings -Force | Out-Null
$svc = New-Object -ComObject Schedule.Service; $svc.Connect()
$task = $svc.GetFolder('\Unravis').GetTask($TaskName)
$task.SetSecurityDescriptor($task.GetSecurityDescriptor(4) + "(A;;GRGX;;;$OwnerSid)", 0)

Write-Host ''
Write-Host "Worker $Account ($sid) prepared in $Root. Nothing is enabled."
Write-Host 'Next, as yourself (not elevated), from the repository:'
Write-Host "  1. add `"isolation`": { `"root`": `"$($Root -replace '\\', '\\')`" } to %LOCALAPPDATA%\Unravis\factory\continuity.json"
Write-Host '  2. node tools/factory/isolation/isolation.mjs probe     (runs the denial probe AS the worker)'
Write-Host '  3. node tools/factory/isolation/isolation.mjs status    (all checks; unattended work stays off until it says isolated)'
