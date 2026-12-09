import assert from 'node:assert/strict';
import { spawnSync } from 'node:child_process';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import { test } from 'node:test';
import { fileURLToPath, pathToFileURL } from 'node:url';
import { appendRun, resolveLogDir } from '../tasklog/lib/tasklog.mjs';
import { main } from './conduct.mjs';
import { BUDGET_MEMORY_BYTES, measurePass, readScheduledTaskBudget, scheduledTaskFindings, withResourceMeasurement } from './measure.mjs';

const at = Date.parse('2026-12-09T12:00:00.000Z');
const rootModule = path.dirname(fileURLToPath(import.meta.url));

function fixture(t) {
  const root = fs.mkdtempSync(path.join(os.tmpdir(), 'factory-measure-'));
  t.after(() => fs.rmSync(root, { recursive: true, force: true }));
  fs.mkdirSync(path.join(root, '.forge'));
  const git = (...args) => {
    const result = spawnSync('git', args, { cwd: root, encoding: 'utf8', windowsHide: true });
    assert.equal(result.status, 0, result.stderr);
  };
  git('init', '-q');
  const env = { LOCALAPPDATA: path.join(root, 'local') };
  const local = path.join(env.LOCALAPPDATA, 'Unravis', 'factory');
  const facts = { generatedAt: new Date(at).toISOString(),
    git: { snapshots: [{ ref: 'origin/develop', items: {} }], links: [], divergences: [] },
    github: { value: { pulls: [], truncated: { pulls: false } } },
    usage: { value: { label: 'proxy', pct5h: 0, pct7d: 0 } } };
  const run = (command, args) => {
    if (command === 'git' && args[0] === 'show') return { status: 0, stdout: '{"level":0}' };
    if (command === 'git' && args[0] === 'rev-parse') return { status: 0, stdout: '.git/factory/gate-result.json\n' };
    throw new Error('unexpected runner call');
  };
  const options = { root, env, now: () => at, run, getFacts: () => structuredClone(facts),
    getLedger: () => [], getRequests: () => [], getRounds: () => [], getStarter: () => ({ items: [], findings: [] }) };
  return { root, env, local, options };
}

test('records-seconds-and-peak', async (t) => {
  const f = fixture(t);
  const measure = (started) => measurePass(started, {
    clock: () => started + 2350, resourceUsage: () => ({ maxRSS: 40960 }),
  });
  const result = await main(['--root', f.root], { ...f.options, measure });
  const record = JSON.parse(fs.readFileSync(path.join(f.local, 'conductor.json'), 'utf8'));
  assert.equal(record.seconds, 2.35);
  assert.equal(record.durationMs, 2350);
  assert.equal(record.peakMemoryBytes, 40 * 1024 * 1024);
  assert.equal(record.overBudget, false);
  assert.equal(result.seconds, record.seconds);
  assert.equal(result.peakMemoryBytes, record.peakMemoryBytes);
  assert.throws(() => measurePass(5, { clock: () => 4, resourceUsage: () => ({ maxRSS: 1 }) }), /measurement unavailable/u);
  assert.throws(() => measurePass(0, { clock: () => 1, resourceUsage: () => ({ maxRSS: NaN }) }), /measurement unavailable/u);
});

test('idle-run-under-budget-on-fixture', (t) => {
  const f = fixture(t);
  const conductUrl = pathToFileURL(path.resolve(rootModule, 'conduct.mjs')).href;
  const measureUrl = pathToFileURL(path.resolve(rootModule, 'measure.mjs')).href;
  const script = `
    const started = performance.now();
    const { main } = await import(${JSON.stringify(conductUrl)});
    const { withResourceMeasurement } = await import(${JSON.stringify(measureUrl)});
    const root = process.argv[1], env = { LOCALAPPDATA: process.argv[2] };
    const run = (command, args) => {
      if (command === 'git' && args[0] === 'show') return { status: 0, stdout: '{"level":0}' };
      if (command === 'git' && args[0] === 'rev-parse') return { status: 0, stdout: '.git/factory/gate-result.json\\n' };
      throw new Error('unexpected runner call');
    };
    const options = withResourceMeasurement({ root, env, run,
      getFacts: () => ({ generatedAt: new Date().toISOString(),
        git: { snapshots: [{ ref: 'origin/develop', items: {} }], links: [], divergences: [] },
        github: { value: { pulls: [], truncated: { pulls: false } } },
        usage: { value: { label: 'proxy', pct5h: 0, pct7d: 0 } } }),
      getLedger: () => [], getRequests: () => [], getRounds: () => [], getStarter: () => ({ items: [], findings: [] }) });
    const result = await main(['--root', root], options);
    process.stdout.write(JSON.stringify({ durationMs: performance.now() - started,
      peakMemoryBytes: process.resourceUsage().maxRSS * 1024, record: result }));
  `;
  const started = performance.now();
  const child = spawnSync(process.execPath, ['--input-type=module', '-e', script, f.root, f.env.LOCALAPPDATA],
    { encoding: 'utf8', windowsHide: true, timeout: 120000 });
  const elapsed = performance.now() - started;
  assert.equal(child.status, 0, child.stderr);
  const measured = JSON.parse(child.stdout);
  assert.ok(elapsed <= 120000, `fresh process took ${elapsed} ms`);
  assert.ok(measured.durationMs <= 120000, `pass took ${measured.durationMs} ms`);
  assert.ok(measured.peakMemoryBytes <= BUDGET_MEMORY_BYTES, `peak was ${measured.peakMemoryBytes} bytes`);
  assert.equal(measured.record.overBudget, false);
  const saved = JSON.parse(fs.readFileSync(path.join(f.local, 'conductor.json'), 'utf8'));
  assert.equal(saved.peakMemoryBytes, measured.record.peakMemoryBytes);
  assert.ok(saved.seconds >= 0);
  t.diagnostic(`fresh process ${elapsed.toFixed(1)} ms, peak ${measured.peakMemoryBytes} bytes`);
});

test('over-budget-flagged', async (t) => {
  const f = fixture(t);
  const measure = (ms, kb) => measurePass(0, { clock: () => ms, resourceUsage: () => ({ maxRSS: kb }) });
  assert.equal(measure(120000, 100 * 1024).overBudget, false);
  assert.equal(measure(120001, 100 * 1024).overBudget, true);
  assert.equal(measure(120000, 100 * 1024 + 1).overBudget, true);
  assert.equal(measure(1, 150 * 1024).overBudget, true);
  const result = await main(['--root', f.root], { ...f.options, measure: () => measure(1, 100 * 1024 + 1) });
  assert.equal(result.overBudget, true);
  assert.ok(result.health.some((entry) => entry.kind === 'resource-budget'));
  assert.ok(JSON.parse(fs.readFileSync(path.join(f.local, 'conductor.json'), 'utf8')).health
    .some((entry) => entry.kind === 'resource-budget'));
});

test('over-budget-real-log-is-finding', async (t) => {
  const f = fixture(t);
  const dir = resolveLogDir(f.env);
  const report = () => readScheduledTaskBudget({ env: f.env, now: () => at });
  assert.equal(report().unknown, true);
  assert.equal(scheduledTaskFindings(report())[0].kind, 'task-resource-unknown');
  const log = (durationMs) => appendRun(dir, 'factory-watchdog', {
    start: new Date(at - durationMs), end: new Date(at), exitCode: 0,
    steps: [{ command: 'watchdog --act', exitCode: 0, output: '' },
      { command: 'sweep', exitCode: 0, output: '' }, { command: 'conduct --scheduled', exitCode: 0, output: '' }],
  });
  assert.equal(log(120000).ok, true);
  assert.equal(report().timeOverBudget, false);
  assert.equal(report().overBudget, null);
  assert.equal(scheduledTaskFindings(report())[0].kind, 'task-memory-unknown');
  assert.equal(log(121001).ok, true);
  const observed = report();
  assert.equal(observed.seconds, 121.001);
  assert.equal(observed.peakMemoryBytes, null);
  assert.match(observed.memoryUnknown, /does not record/u);
  assert.equal(observed.overBudget, true);
  const result = await main(['--root', f.root, '--act'], withResourceMeasurement({ ...f.options,
    recordShadow: () => ({ recorded: true }), heartbeat: () => ({ result: 'written' }), runActions: () => [] }));
  const summary = result.plan.find((entry) => entry.command?.type === 'write-daily-summary');
  const finding = summary.command.content.health.find((entry) => entry.kind === 'task-resource-budget');
  assert.equal(finding.since, new Date(at).toISOString());
  assert.match(finding.reason, /121\.001/u);
  assert.deepEqual(finding.evidence, [path.join(dir, 'index.json')]);
  assert.equal(result.overBudget, false);
  const board = JSON.parse(fs.readFileSync(path.join(f.local, 'board', 'summary-2026-12-09.json'), 'utf8'));
  assert.ok(board.health.some((entry) => entry.kind === 'task-resource-budget'));
  fs.writeFileSync(path.join(dir, 'index.json'), '{');
  assert.equal(report().unknown, true);
});
