import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import { fileURLToPath } from 'node:url';
import { actorAllowed, effectiveLevel, isPaused, runCommand } from '../lib/control.mjs';

const launcher = fileURLToPath(new URL('../tasklog/hidden-launch.vbs', import.meta.url));
const allowFile = fileURLToPath(new URL('../actors/check-allow.json', import.meta.url));
const positive = (value) => Number.isSafeInteger(value) && value > 0;
const absoluteFile = (file) => {
  try { return typeof file === 'string' && path.isAbsolute(file) && fs.statSync(file).isFile(); }
  catch { return false; }
};
const refused = (reason) => Object.assign(new Error(reason), { code: 'FACTORY_NOT_SUBMITTED' });

function settings(file) {
  try { return JSON.parse(fs.readFileSync(file, 'utf8')); } catch { return null; }
}

function allowed(spec) {
  try {
    const list = JSON.parse(fs.readFileSync(allowFile, 'utf8')).commands;
    return Array.isArray(list) && list.some((entry) => entry.enabled !== false &&
      entry.command === spec.command && Array.isArray(entry.args) &&
      JSON.stringify(entry.args) === JSON.stringify(spec.args));
  } catch { return false; }
}

function validSpec(spec, root, capMs) {
  return spec && spec.shell === false && spec.readOnly === true && spec.writeTools === false &&
    spec.windowsHide === true && spec.cwd === path.resolve(root) &&
    positive(spec.timeoutMs) && spec.timeoutMs <= capMs && positive(spec.maxBytes) &&
    spec.maxBytes <= 65536 && typeof spec.authorize === 'function' &&
    spec.env && typeof spec.env === 'object' && !Array.isArray(spec.env) &&
    allowed(spec);
}

// Reservations are charged at the full per-job limit, even after failure or a
// crash. A stranded lock is unknown, not permission to spend the budget again.
function reserve(dir, month, seconds, tokens, limits) {
  fs.mkdirSync(dir, { recursive: true, mode: 0o700 });
  const lock = path.join(dir, 'pc-budget.lock');
  try { fs.mkdirSync(lock); } catch { throw refused('monthly budget unavailable'); }
  try {
    const file = path.join(dir, `pc-budget-${month}.json`);
    let used = { seconds: 0, tokens: 0 };
    try { used = JSON.parse(fs.readFileSync(file, 'utf8')); }
    catch (error) { if (error.code !== 'ENOENT') throw refused('monthly budget unavailable'); }
    if (!Number.isSafeInteger(used.seconds) || used.seconds < 0 ||
        !Number.isSafeInteger(used.tokens) || used.tokens < 0 ||
        used.seconds + seconds > limits.monthSeconds || used.tokens + tokens > limits.monthTokens) {
      throw refused('monthly cap reached or unknown');
    }
    const next = { seconds: used.seconds + seconds, tokens: used.tokens + tokens };
    const temp = path.join(lock, 'budget.json');
    fs.writeFileSync(temp, `${JSON.stringify(next)}\n`, { flag: 'wx', mode: 0o600, flush: true });
    fs.renameSync(temp, file);
  } finally {
    try { fs.unlinkSync(path.join(lock, 'budget.json')); } catch { /* renamed or not created */ }
    fs.rmdirSync(lock);
  }
}

// The backend is an explicitly supplied trusted isolation boundary, not a
// generic spawn function. It must enforce the exact check, token ceiling,
// windowless launch and tree termination. No such backend is installed by
// default: Claude's CLI does not expose a total token limit or an exact-command
// sandbox, and a model's text is not evidence that a command ran.
export function createPcTransport({
  root = process.cwd(), env = process.env, run = runCommand, now = Date.now,
  settingsPath = path.join(env.LOCALAPPDATA || path.join(os.homedir(), 'AppData', 'Local'),
    'Unravis', 'factory', 'config.json'),
  wrapperPath, launcherPath = launcher, backend,
  setTimer = setTimeout, clearTimer = clearTimeout,
} = {}) {
  root = path.resolve(root);
  const local = env.LOCALAPPDATA || path.join(os.homedir(), 'AppData', 'Local');
  const configuration = () => {
    const config = settings(settingsPath);
    const value = { wrapper: wrapperPath ?? config?.wrapperPath, keyFile: config?.keyFilePath, limits: config?.pcCaps };
    const { wrapper, keyFile, limits } = value;
    return absoluteFile(wrapper) && absoluteFile(keyFile) && absoluteFile(launcherPath) &&
      path.isAbsolute(local) && positive(limits?.jobSeconds) && positive(limits?.jobTokens) &&
      positive(limits?.monthSeconds) && positive(limits?.monthTokens) &&
      limits.jobSeconds <= limits.monthSeconds && limits.jobTokens <= limits.monthTokens &&
      limits.jobSeconds <= Math.floor(2147483647 / 1000) ? value : null;
  };
  const authority = () => !isPaused(env) && effectiveLevel({ root, run }) >= 2 && actorAllowed(env, 'dispatch') && !isPaused(env);
  const requirements = (spec, config) => ({
    launcherPath, wrapperPath: config.wrapper, command: spec.command, args: [...spec.args],
    cwd: spec.cwd, timeoutMs: spec.timeoutMs, maxBytes: spec.maxBytes,
    maxTokens: config.limits.jobTokens, shell: false, readOnly: true, writeTools: false,
    windowsHide: true, killTree: true,
  });
  const capable = async (spec, config) => {
    if (!config || !validSpec(spec, root, config.limits.jobSeconds * 1000) ||
        typeof backend?.canEnforce !== 'function' || typeof backend?.start !== 'function') return false;
    try { return await backend.canEnforce(requirements(spec, config)) === true; } catch { return false; }
  };
  return {
    kind: 'pc',
    async canEnforce(spec) { return capable(spec, configuration()); },
    async run(spec) {
      const config = configuration();
      if (!config || !validSpec(spec, root, config.limits.jobSeconds * 1000)) throw refused('PC isolation unavailable');
      if (!authority() || spec.authorize() !== true) throw refused('authority unavailable');
      if (!await capable(spec, config) || JSON.stringify(config) !== JSON.stringify(configuration())) {
        throw refused('PC isolation unavailable');
      }
      if (!authority() || spec.authorize() !== true) throw refused('authority unavailable');
      const time = now();
      if (!Number.isSafeInteger(time) || !Number.isFinite(new Date(time).getTime())) throw refused('clock unavailable');
      const month = new Date(time).toISOString().slice(0, 7);
      reserve(path.join(local, 'Unravis', 'factory'), month, Math.ceil(spec.timeoutMs / 1000),
        config.limits.jobTokens, config.limits);
      if (!authority() || spec.authorize() !== true ||
          JSON.stringify(config) !== JSON.stringify(configuration())) throw refused('authority unavailable');
      // Only these variables cross the boundary; neither inherited credentials
      // nor caller-supplied environment extensions are forwarded.
      const childEnv = {};
      for (const name of ['PATH', 'SystemRoot', 'HOME', 'USERPROFILE']) {
        const key = Object.keys(spec.env).find((entry) => entry.toUpperCase() === name.toUpperCase());
        if (key && typeof spec.env[key] === 'string' && !spec.env[key].includes('\0')) childEnv[key] = spec.env[key];
      }
      childEnv.CLAUDE_API_KEY_FILE = config.keyFile;
      const job = backend.start({ ...requirements(spec, config), env: childEnv,
        authorize: () => authority() && spec.authorize() === true &&
          JSON.stringify(config) === JSON.stringify(configuration()),
        wrapperArgs: ['-p', '--bare', '--strict-mcp-config', '--tools', ''] });
      if (!job || typeof job.killTree !== 'function' || !job.completion ||
          typeof job.completion.then !== 'function') throw new Error('invalid PC backend');
      let timer;
      try {
        const timeout = Symbol('timeout');
        const result = await Promise.race([job.completion, new Promise((resolve) => {
          timer = setTimer(() => resolve(timeout), spec.timeoutMs);
        })]);
        if (result === timeout) {
          throw new Error('PC job timed out');
        }
        if (!authority() || spec.authorize() !== true) throw new Error('authority unavailable');
        if (!result || !Number.isInteger(result.status) || typeof result.stdout !== 'string' ||
            typeof result.stderr !== 'string' ||
            Buffer.byteLength(result.stdout) + Buffer.byteLength(result.stderr) > spec.maxBytes) {
          throw new Error('invalid PC result');
        }
        return result;
      } catch (error) {
        await job.killTree();
        throw error;
      } finally { if (timer !== undefined) clearTimer(timer); }
    },
  };
}
