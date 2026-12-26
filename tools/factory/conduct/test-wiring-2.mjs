import assert from 'node:assert/strict';
import { spawn, spawnSync } from 'node:child_process';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import { test } from 'node:test';
import { fileURLToPath, pathToFileURL } from 'node:url';
import { recordTouch } from '../touch/touch.mjs';
import { main, measurePass } from './conduct.mjs';
import { readDailySnapshot } from './snapshot.mjs';
import { reportShadow } from './shadow.mjs';

const head = 'a'.repeat(40);
const start = Date.parse('2026-12-09T12:00:00.000Z');
const ok = (stdout) => ({ status: 0, stdout });

function fixture(t) {
  const root = fs.mkdtempSync(path.join(os.tmpdir(), 'conduct-wiring-2-'));
  t.after(() => fs.rmSync(root, { recursive: true, force: true }));
  fs.mkdirSync(path.join(root, '.forge'));
  const env = { LOCALAPPDATA: path.join(root, 'local') };
  const local = path.join(env.LOCALAPPDATA, 'Unravis', 'factory');
  const writes = [];
  let time = start;
  const now = () => time;
  const run = (command, args) => {
    if (command === 'git' && args[0] === 'show') return ok('{"level":0}');
    if (command === 'git' && args[0] === 'rev-parse') return ok('.git/factory/gate-result.json\n');
    if (command === 'gh' && args[1] === 'repos/{owner}/{repo}/commits/develop') {
      return ok(JSON.stringify({ sha: head, html_url: `https://github.com/example/repo/commit/${head}` }));
    }
    if (command === 'gh' && args[1] === `repos/{owner}/{repo}/commits/${head}/statuses?per_page=100`) return ok('[[]]');
    if (command === 'gh' && args[1] === `repos/{owner}/{repo}/statuses/${head}` && args.includes('POST')) {
      const fields = Object.fromEntries(args.filter((arg) => arg.includes('=')).map((arg) => {
        const index = arg.indexOf('=');
        return [arg.slice(0, index), arg.slice(index + 1)];
      }));
      writes.push(fields);
      return ok('{}');
    }
    throw new Error('unexpected runner call');
  };
  const state = { item: 'example', stage: 'implement', links: { pr: 42, branch: 'example' }, blockers: [] };
  const repo = { full_name: 'example/repo' };
  const pr = { number: 42, state: 'open', head: { sha: head, ref: 'example', repo },
    base: { ref: 'develop', repo }, html_url: 'https://example.test/pr/42' };
  const getFacts = () => ({ generatedAt: new Date(time).toISOString(),
    git: { snapshots: [{ ref: 'origin/develop', items: { example: { value: state } } },
      { ref: head, items: { example: { value: state } } }], links: [], divergences: [] },
    github: { value: { pulls: [pr], heads: { [head]: { statuses: [], checkRuns: [
      { name: 'fast-build', status: 'completed', conclusion: 'failure', html_url: 'https://example.test/check' },
    ], requiredChecks: [{ name: 'fast-build' }] } }, truncated: { pulls: false,
      heads: { [head]: { statuses: false, checkRuns: false } } } } },
    items: { example: { packets: { state: 'pass', rev: head, evidence: 'https://example.test/packets' } } },
    usage: { value: { label: 'proxy', pct5h: 10, pct7d: 10 } } });
  const options = { env, now, run, getFacts, getLedger: () => [], getRequests: () => [],
    getRounds: () => [], getStarter: () => ({ items: [], findings: [] }) };
  const pass = (extra = {}, args = []) => main(['--root', root, ...args], { ...options, ...extra });
  return { root, env, local, now, writes, pass, getFacts, advance: (ms) => { time += ms; } };
}

test('pass-records-shadow-plan', async (t) => {
  const f = fixture(t);
  const result = await f.pass({}, ['--scheduled']);
  const file = path.join(f.local, 'shadow', '2026-12-09.jsonl');
  const row = JSON.parse(fs.readFileSync(file, 'utf8').trim());
  assert.equal(row.timestamp, new Date(start).toISOString());
  assert.equal(row.scheduled, true);
  assert.deepEqual(row.plan.map((entry) => entry.key), result.plan.map((entry) => entry.key));
  assert.ok(row.plan.length > 0);
  assert.equal(row.opportunities.items[0].head, head);
  assert.equal(row.opportunities.items[0].gates[0].state, 'unknown');
  assert.equal(row.opportunities.complete, false);
  f.advance(600000);
  await f.pass({}, ['--act']);
  const lines = fs.readFileSync(file, 'utf8').trim().split('\n').map(JSON.parse);
  assert.equal(lines.length, 2);
  assert.equal(lines[1].seq, 2);
  assert.equal(lines[1].scheduled, false);
});

test('pass-sets-heartbeat', async (t) => {
  const f = fixture(t);
  await f.pass({}, ['--scheduled']);
  f.advance(600000);
  await f.pass({}, ['--scheduled']);
  assert.equal(f.writes.length, 2);
  assert.ok(f.writes.every((entry) => entry.context === 'factory/conductor' && entry.state === 'success'));
  assert.notEqual(f.writes[0].target_url, f.writes[1].target_url);
  const record = JSON.parse(fs.readFileSync(path.join(f.local, 'liveness.json'), 'utf8'));
  assert.equal(record.ageSeconds, 600);
  assert.equal(record.lastSuccessfulAt, new Date(start + 600000).toISOString());
});

test('pass-takes-daily-snapshot', async (t) => {
  const f = fixture(t);
  const result = await f.pass();
  const day = readDailySnapshot('2026-12-09', f).value;
  assert.equal(day.items[0].item, 'example');
  assert.equal(day.gates.example['packets-verified'].state, 'pass');
  assert.equal(day.gates.example['ci-green'].state, 'fail');
  assert.ok(Array.isArray(day.health));
  assert.ok(result.plan.length);
  f.advance(600000);
  await f.pass({ getFacts: () => ({ ...f.getFacts(), git: { unknown: true } }) });
  assert.deepEqual(readDailySnapshot('2026-12-09', f).value, day);
  f.advance(86400000);
  const skipped = await f.pass({ getFacts: () => ({ ...f.getFacts(), git: { unknown: true } }) });
  assert.equal(readDailySnapshot('2026-12-10', f).unknown, true);
  const why = skipped.health.find((entry) => entry.kind === 'snapshot-skipped');
  assert.match(why.evidence[0], /origin\/develop could not be read/u, 'the finding says what was missing');
  await f.pass();
  const next = readDailySnapshot('2026-12-10', f).value;
  assert.equal(next.items[0].item, 'example');
  assert.equal(next.gates.example['ci-green'].state, 'fail');
});

test('pass-writes-measurement', async (t) => {
  const f = fixture(t);
  recordTouch('nudge', f);
  const result = await f.pass();
  const record = JSON.parse(fs.readFileSync(path.join(f.local, 'conductor.json'), 'utf8'));
  assert.ok(Number.isFinite(record.seconds) && record.seconds >= 0);
  assert.equal(record.seconds, record.durationMs / 1000);
  assert.ok(Number.isFinite(record.peakMemoryBytes) && record.peakMemoryBytes > 0);
  assert.equal(record.overBudget, record.durationMs > 120000 || record.peakMemoryBytes > 256 * 1024 * 1024);
  assert.deepEqual(result.touches, record.touches);
  assert.equal(record.touches.sampleSize, 1);
  assert.equal(record.touches.perReason.nudge, 1);
  assert.equal(record.touches.source, 'touches.jsonl');
});

test('recorder-failure-is-health-finding-not-stop', async (t) => {
  for (const [option, kind] of [['recordShadow', 'shadow-unknown'], ['heartbeat', 'liveness-unknown'],
    ['snapshotDay', 'snapshot-unknown'], ['measure', 'measurement-unknown']]) {
    const f = fixture(t);
    let executed = 0;
    const result = await f.pass({ [option]: () => { throw new Error('sensitive details'); },
      runActions: (actions) => { executed++; return actions.map((action) => ({ action, result: 'written' })); } }, ['--act']);
    assert.ok(result.plan.length > 0, option);
    assert.equal(executed, 1, option);
    assert.ok(result.health.some((entry) => entry.kind === kind), option);
    assert.doesNotMatch(JSON.stringify(result.health), /sensitive details/u);
    const saved = JSON.parse(fs.readFileSync(path.join(f.local, 'conductor.json'), 'utf8'));
    assert.ok(saved.health.some((entry) => entry.kind === kind), option);
    if (option !== 'recordShadow') assert.ok(fs.existsSync(path.join(f.local, 'shadow', '2026-12-09.jsonl')));
    if (option !== 'heartbeat') assert.equal(f.writes.length, 1);
    if (option !== 'snapshotDay') assert.ok(readDailySnapshot('2026-12-09', f).value);
  }
});

test('failed-pass-still-publishes-failure-and-measurement', async (t) => {
  const f = fixture(t);
  await assert.rejects(f.pass({ getFacts: () => { throw new Error('observation failed'); } }, ['--scheduled']), /observation failed/u);
  assert.equal(f.writes[0].state, 'failure');
  const saved = JSON.parse(fs.readFileSync(path.join(f.local, 'conductor.json'), 'utf8'));
  assert.ok(saved.seconds >= 0);
  assert.ok(saved.peakMemoryBytes > 0);
  assert.equal(readDailySnapshot('2026-12-09', f).unknown, true);
  assert.ok(saved.health.some((entry) => entry.kind === 'snapshot-skipped'));
});

test('refused-shadow-and-unpublished-heartbeat-are-findings', async (t) => {
  const f = fixture(t);
  const result = await f.pass({ recordShadow: () => ({ recorded: false, reason: 'day-cap' }),
    heartbeat: () => ({ result: 'unknown', reason: 'unavailable' }),
    measure: () => ({ durationMs: 121000, seconds: 121, peakMemoryBytes: 1, overBudget: true }) }, ['--scheduled']);
  assert.deepEqual(result.health.map((entry) => entry.kind), ['shadow-unknown', 'liveness-unknown', 'resource-budget']);
  const health = readDailySnapshot('2026-12-09', f).value.health;
  assert.ok(health.some((entry) => entry.kind === 'shadow-unknown'));
  assert.ok(health.some((entry) => entry.kind === 'liveness-unknown'));
});

test('unreadable-existing-snapshot-and-pass-record-are-findings', async (t) => {
  const f = fixture(t);
  const snapshots = path.join(f.local, 'snapshots');
  fs.mkdirSync(snapshots, { recursive: true });
  fs.writeFileSync(path.join(snapshots, '2026-12-09.json'), '{bad');
  fs.mkdirSync(path.join(f.local, 'conductor.json'));
  const result = await f.pass();
  assert.ok(result.health.some((entry) => entry.kind === 'snapshot-unknown'));
  assert.ok(result.health.some((entry) => entry.kind === 'measurement-unknown'));
  assert.ok(result.plan.length);
  assert.equal(fs.existsSync(path.join(f.local, 'conductor.lock')), false);
});

test('manual modes do not publish heartbeat or shadow, including failures', async (t) => {
  for (const mode of ['--dry-run', '--plan']) {
    const f = fixture(t);
    let heartbeatCalls = 0, shadowCalls = 0;
    const overrides = { heartbeat: () => { heartbeatCalls++; }, recordShadow: () => { shadowCalls++; } };
    await f.pass(overrides, [mode]);
    await f.pass({}, [mode]);
    await assert.rejects(f.pass({ ...overrides, getFacts: () => { throw new Error('bad facts'); } }, [mode]), /bad facts/u);
    assert.equal(heartbeatCalls, 0, mode);
    assert.equal(shadowCalls, 0, mode);
    assert.equal(f.writes.length, 0, mode);
    assert.equal(fs.existsSync(path.join(f.local, 'shadow')), false, mode);
    assert.equal(fs.existsSync(path.join(f.local, 'liveness.json')), false, mode);
  }
});

test('incomplete first pass leaves the day open for complete observations', async (t) => {
  for (const incomplete of [
    (facts) => ({ ...facts, git: { unknown: true } }),
    (facts) => ({ ...facts, github: { value: { ...facts.github.value, truncated: { pulls: true } } } }),
    (facts) => ({ ...facts, git: { ...facts.git, snapshots: facts.git.snapshots.slice(0, 1) } }),
    (facts) => ({ ...facts, github: { value: { ...facts.github.value, pulls: [] } } }),
  ]) {
    const f = fixture(t);
    const first = await f.pass({ getFacts: () => incomplete(f.getFacts()) }, ['--scheduled']);
    assert.ok(first.health.some((entry) => entry.kind === 'snapshot-skipped'));
    assert.equal(readDailySnapshot('2026-12-09', f).unknown, true);
    f.advance(600000);
    await f.pass({}, ['--scheduled']);
    const saved = readDailySnapshot('2026-12-09', f).value;
    assert.equal(saved.items[0].item, 'example');
    assert.equal(saved.gates.example['ci-green'].state, 'fail');
  }
});

test('failed observation, starter and planner produce safe shadow gaps and recover', async (t) => {
  for (const option of ['getFacts', 'getStarter', 'makePlan']) {
    const f = fixture(t);
    await f.pass({}, ['--scheduled']);
    f.advance(600000);
    await assert.rejects(f.pass({ [option]: () => { throw new Error('secret credentials and stack'); } }, ['--scheduled']),
      /secret credentials/u);
    const file = path.join(f.local, 'shadow', '2026-12-09.jsonl');
    const gap = JSON.parse(fs.readFileSync(file, 'utf8').trim().split('\n')[1]);
    assert.equal(gap.plan, null);
    assert.equal(gap.failed, true);
    assert.equal(gap.type, 'gap');
    assert.equal(gap.reason, `conductor ${{ getFacts: 'observation', getStarter: 'starter', makePlan: 'planning' }[option]} failed`);
    assert.doesNotMatch(JSON.stringify(gap), /secret|stack/u);
    f.advance(600000);
    await f.pass({}, ['--act']);
    const report = reportShadow({ directory: path.dirname(file), from: '2026-12-09T00:00:00.000Z', to: '2026-12-10T00:00:00.000Z' });
    assert.equal(report.gapRecords, 1);
    assert.equal(report.passes, 2);
    assert.deepEqual(report.chainBreaks, []);
    assert.equal(report.malformedLines.count, 0);
  }
  for (const option of ['getFacts', 'getStarter', 'makePlan']) {
    const f = fixture(t);
    await assert.rejects(f.pass({ [option]: () => { throw new Error('failed'); } }, ['--act']), /failed/u);
    assert.equal(readDailySnapshot('2026-12-09', f).unknown, true);
    const gap = JSON.parse(fs.readFileSync(path.join(f.local, 'shadow', '2026-12-09.jsonl'), 'utf8'));
    assert.equal(gap.scheduled, false);
    assert.equal(gap.plan, null);
    assert.equal(gap.failed, true);
    f.advance(600000);
    await f.pass({}, ['--scheduled']);
    assert.equal(readDailySnapshot('2026-12-09', f).value.items[0].item, 'example');
  }
});

test('recorder findings appear beside unchanged plan and in the desk summary', async (t) => {
  for (const [option, kind] of [['heartbeat', 'liveness-unknown'], ['snapshotDay', 'snapshot-unknown'],
    ['measure', 'measurement-unknown'], ['recordShadow', 'shadow-unknown'], ['measure', 'resource-budget']]) {
    const f = fixture(t);
    const failure = kind === 'resource-budget'
      ? () => ({ durationMs: 120001, seconds: 120.001, peakMemoryBytes: 1, overBudget: true })
      : () => { throw new Error('secret'); };
    const first = await f.pass({ [option]: failure }, ['--act']);
    const desk = JSON.parse(fs.readFileSync(path.join(f.local, 'board', 'summary-2026-12-09.json'), 'utf8'));
    assert.ok(desk.health.some((entry) => entry.kind === kind), kind);
    assert.ok(first.recorderSummary.command.content.health.some((entry) => entry.kind === kind), kind);
    assert.equal(first.plan.some((action) => action.command?.content?.health?.some((entry) => entry.kind === kind)), false);
    const second = await f.pass({}, ['--act']);
    assert.deepEqual(second.plan, first.plan, kind);
    assert.equal(second.planHash, first.planHash, kind);
  }
});

test('placeholder budgets have inclusive boundaries', () => {
  const measure = (ms, kb) => measurePass(0, { clock: () => ms, resourceUsage: () => ({ maxRSS: kb }) });
  assert.equal(measure(120000, 256 * 1024).overBudget, false);
  assert.equal(measure(120001, 256 * 1024).overBudget, true);
  assert.equal(measure(120000, 256 * 1024 + 1).overBudget, true);
  assert.equal(measure(17700, 150 * 1024).overBudget, false);
});

test('recorder findings augment an existing summary without changing the plan', async (t) => {
  const f = fixture(t);
  const original = { key: 'summary-2026-12-09', kind: 'note', why: 'summary',
    command: { type: 'write-daily-summary', filename: 'summary-2026-12-09.json',
      content: { date: '2026-12-09', decisions: [], health: [{ kind: 'existing', reason: 'existing', since: new Date(start).toISOString(), evidence: [] }] } } };
  const plan = [structuredClone(original)];
  const result = await f.pass({ makePlan: () => plan, heartbeat: () => { throw new Error('unavailable'); } }, ['--act']);
  assert.deepEqual(result.plan, [original]);
  assert.deepEqual(plan, [original]);
  assert.deepEqual(result.recorderSummary.command.content.health.map((entry) => entry.kind), ['existing', 'liveness-unknown']);
  const desk = JSON.parse(fs.readFileSync(path.join(f.local, 'board', 'summary-2026-12-09.json'), 'utf8'));
  assert.deepEqual(desk.health.map((entry) => entry.kind), ['existing', 'liveness-unknown']);
});

test('pass deadline skips remaining recorders using the injected clock', async (t) => {
  const f = fixture(t);
  let heartbeatCalls = 0, snapshotCalls = 0, measureCalls = 0;
  const result = await f.pass({
    recordShadow: () => { f.advance(150000); return { recorded: true }; },
    heartbeat: () => { heartbeatCalls++; },
    snapshotDay: () => { snapshotCalls++; },
    measure: () => { measureCalls++; },
  }, ['--scheduled']);
  assert.equal(heartbeatCalls, 0);
  assert.equal(snapshotCalls, 0);
  assert.equal(measureCalls, 0);
  assert.equal(result.health.filter((entry) => entry.kind === 'pass-deadline').length, 1);
  assert.ok(result.recorderSummary.command.content.health.some((entry) => entry.kind === 'pass-deadline'));
  assert.equal(readDailySnapshot('2026-12-09', f).unknown, true);
  assert.equal(fs.existsSync(path.join(f.local, 'conductor.lock')), false);
});

test('deadline bounds a stalled recorder and stalled observation', async (t) => {
  for (const option of ['heartbeat', 'getFacts']) {
    const f = fixture(t);
    let later = 0, signal;
    const before = performance.now();
    // The deadline must be long enough for a busy CI PC to reach the stalled call, or the pass ends before it (seen at 40 ms).
    const pending = f.pass({ deadlineMs: 2000, [option]: (options) => { signal = options.signal; return new Promise(() => {}); },
      snapshotDay: () => { later++; }, measure: () => { later++; } }, ['--scheduled']);
    if (option === 'getFacts') await assert.rejects(pending, /deadline exceeded/u);
    else assert.ok((await pending).health.some((entry) => entry.kind === 'pass-deadline'));
    // Both calls never resolve, so ending at all shows the deadline bounded them.
    assert.ok(performance.now() - before < 30_000);
    assert.equal(signal.aborted, true);
    assert.equal(later, 0);
    assert.ok(JSON.parse(fs.readFileSync(path.join(f.local, 'conductor.json'), 'utf8')).health.some((entry) => entry.kind === 'pass-deadline'));
    assert.equal(fs.existsSync(path.join(f.local, 'conductor.lock')), false);
  }
});

// Resolves once the child's stdout contains `text`; rejects (child never started)
// if it does not appear within capMs or the child exits before printing it.
function waitForLine(child, text, capMs) {
  return new Promise((resolve, reject) => {
    let out = '';
    const finish = (fn, value) => { clearTimeout(timer); child.stdout.off('data', onData); child.off('close', onClose); fn(value); };
    const onData = (chunk) => { out += chunk; if (out.includes(text)) finish(resolve, out); };
    const onClose = () => finish(reject, new Error(`child never started: exited before printing ${JSON.stringify(text)}`));
    const timer = setTimeout(() => finish(reject, new Error(`child never started: no ${JSON.stringify(text)} within ${capMs}ms`)), capMs);
    child.stdout.setEncoding('utf8');
    child.stdout.on('data', onData);
    child.on('close', onClose);
  });
}

test('waitForLine rejects with the phase message when the child never prints, resolves when it does', async () => {
  const spawnNode = (script) => spawn(process.execPath, ['-e', script], { windowsHide: true, stdio: ['ignore', 'pipe', 'pipe'] });
  const silent = spawnNode('setTimeout(() => {}, 30000)');
  try {
    await assert.rejects(waitForLine(silent, 'ready\n', 300), /child never started/u);
  } finally { silent.kill('SIGKILL'); }
  const talker = spawnNode("process.stdout.write('ready\\n'); setTimeout(() => {}, 30000)");
  try {
    assert.equal(await waitForLine(talker, 'ready\n', 90000), 'ready\n');
  } finally { talker.kill('SIGKILL'); }
});

test('external scheduler watchdog stops a blocked event loop', async () => {
  const code = `
    import fs from 'node:fs';
    import { startDeadlineWatchdog } from ${JSON.stringify(new URL('./conduct.mjs', import.meta.url).href)};
    startDeadlineWatchdog(1000);
    fs.writeSync(1, 'blocked\\n');
    while (true) {}
  `;
  const entry = fileURLToPath(new URL('./test-wiring-2.mjs', import.meta.url));
  const child = spawn(process.execPath, ['--input-type=module', '-e', code, entry],
    { windowsHide: true, stdio: ['ignore', 'pipe', 'pipe'] });
  let stdout = '';
  let stderr = '';
  child.stdout.on('data', (chunk) => { stdout += chunk; });
  child.stderr.on('data', (chunk) => { stderr += chunk; });
  child.stderr.setEncoding('utf8');
  let exit;
  const exited = new Promise((resolve) => child.once('exit', (status, signal) => { exit = { status, signal }; resolve(); }));
  let killedByTest = false;
  const killChild = () => { if (!exit) { killedByTest = true; child.kill('SIGKILL'); } };
  // Whole test is capped at 90 s: 82 s for startup plus 8 s for the watchdog.
  try {
    // Phase 1 has no load-sensitive budget beyond the hard cap: slow node startup/import is not a watchdog failure.
    await waitForLine(child, 'blocked\n', 82000);
    // The clock starts at the marker, not at spawn: the watchdog is armed just before
    // 'blocked' is written, so only time after the marker measures the 1000 ms deadline
    // and is independent of how long node startup and module import took on a loaded machine.
    let timer;
    const timedOut = new Promise((resolve) => { timer = setTimeout(() => resolve('timeout'), 8000); });
    const result = await Promise.race([exited.then(() => 'exited'), timedOut]);
    clearTimeout(timer);
    if (result === 'timeout') throw new Error(`watchdog never stopped the child within 8000ms of 'blocked' (deadline 1000ms)\n${stderr}`);
  } finally {
    killChild();
  }
  await exited;
  assert.equal(killedByTest, false, 'test had to kill the child');
  assert.equal(stdout, 'blocked\n', stderr);
  assert.ok(exit.status !== 0 || exit.signal, `child exited normally: ${JSON.stringify(exit)}\n${stderr}`);
});

test('json and text expose recorder health without telemetry', (t) => {
  const f = fixture(t);
  const code = `
    import { cli } from ${JSON.stringify(new URL('./conduct.mjs', import.meta.url).href)};
    process.exitCode = await cli(['--root', ${JSON.stringify(f.root)}, '--act', ...JSON.parse(process.argv[2])], {
      env: ${JSON.stringify(f.env)}, now: () => ${start},
      run: (command, args) => command === 'git' && args[0] === 'show'
        ? { status: 0, stdout: '{"level":0}' } : { status: 1, stdout: '' },
      getFacts: () => (${JSON.stringify(f.getFacts())}), getLedger: () => [], getRequests: () => [], getRounds: () => [],
      getStarter: () => ({ items: [], findings: [] }), heartbeat: () => { throw new Error('secret'); },
      runActions: () => []
    });
  `;
  const entry = fileURLToPath(new URL('./test-wiring-2.mjs', import.meta.url));
  const json = spawnSync(process.execPath, ['--input-type=module', '-e', code, entry, '["--json"]'], { encoding: 'utf8' });
  assert.equal(json.status, 0, json.stderr);
  const value = JSON.parse(json.stdout);
  assert.ok(value.health.some((entry) => entry.kind === 'liveness-unknown'));
  assert.ok(value.recorderSummary.command.content.health.some((entry) => entry.kind === 'liveness-unknown'));
  assert.equal(value.plan.some((entry) => entry.command?.content?.health?.some((row) => row.kind === 'liveness-unknown')), false);
  const specialEntry = path.join(f.root, 'entry # %.mjs');
  fs.writeFileSync(specialEntry, '');
  const text = spawnSync(process.execPath, ['--input-type=module', '-e', code, fileURLToPath(pathToFileURL(specialEntry)), '[]'], { encoding: 'utf8' });
  assert.equal(text.status, 0, text.stderr);
  assert.match(text.stdout, /health \| liveness-unknown/u);
  assert.doesNotMatch(text.stdout, /secret/u);
});

test('telemetry-is-available-through-cli', (t) => {
  const f = fixture(t);
  recordTouch('approval', f);
  const code = `
    import { cli } from ${JSON.stringify(new URL('./conduct.mjs', import.meta.url).href)};
    const head = ${JSON.stringify(head)};
    const facts = ${JSON.stringify(f.getFacts())};
    const run = (command, args) => {
      if (command === 'git' && args[0] === 'show') return { status: 0, stdout: '{"level":0}' };
      if (command === 'git' && args[0] === 'rev-parse') return { status: 0, stdout: '.git/factory/gate-result.json' };
      if (command === 'gh' && args[1] === 'repos/{owner}/{repo}/commits/develop')
        return { status: 0, stdout: JSON.stringify({ sha: head, html_url: 'https://github.com/example/repo/commit/' + head }) };
      if (command === 'gh' && args[1].includes('/statuses?')) return { status: 0, stdout: '[[]]' };
      if (command === 'gh' && args.includes('POST')) return { status: 0, stdout: '{}' };
      throw new Error('unexpected runner call');
    };
    process.exitCode = await cli(['--root', ${JSON.stringify(f.root)}, '--json', '--telemetry'], {
      env: ${JSON.stringify(f.env)}, now: () => ${start}, run, getFacts: () => facts,
      getLedger: () => [], getRequests: () => [], getRounds: () => [], getStarter: () => ({ items: [], findings: [] })
    });
  `;
  const child = spawnSync(process.execPath, ['--input-type=module', '-e', code], { encoding: 'utf8', windowsHide: true });
  assert.equal(child.status, 0, child.stderr);
  assert.equal(child.stderr, '');
  const value = JSON.parse(child.stdout);
  assert.equal(value.touches.perReason.approval, 1);
  assert.ok(value.measurement.peakMemoryBytes > 0);
  assert.deepEqual(value.health, []);
  assert.ok(value.plan.length);
});
