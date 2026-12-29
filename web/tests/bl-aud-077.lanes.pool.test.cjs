const test = require('node:test');
const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');
const { loadTypeScript } = require('./helpers/loadTs.cjs');

// BL-AUD-077: the queue lanes of the Investigation timeline show the busiest pool, named by its case label only.
const L = loadTypeScript('src/lib/tracing/bbLanes.ts');
const importer = fs.readFileSync(path.join(__dirname, '..', '..', 'internal', 'importer', 'bbsource', 'httppool.go'), 'utf8');
const item = (...max) => ({ points: max.map((m, t) => ({ t, max: m, min: m, mean: m, count: 1 })) });

test('the lanes read the mark and the label the importer writes', () => {
  assert.ok(importer.includes(`KindHTTPPool = "${L.POOL_KIND}"`));
  assert.deepEqual(L.poolList(['pool-bbbb', 'pool-aaaa', 'pool-bbbb', 'DefaultAppPool', 'pool-x;kind=y']), ['pool-aaaa', 'pool-bbbb']);
  assert.deepEqual(L.POOL_LANES, ['hq', 'rej']);
});

test('the busiest pool is the one with the highest value; none when nothing was read', () => {
  assert.equal(L.busiestPool([item(1, 2), item(0, 9), item(9)]), 1);
  assert.equal(L.busiestPool([item()]), -1);
  assert.equal(L.busiestPool([]), -1);
});
