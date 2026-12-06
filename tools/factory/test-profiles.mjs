import assert from 'node:assert/strict';
import { spawnSync } from 'node:child_process';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import { fileURLToPath } from 'node:url';
import { checkProfiles } from './profile-stale.mjs';

const cli = fileURLToPath(new URL('./profile-stale.mjs', import.meta.url));
const repo = fileURLToPath(new URL('../../', import.meta.url));
const temp = fs.realpathSync(os.tmpdir());
const root = fs.mkdtempSync(path.join(temp, 'test-profiles-'));
const dir = 'docs/factory/profiles';
const today = '2026-12-06';
const env = { ...process.env };
delete env.FACTORY_ROOT;
const pathKey = Object.keys(env).find((key) => key.toUpperCase() === 'PATH') ?? 'PATH';
env[pathKey] = [path.dirname(process.execPath), env[pathKey]].filter(Boolean).join(path.delimiter);
const executable = process.execPath.includes(' ') ? path.basename(process.execPath) : process.execPath;

function profile(group, name, overrides = {}, edit = (text) => text) {
  const directory = group ? path.join(root, group) : path.join(root, dir);
  fs.mkdirSync(directory, { recursive: true });
  const fields = { kind: 'harness', id: name, 'verified-on': today, ...overrides };
  const header = Object.entries(fields).filter(([, value]) => value !== undefined)
    .map(([key, value]) => `${key}=${value}`).join('; ');
  const text = `# ${name}\n\n<!-- profile: ${header} -->\n## Documented\n## Verified here\n## Unknown\n## Effort guidance\n## Sources\n`;
  fs.writeFileSync(path.join(directory, `${name}.md`), edit(text));
}

function sized(bytes) {
  return (text) => {
    const remaining = bytes - Buffer.byteLength(text);
    return text + 'é'.repeat(Math.floor(remaining / 2)) + 'x'.repeat(remaining % 2);
  };
}

function run(args, code, { date = today, ...options } = {}) {
  const result = spawnSync(process.execPath, [cli, '--today', date, ...args], {
    cwd: root, env, encoding: 'utf8', shell: false, ...options,
  });
  if (result.error) throw result.error;
  assert.equal(result.status, code, `${args.join(' ')}\n${result.stdout}${result.stderr}`);
  return result.stdout;
}

function report(group, code, ...args) {
  return JSON.parse(run(['--root', root, '--dir', group, '--json', ...args], code));
}

try {
  fs.mkdirSync(path.join(root, '.forge'));
  assert.deepEqual(report('empty', 2), []);
  profile('', 'fresh', { kind: 'model', 'verified-on': '2026-11-06' });
  const fresh = /^fresh fresh \| verified 30 days ago \(max 30\)\r?\n$/u;
  assert.match(run([], 0, { cwd: path.join(root, '.forge') }), fresh);
  assert.match(run([], 0, { cwd: temp, env: { ...env, FACTORY_ROOT: root } }), fresh);
  assert.deepEqual(report(dir, 0), [{ id: 'fresh', state: 'fresh', reason: 'verified 30 days ago (max 30)' }]);
  run(['--root', root, '--dir', 'empty'], 2, { date: '2026-02-30' });

  profile('sized', 'within-budget', {}, sized(4096));
  profile('sized', 'oversize', {}, sized(4097));
  profile('sized', 'warning-limit', {}, sized(6144));
  assert.deepEqual(report('sized', 0).map(({ state }) => state), ['oversize', 'oversize', 'fresh']);
  profile('sized', 'too-big', {}, sized(6145));
  assert.deepEqual(report('sized', 1).find(({ id }) => id === 'too-big'),
    { id: 'too-big', state: 'too-big', reason: '6145 bytes exceeds 6144' });

  profile('checks', 'stale', { 'verified-on': '2026-12-04', 'max-age-days': '1' });
  assert.deepEqual(report('checks', 1), [{ id: 'stale', state: 'stale', reason: 'verified 2 days ago (max 1)' }]);
  profile('checks', 'future', { 'verified-on': '2026-12-07' });
  profile('checks', 'bad-date', { 'verified-on': '2026-02-30' });
  profile('checks', 'bad-age', { 'max-age-days': '0' });
  profile('checks', 'wrong-id', { id: 'different' });
  profile('checks', 'no-key', { kind: undefined });
  profile('checks', 'no-section', {}, (text) => text.replace('## Sources\n', '### Sources\n'));
  const invalid = Object.fromEntries(report('checks', 2).filter(({ state }) => state === 'invalid')
    .map(({ id, reason }) => [id, reason]));
  assert.deepEqual(Object.keys(invalid), ['bad-age', 'bad-date', 'future', 'no-key', 'no-section', 'wrong-id']);
  assert.match(invalid.future, /future/u);
  assert.match(invalid['no-key'], /kind/u);
  assert.match(invalid['no-section'], /Sources/u);
  assert.match(invalid['wrong-id'], /filename/u);

  fs.writeFileSync(path.join(root, 'version.mjs'), 'console.log("  fixed version  ");\nconsole.log("ignored");\n');
  const command = `${executable} version.mjs`;
  profile('versions', 'match', { 'version-cmd': command, version: 'fixed version' });
  assert.equal(report('versions', 0, '--versions')[0].state, 'fresh');
  profile('versions', 'mismatch', { 'version-cmd': command, version: 'old version' });
  profile('versions', 'unknown', { 'version-cmd': './nonexistent-version-command', version: 'fixed version' });
  profile('versions', 'unpaired', { 'version-cmd': './nonexistent-version-command' });
  assert.deepEqual(report('versions', 0).map(({ state }) => state), ['fresh', 'fresh', 'fresh', 'fresh']);
  const [match, mismatch, unknown, unpaired] = report('versions', 1, '--versions');
  assert.equal(match.state, 'fresh');
  assert.deepEqual(mismatch, { id: 'mismatch', state: 'stale', reason: 'version changed: old version -> fixed version' });
  assert.equal(unknown.state, 'unknown');
  assert.equal(unpaired.state, 'fresh');
  profile('malformed-command', 'bad-command', { 'version-cmd': `${command}\0`, version: 'fixed version' });
  assert.equal(report('malformed-command', 1, '--versions')[0].state, 'unknown');

  if (fs.existsSync(path.join(repo, dir))) {
    for (const { id, state, reason } of checkProfiles(repo, { today: '9999-12-31' })) {
      assert.ok(state !== 'invalid' && state !== 'too-big', `${id} ${state} | ${reason}`);
    }
  }
} finally {
  const target = fs.realpathSync(root);
  assert.equal(path.dirname(target), temp);
  fs.rmSync(target, { recursive: true, force: true });
}

console.log('test-profiles ok');
