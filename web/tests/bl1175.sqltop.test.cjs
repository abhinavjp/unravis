const assert = require('node:assert/strict');
const test = require('node:test');
const { loadTypeScript } = require('./helpers/loadTs.cjs');

const m = loadTypeScript('src/lib/blackboxSqlTop.ts');
const row = (extra) => ({ rank: 1, qHash: '0x0123456789ABCDEF', cpuUs: 10, elapsedUs: 20, reads: 1, execs: 1, plans: [], planSeen: false, ...extra });
const read = (r) => m.readSqlTop({ topStatementsState: 'rows', topStatements: [r] });

test('BL-1175: longest run and procedure names are read; an unnamed object keeps its numbers, and none is invented', () => {
  const r = read(row({ longestUs: 5000, longestInRange: true, objects: [{ databaseId: 5, objectId: 9, name: 'dbo.Pay' }, { databaseId: 5, objectId: 10 }], objectsMore: 2 })).topStatements[0];
  assert.equal(r.longestUs, 5000);
  assert.equal(r.longestInRange, true);
  assert.deepEqual(r.objects, ['dbo.Pay', 'object 10 in database 5']);
  assert.equal(r.objectsMore, 2);
  const none = read(row({})).topStatements[0];
  assert.equal('longestUs' in none, false);
  assert.equal('objects' in none, false);
});

test('BL-1175: a range read in parts keeps the longest run of any part', () => {
  const joined = m.joinSqlTop(read(row({ longestUs: 100, longestInRange: true })), read(row({ longestUs: 900 }))).topStatements[0];
  assert.equal(joined.longestUs, 900);
  assert.equal(joined.longestInRange, false);
});
