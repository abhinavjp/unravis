const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');
const test = require('node:test');
const { loadTypeScript } = require('./helpers/loadTs.cjs');

// BL-1178: "Logs and settings files" in Server details, from the paths the facts route already answers.
const s = loadTypeScript('src/lib/serverDetails.ts');
const { SD_TEXT: T } = loadTypeScript('src/lib/copy/serverDetailsCopy.ts');
const read = (p) => fs.readFileSync(path.join(__dirname, '..', p), 'utf8').replace(/\r\n/g, '\n');

const paths = [
  { name: 'C:\\Windows\\System32\\LogFiles\\HTTPERR', title: 'Web server error log', logFolder: true, exists: true, folder: true, bytes: 0, modified: '2026-12-25T14:21:00Z' },
  { name: 'C:\\inetpub\\logs\\FailedReqLogFiles', title: 'Failed web request traces', logFolder: true, exists: false, folder: false, bytes: 0 },
  { name: 'C:\\Windows\\System32\\inetsrv\\config\\applicationHost.config', title: 'Web server settings', exists: true, folder: false, bytes: 62464, modified: '2026-12-12T09:40:00Z' },
  { name: 'C:\\Program Files\\Memurai\\memurai.conf', title: 'Memurai settings', exists: false, folder: false, bytes: 0, problem: 'link' },
  { name: 'C:\\ProgramData\\Salt Project\\Salt\\conf\\minion', title: 'Salt agent settings', exists: false, folder: false, bytes: 0, problem: 'unreadable' },
  { name: 'added path 1', added: true, exists: true, folder: false, bytes: 50541363, modified: '2026-12-25T14:58:00Z' }
];

test('BL-1178 found, could not be read and not found are three groups in the recorder order, with the counts in one line', () => {
  const m = s.pathsModel(paths);
  assert.equal(m.recorded, true);
  assert.equal(m.summary, '3 found, 2 could not be read, 1 not found');
  assert.deepEqual(m.found.map((p) => p.title), ['Web server error log', 'Web server settings', 'Extra path 1']);
  assert.deepEqual(m.unread.map((p) => [p.title, p.note]), [['Memurai settings', 'A link, not followed'], ['Salt agent settings', 'Could not be read']]);
  assert.deepEqual(m.missing.map((p) => p.title), ['Failed web request traces']);
  assert.equal(new Set([...m.found, ...m.unread, ...m.missing].map((p) => p.key)).size, paths.length);
});

test('BL-1178 a link or an unreadable path is never listed as not found', () => {
  const m = s.pathsModel(paths);
  assert.equal(m.missing.some((p) => /Memurai|Salt/.test(p.title)), false);
  assert.equal(m.unread.every((p) => p.modified === undefined), true);
});

test('BL-1178 an added path shows no path text; a log folder says which file to open; the tooltip says file or folder', () => {
  const m = s.pathsModel(paths);
  const added = m.found[2], log = m.found[0], file = m.found[1];
  assert.deepEqual([added.path, added.hint, added.tip], ['', 'Path kept private.', 'File, 48.2 MB. Added in the settings.']);
  assert.deepEqual([log.hint, log.tip, log.modified], ['On the server, open the newest file.', 'Folder', '2026-12-25T14:21:00Z']);
  assert.deepEqual([file.hint, file.tip], ['', 'File, 61 KB']);
  assert.equal(m.missing[0].hint, '', 'a folder that is not there has no file to open');
  // An older server that does not mark an added path: its name still says so.
  assert.equal(s.pathsModel([{ name: 'added path 7', exists: true, folder: false, bytes: 1 }]).found[0].title, 'Extra path 7');
});

test('BL-1178 no paths reading says not recorded, never an empty list', () => {
  for (const none of [undefined, null]) {
    const m = s.pathsModel(none);
    assert.equal(m.recorded, false);
    assert.equal(m.summary, '');
  }
  assert.equal(s.pathsModel([]).recorded, true);
  assert.equal(T.notRead, 'Not read');
  assert.match(T.pathsOff, /Log and config file paths.*What to record/);
  // One hint line, as the approved prototype has it (docs/prototypes/blackbox-investigate/SPEC.md, "Not recorded").
  assert.equal('pathsOlder' in T, false);
  assert.equal(read('src/components/ServerDetails.svelte').includes('recorder from before'), false);
});

test('BL-1178 a path is recorded text: one plain line, and the screen prints it as text, never as HTML or a link', () => {
  const hostile = 'C:\\logs\\<img src=x onerror=alert(1)>\u202e\n\u0000evil';
  const m = s.pathsModel([{ name: hostile, title: '<b>x</b>\u202e', exists: true, folder: true, bytes: 0 }, { nope: 1 }, null]);
  assert.equal(m.found.length, 1);
  assert.equal(/[\u0000-\u001f\u202e]/.test(m.found[0].path + m.found[0].title), false);
  assert.ok(m.found[0].path.includes('<img src=x onerror=alert(1)>'), 'kept as text, not stripped into markup');
  const svelte = read('src/components/ServerDetails.svelte');
  assert.equal(/\{@html/.test(svelte), false);
  const row = svelte.slice(svelte.indexOf('{#snippet fileRow'), svelte.indexOf('{/snippet}'));
  assert.match(row, /<code>\{p\.path\}<\/code>/);
  assert.equal(/<a[\s>]|href=/.test(row), false);
});

test('BL-1178 sizes read in everyday units', () => {
  assert.deepEqual([0, 512, 1024, 62464, 2202009, 50541363, 3 * 1024 ** 3].map(s.sizeWords), ['0 bytes', '512 bytes', '1 KB', '61 KB', '2.1 MB', '48.2 MB', '3 GB']);
  assert.equal(s.sizeWords(-1), '');
});
