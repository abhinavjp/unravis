// BL-731: the Use in timeline dialog names the pulled Blackbox set, whose saved name holds the machine and the pull time.
const test = require('node:test');
const assert = require('node:assert');
const fs = require('node:fs');
const path = require('node:path');

test('the pulled Blackbox choice shows the saved set name', () => {
  const src = fs.readFileSync(path.join(__dirname, '..', 'src/components/servers/UseTimeline.svelte'), 'utf8');
  assert.match(src, /\{#if choice\.box\}<p [^>]*>\{choice\.box\.name\}<\/p>\{\/if\}/);
});
