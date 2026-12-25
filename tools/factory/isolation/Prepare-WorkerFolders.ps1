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

# Removes what the worker could have written. Call it only when no program of the worker can be running.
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
