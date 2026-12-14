const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');
const test = require('node:test');

// WO-30 review: a small lifetime gap in a component, checked in its source (it has no logic outside the component to call).
const read = (file) => fs.readFileSync(path.join(__dirname, '..', 'src/components', file), 'utf8');

test('CommandBlock keeps one reset timer: a second press restarts it and leaving the page clears it', () => {
  const src = read('servers/CommandBlock.svelte');
  const copy = src.slice(src.indexOf('async function copy()'), src.indexOf('</script>'));
  assert.match(copy, /clearTimeout\(reset\);\s*reset = setTimeout\(/, 'an earlier timer is cleared before a new one starts');
  assert.match(src, /\$effect\(\(\) => \(\) => clearTimeout\(reset\)\)/, 'the timer is cleared when the block goes away');
});
