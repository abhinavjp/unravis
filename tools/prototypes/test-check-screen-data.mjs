// Self-test of check-screen-data.mjs, including the case of drift strike D-2026-12-17-1: the status screen's check catalog
// (internal/blackbox/items/catalog.json) left out of builtGlobs must fail.
import assert from 'node:assert/strict';
import fs from 'node:fs';
import { execFileSync } from 'node:child_process';
import { test } from 'node:test';
import { checkScreen, goEmbeds, goImports, webDataImports } from './check-screen-data.mjs';

const M = 'example.com/app';
const tree = {
  'internal/server/blackbox_record.go': 'package server\n\nimport (\n\t"net/http"\n\t"example.com/app/internal/items"\n)\n',
  'internal/server/blackbox_x_test.go': 'package server\n\nimport "example.com/app/internal/testonly"\n',
  'internal/items/catalog.go': 'package items\n\nimport _ "embed"\n\n//go:embed catalog.json\nvar raw []byte\n',
  'internal/items/catalog.json': '{}',
  'internal/testonly/t.go': '//go:embed x.json\n',
  'internal/testonly/x.json': '{}',
  'web/src/lib/blackboxThing.ts': "import words from './words.json';\nimport { a } from './other';\n",
  'web/src/lib/words.json': '{}'
};
const deps = { files: Object.keys(tree), read: (p) => tree[p] ?? '', module: M };
const screen = (over = {}) => ({ slug: 's', builtGlobs: ['web/src/lib/blackbox*.ts', 'web/src/lib/words.json', 'internal/items/catalog.json'], serverGlobs: ['internal/server/blackbox*.go'], ...over });

test('parsers', () => {
  assert.deepEqual(goImports(tree['internal/server/blackbox_record.go'], M), ['internal/items']);
  assert.deepEqual(goImports('import x "example.com/app/a/b"\n', M), ['a/b']);
  assert.deepEqual(goEmbeds('//go:embed a.json all:ui\n//go:embed "b.txt"\n'), ['a.json', 'ui', 'b.txt']);
  assert.deepEqual(webDataImports('web/src/lib/x.ts', "import w from '../copy/w.json?raw';"), ['web/src/copy/w.json']);
  assert.deepEqual(webDataImports('web/src/lib/x.ts', "const a = await import('./a.json'); const b = require('./b.json');"), ['web/src/lib/a.json', 'web/src/lib/b.json']);
});

test('a complete entry passes', () => assert.deepEqual(checkScreen(screen(), deps), []));

test('an embedded file of an imported package outside builtGlobs fails (D-2026-12-17-1)', () => {
  const p = checkScreen(screen({ builtGlobs: ['web/src/lib/blackbox*.ts', 'web/src/lib/words.json'] }), deps);
  assert.equal(p.length, 1);
  assert.match(p[0], /internal\/items\/catalog\.json \(embedded by internal\/items\/catalog\.go\)/);
});

test('a web data import outside builtGlobs fails', () => {
  const p = checkScreen(screen({ builtGlobs: ['web/src/lib/blackbox*.ts', 'internal/items/catalog.json'] }), deps);
  assert.match(p.join('\n'), /web\/src\/lib\/words\.json \(imported by web\/src\/lib\/blackboxThing\.ts\)/);
});

test('test files and their imports do not count', () => assert.ok(!checkScreen(screen(), deps).some((p) => p.includes('testonly'))));

test('exemptions need a reason and must still be read', () => {
  const base = { builtGlobs: ['web/src/lib/blackbox*.ts', 'web/src/lib/words.json'] };
  assert.deepEqual(checkScreen(screen({ ...base, dataExempt: [{ path: 'internal/items/catalog.json', reason: 'never shown' }] }), deps), []);
  assert.match(checkScreen(screen({ ...base, dataExempt: [{ path: 'internal/items/catalog.json', reason: ' ' }] }), deps).join('\n'), /needs a path and a reason/);
  assert.match(checkScreen(screen({ ...base, dataExempt: [{ path: ' ', reason: 'r' }] }), deps).join('\n'), /needs a path and a reason/);
  assert.match(checkScreen(screen({ dataExempt: [{ path: 'gone.json', reason: 'r' }] }), deps).join('\n'), /no longer reads/);
});

test('a screen with built web files and no serverGlobs fails', () => {
  assert.match(checkScreen(screen({ serverGlobs: undefined }), deps).join('\n'), /no serverGlobs/);
});

test('the real registry: removing the check catalog from blackbox-status fails, as the strike needs', () => {
  const files = execFileSync('git', ['ls-files', '-z'], { windowsHide: true, maxBuffer: 64 * 1024 * 1024 }).toString().split('\0').filter(Boolean);
  const module = /^module\s+(\S+)/m.exec(fs.readFileSync('go.mod', 'utf8'))[1];
  const read = (p) => { try { return fs.readFileSync(p, 'utf8'); } catch { return ''; } };
  const s = JSON.parse(fs.readFileSync('docs/prototypes/registry.json', 'utf8')).screens.find((x) => x.slug === 'blackbox-status');
  assert.deepEqual(checkScreen(s, { files, read, module }), []);
  const p = checkScreen({ ...s, builtGlobs: s.builtGlobs.filter((g) => g !== 'internal/blackbox/items/catalog.json') }, { files, read, module });
  assert.ok(p.some((x) => x.includes('internal/blackbox/items/catalog.json')), p.join('\n'));
});
