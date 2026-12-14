const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');
const test = require('node:test');

const src = fs.readFileSync(path.join(__dirname, '..', 'src', 'components', 'BlackboxStatusOverview.svelte'), 'utf8');

function phoneBlock() {
  const start = src.indexOf('@media (max-width: 600px)');
  assert.ok(start >= 0, 'phone media block exists');
  const open = src.indexOf('{', start);
  let depth = 0;
  for (let i = open; i < src.length; i++) {
    if (src[i] === '{') depth++;
    else if (src[i] === '}' && --depth === 0) return src.slice(open, i + 1);
  }
  throw new Error('phone media block is not closed');
}

test('an empty headline .cc-note stays a flex item like the prototype (no :empty rule), so the phone button is 8 px narrower (prototype :479, :502)', () => {
  assert.ok(!src.includes('.cc-note:empty'));
  assert.ok(phoneBlock().includes('.cc-note { position: static; display: block; width: auto;'));
});

test('form selects keep their content width (prototype has no min-width:0 for .fld select)', () => {
  const d = fs.readFileSync(path.join(__dirname, '..', 'src', 'components', 'BlackboxStatusDetail.svelte'), 'utf8');
  assert.match(d, /\.bb-status-pop \.fld select\) \{ max-width: 100%; min-width: auto; \}/);
});

test('a .cc-note with text still shows as before', () => {
  assert.match(src, /\n  \.cc-note \{ position: absolute;/);
  assert.ok(phoneBlock().includes('.cc-note { position: static; display: block;'));
});
