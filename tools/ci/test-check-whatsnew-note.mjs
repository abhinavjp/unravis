// node --test tools/ci/test-check-whatsnew-note.mjs
import test from 'node:test';
import assert from 'node:assert/strict';
import { execFileSync, spawnSync } from 'node:child_process';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import { fileURLToPath } from 'node:url';
import { isAppFile, noVisibleReason, noteProblems } from './check-whatsnew-note.mjs';

const M = (...files) => files.map((file) => ({ status: 'M', file }));
const app = 'internal/blackbox/facts.go';
const note = 'docs/whatsnew/fragments/iis-settings.json';
const template = fs.readFileSync(new URL('../../.github/PULL_REQUEST_TEMPLATE.md', import.meta.url), 'utf8').replace(/\r/g, '');

test('app code without a note and without an answer is refused, and the message says both ways out', () => {
  const [p] = noteProblems({ changes: M(app), body: 'Adds settings.' });
  assert.match(p, /internal\/blackbox\/facts\.go[\s\S]*docs\/whatsnew\/fragments[\s\S]*No visible change: <reason>/);
});

test('a note file, or a change to the compiled notes, is the answer; a removed note is not', () => {
  assert.deepEqual(noteProblems({ changes: [...M(app), { status: 'A', file: note }] }), []);
  assert.deepEqual(noteProblems({ changes: M(app, 'web/public/releases/notes.json') }), []);
  assert.equal(noteProblems({ changes: [...M(app), { status: 'D', file: note }] }).length, 1);
});

test('"no visible change" counts only with a reason', () => {
  for (const body of ['No visible change: only the order of two internal reads', '- [x] "no visible change" (the recorder writes the same bytes)']) assert.deepEqual(noteProblems({ changes: M(app), body }), [], body);
  for (const body of ['No visible change', '- [x] "no visible change"', 'No visible change: none']) assert.match(noteProblems({ changes: M(app), body })[0], /needs a reason/, body);
});

test('the untouched template, its ticked box, an unticked box and a comment are not an answer', () => {
  assert.equal(noVisibleReason(template), null);
  assert.equal(noVisibleReason(template.replaceAll('- [ ]', '- [x]')), null);
  assert.equal(noVisibleReason('- [ ] No visible change: only internal reads moved'), null);
  assert.equal(noVisibleReason('<!-- No visible change: only internal reads moved -->'), null);
});

test('tests, tools, documents and the CI runner need no note', () => {
  assert.deepEqual(noteProblems({ changes: M('internal/blackbox/facts_test.go', 'tools/ci/x.mjs', 'docs/a.md', 'internal/localci/run.go', 'cmd/homestretch/main.go', 'cmd/unravis-ci/main.go') }), []);
  assert.ok(isAppFile('cmd/unravis-blackbox/main.go') && isAppFile('web/src/lib/a.svelte'));
});

test('the command reads the real change: 1 without a note, 0 with one, 2 when git cannot answer', (t) => {
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), 'whatsnew-note-'));
  t.after(() => fs.rmSync(dir, { recursive: true, force: true }));
  const git = (...a) => execFileSync('git', ['-c', 'user.name=t', '-c', 'user.email=t@example.com', '-c', 'commit.gpgsign=false', ...a], { cwd: dir, encoding: 'utf8', windowsHide: true });
  const put = (f, s) => { fs.mkdirSync(path.dirname(path.join(dir, f)), { recursive: true }); fs.writeFileSync(path.join(dir, f), s); };
  const run = (...a) => spawnSync(process.execPath, [fileURLToPath(new URL('./check-whatsnew-note.mjs', import.meta.url)), ...a], { cwd: dir, encoding: 'utf8', windowsHide: true });
  git('init', '-q'); put('a.txt', 'a'); git('add', '.'); git('commit', '-qm', 'base'); git('tag', 'base');
  put(app, 'package blackbox\n'); git('add', '.'); git('commit', '-qm', 'app');
  assert.equal(run('--base', 'base').status, 1);
  put(note, '{}'); git('add', '.'); git('commit', '-qm', 'note');
  assert.equal(run('--base', 'base').status, 0);
  assert.equal(run('--base', 'no-such-ref').status, 2);
  assert.equal(run().status, 2);
});
