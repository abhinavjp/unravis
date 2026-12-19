// Durable job wrapper (BL-1212). Start any long command (a gate run, a CI wait) through this instead of a background shell inside
// an AI session: the command keeps running and its result is recorded even if the starter is killed.
//
//   node tools/factory/watchdog/job.mjs run --id <id> [--cwd <dir>] [--input <path>]... [--artifact <path>]... [--timeout-minutes N] -- <command> [args...]
//   node tools/factory/watchdog/job.mjs status <id> [--json]
//   node tools/factory/watchdog/job.mjs list
//
// Records go to <state>/jobs/<id>/ (state: --state-dir, WATCHDOG_STATE_DIR, else %LOCALAPPDATA%\Unravis\factory): job.json,
// heartbeat.json, log.txt and, at the end, done.json. Exit codes: 0 ok, 1 refused (duplicate id), 2 usage error.
import os from 'node:os';
import path from 'node:path';
import { pathToFileURL } from 'node:url';
import { binding, DuplicateJob, jobStatus, listJobs, startJob, supervise } from './lib/jobs.mjs';

export function stateDir(values, env = process.env) {
  const local = env.LOCALAPPDATA || path.join(os.homedir(), 'AppData', 'Local');
  return path.resolve(values['state-dir'] ?? env.WATCHDOG_STATE_DIR ?? path.join(local, 'Unravis', 'factory'));
}

function parse(args) {
  const values = { input: [], artifact: [] };
  const positional = [];
  let command = null;
  for (let i = 0; i < args.length; i++) {
    const arg = args[i];
    if (arg === '--') { command = args.slice(i + 1); break; }
    if (arg === '--json') { values.json = true; continue; }
    if (arg.startsWith('--')) {
      const key = arg.slice(2);
      const value = args[++i];
      if (value === undefined) throw new Error(`missing value for ${arg}`);
      if (Array.isArray(values[key])) values[key].push(value); else values[key] = value;
      continue;
    }
    positional.push(arg);
  }
  return { values, positional, command };
}

export async function main(args, { print = console.log, env = process.env } = {}) {
  const { values, positional, command } = parse(args);
  const [verb, maybeId] = positional;
  if (verb === 'supervise') return supervise(path.resolve(values['jobs-dir']), values.id);
  const jobsDir = path.join(stateDir(values, env), 'jobs');
  if (verb === 'run') {
    if (!values.id || !command?.length) { print('usage: job.mjs run --id <id> [--cwd <dir>] -- <command> [args...]'); return 2; }
    const cwd = path.resolve(values.cwd ?? process.cwd());
    const bound = binding({ cwd, inputs: values.input, command });
    try {
      const job = await startJob({ jobsDir, id: values.id, command, cwd, ...bound, artifacts: values.artifact,
        timeoutMs: values['timeout-minutes'] ? Number(values['timeout-minutes']) * 60_000 : null,
        heartbeatMs: values['heartbeat-ms'] ? Number(values['heartbeat-ms']) : undefined });
      print(values.json ? JSON.stringify({ ...job, ...bound }) : `started ${job.id}: records in ${job.dir}`);
      return 0;
    } catch (error) {
      if (error instanceof DuplicateJob) { print(`refused: ${error.message} (an id runs once; pick a new id)`); return 1; }
      throw error;
    }
  }
  if (verb === 'status' && maybeId) {
    const status = jobStatus(jobsDir, maybeId, Date.now());
    print(values.json ? JSON.stringify(status) : `${maybeId}: ${status.state}${status.done ? ` (${status.done.status}, exit ${status.done.exitCode}, ${status.done.finishedAt})` : ''}${status.reason ? ` - ${status.reason}` : ''}`);
    return status.state === 'missing' ? 1 : 0;
  }
  if (verb === 'list') {
    for (const id of listJobs(jobsDir)) print(`${id}: ${jobStatus(jobsDir, id, Date.now()).state}`);
    return 0;
  }
  print('usage: job.mjs run|status|list (see the header of this file)');
  return 2;
}

if (process.argv[1] && import.meta.url === pathToFileURL(path.resolve(process.argv[1])).href) {
  main(process.argv.slice(2)).then((code) => { process.exitCode = code; }, (error) => { console.error(error.message); process.exitCode = 2; });
}
