#!/usr/bin/env node
import test from 'node:test';
import assert from 'node:assert/strict';
import { unlinkedCommits, checkRange, main } from './check-hub-trailer.mjs';

const record = (sha, message) => `${sha}\0${message}\n\0\n`;

test('trailer-accepted', () => {
  assert.deepEqual(unlinkedCommits(record('abc', 'Apply changes\n\nHub-Job: 42')), []);
});

test('old-text-accepted', () => {
  assert.deepEqual(unlinkedCommits(record('abc', 'Apply hub job 42')), []);
});

test('missing-reference-flagged', () => {
  assert.deepEqual(unlinkedCommits(record('abc', 'Apply changes\n\nHub-Job:')), ['abc']);
});

test('range-empty-ok', () => {
  let called;
  const run = (cmd, args) => { called = [cmd, args]; return { status: 0, stdout: '' }; };
  assert.deepEqual(checkRange('base..head', { run }), []);
  assert.deepEqual(called, ['git', ['log', '--no-merges', '--format=%H%x00%B%x00', 'base..head', '--']]);
});

test('range-with-missing-trailer-reported', () => {
  const output = [];
  const run = () => ({ status: 0, stdout: record('abc', 'hub job 12') + record('def', 'ordinary change') });
  assert.equal(main(['base..head'], { run, out: (line) => output.push(line) }), 1);
  assert.deepEqual(output, ['unlinked: def']);
  assert.equal(main(['bad'], { run: () => ({ status: 128, stderr: 'bad revision' }), error: (line) => output.push(line) }), 2);
  assert.match(output[1], /bad revision/);
});


test('commit-without-hub-mention-flagged', () => {
  assert.deepEqual(unlinkedCommits(record('abc', 'Ordinary change')), ['abc']);
});

test('range-excludes-merge-commits', () => {
  const commits = [
    { sha: 'merge', message: 'Merge branch feature', merge: true },
    { sha: 'ordinary', message: 'Ordinary change', merge: false },
  ];
  const run = (cmd, args) => {
    assert.equal(cmd, 'git');
    assert.ok(args.includes('--no-merges'));
    assert.ok(args.includes('base..head'));
    return { status: 0, stdout: commits.filter((commit) => !args.includes('--no-merges') || !commit.merge)
      .map((commit) => record(commit.sha, commit.message)).join('') };
  };
  assert.deepEqual(checkRange('base..head', { run }), ['ordinary']);
});
