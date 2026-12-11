import assert from 'node:assert/strict';
import { mkdirSync, mkdtempSync, readFileSync, rmSync, writeFileSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import { test } from 'node:test';
import { compile } from './compile-notes.mjs';
import { buildEntry, validateFragment } from './lib.mjs';

const headline = 'Mongo and Redis now record over encrypted connections';
const version = '0.1.0-rc.89';
const date = '2026-12-11';

test('fragment validation accepts eight words and names a file with nine', () => {
  assert.deepEqual(validateFragment({ schema: 1, headline }, 'charts.json'), []);
  assert.match(validateFragment({ schema: 1, headline: headline + ' too' }, 'charts.json').join('\n'),
    /charts\.json: "headline" must be at most 8 words/);
});

test('fragment highlights reject command patterns and keep plain prose', () => {
  for (const text of ['Use --mongo-tls.', 'Run unravis-blackbox set-mongo-credentials.', 'Run unravis logs list.', 'Open C:\\logs\\today.txt.']) {
    assert.match(validateFragment({ schema: 1, highlights: [{ text }] }, 'recording.json').join('\n'),
      /recording\.json highlight 1: "text" must not contain command lines, flags, or file paths/);
  }
  assert.deepEqual(validateFragment({
    schema: 1,
    highlights: [{ text: 'Unravis checks for updates automatically.' }],
    changes: ['Guide: use --mongo-tls with C:\\certs\\ca.pem.']
  }, 'recording.json'), []);
});

test('an omitted headline uses at most eight words from the first highlight', () => {
  const entry = buildEntry({
    version, date, fragments: [{ name: 'recording', data: { highlights: [{ text: headline + ' that need TLS.' }] } }]
  });
  assert.equal(entry.headline, headline);
  assert.equal(entry.highlights[0].text, headline + ' that need TLS.');
});

test('compile checks the final target entry before writing or consuming fragments', (t) => {
  const repo = mkdtempSync(join(tmpdir(), 'whatsnew-rules-'));
  t.after(() => rmSync(repo, { recursive: true }));
  const notes = join(repo, 'notes.json');
  const fragments = join(repo, 'fragments');
  mkdirSync(fragments);
  const file = join(fragments, 'charts.json');
  const writeExisting = (releases) => {
    const text = JSON.stringify({ schema: 1, releases });
    writeFileSync(notes, text);
    return text;
  };
  const old = { version: '0.1.0-rc.88', date, headline: headline + ' too', highlights: [{ text: 'Use --flag.' }] };
  const options = { repo, notes, fragments, version, date, consume: true, checkFiles: false };
  writeFileSync(file, JSON.stringify({ schema: 1, headline, highlights: [{ text: 'Recordings now work on encrypted connections.' }] }));
  const invalid = writeExisting([old, { ...old, version }]);
  assert.throws(() => compile(options), /notes\.json[\s\S]*at most 8 words[\s\S]*must not contain command lines/);
  assert.equal(readFileSync(notes, 'utf8'), invalid);
  assert.doesNotThrow(() => readFileSync(file));

  writeExisting([old]);
  assert.equal(compile(options).changed, true);
  assert.deepEqual(JSON.parse(readFileSync(notes)).releases.map((entry) => entry.headline), [headline, old.headline]);

  writeExisting([{ ...old, version }]);
  assert.throws(() => compile(options), /notes\.json[\s\S]*at most 8 words/);
});
