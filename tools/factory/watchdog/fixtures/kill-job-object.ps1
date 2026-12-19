# Test helper (test-continuity.mjs): runs a starter inside a fresh Windows Job Object with KILL_ON_JOB_CLOSE, waits for its ready
# file, then closes the job. Every process in the job dies at once, descendants included, the way an ended app session or a Task
# Scheduler time limit ends a process family. A process created through WMI is not in the job and survives.
param([Parameter(Mandatory)][string]$Node, [Parameter(Mandatory)][string]$Script, [Parameter(Mandatory)][string]$Ready)
$ErrorActionPreference = 'Stop'
Add-Type -TypeDefinition @'
using System; using System.Runtime.InteropServices;
public static class TestJob {
  [DllImport("kernel32.dll", CharSet = CharSet.Unicode, SetLastError = true)] public static extern IntPtr CreateJobObject(IntPtr a, string n);
  [DllImport("kernel32.dll", SetLastError = true)] public static extern bool SetInformationJobObject(IntPtr j, int c, IntPtr i, uint l);
  [DllImport("kernel32.dll", SetLastError = true)] public static extern bool AssignProcessToJobObject(IntPtr j, IntPtr p);
  [DllImport("kernel32.dll")] public static extern IntPtr GetCurrentProcess();
  [DllImport("kernel32.dll")] public static extern bool CloseHandle(IntPtr h);
}
'@
$job = [TestJob]::CreateJobObject([IntPtr]::Zero, $null)
# JOBOBJECT_EXTENDED_LIMIT_INFORMATION (144 bytes on x64); LimitFlags at offset 16 = JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE (0x2000).
$info = [Runtime.InteropServices.Marshal]::AllocHGlobal(144)
for ($i = 0; $i -lt 144; $i++) { [Runtime.InteropServices.Marshal]::WriteByte($info, $i, 0) }
[Runtime.InteropServices.Marshal]::WriteInt32($info, 16, 0x2000)
if (-not [TestJob]::SetInformationJobObject($job, 9, $info, 144)) { throw 'SetInformationJobObject failed' }
if (-not [TestJob]::AssignProcessToJobObject($job, [TestJob]::GetCurrentProcess())) { throw 'AssignProcessToJobObject failed' }
$starter = Start-Process -FilePath $Node -ArgumentList @(('"' + $Script + '"')) -WindowStyle Hidden -PassThru
$deadline = (Get-Date).AddSeconds(45)
while (-not (Test-Path -LiteralPath $Ready)) { if ((Get-Date) -gt $deadline) { throw 'starter not ready' }; Start-Sleep -Milliseconds 100 }
Write-Output "closing job; starter $($starter.Id)"
[TestJob]::CloseHandle($job) | Out-Null   # kills every process in the job, this one included
Start-Sleep -Seconds 5
