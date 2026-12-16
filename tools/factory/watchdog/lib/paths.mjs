import os from 'node:os';
import path from 'node:path';
import { parseArgs, requireValid } from '../../lib/cli-util.mjs';

const locations = {
  'state-dir': 'stateDir', 'claude-home': 'claudeHome', 'desktop-root': 'desktopRoot',
  'temp-root': 'tempRoot',
};

export function buildPaths(args = [], env = process.env, clock = Date.now) {
  const options = { act: 'flag', json: 'flag', once: 'flag', now: 'value' };
  for (const flag of Object.keys(locations)) options[flag] = 'value';
  const { values } = parseArgs(args, options, [0]);
  requireValid(values.root === undefined, 'Unknown option: --root');
  const local = () => env.LOCALAPPDATA || path.join(os.homedir(), 'AppData', 'Local');
  const defaults = {
    claudeHome: () => path.join(os.homedir(), '.claude'),
    desktopRoot: () => path.join(local(), 'Claude-Data'),
    tempRoot: os.tmpdir,
    stateDir: () => path.join(local(), 'Unravis', 'factory'),
  };
  const overrides = {};
  for (const [flag, key] of Object.entries(locations)) {
    const value = values[flag] ?? env['WATCHDOG_' + flag.replaceAll('-', '_').toUpperCase()] ?? defaults[key]();
    requireValid(value.trim().length > 0, `Empty --${flag}`);
    overrides[key] = path.resolve(value);
  }
  const timestamp = values.now ?? env.WATCHDOG_NOW;
  const fixed = timestamp === undefined ? undefined : Date.parse(timestamp);
  requireValid(fixed === undefined || (Number.isFinite(fixed) &&
    /^\d{4}-\d\d-\d\d(?:T\d\d:\d\d(?::\d\d(?:\.\d+)?)?(?:Z|[+-]\d\d:\d\d))?$/u.test(timestamp)),
  'Invalid --now timestamp');
  const stallMinutes = Number(env.WATCHDOG_STALL_MINUTES ?? 45);
  requireValid(Number.isFinite(stallMinutes) && stallMinutes > 0, 'Invalid WATCHDOG_STALL_MINUTES');
  return {
    ...overrides, now: fixed === undefined ? clock : () => fixed, stallMinutes,
    hostDomain: env.WATCHDOG_HOST_DOMAIN ?? `win32:${os.hostname().toLowerCase()}`,
    act: values.act === true, json: values.json === true,
  };
}
