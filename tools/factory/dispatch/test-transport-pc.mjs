import assert from 'node:assert/strict';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import test from 'node:test';
import { createStore } from './store.mjs';
import { runCheck } from '../actors/check.mjs';
import { createPcTransport } from './transport-pc.mjs';

const rev = 'a'.repeat(40);
const paths = ['tools/factory/lib', 'tools/factory/conduct', 'tools/factory/dispatch', 'tools/factory/attest'];
const hashes = Object.fromEntries(paths.map((name, i) => [name, String(i + 1).repeat(40)]));
const check = 'git --no-optional-locks rev-parse --verify HEAD';

function fixture(t, overrides = {}) {
  const root = fs.mkdtempSync(path.resolve(os.tmpdir(), 'pc-transport-'));
  t.after(() => fs.rmSync(root, { recursive: true, force: true }));
  const local = path.join(root, 'local');
  const dir = path.join(local, 'Unravis', 'factory');
  fs.mkdirSync(dir, { recursive: true });
  fs.mkdirSync(path.join(root, 'docs'));
  fs.writeFileSync(path.join(root, 'docs', 'BACKLOG.md'), '## Planned now\n- [ ] **BL-1** Check\n');
  const wrapper = path.join(root, 'stub-wrapper.sh');
  const keyFile = path.join(root, 'key-file');
  const launcher = path.join(root, 'hidden-launch.vbs');
  fs.writeFileSync(wrapper, '# stub, never executed\n');
  fs.writeFileSync(keyFile, 'fake-secret-value');
  fs.writeFileSync(launcher, 'stub launcher');
  const env = { LOCALAPPDATA: local, PATH: 'safe-path', HOME: root, ANTHROPIC_API_KEY: 'fake-secret-value',
    GH_TOKEN: 'another-secret' };
  const config = { wrapperPath: wrapper, keyFilePath: keyFile,
    pcCaps: { jobSeconds: 30, jobTokens: 100, monthSeconds: 90, monthTokens: 300 } };
  const settingsPath = path.join(dir, 'config.json');
  const save = () => fs.writeFileSync(settingsPath, JSON.stringify(config));
  save();
  let level = 2;
  let clock = Date.parse('2026-12-10T12:00:00Z');
  const now = () => clock;
  const run = (command, args) => {
    assert.equal(command, 'git');
    if (args[0] === 'show' && args[1].endsWith('autonomy.json')) return { status: 0, stdout: JSON.stringify({ level }) };
    if (args[0] === 'show' && /autonomy-l[12]\.json$/u.test(args[1])) {
      return { status: 0, stdout: JSON.stringify({ subject: { treeHash: hashes } }) };
    }
    if (args[0] === 'status') return { status: 0, stdout: '' };
    if (args[0] === 'rev-parse') return { status: 0, stdout: hashes[args[1].slice(5)] };
    return { status: 1 };
  };
  const starts = [];
  const backend = {
    canEnforce: async (requirements) => requirements.readOnly && requirements.killTree && requirements.maxTokens === 100,
    start: (options) => {
      starts.push(options);
      assert.equal(options.authorize(), true);
      return { completion: Promise.resolve({ status: 0, stdout: `${rev}\n`, stderr: '' }), killTree: async () => {} };
    },
  };
  const options = { root, env, run, now, settingsPath, launcherPath: launcher, backend, ...overrides };
  const transport = () => createPcTransport(options);
  const spec = () => ({ command: 'git', args: ['--no-optional-locks', 'rev-parse', '--verify', 'HEAD'],
    cwd: root, shell: false, readOnly: true, writeTools: false, timeoutMs: 30000, maxBytes: 16384,
    windowsHide: true, env, authorize: () => true });
  return { root, dir, env, wrapper, keyFile, launcher, config, save, run, now, starts, backend, options,
    transport, spec, level: (value) => { level = value; }, clock: (value) => { clock = value; } };
}

test('launch-uses-wrapper', async (t) => {
  const f = fixture(t);
  const transport = f.transport();
  assert.equal(await transport.canEnforce(f.spec()), true);
  const store = createStore({ env: f.env, now: f.now });
  const request = await store.createRequest({ actionKey: 'item/check/1', kind: 'check',
    context: { item: 'item', rev, check, backlog: 'BL-1' } });
  const claimed = await store.claim(request.id, 60000);
  const result = await runCheck(claimed, { root: f.root, env: f.env, run: f.run, now: f.now, store, transport });
  assert.equal(result.result, 'done');
  const evidence = JSON.parse(fs.readFileSync(result.evidence.path, 'utf8'));
  assert.equal(evidence.stdout, `${rev}\n`);
  assert.equal(f.starts.length, 1);
  assert.equal(f.starts[0].wrapperPath, f.wrapper);
  assert.equal(f.starts[0].launcherPath, f.launcher);
  assert.deepEqual(f.starts[0].wrapperArgs, ['-p', '--bare', '--strict-mcp-config', '--tools', '']);
  assert.equal(f.starts[0].maxTokens, 100);
  assert.deepEqual(f.starts[0].args, ['--no-optional-locks', 'rev-parse', '--verify', 'HEAD']);
});

test('env-has-no-secrets', async (t) => {
  const f = fixture(t);
  const output = await f.transport().run(f.spec());
  assert.equal(output.status, 0);
  assert.deepEqual(f.starts[0].env, { PATH: 'safe-path', HOME: f.root, CLAUDE_API_KEY_FILE: f.keyFile });
  assert.ok(!JSON.stringify(f.starts[0]).includes('fake-secret-value'));
  assert.ok(!JSON.stringify(f.starts[0]).includes('another-secret'));
  assert.ok(!JSON.stringify(f.starts[0].wrapperArgs).includes(f.keyFile));
});

test('windowless-flag-required', async (t) => {
  const f = fixture(t);
  const bad = { ...f.spec(), windowsHide: false };
  assert.equal(await f.transport().canEnforce(bad), false);
  await assert.rejects(f.transport().run(bad), /isolation unavailable/u);
  fs.unlinkSync(f.launcher);
  assert.equal(await f.transport().canEnforce(f.spec()), false);
  await assert.rejects(f.transport().run(f.spec()), /isolation unavailable/u);
  assert.equal(f.starts.length, 0);
});

test('timeout-kills-process-tree', async (t) => {
  const f = fixture(t);
  let killed = 0, cleared = 0;
  f.options.backend = { ...f.backend, start: () => ({
    completion: new Promise(() => {}), killTree: async () => { killed++; },
  }) };
  f.options.setTimer = (callback) => { queueMicrotask(callback); return 1; };
  f.options.clearTimer = () => { cleared++; };
  await assert.rejects(f.transport().run(f.spec()), /timed out/u);
  assert.equal(killed, 1);
  assert.equal(cleared, 1);
  assert.deepEqual(JSON.parse(fs.readFileSync(path.join(f.dir, 'pc-budget-2026-12.json'), 'utf8')),
    { seconds: 30, tokens: 100 });
});

test('paused-no-launch', async (t) => {
  const f = fixture(t);
  const pause = path.join(f.dir, 'PAUSE');
  fs.writeFileSync(pause, '');
  await assert.rejects(f.transport().run(f.spec()), /authority unavailable/u);
  fs.unlinkSync(pause);
  f.level(1);
  await assert.rejects(f.transport().run(f.spec()), /authority unavailable/u);
  f.level(2);
  f.options.backend = { ...f.backend, canEnforce: async () => { fs.writeFileSync(pause, ''); return true; } };
  await assert.rejects(f.transport().run(f.spec()), /authority unavailable/u);
  assert.equal(f.starts.length, 0);
  assert.equal(fs.existsSync(path.join(f.dir, 'pc-budget-2026-12.json')), false);
});

test('monthly-cap-refuses', async (t) => {
  const f = fixture(t);
  f.config.pcCaps.monthTokens = 200;
  f.save();
  await f.transport().run(f.spec());
  await f.transport().run(f.spec());
  await assert.rejects(f.transport().run(f.spec()), /monthly cap/u);
  assert.equal(f.starts.length, 2);
  f.clock(Date.parse('2027-01-01T00:00:00Z'));
  await f.transport().run(f.spec());
  assert.equal(f.starts.length, 3);
  fs.writeFileSync(path.join(f.dir, 'pc-budget-2027-01.json'), '{');
  await assert.rejects(f.transport().run(f.spec()), /monthly budget unavailable/u);
  assert.equal(f.starts.length, 3);
});

test('unknown-is-not-enforcement', async (t) => {
  const f = fixture(t);
  delete f.options.backend;
  assert.equal(await f.transport().canEnforce(f.spec()), false);
  await assert.rejects(f.transport().run(f.spec()), /isolation unavailable/u);
  f.options.backend = f.backend;
  for (const spec of [
    { ...f.spec(), command: 'git', args: ['reset', '--hard'] },
    { ...f.spec(), readOnly: false },
    { ...f.spec(), writeTools: true },
    { ...f.spec(), timeoutMs: 30001 },
    { ...f.spec(), cwd: path.dirname(f.root) },
  ]) {
    assert.equal(await f.transport().canEnforce(spec), false);
    await assert.rejects(f.transport().run(spec), /isolation unavailable/u);
  }
  f.config.pcCaps.jobTokens = null;
  f.save();
  assert.equal(await f.transport().canEnforce(f.spec()), false);
  assert.equal(f.starts.length, 0);
});

test('changed-settings-refuse-before-launch', async (t) => {
  const f = fixture(t);
  const transport = f.transport();
  f.options.backend.canEnforce = async () => {
    f.config.pcCaps.jobTokens = 99;
    f.save();
    return true;
  };
  await assert.rejects(transport.run(f.spec()), /isolation unavailable/u);
  assert.equal(f.starts.length, 0);
  assert.equal(fs.existsSync(path.join(f.dir, 'pc-budget-2026-12.json')), false);
});

test('overlapping-starts-reserve-budget-once-each', async (t) => {
  const f = fixture(t);
  f.config.pcCaps.monthTokens = 200;
  f.save();
  const results = await Promise.allSettled([f.transport().run(f.spec()), f.transport().run(f.spec()), f.transport().run(f.spec())]);
  assert.equal(results.filter((result) => result.status === 'fulfilled').length, 2);
  assert.equal(results.filter((result) => result.status === 'rejected').length, 1);
  assert.equal(f.starts.length, 2);
  assert.deepEqual(JSON.parse(fs.readFileSync(path.join(f.dir, 'pc-budget-2026-12.json'), 'utf8')),
    { seconds: 60, tokens: 200 });
});

test('uncertain-budget-and-shorter-time-cap-fail-closed', async (t) => {
  const f = fixture(t);
  f.config.pcCaps.monthSeconds = 30;
  f.save();
  await f.transport().run(f.spec());
  await assert.rejects(f.transport().run(f.spec()), /monthly cap/u);
  f.clock(Date.parse('2027-01-01T00:00:00Z'));
  fs.mkdirSync(path.join(f.dir, 'pc-budget.lock'));
  await assert.rejects(f.transport().run(f.spec()), /monthly budget unavailable/u);
  assert.equal(f.starts.length, 1);
});
