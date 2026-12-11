// Pure helpers of the What's new window (src/lib/updateNotes.ts). Run with: node --test tests/*.test.cjs (Node 22.18 or newer reads .ts directly).
const test = require('node:test');
const assert = require('node:assert/strict');
const { pathToFileURL } = require('node:url');
const { join } = require('node:path');

const load = () => import(pathToFileURL(join(__dirname, '..', 'src', 'lib', 'updateNotes.ts')).href);
const release = (n) => ({ version: '0.1.0-rc.' + n, date: '2026-12-01', headline: 'Headline ' + n, highlights: [], changes: [] });
const notes = [90, 89, 88, 87, 86, 85, 84].map(release);

test('list link wording follows the number of covered versions', async () => {
  const { listLinkKind } = await load();
  assert.equal(listLinkKind(1, false), 'earlier');
  assert.equal(listLinkKind(2, false), 'list');
  assert.equal(listLinkKind(8, false), 'list');
  assert.equal(listLinkKind(1, true), 'tour');
  assert.equal(listLinkKind(3, true), 'tour');
});

test('one covered version lists the newest five, the covered one first', async () => {
  const { listedReleases } = await load();
  const listed = listedReleases(notes, [notes[1]]);
  assert.deepEqual(listed.map((r) => r.version), ['0.1.0-rc.89', '0.1.0-rc.88', '0.1.0-rc.87', '0.1.0-rc.86', '0.1.0-rc.85']);
  assert.equal(listedReleases(notes, [notes[5]]).length, 2);
  assert.equal(listedReleases(notes, [notes[6]]).length, 1);
});

test('several covered versions list exactly those', async () => {
  const { listedReleases } = await load();
  const covered = notes.slice(0, 3);
  assert.deepEqual(listedReleases(notes, covered), covered);
  assert.deepEqual(listedReleases(notes, []), []);
});
