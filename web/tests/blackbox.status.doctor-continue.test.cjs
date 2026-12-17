const assert = require('node:assert/strict');
const test = require('node:test');
const fs = require('node:fs');
const path = require('node:path');

// BBDOC-16: the check opened from the overview's "Find out why" while SQL Server needs the person continues with SQL Server.
const src = fs.readFileSync(path.join(__dirname, '../src/components/BlackboxStatusDialog.svelte'), 'utf8');

test('Find out why remembers whether SQL Server needed the person when the check opened', () => {
  assert.match(src, /sqlAtEntry = cards\.some\(\(c\) => c\.id === 'sql' && needsYou\(c\)\); navigate\(doctorScreen\('doctor-why'\)\)/);
  assert.match(src, /fromOverviewSql = \$derived\(screen\?\.key === 'doctor-why' && sqlAtEntry\)/);
});

test('the check gets from=sql and Continue replaces it with the SQL Server screen', () => {
  assert.match(src, /from=\{screen\.id === 'sql' \|\| fromOverviewSql \? 'sql' : 'status'\}/);
  assert.match(src, /onContinue=\{\(\) => maybeLeave\(fromOverviewSql \? toSql : back\)\}/);
  assert.match(src, /nav = \[\.\.\.nav\.slice\(0, -1\), screenFor\('sql'\)\]/);
});
