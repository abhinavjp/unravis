// Durable jobs (BL-1212): a long command runs under a small detached supervisor that outlives whoever started it (an AI session,
// a shell, the scheduled watchdog task). The supervisor writes job.json (command, cwd, revision, input hash, pids), refreshes
// heartbeat.json while the command runs, and writes done.json exactly once (exit code, finished time, artifacts) as its last act.
// A job whose supervisor died has a stale heartbeat and no done.json: the watchdog pass sees that and acts (lib/packets.mjs).
//
// On Windows the supervisor is created through WMI (Win32_Process.Create), so its parent is WmiPrvSE: it is outside the starter's
// process tree and Job Object, and neither a tree kill of the starter nor Task Scheduler ending its task takes it down.
import fs from 'node:fs';
import path from 'node:path';
import { createHash, randomUUID } from 'node:crypto';
import { execFile, execFileSync, spawn } from 'node:child_process';
import { promisify } from 'node:util';
import { fileURLToPath } from 'node:url';

export const JOB_ID = /^[a-z0-9][a-z0-9._-]{0,120}$/u;
export const DEFAULT_HEARTBEAT_MS = 10_000;
// A hung supervisor (alive but not beating) is stale after a minute; a dead one is seen at once through its pid (pidAlive).
export const DEFAULT_STALE_MS = 60_000;
export const DEFAULT_START_GRACE_MS = 2 * 60_000;
const LOG_TAIL = 16 * 1024;
const jobCli = fileURLToPath(new URL('../job.mjs', import.meta.url));

export class DuplicateJob extends Error {}

export const jobDir = (jobsDir, id) => path.join(jobsDir, id);

// Windows refuses to replace a file while another program (a reader, a virus scan) has it open: wait up to a second for it.
const WRITE_TRIES = 40;
export function writeAtomic(file, value) {
  const temp = `${file}.${randomUUID()}.tmp`;
  fs.writeFileSync(temp, JSON.stringify(value, null, 2) + '\n', { flag: 'wx' });
  for (let i = 0; ; i++) {
    try { fs.renameSync(temp, file); return; } catch (error) {
      if (i >= WRITE_TRIES || !['EPERM', 'EBUSY', 'EACCES'].includes(error.code)) { fs.rmSync(temp, { force: true }); throw error; }
      Atomics.wait(new Int32Array(new SharedArrayBuffer(4)), 0, 0, 25);
    }
  }
}

// Exactly one done.json ever: the hard link fails with EEXIST when another writer was first.
export function writeOnce(file, value) {
  const temp = `${file}.${randomUUID()}.tmp`;
  fs.writeFileSync(temp, JSON.stringify(value, null, 2) + '\n', { flag: 'wx' });
  try { fs.linkSync(temp, file); return true; } catch (error) {
    if (error.code === 'EEXIST') return false;
    throw error;
  } finally { fs.rmSync(temp, { force: true }); }
}

export function readJson(file) {
  try { return JSON.parse(fs.readFileSync(file, 'utf8')); } catch { return null; }
}

// Revision and input hash bind evidence to what it was produced from. The revision is the git HEAD of cwd (plus a marker when the
// tree has changes); the input hash covers the named input files and folders byte for byte, the revision and the command.
export function binding({ cwd, inputs = [], command = [] }) {
  let revision = null;
  try {
    revision = execFileSync('git', ['-C', cwd, 'rev-parse', 'HEAD'], { encoding: 'utf8', windowsHide: true, stdio: ['ignore', 'pipe', 'ignore'], timeout: 10_000 }).trim();
    // The content of uncommitted changes, not only their paths: editing an already modified file changes the revision too.
    const dirty = execFileSync('git', ['-C', cwd, 'diff', 'HEAD', '--binary'], { windowsHide: true, stdio: ['ignore', 'pipe', 'ignore'], timeout: 30_000, maxBuffer: 512 * 1024 * 1024 });
    if (dirty.length) revision += '+dirty:' + createHash('sha256').update(dirty).digest('hex').slice(0, 12);
  } catch { revision = null; }
  const hash = createHash('sha256');
  hash.update(JSON.stringify({ revision, command }));
  const files = [];
  const walk = (abs, rel) => {
    let stat;
    try { stat = fs.statSync(abs); } catch { files.push([rel, null]); return; }
    if (stat.isDirectory()) {
      for (const name of fs.readdirSync(abs).sort()) walk(path.join(abs, name), `${rel}/${name}`);
    } else files.push([rel, abs]);
  };
  for (const input of [...inputs].sort()) walk(path.resolve(cwd, input), input.replaceAll('\\', '/'));
  for (const [rel, abs] of files) {
    hash.update(`\0${rel}\0`);
    hash.update(abs === null ? 'missing' : fs.readFileSync(abs));
  }
  return { revision, inputHash: hash.digest('hex') };
}

// Windows command-line quoting (CommandLineToArgvW rules).
export function quoteArg(arg) {
  if (arg !== '' && !/[\s"]/u.test(arg)) return arg;
  return '"' + arg.replace(/(\\*)"/gu, '$1$1\\"').replace(/(\\+)$/u, '$1$1') + '"';
}

async function launchDetached(argv, cwd) {
  if (process.platform === 'win32') {
    const script = `$ErrorActionPreference='Stop'
$si = New-CimInstance -ClassName Win32_ProcessStartup -ClientOnly -Property @{ ShowWindow = [uint16]0 }
$r = Invoke-CimMethod -ClassName Win32_Process -MethodName Create -Arguments @{ CommandLine = $env:FACTORY_JOB_CMD; CurrentDirectory = $env:FACTORY_JOB_CWD; ProcessStartupInformation = $si }
if ($r.ReturnValue -ne 0) { throw "Win32_Process.Create returned $($r.ReturnValue)" }
[string]$r.ProcessId`;
    const { stdout } = await promisify(execFile)('powershell.exe', ['-NoProfile', '-NonInteractive', '-Command', script], {
      windowsHide: true, timeout: 30_000,
      env: { ...process.env, FACTORY_JOB_CMD: argv.map(quoteArg).join(' '), FACTORY_JOB_CWD: cwd },
    });
    const pid = Number(stdout.trim());
    if (!Number.isSafeInteger(pid) || pid <= 0) throw new Error('supervisor launch returned no process id');
    return pid;
  }
  const child = spawn(argv[0], argv.slice(1), { cwd, detached: true, stdio: 'ignore', windowsHide: true });
  child.unref();
  return child.pid;
}

/**
 * Start a job. Refuses (DuplicateJob) when a job with this id exists: an id is used once, so a command never runs twice under it.
 * The caller may exit at once; the supervisor carries on alone.
 */
export async function startJob({ jobsDir, id, command, cwd, revision = null, inputHash = null, timeoutMs = null,
  heartbeatMs = DEFAULT_HEARTBEAT_MS, artifacts = [], env = {}, kind = 'job', launch = launchDetached, inheritEnv = true, envKeep = [] }) {
  if (!JOB_ID.test(id)) throw new Error(`invalid job id: ${id}`);
  if (!Array.isArray(command) || !command.length || command.some((part) => typeof part !== 'string')) throw new Error('command must be a non-empty string array');
  fs.mkdirSync(jobsDir, { recursive: true });
  const dir = jobDir(jobsDir, id);
  try { fs.mkdirSync(dir); } catch (error) {
    if (error.code === 'EEXIST') throw new DuplicateJob(`job ${id} already exists`);
    throw error;
  }
  const record = {
    schema: 1, id, kind, command, cwd: path.resolve(cwd), revision, inputHash, timeoutMs, heartbeatMs, artifacts,
    env: { PATH: process.env.PATH ?? process.env.Path ?? '', ...env },
    // inheritEnv false: the command gets only the variables named in envKeep (taken from the supervisor's own environment when it
    // starts, so no value is written here) plus env. Used for AI workers: no GH_TOKEN, GITHUB_TOKEN or other credentials.
    ...(inheritEnv ? {} : { inheritEnv: false, envKeep }), createdAt: new Date().toISOString(), state: 'starting',
    supervisorPid: null, supervisorStartedAt: null, childPid: null, childStartedAt: null, log: 'log.txt',
  };
  writeAtomic(path.join(dir, 'job.json'), record);
  // The supervisor's own folder is the code's, not the work's: it never holds the work folder open.
  const pid = await launch([process.execPath, jobCli, 'supervise', '--jobs-dir', path.resolve(jobsDir), '--id', id], path.dirname(jobCli));
  return { id, dir, launcherPid: pid };
}

const resolveExe = (exe) => (exe === 'node' ? process.execPath : exe);

/** The environment a job's command runs with: everything (default), or only the kept names (case-insensitive) plus the record's env. */
export function commandEnv(record, from = process.env) {
  if (record.inheritEnv !== false) return { ...from, ...record.env };
  const keep = new Set((record.envKeep ?? []).map((name) => String(name).toUpperCase()));
  const env = {};
  for (const [name, value] of Object.entries(from)) if (keep.has(name.toUpperCase())) env[name] = value;
  return { ...env, ...record.env };
}

/** The supervisor's body. Runs the command once, keeps the heartbeat, writes done.json. */
export async function supervise(jobsDir, id) {
  const dir = jobDir(jobsDir, id);
  const file = path.join(dir, 'job.json');
  // A second supervisor for the same job (a duplicate launch) stops here: the lock is created once.
  try { fs.writeFileSync(path.join(dir, 'supervisor.lock'), String(process.pid), { flag: 'wx' }); } catch { return 3; }
  const record = readJson(file);
  if (!record || fs.existsSync(path.join(dir, 'done.json'))) return 3;
  const started = new Date();
  const log = fs.openSync(path.join(dir, record.log), 'a');
  const heartbeat = () => writeAtomic(path.join(dir, 'heartbeat.json'), { at: new Date().toISOString(), pid: process.pid });
  heartbeat();
  let child;
  try {
    child = spawn(resolveExe(record.command[0]), record.command.slice(1), {
      cwd: record.cwd, stdio: ['ignore', log, log], windowsHide: true, env: commandEnv(record),
    });
  } catch (error) {
    child = null;
    fs.writeSync(log, `could not start: ${error.message}\n`);
  }
  const childStarted = new Date();
  writeAtomic(file, { ...record, state: 'running', supervisorPid: process.pid, supervisorStartedAt: started.toISOString(),
    childPid: child?.pid ?? null, childStartedAt: childStarted.toISOString() });
  const timer = setInterval(heartbeat, record.heartbeatMs ?? DEFAULT_HEARTBEAT_MS);
  let timedOut = false;
  const result = await new Promise((resolve) => {
    if (!child) { resolve({ code: 127, signal: null, error: 'spawn failed' }); return; }
    let limit = null;
    if (Number.isFinite(record.timeoutMs) && record.timeoutMs > 0) {
      limit = setTimeout(() => { timedOut = true; killTree(child.pid); }, record.timeoutMs);
    }
    child.on('error', (error) => { clearTimeout(limit); resolve({ code: 127, signal: null, error: error.message }); });
    child.on('exit', (code, signal) => { clearTimeout(limit); resolve({ code, signal }); });
  });
  clearInterval(timer);
  fs.closeSync(log);
  const exitCode = result.code ?? null;
  writeOnce(path.join(dir, 'done.json'), {
    schema: 1, id, kind: record.kind, status: timedOut ? 'timeout' : exitCode === 0 ? 'passed' : 'failed', exitCode,
    signal: result.signal ?? null, error: result.error ?? null, revision: record.revision, inputHash: record.inputHash,
    startedAt: started.toISOString(), finishedAt: new Date().toISOString(),
    artifacts: (record.artifacts ?? []).map((name) => ({ path: name, exists: fs.existsSync(path.resolve(record.cwd, name)) })),
    by: 'supervisor',
  });
  // Completion is an event: a packet step's supervisor advances its packet at once (the next step starts within seconds), instead of
  // waiting for the next scheduled pass. A failure here is harmless: the one-minute pulse and the watchdog reconcile it.
  const packet = /^packet:([a-z0-9-]+):/u.exec(record.kind ?? '')?.[1];
  if (packet) {
    try {
      const { advanceNow } = await import('./packets.mjs');
      await advanceNow({ stateDir: path.dirname(path.resolve(jobsDir)), only: packet });
    } catch { /* reconciled by the next pass */ }
  }
  return 0;
}

export function killTree(pid) {
  if (!Number.isSafeInteger(pid) || pid <= 0) return false;
  try {
    if (process.platform === 'win32') {
      execFileSync('taskkill', ['/PID', String(pid), '/T', '/F'], { windowsHide: true, stdio: 'ignore', timeout: 15_000 });
    } else {
      try { process.kill(-pid, 'SIGKILL'); } catch { process.kill(pid, 'SIGKILL'); }
      // SIGKILL is delivered asynchronously: the process can still be running when kill() returns. Wait (up to 5 s) until it is gone
      // or a zombie, so "killed" means dead and the next look does not find it running.
      const until = Date.now() + 5_000;
      const pause = new Int32Array(new SharedArrayBuffer(4));
      while (pidAlive(pid) && Date.now() < until) Atomics.wait(pause, 0, 0, 20);
      return !pidAlive(pid);
    }
    return true;
  } catch {
    // The process may have died and been reaped between the caller's process lookup and this kill (ESRCH, or taskkill finding no
    // such process): gone counts as stopped. Only a process that is still there was not stopped.
    return !pidAlive(pid);
  }
}

/** Process start times in ms for the given pids; a pid that is not running is absent. Returns null when the lookup failed. */
export async function processStarts(pids) {
  pids = [...new Set(pids)].filter((pid) => Number.isSafeInteger(pid) && pid > 0);
  const starts = new Map();
  if (!pids.length) return starts;
  if (process.platform === 'win32') {
    try {
      const { stdout } = await promisify(execFile)('powershell.exe', ['-NoProfile', '-NonInteractive', '-Command',
        `@(Get-Process -Id ${pids.join(',')} -ErrorAction SilentlyContinue | ForEach-Object { try { "$($_.Id) $($_.StartTime.ToUniversalTime().ToString('o'))" } catch {} }) -join "\`n"`],
      { windowsHide: true, timeout: 15_000 });
      for (const line of stdout.split(/\r?\n/u)) {
        const [pid, at] = line.trim().split(' ');
        if (pid && Number.isFinite(Date.parse(at))) starts.set(Number(pid), Date.parse(at));
      }
      return starts;
    } catch { return null; }
  }
  try {
    const now = Date.now();
    const uptime = fs.readFileSync('/proc/uptime', 'utf8');
    for (const pid of pids) {
      try {
        const at = linuxStartMs(fs.readFileSync(`/proc/${pid}/stat`, 'utf8'), uptime, now);
        if (at !== null) starts.set(pid, at);
      } catch { /* not running */ }
    }
    return starts;
  } catch { return null; }
}

/**
 * Wall-clock start of a Linux process from /proc/<pid>/stat (starttime, clock ticks since boot) and /proc/uptime, both on the boot
 * clock. Not from /proc/stat btime: on a VM restored from a snapshot or after a clock step (GitHub's hosted runners) btime is off from
 * the wall clock by far more than the 15 s match window, and every process would look like a reused pid. Null for a zombie.
 */
export function linuxStartMs(statText, uptimeText, now) {
  const fields = statText.slice(statText.lastIndexOf(')') + 2).split(' ');
  if (fields[0] === 'Z') return null;
  const uptimeMs = Number.parseFloat(uptimeText) * 1000;
  const startTicks = Number(fields[19]);
  if (!Number.isFinite(uptimeMs) || !Number.isFinite(startTicks)) return null;
  return Math.round(now - (uptimeMs - startTicks * 10)); // USER_HZ is 100 on Linux
}

const matches = (starts, pid, recorded) => {
  const actual = starts?.get(pid);
  const at = Date.parse(recorded ?? '');
  // A reused pid starts later than the one recorded: only a start within 15 s of the record is the same process.
  return Number.isFinite(actual) && Number.isFinite(at) && Math.abs(actual - at) <= 15_000;
};

/** Pids worth looking up for the given job records (the job's own supervisor and command). */
export const jobPids = (records) => records.flatMap((r) => [r?.supervisorPid, r?.childPid]).filter((pid) => Number.isSafeInteger(pid));

// process.kill(pid, 0) only asks whether the pid exists (no signal is sent, on Windows too).
export function pidAlive(pid) {
  if (!Number.isSafeInteger(pid) || pid <= 0) return false;
  try { process.kill(pid, 0); } catch (error) { return error.code === 'EPERM'; }
  // On Linux a killed process stays a zombie until its parent reaps it: that is not a live worker.
  if (process.platform === 'linux') {
    try { const stat = fs.readFileSync(`/proc/${pid}/stat`, 'utf8'); return stat.slice(stat.lastIndexOf(')') + 2, stat.lastIndexOf(')') + 3) !== 'Z'; } catch { return false; }
  }
  return true;
}

/**
 * State of a job: missing | starting | running | done | stale. `starts` (pid -> start ms, or null when unknown) decides whether a
 * stale job's processes are still there; a stale job is one whose supervisor stopped refreshing the heartbeat.
 */
export function jobStatus(jobsDir, id, now, { staleMs = DEFAULT_STALE_MS, startGraceMs = DEFAULT_START_GRACE_MS, alive = pidAlive } = {}) {
  const dir = jobDir(jobsDir, id);
  const record = readJson(path.join(dir, 'job.json'));
  const done = readJson(path.join(dir, 'done.json'));
  if (done) return { state: 'done', record, done };
  if (!record) return { state: 'missing', record: null, done: null };
  const beat = readJson(path.join(dir, 'heartbeat.json'));
  const beatAt = Date.parse(beat?.at ?? '');
  if (!Number.isFinite(beatAt)) {
    const age = now - Date.parse(record.createdAt);
    return { state: age > startGraceMs ? 'stale' : 'starting', record, done: null, heartbeatAgeMs: null,
      reason: age > startGraceMs ? `supervisor never started (${Math.round(age / 1000)} s since the job was created)` : null };
  }
  const age = now - beatAt;
  // The supervisor's pid is gone and it left no done.json (read again: it may have just written it and exited).
  if (record.state === 'running' && Number.isSafeInteger(record.supervisorPid) && !alive(record.supervisorPid)) {
    const late = readJson(path.join(dir, 'done.json'));
    if (late) return { state: 'done', record, done: late };
    return { state: 'stale', cause: 'dead', record, done: null, heartbeatAgeMs: age, heartbeatAt: beatAt,
      reason: `worker stopped responding: supervisor process ${record.supervisorPid} is gone (heartbeat ${Math.round(age / 1000)} s old)` };
  }
  const limit = Math.max(staleMs, 3 * (record.heartbeatMs ?? DEFAULT_HEARTBEAT_MS));
  if (age > limit) {
    return { state: 'stale', cause: 'heartbeat', record, done: null, heartbeatAgeMs: age, heartbeatAt: beatAt,
      reason: `worker stopped responding: heartbeat ${Math.round(age / 1000)} s old (limit ${Math.round(limit / 1000)} s)` };
  }
  return { state: 'running', record, done: null, heartbeatAgeMs: age };
}

/** Ends a stale job: kills its processes only when pid and start time match the record, then writes done.json (status killed). */
export function finishStale(jobsDir, id, status, starts, { kill = killTree, now = Date.now(), extra = {} } = {}) {
  const { record } = status;
  const killed = [];
  for (const [pid, at] of [[record?.childPid, record?.childStartedAt], [record?.supervisorPid, record?.supervisorStartedAt]]) {
    if (matches(starts, pid, at) && kill(pid)) killed.push(pid);
  }
  writeOnce(path.join(jobDir(jobsDir, id), 'done.json'), {
    schema: 1, id, kind: record?.kind ?? 'job', status: 'killed', exitCode: null, signal: null, error: status.reason,
    revision: record?.revision ?? null, inputHash: record?.inputHash ?? null, startedAt: record?.supervisorStartedAt ?? null,
    finishedAt: new Date(now).toISOString(), artifacts: [], by: 'watchdog', killedPids: killed, ...extra,
  });
  return killed;
}

export function logTail(jobsDir, id) {
  const file = path.join(jobDir(jobsDir, id), 'log.txt');
  try {
    const fd = fs.openSync(file, 'r');
    try {
      const size = fs.fstatSync(fd).size;
      const length = Math.min(size, LOG_TAIL);
      const buffer = Buffer.alloc(length);
      fs.readSync(fd, buffer, 0, length, size - length);
      return buffer.toString('utf8');
    } finally { fs.closeSync(fd); }
  } catch { return ''; }
}

export function listJobs(jobsDir) {
  try { return fs.readdirSync(jobsDir).filter((name) => JOB_ID.test(name)); } catch { return []; }
}
