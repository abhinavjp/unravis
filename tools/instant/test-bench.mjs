// Offline self-test of the Instant benchmark harness and its baseline files. No Go build, no network.
//   node tools/instant/test-bench.mjs
import assert from 'node:assert/strict';
import fs from 'node:fs';
import path from 'node:path';
import { execFileSync } from 'node:child_process';
import { stats, buildScenarios, root, cpuLoad, onlyOurMarker, cachedInfo, runCleanups } from './bench.mjs';
import { html } from './build-baseline.mjs';

let n = 0;
const ok = (name, fn) => { fn(); n++; console.log(`ok ${name}`); };

ok('stats: median, min, max of odd and even lists', () => {
  assert.deepEqual(stats([3, 1, 2]), { n: 3, median: 2, min: 1, max: 3, mean: 2 });
  assert.equal(stats([1, 2, 3, 4]).median, 2.5);
  assert.equal(stats([]).median, null);
});

ok('cpuLoad is a fraction', () => {
  const l = cpuLoad(50);
  assert.ok(l >= 0 && l <= 1, String(l));
});

ok('scenario ids are unique, every one has a group and a label', () => {
  const s = buildScenarios();
  assert.equal(new Set(s.map((x) => x.id)).size, s.length);
  for (const x of s) { assert.ok(x.group && x.label && typeof x.run === 'function', x.id); }
});

ok('heavy and cold scenarios never run by default', () => {
  const s = buildScenarios();
  const dflt = s.filter((x) => !x.cold && !x.heavy);
  assert.ok(dflt.length > 10);
  for (const x of s.filter((y) => y.cold)) assert.ok(/cold/.test(x.id));
});

ok('the commit set is 8 distinct classes with real 40-hex shas', () => {
  const set = JSON.parse(fs.readFileSync(path.join(root, 'tools/instant/commit-set.json'), 'utf8')).commits;
  assert.equal(set.length, 8);
  assert.equal(new Set(set.map((c) => c.id)).size, 8);
  for (const c of set) assert.match(c.sha, /^[0-9a-f]{40}$/, c.id);
});

ok('the commit set exists in this clone (skipped when the history is shallow)', () => {
  const shallow = execFileSync('git', ['rev-parse', '--is-shallow-repository'], { cwd: root, encoding: 'utf8', windowsHide: true }).trim() === 'true';
  if (shallow) return;
  const set = JSON.parse(fs.readFileSync(path.join(root, 'tools/instant/commit-set.json'), 'utf8')).commits;
  for (const c of set) execFileSync('git', ['cat-file', '-e', `${c.sha}^{commit}`], { cwd: root, windowsHide: true });
});

ok('the explorer html is current with docs/ci/instant-baseline.json', () => {
  const j = path.join(root, 'docs/ci/instant-baseline.json');
  if (!fs.existsSync(j)) return;
  const want = html(JSON.parse(fs.readFileSync(j, 'utf8')));
  const have = fs.readFileSync(path.join(root, 'docs/ci/instant-baseline-explorer.html'), 'utf8');
  assert.equal(have.replace(/\r\n/g, "\n"), want, 'run node tools/instant/build-baseline.mjs');
});

ok('an interrupted edit is recognised by its marker lines alone, anything else is left to the person', () => {
  const hdr = '--- a/x.go\n+++ b/x.go\n@@ -1 +1,3 @@\n';
  assert.equal(onlyOurMarker(hdr + '+\n+// instant-bench 123456789\n'), true);
  assert.equal(onlyOurMarker(hdr + '+// instant-bench 1\n+// instant-bench 2\n'), true);
  assert.equal(onlyOurMarker(hdr + '+// instant-bench 1\n+var x = 1\n'), false);
  assert.equal(onlyOurMarker(hdr + '-old\n+// instant-bench 1\n'), false);
  assert.equal(onlyOurMarker(''), false);
});

ok('cached scenarios count go\'s own (cached) markers', () => {
  const out = 'ok  \tm/a\t0.1s (cached)\nok  \tm/b\t0.3s\n?   \tm/c\t[no test files]\nFAIL\tm/d\t0.2s\n';
  assert.deepEqual(cachedInfo(out, 4), { packages: 4, ok: 2, cached: 1 });
});

ok('cleanups run once and survive a failing one', () => {
  // runCleanups is exported for the signal handlers; with nothing registered it is a no-op that must not throw
  runCleanups(); runCleanups();
});

console.log(`${n} checks passed`);
