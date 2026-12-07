import { execFile } from 'node:child_process';
import { promisify } from 'node:util';

export const HOUSEKEEPING = 'Unravis-Housekeeping';
export const startTask = (name) => ['Start-ScheduledTask', ['-TaskName', name]];
const startHub = Object.freeze(['docker', Object.freeze(['start', 'fj-hub'])]);
const allowed = [startTask(HOUSEKEEPING), startHub];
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
      args[1] === HOUSEKEEPING) {
    return powershell(`Start-ScheduledTask -TaskName ${psLiteral(args[1])} -ErrorAction Stop`, RECOVERY_TIMEOUT, run);
  }
  if (cmd === startHub[0] && args.length === 2 && args.every((arg, index) => arg === startHub[1][index])) {
    return run(cmd, args, RECOVERY_TIMEOUT);
  }
  throw new BlockedAction('Recovery command is outside the built-in executor');
}

export class BlockedAction extends Error {}

export async function executeAction(action, execute = executeAllowed, allow = allowed) {
  if (!allow.some(([cmd, args]) => cmd === action[0] && args.length === action[1].length &&
      args.every((arg, index) => arg === action[1][index]))) {
    throw new BlockedAction('Recovery command is outside the allowlist');
  }
  await execute(...action);
}

export function recoveryFor(row, docker) {
  if (row.class === 'task-overdue' && row.subject.state === 'Ready') return startTask(row.subject.name);
  if (row.class === 'hub-unreachable' && docker === 'stopped') return startHub;
  return null;
}
