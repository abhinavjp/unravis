// Worker launcher (BL-1238). Runs ONLY as the restricted worker account: the elevated installer (Install-WorkerIsolation.ps1)
// registers the task \Unravis\Unravis-Worker with that account as its principal (password logon: Windows keeps the random password as an LSA secret) and copies
// this file to <root>\runtime, where the worker can read but not write. Each run claims at most one request and exits.
//
//   <root>\inbox      requests the owner's runner writes (<jobId>.json, <id>.bundle); the worker reads only
//   <root>\workspace  the worker's own clones (one per packet), made from the inbox bundle; never the owner's repository
//   <root>\outbox     everything the worker writes back: jobs\<jobId>\{job,heartbeat,done}.json, log.txt, work.bundle, probe.json
//   <root>\home       the worker's HOME, Claude config and its own dedicated Claude credential (claude.env); nobody else reads it
//
// Nothing here receives the owner's environment: the task runs under the worker's own logon, and every child gets an environment
// built from worker.json, never inherited. Kinds are fixed: implement (clone, claude, bundle the commits), prepush (the
// repository's tools/ci/prepush.sh at the head the owner checked), probe (probe.mjs), usage (one fixed one-word claude call whose
// rate_limit_event lines go straight to the owner's loopback socket, never to a file). Anything else is refused.
import fs from 'node:fs';
import path from 'node:path';
import net from 'node:net';
import os from 'node:os';
import { spawn, spawnSync } from 'node:child_process';
import { pathToFileURL } from 'node:url';

export const JOB_ID = /^rp-[a-z0-9-]{1,60}\.(?:implement|prepush)\.\d{1,4}$|^probe\.\d{1,16}$|^usage\.\d{1,16}$/u;
const BRANCH = /^claude\/[a-z0-9][a-z0-9._-]{0,80}-factory$/u;
const SHA = /^[0-9a-f]{40}$/u;
const SECRET_NAMES = new Set(['ANTHROPIC_API_KEY', 'CLAUDE_CODE_OAUTH_TOKEN']);
// From the worker's own logon environment, never values that name a profile or carry a credential.
const SYSTEM_KEEP = ['SYSTEMROOT', 'WINDIR', 'COMSPEC', 'PATHEXT', 'NUMBER_OF_PROCESSORS', 'PROCESSOR_ARCHITECTURE', 'OS', 'PROGRAMDATA',
  'PROGRAMFILES', 'PROGRAMFILES(X86)', 'COMMONPROGRAMFILES'];

/** worker.json, written by the installer next to this file: { root, account, sid, home, path[], claude, git, bash, node }. */
export function loadConfig(runtimeDir) {
  const cfg = JSON.parse(fs.readFileSync(path.join(runtimeDir, 'worker.json'), 'utf8'));
  for (const key of ['root', 'home', 'claude', 'git', 'bash', 'node']) {
    if (typeof cfg[key] !== 'string' || !path.isAbsolute(cfg[key])) throw new Error(`worker.json: ${key} must be an absolute path`);
  }
  if (!Array.isArray(cfg.path) || cfg.path.some((p) => typeof p !== 'string' || !path.isAbsolute(p))) throw new Error('worker.json: path must list absolute folders');
  return cfg;
}

/** The worker's own Claude credential (one dedicated API key or token), from <home>\claude.env. Other names are ignored. */
export function readSecrets(home) {
  let text = '';
  try { text = fs.readFileSync(path.join(home, 'claude.env'), 'utf8'); } catch { return {}; }
  const out = {};
  for (const line of text.split(/\r?\n/u)) {
    const m = /^([A-Z_]+)=(.+)$/u.exec(line.trim());
    if (m && SECRET_NAMES.has(m[1])) out[m[1]] = m[2];
  }
  return out;
}

const GIT_CONFIG = '[user]\n\tname = Unravis factory worker\n\temail = factory-worker@unravis.invalid\n[core]\n\tfsmonitor = false\n';

/** A new, empty profile folder for one job, so nothing an earlier job left (Claude settings, Git config, build caches) is read by this one. */
export function freshHome(cfg) {
  const parent = path.join(cfg.home, 'jobs');
  fs.mkdirSync(parent, { recursive: true });
  const home = fs.mkdtempSync(path.join(parent, 'job-'));
  fs.mkdirSync(path.join(home, 'tmp'));
  fs.writeFileSync(path.join(home, '.gitconfig'), GIT_CONFIG);
  return home;
}

/** The processes to end, from `pid parent path` lines: everything of the account except this launcher and its own console host. */
export function leftoversOf(text, { self, windir }) {
  const consoleHost = path.win32.join(windir, 'System32', 'conhost.exe').toLowerCase();
  const out = [];
  for (const line of String(text).split(/\r?\n/u)) {
    const m = /^(\d+) (\d+) ?(.*)$/u.exec(line.trim());
    if (!m || Number(m[1]) === self) continue;
    if (Number(m[2]) === self && m[3].toLowerCase() === consoleHost) continue;
    out.push(Number(m[1]));
  }
  return out;
}

/**
 * Ends what earlier jobs left running in the worker account. Refuses to act in any other account. Returns a problem or null.
 * Limit: a program that takes away all access to itself shows no owner, exactly like a Windows service (tried on 24 Dec 2026 with this
 * query and with WTSEnumerateProcesses), so it is not seen here. WORKER-ISOLATION.md says why that changes nothing the owner relies on.
 */
export function endLeftovers(cfg, { list = null, kill = (pid) => process.kill(pid), user = os.userInfo().username, self = process.pid } = {}) {
  if (!cfg.account || user.toLowerCase() !== cfg.account.toLowerCase()) return 'not running as the worker account';
  const windir = process.env.SystemRoot ?? 'C:\\Windows';
  const script = '$me=[Security.Principal.WindowsIdentity]::GetCurrent().User.Value; Get-CimInstance Win32_Process | Where-Object { $_.ProcessId -ne $PID } | ForEach-Object {'
    + ' $o=Invoke-CimMethod -InputObject $_ -MethodName GetOwnerSid -ErrorAction SilentlyContinue; if ($o.Sid -eq $me) { "$($_.ProcessId) $($_.ParentProcessId) $($_.ExecutablePath)" } }';
  const read = list ?? (() => {
    const r = spawnSync(path.join(windir, 'System32', 'WindowsPowerShell', 'v1.0', 'powershell.exe'), ['-NoProfile', '-NonInteractive', '-Command', script],
      { encoding: 'utf8', windowsHide: true, timeout: 120_000 });
    return r.status === 0 ? r.stdout : null;
  });
  for (let round = 0; round < 3; round++) {
    const text = read();
    // This launcher is always in its own list; without it the list cannot be trusted.
    if (text === null || !new RegExp(`^${self} `, 'mu').test(text)) return 'the running programs could not be listed';
    const left = leftoversOf(text, { self, windir });
    if (!left.length) return null;
    for (const pid of left) try { kill(pid); } catch { /* already gone, or seen again in the next round */ }
  }
  return 'programs of an earlier job are still running';
}

/** Environment for a worker child: built from worker.json, not inherited. Secrets only where the kind needs Claude. */
export function workerEnv(cfg, from = process.env, secrets = {}) {
  const env = {};
  const upper = Object.fromEntries(Object.entries(from).map(([k, v]) => [k.toUpperCase(), v]));
  for (const name of SYSTEM_KEEP) if (upper[name] !== undefined) env[name] = upper[name];
  const home = cfg.home;
  Object.assign(env, {
    PATH: cfg.path.join(path.delimiter), HOME: home, USERPROFILE: home, HOMEDRIVE: path.parse(home).root.replace(/[\\/]$/u, ''),
    HOMEPATH: home.slice(path.parse(home).root.length - 1), APPDATA: path.join(home, 'AppData', 'Roaming'),
    LOCALAPPDATA: path.join(home, 'AppData', 'Local'), TEMP: path.join(home, 'tmp'), TMP: path.join(home, 'tmp'),
    USERNAME: cfg.account ?? 'unravis-worker', CLAUDE_CONFIG_DIR: path.join(home, '.claude'),
    GIT_TERMINAL_PROMPT: '0', GCM_INTERACTIVE: 'never', GH_PROMPT_DISABLED: '1', GIT_CONFIG_NOSYSTEM: '1', DISABLE_AUTOUPDATER: '1',
    GIT_CONFIG_GLOBAL: path.join(home, '.gitconfig'),
    // No credential helper: even a missed rule cannot push over HTTPS.
    GIT_CONFIG_COUNT: '1', GIT_CONFIG_KEY_0: 'credential.helper', GIT_CONFIG_VALUE_0: '',
  });
  for (const [name, value] of Object.entries(secrets)) if (SECRET_NAMES.has(name)) env[name] = value;
  return env;
}

/** A request is data the owner's runner wrote; it is checked again here before anything runs. Returns a problem or null. */
export function requestProblem(request, jobId) {
  if (!request || typeof request !== 'object') return 'request unreadable';
  if (!JOB_ID.test(jobId) || request.jobId !== jobId) return 'job id mismatch';
  if (!['implement', 'prepush', 'probe', 'usage'].includes(request.kind)) return 'kind refused';
  if (request.kind === 'usage') {
    return jobId.startsWith('usage.') && Number.isInteger(request.port) && request.port >= 1024 && request.port <= 65535 && /^[a-f0-9]{32}$/u.test(request.nonce ?? '')
      ? null : 'usage request refused';
  }
  if (request.kind === 'probe') return jobId.startsWith('probe.') ? null : 'probe id mismatch';
  if (!/^rp-[a-z0-9-]{1,60}$/u.test(request.id ?? '') || !jobId.startsWith(`${request.id}.${request.kind}.`)) return 'packet id mismatch';
  if (!BRANCH.test(request.branch ?? '')) return 'branch name refused';
  if (request.kind === 'implement') {
    if (request.bundle !== `${request.id}.bundle`) return 'bundle name refused';
    const argv = request.claude;
    if (!Array.isArray(argv) || argv[0] !== 'claude' || argv.some((a) => typeof a !== 'string')) return 'claude command refused';
    if (argv.some((a) => /^--(?:dangerously-skip-permissions|add-dir|settings|mcp-config|permission-mode=bypass)/u.test(a))
      || argv.includes('bypassPermissions') || argv.includes('auto')) return 'claude option refused';
    return null;
  }
  if (request.kind === 'prepush') return SHA.test(request.head ?? '') ? null : 'head refused';
  return 'kind refused';
}

const USAGE_TOOLS_DENIED = ['Bash', 'Edit', 'Write', 'NotebookEdit', 'WebFetch', 'WebSearch', 'Task', 'TodoWrite'];
export const MAX_USAGE_STDOUT = 1024 * 1024;
export const MAX_USAGE_WIRE = 64 * 1024;

/** The fixed usage command: the request supplies nothing but a port and a nonce. */
export const usageArgv = (cfg) => [cfg.claude, '-p', '--output-format', 'stream-json', '--verbose', '--max-turns', '1', '--permission-mode', 'plan',
  '--allowedTools', 'Read', '--disallowedTools', ...USAGE_TOOLS_DENIED, '--setting-sources', 'user', '--strict-mcp-config', 'Reply with the single word: ok'];

/**
 * Runs argv with its stdout on a pipe this process owns. Returns { code, lines }: only lines naming a rate_limit_event, at most
 * MAX_USAGE_WIRE bytes in all; the rest of stdout (bounded to MAX_USAGE_STDOUT) is dropped in memory and never written anywhere.
 */
export function captureUsage(argv, { cwd, env, timeoutMs, maxStdout = MAX_USAGE_STDOUT, maxWire = MAX_USAGE_WIRE }) {
  return new Promise((resolve) => {
    let child;
    try { child = spawn(argv[0], argv.slice(1), { cwd, env, stdio: ['ignore', 'pipe', 'ignore'], windowsHide: true }); } catch { resolve({ code: 127, lines: [] }); return; }
    let seen = 0, wire = 0, pending = '';
    const lines = [];
    const take = (line) => { if (line.includes('"rate_limit_event"') && wire + line.length + 1 <= maxWire) { lines.push(line); wire += line.length + 1; } };
    child.stdout.on('data', (chunk) => {
      if (seen >= maxStdout) return;
      seen += chunk.length;
      pending += chunk.toString('utf8');
      const parts = pending.split(/\r?\n/u);
      pending = parts.pop().slice(0, 16 * 1024);
      for (const line of parts) take(line);
    });
    const timer = timeoutMs ? setTimeout(() => {
      if (process.platform === 'win32') spawnSync('taskkill', ['/T', '/F', '/PID', String(child.pid)], { windowsHide: true });
      else child.kill('SIGKILL');
    }, timeoutMs) : null;
    child.on('error', () => {});
    child.on('close', (code) => { if (timer) clearTimeout(timer); take(pending); resolve({ code: code ?? 1, lines }); });
  });
}

/** Sends the nonce and the captured lines to the owner's loopback socket. */
export function sendUsage(port, nonce, lines, { timeoutMs = 10_000 } = {}) {
  return new Promise((resolve) => {
    const socket = net.connect({ host: '127.0.0.1', port });
    const done = (ok) => { socket.destroy(); resolve(ok); };
    socket.setTimeout(timeoutMs, () => done(false));
    socket.on('error', () => done(false));
    socket.on('connect', () => socket.end(`${nonce}\n${lines.join('\n')}\n`, () => done(true)));
  });
}

function exec(argv, { cwd, env, log, timeoutMs }) {
  return new Promise((resolve) => {
    let child;
    try { child = spawn(argv[0], argv.slice(1), { cwd, env, stdio: ['ignore', log, log], windowsHide: true }); } catch (error) {
      fs.writeSync(log, `could not start ${argv[0]}: ${error.message}\n`); resolve(127); return;
    }
    const timer = timeoutMs ? setTimeout(() => {
      fs.writeSync(log, `timed out after ${timeoutMs} ms\n`);
      if (process.platform === 'win32') spawnSync('taskkill', ['/T', '/F', '/PID', String(child.pid)], { windowsHide: true });
      else child.kill('SIGKILL');
    }, timeoutMs) : null;
    child.on('error', (error) => { fs.writeSync(log, `${error.message}\n`); });
    child.on('close', (code) => { if (timer) clearTimeout(timer); resolve(code ?? 1); });
  });
}

const capture = (argv, cwd, env) => {
  const r = spawnSync(argv[0], argv.slice(1), { cwd, env, encoding: 'utf8', windowsHide: true, timeout: 120_000 });
  return r.status === 0 ? r.stdout.trim() : null;
};

const USAGE_MAX_AGE_MS = 2 * 60_000;

/** Runs one request; returns the done record. `run` and `read` are seams for tests. */
export async function runRequest(request, cfg, options = {}) {
  const { log, run = exec, read = capture, from = process.env, runtimeDir } = options;
  const home = freshHome(cfg);
  const jobCfg = { ...cfg, home };
  const env = workerEnv(jobCfg, from);
  try {
  if (request.kind === 'probe') {
    const code = await run([cfg.node, path.join(runtimeDir, 'probe.mjs')], { cwd: runtimeDir, env, log, timeoutMs: 10 * 60_000 });
    return { status: code === 0 ? 'passed' : 'failed', code };
  }
  if (request.kind === 'usage') {
    // Requests wait their turn behind a long job. The owner's side stopped listening after a minute, so an old one is not worth a Claude call.
    if (!((options.now ?? Date.now()) - Number(request.jobId.split('.')[1]) <= USAGE_MAX_AGE_MS)) return { status: 'failed', code: 0, reason: 'the usage request is too old' };
    const claudeEnv = { ...env, ...workerEnv(jobCfg, from, readSecrets(cfg.home)) };
    const probe = options.capture ?? captureUsage;
    const { code, lines } = await probe(usageArgv(cfg), { cwd: home, env: claudeEnv, timeoutMs: 3 * 60_000 });
    const sent = lines.length ? await (options.send ?? sendUsage)(request.port, request.nonce, lines) : false;
    return { status: sent ? 'passed' : 'failed', code, ...(sent ? {} : { reason: lines.length ? 'the owner socket was not reachable' : 'no rate_limit_event' }) };
  }
  const ws = path.join(cfg.root, 'workspace', request.id);
  const git = (...args) => [cfg.git, '-c', 'core.fsmonitor=false', '-C', ws, ...args];
  if (request.kind === 'implement') {
    // Claude also reads settings from the folders above the workspace, and an earlier job could have made this item's folder first.
    fs.mkdirSync(path.dirname(ws), { recursive: true });
    for (const name of fs.readdirSync(path.dirname(ws))) {
      if (!/^rp-[a-z0-9-]{1,60}$/u.test(name) || (name === request.id && request.jobId.endsWith('.implement.1'))) fs.rmSync(path.join(path.dirname(ws), name), { recursive: true, force: true, maxRetries: 3 });
    }
    if (!fs.existsSync(path.join(ws, '.git'))) {
      const bundle = path.join(cfg.root, 'inbox', request.bundle);
      for (const argv of [[cfg.git, 'init', '-q', '-b', 'develop', ws],
        git('fetch', '--no-tags', bundle, '+refs/remotes/origin/develop:refs/remotes/origin/develop'),
        git('switch', '-q', '-c', request.branch, 'origin/develop')]) {
        const code = await run(argv, { cwd: cfg.root, env, log, timeoutMs: 10 * 60_000 });
        if (code !== 0) return { status: 'failed', code, reason: 'workspace could not be prepared' };
      }
    }
    const claudeEnv = { ...env, ...workerEnv(jobCfg, from, readSecrets(cfg.home)) };
    const code = await run([cfg.claude, ...request.claude.slice(1)], { cwd: ws, env: claudeEnv, log,
      timeoutMs: Math.min(240, Math.max(5, request.timeoutMinutes ?? 120)) * 60_000 });
    if (code !== 0) return { status: 'failed', code, reason: 'claude exited non-zero' };
    if (read(git('status', '--porcelain', '--untracked-files=all'), ws, env) !== '') return { status: 'failed', code: 0, reason: 'uncommitted changes left' };
    const count = read(git('rev-list', '--count', `origin/develop..refs/heads/${request.branch}`), ws, env);
    if (count === null) return { status: 'failed', code: 0, reason: 'branch unreadable' };
    if (count === '0') return { status: 'no-change', code: 0 };
    const head = read(git('rev-parse', `refs/heads/${request.branch}`), ws, env);
    const out = path.join(cfg.root, 'outbox', 'jobs', request.jobId, 'work.bundle');
    const bundled = await run(git('bundle', 'create', out, `origin/develop..refs/heads/${request.branch}`), { cwd: ws, env, log, timeoutMs: 10 * 60_000 });
    return bundled === 0 && head ? { status: 'passed', code: 0, head } : { status: 'failed', code: bundled, reason: 'bundle failed' };
  }
  // prepush: only at the head the owner checked, in a clean tree; no Claude credential in its environment.
  const head = read(git('rev-parse', 'HEAD'), ws, env);
  if (head !== request.head) return { status: 'failed', code: 0, reason: 'workspace head differs from the checked head' };
  if (read(git('status', '--porcelain', '--untracked-files=all'), ws, env) !== '') return { status: 'failed', code: 0, reason: 'workspace not clean' };
  const code = await run([cfg.bash, 'tools/ci/prepush.sh'], { cwd: ws, env, log, timeoutMs: 90 * 60_000 });
  return { status: code === 0 ? 'passed' : 'failed', code, head };
  } finally {
    try { fs.rmSync(home, { recursive: true, force: true, maxRetries: 3 }); } catch { /* a later job never reads it */ }
  }
}

const writeAtomic = (file, value) => {
  const temp = `${file}.${process.pid}.tmp`;
  fs.writeFileSync(temp, `${JSON.stringify(value, null, 2)}\n`);
  fs.renameSync(temp, file);
};

/** Claims the oldest unclaimed request (mkdir is the claim) and runs it. Returns the job id or null. */
export async function launchOne(runtimeDir, options = {}) {
  const cfg = options.cfg ?? loadConfig(runtimeDir);
  const inbox = path.join(cfg.root, 'inbox');
  const jobs = path.join(cfg.root, 'outbox', 'jobs');
  fs.mkdirSync(jobs, { recursive: true });
  const names = fs.readdirSync(inbox).filter((n) => n.endsWith('.json')).sort();
  for (const name of names) {
    const jobId = name.slice(0, -5);
    if (!JOB_ID.test(jobId)) continue;
    const dir = path.join(jobs, jobId);
    try { fs.mkdirSync(dir); } catch { continue; }
    const startedAt = new Date().toISOString();
    let request = null;
    try { request = JSON.parse(fs.readFileSync(path.join(inbox, name), 'utf8')); } catch { /* refused below */ }
    writeAtomic(path.join(dir, 'job.json'), { jobId, kind: request?.kind ?? null, startedAt, pid: process.pid });
    const beat = () => writeAtomic(path.join(dir, 'heartbeat.json'), { at: new Date().toISOString(), pid: process.pid });
    beat();
    const timer = setInterval(beat, 10_000);
    const log = fs.openSync(path.join(dir, 'log.txt'), 'a');
    let done;
    try {
      const problem = requestProblem(request, jobId);
      const end = options.endLeftovers ?? endLeftovers;
      // Before every kind of job: a program left running could also answer a usage or probe request with its own numbers.
      // The task runs one launcher at a time (Install-WorkerIsolation.ps1), so nothing ended here belongs to another job.
      const left = problem ? null : end(cfg);
      done = problem ? { status: 'failed', code: 2, reason: `request refused: ${problem}` }
        : left ? { status: 'failed', code: 1, reason: left }
          : await runRequest(request, cfg, { log, runtimeDir, ...options });
      if (!problem && !left) end(cfg);
    } catch (error) { done = { status: 'failed', code: 1, reason: error.message }; }
    clearInterval(timer);
    fs.closeSync(log);
    writeAtomic(path.join(dir, 'done.json'), { ...done, jobId, startedAt, finishedAt: new Date().toISOString() });
    return jobId;
  }
  return null;
}

if (process.argv[1] && import.meta.url === pathToFileURL(path.resolve(process.argv[1])).href) {
  await launchOne(path.dirname(path.resolve(process.argv[1])));
}
