import { execFile } from 'node:child_process';
import { promisify } from 'node:util';
import { RC_VERSION, RESUME_TASK } from './release-resume.mjs';
import { DASHBOARD_TASK, REDEPLOY_TASK } from './deps.mjs';

// The existing 2-hourly rc slot task; the watchdog may start it early when something changed (lib/release-stall.mjs).
export const RC_SLOT_TASK = 'Unravis rc slot';
export const HOUSEKEEPING = 'Unravis-Housekeeping';
// Install-Watchdog.ps1 registers it: runs the runtime's (develop's) installer once, on demand.
export const REFRESH_TASK = 'Unravis-WatchdogRefresh';
// The disk cleanup (tools/maint); lib/storage-watch.mjs reads whether it really runs.
export const STORAGE_TASK = 'Unravis-StorageGuard';
// Installs the cleanup scripts again from the factory runtime (develop). No arguments: the paths are fixed in maintInstall().
export const MAINT_INSTALL = ['Install-DiskCleanup', []];
export const startTask = (name) => ['Start-ScheduledTask', ['-TaskName', name]];
const allowed = [startTask(HOUSEKEEPING), startTask(RESUME_TASK), startTask(REDEPLOY_TASK), startTask(DASHBOARD_TASK), startTask(REFRESH_TASK), startTask(RC_SLOT_TASK), startTask(STORAGE_TASK), MAINT_INSTALL];
// The redeploy script as Update-LiveCiAgent.ps1 -Install leaves it.
const REDEPLOY_SCRIPT = 'D:\\Projects\\unravis-ci-live\\auto-redeploy.ps1';
const LOOKUP_TIMEOUT = 15_000;
const RECOVERY_TIMEOUT = 30_000;
export const psLiteral = (value) => "'" + value.replaceAll("'", "''") + "'";

export async function command(cmd, args, timeout = LOOKUP_TIMEOUT) {
  const { stdout } = await promisify(execFile)(cmd, args, {
    windowsHide: true, timeout, maxBuffer: 256 * 1024,
  });
  return stdout;
}

export function powershell(script, timeout = LOOKUP_TIMEOUT, run = command) {
  return run('powershell.exe', ['-NoProfile', '-NonInteractive', '-Command', script], timeout);
}

export function executeAllowed(cmd, args, run = command) {
  if (cmd === 'Start-ScheduledTask' && args.length === 2 && args[0] === '-TaskName' &&
      (args[1] === HOUSEKEEPING || args[1] === RESUME_TASK || args[1] === REDEPLOY_TASK || args[1] === DASHBOARD_TASK || args[1] === REFRESH_TASK || args[1] === RC_SLOT_TASK || args[1] === STORAGE_TASK)) {
    const script = args[1] === REDEPLOY_TASK ? redeployStart() : `Start-ScheduledTask -TaskName ${psLiteral(args[1])} -ErrorAction Stop`;
    return powershell(script, RECOVERY_TIMEOUT, run);
  }
  if (cmd === MAINT_INSTALL[0] && args.length === 0) return powershell(maintInstall(), RECOVERY_TIMEOUT, run);
  throw new BlockedAction('Recovery command is outside the built-in executor');
}

// The installer registers both tasks again, which would switch on a task that a person switched off: then it does not run. Detached, because
// it can take longer than a pass may wait: the new pwsh writes the log itself, as a redirected Start-Process would keep this one waiting.
// Whether it worked is read from the installed files by the next pass.
export function maintInstall() {
  return [
    "$ErrorActionPreference = 'Stop'",
    `foreach ($n in ${psLiteral(HOUSEKEEPING)}, ${psLiteral(STORAGE_TASK)}) { if ((Get-ScheduledTask -TaskName $n).State -eq 'Disabled') { throw "task $n is switched off, so the cleanup is not installed again" } }`,
    "$script = Join-Path $env:LOCALAPPDATA 'Unravis\\factory\\runtime\\tools\\maint\\Housekeeping.ps1'",
    "if (-not (Test-Path -LiteralPath $script)) { throw 'the factory runtime has no Housekeeping.ps1' }",
    "$log = Join-Path $env:LOCALAPPDATA 'Unravis\\factory\\logs\\cleanup-install.log'",
    "New-Item -ItemType Directory -Force -Path (Split-Path $log) | Out-Null",
    "$q = { \"'\" + $args[0].Replace(\"'\", \"''\") + \"'\" }",
    "$run = 'try { & ' + (& $q $script) + ' -Install *>&1 | Out-File -LiteralPath ' + (& $q $log) + ' } catch { $_ | Out-File -Append -LiteralPath ' + (& $q $log) + ' }'",
    "Start-Process (Get-Command pwsh).Source -WindowStyle Hidden -ArgumentList '-NoProfile','-NonInteractive','-ExecutionPolicy','Bypass','-Command',('\"' + $run + '\"')",
  ].join('\n');
}

// A disabled or deleted redeploy task cannot be started, and it is the only thing that restarts the agent. Then run the
// installed script itself, detached (a swap may drain for an hour). The task's own setting is left as it is.
export function redeployStart(script = REDEPLOY_SCRIPT) {
  return [
    `$task = Get-ScheduledTask -TaskName ${psLiteral(REDEPLOY_TASK)} -ErrorAction SilentlyContinue`,
    `if ($task -and $task.State -ne 'Disabled') { Start-ScheduledTask -TaskName ${psLiteral(REDEPLOY_TASK)} -ErrorAction Stop }`,
    `elseif (Test-Path -LiteralPath ${psLiteral(script)}) { Start-Process powershell.exe -WindowStyle Hidden -ErrorAction Stop -ArgumentList '-NoProfile','-ExecutionPolicy','Bypass','-File',${psLiteral(`"${script}"`)} }`,
    `else { throw 'the redeploy task is off and its installed script is missing' }`,
  ].join('\n');
}

export class BlockedAction extends Error {}

export async function executeAction(action, execute = executeAllowed, allow = allowed) {
  if (!allow.some(([cmd, args]) => cmd === action[0] && args.length === action[1].length &&
      args.every((arg, index) => arg === action[1][index]))) {
    throw new BlockedAction('Recovery command is outside the allowlist');
  }
  await execute(...action);
}

export function recoveryFor(row) {
  if (row.class === 'task-overdue' && row.subject.state === 'Ready') return startTask(row.subject.name);
  // The scheduled task re-reads the release files itself, so the start carries no version and no path.
  if (row.class === 'interrupted-release' && row.release?.resume === true && RC_VERSION.test(row.release.version ?? '')) {
    return startTask(RESUME_TASK);
  }
  // Docker and the Home Stretch agent come back through the existing redeploy task (it starts Docker Desktop and the agent).
  if (row.class === 'dependency-down' && row.recoveryTask === REDEPLOY_TASK) return startTask(REDEPLOY_TASK);
  if (row.class === 'dependency-down' && row.recoveryTask === DASHBOARD_TASK) return startTask(DASHBOARD_TASK);
  // Installed watchdog files differ from develop (the runtime): reinstall from the runtime; the next run re-hashes them.
  if (row.class === 'hash-drift') return startTask(REFRESH_TASK);
  // Not for 'cleanup-ineffective': there the cleanup ran, and what is left may not be deleted.
  if (row.class === 'cleanup-stopped' && !row.waiting) return startTask(STORAGE_TASK);
  if (row.class === 'cleanup-outdated') return MAINT_INSTALL;
  return null;
}
