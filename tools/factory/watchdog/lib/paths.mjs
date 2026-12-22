import os from 'node:os';
import path from 'node:path';
import { parseArgs, requireValid } from '../../lib/cli-util.mjs';
import { defaultReleaseData } from './release-resume.mjs';

const locations = {
  'state-dir': 'stateDir', 'claude-home': 'claudeHome', 'desktop-root': 'desktopRoot',
  'temp-root': 'tempRoot',
};
// Interrupted-release recovery is off unless a repository folder is given (the installer passes the main checkout). The release data
// folder defaults to the one Release.ps1 uses (UNRAVIS_RELEASE_DATA, else %LOCALAPPDATA%\Unravis\release).
const releaseFlags = ['release-repo', 'release-data', 'deps', 'rcslot-dir', 'ci-store'];

export function buildPaths(args = [], env = process.env, clock = Date.now) {
  const options = { act: 'flag', json: 'flag', once: 'flag', now: 'value' };
  for (const flag of [...Object.keys(locations), ...releaseFlags]) options[flag] = 'value';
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
  const releaseRepo = values['release-repo'] ?? env.WATCHDOG_RELEASE_REPO;
  requireValid(releaseRepo === undefined || releaseRepo.trim().length > 0, 'Empty --release-repo');
  const releaseData = values['release-data'] ?? env.WATCHDOG_RELEASE_DATA;
  requireValid(releaseData === undefined || releaseData.trim().length > 0, 'Empty --release-data');
  // A stub release script for the tests only: honoured solely together with WATCHDOG_TEST_MODE=1.
  const testScript = env.WATCHDOG_TEST_MODE === '1' && env.WATCHDOG_TEST_RELEASE_SCRIPT ? path.resolve(env.WATCHDOG_TEST_RELEASE_SCRIPT) : null;
  // BL-1212: dependencies to probe (comma list of lib/deps.mjs names); none unless asked (the installer passes them).
  const deps = (values.deps ?? env.WATCHDOG_DEPS ?? '').split(',').map((name) => name.trim()).filter(Boolean);
  // Release-stall detector and slot trigger (lib/release-stall.mjs): off unless the slot's state folder is given (the installer passes it).
  const rcslotDir = values['rcslot-dir'] ?? env.WATCHDOG_RCSLOT_DIR;
  requireValid(rcslotDir === undefined || rcslotDir.trim().length > 0, 'Empty --rcslot-dir');
  const ciStore = values['ci-store'] ?? env.UNRAVIS_CI_STORE ?? path.join(local(), 'Unravis', 'ci', 'store');
  return {
    ...overrides, deps, rcslotDir: rcslotDir === undefined ? null : path.resolve(rcslotDir), ciStore: path.resolve(ciStore), releaseRepo: releaseRepo === undefined ? null : path.resolve(releaseRepo),
    releaseData: releaseData === undefined ? defaultReleaseData(env) : path.resolve(releaseData), testScript, now: fixed === undefined ? clock : () => fixed, stallMinutes,
    hostDomain: env.WATCHDOG_HOST_DOMAIN ?? `win32:${os.hostname().toLowerCase()}`,
    act: values.act === true, json: values.json === true,
  };
}
