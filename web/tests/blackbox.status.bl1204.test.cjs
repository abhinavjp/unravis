const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');
const test = require('node:test');

const read = (file) => fs.readFileSync(path.resolve(__dirname, '..', file), 'utf8').replace(/\r\n/g, '\n');

test('BL-1204: the next step after a save says to check What to record', () => {
  for (const file of ['src/lib/copy/blackboxDetailCopy.ts', 'src/lib/copy/blackboxWholeCopy.ts']) {
    assert.ok(read(file).includes("nextChoose: 'Next: check What to record, below.'"), file);
  }
});

test('BL-1204: Escape on the other-server warning cancels it before anything else closes', () => {
  const dialog = read('src/components/BlackboxStatusDialog.svelte');
  const warn = dialog.indexOf("else if (status.warning && !status.busy) void answerWarning('warn-cancel');");
  assert.ok(warn > 0 && warn < dialog.indexOf('else if (status.note) closeNote();'));
});

test('BL-1204: Escape on the leave-form question keeps editing', () => {
  assert.ok(read('src/components/sourcewiz/ConfirmAsk.svelte').includes('oncancel={(e) => { e.preventDefault(); onKeep(); }}'));
});
