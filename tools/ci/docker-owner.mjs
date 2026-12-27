#!/usr/bin/env node
// Who runs the Docker this PC would use. While Docker Desktop is down its pipe name is free, and any Windows account may take it, read what is
// sent to it and answer that every step passed. So a tool asks here before its first Docker call. The Go side is internal/localci/docker_pipe_windows.go.
//   node tools/ci/docker-owner.mjs     exit 0: this account's own Docker (or not Windows), 3: no Docker runs, 1: someone else's or not known
import { execFile } from 'node:child_process'
import { realpathSync } from 'node:fs'
import path from 'node:path'
import { pathToFileURL } from 'node:url'
import { taskIsListed } from '../factory/dashboard/peer.mjs'

const system32 = (...name) => path.win32.join(process.env.SystemRoot ?? 'C:\\Windows', 'System32', ...name)
const runTool = (file, args) => new Promise((resolve, reject) => {
  execFile(file, args, { windowsHide: true, timeout: 60_000, encoding: 'utf8' }, (error, stdout) => (error ? reject(error) : resolve(stdout.trim())))
})

// Prints the process id that serves the pipe, or "absent". 0xC0000000 is read and write; 0x00110000 lets the server see who asks, not act as us.
const ASK = (pipe) => `$ErrorActionPreference='Stop'
Add-Type -Namespace U -Name P -MemberDefinition @'
[DllImport("kernel32.dll", CharSet=CharSet.Unicode, SetLastError=true)] public static extern Microsoft.Win32.SafeHandles.SafeFileHandle CreateFileW(string n, uint a, uint s, IntPtr p, uint c, uint f, IntPtr t);
[DllImport("kernel32.dll", SetLastError=true)] public static extern bool GetNamedPipeServerProcessId(Microsoft.Win32.SafeHandles.SafeFileHandle h, out uint id);
'@
for ($try = 0; ; $try++) {
  $h = [U.P]::CreateFileW('\\\\.\\pipe\\${pipe}', 3221225472, 0, [IntPtr]::Zero, 3, 1114112, [IntPtr]::Zero)
  $e = [Runtime.InteropServices.Marshal]::GetLastWin32Error()
  if (-not $h.IsInvalid) { break }
  if ($e -eq 2) { 'absent'; exit 0 }
  if ($e -ne 231 -or $try -ge 50) { throw "cannot open the pipe: $e" }
  Start-Sleep -Milliseconds 100
}
$id = [uint32]0
if (-not [U.P]::GetNamedPipeServerProcessId($h, [ref]$id)) { throw 'cannot read who serves the pipe' }
$h.Dispose()
$id`
const askPipe = (pipe) => runTool(system32('WindowsPowerShell', 'v1.0', 'powershell.exe'), ['-NoProfile', '-NonInteractive', '-EncodedCommand', Buffer.from(ASK(pipe), 'utf16le').toString('base64')])

/** { state: 'mine' | 'absent' | 'refused', reason }. Anything that cannot be read is refused. */
export async function dockerOwner({ platform = process.platform, env = process.env, run = runTool, ask = askPipe } = {}) {
  if (platform !== 'win32') return { state: 'mine', reason: 'not Windows, not checked' }
  let host = env.DOCKER_HOST
  if (!host) {
    try { host = await run('docker', ['context', 'inspect', '--format', '{{.Endpoints.docker.Host}}']) }
    catch (e) { return e.code === 'ENOENT' ? { state: 'absent', reason: 'Docker is not installed' } : { state: 'refused', reason: 'cannot read which Docker this PC uses' } }
  }
  const pipe = /^npipe:\/\/\/\/\.\/pipe\/([\w.-]+)$/u.exec(host)?.[1]
  if (!pipe) return { state: 'refused', reason: `Docker is reached at "${host}", not over a Windows pipe, so who runs it cannot be checked` }
  const account = env.USERDOMAIN && env.USERNAME ? `${env.USERDOMAIN}\\${env.USERNAME}` : null
  try {
    const pid = await ask(pipe)
    if (pid === 'absent') return { state: 'absent', reason: 'Docker is not running' }
    if (account && /^[1-9]\d*$/u.test(pid) && taskIsListed(await run(system32('tasklist.exe'), ['/fi', `PID eq ${pid}`, '/fi', `USERNAME eq ${account}`, '/fo', 'csv', '/nh']), pid)) return { state: 'mine', reason: `process ${pid}` }
    return { state: 'refused', reason: `the Docker pipe is served by process ${pid}, which is not this account's` }
  } catch { return { state: 'refused', reason: 'cannot read who serves the Docker pipe' } }
}

if (process.argv[1] && import.meta.url === pathToFileURL(realpathSync(process.argv[1])).href) { // through a junction argv[1] differs, and a skipped check would exit 0
  const { state, reason } = await dockerOwner()
  if (state !== 'mine') console.error(`Docker not used: ${reason}`)
  process.exitCode = { mine: 0, absent: 3, refused: 1 }[state]
}
