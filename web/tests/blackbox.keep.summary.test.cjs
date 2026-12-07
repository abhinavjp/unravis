// The Keep screens' summary line: "Custom. " only when the shown numbers match no preset; saved numbers stand in for invalid boxes.
const assert = require('node:assert/strict');
const test = require('node:test');
const { loadTypeScript } = require('./helpers/loadTs.cjs');
const { keepShownValues, keepMatch } = loadTypeScript('src/lib/blackboxKeep.ts');
const { KEEP: T } = loadTypeScript('src/lib/copy/blackboxDetailCopy.ts');

const days = { key: 'keepDays', min: 1, max: 365, whole: true };
const floor = { key: 'minFreePercent', min: 1, max: 50, whole: true };
const gb = { key: 'maxGB', min: 0.1, max: 10000, whole: false };
const DISK = [floor, gb, days];
const lead = (fields, disk, draft, saved) => keepMatch(T.presets, disk, keepShownValues(fields, draft, saved)) ? '' : T.customLead;

test('Files: typed 0 or an empty box shows the saved number, no Custom lead when it is a preset', () => {
  const saved = { keepDays: 7 };
  for (const text of ['0', '', 'abc', '400', '2.5']) {
    const shown = keepShownValues([days], { keepDays: text }, saved);
    assert.equal(shown.keepDays, '7');
    assert.equal(lead([days], false, { keepDays: text }, saved), '');
  }
  assert.equal(lead([days], false, { keepDays: '12' }, saved), T.customLead);
  assert.equal(T.fileSay(keepShownValues([days], { keepDays: '' }, saved).keepDays), 'Keeps 7 days of files.');
});

test('Disk space: 0/0/0 and empty boxes fall back to the saved numbers', () => {
  const saved = { minFreePercent: 10, maxGB: 2, keepDays: 7 };
  const zero = { minFreePercent: '0', maxGB: '0', keepDays: '0' };
  assert.deepEqual(keepShownValues(DISK, zero, saved), { minFreePercent: '10', maxGB: '2', keepDays: '7' });
  assert.equal(lead(DISK, true, zero, saved), '');
  assert.equal(lead(DISK, true, { minFreePercent: '', maxGB: '', keepDays: '' }, saved), '');
  assert.equal(lead(DISK, true, { ...zero, maxGB: '3' }, saved), T.customLead);
  const custom = { minFreePercent: '0', maxGB: '0', keepDays: '0' };
  assert.equal(lead(DISK, true, custom, { minFreePercent: 15, maxGB: 5, keepDays: 9 }), T.customLead);
});

test('the picked preset wins, otherwise the first that fits', () => {
  const shown = { minFreePercent: '10', maxGB: '2', keepDays: '7' };
  assert.equal(keepMatch(T.presets, true, shown, 'normal'), 'normal');
  assert.equal(keepMatch(T.presets, true, shown), 'normal');
});
