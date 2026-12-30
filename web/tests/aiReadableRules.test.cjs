const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');
const test = require('node:test');
const ts = require('typescript');

// BL-1007 review LOW-3 and LOW-4.
const source = fs.readFileSync(path.join(__dirname, '..', 'src/lib/aiReadable.ts'), 'utf8');
const output = ts.transpileModule(source, { compilerOptions: { module: ts.ModuleKind.CommonJS, target: ts.ScriptTarget.ES2022 } }).outputText;
const module_ = { exports: {} };
new Function('require', 'module', 'exports', output)(require, module_, module_.exports);
const { plainName, sameNames } = module_.exports;

test('a name from outside cannot carry characters that draw nothing or reorder text', () => {
  for (const c of ['\u200b', '\u200d', '\u2060', '\ufeff', '\u061c', '\u2028', '\u0085', '\u3164', '\ufe0f', '\u202e', '\u{e0041}']) {
    assert.equal(plainName(`a${c}b`), 'a\ufffdb', `U+${c.codePointAt(0).toString(16)}`);
  }
  assert.equal(plainName('Orders é 中'), 'Orders é 中');
});

test('done is said only when the stored questions are the ones asked for, not just as many', () => {
  assert.equal(sameNames(['stats', 'analyze'], ['analyze', 'stats']), true);
  assert.equal(sameNames(['stats', 'slowest'], ['analyze', 'stats']), false);
  assert.equal(sameNames(undefined, []), true);
});
