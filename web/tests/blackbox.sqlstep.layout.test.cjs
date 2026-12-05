const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');
const test = require('node:test');

// BBFLOW-0: the SQL Server figures step showed "Standard: usual health figur..." cut off, with the three choices drawn over each other.
// The step now uses the shared starting point choice (BBCK-1). These source guards keep the fix: a short label with its own description line,
// text that wraps, and no ellipsis or fixed height on a choice. The browser check at 1280, 900 and 390 px wide is
// tools/e2e/specs/bb-sqlstep-layout.spec.ts.
const read = (p) => fs.readFileSync(path.join(__dirname, '..', p), 'utf8');

const control = read('src/components/blackboxChecks/StartingPoint.svelte');
const style = control.slice(control.indexOf('<style>'));

test('a starting point never hides its text with an ellipsis or clips it to a fixed height', () => {
  assert.ok(!/text-overflow/.test(style), 'no text-overflow in the starting point choice');
  assert.ok(!/line-clamp/.test(style), 'no line clamp in the starting point choice');
  for (const line of style.split('\n').filter((l) => /\.option\b|small\b/.test(l))) {
    assert.ok(!/(^|[\s;{])(height|max-height)\s*:/.test(line), 'a fixed height on a choice: ' + line.trim());
  }
});

test('the starting points wrap their text and sit on a wrapping grid', () => {
  assert.ok(/grid-template-columns:\s*repeat\(auto-fit/.test(style), 'the choices sit on a wrapping grid');
  assert.ok(/overflow-wrap:\s*anywhere/.test(style), 'the description wraps');
  assert.ok(!/white-space:\s*nowrap/.test(style), 'no choice goes nowrap');
});

test('each starting point is a real radio with its own label and description line', () => {
  assert.ok(/type="radio"/.test(control));
  assert.ok(/<b>\{option\.label\}<\/b>/.test(control) && /<small>\{option\.plain\}<\/small>/.test(control), 'a label and a description line');
});

test('the SQL step is the shared picker, not a step of its own', () => {
  assert.match(read('src/components/blackboxWizard/StepSql.svelte'), /<WizardPick bind:wizard area="sql"/);
});
