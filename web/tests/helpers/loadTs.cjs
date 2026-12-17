// Shared helper for the node --test suites: transpile a TypeScript file under web/ and load it
// as CommonJS. A './x' import inside a loaded file resolves to the x.ts file next to it, or to
// the x.svelte.ts store when only that exists. Loaded modules are cached by file name; a file
// whose top level throws is dropped from the cache again, so the next load runs it afresh and
// throws again rather than handing back a half-built module (as Node's own require does).
const fs = require('node:fs');
const path = require('node:path');
const { createRequire } = require('node:module');
const ts = require('typescript');

// web/ is two levels up from web/tests/helpers/.
const root = path.resolve(__dirname, '..', '..');
const cache = new Map();

// overrides: { './api': {...} } hands the loaded file that object for that import instead of the real module (and skips the cache).
// Only the named file sees the overrides: the files it imports are loaded (and cached) as usual, so
// an overridden module that one of them imports in turn is the real one there.
function loadTypeScript(relativePath, overrides) {
  const filename = path.join(root, relativePath);
  if (!overrides && cache.has(filename)) return cache.get(filename).exports;
  const source = fs.readFileSync(filename, 'utf8');
  const output = ts.transpileModule(source, { compilerOptions: { module: ts.ModuleKind.CommonJS, target: ts.ScriptTarget.ES2022, esModuleInterop: true } }).outputText;
  const module = { exports: {} };
  if (!overrides) cache.set(filename, module);
  const nodeRequire = createRequire(filename);
  const load = (request) => {
    if (overrides && Object.prototype.hasOwnProperty.call(overrides, request)) return overrides[request];
    if (/^\.\.?\//.test(request)) {
      const plain = path.join(path.dirname(filename), request + '.ts');
      const store = path.join(path.dirname(filename), request + '.svelte.ts');
      if (fs.existsSync(plain)) return loadTypeScript(path.relative(root, plain));
      if (fs.existsSync(store)) return loadTypeScript(path.relative(root, store));
    }
    return nodeRequire(request);
  };
  try {
    new Function('require', 'module', 'exports', '$state', output)(load, module, module.exports, (value) => value);
  } catch (error) {
    if (cache.get(filename) === module) cache.delete(filename);
    throw error;
  }
  return module.exports;
}

module.exports = { loadTypeScript };
