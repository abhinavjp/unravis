const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');
const test = require('node:test');

const read = (file) => fs.readFileSync(path.resolve(__dirname, '..', file), 'utf8').replace(/\r\n/g, '\n');

test('BL-1195: the Place pop-up asks the server about the unsaved SQL picks and passes its sentence down', () => {
  const pick = read('src/components/blackboxWizard/WizardPick.svelte');
  assert.ok(pick.includes('blackboxApi.sqlLoadWarning('));
  assert.ok(pick.includes("loadWarning = answer.loadWarning ?? '';"));
  assert.ok(read('src/components/blackboxChecks/RecordPicker.svelte').includes('{extra} {loadWarning} />'));
});

test('BL-1195: the sentence sits under a ticked Heaviest queries row, unchanged', () => {
  assert.ok(read('src/components/blackboxChecks/CheckPicker.svelte')
    .includes("{#if item.id === 'qhash' && on(item) && loadWarning}<p class=\"held\" data-load-warning>{loadWarning}</p>{/if}"));
});
