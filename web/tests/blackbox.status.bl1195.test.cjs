const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');
const test = require('node:test');

const read = (file) => fs.readFileSync(path.resolve(__dirname, '..', file), 'utf8').replace(/\r\n/g, '\n');

test('BL-1195, BL-1203: the record answer warning is kept on load and after a save', () => {
  const pane = read('src/components/BlackboxRecordPick.svelte');
  assert.ok(pane.includes("loadWarning = view.loadWarning ?? '';"));
  assert.ok(pane.includes("loadWarning = view?.loadWarning ?? '';"));
});

test('BL-1195, BL-1203: the server sentence sits under a ticked Heaviest queries row, unchanged', () => {
  assert.ok(read('src/components/BlackboxStatusRecordRows.svelte')
    .includes("{#if item.id === 'qhash' && on(item) && loadWarning}<p class=\"hint wz-extra\" data-load-warning>{loadWarning}</p>{/if}"));
});

test('BL-1195: the prototype shows the same sentence the server sends', () => {
  const words = /const SQLHeavyWarning = "([^"]+)"/.exec(read('../internal/blackbox/sqlload.go'))[1];
  assert.ok(read('prototype/blackbox-status-charts-PROTOTYPE.html').includes(words));
});
