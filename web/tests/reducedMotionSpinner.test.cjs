const test = require('node:test');
const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');

const css = fs.readFileSync(path.join(__dirname, '../src/app.css'), 'utf8');

test('BL-AUD-029: with reduced motion the spinners still turn, and everything else stays still', () => {
  const block = css.slice(css.indexOf('@media (prefers-reduced-motion: reduce)'));
  const body = block.slice(0, block.indexOf('\n}'));
  assert.match(body, /\*, \*::before, \*::after \{[^}]*animation-iteration-count: 1 !important/);
  assert.match(body, /\.loading-pulse, \.spinner, \.spin \{[^}]*animation-duration: 3s !important;[^}]*animation-iteration-count: infinite !important/);
  // A hidden page still pauses them (BL-429).
  assert.match(css, /:root\[data-page-hidden\] \*[^{]*\{ animation-play-state: paused !important; \}/);
});
