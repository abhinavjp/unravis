// node --test tools/ci/test-check-whatsnew-note.mjs
import test from 'node:test';
import assert from 'node:assert/strict';
import { execFileSync, spawnSync } from 'node:child_process';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import { fileURLToPath } from 'node:url';
import { isAppFile, noVisibleReason, noteProblems, releaseProblems } from './check-whatsnew-note.mjs';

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
  assert.equal(noteProblems({ changes: [...M(app), { status: 'A', file: 'docs/whatsnew/fragments/old/a.json' }] }).length, 1, 'the release tools do not read subfolders');
});

test('"no visible change" counts only with a reason', () => {
  for (const body of ['No visible change: only the order of two internal reads', '- [x] "no visible change" (the recorder writes the same bytes)']) assert.deepEqual(noteProblems({ changes: M(app), body }), [], body);
  for (const body of ['No visible change', '- [x] "no visible change"', 'No visible change: none']) assert.match(noteProblems({ changes: M(app), body })[0], /needs a reason/, body);
});

test('the shortest reason is 12 characters', () => {
  assert.equal(noteProblems({ changes: M(app), body: 'No visible change: 12345678901' }).length, 1);
  assert.deepEqual(noteProblems({ changes: M(app), body: 'No visible change: 123456789012' }), []);
});

test('text written in a browser (CRLF) is read the same way', () => {
  assert.equal(noVisibleReason('Intro\r\nNo visible change: only internal reads moved\r\nmore\r\n'), 'only internal reads moved');
});

test('the template line counts once it is ticked and says why', () => {
  const ticked = template.replaceAll('- [ ]', '- [x]');
  assert.equal(noVisibleReason(ticked.replace('No visible change: <reason>', 'No visible change: only internal reads moved')), 'only internal reads moved');
  assert.equal(noVisibleReason(ticked.replace('No visible change: <reason>`', 'No visible change: <reason>` only internal reads moved')), 'only internal reads moved');
});

test('a remark inside a sentence, a placeholder and an unclosed comment are not an answer', () => {
  for (const body of ['There is no visible change to the CLI, but the web page adds a new screen', 'This is not a "no visible change" pull request, it adds a screen', '<!-- No visible change: only internal reads moved']) assert.equal(noVisibleReason(body), null, body);
  for (const body of ['No visible change: TODO explain why nobody sees it', 'No visible change: <why nobody can see it>']) assert.equal(noteProblems({ changes: M(app), body }).length, 1, body);
});

test('the untouched template, its ticked box, an unticked box and a comment are not an answer', () => {
  assert.equal(noVisibleReason(template), null);
  assert.equal(noVisibleReason(template.replaceAll('- [ ]', '- [x]')), null);
  assert.equal(noVisibleReason('- [ ] No visible change: only internal reads moved'), null);
  assert.equal(noVisibleReason('<!-- No visible change: only internal reads moved -->'), null);
});

test('tests, tools, documents and the CI runner need no note', () => {
  assert.deepEqual(noteProblems({ changes: M('internal/blackbox/facts_test.go', 'tools/ci/x.mjs', 'docs/a.md', 'internal/localci/run.go', 'internal/cicli/a.go', 'internal/hscli/a.go', 'internal/releasedash/a.go', 'web/src/lib/a.test.js', 'cmd/homestretch/main.go', 'cmd/unravis-ci/main.go') }), []);
  assert.ok(isAppFile('cmd/unravis-blackbox/main.go') && isAppFile('web/src/lib/a.svelte') && isAppFile('web/src/app.css'));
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
  put('../' + path.basename(dir) + '-body.md', 'No visible change: only internal reads moved\r\n');
  const body = `${dir}-body.md`;
  t.after(() => fs.rmSync(body, { force: true }));
  assert.equal(run('--base', 'base', '--pr-body-file', body).status, 0);
  assert.equal(run('--base', 'base', '--pr-body-file', `${body}.missing`).status, 2);
  put(note, '{}'); git('add', '.'); git('commit', '-qm', 'note');
  assert.equal(run('--base', 'base').status, 0);
  // Moving app code out is a change to the app; a commit that only landed on the base branch is not this pull request's.
  git('checkout', '-q', '-b', 'moved', 'base~0'); put(app, 'package blackbox\n'); git('add', '.'); git('commit', '-qm', 'x'); git('tag', 'withapp');
  git('mv', app, 'docs-facts.txt'); git('commit', '-qm', 'move out');
  assert.equal(run('--base', 'withapp').status, 1);
  git('checkout', '-q', '-b', 'side', 'base'); put('b.txt', 'b'); git('add', '.'); git('commit', '-qm', 'side');
  assert.equal(run('--base', 'withapp').status, 0);
  assert.equal(run('--base', 'no-such-ref').status, 2);
  assert.equal(run().status, 2);
});

test('at release time each app change needs its note or its reason', () => {
  const merge = (subject, changes) => ({ commit: 'abcdef1234567', subject, changes });
  const bodies = { 1: 'No visible change: only internal reads moved', 2: 'nothing said' };
  const found = releaseProblems({
    merges: [merge('Merge pull request #1 from a/b', M(app)), merge('Merge pull request #2 from a/b', M(app)), merge('direct push', M(app)), merge('Merge pull request #3 from a/b', M('docs/a.md'))],
    bodyOf: (n) => bodies[n],
  });
  assert.equal(found.length, 2);
  assert.match(found[0], /pull request #2/);
  assert.match(found[1], /commit abcdef123/);
});
