// Runs an unattended task with no console window and writes its output to a log file.
// node run-task.mjs --task <name> [--max-bytes N] [--timeout-sec N] [--log-dir DIR] -- <exe> <args...> [--then <exe> <args...>]...
// Exit code = exit code of the first step; later steps are best-effort. Node core + ./lib/tasklog.mjs only.
import { spawn, spawnSync } from 'node:child_process';
import { DEFAULT_MAX_BYTES, OUTPUT_CAP, appendRun, resolveLogDir, sanitizeTaskName } from './lib/tasklog.mjs';

const usage = 'Usage: run-task.mjs --task <name> [--max-bytes N] [--timeout-sec N] [--log-dir DIR] -- <exe> <args...> [--then <exe> <args...>]...';

function fail(message) {
  console.error(`${message}\n${usage}`);
  process.exit(2);
}

function parseCommandLine(argv) {
  const split = argv.indexOf('--');
  const own = split < 0 ? argv : argv.slice(0, split);
  const rest = split < 0 ? [] : argv.slice(split + 1);
  const options = {};
  for (let i = 0; i < own.length; i++) {
    const arg = own[i];
    const name = arg.startsWith('--') ? arg.slice(2) : '';
    if (!['task', 'max-bytes', 'timeout-sec', 'log-dir'].includes(name)) throw new Error(`Unknown argument: ${arg}`);
    if (own[i + 1] === undefined) throw new Error(`Missing value for ${arg}`);
    options[name] = own[++i];
  }
  if (!options.task) throw new Error('--task is required');
  const task = sanitizeTaskName(options.task);
  const number = (key, fallback) => {
    if (options[key] === undefined) return fallback;
    const value = Number(options[key]);
    if (!Number.isFinite(value) || value <= 0) throw new Error(`--${key} must be a positive number`);
    return value;
  };
  const steps = [[]];
  for (const arg of rest) {
    if (arg === '--then') steps.push([]);
    else steps.at(-1).push(arg);
  }
  if (steps.some((step) => step.length === 0)) throw new Error('Every step needs a command');
  return {
    task, steps,
    maxBytes: number('max-bytes', DEFAULT_MAX_BYTES),
    timeoutSec: number('timeout-sec', 0),
    logDir: options['log-dir'] ?? resolveLogDir(),
  };
}

function killTree(child) {
  try {
    if (process.platform === 'win32') {
      spawnSync('taskkill', ['/pid', String(child.pid), '/T', '/F'], { windowsHide: true, stdio: 'ignore' });
    } else {
      process.kill(-child.pid, 'SIGKILL');
    }
  } catch {
    try { child.kill('SIGKILL'); } catch { /* already gone */ }
  }
}

function runStep([exe, ...args], timeoutSec, budget) {
  return new Promise((resolve) => {
    const chunks = [];
    let timedOut = false;
    let settled = false;
    let child;
    const finish = (exitCode, extra = '') => {
      if (settled) return;
      settled = true;
      clearTimeout(timer);
      // A grandchild that inherited the pipes (a server started with Start-Process) keeps them open for its whole life; let go of our
      // ends so this wrapper can end, and with it the scheduled task's run (else every later trigger is refused, 0x800710E0).
      child?.stdout?.destroy(); child?.stderr?.destroy();
      resolve({ exitCode, timedOut, output: Buffer.concat(chunks).toString('utf8') + extra });
    };
    let timer;
    try {
      child = spawn(exe, args, { windowsHide: true, stdio: ['ignore', 'pipe', 'pipe'], detached: process.platform !== 'win32' });
    } catch (error) {
      finish(127, `Cannot start ${exe}: ${error.message}\n`);
      return;
    }
    const collect = (chunk) => {
      if (budget.left <= 0) {
        budget.dropped = true;
        return;
      }
      if (chunk.length > budget.left) budget.dropped = true;
      const kept = chunk.length > budget.left ? chunk.subarray(0, budget.left) : chunk;
      budget.left -= kept.length;
      chunks.push(kept);
    };
    child.stdout.on('data', collect);
    child.stderr.on('data', collect);
    child.on('error', (error) => finish(127, `Cannot start ${exe}: ${error.message}\n`));
    // A grandchild can hold the pipes open after the child exits; do not wait for them for long.
    child.on('exit', (code, signal) => {
      const exitCode = code ?? (timedOut ? 124 : 1);
      setTimeout(() => finish(timedOut ? 124 : exitCode, signal && !timedOut ? `Terminated by ${signal}\n` : ''), 1000).unref();
    });
    child.on('close', (code) => finish(timedOut ? 124 : (code ?? 1)));
    if (timeoutSec > 0) {
      timer = setTimeout(() => {
        timedOut = true;
        killTree(child);
      }, timeoutSec * 1000);
    }
  });
}

async function main(argv) {
  let config;
  try {
    config = parseCommandLine(argv);
  } catch (error) {
    fail(error.message);
  }
  const start = new Date();
  const budget = { left: OUTPUT_CAP, dropped: false };
  const steps = [];
  let timedOut = false;
  for (const command of config.steps) {
    const result = await runStep(command, config.timeoutSec, budget);
    timedOut ||= result.timedOut;
    steps.push({ command: command.join(' '), ...result });
  }
  const exitCode = steps[0].exitCode;
  const written = appendRun(config.logDir, config.task,
    { start, end: new Date(), exitCode, timedOut, steps, truncated: budget.dropped }, { maxBytes: config.maxBytes });
  if (!written.ok) console.error(`Task log not written: ${written.error}`);
  process.exitCode = exitCode;
}

await main(process.argv.slice(2));
// The run is logged: end now, whatever handle a grandchild still shares with us.
process.exit();
