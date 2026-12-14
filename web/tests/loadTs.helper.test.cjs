const test = require('node:test');
const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');
const { loadTypeScript } = require('./helpers/loadTs.cjs');

// web/, the folder loadTypeScript resolves its paths from.
const root = path.resolve(__dirname, '..');

// Writes the given TypeScript files into a fresh folder under web/node_modules (ignored by git and
// on the same drive as web/, so a relative path to it always exists, on Windows too) and returns a
// path to each, relative to web/ as loadTypeScript takes it.
function scratch(t, files) {
  // A process killed outright skips t.after and can leave a small .unravis-loadts-* folder here; the next npm ci removes it.
  const dir = fs.mkdtempSync(path.join(root, 'node_modules', '.unravis-loadts-'));
  t.after(() => fs.rmSync(dir, { recursive: true, force: true }));
  for (const [name, text] of Object.entries(files)) fs.writeFileSync(path.join(dir, name), text);
  return (name) => path.relative(root, path.join(dir, name));
}

test('a file whose top level throws is not cached half-built: the next load runs it again', (t) => {
  const key = '__loadTsBoom' + process.pid;
  t.after(() => { delete globalThis[key]; });
  const rel = scratch(t, { 'boom.ts': `const g = globalThis as any;\ng.${key} = (g.${key} || 0) + 1;\nif (g.${key} === 1) throw new Error('first load fails');\nexport const ready = true;\n` });
  assert.throws(() => loadTypeScript(rel('boom.ts')), /first load fails/);
  assert.equal(loadTypeScript(rel('boom.ts')).ready, true);
  assert.equal(globalThis[key], 2);
});

test('a throwing import drops both files from the cache, so the importer loads whole next time', (t) => {
  const key = '__loadTsChild' + process.pid;
  t.after(() => { delete globalThis[key]; });
  const rel = scratch(t, {
    'child.ts': `const g = globalThis as any;\ng.${key} = (g.${key} || 0) + 1;\nif (g.${key} === 1) throw new Error('child fails once');\nexport const value = 7;\n`,
    'parent.ts': `import { value } from './child';\nexport const doubled = value * 2;\n`
  });
  assert.throws(() => loadTypeScript(rel('parent.ts')), /child fails once/);
  assert.equal(loadTypeScript(rel('parent.ts')).doubled, 14);
});

test('a file that loads fine is still cached: the same exports object comes back', (t) => {
  const rel = scratch(t, { 'plain.ts': 'export const stamp = {};\n' });
  assert.equal(loadTypeScript(rel('plain.ts')), loadTypeScript(rel('plain.ts')));
});

test('an override does not land in the cache', (t) => {
  const rel = scratch(t, {
    'dep.ts': "export const who = 'real';\n",
    'user.ts': "import { who } from './dep';\nexport const seen = who;\n"
  });
  assert.equal(loadTypeScript(rel('user.ts'), { './dep': { who: 'stub' } }).seen, 'stub');
  assert.equal(loadTypeScript(rel('user.ts')).seen, 'real');
});

test('overrides reach only the named file: a file it imports gets the real module', (t) => {
  const rel = scratch(t, {
    'dep.ts': "export const who = 'real';\n",
    'mid.ts': "import { who } from './dep';\nexport const midSeen = who;\n",
    'user.ts': "import { who } from './dep';\nimport { midSeen } from './mid';\nexport const seen = who;\nexport const viaMid = midSeen;\n"
  });
  const loaded = loadTypeScript(rel('user.ts'), { './dep': { who: 'stub' } });
  assert.equal(loaded.seen, 'stub');
  assert.equal(loaded.viaMid, 'real');
});
