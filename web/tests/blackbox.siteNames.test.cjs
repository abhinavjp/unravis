const assert = require('node:assert/strict');
const test = require('node:test');
const { loadTypeScript } = require('./helpers/loadTs.cjs');
const { lineTitle, siteLabel, seriesTitle } = loadTypeScript('src/lib/blackboxSeries.ts');

const iis = (label, key = 'iisLog.W3SVC12.requests') => ({ key, group: 'iisLog', label, unit: 'count', points: [] });
const q = (label, key = 'http.OrdersPool.currentQueueSize') => ({ key, group: 'http', label, unit: 'count', points: [] });

test('site with a name', () => {
  assert.equal(lineTitle(iis('Requests for site Shop (W3SVC12)')), 'Requests for site Shop (W3SVC12)');
});
test('site without a name', () => {
  assert.equal(lineTitle(iis('Requests for site W3SVC12')), 'Requests for site W3SVC12');
});
test('label longer than 120 characters is cut with an ellipsis; full text stays in siteLabel', () => {
  const long = 'Requests for site ' + 'A'.repeat(200);
  const t = lineTitle(iis(long));
  assert.equal(t.length, 120);
  assert.ok(t.endsWith('…'));
  assert.equal(siteLabel(iis(long)), long);
});
test('two sites on one pool', () => {
  const l = 'Requests waiting in queue (pool OrdersPool, used by sites Shop and Blog)';
  assert.equal(lineTitle(q(l)), l);
});
test('four or more sites on one pool', () => {
  const l = 'Requests waiting in queue (pool OrdersPool, used by sites A, B, C and 4 more)';
  assert.equal(lineTitle(q(l)), l);
});
test('pool with no site (label equals key) keeps the key-table title', () => {
  const line = q('http.OrdersPool.currentQueueSize');
  assert.equal(lineTitle(line), seriesTitle(line.key));
  assert.equal(siteLabel(line), null);
});
test('non-IIS line is unchanged, even with a label', () => {
  const line = { key: 'cpuPct', group: 'host', label: 'Something else', unit: 'pct', points: [] };
  assert.equal(lineTitle(line), seriesTitle('cpuPct'));
});
test('empty label falls back', () => {
  assert.equal(lineTitle(iis('')), seriesTitle('iisLog.W3SVC12.requests'));
});
