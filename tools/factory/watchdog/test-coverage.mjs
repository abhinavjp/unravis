import test from 'node:test';
import assert from 'node:assert/strict';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import { coverage, main, strictExitCode } from './coverage.mjs';

const csv = (names) => '"TaskName","Next Run Time","Status"\r\n' + names.map((name) => '"\\' + name + '","N/A","Ready"\r\n').join('');
const fixtureDir = fs.mkdtempSync(path.join(os.tmpdir(), 'coverage-fixture-'));
process.on('exit', () => fs.rmSync(fixtureDir, { recursive: true, force: true }));
const settings = path.join(fixtureDir, 'settings.json');
const status = path.join(fixtureDir, 'status.json');
fs.writeFileSync(settings, JSON.stringify({ hooks: { Stop: [{ hooks: [{ command: 'fixture-stop' }] }] } }));
fs.writeFileSync(path.join(fixtureDir, 'invalid.json'), '{');
fs.writeFileSync(status, JSON.stringify({ at: '2026-12-09T00:00:00.000Z' }));
const options = (names = []) => ({ run: async () => csv(names), lookup: async () => ({ tasks: [...names, 'Unravis-FactoryWatchdog'].map((name) => ({ name, state: 'Ready' })) }), settingsFile: settings, statusFile: status, now: new Date('2026-12-09T00:01:00.000Z'), censusFile: path.join(fixtureDir, 'missing-census') });
const find = (rows, name) => rows.find((row) => row.name === name);

test('watched-task-listed', async () => {
  const rows = await coverage(options(['Unravis-Housekeeping']));
  assert.equal(find(rows, 'Unravis-Housekeeping').status, 'watched');
  assert(rows.some((row) => row.kind === 'hook' && row.status === 'unwatched' && row.name.includes('Stop')));
});
test('unwatched-task-named', async () => {
  const rows = await coverage(options(['Unravis-FactoryWatchdog', 'Unravis-DiskSweep']));
  assert.equal(find(rows, 'Unravis-FactoryWatchdog').status, 'unwatched');
  assert.equal(find(rows, 'DiskSweep').status, 'unwatched');
});
test('not-installed-task-flagged', async () => {
  assert.equal(find(await coverage(options()), 'Homestretch-AutoRedeploy').status, 'not installed');
});
test('unreadable-is-unknown-not-ok', async () => {
  const rows = await coverage({ ...options(), run: async () => { throw new Error(); }, lookup: async () => { throw new Error(); }, settingsFile: path.join(fixtureDir, 'invalid.json') });
  assert.equal(find(rows, 'Unravis-Housekeeping').status, 'unknown');
  assert(rows.some((row) => row.kind === 'hook' && row.status === 'unknown'));
});
test('cloud-threads-not-seen', async () => {
  assert.equal(find(await coverage(options()), 'cloud threads').status, 'not seen');
});
test('unlisted-installed-task-found', async () => {
  const calls = [];
  const rows = await coverage({ ...options(), run: async (...args) => { calls.push(args); return csv(['Unravis-New,Task', 'Other']); } });
  assert.deepEqual(calls[0], ['schtasks', ['/query', '/fo', 'csv']]);
  assert.equal(find(rows, 'Unravis-New,Task').status, 'unlisted installed');
  assert.equal(find(rows, 'Other'), undefined);
});
test('census-age-shown', async (t) => {
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), 'coverage-'));
  t.after(() => fs.rmSync(dir, { recursive: true, force: true }));
  const file = path.join(dir, 'census.json');
  fs.writeFileSync(file, JSON.stringify({ at: '2026-12-09T00:00:00.000Z', threads: [] }));
  const lines = [];
  const rows = await main({ ...options(), censusFile: file, now: new Date('2026-12-09T00:01:00.000Z'), print: (line) => lines.push(line) });
  assert.equal(find(rows, 'cloud threads').ageMs, 60000);
  assert(lines.some((line) => line.includes('cloud threads') && line.includes('census age 60000 ms')));
});

test('watchdog-liveness-and-installation', async () => {
  const opts = options(['Unravis-Housekeeping']);
  assert.equal(find(await coverage({ ...opts, statusFile: path.join(fixtureDir, 'missing') }), 'Unravis-Housekeeping').status, 'watchdog not running');
  assert.equal(find(await coverage({ ...opts, now: new Date('2026-12-09T00:31:00Z') }), 'Unravis-Housekeeping').status, 'watchdog not running');
  assert.equal(find(await coverage({ ...opts, lookup: async () => ({ tasks: [{ name: 'Unravis-Housekeeping', state: 'Ready' }] }) }), 'Unravis-Housekeeping').status, 'watchdog not running');
  assert.equal(find(await coverage(options()), 'Unravis-Housekeeping').watched, false);
});
test('disabled-task', async () => {
  const opts = options(['Unravis rc slot']);
  opts.lookup = async () => ({ tasks: [{ name: 'Unravis rc slot', state: 'Disabled' }, { name: 'Unravis-FactoryWatchdog', state: 'Ready' }] });
  assert.equal(find(await coverage(opts), 'Unravis rc slot').status, 'disabled');
});
test('settings-files-and-empty-hooks', async () => {
  const empty = path.join(fixtureDir, 'empty.json');
  const local = path.join(fixtureDir, 'local.json');
  fs.writeFileSync(empty, '{}');
  fs.writeFileSync(local, JSON.stringify({ hooks: { PreToolUse: [{ hooks: [{ command: 'local-hook' }] }] } }));
  const rows = await coverage({ ...options(), settingsFiles: [settings, empty, local] });
  assert(rows.some((row) => row.name.includes('fixture-stop')));
  assert(rows.some((row) => row.name.includes('local-hook')));
  assert(!rows.some((row) => row.kind === 'hook' && row.status === 'unknown'));
});
test('strict-exit-code', async () => {
  assert.equal(strictExitCode([{ status: 'watched' }]), 0);
  for (const status of ['unknown', 'not watched', 'disabled', 'stale']) assert.equal(strictExitCode([{ status }]), 1);
  assert.equal(strictExitCode(await coverage(options())), 1);
});
