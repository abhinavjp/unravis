// Offline test for the task log wrapper, library and `factory logs`: temp dirs only, never the real LOCALAPPDATA.
import assert from 'node:assert/strict';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import { spawn, spawnSync } from 'node:child_process';
import { fileURLToPath } from 'node:url';
import {
  MAX_RUNS, OUTPUT_CAP, appendRun, listTasks, quoteArg, readIndex, resolveLogDir, rotate, sanitizeTaskName, tailLines, writeIndexAtomic,
} from './lib/tasklog.mjs';

const here = path.dirname(fileURLToPath(import.meta.url));
const runTask = path.join(here, 'run-task.mjs');
const factory = path.join(here, '..', 'factory.mjs');
const tmp = fs.mkdtempSync(path.join(os.tmpdir(), 'tasklog-test-'));
let counter = 0;
const fresh = () => path.join(tmp, `logs-${++counter}`);
const node = process.execPath;

const wrap = (logDir, task, extra, command) =>
  spawnSync(node, [runTask, '--task', task, '--log-dir', logDir, ...extra, '--', ...command], { encoding: 'utf8' });
const js = (code) => [node, '-e', code];
const wrapAsync = (logDir, task, command) => new Promise((resolve) => {
  const child = spawn(node, [runTask, '--task', task, '--log-dir', logDir, '--', ...command], { stdio: 'ignore' });
  child.on('close', resolve);
});
const factoryLogs = (...args) => spawnSync(node, [factory, 'logs', ...args], { encoding: 'utf8' });
const iso = (offset = 0) => new Date(1_800_000_000_000 + offset).toISOString();

function names() {
  assert.equal(sanitizeTaskName('Unravis rc slot!'), 'Unravis_rc_slot_');
  assert.equal(sanitizeTaskName('a.b-c_1'), 'a.b-c_1');
  for (const bad of ['a/b', 'a\\b', '..\\x', '', '..']) assert.throws(() => sanitizeTaskName(bad), bad);
  assert.equal(resolveLogDir({ LOCALAPPDATA: 'C:\\L' }), path.join('C:\\L', 'Unravis', 'factory', 'logs'));
  const dir = fresh();
  assert.equal(appendRun(dir, '../evil', { start: iso(), end: iso(), exitCode: 0, steps: [] }).ok, false);
  assert.deepEqual(fs.readdirSync(tmp).filter((f) => f.includes('evil')), []);
  const r = wrap(dir, 'bad/name', [], js('0'));
  assert.equal(r.status, 2);
  console.log('ok names');
}

function rotation() {
  const dir = fresh();
  const big = (n) => ({ start: iso(n), end: iso(n + 5), exitCode: 0, steps: [{ command: 'x', exitCode: 0, output: 'y'.repeat(300) }] });
  for (let i = 0; i < 6; i++) assert.ok(appendRun(dir, 't', big(i * 10), { maxBytes: 1000 }).ok);
  assert.ok(fs.existsSync(path.join(dir, 't.log.1')));
  assert.ok(!fs.existsSync(path.join(dir, 't.log.2')));
  assert.ok(fs.statSync(path.join(dir, 't.log')).size <= 1000 + 400);
  assert.equal(rotate(path.join(dir, 'missing.log'), 1), false);
  const text = fs.readFileSync(path.join(dir, 't.log'), 'utf8');
  assert.match(text, /^=== .* task=t ===\n--- step 1: x ---\n/u);
  assert.match(text, /=== .* exit=0 durationMs=5 ===\n$/u);
  console.log('ok rotation');
}

function indexWrites() {
  const dir = fresh();
  for (let i = 0; i < MAX_RUNS + 7; i++) {
    appendRun(dir, 'cap', { start: iso(i), end: iso(i + 1), exitCode: i, steps: [{ command: 'c', exitCode: i, output: `out ${i}` }] });
  }
  const index = readIndex(dir);
  assert.equal(index.version, 1);
  assert.equal(index.tasks.cap.runs.length, MAX_RUNS);
  assert.equal(index.tasks.cap.runs[0].exitCode, 7);
  assert.equal(index.tasks.cap.runs.at(-1).tail, `out ${MAX_RUNS + 6}`);
  assert.equal(index.tasks.cap.log, path.join(dir, 'cap.log'));
  assert.deepEqual(Object.keys(index.tasks.cap.runs[0]).sort(),
    ['bytes', 'durationMs', 'end', 'exitCode', 'start', 'steps', 'tail', 'timedOut']);
  assert.deepEqual(fs.readdirSync(dir).filter((f) => f.endsWith('.tmp') || f.endsWith('.lock')), []);
  // tail keeps only the last ~400 chars
  appendRun(dir, 'tail', { start: iso(), end: iso(), exitCode: 0, steps: [{ command: 'c', exitCode: 0, output: 'z'.repeat(900) }] });
  assert.equal(readIndex(dir).tasks.tail.runs[0].tail.length, 400);
  // output cap per run
  appendRun(dir, 'huge', { start: iso(), end: iso(), exitCode: 0, truncated: true, steps: [{ command: 'c', exitCode: 0, output: 'q'.repeat(OUTPUT_CAP + 500) }] }, { maxBytes: 10 * OUTPUT_CAP });
  const huge = fs.readFileSync(path.join(dir, 'huge.log'), 'utf8');
  assert.ok(huge.length < OUTPUT_CAP + 400);
  assert.equal(huge.match(/output truncated/gu).length, 1);
  assert.deepEqual(tailLines('a\nb\nc\n', 2), ['b', 'c']);
  assert.deepEqual(tailLines('', 5), []);
  // stale lock (> 10 s) is cleared and the index is still written
  const staleDir = fresh();
  fs.mkdirSync(staleDir, { recursive: true });
  const staleLock = path.join(staleDir, 'index.lock');
  fs.mkdirSync(staleLock);
  const past = new Date(Date.now() - 15000);
  fs.utimesSync(staleLock, past, past);
  assert.equal(appendRun(staleDir, 'stale', { start: iso(), end: iso(), exitCode: 0, steps: [] }).ok, true);
  assert.equal(fs.existsSync(staleLock), false);
  assert.equal(readIndex(staleDir).tasks.stale.runs.length, 1);
  console.log('ok index');
}

function quoting() {
  assert.equal(quoteArg('plain'), 'plain');
  assert.equal(quoteArg(''), '""');
  assert.equal(quoteArg('a b'), '"a b"');
  assert.equal(quoteArg('tab\tx'), '"tab\tx"');
  assert.equal(quoteArg('say "hi"'), '"say \\"hi\\""');
  assert.equal(quoteArg('C:\\dir with space\\'), '"C:\\dir with space\\\\"');
  assert.equal(quoteArg('a\\"b'), '"a\\\\\\"b"');
  assert.equal(quoteArg('a\\\\"b'), '"a\\\\\\\\\\"b"');
  assert.equal(quoteArg('C:\\no\\space\\x'), 'C:\\no\\space\\x');
  console.log('ok quoting');
}

function corruptIndex() {
  const dir = fresh();
  fs.mkdirSync(dir, { recursive: true });
  for (const junk of ['{not json', '[]', '{"tasks":5}', '{"version":1,"tasks":{"a":{"runs":"x"}}}', '']) {
    fs.writeFileSync(path.join(dir, 'index.json'), junk);
    assert.deepEqual(readIndex(dir).tasks, {});
    assert.deepEqual(listTasks(readIndex(dir)), []);
  }
  fs.writeFileSync(path.join(dir, 'index.json'), '{broken');
  assert.ok(appendRun(dir, 'heal', { start: iso(), end: iso(), exitCode: 0, steps: [] }).ok); // rewrites a valid index
  assert.equal(readIndex(dir).tasks.heal.runs.length, 1);
  const out = factoryLogs('--log-dir', dir, '--json');
  assert.equal(out.status, 0);
  assert.equal(JSON.parse(out.stdout).version, 1);
  fs.writeFileSync(path.join(dir, 'index.json'), '{broken');
  const listed = factoryLogs('--log-dir', dir);
  assert.equal(listed.status, 0);
  assert.match(listed.stdout, /No factory task logs yet\./u);
  assert.equal(writeIndexAtomic(dir, { version: 1, updated: null, tasks: {} }), undefined);
  console.log('ok corrupt index');
}

function wrapper() {
  const dir = fresh();
  let r = wrap(dir, 'ok', [], js('console.log("hello"); console.error("oops")'));
  assert.equal(r.status, 0);
  assert.equal(r.stdout, ''); // wrapper itself prints nothing; output goes to the log
  let log = fs.readFileSync(path.join(dir, 'ok.log'), 'utf8');
  assert.match(log, /--- step 1: .* ---\n/u);
  assert.ok(log.includes('hello') && log.includes('oops'));

  r = wrap(dir, 'first', [], js('process.exit(3)'));
  assert.equal(r.status, 3);
  assert.equal(readIndex(dir).tasks.first.runs[0].exitCode, 3);

  // --then: first step fails, second still runs; exit code is the first step's
  r = wrap(dir, 'chain', [], [node, '-e', 'console.log("one"); process.exit(4)', '--then', node, '-e', 'console.log("two")']);
  assert.equal(r.status, 4);
  log = fs.readFileSync(path.join(dir, 'chain.log'), 'utf8');
  assert.ok(log.includes('--- step 1:') && log.includes('--- step 2:') && log.includes('two'));
  const run = readIndex(dir).tasks.chain.runs[0];
  assert.deepEqual(run.steps.map((s) => s.exitCode), [4, 0]);

  // a succeeding first step wins over a failing second step
  r = wrap(dir, 'chain2', [], [node, '-e', '0', '--then', node, '-e', 'process.exit(9)']);
  assert.equal(r.status, 0);

  // spawn failure => 127 recorded with the error text; later step still runs
  r = wrap(dir, 'nospawn', [], ['definitely-not-a-real-exe-xyz', '--then', node, '-e', 'console.log("after")']);
  assert.equal(r.status, 127);
  log = fs.readFileSync(path.join(dir, 'nospawn.log'), 'utf8');
  assert.match(log, /Cannot start definitely-not-a-real-exe-xyz/u);
  assert.ok(log.includes('after'));
  assert.equal(readIndex(dir).tasks.nospawn.runs[0].steps[0].exitCode, 127);

  // arguments with spaces survive
  r = wrap(dir, 'args', [], [node, '-e', 'console.log(process.argv[1])', 'a b']);
  assert.equal(r.status, 0);
  assert.ok(fs.readFileSync(path.join(dir, 'args.log'), 'utf8').includes('a b'));

  // usage errors
  assert.equal(spawnSync(node, [runTask, '--', node], { encoding: 'utf8' }).status, 2);
  assert.equal(spawnSync(node, [runTask, '--task', 't', '--log-dir', dir], { encoding: 'utf8' }).status, 2);
  assert.equal(wrap(dir, 't', ['--timeout-sec', 'abc'], js('0')).status, 2);

  // wrapper never fails on an unwritable log dir: exit code stays the child's
  const blocker = path.join(tmp, 'blocker');
  fs.writeFileSync(blocker, 'file');
  r = wrap(path.join(blocker, 'sub'), 'nolog', [], js('process.exit(5)'));
  assert.equal(r.status, 5);
  assert.match(r.stderr, /Task log not written/u);
  console.log('ok wrapper');
}

function timeout() {
  const dir = fresh();
  const started = Date.now();
  const r = wrap(dir, 'slow', ['--timeout-sec', '1'], js('setTimeout(() => {}, 60000)'));
  assert.ok(Date.now() - started < 15000, 'timeout must kill the child');
  assert.notEqual(r.status, 0);
  const run = readIndex(dir).tasks.slow.runs[0];
  assert.equal(run.timedOut, true);
  assert.equal(run.exitCode, 124);
  console.log('ok timeout');
}

// A step that starts a long-lived grandchild holding the inherited pipes (as auto-redeploy.ps1 starts the Home Stretch agent) must not
// keep the wrapper, and so the scheduled task's run, alive: before the fix the wrapper waited until the grandchild died.
function lingeringGrandchild() {
  const dir = fresh();
  const pidFile = path.join(tmp, `grandchild-${counter}.pid`);
  const started = Date.now();
  const r = wrap(dir, 'linger', ['--timeout-sec', '60'], js(`const { spawn } = require('node:child_process');
const g = spawn(process.execPath, ['-e', 'setTimeout(() => {}, 30000)'], { stdio: 'inherit', detached: true });
require('node:fs').writeFileSync(${JSON.stringify(pidFile)}, String(g.pid)); g.unref(); console.log('started');`));
  const took = Date.now() - started;
  try { process.kill(Number(fs.readFileSync(pidFile, 'utf8')), 'SIGKILL'); } catch { /* already gone */ }
  assert.equal(r.status, 0, r.stderr);
  assert.ok(took < 15_000, `the wrapper ended ${took} ms after start, not when the grandchild (30 s) ended`);
  assert.match(fs.readFileSync(path.join(dir, 'linger.log'), 'utf8'), /started/);
  assert.equal(readIndex(dir).tasks.linger.runs[0].steps[0].exitCode, 0);
}

async function concurrency() {
  const dir = fresh();
  const codes = await Promise.all(Array.from({ length: 6 }, (_, i) =>
    wrapAsync(dir, `task${i % 3}`, js(`console.log("run ${i}")`))));
  assert.deepEqual(codes, [0, 0, 0, 0, 0, 0]);
  const index = JSON.parse(fs.readFileSync(path.join(dir, 'index.json'), 'utf8')); // must be valid JSON
  assert.deepEqual(Object.keys(index.tasks).sort(), ['task0', 'task1', 'task2']);
  for (const entry of Object.values(index.tasks)) assert.equal(entry.runs.length, 2);
  assert.deepEqual(fs.readdirSync(dir).filter((f) => f.endsWith('.tmp') || f.endsWith('.lock')), []);
  console.log('ok concurrency');
}

function cli() {
  const empty = fresh();
  for (const args of [[], ['--list'], ['some-task']]) {
    const r = factoryLogs('--log-dir', empty, ...args);
    assert.equal(r.status, 0);
    assert.equal(r.stdout.trim(), 'No factory task logs yet.');
  }
  assert.deepEqual(JSON.parse(factoryLogs('--log-dir', empty, '--json').stdout).tasks, {});

  const dir = fresh();
  wrap(dir, 'watchdog', [], js('for (let i = 1; i <= 60; i++) console.log("line " + i)'));
  wrap(dir, 'sweep', [], js('process.exit(2)'));
  let r = factoryLogs('--log-dir', dir);
  assert.equal(r.status, 0);
  const rows = r.stdout.trim().split('\n');
  assert.equal(rows.length, 2);
  assert.match(rows[0], /^sweep \| last start \S+ \| exit 2 \| \d+ ms \| 1 run\(s\)$/u);
  assert.match(rows[1], /^watchdog \| .* exit 0 /u);
  assert.equal(factoryLogs('--log-dir', dir, '--list').stdout, r.stdout);

  r = factoryLogs('watchdog', '--log-dir', dir);
  const lines = r.stdout.trim().split('\n');
  assert.equal(lines.length, 40);
  assert.match(lines.at(-1), /^=== .* exit=0 /u);
  assert.equal(lines.at(-2), 'line 60');
  r = factoryLogs('watchdog', '--tail', '3', '--log-dir', dir);
  assert.equal(r.stdout.trim().split('\n').length, 3);
  const json = JSON.parse(factoryLogs('watchdog', '--tail=2', '--json', '--log-dir', dir).stdout);
  assert.equal(json.task, 'watchdog');
  assert.equal(json.lines.length, 2);

  assert.equal(JSON.parse(factoryLogs('--json', '--log-dir', dir).stdout).tasks.sweep.runs[0].exitCode, 2);
  assert.equal(factoryLogs('nope', '--log-dir', dir).status, 2);
  assert.equal(factoryLogs('a/b', '--log-dir', dir).status, 2);
  assert.equal(factoryLogs('watchdog', '--tail', '0', '--log-dir', dir).status, 2);
  assert.equal(factoryLogs('watchdog', '--list', '--log-dir', dir).status, 2);

  for (const flag of ['--help', '-h']) {
    const h = factoryLogs(flag);
    assert.equal(h.status, 0);
    assert.match(h.stdout, /Show the output of the unattended factory tasks/u);
    assert.match(h.stdout, /Usage: factory logs/u);
    for (const needle of ['<task>', '--tail N', '--json', '--list', '--log-dir DIR', 'factory logs factory-watchdog --tail 20', '%LOCALAPPDATA%\\Unravis\\factory\\logs']) {
      assert.ok(h.stdout.includes(needle), `help missing: ${needle}`);
    }
  }
  const badOpt = factoryLogs('--unknown-flag');
  assert.equal(badOpt.status, 2);
  assert.match(badOpt.stderr, /Usage: factory logs/u);
  const badTail = factoryLogs('watchdog', '--tail', '0', '--log-dir', dir);
  assert.equal(badTail.status, 2);
  assert.match(badTail.stderr, /Usage: factory logs/u);
  console.log('ok factory logs');
}

try {
  names();
  quoting();
  rotation();
  indexWrites();
  corruptIndex();
  wrapper();
  timeout();
  lingeringGrandchild();
  await concurrency();
  cli();
  console.log('tasklog tests passed');
} finally {
  fs.rmSync(tmp, { recursive: true, force: true });
}
