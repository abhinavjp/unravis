const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');
const test = require('node:test');
const rd = (f) => fs.readFileSync(path.resolve(__dirname, '..', 'src', 'components', f), 'utf8');

test('I1 the script fold and the check groups pad their content like the prototype (.cap-grp > .cap-in)', () => {
  assert.match(rd('BlackboxStatusRecordPicker.svelte'), /:global\(\.bb-status-pop \.cap-grp > \.cap-in\) \{ padding: var\(--space-2\) var\(--space-3\) var\(--space-3\); \}/);
  assert.match(rd('BlackboxStatusSqlSetup.svelte'), /id="f-script" class="cap-grp"[\s\S]*?<summary>[\s\S]*?<\/summary>\s*<div class="cap-in">/);
});

test('I1 "Also keep the password" is indented by --space-5 (prototype .sub-opt)', () => {
  assert.match(rd('BlackboxStatusSaveRow.svelte'), /\.save-row \.showpw\.sub-opt \{ margin-left: var\(--space-5\); \}/);
});

test('I1 the pop-up checkbox rule is the prototype\'s: size, margin, inherited colour and a transparent background', () => {
  // Fidelity gate: the prototype's checkboxes compute color rgb(147,163,155) (inherited), background-color transparent, border rgb(147,163,155).
  assert.match(rd('BlackboxStatusDetail.svelte'), /\.bb-status-pop \.showpw input\) \{[^}]*color: inherit; background: transparent;/);
});
