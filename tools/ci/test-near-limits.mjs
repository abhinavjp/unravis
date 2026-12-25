// Run: node --test tools/ci/test-near-limits.mjs
import assert from 'node:assert/strict';
import { execFileSync } from 'node:child_process';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import test from 'node:test';
import { baseName, describe, githubSamples, main, nearLimits, packetSamples, readLimits, workflowText } from './near-limits.mjs';

const root = path.resolve(import.meta.dirname, '../..');
const NOW = Date.parse('2026-12-24T00:00:00Z');
const at = (minutes) => new Date(NOW - 3_600_000 + minutes * 60_000).toISOString();

test('limits are read per job, by the name GitHub shows, and an expression is no limit', () => {
  const limits = readLimits(['on: push', 'jobs:', '  go-tests:', '    timeout-minutes: 18 # why', '    name: go-tests (${{ matrix.shard }}/4)',
    '    steps:', '      - name: x', '        timeout-minutes: 2', '  web:', '    timeout-minutes: 5', '  odd:', '    timeout-minutes: ${{ inputs.t }}', '  none:', '    steps: []', ''].join('\r\n'));
  assert.deepEqual([...limits], [['go-tests', 18], ['web', 5]]);
  assert.equal(baseName('go-tests (3/4)'), 'go-tests');
  assert.equal(baseName('smoke (windows-2025)'), 'smoke');
  assert.equal(baseName('build'), 'build');
});

test('the real workflows give a limit for every job that has one', () => {
  for (const file of ['ci.yml', 'fast-gate.yml', 'release.yml']) {
    const text = fs.readFileSync(path.join(root, '.github/workflows', file), 'utf8');
    assert.equal(readLimits(text).size, text.match(/^ {4}timeout-minutes:/gmu).length, file);
  }
});

test('a work tree without .github, as the factory uses, still gives the limits', (t) => {
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), 'near-limits-'));
  t.after(() => fs.rmSync(dir, { recursive: true, force: true }));
  const git = (...a) => execFileSync('git', ['-C', dir, '-c', 'user.name=t', '-c', 'user.email=t@example.com', '-c', 'commit.gpgsign=false', ...a], { stdio: 'pipe', windowsHide: true });
  for (const [file, text] of [['.github/workflows/ci.yml', 'jobs:\n  web:\n    timeout-minutes: 5\n'], ['tools/a.txt', 'a']]) {
    fs.mkdirSync(path.dirname(path.join(dir, file)), { recursive: true }); fs.writeFileSync(path.join(dir, file), text);
  }
  git('init', '-q'); git('add', '.'); git('commit', '-qm', 'base'); git('sparse-checkout', 'set', '--cone', 'tools');
  assert.ok(!fs.existsSync(path.join(dir, '.github')), 'the folder is really left out');
  assert.deepEqual([...readLimits(workflowText(dir, 'ci.yml'))], [['web', 5]]);
  assert.throws(() => workflowText(dir, 'none.yml'));
});

test('the rc.100 case warns: 11.6 of 12 minutes; 6 of 12 does not', () => {
  const near = nearLimits([{ check: 'ci: go-tests', minutes: 11.6, limit: 12 }, { check: 'ci: go-tests', minutes: 6, limit: 12 }, { check: 'ci: web', minutes: 6, limit: 12 },
    { check: 'bad', minutes: Number.NaN, limit: 12 }, { check: 'bad', minutes: 9, limit: undefined }, { check: 'cut', minutes: 5.1, limit: 5 }]);
  assert.deepEqual(near.map((c) => c.check), ['cut', 'ci: go-tests']);
  assert.match(describe(near[0]), /^cut reached its limit: slowest 5\.1 of 5 min/u);
  assert.equal(describe(near[1]), 'ci: go-tests came within 0.4 min of its limit: slowest 11.6 of 12 min, over 70% in 1 of 2 read');
});

function fixture(t, { minutes }) {
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), 'near-limits-'));
  t.after(() => fs.rmSync(dir, { recursive: true, force: true }));
  const workflows = path.join(dir, '.github/workflows');
  fs.mkdirSync(workflows, { recursive: true });
  for (const file of ['ci.yml', 'fast-gate.yml', 'release.yml']) fs.writeFileSync(path.join(workflows, file), 'jobs:\n  go-tests:\n    timeout-minutes: 12\n');
  const factory = path.join(dir, 'Unravis/factory/packets');
  const packet = (id, finishedAt) => {
    fs.mkdirSync(path.join(factory, id), { recursive: true });
    fs.writeFileSync(path.join(factory, id, 'packet.json'), JSON.stringify({ steps: [{ name: 'gates', timeoutMinutes: 150 }, { name: 'later', timeoutMinutes: 1 }] }));
    fs.writeFileSync(path.join(factory, id, 'progress.json'), JSON.stringify({ steps: { gates: { startedAt: at(-120), evidence: { finishedAt } }, later: { startedAt: at(0) } } }));
  };
  packet('rc-new', at(0)); packet('rc-old', '2026-12-01T00:00:00Z'); packet('other', at(0));
  fs.mkdirSync(path.join(factory, 'rc-broken'));
  const calls = [];
  const gh = async (args) => {
    calls.push(args[1]);
    if (/\/workflows\//u.test(args[1])) return JSON.stringify({ workflow_runs: [{ id: 7 }] });
    return JSON.stringify({ jobs: [{ name: 'go-tests (3/4)', conclusion: 'success', started_at: at(0), completed_at: at(minutes) },
      { name: 'go-tests (4/4)', conclusion: 'skipped', started_at: at(0), completed_at: at(50) }, { name: 'unknown', conclusion: 'success', started_at: at(0), completed_at: at(50) }] });
  };
  return { dir, gh, calls, env: { LOCALAPPDATA: dir } };
}

test('GitHub jobs are matched to their limit; skipped and unknown ones are left out', async (t) => {
  const f = fixture(t, { minutes: 11.6 });
  const samples = await githubSamples({ root: f.dir, repo: 'o/r', since: NOW - 86_400_000, maxRuns: 3, gh: f.gh });
  assert.deepEqual(samples.map((s) => [s.check, Math.round(s.minutes * 10) / 10, s.limit]), [['ci: go-tests', 11.6, 12], ['fast-gate: go-tests', 11.6, 12], ['release: go-tests', 11.6, 12]]);
  assert.match(f.calls[0], /created=>=2026-12-23T00:00:00Z&per_page=100&page=1$/u);
});

test('of many runs on several pages, the newest and the longest are read', async (t) => {
  const f = fixture(t, { minutes: 1 });
  const run = (id, minutes) => ({ id, run_started_at: at(0), updated_at: at(minutes) });
  const pages = [Array.from({ length: 100 }, (_, i) => run(i, 2)), [run(500, 9), run(501, 3), { id: 502 }]];
  const read = [];
  const gh = async (args) => {
    const page = /&page=(\d+)$/u.exec(args[1]);
    if (page) return JSON.stringify({ workflow_runs: args[1].includes('/ci.yml/') ? pages[page[1] - 1] : [] });
    read.push(Number(/runs\/(\d+)\//u.exec(args[1])[1]));
    return JSON.stringify({ jobs: [] });
  };
  await githubSamples({ root: f.dir, repo: 'o/r', since: NOW - 86_400_000, maxRuns: 2, gh });
  assert.deepEqual(read, [0, 1, 500, 501]);
});

test('a release step that was stopped at its limit is listed', (t) => {
  const f = fixture(t, { minutes: 1 });
  const file = path.join(f.dir, 'Unravis/factory/packets/rc-new/progress.json');
  const read = (reason) => {
    fs.writeFileSync(file, JSON.stringify({ steps: { gates: { startedAt: at(-150), status: 'escalated', reason, evidence: null } } }));
    return packetSamples(path.join(f.dir, 'Unravis/factory'), NOW - 86_400_000);
  };
  // The three ways watchdog/lib/packets.mjs words it.
  for (const reason of ['attempt 1 failed: timed out after 150 minute(s); next try after 2026-12-23T10:00:00.000Z',
    'step gates failed 2 time(s); last: timed out after 150 minute(s)',
    'step gates did not finish cleanly (timed out after 150 minute(s)); check it']) {
    const samples = read(reason);
    assert.deepEqual(samples, [{ check: 'release step gates', minutes: 150, limit: 150 }], reason);
    assert.match(describe(nearLimits(samples)[0]), /^release step gates reached its limit/u);
  }
  assert.deepEqual(read('attempt 1 failed: exit 1; next try after x'), []);
});

test('finished steps of recent release packets count; old, unfinished and unreadable ones do not', (t) => {
  const f = fixture(t, { minutes: 1 });
  assert.deepEqual(packetSamples(path.join(f.dir, 'Unravis/factory'), NOW - 86_400_000), [{ check: 'release step gates', minutes: 120, limit: 150 }]);
  assert.deepEqual(packetSamples(path.join(f.dir, 'nowhere'), 0), []);
});

test('the summary says so when nothing is close, and a GitHub failure is an error, not silence', async (t) => {
  const f = fixture(t, { minutes: 6 });
  const lines = [];
  const opts = { root: f.dir, env: { LOCALAPPDATA: path.join(f.dir, 'nowhere') }, now: NOW, gh: f.gh, out: (line) => lines.push(line) };
  await main(['--summary'], opts);
  assert.deepEqual(lines, ['- no check used more than 70% of its time limit (3 read, from the newest and the longest runs)']);
  lines.length = 0;
  await main(['--summary'], { ...opts, env: f.env });
  assert.deepEqual(lines, ['- release step gates came within 30.0 min of its limit: slowest 120.0 of 150 min, over 70% in 1 of 1 read']);
  await assert.rejects(main(['--summary'], { ...opts, gh: async () => { throw new Error('no network'); } }), /no network/u);
});
