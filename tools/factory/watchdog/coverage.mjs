import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import { fileURLToPath, pathToFileURL } from 'node:url';
import { command } from './lib/actions.mjs';
import { lookupWindows, TASK_NAMES } from './lib/signals.mjs';
import { readCensus } from '../census/census.mjs';

const root = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '../../..');
const expected = [...TASK_NAMES, 'DiskSweep', 'Unravis-FactoryWatchdog'];
const matches = (name, item) => item === 'DiskSweep' ? /^(?:Unravis-)?DiskSweep$/iu.test(name) : name.toLowerCase() === item.toLowerCase();

function csvRows(input) {
  const rows = []; let row = []; let field = ''; let quoted = false; let closed = false;
  for (let i = 0; i < input.length; i++) {
    const c = input[i];
    if (quoted) {
      if (c === '"' && input[i + 1] === '"') { field += '"'; i++; }
      else if (c === '"') { quoted = false; closed = true; }
      else field += c;
    } else if (c === '"' && !field && !closed) quoted = true;
    else if (c === ',') { row.push(field); field = ''; closed = false; }
    else if (c === '\n' || c === '\r') {
      if (c === '\r' && input[i + 1] === '\n') i++;
      if (field || row.length || closed) { row.push(field); rows.push(row); }
      row = []; field = ''; closed = false;
    } else if (closed || c === '"') throw new Error('Invalid CSV');
    else field += c;
  }
  if (quoted) throw new Error('Invalid CSV');
  if (field || row.length || closed) { row.push(field); rows.push(row); }
  return rows;
}

async function discover(run) {
  const rows = csvRows(await run('schtasks', ['/query', '/fo', 'csv']));
  if (!rows.length || rows[0].length < 3 || rows.some((row) => row.length !== rows[0].length || !row[0])) throw new Error('Invalid task list');
  return rows.slice(1).map((row) => row[0].split('\\').at(-1))
    .filter((name) => /unravis|factory|housekeeping|disksweep|homestretch|(?:^|[\s_-])rc(?:$|[\s_-])/iu.test(name));
}

function hooks(file) {
  try {
    const settings = JSON.parse(fs.readFileSync(file, 'utf8'));
    if (!Object.hasOwn(settings, 'hooks')) return [];
    if (!settings.hooks || typeof settings.hooks !== 'object' || Array.isArray(settings.hooks)) throw new Error();
    return Object.entries(settings.hooks).flatMap(([event, groups]) => {
      if (!Array.isArray(groups)) throw new Error();
      return groups.flatMap((group) => {
        if (!Array.isArray(group.hooks)) throw new Error();
        return group.hooks.map((hook) => {
          if (typeof hook.command !== 'string' || !hook.command) throw new Error();
          return { kind: 'hook', name: event + (group.matcher ? ' (' + group.matcher + ')' : '') + ': ' + hook.command, watched: false, status: 'unwatched' };
        });
      });
    });
  } catch (error) { return error.code === 'ENOENT' ? [] : [{ kind: 'hook', name: file, watched: null, status: 'unknown' }]; }
}

export async function coverage({ run = command, lookup = lookupWindows, settingsFile, settingsFiles = settingsFile ? [settingsFile] : [path.join(os.homedir(), '.claude', 'settings.json'), path.join(root, '.claude', 'settings.json'), path.join(root, '.claude', 'settings.local.json')], censusFile = path.join(process.env.LOCALAPPDATA || path.join(os.homedir(), 'AppData', 'Local'), 'Unravis', 'factory', 'thread-census.json'), statusFile = path.join(process.env.LOCALAPPDATA || path.join(os.homedir(), 'AppData', 'Local'), 'Unravis', 'factory', 'watchdog', 'status.json'), now = new Date() } = {}) {
  let installed = null; let known = null;
  try { installed = await discover(run); } catch { /* Unknown is not an empty list. */ }
  try { const result = await lookup([], expected); if (Array.isArray(result?.tasks)) known = result.tasks; } catch { /* Lookup can fail independently. */ }
  let fresh = false;
  try {
    const status = JSON.parse(fs.readFileSync(statusFile, 'utf8'));
    const age = now.valueOf() - Date.parse(status.generatedAt ?? status.at);
    // PROTOTYPE-BRIEF defines watchdog staleness as no run for 30 minutes.
    fresh = Number.isFinite(age) && age >= 0 && age <= 30 * 60_000;
  } catch { /* Missing or unreadable status cannot prove liveness. */ }
  const watchdog = known?.find((task) => matches(task.name, 'Unravis-FactoryWatchdog'));
  const watchdogRunning = !!watchdog && /^(ready|running|queued)$/iu.test(watchdog.state ?? '') && fresh;
  const rows = expected.map((name) => {
    const task = known?.find((item) => matches(item.name, name));
    const found = task || installed?.some((item) => matches(item, name));
    const missing = known !== null && installed !== null && !found;
    let status;
    if (!found) status = missing ? 'not installed' : 'unknown';
    else if (!task || !/^(ready|running|queued|disabled)$/iu.test(task.state ?? '')) status = 'unknown';
    else if (/^disabled$/iu.test(task.state)) status = 'disabled';
    else if (!TASK_NAMES.includes(name)) status = 'unwatched';
    else if (!watchdogRunning) status = 'watchdog not running';
    else status = 'watched';
    return { kind: 'task', name, watched: status === 'unknown' ? null : status === 'watched', status };
  });
  if (installed === null) rows.push({ kind: 'task', name: 'Task Scheduler discovery', watched: null, status: 'unknown' });
  if (known === null) rows.push({ kind: 'task', name: 'Task Scheduler lookup', watched: null, status: 'unknown' });
  for (const name of installed ?? []) {
    if (!expected.some((item) => matches(name, item))) rows.push({ kind: 'task', name, watched: false, status: 'unlisted installed' });
  }
  rows.push(...settingsFiles.flatMap(hooks));
  rows.push({ kind: 'session', name: 'local registered sessions', watched: watchdogRunning, status: watchdogRunning ? 'watched' : 'watchdog not running' });
  rows.push({ kind: 'session', name: 'desktop sessions without registry', watched: false, status: 'unwatched' });
  let census;
  try { census = readCensus({ file: censusFile, now }); } catch { census = { status: 'unknown', ageMs: null }; }
  rows.push({ kind: 'session', name: 'cloud threads', watched: false, status: census.status === 'seen' ? 'not watched' : 'not seen', ageMs: census.ageMs, at: census.at ?? null });
  return rows;
}

export const strictExitCode = (rows) => rows.some((row) => row.status !== 'watched') ? 1 : 0;

export async function main(options = {}) {
  const rows = await coverage(options);
  for (const row of rows) (options.print ?? console.log)(row.kind + ' | ' + row.name + ' | ' + row.status + (row.name === 'cloud threads' && row.ageMs !== null ? ' | census age ' + row.ageMs + ' ms' : ''));
  return rows;
}

if (process.argv[1] && import.meta.url === pathToFileURL(path.resolve(process.argv[1])).href) {
  const args = process.argv.slice(2);
  if (args.some((arg) => arg !== '--strict')) { console.error('Usage: coverage.mjs [--strict]'); process.exitCode = 2; }
  else {
    const rows = await main();
    if (args.includes('--strict')) process.exitCode = strictExitCode(rows);
  }
}
