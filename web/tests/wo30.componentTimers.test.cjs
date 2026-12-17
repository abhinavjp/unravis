const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');
const test = require('node:test');

// WO-30 review: two small lifetime gaps in components, checked in their source (they have no logic outside the component to call).
const read = (file) => fs.readFileSync(path.join(__dirname, '..', 'src/components', file), 'utf8');

test('CommandBlock keeps one reset timer: a second press restarts it and leaving the page clears it', () => {
  const src = read('servers/CommandBlock.svelte');
  const copy = src.slice(src.indexOf('async function copy()'), src.indexOf('</script>'));
  assert.match(copy, /clearTimeout\(reset\);\s*reset = setTimeout\(/, 'an earlier timer is cleared before a new one starts');
  assert.match(src, /\$effect\(\(\) => \(\) => clearTimeout\(reset\)\)/, 'the timer is cleared when the block goes away');
});

test('CatalogGate does not write a read it has let go of over the newer one', () => {
  const src = read('blackboxChecks/CatalogGate.svelte');
  const then = src.slice(src.indexOf('loadItemsOnce(abort.signal).then('), src.indexOf('return () => abort.abort();'));
  assert.ok(then.indexOf('if (abort.signal.aborted) return;') >= 0 && then.indexOf('if (abort.signal.aborted) return;') < then.indexOf('catalog = r.catalog'),
    'the aborted check comes before any write');
});
