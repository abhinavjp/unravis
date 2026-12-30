const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');
const test = require('node:test');

const read = (file) => fs.readFileSync(path.resolve(__dirname, '..', file), 'utf8').replace(/\r\n/g, '\n');
const proto = () => read('prototype/blackbox-status-charts-PROTOTYPE.html');

test('BL-1201: a phone card grows with its text, in the app and the prototype', () => {
  for (const source of [proto(), read('src/components/BlackboxStatusOverview.svelte')]) {
    assert.ok(source.includes('.card { min-height: 160px; height: 100%;'));
    assert.ok(!source.includes('.card { height: 160px;'));
  }
});

test('BL-1198: the prototype asks for the password of a Redis on another computer, in the words the app uses', () => {
  const words = 'A Redis on another computer needs its password. Type it.';
  assert.ok(read('src/lib/copy/blackboxConnectionCopy.ts').includes(words));
  assert.ok(proto().includes("['r-pw', farNoPw, '" + words + "']"));
});

test('BL-1086: the View only badge says what it means on the list row and the dialog', () => {
  assert.ok(read('src/components/BlackboxStatusRow.svelte').includes('hint={T.viewOnlyHint}'));
  assert.ok(read('src/components/BlackboxStatusDialog.svelte').includes('hint={A.viewOnlyHint}'));
  assert.ok(read('src/components/BlackboxStatusChip.svelte').includes('title={hint}'));
});
