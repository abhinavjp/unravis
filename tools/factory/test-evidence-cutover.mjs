import assert from 'node:assert/strict';
import { spawnSync } from 'node:child_process';
import { createHash } from 'node:crypto';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import { test } from 'node:test';
import { fileURLToPath } from 'node:url';
import { configureGitIdentity, installGitIdentity } from './git-test-helper.mjs';
import { resultPath } from './lib/gate-result.mjs';
import { gate, init, readState } from './lib/state.mjs';

test.after(installGitIdentity());

const cli = fileURLToPath(new URL('./factory.mjs', import.meta.url));
const enforcementDate = '2000-01-01';
const oldItem = 'bl1000-flaky-tests';
// First implement gate in bl1000-flaky-tests when the cutover snapshot was taken.
const oldGate = {
  name: 'prepush', result: 'pass', evidence: ['prepush:dba47d5'], rev: 'dba47d5846b87ac1ee1d0c92fd5a0e7ca3b3e578',
  at: '2026-12-08T01:57:50.343Z', note: 'recorded by tools/ci/prepush.sh',
};

function fixture(t) {
  const root = fs.mkdtempSync(path.join(os.tmpdir(), 'evidence-cutover-'));
  t.after(() => fs.rmSync(root, { recursive: true, force: true, maxRetries: 5 }));
  return root;
}

function store(root, state) {
  const file = path.join(root, '.forge', state.item, 'state.json');
  fs.mkdirSync(path.dirname(file), { recursive: true });
  fs.writeFileSync(file, JSON.stringify(state));
}

function validate(root, code, { enforced = true, cwd } = {}) {
  const env = { ...process.env };
  delete env.FACTORY_EVIDENCE_ENFORCED_FROM;
  if (enforced) env.FACTORY_EVIDENCE_ENFORCED_FROM = enforcementDate;
  const r = spawnSync(process.execPath, [cli, '--root', root, 'validate'], { cwd, env, encoding: 'utf8', windowsHide: true });
  assert.equal(r.status, code, `${r.stdout}${r.stderr}`);
  return `${r.stdout}${r.stderr}`;
}

const record = (at) => ({ name: 'prepush', result: 'pass', evidence: ['prepush:deadbeef'], rev: 'deadbeef', at, note: null });

test('evidence-unresolved-rejected-after-cutover', (t) => {
  const root = fixture(t);
  const state = init(root, 'new-item', 'Fixture', { stage: 'implement' });
  const previous = process.env.FACTORY_EVIDENCE_ENFORCED_FROM;
  t.after(() => {
    if (previous === undefined) delete process.env.FACTORY_EVIDENCE_ENFORCED_FROM;
    else process.env.FACTORY_EVIDENCE_ENFORCED_FROM = previous;
  });
  process.env.FACTORY_EVIDENCE_ENFORCED_FROM = enforcementDate;
  assert.throws(() => gate(root, state.item, 'prepush', 'pass', { evidence: ['missing.log'] }), /unresolved evidence.*missing\.log/u);
  assert.deepEqual(readState(root, state.item), state);

  const entry = record('2026-12-09T00:00:00Z');
  state.stages.implement.gates.push(entry);
  store(root, state);
  assert.match(validate(root, 2), /new-item.*Stage implement gate 1 \(prepush at 2026-12-09T00:00:00Z\).*unresolved evidence.*prepush:deadbeef/u);
  entry.evidence = [];
  store(root, state);
  assert.match(validate(root, 2), /gate 1 .* has no evidence/u);

  fs.writeFileSync(path.join(root, 'result.json'), '{}\n');
  entry.evidence = ['result.json', 'https://example.invalid/checks/123'];
  store(root, state);
  assert.match(validate(root, 0, { enforced: false }), /Validated 1 state file/u);
  assert.match(validate(root, 2), /unresolved evidence.*https:\/\/example\.invalid/u);
  entry.evidence.pop();
  store(root, state);
  assert.match(validate(root, 0), /Validated 1 state file/u);
});

test('evidence-label-accepted-before-cutover', (t) => {
  const root = fixture(t);
  const state = init(root, oldItem, 'Fixture', { stage: 'implement' });
  state.stages.implement.gates.push(oldGate);
  store(root, state);
  assert.match(validate(root, 0), /Validated 1 state file/u);
});

test('new-record-with-old-date-rejected', (t) => {
  const root = fixture(t);
  const state = init(root, 'new-item', 'Fixture', { stage: 'implement' });
  state.stages.implement.gates.push(record('2026-12-08T23:59:59Z'));
  store(root, state);
  assert.match(validate(root, 2), /prepush at 2026-12-08T23:59:59Z.*unresolved evidence/u);
});

test('listed-old-record-accepted', (t) => {
  const root = fixture(t);
  const state = init(root, oldItem, 'Fixture', { stage: 'implement' });
  const gates = state.stages.implement.gates;
  gates.push(Object.fromEntries(Object.entries(oldGate).reverse()));
  store(root, state);
  assert.deepEqual(readState(root, state.item).stages.implement.gates, [oldGate]);

  gates.push(oldGate);
  store(root, state);
  assert.match(validate(root, 2), /Stage implement gate 2 .*unresolved evidence/u);
});

test('new-legacy-evidence-accepted-during-shadow', (t) => {
  const root = fixture(t);
  const state = init(root, 'new-item', 'Fixture', { stage: 'implement' });
  gate(root, state.item, 'prepush', 'pass', { evidence: ['prepush:deadbeef'] });
  gate(root, state.item, 'prepush', 'fail', { evidence: [''] });
  assert.deepEqual(readState(root, state.item).stages.implement.gates.map(({ evidence }) => evidence), [['prepush:deadbeef'], ['']]);
  assert.match(validate(root, 0, { enforced: false }), /Validated 1 state file/u);
});

test('malformed-gate-result-hash-is-rejected', (t) => {
  const root = fixture(t);
  const state = init(root, 'new-item', 'Fixture', { stage: 'implement' });
  const entry = record('2026-12-09T00:00:00Z');
  state.stages.implement.gates.push(entry);
  for (const hash of ['a'.repeat(63), 'g'.repeat(64), `${'a'.repeat(64)}/result.json`]) {
    entry.evidence = [`gate-result:sha256:${hash}`];
    store(root, state);
    for (const enforced of [false, true]) {
      assert.match(validate(root, 2, { enforced }), /unresolved evidence.*gate-result:sha256:/u);
    }
  }
});

test('local-gate-result-bytes-must-match-hash', (t) => {
  const root = fixture(t);
  const git = spawnSync('git', ['init', '-q'], { cwd: root, encoding: 'utf8', windowsHide: true });
  assert.equal(git.status, 0, git.stderr);
  configureGitIdentity(root);
  const state = init(root, 'new-item', 'Fixture', { stage: 'implement' });
  const bytes = '{"result":"pass"}\n';
  const digest = createHash('sha256').update(bytes).digest('hex');
  const archive = path.join(path.dirname(resultPath({ cwd: root })), 'sync-evidence');
  fs.mkdirSync(archive, { recursive: true });
  const file = path.join(archive, `${digest}.json`);
  fs.writeFileSync(file, bytes);
  gate(root, state.item, 'prepush', 'pass', { evidence: [`gate-result:sha256:${digest}`] });
  assert.match(validate(root, 0), /Validated 1 state file/u);
  fs.writeFileSync(file, '{"result":"fail"}\n');
  for (const enforced of [false, true]) {
    assert.match(validate(root, 2, { enforced }), /unresolved evidence.*gate-result:sha256:/u);
  }
});

test('strict-file-evidence-resolves-only-inside-state-root', (t) => {
  const root = fixture(t);
  const elsewhere = fixture(t);
  const state = init(root, 'new-item', 'Fixture', { stage: 'implement' });
  const entry = record('2026-12-09T00:00:00Z');
  state.stages.implement.gates.push(entry);
  const outside = path.join(elsewhere, 'other.json');
  fs.writeFileSync(outside, '{}\n');
  fs.writeFileSync(path.join(root, 'result.json'), '{}\n');
  fs.symlinkSync(elsewhere, path.join(root, 'external'), 'junction');
  entry.evidence = ['result.json'];
  store(root, state);
  assert.match(validate(root, 0, { cwd: elsewhere }), /Validated 1 state file/u);

  for (const ref of ['other.json', '../' + path.basename(elsewhere) + '/other.json', 'nested/../result.json',
    'nested\\..\\result.json', 'external/other.json', path.join(root, 'result.json'), outside, 'Z:\\result.json', 'file:///result.json']) {
    entry.evidence = [ref];
    store(root, state);
    assert.match(validate(root, 2, { cwd: elsewhere }), /unresolved evidence/u);
  }
});
