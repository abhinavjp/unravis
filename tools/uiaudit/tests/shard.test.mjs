import { test } from 'node:test';
import assert from 'node:assert/strict';
import { spawnSync } from 'node:child_process';
import { existsSync, mkdirSync, mkdtempSync, readFileSync, readdirSync, rmSync, writeFileSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { dirname, join } from 'node:path';
import { fileURLToPath } from 'node:url';
import { mergeShardDirs, parseShard, shardIds } from '../lib/shard.mjs';

const here = dirname(fileURLToPath(import.meta.url));
const repo = join(here, '..', '..', '..');
const allIds = () => [
  ...JSON.parse(readFileSync(join(repo, 'tools', 'screens', 'screens.json'), 'utf8')).screens,
  ...JSON.parse(readFileSync(join(repo, 'tools', 'uiaudit', 'extra-screens.json'), 'utf8')).screens
].map((s) => s.id);

test('parseShard takes N/M and refuses everything else', () => {
  assert.deepEqual(parseShard('2/3'), { index: 2, total: 3 });
  assert.deepEqual(parseShard(' 1/1 '), { index: 1, total: 1 });
  for (const bad of ['', undefined, '0/3', '4/3', '1/0', '1.5/3', 'x', '2', '2/', '/3', '-1/3', '1/3/4']) assert.throws(() => parseShard(bad), /Bad shard/, String(bad));
});

test('every real screen is in exactly one shard, for 1 to 8 shards', () => {
  const ids = allIds();
  assert.ok(ids.length > 100, 'the screen lists were read');
  for (let total = 1; total <= 8; total++) {
    const seen = new Map();
    for (let index = 1; index <= total; index++) {
      const mine = shardIds(ids, { index, total });
      assert.ok(mine.length > 0, `shard ${index}/${total} is not empty`);
      for (const id of mine) {
        assert.ok(!seen.has(id), `${id} is in shard ${seen.get(id)} and in ${index} of ${total}`);
        seen.set(id, index);
      }
    }
    assert.equal(seen.size, ids.length, `all ${ids.length} screens are in a shard of ${total}`);
    assert.deepEqual([...seen.keys()].sort(), [...ids].sort());
  }
});

test('the shards are about the same size, and the split does not depend on the order of the list', () => {
  const ids = allIds();
  const sizes = [1, 2, 3, 4, 5, 6].map((index) => shardIds(ids, { index, total: 6 }).length);
  assert.ok(Math.max(...sizes) - Math.min(...sizes) <= 1, 'sizes ' + sizes);
  const reversed = [...ids].reverse();
  for (const index of [1, 2, 3, 4, 5, 6]) assert.deepEqual(shardIds(reversed, { index, total: 6 }), shardIds(ids, { index, total: 6 }));
});

test('neighbours of one screen group are dealt to different shards', () => {
  const ids = ['p1-a', 'p1-b', 'p1-c', 'p2-a', 'p2-b', 'p2-c'];
  assert.deepEqual(shardIds(ids, { index: 1, total: 3 }), ['p1-a', 'p2-a']);
  assert.deepEqual(shardIds(ids, { index: 2, total: 3 }), ['p1-b', 'p2-b']);
  assert.deepEqual(shardIds(ids, { index: 3, total: 3 }), ['p1-c', 'p2-c']);
});

test('more shards than screens leaves a shard empty (run-audit then exits 2), and a repeated id is an error', () => {
  assert.deepEqual(shardIds(['a', 'b'], { index: 3, total: 3 }), []);
  assert.throws(() => shardIds(['a', 'b', 'a'], { index: 1, total: 2 }), /listed twice/);
});

// A shard report folder like the one the workflow uploads: data/<id>__<look>.json, shots/, shard-status.json.
function shardDir(root, name, ids, status = 'success') {
  const dir = join(root, name);
  mkdirSync(join(dir, 'data'), { recursive: true });
  mkdirSync(join(dir, 'shots'), { recursive: true });
  for (const id of ids) for (const v of ['desktop-dark', 'desktop-light', 'phone-dark', 'phone-light']) {
    writeFileSync(join(dir, 'data', id + '__' + v + '.json'), JSON.stringify({ id, variant: v, size: v.split('-')[0], scheme: v.split('-')[1], status: 'checked', shot: 'shots/' + id + '__' + v + '.png', findings: [] }));
    writeFileSync(join(dir, 'shots', id + '__' + v + '.png'), 'png');
  }
  if (status) writeFileSync(join(dir, 'shard-status.json'), JSON.stringify({ job_status: status }));
  return dir;
}

test('mergeShardDirs: all shards present gives no problem and one folder with every result', () => {
  const root = mkdtempSync(join(tmpdir(), 'uishard-'));
  try {
    const ids = allIds();
    const dirs = [1, 2, 3, 4, 5, 6].map((index) => shardDir(root, 's' + index, shardIds(ids, { index, total: 6 })));
    const out = join(root, 'merged');
    assert.deepEqual(mergeShardDirs(dirs, out, 6), []);
    assert.equal(readdirSync(join(out, 'data')).length, ids.length * 4);
    assert.equal(readdirSync(join(out, 'shots')).length, ids.length * 4);
  } finally { rmSync(root, { recursive: true, force: true }); }
});

test('mergeShardDirs: a missing shard, an empty shard, a failed shard job and overlapping shards are problems', () => {
  const root = mkdtempSync(join(tmpdir(), 'uishard-'));
  try {
    const a = shardDir(root, 'a', ['p1-a']), b = shardDir(root, 'b', ['p1-b']);
    const merge = (dirs, expect = dirs.length) => mergeShardDirs(dirs, join(root, 'out' + Math.random()), expect);
    assert.deepEqual(merge([a, b]), []);
    assert.match(merge([a, join(root, 'not-there')]).join('\n'), /no report folder/, 'a shard that did not upload');
    assert.match(merge([a, b], 3).join('\n'), /Expected 3 shard reports, got 2/, 'a shard that is not even listed');
    assert.match(merge([a, shardDir(root, 'c', [])]).join('\n'), /no screen results/, 'a shard folder with no result');
    assert.match(merge([a, shardDir(root, 'd', ['p1-d'], 'failure')]).join('\n'), /ended as "failure"/, 'a shard whose job failed');
    assert.match(merge([a, shardDir(root, 'e', ['p1-e'], null)]).join('\n'), /no shard-status\.json/, 'a shard that never reached its last step');
    assert.match(merge([a, shardDir(root, 'f', ['p1-a'])]).join('\n'), /the shards overlap/, 'the same screen in two shards');
    assert.match(merge([a, a]).join('\n'), /the shards overlap/, 'same report directory twice');
    const garbled = shardDir(root, 'garbled', ['p1-g']);
    writeFileSync(join(garbled, 'shard-status.json'), '{');
    assert.match(merge([a, garbled]).join('\n'), /shard-status.json is unreadable/, 'garbled shard report');
    for (const status of ['cancelled', 'skipped']) assert.match(merge([a, shardDir(root, status, ['p1-h'], status)]).join('\n'), /ended as/, status);

  } finally { rmSync(root, { recursive: true, force: true }); }
});

// The command line, with the real report code (needs `npm ci`, which `npm test` always has behind it).
test('merge-shards.mjs: a missing shard fails the merged run, all shards present passes', { skip: !existsSync(join(here, '..', 'node_modules', '@playwright', 'test', 'package.json')) && 'run npm ci first' }, () => {
  const root = mkdtempSync(join(tmpdir(), 'uishard-'));
  try {
    const ids = allIds();
    const dirs = [1, 2, 3, 4, 5, 6].map((index) => shardDir(root, 's' + index, shardIds(ids, { index, total: 6 })));
    const tool = join(here, '..', 'merge-shards.mjs');
    const run = (list, out) => spawnSync(process.execPath, [tool, '--out', join(root, out), '--expect', '6', ...list], { encoding: 'utf8' });
    let r = run(dirs, 'ok');
    assert.equal(r.status, 0, r.stdout + r.stderr);
    assert.match(readFileSync(join(root, 'ok', 'summary.json'), 'utf8'), /"verdict": "PASS"/);
    assert.match(readFileSync(join(root, 'ok', 'summary.json'), 'utf8'), new RegExp('"screens": ' + ids.length + ','));
    // Mutant: shard 6 is missing. Its screens come back "not reached" and the run fails.
    r = run(dirs.map((d, i) => i === 5 ? join(root, 'no-shard-6') : d), 'missing');
    assert.equal(r.status, 1, r.stdout + r.stderr);
    assert.match(r.stdout, /SHARD PROBLEM .*no report folder/);
    assert.match(readFileSync(join(root, 'missing', 'summary.json'), 'utf8'), /"verdict": "FAIL"/);
    // Mutant: a shard job that failed (the checker tests, say) fails the merged run although its screens are clean.
    writeFileSync(join(dirs[1], 'shard-status.json'), JSON.stringify({ job_status: 'failure' }));
    r = run(dirs, 'failed');
    assert.equal(r.status, 1, r.stdout + r.stderr);
    assert.match(r.stdout, /ended as "failure"/);
  } finally { rmSync(root, { recursive: true, force: true }); }
});

test('run-audit.mjs refuses a bad or empty shard before it builds anything', () => {
  const tool = join(here, '..', 'run-audit.mjs');
  const run = (...a) => spawnSync(process.execPath, [tool, ...a], { encoding: 'utf8', env: { ...process.env, UIAUDIT_SHARD: '' } });
  for (const bad of [['--shard', '0/3'], ['--shard', '4/3'], ['--shard', 'x'], ['--shard'], ['--shard', '--only']]) {
    const r = run(...bad);
    assert.equal(r.status, 2, bad.join(' ') + ': ' + r.stdout + r.stderr);
  }
  // 3 shards of a 2-screen --only list: the third is empty and fails.
  const empty = run('--shard', '3/3', '--only', 'p1-home,p1-health');
  assert.equal(empty.status, 2);
  assert.match(empty.stderr, /No screens to check/);
});
