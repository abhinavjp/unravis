const test = require('node:test');
const assert = require('node:assert');
const fs = require('node:fs');
const path = require('node:path');

const read = (p) => fs.readFileSync(path.join(__dirname, p), 'utf8');

test('BL-1381: the charts screen names every Redis error kind the same way as the CLI and MCP', () => {
  const go = read('../../internal/blackbox/figures/rediserrors.go').split('map[string]string{')[1].split(/\r?\n}\r?\n/)[0];
  const ts = read('../src/lib/blackboxSeries.ts');
  const kinds = [...go.matchAll(/"([A-Za-z]+)": "([^"]+)"/g)];
  assert.ok(kinds.length >= 24, 'the Go list was not read');
  for (const [, kind, name] of kinds) assert.ok(ts.includes(`errors_${kind}: '${name}'`), `errors_${kind} is not named "${name}"`);
});
