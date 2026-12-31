// BL-1323: the full screen check a release waits for starts by itself, once per state of the screen, and never while a release runs.
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { execFileSync } from 'node:child_process';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import { staleScreens } from '../ci/check-fidelity-attest.mjs';
import { addPacket, advanceNow, validatePacket } from '../factory/watchdog/lib/packets.mjs';
import { buildPacket, detect, dropOldRuns, dropSuperseded, RUN_MARK, main, packetId, pickBaseline, RELEASE_RUNS, resultFile, run, screenLines, stateFile, whenFree } from './screen-check.mjs';
import { sha256, treeHash } from './treehash.mjs';

const screen = (prototype = 'p1', built = 'b1', slug = 'status') => ({ slug, prototype, built, problems: ['stale'] });
function setup(t) {
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), 'screen-check-'));
  t.after(() => fs.rmSync(dir, { recursive: true, force: true }));
  const stateDir = path.join(dir, 'factory');
  const packetsDir = path.join(stateDir, 'packets');
  const world = { head: 'h1', screens: [screen()], held: false, looked: 0, started: [] };
  const deps = { stateDir, dataDir: path.join(dir, 'release'), cwd: dir, range: () => ({ base: 'v1', head: world.head }),
    stale: () => { world.looked += 1; return world.screens; }, held: () => world.held, advance: async ({ only }) => { world.started.push(only); } };
  const settle = (id, status) => fs.writeFileSync(path.join(packetsDir, id, 'progress.json'), JSON.stringify({ steps: { check: { status } } }));
  const finish = (id, outcome) => {
    fs.mkdirSync(path.dirname(resultFile(stateDir, id)), { recursive: true });
    fs.writeFileSync(resultFile(stateDir, id), JSON.stringify({ outcome, needsLook: 4, report: 'D:/r' }));
    settle(id, 'done');
  };
  return { dir, stateDir, world, deps, settle, finish, packets: () => (fs.existsSync(packetsDir) ? fs.readdirSync(packetsDir) : []) };
}

test('BL-1323: a stale screen starts one check, and the same state never a second one', async (t) => {
  const s = setup(t);
  const id = packetId(screen());
  assert.match(await detect(s.deps), /started$/u);
  assert.match(await detect(s.deps), /already started/u);
  s.finish(id, 'finished');
  s.world.head = 'h2'; // Another merge that leaves this screen as it was.
  assert.match(await detect(s.deps), /already started/u);
  assert.deepEqual([s.packets(), s.world.started, s.world.looked], [[id], [id], 2], 'the files are hashed once per commit');
  assert.match(screenLines(s.stateDir).lines[0].text, /4 groups of differences need a look in D:\/r/u);
  s.world.head = 'h3'; s.world.screens = [];
  assert.match(await detect(s.deps), /current attestation/u);
  assert.deepEqual(screenLines(s.stateDir).lines, []);
});

test('a new state waits for the running check, then the newest one starts', async (t) => {
  const s = setup(t);
  await detect(s.deps);
  s.world.head = 'h2'; s.world.screens = [screen('p1', 'b2')];
  assert.match(await detect(s.deps), /waits for screen-check-status/u);
  s.world.head = 'h3'; s.world.screens = [screen('p1', 'b3')];
  assert.match(await detect(s.deps), /waits for/u);
  s.finish(packetId(screen()), 'superseded');
  await detect(s.deps);
  assert.deepEqual(s.world.started, [packetId(screen()), packetId(screen('p1', 'b3'))]);
  s.settle(packetId(screen('p1', 'b3')), 'escalated');
  assert.match(screenLines(s.stateDir).lines[0].text, /stopped before it finished/u);
  s.world.head = 'h4'; s.world.screens = [screen()]; // Back to the first state, whose check ended with nothing to do.
  assert.match(await detect(s.deps), /started$/u);
  assert.equal(s.world.started.at(-1), `${packetId(screen())}-2`);
});

test('a running release delays the check and does not lose it', async (t) => {
  const s = setup(t);
  s.world.held = true;
  assert.match(await detect(s.deps), /waits for the running release/u);
  assert.deepEqual(s.packets(), []);
  assert.match(screenLines(s.stateDir).lines[0].text, /not started yet/u);
  s.world.held = false;
  assert.match(await detect(s.deps), /started$/u);
});

test('a detector that cannot look starts nothing', async (t) => {
  const s = setup(t);
  await assert.rejects(detect({ ...s.deps, stale: () => { throw new Error('git failed'); } }), /git failed/u);
  assert.deepEqual([s.packets(), fs.existsSync(stateFile(s.stateDir))], [[], false]);
});

test('only the factory runtime checkout may start a check', async (t) => {
  const s = setup(t);
  assert.equal(await main(['detect'], { WATCHDOG_STATE_DIR: s.stateDir }), 0);
  assert.equal(fs.existsSync(s.stateDir), false);
});

test('the packet is one the factory accepts, with the longest name too', (t) => {
  const { dir } = setup(t);
  const slug = 'a-very-long-screen-name-that-goes-on-and-on';
  fs.mkdirSync(path.join(dir, 'tools', 'prototypes'), { recursive: true });
  fs.writeFileSync(path.join(dir, 'tools', 'prototypes', 'screen-check.mjs'), '');
  assert.deepEqual(validatePacket(buildPacket({ id: `${packetId(screen('p', 'b', slug))}-19`, slug, cwd: dir })), []);
});

test('the step waits for the release, checks the newest version and reports differences as a result', async (t) => {
  const s = setup(t);
  const id = packetId(screen());
  let looks = 0; const calls = [];
  const gate = (code, triage) => async (args) => {
    calls.push(args);
    if (triage) fs.writeFileSync(path.join(args[args.indexOf('-OutDir') + 1], 'triage.json'), JSON.stringify(triage));
    return code;
  };
  const base = { ...s.deps, slug: 'status', id, fetch: () => {}, pollMs: 1, out: () => {} };
  const found = { states: 10, notPass: 3, look: 3, needsLook: 2 };
  assert.equal(await run({ ...base, held: () => (looks += 1) < 3, gate: gate(0, found) }), 0);
  assert.equal(looks, 3);
  assert.equal(calls[0][calls[0].indexOf('-Commit') + 1], 'h1');
  const result = () => JSON.parse(fs.readFileSync(resultFile(s.stateDir, id), 'utf8'));
  assert.deepEqual([result().outcome, result().notPass, result().needsLook], ['finished', 3, 2]);
  fs.rmSync(resultFile(s.stateDir, id));
  assert.equal(await run({ ...base, gate: gate(1, found) }), 1, 'a gate that broke off is not a result');
  assert.equal(await run({ ...base, gate: gate(0, null) }), 1, 'nor is one that left no sorted differences');
  assert.equal(await run({ ...base, held: () => true, waitMs: 0, gate: gate(0, found) }), 1);
  assert.equal(fs.existsSync(resultFile(s.stateDir, id)), false);
  assert.equal(calls.length, 3, 'no gate ran while the release did');
  s.world.screens = [screen('p1', 'b2')];
  assert.equal(await run({ ...base, gate: gate(0, found) }), 0);
  assert.deepEqual([result().outcome, calls.length], ['superseded', 3]);
});

test('a step started again after it finished keeps its report and runs no second gate', async (t) => {
  const s = setup(t);
  const id = packetId(screen());
  let gates = 0;
  const gate = async (args) => {
    gates += 1;
    fs.writeFileSync(path.join(args[args.indexOf('-OutDir') + 1], 'triage.json'), JSON.stringify({ states: 10, notPass: 3, look: 3, needsLook: 2 }));
    return 0;
  };
  const go = () => run({ ...s.deps, slug: 'status', id, fetch: () => {}, pollMs: 1, out: () => {}, gate });
  assert.equal(await go(), 0);
  const report = path.join(path.dirname(resultFile(s.stateDir, id)), 'report');
  s.world.held = true; // Nothing left to do, so nothing to wait for either.
  assert.deepEqual([await go(), gates, fs.existsSync(path.join(report, 'triage.json'))], [0, 1, true]);
  s.world.held = false;
  fs.rmSync(report, { recursive: true });
  assert.deepEqual([await go(), gates], [0, 2], 'a result whose pictures are gone is made again');
});

test('the factory finishes the packet when develop moves during the check', async (t) => {
  const { dir, stateDir } = setup(t);
  const git = (...args) => execFileSync('git', ['-C', dir, '-c', 'user.name=Test', '-c', 'user.email=test@example.com', '-c', 'commit.gpgsign=false', ...args], { stdio: 'pipe', windowsHide: true });
  // Stands in for the check: the real run(), with a gate during which develop moves.
  fs.mkdirSync(path.join(dir, 'tools', 'prototypes'), { recursive: true });
  fs.writeFileSync(path.join(dir, 'tools', 'prototypes', 'screen-check.mjs'), `
import { execFileSync } from 'node:child_process';
import fs from 'node:fs';
import path from 'node:path';
import { run } from ${JSON.stringify(new URL('./screen-check.mjs', import.meta.url).href)};
const at = (flag) => process.argv[process.argv.indexOf(flag) + 1];
process.exitCode = await run({ slug: at('--slug'), id: at('--id'), stateDir: ${JSON.stringify(stateDir)}, dataDir: 'none', cwd: process.cwd(), fetch: () => {}, held: () => false,
  range: () => ({ base: 'v1', head: 'h1' }), stale: () => [${JSON.stringify(screen())}], gate: async (args) => {
    fs.appendFileSync(${JSON.stringify(path.join(stateDir, 'gates'))}, 'x');
    execFileSync('git', ['-c', 'user.name=Test', '-c', 'user.email=test@example.com', '-c', 'commit.gpgsign=false', 'commit', '--allow-empty', '-qm', 'moved'], { windowsHide: true });
    fs.writeFileSync(path.join(args[args.indexOf('-OutDir') + 1], 'triage.json'), '{"states":1,"notPass":0,"look":0,"needsLook":0}');
    return 0;
  } });
`);
  fs.writeFileSync(path.join(dir, '.gitignore'), 'factory/\n');
  git('init', '-q'); git('add', '.'); git('commit', '-qm', 'first');
  const id = packetId(screen());
  const packetsDir = path.join(stateDir, 'packets');
  addPacket(packetsDir, buildPacket({ id, slug: 'status', cwd: dir }));
  const progress = () => JSON.parse(fs.readFileSync(path.join(packetsDir, id, 'progress.json'), 'utf8'));
  for (const end = Date.now() + 60_000; Date.now() < end;) {
    await advanceNow({ stateDir, only: id, env: { ...process.env, WATCHDOG_STATE_DIR: stateDir } });
    if (['done', 'escalated'].includes(progress().steps.check.status)) break;
    await new Promise((resolve) => { setTimeout(resolve, 300); });
  }
  assert.match(JSON.stringify(progress().history), /attempt 1 failed: refused the result[^"]*inputs changed while it ran/u);
  assert.deepEqual([progress().steps.check.status, fs.readFileSync(path.join(stateDir, 'gates'), 'utf8')], ['done', 'x'], 'done, after one gate');
});

test('a release that started while the check waited for its slot goes first', async (t) => {
  const { dir } = setup(t);
  const mark = path.join(dir, 'ran');
  const command = ['-e', 'require("node:fs").writeFileSync(process.argv[1], ""); process.exitCode = 1', mark];
  assert.equal(await whenFree({ dataDir: dir, command, held: () => true }), RELEASE_RUNS);
  assert.equal(fs.existsSync(mark), false);
  assert.equal(await whenFree({ dataDir: dir, command, held: () => false }), 1, 'the exit code of the gate is passed on');
  assert.equal(fs.existsSync(mark), true);
});

test('the pictures of a run the release still waits for are never cleared', async (t) => {
  const s = setup(t);
  const root = path.join(s.stateDir, 'screen-check');
  const reports = ['a', 'b', 'c', 'd', 'e'].map((name, i) => {
    const report = path.join(root, `screen-check-${name}`, 'report');
    fs.mkdirSync(report, { recursive: true });
    fs.utimesSync(report, i + 1, i + 1);
    return report;
  });
  fs.writeFileSync(stateFile(s.stateDir), JSON.stringify({ screens: [{ id: 'screen-check-a' }] }));
  await run({ ...s.deps, slug: 'status', id: packetId(screen()), fetch: () => {}, out: () => {}, gate: async () => 1 });
  assert.deepEqual(reports.map((r) => fs.existsSync(r)), [true, false, false, true, true]);
});

test('the report says when the look itself has not worked', async (t) => {
  const s = setup(t);
  assert.match(screenLines(s.stateDir).problem, /never worked/u);
  await detect(s.deps);
  assert.equal(screenLines(s.stateDir).problem, null);
  assert.match(screenLines(s.stateDir, Date.now() + 2 * 3600_000).problem, /has not worked since/u);
});

test('a screen is stale when only its prototype or only its built files changed, as the release check sees it', (t) => {
  const { dir } = setup(t);
  const old = process.cwd();
  process.chdir(dir);
  try {
    staleCases();
  } finally { process.chdir(old); } // Windows cannot remove the folder a process stands in.
});

function staleCases() {
  const git = (...args) => execFileSync('git', args, { stdio: 'pipe', windowsHide: true });
  const commit = (name) => { git('add', '.'); git('commit', '-qm', name); git('tag', name); };
  const entry = { slug: 'test', prototype: 'screen/proto', builtGlobs: ['screen/*.js'], attestation: 'docs/prototypes/test.json' };
  fs.mkdirSync('docs/prototypes', { recursive: true }); fs.mkdirSync('screen');
  git('init', '-q'); git('config', 'user.email', 'test@example.com'); git('config', 'user.name', 'Test');
  git('config', 'core.autocrlf', 'false'); git('config', 'commit.gpgsign', 'false');
  fs.writeFileSync('docs/prototypes/registry.json', JSON.stringify({ screens: [entry] }));
  fs.writeFileSync('screen/proto', 'one'); fs.writeFileSync('screen/a.js', 'one'); commit('first');
  fs.writeFileSync('screen/a.js', 'two'); commit('built');
  const attest = () => fs.writeFileSync(entry.attestation, JSON.stringify({ slug: 'test', prototypeSha256: sha256(fs.readFileSync('screen/proto')), builtTreeHash: treeHash(entry.builtGlobs),
    gate: { fail: 0, missing: 0, unreproducible: 0, uncoveredControls: 0, capsHit: 0, verdictsMatches: 1, verdictsTotal: 1 } }));
  attest(); commit('attested');
  const stale = (head) => staleScreens({ base: 'first', head }).map((s) => s.problems.join('; '));
  assert.match(stale('built')[0], /attestation is missing/u);
  assert.deepEqual(stale('attested'), []);
  fs.writeFileSync('screen/a.js', 'three'); commit('newer');
  assert.match(stale('newer')[0], /^built screen attestation stale[^;]*$/u);
  attest(); fs.writeFileSync('screen/proto', 'two'); commit('redrawn');
  assert.match(stale('redrawn')[0], /^prototype attestation stale[^;]*$/u);
}

test('BL-1340: newer finished runs never push out a run that can still be continued', (t) => {
  const stateDir = fs.mkdtempSync(path.join(os.tmpdir(), 'screen-check-drop-'));
  t.after(() => fs.rmSync(stateDir, { recursive: true, force: true }));
  const report = (name, age, done) => {
    const dir = path.join(stateDir, 'screen-check', `screen-check-${name}`, 'report');
    fs.mkdirSync(dir, { recursive: true });
    if (done) fs.writeFileSync(path.join(dir, '..', 'result.json'), '{}');
    fs.utimesSync(dir, new Date(Date.now() - age * 1000), new Date(Date.now() - age * 1000));
    return dir;
  };
  const broken = report('broken', 100, false);
  const finished = [1, 2, 3, 4].map((n) => report(`done${n}`, n, true));
  dropOldRuns(stateDir);
  assert.deepEqual([broken, ...finished].map((d) => fs.existsSync(d)), [true, true, true, true, false]);
});

test('BL-1340: a retry after develop moved continues the same commit, and a screen not captured is not a result', async (t) => {
  const s = setup(t);
  const id = packetId(screen());
  const commits = [];
  let errors = 0; let gateChanged = false;
  const gate = (code) => async (args) => {
    const at = (flag) => args[args.indexOf(flag) + 1];
    commits.push(at('-Commit'));
    fs.writeFileSync(path.join(at('-OutDir'), 'journal.jsonl'), '');
    fs.writeFileSync(path.join(at('-OutDir'), 'triage.json'), JSON.stringify({ states: 10, notPass: 0, look: 0, needsLook: 0 }));
    fs.writeFileSync(path.join(at('-OutDir'), 'report.json'), JSON.stringify({ summary: { 'tooling-error': errors } }));
    return code;
  };
  const go = (code) => run({ ...s.deps, slug: 'status', id, fetch: () => {}, pollMs: 1, out: () => {}, gate: gate(code), unchanged: () => !gateChanged });
  assert.equal(await go(1), 1);
  s.world.head = 'h2';
  errors = 2;
  assert.equal(await go(0), 1, 'two screens were not captured');
  assert.equal(fs.existsSync(resultFile(s.stateDir, id)), false);
  gateChanged = true; errors = 0;
  s.world.head = 'h3';
  assert.equal(await go(0), 0);
  assert.deepEqual(commits, ['h1', 'h1', 'h3']);
  assert.equal(JSON.parse(fs.readFileSync(resultFile(s.stateDir, id), 'utf8')).head, 'h3');
});

test('older clean runs drop their pictures, the newest and the unclean ones keep them', async (t) => {
  const s = setup(t);
  const outRoot = path.join(s.stateDir, 'elsewhere');
  const shots = [['a', 0], ['b', 2], ['c', 0]].map(([name, notPass], i) => {
    const id = `screen-check-${name}`;
    const dir = path.join(outRoot, id, 'report', 'shots');
    fs.mkdirSync(dir, { recursive: true });
    fs.mkdirSync(path.join(s.stateDir, 'screen-check', id), { recursive: true });
    fs.writeFileSync(path.join(s.stateDir, 'screen-check', id, 'result.json'), JSON.stringify({ notPass }));
    fs.utimesSync(path.dirname(dir), i + 1, i + 1);
    return dir;
  });
  dropOldRuns(s.stateDir, outRoot);
  assert.deepEqual(shots.map((d) => fs.existsSync(d)), [false, true, true]);
});

test('BL-1341: a run offers the last one of its screen as a baseline, only within a day of a full run', async (t) => {
  const s = setup(t);
  const make = (id, more) => {
    const report = path.join(s.stateDir, 'screen-check', id, 'report');
    fs.mkdirSync(path.join(report, 'shots'), { recursive: true });
    for (const f of ['report.json', 'verdicts.json']) fs.writeFileSync(path.join(report, f), '{}');
    const at = new Date().toISOString();
    fs.writeFileSync(resultFile(s.stateDir, id), JSON.stringify({ slug: 'status', outcome: 'finished', report, at, fullAt: at, notPass: 0, ...more }));
    return report;
  };
  assert.equal(pickBaseline(s.stateDir, 'status'), null);
  const full = make('screen-check-status-old', {});
  assert.equal(pickBaseline(s.stateDir, 'status').report, full);
  assert.equal(pickBaseline(s.stateDir, 'other'), null);
  assert.equal(pickBaseline(s.stateDir, 'status', Date.now() + 25 * 3600_000), null, 'a day later the whole screen is captured again');
  make('screen-check-other-new', { slug: 'other' });
  dropOldRuns(s.stateDir);
  assert.ok(fs.existsSync(path.join(full, 'shots')), 'another screen never takes this screen its pictures');
  let asked;
  await run({ ...s.deps, slug: 'status', id: packetId(screen()), fetch: () => {}, pollMs: 1, out: () => {}, gate: async (args) => { asked = args; return 1; } });
  assert.equal(asked[asked.indexOf('-Baseline') + 1], full);
});

test('a finished run by hand removes the pictures of older runs of the same screen, and nothing else', (t) => {
  const s = setup(t);
  const make = (name, age, { slug = 'status', finished = true } = {}) => {
    const dir = path.join(s.dir, 'runs', name);
    for (const sub of ['shots', 'delta', 'sheets']) fs.mkdirSync(path.join(dir, sub), { recursive: true });
    if (slug) fs.writeFileSync(path.join(dir, RUN_MARK), `${slug}\r\n`);
    fs.writeFileSync(path.join(dir, 'verdicts.json'), '{}');
    if (finished) {
      fs.writeFileSync(path.join(dir, 'report.json'), '{}');
      const at = new Date(Date.now() - age * 60_000);
      fs.utimesSync(path.join(dir, 'report.json'), at, at);
    }
    return dir;
  };
  const oldest = make('a', 40);
  const baseline = make('b', 30);
  const kept = [baseline, make('other', 50, { slug: 'coverage' }), make('unmarked', 50, { slug: null }), make('broken', 0, { finished: false }), make('newer', -10)];
  const current = make('c', 0);
  fs.writeFileSync(path.join(current, 'report.json'), JSON.stringify({ summary: { 'tooling-error': 2 } }));
  assert.deepEqual(dropSuperseded(current, baseline), [], 'some screens were not captured');
  fs.writeFileSync(path.join(current, 'report.json'), '{}');
  assert.deepEqual(dropSuperseded(current, baseline), [oldest]);
  assert.deepEqual(['shots', 'delta', 'sheets', 'report.json', 'verdicts.json'].map((n) => fs.existsSync(path.join(oldest, n))), [false, false, true, true, true]);
  for (const dir of [current, ...kept]) assert.ok(fs.existsSync(path.join(dir, 'shots')), dir);
});
