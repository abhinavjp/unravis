// FID-22: the picker's draft (ticks, the master tick's mixed state, adding a path, duplicates, the validation messages, unsaved changes,
// and the WHOLE choice a save sends).
const assert = require('node:assert/strict');
const test = require('node:test');
const { loadTypeScript } = require('./helpers/loadTs.cjs');

const L = loadTypeScript('src/lib/blackboxDisks.ts');
const { DISKS } = loadTypeScript('src/lib/copy/blackboxDisksCopy.ts');

const GB = 1e9;
const drive = (letter, over = {}) => ({ letter, label: '', type: 'fixed', system: letter === 'C', freeBytes: 300 * GB, totalBytes: 500 * GB, pickable: true, ...over });
const drives = [drive('C'), drive('D', { recording: true }), drive('E'), drive('F', { type: 'removable', pickable: false, freeBytes: null, totalBytes: null, note: 'Not read: a USB stick, network drive or optical drive can disappear or hang, and the recorder never waits for one.' })];
const REC = 'D';
const old = L.draftOf({ mode: 'recording', letters: [], shares: [] }, REC);

test('FID-22 an old file (nothing saved) reads as the recording drive only', () => {
  assert.deepEqual(old, { all: false, letters: [], shares: [] });
  assert.equal(L.shortOf(old, drives, REC), 'D: only');
  assert.equal(L.isOn(old, REC, 'D'), true);
  assert.equal(L.isOn(old, REC, 'C'), false);
});

test('FID-22 ticking a drive: the recording drive stays on, a removable drive is never ticked', () => {
  const withC = L.tickDrive(old, drives, REC, 'C', true);
  assert.deepEqual(withC.letters, ['C']);
  assert.equal(L.shortOf(withC, drives, REC), 'C:, D:');
  assert.equal(L.countPlaces(withC, drives, REC), 2);
  const noD = L.tickDrive(withC, drives, REC, 'D', false);
  assert.equal(L.isOn(noD, REC, 'D'), true, 'D: is locked on');
  assert.equal(L.tickDrive(old, drives, REC, 'F', true).letters.includes('F'), false, 'F: is not a fixed drive');
  assert.deepEqual(L.fixedDrives(drives).map((d) => d.letter), ['C', 'D', 'E']);
});

test('FID-22 the master tick: mixed while some drives are ticked, checked when every fixed drive is on', () => {
  assert.deepEqual(L.masterState(old, drives, REC), { state: 'some', on: 1, total: 3 });
  const two = L.tickDrive(old, drives, REC, 'C', true);
  assert.deepEqual(L.masterState(two, drives, REC), { state: 'some', on: 2, total: 3 });
  const every = L.tickDrive(two, drives, REC, 'E', true);
  assert.equal(every.all, true, 'every drive ticked reads as All drives (including ones added later)');
  assert.deepEqual(L.masterState(every, drives, REC), { state: 'all', on: 3, total: 3 });
  assert.equal(L.shortOf(every, drives, REC), 'All drives (3)');
  const back = L.tickDrive(every, drives, REC, 'E', false);
  assert.deepEqual(back, { all: false, letters: ['C'], shares: [] });
  assert.deepEqual(L.tickAll(old, true), { all: true, letters: [], shares: [] });
  assert.deepEqual(L.tickAll(every, false), { all: false, letters: [], shares: [] });
  // No recording drive on a lettered drive: nothing is locked and the master can be empty.
  assert.equal(L.masterState({ all: false, letters: [], shares: [] }, drives, '').state, 'none');
});

test('FID-22 adding a path: one spelling, in the list, counted; a duplicate or a whole listed drive is refused', () => {
  const ctx = (draft) => (raw, test) => L.checkAgainstDraft(raw, draft, drives, REC, test);
  const added = L.addShare(old, '  \\\\FileServer\\\\backups\\ ');
  assert.deepEqual(added.shares, ['\\\\FileServer\\backups']);
  assert.equal(L.countPlaces(added, drives, REC), 2);
  assert.equal(L.shortOf(added, drives, REC), '2 drives and paths watched (D: only + 1 path)');
  assert.equal(L.normalisePath('e:\\Archive\\.\\x\\..\\').path, 'E:\\Archive');
  assert.equal(L.normalisePath('E:').path, 'E:\\');
  assert.equal(ctx(added)('\\\\fileserver\\BACKUPS'), DISKS.pathTwice, 'case is ignored');
  assert.equal(ctx(added)('\\\\fileserver\\BACKUPS', true), '', 'Test may check a path already in the list');
  assert.equal(ctx(old)('D:\\'), DISKS.driveTwice, 'the recording drive is already watched');
  assert.equal(ctx(old)('E:\\'), DISKS.driveTwice + DISKS.tickIt, 'a fixed drive that is not ticked says to tick it');
  assert.equal(ctx(old)('F:\\'), '', 'a USB stick can be watched on purpose by its path');
  assert.equal(L.removeShare(added, 0).shares.length, 0);
  const full = { all: false, letters: [], shares: Array.from({ length: 15 }, (_, i) => '\\\\s\\share' + i) };
  assert.equal(ctx(full)('\\\\server\\one'), DISKS.over16);
});

test('FID-22 the validation messages are the prototype\'s and the server\'s', () => {
  const check = (raw) => L.checkAgainstDraft(raw, old, drives, REC);
  assert.equal(check(''), 'Type a path, such as \\\\fileserver\\backups.');
  assert.equal(check('rm -rf x'), 'That looks like a script, not a path.');
  assert.equal(check('x'.repeat(261)), 'A path can have up to 260 characters.');
  assert.equal(check('//fileserver/backups'), 'Use backslashes (\\), not slashes (/). For example \\\\fileserver\\backups.');
  const full = 'Use a full path such as \\\\fileserver\\backups or D:\\Archive. ';
  assert.equal(check('\\fileserver\\backups'), full + 'Yours starts with one backslash. A server name starts with two.');
  assert.equal(check('..\\x'), full + 'Yours is a relative path, so it does not say which drive or server it is on.');
  assert.equal(check('banana'), full + 'Yours has no drive letter or server name.');
  assert.equal(check('E:Archive'), full + 'Yours needs a backslash right after the drive letter.');
  assert.equal(check('\\\\\\x'), full + 'Yours has no server name after the two backslashes.');
  assert.equal(check('\\\\file server\\backups'), full + 'A server name cannot have spaces.');
  assert.equal(check('\\\\fileserver'), full + 'Yours has a server name but no share name. Add one, such as \\\\fileserver\\backups.');
  assert.equal(check('\\\\fileserver\\back*ups'), 'A path cannot contain any of these characters: * ? " < > | : Remove them and try again.');
  assert.equal(check('\\\\fileserver\\backups\\..\\..'), 'That path goes above its share. Check the .. parts.');
  assert.equal(check('E:\\Archive'), '');
  assert.equal(check('\\\\fileserver\\backups'), '');
});

test('FID-22 unsaved changes: the list changing, or text typed and not added, but not a draft that matches what is saved', () => {
  assert.equal(L.listChanged(old, old), false);
  assert.equal(L.hasUnsaved(old, old, ''), false);
  assert.equal(L.hasUnsaved(old, old, '  '), false);
  assert.equal(L.hasUnsaved(old, old, '\\\\fileserver\\backups'), true, 'typed and not added counts for the leave prompt');
  assert.equal(L.typedProblem('\\\\fileserver\\backups'), 'You typed a path but did not add it. Press Add to list, or clear the box.');
  assert.equal(L.typedProblem(''), '');
  const ticked = L.tickDrive(old, drives, REC, 'C', true);
  assert.equal(L.listChanged(ticked, old), true);
  assert.equal(L.listChanged(L.tickDrive(ticked, drives, REC, 'C', false), old), false, 'ticking and unticking is no change');
  assert.equal(L.listChanged(L.addShare(old, '\\\\a\\b'), old), true);
  assert.equal(L.listChanged(L.addShare(old, '\\\\A\\B'), L.addShare(old, '\\\\a\\b')), false, 'case is ignored');
  // A saved "selected" that lists the recording drive reads the same as one that leaves it out.
  assert.equal(L.listChanged(L.draftOf({ mode: 'selected', letters: ['D', 'E'], shares: [] }, REC), L.draftOf({ mode: 'selected', letters: ['e'], shares: [] }, REC)), false);
});

test('FID-22 a save sends the WHOLE choice: mode, letters and every share', () => {
  assert.deepEqual(L.choiceOf(old), { mode: 'recording', letters: [], shares: [] });
  const picked = L.addShare(L.tickDrive(old, drives, REC, 'E', true), '\\\\fileserver\\backups');
  assert.deepEqual(L.choiceOf(picked), { mode: 'selected', letters: ['E'], shares: ['\\\\fileserver\\backups'] });
  const all = L.addShare(L.tickAll(old, true), 'E:\\Archive');
  assert.deepEqual(L.choiceOf(all), { mode: 'all', letters: [], shares: ['E:\\Archive'] });
  // Paths only: the mode stays "recording" and the path list goes with it.
  assert.deepEqual(L.choiceOf(L.addShare(old, '\\\\a\\b')), { mode: 'recording', letters: [], shares: ['\\\\a\\b'] });
  // Removing a drive and a path sends what is left, not a difference.
  const less = L.removeShare(picked, 0);
  assert.deepEqual(L.choiceOf(L.tickDrive(less, drives, REC, 'E', false)), { mode: 'recording', letters: [], shares: [] });
});

test('FID-22 a refused save: the first problem goes under the box and each bad path is marked', () => {
  const failure = L.saveFailure({ reason: 'bad-disks', what: 'That looks like a script, not a path.', problems: [
    { field: 'shares', index: 1, value: 'rm -rf x', message: 'That looks like a script, not a path.' },
    { field: 'shares', index: 3, value: '//x', message: 'Use backslashes (\\), not slashes (/). For example \\\\fileserver\\backups.' }
  ] });
  assert.equal(failure.text, 'That looks like a script, not a path.');
  assert.deepEqual(failure.indexes, [1, 3]);
  assert.equal(failure.tooOld, false);
  assert.equal(L.saveFailure({ reason: 'busy-here', error: 'x' }).text, DISKS.busy);
  assert.equal(L.saveFailure({}).text, DISKS.failed);
});

test('FID-22 the rows of the picker: saved paths read from the recorder, new ones from Test or "Not checked yet"', () => {
  const saved = L.addShare(old, '\\\\fileserver\\backups');
  const ctx = { recording: REC, now: Date.parse('2026-12-06T10:04:00Z') };
  const waiting = L.placeOf({ path: '\\\\fileserver\\backups', type: 'share', state: 'waiting', freePercent: 43.9, freeBytes: 1580 * GB, totalBytes: 3600 * GB, lastGoodAt: '2026-12-06T10:00:00Z' }, ctx);
  const row = L.pathRow('\\\\fileserver\\backups', waiting, undefined, saved, ctx);
  assert.equal(row.tone, 'idle');
  assert.equal(row.tag, 'Still waiting');
  assert.equal(row.line, 'Still waiting for this share. Last read 44% free (1.6 TB of 3.6 TB), 4 min ago.');
  assert.equal(row.act, 'Nothing to do. Recording is not affected. This row updates by itself when the share answers.');
  assert.equal(row.isNew, false);
  const fresh = L.pathRow('\\\\new\\share', undefined, undefined, saved, ctx);
  assert.equal(fresh.tag, 'Not checked yet');
  assert.equal(fresh.isNew, true);
  const tested = L.pathRow('\\\\new\\share', undefined, { path: '\\\\new\\share', type: 'share', state: 'ok', freePercent: 43.9, freeBytes: 1580 * GB, totalBytes: 3600 * GB }, saved, ctx);
  assert.equal(tested.line, '1.6 TB free of 3.6 TB (44%)');
  assert.equal(tested.tone, 'good');
  const gone = L.pathRow('\\\\old\\share', L.placeOf({ path: '\\\\old\\share', type: 'share', state: 'unreachable', reason: 'notFound' }, ctx), undefined, L.addShare(old, '\\\\old\\share'), ctx);
  assert.equal(gone.tone, 'warn');
  assert.equal(gone.line, 'Windows says: not found. It is kept and tried again every minute.');
  // A saved share the recorder has not read yet is waiting, never an error and never "Not checked yet".
  const first = L.pathRow('\\\\fileserver\\backups', undefined, undefined, saved, ctx);
  assert.equal(first.tone, 'idle');
  assert.equal(first.word, 'Still waiting');
});
