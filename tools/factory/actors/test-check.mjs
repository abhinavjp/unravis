import assert from 'node:assert/strict';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import test from 'node:test';
import { createHash } from 'node:crypto';
import { fileURLToPath, pathToFileURL } from 'node:url';
import { createStore } from '../dispatch/store.mjs';
import { runCheck, tickWithEvidence } from './check.mjs';

const check = 'git --no-optional-locks rev-parse --verify HEAD';
const revision = 'a'.repeat(40);
const paths = ['tools/factory/lib', 'tools/factory/conduct', 'tools/factory/dispatch', 'tools/factory/attest'];
const hashes = Object.fromEntries(paths.map((name, index) => [name, String(index + 1).repeat(40)]));
const ok = (stdout = '') => ({ status: 0, stdout });

async function fixture(t) {
  const root = fs.mkdtempSync(path.resolve(os.tmpdir(), 'factory-check-'));
  t.after(() => fs.rmSync(root, { recursive: true, force: true }));
  fs.mkdirSync(path.join(root, 'docs'));
  fs.writeFileSync(path.join(root, 'docs', 'BACKLOG.md'), '## Planned now\n- [ ] **BL-1** Test item\n');
  const env = { LOCALAPPDATA: root };
  const now = () => Date.parse('2026-12-10T12:00:00Z');
  const store = createStore({ env, now });
  const run = (command, args) => {
    assert.equal(command, 'git');
    if (args[0] === 'show' && args[1].endsWith('autonomy.json')) return ok(JSON.stringify({ level: 2 }));
    if (args[0] === 'show' && /autonomy-l[12]\.json$/u.test(args[1])) return ok(JSON.stringify({ subject: { treeHash: hashes } }));
    if (args[0] === 'status') return ok();
    if (args[0] === 'rev-parse') return ok(`${hashes[args[1].slice(5)]}\n`);
    return { status: 1, stdout: '' };
  };
  let calls = 0;
  let lastSpec;
  const transport = {
    kind: 'pc',
    async canEnforce(spec) { lastSpec = spec; return true; },
    async run(spec) {
      calls++;
      assert.equal(spec, lastSpec);
      assert.equal(spec.authorize(), true);
      return { status: 0, stdout: `${revision}\n`, stderr: '' };
    },
  };
  const options = { root, env, run, store, now, transport };
  async function request(command = check, backlog = 'BL-1') {
    const created = await store.createRequest({ actionKey: `item/check/${command}/${backlog}`, kind: 'check',
      context: { item: 'item', rev: revision, check: command, backlog } });
    return store.claim(created.id, 60_000);
  }
  const log = () => fs.readFileSync(path.join(root, 'Unravis', 'factory', 'checks', 'checks.jsonl'), 'utf8')
    .trim().split('\n').map((line) => JSON.parse(line));
  return { root, env, options, transport, store, request, log, calls: () => calls, spec: () => lastSpec };
}

// Isolate test allow-lists from the committed allow-list and from other tests.
async function customRunner(f, entries) {
  const dir = path.join(f.root, 'runner');
  for (const name of ['actors', 'dispatch', 'lib']) fs.mkdirSync(path.join(dir, name), { recursive: true });
  const source = fileURLToPath(new URL('..', import.meta.url));
  for (const name of ['actors/check.mjs', 'dispatch/store.mjs', 'lib/control.mjs']) {
    fs.copyFileSync(path.join(source, name), path.join(dir, name));
  }
  const allow = (commands) => fs.writeFileSync(path.join(dir, 'actors', 'check-allow.json'),
    JSON.stringify({ commands }));
  allow(entries);
  return { ...await import(pathToFileURL(path.join(dir, 'actors', 'check.mjs')).href), allow };
}

const entry = (expect, overrides = {}) => ({
  check: 'example', command: 'example', args: ['read'], expect, ...overrides,
});

test('write-command-refused', async (t) => {
  const f = await fixture(t);
  const request = await f.request('git reset --hard');
  assert.deepEqual(await runCheck(request, f.options), { result: 'refused', reason: 'command not allow-listed' });
  assert.equal(f.calls(), 0);
  assert.equal(f.log().at(-1).reason, 'command not allow-listed');
  assert.ok(!JSON.stringify(f.log()).includes('git reset --hard'));
});

test('allowed-command-output-attached', async (t) => {
  const f = await fixture(t);
  const request = await f.request();
  const result = await runCheck(request, f.options);
  assert.equal(result.result, 'done');
  assert.equal(f.calls(), 1);
  assert.deepEqual(f.spec(), { command: 'git', args: ['--no-optional-locks', 'rev-parse', '--verify', 'HEAD'],
    cwd: path.resolve(f.root), shell: false, readOnly: true, writeTools: false, timeoutMs: 30000, maxBytes: 16384,
    windowsHide: true, env: {}, authorize: f.spec().authorize });
  const data = fs.readFileSync(result.evidence.path, 'utf8');
  const record = JSON.parse(data);
  assert.equal(createHash('sha256').update(data).digest('hex'), result.evidence.sha256);
  assert.equal(record.stdout, `${revision}\n`);
  assert.equal(record.backlog, 'BL-1');
  assert.equal(record.requestId, request.id);
  assert.equal(f.store.verify(record), true);
  assert.equal(f.log().at(-1).reason, 'evidence attached');
});

test('tick-needs-evidence', async (t) => {
  const f = await fixture(t);
  const request = await f.request();
  let ticks = 0;
  const options = { ...f.options, assess: async () => true, tick: async ({ backlog, authorize }) => {
    assert.equal(backlog, 'BL-1');
    assert.equal(authorize(), true);
    ticks++;
    return true;
  } };
  assert.equal((await tickWithEvidence(request, null, options)).result, 'refused');
  const result = await runCheck(request, f.options);
  assert.equal((await tickWithEvidence(request, result.evidence, { ...options, assess: async () => false })).result, 'refused');
  assert.equal((await tickWithEvidence(request, { ...result.evidence, sha256: '0'.repeat(64) }, options)).result, 'refused');
  assert.equal(ticks, 0);
  assert.equal((await tickWithEvidence(request, result.evidence, options)).result, 'ticked');
  assert.equal(ticks, 1);
  assert.equal((await tickWithEvidence(request, result.evidence, options)).reason, 'tick already attempted or unavailable');
  assert.equal(ticks, 1);
  assert.equal(fs.readFileSync(path.join(f.root, 'docs', 'BACKLOG.md'), 'utf8'),
    '## Planned now\n- [ ] **BL-1** Test item\n');
});

test('unknown-command-refused', async (t) => {
  const f = await fixture(t);
  for (const command of ['git status', `${check} && git reset --hard`, `${check} `]) {
    const request = await f.request(command);
    assert.equal((await runCheck(request, f.options)).reason, 'command not allow-listed');
  }
  assert.equal(f.calls(), 0);
  assert.equal(f.log().filter((entry) => entry.reason === 'command not allow-listed').length, 3);
});

test('paused-no-check-run', async (t) => {
  const f = await fixture(t);
  const request = await f.request();
  const dir = path.join(f.root, 'Unravis', 'factory');
  fs.writeFileSync(path.join(dir, 'PAUSE'), '');
  assert.equal((await runCheck(request, f.options)).reason, 'paused');
  assert.equal(f.calls(), 0);
  assert.equal(f.log().at(-1).reason, 'paused');
});

test('pc-transport-and-authority-required', async (t) => {
  const f = await fixture(t);
  const request = await f.request();
  assert.equal((await runCheck(request, { ...f.options, transport: undefined })).reason, 'PC transport unavailable');
  assert.equal((await runCheck(request, { ...f.options, transport: { ...f.transport, kind: 'hub' } })).reason, 'PC transport unavailable');
  assert.equal((await runCheck(request, { ...f.options, transport: { ...f.transport, canEnforce: async () => false } })).reason,
    'PC transport cannot enforce read-only check');
  assert.equal((await runCheck(request, { ...f.options, run: () => ({ status: 1 }) })).reason,
    'effective autonomy below level 2');
  assert.equal(f.calls(), 0);
});

test('unknown-or-stale-output-cannot-be-evidence', async (t) => {
  const f = await fixture(t);
  const request = await f.request();
  for (const output of [null, { status: 0, stdout: `${'b'.repeat(40)}\n`, stderr: '' },
    { status: 1, stdout: `${revision}\n`, stderr: '' }, { status: 0, stdout: `${revision}\n`, stderr: 'failure' }]) {
    const transport = { ...f.transport, run: async () => output };
    assert.equal((await runCheck(request, { ...f.options, transport })).reason, 'check failed or output unknown');
  }
});

test('lost-lease-and-pause-stop-evidence-and-tick', async (t) => {
  const f = await fixture(t);
  const request = await f.request();
  const output = await runCheck(request, f.options);
  let ticks = 0;
  const opts = { ...f.options, assess: async () => {
    fs.writeFileSync(path.join(f.root, 'Unravis', 'factory', 'PAUSE'), '');
    return true;
  }, tick: async () => { ticks++; return true; } };
  assert.equal((await tickWithEvidence(request, output.evidence, opts)).reason, 'paused');
  assert.equal(ticks, 0);
  fs.unlinkSync(path.join(f.root, 'Unravis', 'factory', 'PAUSE'));
  await f.store.setStatus(request.id, 'Failed', { token: request.lease.token, result: { reason: 'test' } });
  assert.equal((await runCheck(request, f.options)).reason, 'request is not running');
  assert.equal((await tickWithEvidence(request, output.evidence, { ...opts, assess: async () => true })).reason,
    'request is not running');
});

test('backlog-identifiers-and-deferred-items', async (t) => {
  const f = await fixture(t);
  fs.writeFileSync(path.join(f.root, 'docs', 'BACKLOG.md'),
    '## Planned now\n- [ ] **BL-001** Available\n- [ ] **BL-002** DEFERRED (owner go first)\n' +
    '## Backlog (deferred)\n- [ ] **BL-003** Deferred\n');
  assert.equal((await runCheck(await f.request(check, 'BL-001'), f.options)).result, 'done');
  assert.equal((await runCheck(await f.request(check, 'BL-002'), f.options)).reason, 'backlog item unavailable');
  assert.equal((await runCheck(await f.request(check, 'BL-003'), f.options)).reason, 'backlog item unavailable');
});

test('overlapping-or-uncertain-ticks-are-not-repeated', async (t) => {
  const f = await fixture(t);
  const request = await f.request();
  const output = await runCheck(request, f.options);
  let ticks = 0;
  const options = { ...f.options, assess: async () => true, tick: async () => { ticks++; return false; } };
  const results = await Promise.all([
    tickWithEvidence(request, output.evidence, options), tickWithEvidence(request, output.evidence, options),
  ]);
  assert.deepEqual(results.map((result) => result.reason).sort(), ['tick already attempted or unavailable', 'tick unavailable']);
  assert.equal(ticks, 1);
  assert.equal((await tickWithEvidence(request, output.evidence, options)).reason, 'tick already attempted or unavailable');
  assert.equal(ticks, 1);
});

test('pause-is-rechecked-at-launch-and-result', async (t) => {
  const f = await fixture(t);
  const request = await f.request();
  const pause = path.join(f.root, 'Unravis', 'factory', 'PAUSE');
  const before = { ...f.transport, canEnforce: async () => { fs.writeFileSync(pause, ''); return true; } };
  assert.equal((await runCheck(request, { ...f.options, transport: before })).reason, 'paused');
  assert.equal(f.calls(), 0);
  fs.unlinkSync(pause);
  const during = { ...f.transport, run: async ({ authorize }) => {
    assert.equal(authorize(), true);
    fs.writeFileSync(pause, '');
    assert.equal(authorize(), false);
    return { status: 0, stdout: `${revision}\n`, stderr: '' };
  } };
  assert.equal((await runCheck(request, { ...f.options, transport: during })).reason, 'paused');
  assert.equal(f.log().filter((entry) => entry.reason === 'evidence attached').length, 0);
});

test('tampered-evidence-cannot-authorize-tick', async (t) => {
  const f = await fixture(t);
  const request = await f.request();
  const output = await runCheck(request, f.options);
  const record = JSON.parse(fs.readFileSync(output.evidence.path, 'utf8'));
  record.item = 'another-item';
  const data = JSON.stringify(record);
  fs.writeFileSync(output.evidence.path, data);
  let ticks = 0;
  const evidence = { ...output.evidence, sha256: createHash('sha256').update(data).digest('hex') };
  const result = await tickWithEvidence(request, evidence, { ...f.options, assess: async () => true,
    tick: async () => { ticks++; return true; } });
  assert.equal(result.reason, 'evidence unavailable');
  assert.equal(ticks, 0);
});

test('disabled-remote-example-is-documented-and-refused', async (t) => {
  const list = JSON.parse(fs.readFileSync(new URL('./check-allow.json', import.meta.url), 'utf8'));
  const salt = list.commands.find((command) => command.check === 'salt-test-ping');
  assert.equal(salt.enabled, false);
  assert.match(salt.description, /disabled example/iu);
  assert.equal(salt.command, 'powershell');
  assert.deepEqual(salt.args, ['-NoProfile', '-File', 'tools/remote/Invoke-RemoteSalt.ps1',
    '-Action', 'Salt', '-Target', 'web01', '-Fn', 'test.ping']);
  const f = await fixture(t);
  assert.equal((await runCheck(await f.request('salt-test-ping'), f.options)).reason, 'command not allow-listed');
  assert.equal(f.calls(), 0);
});

test('exact-spec-limits-and-scrubbed-environment', async (t) => {
  const f = await fixture(t);
  Object.assign(f.env, { PATH: 'path', SystemRoot: 'system', HOME: 'home', USERPROFILE: 'profile',
    LANG: 'lang', GH_TOKEN: 'fake', GITHUB_TOKEN: 'fake', SSH_AUTH_SOCK: 'fake',
    PASSWORD: 'fake', API_KEY: 'fake', CREDENTIALS: 'fake', UNRELATED: 'fake' });
  const runner = await customRunner(f, [entry({ type: 'exact', value: 'yes' },
    { timeoutMs: 1234, maxBytes: 42, envKeys: ['LANG'] })]);
  const request = await f.request('example');
  let enforced;
  let launched = 0;
  const transport = { kind: 'pc', canEnforce: async (spec) => {
    enforced = spec;
    assert.deepEqual({ ...spec, authorize: undefined }, {
      command: 'example', args: ['read'], cwd: path.resolve(f.root), shell: false, readOnly: true, writeTools: false,
      timeoutMs: 1234, maxBytes: 42, windowsHide: true,
      env: { PATH: 'path', SystemRoot: 'system', HOME: 'home', USERPROFILE: 'profile', LANG: 'lang' },
      authorize: undefined,
    });
    assert.equal(Object.isFrozen(spec), true);
    assert.equal(Object.isFrozen(spec.env), true);
    assert.equal(Object.isFrozen(spec.args), true);
    return true;
  }, run: async (spec) => {
    launched++;
    assert.equal(spec, enforced);
    assert.equal(spec.authorize(), true);
    return { status: 0, stdout: 'yes', stderr: '' };
  } };
  assert.equal((await runner.runCheck(request, { ...f.options, transport })).result, 'done');
  assert.equal(enforced.authorize(), false);
  assert.equal(launched, 1);
  const denied = { ...transport, canEnforce: async (spec) => spec.timeoutMs !== 1234 };
  assert.equal((await runner.runCheck(request, { ...f.options, transport: denied })).reason,
    'PC transport cannot enforce read-only check');
  assert.equal(launched, 1);
  const mixedCase = { LOCALAPPDATA: f.root, Path: 'path', SYSTEMROOT: 'system', Home: 'home',
    UserProfile: 'profile', Gh_ToKeN: 'fake' };
  const caseTransport = { ...transport, canEnforce: async (spec) => {
    enforced = spec;
    assert.deepEqual(spec.env, process.platform === 'win32'
      ? { Path: 'path', SYSTEMROOT: 'system', Home: 'home', UserProfile: 'profile' } : {});
    return true;
  } };
  assert.equal((await runner.runCheck(request, { ...f.options, env: mixedCase, transport: caseTransport })).result, 'done');
  assert.equal(launched, 2);
});

test('invalid-limits-and-secret-env-names-refuse', async (t) => {
  const f = await fixture(t);
  const good = entry({ type: 'exact', value: 'yes' });
  const runner = await customRunner(f, [good]);
  const request = await f.request('example');
  for (const patch of [
    { timeoutMs: 0 }, { timeoutMs: -1 }, { timeoutMs: 120001 }, { timeoutMs: 1.5 }, { timeoutMs: null },
    { maxBytes: 0 }, { maxBytes: 65537 }, { maxBytes: '10' }, { maxBytes: null },
    { envKeys: ['GH_TOKEN'] }, { envKeys: ['secret'] }, { envKeys: ['ssh_key'] },
    { envKeys: ['password'] }, { envKeys: ['CREDS'] }, { envKeys: ['bad=name'] }, { envKeys: null },
    { enabled: false }, { enabled: 'true' },
  ]) {
    runner.allow([{ ...good, ...patch }]);
    assert.equal((await runner.runCheck(request, f.options)).reason, 'command not allow-listed', JSON.stringify(patch));
  }
  runner.allow([{ ...good, timeoutMs: 120000, maxBytes: 65536 }]);
  const transport = { ...f.transport, run: async () => ({ status: 0, stdout: 'yes', stderr: '' }) };
  assert.equal((await runner.runCheck(request, { ...f.options, transport })).result, 'done');
});

test('runner-deadline-disables-late-authorization-and-clears-timer', async (t) => {
  const f = await fixture(t);
  const runner = await customRunner(f, [entry({ type: 'exact', value: 'yes' }, { timeoutMs: 30 })]);
  const request = await f.request('example');
  let spec;
  let finish;
  const transport = { kind: 'pc', canEnforce: async () => true, run: (received) => {
    spec = received;
    return new Promise((resolve) => { finish = resolve; });
  } };
  const realSetTimeout = globalThis.setTimeout;
  const realClearTimeout = globalThis.clearTimeout;
  const pending = new Set();
  globalThis.setTimeout = (fn, ms, ...args) => {
    const timer = realSetTimeout(fn, ms, ...args);
    if (ms === 30) pending.add(timer);
    return timer;
  };
  globalThis.clearTimeout = (timer) => { pending.delete(timer); return realClearTimeout(timer); };
  try {
    assert.equal((await runner.runCheck(request, { ...f.options, transport })).reason, 'check timed out');
    assert.equal(pending.size, 0);
    assert.equal(spec.authorize(), false);
    finish({ status: 0, stdout: 'yes', stderr: '' });
    await Promise.resolve();
    assert.equal(f.log().filter((item) => item.reason === 'evidence attached').length, 0);
    for (const run of [
      async () => ({ status: 0, stdout: 'yes', stderr: '' }),
      async () => { throw new Error('failed'); },
    ]) {
      await runner.runCheck(request, { ...f.options, transport: { ...transport, run } });
      assert.equal(pending.size, 0);
    }
  } finally {
    globalThis.setTimeout = realSetTimeout;
    globalThis.clearTimeout = realClearTimeout;
  }
});

test('expect-rules-apply-to-output-and-signed-evidence', async (t) => {
  const f = await fixture(t);
  const runner = await customRunner(f, []);
  const request = await f.request('example');
  const options = { ...f.options, assess: async () => true, tick: async () => true };
  for (const { expect, stdout, pass } of [
    { expect: { type: 'equals-rev' }, stdout: `${revision}\n`, pass: true },
    { expect: { type: 'equals-rev' }, stdout: `${revision}${' '.repeat(90)}`, pass: false },
    { expect: { type: 'exact', value: 'hello\n' }, stdout: 'hello\n', pass: true },
    { expect: { type: 'exact', value: 'hello' }, stdout: 'hello\n', pass: false },
    { expect: { type: 'regex', pattern: '^(?:hello|hi) [0-9]+$' }, stdout: 'hi 123', pass: true },
    { expect: { type: 'regex', pattern: '^hi$' }, stdout: 'hi\n', pass: false },
    { expect: { type: 'regex', pattern: '^(ab)+$' }, stdout: 'abab', pass: true },
    { expect: { type: 'json-subset', value: { web01: { ok: true }, list: [1, { x: null }] } },
      stdout: '{"web01":{"ok":true,"extra":4},"list":[1,{"x":null,"y":2}],"extra":1}', pass: true },
    { expect: { type: 'json-subset', value: { web01: { ok: true } } }, stdout: '{"web01":{"ok":false}}', pass: false },
    { expect: { type: 'json-subset', value: { x: null } }, stdout: '{}', pass: false },
    { expect: { type: 'json-subset', value: [1] }, stdout: '[1,2]', pass: false },
    { expect: { type: 'json-subset', value: 1 }, stdout: 'not json', pass: false },
  ]) {
    runner.allow([entry(expect)]);
    const transport = { ...f.transport, run: async () => ({ status: 0, stdout, stderr: '' }) };
    const result = await runner.runCheck(request, { ...f.options, transport });
    assert.equal(result.result, pass ? 'done' : 'refused', JSON.stringify({ expect, stdout }));
    if (pass) {
      // An independent assessment can inspect non-revision output too.
      const assessed = await runner.tickWithEvidence(request, result.evidence, { ...options, assess: async ({ record }) => {
        assert.equal(record.stdout, stdout);
        return false;
      } });
      assert.equal(assessed.reason, 'evidence does not prove backlog item');
      runner.allow([entry({ type: 'exact', value: 'a different result' })]);
      assert.equal((await runner.tickWithEvidence(request, result.evidence, options)).reason, 'evidence unavailable');
    }
  }
});

test('non-revision-evidence-can-authorize-a-tick', async (t) => {
  const f = await fixture(t);
  const runner = await customRunner(f, [entry({ type: 'json-subset', value: { ready: true } })]);
  const request = await f.request('example');
  const transport = { ...f.transport, run: async () => ({
    status: 0, stdout: '{"ready":true,"extra":"ok"}', stderr: '',
  }) };
  const result = await runner.runCheck(request, { ...f.options, transport });
  assert.equal(result.result, 'done');
  let ticks = 0;
  const ticked = await runner.tickWithEvidence(request, result.evidence, { ...f.options,
    assess: async ({ record }) => JSON.parse(record.stdout).ready === true,
    tick: async () => { ticks++; return true; },
  });
  assert.equal(ticked.result, 'ticked');
  assert.equal(ticks, 1);
});

test('invalid-expectations-and-unsafe-regex-refuse', async (t) => {
  const f = await fixture(t);
  const runner = await customRunner(f, []);
  const request = await f.request('example');
  for (const expect of [undefined, null, {}, { type: 'other' }, { type: 'exact', value: 1 },
    { type: 'json-subset' }, { type: 'regex', pattern: 'hello' },
    { type: 'regex', pattern: '^hello\\$' }, { type: 'regex', pattern: '^a|b$' },
    { type: 'regex', pattern: `^${'a'.repeat(199)}$` }, { type: 'regex', pattern: '^($' },
    { type: 'regex', pattern: '^(a+)+$' }, { type: 'regex', pattern: '^(?:a{2}){3}$' },
    { type: 'regex', pattern: '^(a|aa)+$' }, { type: 'regex', pattern: '^((a|aa))+$' },
    { type: 'regex', pattern: '^(a)\\1$' },
  ]) {
    runner.allow([entry(expect)]);
    assert.equal((await runner.runCheck(request, f.options)).reason, 'command not allow-listed', JSON.stringify(expect));
  }
  assert.equal(f.calls(), 0);
});

test('output-cap-counts-utf8-bytes-before-matching', async (t) => {
  const f = await fixture(t);
  const request = await f.request('example');
  const runner = await customRunner(f, [entry({ type: 'exact', value: 'éé' }, { maxBytes: 3 })]);
  const transport = { ...f.transport, run: async () => ({ status: 0, stdout: 'éé', stderr: '' }) };
  assert.equal((await runner.runCheck(request, { ...f.options, transport })).reason, 'check failed or output unknown');
  runner.allow([entry({ type: 'exact', value: 'éé' }, { maxBytes: 4 })]);
  const result = await runner.runCheck(request, { ...f.options, transport });
  assert.equal(result.result, 'done');
  runner.allow([entry({ type: 'exact', value: 'éé' }, { maxBytes: 3 })]);
  assert.equal((await runner.tickWithEvidence(request, result.evidence, { ...f.options,
    assess: async () => true, tick: async () => true })).reason, 'evidence unavailable');
  runner.allow([entry({ type: 'exact', value: 'éé' }, { maxBytes: 4 })]);
  for (const output of [
    { status: 0, stdout: 'éé', stderr: 'x' },
    { status: 1, stdout: 'éé', stderr: '' },
    { status: 0, stdout: 'éé' },
  ]) {
    assert.equal((await runner.runCheck(request, { ...f.options, transport: { ...transport, run: async () => output } })).reason,
      'check failed or output unknown');
  }
});

test('maximum-output-evidence-can-be-assessed', async (t) => {
  const f = await fixture(t);
  const stdout = 'x'.repeat(65536);
  const runner = await customRunner(f, [entry({ type: 'exact', value: stdout }, { maxBytes: 65536 })]);
  const request = await f.request('example');
  const transport = { ...f.transport, run: async () => ({ status: 0, stdout, stderr: '' }) };
  const result = await runner.runCheck(request, { ...f.options, transport });
  assert.equal(result.result, 'done');
  assert.equal((await runner.tickWithEvidence(request, result.evidence, { ...f.options,
    assess: async ({ record }) => record.stdout === stdout, tick: async () => true })).result, 'ticked');
  runner.allow([entry({ type: 'exact', value: `${stdout}x` }, { maxBytes: 65536 })]);
  assert.equal((await runner.runCheck(request, { ...f.options, transport: {
    ...transport, run: async () => ({ status: 0, stdout: `${stdout}x`, stderr: '' }),
  } })).reason, 'check failed or output unknown');
});
