const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');
const test = require('node:test');

// H1: the wizard's dialog.pop-wide rules must not reach the status dialog (dialog.pop.bb-status-pop),
// or they beat the status disclosure rules (.cap-list, .fold summaries, ...).
const root = path.resolve(__dirname, '..');
const wiz = fs.readFileSync(path.join(root, 'src/components/blackboxWizard/WizardDialog.svelte'), 'utf8');
const style = wiz.slice(wiz.indexOf('<style>'));

test('H1-1: every :global(dialog.pop ...) rule in the wizard excludes .bb-status-pop', () => {
  const globals = style.split('\n').filter((l) => /:global\(dialog\.pop/.test(l));
  assert.ok(globals.length >= 6, 'wizard global rules found');
  for (const line of globals) assert.match(line, /:global\(dialog\.pop(\.pop)?:where\(:not\(\.bb-status-pop\)\)/, line);
});

test('H1-2: the summary rule keeps the wizard values and the status dialog is not matched', () => {
  assert.match(style, /dialog\.pop\.pop:where\(:not\(\.bb-status-pop\)\) details > summary\) \{ gap: 0; min-height: 24px; color: var\(--text\); font-size: var\(--fs-3\); font-weight: 500; \}/);
  assert.doesNotMatch(style, /:global\(dialog\.pop\.pop details/);
  const dialog = fs.readFileSync(path.join(root, 'src/components/BlackboxStatusDialog.svelte'), 'utf8');
  assert.match(dialog, /<dialog class="pop bb-status-pop"/);
});
