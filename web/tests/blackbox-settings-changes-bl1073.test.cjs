const test = require('node:test');
const assert = require('node:assert');
const fs = require('node:fs');
const path = require('node:path');
const read = (f) => fs.readFileSync(path.join(__dirname, '..', 'src', f), 'utf8');

test('BL-1073: query text is confirmed only by the second, explicit button', () => {
  const s = read('components/BlackboxSettingsChanges.svelte');
  assert.equal(s.match(/undo\(true\)/g).length, 1);
  assert.match(s, /data-act="changes-text-yes".*undo\(true\)/);
  assert.match(s, /reason === 'confirm-query-text'\) step = 'text'/);
});

test('BL-1073: the tab is offered only where this PC can be changed', () => {
  assert.match(read('components/BlackboxStatusDialog.svelte'), /<Tabs enabled=\{canDoctor\}/);
});
