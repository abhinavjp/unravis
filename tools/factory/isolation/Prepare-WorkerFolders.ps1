<#
  Folder steps of Install-WorkerIsolation.ps1, in their own file so test-worker-folders.ps1 can run them without elevation.
  The worker can write in outbox, workspace and home, so it can leave a junction, a symbolic link or a hard link there. Granting rights
  on such an entry (icacls, or a new folder "created" over it) would change the owner's files behind it. So an install never reuses
  these folders: it removes them without following links, then makes new ones, and gives the worker its rights last.
#>

function Test-Link([string]$Path) { [bool]([int][IO.File]::GetAttributes($Path) -band [int][IO.FileAttributes]::ReparsePoint) }

# True for anything at this path, also a link whose target is gone (Test-Path says no for some of those).
function Test-Entry([string]$Path) { try { [void][IO.File]::GetAttributes($Path); $true } catch [IO.FileNotFoundException], [IO.DirectoryNotFoundException] { $false } }

# Removes one file, link or folder tree. A link is removed itself, never what it points to. Anything that cannot be read or removed throws.
function Remove-TreeNoFollow([string]$Path) {
  if (-not (Test-Entry $Path)) { return }
  $isDir = [bool]([int][IO.File]::GetAttributes($Path) -band [int][IO.FileAttributes]::Directory)
  if (Test-Link $Path) { if ($isDir) { [IO.Directory]::Delete($Path, $false) } else { [IO.File]::Delete($Path) } }
  elseif ($isDir) {
    # The default options skip hidden and system entries and entries that cannot be opened.
    $all = [IO.EnumerationOptions]::new(); $all.AttributesToSkip = 0; $all.IgnoreInaccessible = $false; $all.RecurseSubdirectories = $false
    foreach ($entry in @([IO.Directory]::EnumerateFileSystemEntries($Path, '*', $all))) { Remove-TreeNoFollow $entry }
    [IO.Directory]::Delete($Path, $false)
  } else {
    $attributes = [IO.File]::GetAttributes($Path)
    if ([int]$attributes -band [int][IO.FileAttributes]::ReadOnly) { [IO.File]::SetAttributes($Path, $attributes -bxor [IO.FileAttributes]::ReadOnly) } # git objects
    [IO.File]::Delete($Path)
  }
  if (Test-Entry $Path) { throw "$Path is still there after it was removed" }
}

function Assert-PlainFolder([string]$Path) {
  if ((Test-Entry $Path) -and ((Test-Link $Path) -or -not [IO.Directory]::Exists($Path))) { throw "$Path is a link or a file, not a folder. Look at it before you go on; nothing behind it was changed." }
}

# Looking for programs of the worker and ending them cannot prove that none is left, so its files are removed only after Windows was
# restarted while its account was switched off. "Stopped" is kept in the registry, where only administrators write; "ThisStart" is a
# volatile key, which Windows itself forgets at a restart (and not at a shutdown with Fast Startup). No clock is involved.
$StopKey = 'SOFTWARE\Unravis\WorkerIsolation'
function Test-RestartedSinceStop([Microsoft.Win32.RegistryKey]$Hive = [Microsoft.Win32.Registry]::LocalMachine, [string]$Key = $StopKey) {
  $k = $Hive.CreateSubKey($Key)
  try {
    if ($null -eq $k.GetValue('Stopped')) {
      $k.CreateSubKey('ThisStart', $true, [Microsoft.Win32.RegistryOptions]::Volatile).Dispose()
      $k.SetValue('Stopped', 1)
      return $false
    }
    $same = $k.OpenSubKey('ThisStart')
    if ($same) { $same.Dispose(); return $false }
    return $true
  } finally { $k.Dispose() }
}
# Must run before the account is switched on again, and when a program of the worker was still found.
function Clear-WorkerStop([Microsoft.Win32.RegistryKey]$Hive = [Microsoft.Win32.Registry]::LocalMachine, [string]$Key = $StopKey) { $Hive.DeleteSubKeyTree($Key, $false) }

# Folders at the top of the system drive that every signed-in account may write to (Windows allows that on any folder made there), and
# the shared Public profile. Windows' own folders and links are left out. A folder whose rights cannot be read counts as open.
$SystemFolders = @('$Recycle.Bin', '$WINDOWS.~BT', '$WINDOWS.~WS', '$WinREAgent', '$SysReset', 'Config.Msi', 'PerfLogs', 'Program Files', 'Program Files (x86)', 'Program Files (Arm)',
  'ProgramData', 'Recovery', 'System Volume Information', 'Users', 'Windows', 'Windows.old')
function Get-OpenFolders([string]$Drive, [string[]]$Except = @()) {
  $everyone = 'S-1-1-0', 'S-1-2-0', 'S-1-5-3', 'S-1-5-11', 'S-1-5-15', 'S-1-5-32-545', 'S-1-5-113'
  $write = 0x500D0156 # write or append data, attributes, delete, change rights or owner, and the generic forms
  foreach ($d in @(Get-ChildItem -LiteralPath $Drive -Directory -Force)) {
    if ($SystemFolders -contains $d.Name -or $Except -contains $d.FullName -or ([int]$d.Attributes -band 0x400)) { continue }
    $open = try {
      [bool]@((Get-Acl -LiteralPath $d.FullName).GetAccessRules($true, $true, [Security.Principal.SecurityIdentifier]) |
        Where-Object { [string]$_.AccessControlType -eq 'Allow' -and $everyone -contains $_.IdentityReference.Value -and ([int]$_.FileSystemRights -band $write) })
    } catch { $true }
    if ($open) { $d.FullName }
  }
  $public = Join-Path $Drive 'Users\Public'
  if (Test-Path -LiteralPath $public) { $public }
}

# Everything at the top of the drive, in ProgramData and directly in its folders that this account owns: it made them, and as the owner
# it can always change their rights. Without an account: what is owned by accounts of this PC that no longer exist.
function Get-WorkerMade([string]$Drive, [string]$Sid) {
  $places = @($Drive)
  $data = Join-Path $Drive 'ProgramData'
  if (Test-Path -LiteralPath $data) { $places += $data; $places += @(Get-ChildItem -LiteralPath $data -Directory -Force | Where-Object { -not ([int]$_.Attributes -band 0x400) } | ForEach-Object FullName) }
  if (-not $Sid) { $pc = (Get-LocalUser | Select-Object -First 1).SID.AccountDomainSid.Value; $known = @((Get-LocalUser).SID.Value) + @((Get-LocalGroup).SID.Value) }
  foreach ($place in $places) {
    # Some programs' own folders cannot be listed without administrator rights; the installer, which has them, sees all.
    foreach ($e in @(Get-ChildItem -LiteralPath $place -Force -ErrorAction $(if ($place -eq $Drive) { 'Stop' } else { 'SilentlyContinue' }))) {
      $owner = try { (Get-Acl -LiteralPath $e.FullName).GetOwner([Security.Principal.SecurityIdentifier]).Value } catch { '' }
      if (($Sid -and $owner -eq $Sid) -or (-not $Sid -and $owner.StartsWith("$pc-") -and $known -notcontains $owner)) { $e.FullName }
    }
  }
}

# Windows lets every signed-in account make folders at the top of the system drive, and programs look there (Node reads C:\node_modules).
# The same goes for ProgramData (pip reads C:\ProgramData\pip\pip.ini). This entry stops one account from doing so. It is for that one
# folder only, not those below, and is written without walking the drive:
# icacls and Set-Acl would visit every folder below.
$CreateRights = [Security.AccessControl.FileSystemRights]'CreateFiles, CreateDirectories'
function Set-CreateDeny([string]$Folder, [string]$Sid, [switch]$Remove) {
  if (-not ('Unravis.FolderRights' -as [type])) {
    Add-Type -Namespace Unravis -Name FolderRights -MemberDefinition '[DllImport("advapi32.dll", SetLastError=true, CharSet=CharSet.Unicode)] public static extern bool SetFileSecurityW(string file, int info, byte[] sd);'
  }
  $acl = Get-Acl -LiteralPath $Folder
  $rule = New-Object Security.AccessControl.FileSystemAccessRule((New-Object Security.Principal.SecurityIdentifier $Sid), $CreateRights, 'None', 'None', 'Deny')
  if ($Remove) { $acl.RemoveAccessRuleSpecific($rule) } else { $acl.AddAccessRule($rule) }
  $sd = $acl.GetSecurityDescriptorBinaryForm()
  # Keep the "automatically inherited" mark: Windows stores it only when the matching request bit is set too.
  if ($sd[3] -band 4) { $sd[3] = $sd[3] -bor 1 }
  if (-not [Unravis.FolderRights]::SetFileSecurityW($Folder, 4, $sd)) { throw "the rights of $Folder could not be changed (Windows error $([Runtime.InteropServices.Marshal]::GetLastWin32Error()))" }
  if ((Test-CreateDeny $Folder $Sid) -eq [bool]$Remove) { throw "the rights of $Folder did not change" }
}
function Test-CreateDeny([string]$Folder, [string]$Sid) {
  [bool]@((Get-Acl -LiteralPath $Folder).GetAccessRules($true, $false, [Security.Principal.SecurityIdentifier]) | Where-Object {
    [string]$_.AccessControlType -eq 'Deny' -and $_.IdentityReference.Value -eq $Sid -and ($_.FileSystemRights -band $CreateRights) -eq $CreateRights -and
    -not ([int]$_.PropagationFlags -band 2) })
}

# Scheduled tasks that run as the account. Without administrator rights Windows may hide some of them.
function Get-WorkerTasks([string]$Account, [string]$Sid) {
  @(Get-ScheduledTask | Where-Object { $_.Principal.UserId -and ($_.Principal.UserId -eq $Sid -or ($_.Principal.UserId -split '\\')[-1] -eq $Account) })
}

# Removes what the worker could have written. Call it only when Test-RestartedSinceStop said yes.
function Reset-WorkerFolders([string]$Root) {
  Assert-PlainFolder $Root
  foreach ($d in 'outbox', 'workspace', 'home') {
    try { Remove-TreeNoFollow (Join-Path $Root $d) }
    catch { throw "The old $d folder could not be removed completely, so nothing was given to the worker: $($_.Exception.Message)" }
  }
  # The worker never had write access to these two; a link here still means something is wrong.
  foreach ($d in 'runtime', 'inbox') { Assert-PlainFolder (Join-Path $Root $d) }
  Assert-PlainFolder (Join-Path $Root 'runtime\bin')
}
