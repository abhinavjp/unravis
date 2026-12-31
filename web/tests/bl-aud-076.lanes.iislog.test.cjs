const test = require('node:test');
const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');
const { loadTypeScript } = require('./helpers/loadTs.cjs');

// BL-AUD-076: the IIS request log lanes of the Investigation timeline.
const L = loadTypeScript('src/lib/tracing/bbLanes.ts');
const importer = fs.readFileSync(path.join(__dirname, '..', '..', 'internal', 'importer', 'bbsource', 'iislog.go'), 'utf8');
const lanes = L.LANES.filter((l) => l.group === 'iislog');

test('four request log lanes read counters the importer writes, in its units, and none is on by default', () => {
  assert.deepEqual(lanes.map((l) => l.id), ['ilreq', 'il5xx', 'ilp95', 'il5s']);
  for (const l of lanes) {
    const counter = l.sel.match(/attr\.counter=([^;]+)/)[1];
    assert.ok(importer.includes(`counter: "${counter}", unit: "${l.wire}"`), l.id + ' ' + counter);
    assert.equal(l.on, undefined, l.id);
  }
});

test('a lane reads one site folder; only folder names are sites, in number order', () => {
  const sites = L.siteList(['W3SVC12', 'W3SVC2', 'W3SVC12', 'ACME', 'W3SVC1;kind=x']);
  assert.deepEqual(sites, ['W3SVC2', 'W3SVC12']);
  assert.equal(L.pickSite(sites, 'W3SVC12'), 'W3SVC12');
  assert.equal(L.pickSite(sites, 'W3SVC9'), 'W3SVC2');
  assert.equal(L.pickSite([], 'W3SVC9'), '');
  assert.match(L.laneSel(lanes[0], 'W3SVC2'), /;attr\.instance=W3SVC2$/);
  assert.equal(L.laneSel(L.laneById('cpu'), 'W3SVC2'), L.laneById('cpu').sel);
});
