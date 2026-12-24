// BL-1317: an @container rule that gives a grid its columns must not also change its column gap.
// Chromium can draw one state with the new columns and the old gap, so everything beside the first column jumps sideways (STORY-05: 12 px).
// Give the grid the wide column gap in its base rule instead: with one column it has no effect.
const test = require('node:test');
const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');

const SRC = path.join(__dirname, '..', 'src');

/** The text between the brace at `open` and its partner. */
function block(css, open) {
  let depth = 0;
  for (let i = open; i < css.length; i++) {
    if (css[i] === '{') depth++;
    else if (css[i] === '}' && --depth === 0) return css.slice(open + 1, i);
  }
  return css.slice(open + 1);
}

/** Grids whose columns and column gap both change inside an @container rule. */
function offenders(source) {
  // In a page only the <style> blocks count: a `/*` in the markup (accept="image/*") is not a comment.
  const styles = [...source.matchAll(/<style[^>]*>([\s\S]*?)<\/style>/g)].map((m) => m[1]);
  const css = (styles.length ? styles.join('\n') : source).replace(/\/\*[\s\S]*?\*\//g, '');
  const found = [];
  for (const at of css.matchAll(/@container[^{]*\{/g)) {
    const inner = block(css, at.index + at[0].length - 1);
    for (const [, selector, body] of inner.matchAll(/([^{}]+)\{([^{}]*)\}/g)) {
      const set = body.split(';').map((d) => d.split(':')[0].trim());
      if (set.includes('grid-template-columns') && set.some((p) => p === 'gap' || p === 'column-gap' || p === 'grid-gap')) found.push(selector.trim());
    }
  }
  return found;
}

test('the check finds a grid whose columns and column gap change together', () => {
  assert.deepEqual(offenders('.a { gap: 20px } @container (min-width: 1300px) { .a { grid-template-columns: 1fr 1fr; gap: 32px; } .b { gap: 4px } }'), ['.a']);
  assert.deepEqual(offenders('@container (min-width: 9px) { .a { grid-template-columns: 1fr 1fr; column-gap: 32px } }'), ['.a']);
  assert.deepEqual(offenders('.a { gap: 20px 32px } @container (min-width: 9px) { .a { grid-template-columns: 1fr 1fr; row-gap: 32px } }'), []);
  assert.deepEqual(offenders('<input accept="image/*"><style>@container (min-width: 9px) { .a { grid-template-columns: 1fr 1fr; gap: 32px } } /* end */</style>'), ['.a']);
});

test('no page changes its columns and its column gap in the same @container rule', () => {
  const files = fs.readdirSync(SRC, { recursive: true }).filter((f) => /\.(svelte|css)$/.test(f));
  assert.ok(files.length > 20, `only ${files.length} files read`);
  const bad = files.flatMap((f) => offenders(fs.readFileSync(path.join(SRC, f), 'utf8')).map((s) => `${f}: ${s}`));
  assert.deepEqual(bad, []);
});
