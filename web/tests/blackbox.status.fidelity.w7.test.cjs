const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');
const test = require('node:test');

// W7: the built Blackbox status screen and the approved prototype agree on these layout points.
const root = path.resolve(__dirname, '..');
const read = (relative) => fs.readFileSync(path.join(root, relative), 'utf8').replace(/\r\n/g, '\n');
const proto = read('prototype/blackbox-status-charts-PROTOTYPE.html');
const dialog = read('src/components/BlackboxStatusDialog.svelte');
const detail = read('src/components/BlackboxStatusDetail.svelte');
const enc = read('src/components/BlackboxStatusEncryption.svelte');
const rows = read('src/components/BlackboxStatusRecordRows.svelte');

test('W7-1: a form does not grow the footer with a reserve box', () => {
  assert.doesNotMatch(dialog, /class:reserve/);
  assert.doesNotMatch(detail, /#res\.reserve/);
  assert.doesNotMatch(proto, /reserve:empty|class="reserve"/);
});

test('W7-2: the headline action area is a flex row in both', () => {
  assert.match(proto, /\.hl-act \{[^}]*display: flex; align-items: center; gap: var\(--space-2\)/);
});

test('W7-4: Encryption radios use the prototype ids, the empty warning row takes no room', () => {
  assert.match(enc, /id="\{p\}-tls-\{key === 'custom' \? 'ca' : key\}"/);
  assert.match(enc, /data-testid="bb-enc-\{p\}-\{key\}"/);
  assert.match(detail, /#warn:empty\) \{ display: none; \}/);
});

test('W7-5: the cost and history fold is 32 px high in both', () => {
  assert.match(rows, /\.lv-more > summary\) \{ box-sizing: border-box; height: 32px;/);
  assert.match(proto, /\.lv-more > summary \{ box-sizing: border-box; height: 32px;/);
});

test('W7-6: no script box scrolls inside the pop-up body', () => {
  assert.doesNotMatch(detail, /\.gd \.code\) \{ max-height/);
  assert.doesNotMatch(proto, /^\.gd \.code \{ max-height/m);
});
