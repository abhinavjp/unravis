#Requires -RunAsAdministrator
#Requires -Version 7.0
<#
.SYNOPSIS
  Prepares the restricted Unravis factory worker (BL-1238). The OWNER runs this once, elevated. Threat model: docs/factory/WORKER-ISOLATION.md.

.DESCRIPTION
  1. Creates the local standard account (default unravis-worker). Every install sets a fresh random password, handed only to Task
     Scheduler (which keeps it as an LSA secret) and never shown, logged or stored by us. The worker runs only through that task.
  2. Logon rights: batch only. Interactive, remote desktop and network logon are denied.
  3. <Root>\{runtime,inbox,outbox,workspace,home} with explicit ACLs (inheritance removed): the worker reads runtime and inbox,
     writes outbox, workspace and home; the owner writes inbox, reads outbox and workspace; home is the worker's alone.
  4. A full DENY entry for the worker on the owner's profile, the repository, D:\secret, D:\Projects, every -Protect path, every other
     fixed drive and every folder at the top of the system drive that any account may write to. The status check looks for new ones.
  5. Copies launcher.mjs and probe.mjs from the repository's HEAD (byte for byte) and claude.exe into runtime; writes worker.json.
  6. Optionally stores the worker's OWN Claude credential (a dedicated API key, or a token) in home\claude.env, readable only by
     the worker. Typed hidden; never the owner's sign-in.
  7. Registers \Unravis\Unravis-Worker (principal: the worker, password logon, limited) and lets the owner start it.
  8. Sets `fsutil behavior set SymlinkEvaluation L2R:0` (local links to remote paths are not followed), idempotent, before and after printed.
     Revert: `fsutil behavior set SymlinkEvaluation L2R:1`. The WebClient service is not touched. Uninstall leaves the setting alone.
  When a worker was installed before, the first run (also of -Uninstall) only switches it off and asks for a restart of Windows; run
  the same command again after the restart. Its files are removed only then, when nothing of it can still be running.
  Running it again is a clean start: the worker is stopped first, and outbox, workspace and home are removed and made new, so
  unfinished worker output is lost. A saved Claude credential is not kept; paste a fresh one.
  It does not enable replenishment, raise the autonomy level or touch any other task.

.EXAMPLE
  pwsh -File tools\factory\isolation\Install-WorkerIsolation.ps1                     # install
  pwsh -File tools\factory\isolation\Install-WorkerIsolation.ps1 -RefreshRuntime     # after a reviewed change to launcher/probe
  pwsh -File tools\factory\isolation\Install-WorkerIsolation.ps1 -HardenLinks                # only the link setting (8.), also after -RefreshRuntime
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
  [switch]$HardenLinks,
  [switch]$Uninstall
)
$ErrorActionPreference = 'Stop'
Set-StrictMode -Version 3
$env:Path = "$env:SystemRoot\System32;$env:Path" # icacls, secedit, fsutil and cmd are Windows' own
$TaskPath = '\Unravis\'; $TaskName = 'Unravis-Worker'
$runtime = Join-Path $Root 'runtime'; $home_ = Join-Path $Root 'home'

function New-RandomPassword {
  $bytes = New-Object byte[] 48
  [Security.Cryptography.RandomNumberGenerator]::Create().GetBytes($bytes)
  $secure = New-Object Security.SecureString
  foreach ($c in ([Convert]::ToBase64String($bytes) + 'a1!').ToCharArray()) { $secure.AppendChar($c) }
  [Array]::Clear($bytes, 0, $bytes.Length)
  $secure
}

# True when the folder or file already carries the explicit full deny for the worker (inherited by children for a folder).
function Test-WorkerDeny([string]$Path, [string]$Sid) {
  $inherit = if (Test-Path -LiteralPath $Path -PathType Container) { 3 } else { 0 }
  $rules = (Get-Acl -LiteralPath $Path).GetAccessRules($true, $false, [Security.Principal.SecurityIdentifier])
  [bool]($rules | Where-Object { $_.IdentityReference.Value -eq $Sid -and $_.AccessControlType -eq 'Deny' -and
      ([int]$_.FileSystemRights -band 0x1F01FF) -eq 0x1F01FF -and ([int]$_.InheritanceFlags -band $inherit) -eq $inherit -and [int]$_.PropagationFlags -eq 0 })
}

function Get-WorkerSid { $u = Get-LocalUser -Name $Account -ErrorAction SilentlyContinue; if ($u) { $u.SID.Value } }

function Get-RightHolders([string]$Right, [string]$File) {
  secedit /export /cfg $File /areas USER_RIGHTS /quiet | Out-Null
  if ($LASTEXITCODE -or -not (Test-Path -LiteralPath $File)) { throw "the user rights could not be read (secedit $LASTEXITCODE)" }
  $line = (Get-Content -LiteralPath $File | Where-Object { $_ -like "$Right *" }) -replace '^[^=]*=\s*', ''
  @($line -split ',' | ForEach-Object { $_.Trim() } | Where-Object { $_ })
}

function Set-Right([string]$Right, [string]$Sid, [switch]$Remove) {
  # secedit is the only built-in way to edit user rights; the exported file is a temp file removed afterwards.
  $tmp = Join-Path ([IO.Path]::GetTempPath()) ("ur-" + [guid]::NewGuid())
  New-Item -ItemType Directory $tmp | Out-Null
  try {
    $list = @(Get-RightHolders $Right "$tmp\cur.inf")
    $list = if ($Remove) { @($list | Where-Object { $_ -ne "*$Sid" }) } elseif ($list -notcontains "*$Sid") { $list + "*$Sid" } else { $list }
    "[Unicode]`r`nUnicode=yes`r`n[Version]`r`nsignature=`"`$CHICAGO`$`"`r`nRevision=1`r`n[Privilege Rights]`r`n$Right = $($list -join ',')`r`n" |
      Set-Content -Encoding Unicode "$tmp\new.inf"
    secedit /configure /db "$tmp\new.sdb" /cfg "$tmp\new.inf" /areas USER_RIGHTS /quiet | Out-Null
    # Read it back: the exit code alone does not say that this right changed. An account can be listed by name instead of SID.
    $names = @("*$Sid", $Account, "$env:COMPUTERNAME\$Account")
    $has = [bool](Get-RightHolders $Right "$tmp\after.inf" | Where-Object { $names -contains $_ })
    if ($has -eq [bool]$Remove) { throw "$Right was not $(if ($Remove) { 'removed from' } else { 'given to' }) the worker account" }
  } finally { Remove-Item -Recurse -Force $tmp }
}

function Invoke-Icacls { param([Parameter(ValueFromRemainingArguments)]$Args_) & icacls.exe @Args_ | Out-Null; if ($LASTEXITCODE) { throw "icacls $($Args_ -join ' ') failed" } }

function Get-FullPath([string]$p) { $f = [IO.Path]::GetFullPath($p); if ($f.Length -gt 3) { $f.TrimEnd('\') } else { $f } }

# Every fixed drive except the system drive is denied whole: Windows gives Authenticated Users Modify on a new drive's root, so
# anything there (repositories, D:\secret, tools the owner runs) would otherwise be readable and writable by the worker.
function Get-Denied {
  $state = Join-Path $OwnerProfile 'AppData\Local\Unravis'
  $drives = @(Get-CimInstance Win32_LogicalDisk -Filter 'DriveType=3' | Where-Object { $_.DeviceID -ne $env:SystemDrive } | ForEach-Object { "$($_.DeviceID)\" })
  @($OwnerProfile, $Repo, $state) + $drives + @(Get-OpenFolders "$env:SystemDrive\" @($Root)) + $Protect | Where-Object { $_ } | ForEach-Object { Get-FullPath $_ } | Select-Object -Unique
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

. (Join-Path $PSScriptRoot 'Prepare-WorkerFolders.ps1')

# Nothing of the account may keep running, or be able to start, while its folders are changed.
function Stop-Worker([string]$Sid) {
  if (Get-ScheduledTask -TaskPath $TaskPath -TaskName $TaskName -ErrorAction SilentlyContinue) {
    Disable-ScheduledTask -TaskPath $TaskPath -TaskName $TaskName | Out-Null
    Stop-ScheduledTask -TaskPath $TaskPath -TaskName $TaskName
  }
  if (-not $Sid) { return }
  Disable-LocalUser -Name $Account
  for ($i = 0; ; $i++) {
    $left = @(Get-CimInstance Win32_Process | Where-Object { (Invoke-CimMethod -InputObject $_ -MethodName GetOwnerSid -ErrorAction SilentlyContinue).Sid -eq $Sid })
    if (-not $left) { break }
    Clear-WorkerStop # it ran again, so an earlier restart no longer proves anything
    if ($i -ge 5) { throw "programs of $Account are still running: $($left.Name -join ', '). Restart Windows, then run this again." }
    $left | ForEach-Object { Stop-Process -Id $_.ProcessId -Force -ErrorAction SilentlyContinue }
    Start-Sleep -Seconds 1
  }
}

# Before anything of an earlier worker is removed. False on the run that switched it off: the owner restarts Windows first.
function Test-SafeToRemove([string]$Sid) {
  Stop-Worker $Sid
  if (-not $Sid -and -not (Test-Entry $Root)) { return $true } # never installed
  if (Test-RestartedSinceStop) { return $true }
  Write-Host "The worker is switched off. Nothing was removed yet: a program it started could still be running."
  Write-Host 'Restart Windows (choose Restart, not Shut down), then run the same command again.'
  $false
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

# A link the worker plants in a folder the owner reads must never make the owner's process connect to a remote host: Windows follows
# local-to-remote links unless this is off. Idempotent; prints before and after; fails if it did not take. Only L2R is changed.
function Set-LinkHardening {
  $query = { (& fsutil.exe behavior query SymlinkEvaluation) -join ' ' }
  $before = & $query
  Write-Host "SymlinkEvaluation before: $before"
  if ($before -match 'Local-to-remote symbolic link evaluation is: DISABLED') { Write-Host 'Local-to-remote link evaluation already disabled; nothing changed.'; return }
  & fsutil.exe behavior set SymlinkEvaluation L2R:0 | Out-Null
  if ($LASTEXITCODE) { throw 'fsutil behavior set SymlinkEvaluation L2R:0 failed' }
  $after = & $query
  Write-Host "SymlinkEvaluation after:  $after"
  if ($after -notmatch 'Local-to-remote symbolic link evaluation is: DISABLED') { throw 'local-to-remote link evaluation is still enabled' }
  Write-Host 'Disabled. To revert: fsutil behavior set SymlinkEvaluation L2R:1'
}

# The account goes with everything Windows keeps for it (its own scheduled tasks, registry and profile), so nothing an earlier worker
# arranged can start again. Call it only when Test-SafeToRemove said yes.
function Remove-Worker([string]$Sid) {
  Unregister-ScheduledTask -TaskPath $TaskPath -TaskName $TaskName -Confirm:$false -ErrorAction SilentlyContinue
  if ($Sid) {
    $made = @(Get-WorkerMade "$env:SystemDrive\" $Sid)
    if ($made) { throw "the worker made these itself, and other programs could pick them up: $($made -join ', '). Look at them, delete them, then run this again. The account stays switched off." }
    Get-WorkerTasks $Account $Sid | ForEach-Object { Unregister-ScheduledTask -InputObject $_ -Confirm:$false }
    $old = try { (Get-Content -Raw -LiteralPath (Join-Path $Root 'runtime\worker.json') | ConvertFrom-Json).denied } catch { @() }
    $kept = foreach ($p in @(Get-Denied) + @($old) | Where-Object { $_ } | Select-Object -Unique) {
      if (Test-Path -LiteralPath $p) { & icacls.exe $p /remove:d "*$Sid" | Out-Null; if (Test-WorkerDeny $p $Sid) { $p } }
    }
    if ($kept) { throw "the deny entries on these paths are still there: $($kept -join ', '). The account was kept (disabled); run -Uninstall again." }
    foreach ($d in "$env:SystemDrive\", $env:ProgramData) { if (Test-CreateDeny $d $Sid) { Set-CreateDeny $d $Sid -Remove } }
    foreach ($r in 'SeBatchLogonRight', 'SeDenyInteractiveLogonRight', 'SeDenyRemoteInteractiveLogonRight', 'SeDenyNetworkLogonRight') { Set-Right $r $Sid -Remove }
    $userProfile = Get-CimInstance Win32_UserProfile -Filter "SID='$Sid'"
    if ($userProfile) { try { $userProfile | Remove-CimInstance } catch { Write-Warning "Windows kept the profile folder $($userProfile.LocalPath): $_" } }
    Remove-LocalUser -Name $Account
  }
  # The worker could leave junctions or links in its folders: only the links themselves are removed, never what they point to.
  if (Test-Entry $Root) { Assert-PlainFolder $Root; Remove-TreeNoFollow $Root }
  Clear-WorkerStop
}

if ($Uninstall) {
  $sid = Get-WorkerSid
  if (-not (Test-SafeToRemove $sid)) { return }
  Remove-Worker $sid
  Write-Host "Removed the worker account, its task, its deny entries and $Root."
  Write-Host "Now revoke the worker's Claude token in your Claude account settings: code the worker ran could have read it."
  return
}

if ($HardenLinks) { Set-LinkHardening }
if ($RefreshRuntime) { Copy-Runtime; Write-Host 'Runtime refreshed from HEAD. Run the probe again.'; return }
if ($HardenLinks) { return }
Set-LinkHardening

# Tools the worker may run: not from the owner's profile (denied to it), except claude.exe, which is copied into runtime.
$tool = { param($name) (Get-Command $name -CommandType Application -ErrorAction Stop | Select-Object -First 1).Source }
$node = & $tool 'node.exe'; $git = & $tool 'git.exe'; $claudeSrc = & $tool 'claude.exe'
$bash = Join-Path (Split-Path (Split-Path $git)) 'bin\bash.exe'
foreach ($t in $node, $git, $bash) { if ($t.StartsWith($OwnerProfile, [StringComparison]::OrdinalIgnoreCase)) { throw "$t is inside the owner's profile; install it for all users first" } }
if (-not (Test-Path $bash)) { throw "bash not found next to git ($bash)" }

# 0. A worker from an earlier install is stopped, and after a restart removed completely: the new one gets a new account.
$old = Get-WorkerSid
if (-not (Test-SafeToRemove $old)) { return }
if ($old) { Remove-Worker $old }
$left = @(Get-WorkerMade "$env:SystemDrive\" '')
if ($left) { throw "an account that no longer exists, possibly an earlier worker, made these, and programs could pick them up: $($left -join ', '). Look at them, delete them or give them another owner, then run this again." }

# 1. Account. The first password is a throwaway; step 7 sets the one the task uses. Nobody is meant to sign in.
$sid = Get-WorkerSid
if (-not $sid) {
  $secure = New-RandomPassword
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

# 3. Folders and ACLs (SYSTEM and Administrators keep full control everywhere). The worker gets nothing in outbox, workspace and home
#    until everything we write there is written (6.).
$base = @('/inheritance:r', '/grant:r', '*S-1-5-18:(OI)(CI)F', '/grant:r', '*S-1-5-32-544:(OI)(CI)F')
Reset-WorkerFolders $Root
New-Item -ItemType Directory -Force $Root | Out-Null
Invoke-Icacls $Root @base '/grant:r' "*${OwnerSid}:(RX)" '/grant:r' "*${sid}:(RX)"
foreach ($d in 'runtime', 'runtime\bin', 'inbox', 'outbox', 'workspace', 'home') { New-Item -ItemType Directory -Force (Join-Path $Root $d) | Out-Null }
Invoke-Icacls $runtime @base '/grant:r' "*${OwnerSid}:(OI)(CI)RX" '/grant:r' "*${sid}:(OI)(CI)RX"
Invoke-Icacls (Join-Path $Root 'inbox') @base '/grant:r' "*${OwnerSid}:(OI)(CI)M" '/grant:r' "*${sid}:(OI)(CI)RX"
foreach ($d in 'outbox', 'workspace', 'home') { Invoke-Icacls (Join-Path $Root $d) @base }

# 4. Deny entries (applied with inheritance; a large profile takes a few minutes).
foreach ($d in "$env:SystemDrive\", $env:ProgramData) { Set-CreateDeny $d $sid }
$denied = @(Get-Denied)
# A locked file below (NTUSER.DAT) can make icacls report errors; the probe and the status check verify the effect, not this exit code.
# A path that already has the worker's deny is skipped (re-applying it walks the whole tree). After an interrupted run, -Uninstall first.
foreach ($p in $denied) {
  if (-not (Test-Path -LiteralPath $p)) { continue }
  if (Test-WorkerDeny $p $sid) { Write-Host "deny already set $p"; continue }
  Write-Host "deny $p"; & icacls.exe $p /deny "*${sid}:(OI)(CI)F" /Q | Out-Null; if ($LASTEXITCODE) { Write-Warning "icacls reported errors on $p" }
}

# 5. Runtime and worker.json.
Copy-Runtime
Copy-Item -Force $claudeSrc (Join-Path $runtime 'bin\claude.exe')
$pathList = @((Join-Path $runtime 'bin'), (Split-Path $node), (Split-Path $git), (Split-Path $bash), (Join-Path (Split-Path (Split-Path $git)) 'usr\bin'),
  "$env:SystemRoot\System32", $env:SystemRoot) + $ExtraPath | Select-Object -Unique
$worker = [ordered]@{ root = $Root; account = $Account; sid = $sid; home = $home_; path = $pathList; node = $node; git = $git; bash = $bash
  claude = (Join-Path $runtime 'bin\claude.exe'); claudeSha256 = (Get-FileHash -Algorithm SHA256 -LiteralPath (Join-Path $runtime 'bin\claude.exe')).Hash; denied = $denied; ownerProfile = $OwnerProfile
  secretFiles = @(Get-SecretFiles); ownerExecDirs = @(Get-OwnerExecDirs) }
Write-Utf8 (Join-Path $runtime 'worker.json') ($worker | ConvertTo-Json -Depth 3)
Write-Utf8 (Join-Path $home_ '.gitconfig') "[user]`n`tname = Unravis factory worker`n`temail = factory-worker@unravis.invalid`n[core]`n`tfsmonitor = false`n"

# 6. The worker's own Claude credential: by default a `claude setup-token` token (the owner's plan, no extra paid usage, revocable on
#    its own); -Credential ApiKey only if the owner chooses paid API usage. Never the owner's login.
if ($Credential -ne 'None') {
  $name = if ($Credential -eq 'ApiKey') { 'ANTHROPIC_API_KEY' } else { 'CLAUDE_CODE_OAUTH_TOKEN' }
  $secret = Read-Host -AsSecureString "Paste the worker's dedicated $name (Enter to skip; the worker then has none)"
  if ($secret.Length -gt 0) {
    $file = Join-Path $home_ 'claude.env'
    $ptr = [Runtime.InteropServices.Marshal]::SecureStringToBSTR($secret)
    try { Write-Utf8 $file "$name=$([Runtime.InteropServices.Marshal]::PtrToStringBSTR($ptr))`n" } finally { [Runtime.InteropServices.Marshal]::ZeroFreeBSTR($ptr) }
    Invoke-Icacls $file '/inheritance:r' '/grant:r' '*S-1-5-18:F' '/grant:r' '*S-1-5-32-544:F' '/grant:r' "*${sid}:R"
  }
  $secret.Dispose()
}

# The worker's own rights, last.
Invoke-Icacls (Join-Path $Root 'outbox') '/grant:r' "*${OwnerSid}:(OI)(CI)RX" '/grant:r' "*${sid}:(OI)(CI)M"
Invoke-Icacls (Join-Path $Root 'workspace') '/grant:r' "*${OwnerSid}:(OI)(CI)RX" '/grant:r' "*${sid}:(OI)(CI)M"
Invoke-Icacls $home_ '/grant:r' "*${sid}:(OI)(CI)M"

# 7. The task: the worker as principal, password logon (S4U is refused for another account), limited; every 5 minutes as a backstop,
# woken by the owner's runner.
# hidden-windows: allow a password-logon task of another, signed-out account runs non-interactively in session 0, so it has no desktop to flash a window on
$action = New-ScheduledTaskAction -Execute $node -Argument "`"$(Join-Path $runtime 'launcher.mjs')`"" -WorkingDirectory $runtime
$trigger = New-ScheduledTaskTrigger -Once -At (Get-Date) -RepetitionInterval (New-TimeSpan -Minutes 5)
# One launcher at a time: before each job it ends every other program of this account.
$settings = New-ScheduledTaskSettingsSet -MultipleInstances Queue -ExecutionTimeLimit (New-TimeSpan -Hours 4) -StartWhenAvailable
# A fresh password each install. Register-ScheduledTask takes only a string: keep it as briefly as possible.
$secure = New-RandomPassword
$ptr = [IntPtr]::Zero; $plain = $null
try {
  Set-LocalUser -Name $Account -Password $secure
  Clear-WorkerStop # from here the account can run again, so the next install needs a new restart
  Enable-LocalUser -Name $Account
  $ptr = [Runtime.InteropServices.Marshal]::SecureStringToBSTR($secure)
  $plain = [Runtime.InteropServices.Marshal]::PtrToStringBSTR($ptr)
  Register-ScheduledTask -TaskPath $TaskPath -TaskName $TaskName -Action $action -Trigger $trigger -Settings $settings `
    -User "$env:COMPUTERNAME\$Account" -Password $plain -RunLevel Limited -Force | Out-Null
} finally {
  $plain = $null
  if ($ptr -ne [IntPtr]::Zero) { [Runtime.InteropServices.Marshal]::ZeroFreeBSTR($ptr) }
  $secure.Dispose()
}
$svc = New-Object -ComObject Schedule.Service; $svc.Connect()
$task = $svc.GetFolder('\Unravis').GetTask($TaskName)
$task.SetSecurityDescriptor($task.GetSecurityDescriptor(4) + "(A;;GRGX;;;$OwnerSid)", 0)

Write-Host ''
Write-Host "Worker $Account ($sid) prepared in $Root. Nothing is enabled."
Write-Host 'Next, as yourself (not elevated), from the repository:'
Write-Host "  1. add `"isolation`": { `"root`": `"$($Root -replace '\\', '\\')`" } to %LOCALAPPDATA%\Unravis\factory\continuity.json"
Write-Host '  2. node tools/factory/isolation/isolation.mjs probe     (runs the denial probe AS the worker)'
Write-Host '  3. node tools/factory/isolation/isolation.mjs status    (all checks; unattended work stays off until it says isolated)'
