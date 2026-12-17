const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');
const test = require('node:test');
const ts = require('typescript');
const { compile } = require('svelte/compiler');
const { render } = require('svelte/server');
const { createRawSnippet } = require('svelte');

// The brand Button rendered by Svelte itself (server render, no DOM) from its source under web/src: a class a caller passes is
// added to the base class u-button. Before WO28-F01 the rest spread came after class="u-button" and replaced it, so the button
// lost its padding, radius, disabled look and focus ring.

function loadButton() {
  const file = path.join(__dirname, '..', 'src/brand/components/Button.svelte');
  const compiled = compile(fs.readFileSync(file, 'utf8'), { filename: 'Button.svelte', generate: 'server' });
  const js = ts.transpileModule(compiled.js.code, { compilerOptions: { module: ts.ModuleKind.CommonJS, target: ts.ScriptTarget.ES2022, esModuleInterop: true } }).outputText;
  const held = { exports: {} };
  new Function('require', 'module', 'exports', js)(require, held, held.exports);
  return held.exports.default;
}

const children = createRawSnippet(() => ({ render: () => '<span>Go</span>' }));
const classes = (body) => body.match(/<button[^>]*\bclass="([^"]*)"/)[1].split(/\s+/);

test('a caller class is added to u-button and the kind class, not put in their place', () => {
  const list = classes(render(loadButton(), { props: { kind: 'primary', class: 'extra', children } }).body);
  assert.ok(list.includes('u-button'), list.join(' '));
  assert.ok(list.includes('extra'), list.join(' '));
  assert.ok(list.includes('primary'), list.join(' '));
});

test('without a caller class the button keeps u-button, its kind and type="button"', () => {
  const body = render(loadButton(), { props: { children } }).body;
  const list = classes(body);
  assert.ok(list.includes('u-button') && list.includes('secondary'), list.join(' '));
  assert.ok(!list.includes('undefined'), list.join(' '));
  assert.match(body, /<button type="button"/);
});

test('other attributes still reach the button', () => {
  const body = render(loadButton(), { props: { kind: 'danger', disabled: true, 'aria-describedby': 'why', children } }).body;
  assert.match(body, /\bdisabled\b/);
  assert.match(body, /aria-describedby="why"/);
  assert.ok(classes(body).includes('danger'));
});
