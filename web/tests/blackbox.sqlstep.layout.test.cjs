const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');
const test = require('node:test');
const { loadTypeScript } = require('./helpers/loadTs.cjs');

// BBFLOW-0: the SQL Server figures step showed "Standard: usual health figur..." cut off, with the three choices drawn over each other.
// The cause was one nowrap, overflow-hidden bar holding long labels. These source guards keep the fix: a short label with its own
// description line, text that wraps, and no ellipsis or fixed height on a choice. The browser check at 1280, 900 and 390 px wide
// is tools/e2e/specs/bb-sqlstep-layout.spec.ts.
const read = (p) => fs.readFileSync(path.join(__dirname, '..', p), 'utf8');
const { BBW_TEXT } = loadTypeScript('src/lib/copy/blackboxWizardCopy.ts');

const control = read('src/components/blackboxWizard/SegmentedControl.svelte');
const style = control.slice(control.indexOf('<style>'));
const rulesFor = (needle) => style.split('\n').filter((l) => l.includes(needle));

test('a choice never hides its text with an ellipsis or clips it to a fixed height', () => {
  assert.ok(!/text-overflow/.test(style), 'no text-overflow in the segmented control');
  assert.ok(!/line-clamp/.test(style), 'no line clamp in the segmented control');
  for (const line of style.split('\n').filter((l) => /\blabel\b|\.sub\b|\.name\b/.test(l))) {
    assert.ok(!/(^|[\s;{])(height|max-height)\s*:/.test(line), 'a fixed height on a choice: ' + line.trim());
  }
});

test('the described choices wrap their text and wrap onto new rows', () => {
  const described = rulesFor('.described label').join('\n');
  assert.ok(/white-space:\s*normal/.test(described), 'described choices let their text wrap');
  assert.ok(!/white-space:\s*nowrap/.test(described), 'described choices never go nowrap');
  const grid = rulesFor('.segments.described').join('\n');
  assert.ok(/display:\s*grid/.test(grid) && /auto-fit/.test(grid), 'the described choices sit on a wrapping grid');
  assert.ok(/overflow:\s*visible/.test(grid), 'the holder does not clip its choices');
});

test('the control gives each choice a separate description line and keeps its radio input', () => {
  assert.ok(/class="name"/.test(control) && /class="sub"/.test(control), 'a name span and a description span');
  assert.ok(/type="radio"/.test(control) && /bind:group/.test(control));
  // The radio's spoken name stays "Standard: Usual health figures" (two spans would otherwise read "Standard Usual ...").
  assert.ok(/aria-label=\{option\.hint \? option\.label \+ ': ' \+ option\.hint : undefined\}/.test(control), 'the radio keeps one name made of label, colon and description');
});

test('the SQL step passes a short name and a description for each starting point', () => {
  const step = read('src/components/blackboxWizard/StepSql.svelte');
  assert.ok(/hint:/.test(step), 'StepSql gives each option a hint');
  for (const id of ['Standard', 'Everything', 'Deep']) {
    const name = BBW_TEXT['sql.profile' + id + 'Name'];
    const hint = BBW_TEXT['sql.profile' + id + 'Hint'];
    assert.equal(name, id);
    assert.ok(name.length <= 12 && !name.includes(':'), 'a short label: ' + name);
    assert.ok(hint && hint.length > 10, 'a description line for ' + id);
    // The long wording the review step shows is unchanged and still says the same thing.
    assert.equal(BBW_TEXT['sql.profile' + id].toLowerCase(), (name + ': ' + hint).toLowerCase());
  }
});
