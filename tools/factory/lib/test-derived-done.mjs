import assert from 'node:assert/strict';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import test from 'node:test';
import { isDone, readClosed, verifiedMerge, verifyDevelopAncestor, writeClosed } from './derived-done.mjs';

const mergeSha = 'a'.repeat(40);
const mergedAt = '2026-12-16T12:00:00Z';
const verifiedAt = '2026-12-16T13:00:00Z';
const record = { pr: 42, mergeSha, mergedAt, verifiedAt };
const repo = { full_name: 'owner/repo' };
const state = { item: 'demo', links: { pr: 42, branch: 'topic' }, stage: 'implement' };

function fixture() {
  const pr = { number: 42, merged_at: mergedAt, merge_commit_sha: mergeSha,
    head: { ref: 'topic', repo }, base: { ref: 'develop', repo } };
  return { pr, github: { pulls: [pr], lookups: { numbers: { 42: true } }, truncated: { pulls: false } } };
}

for (const [name, change] of [
  ['no exact evidence', ({ github }) => { delete github.lookups; }],
  ['not merged', ({ pr }) => { pr.merged_at = null; }],
  ['wrong base', ({ pr }) => { pr.base.ref = 'main'; }],
  ['fork head', ({ pr }) => { pr.head.repo = { full_name: 'fork/repo' }; }],
  ['bad SHA', ({ pr }) => { pr.merge_commit_sha = 'not-a-hash'; }],
]) {
  test(`verifiedMerge rejects ${name}`, () => {
    const input = fixture();
    change(input);
    let checked = false;
    assert.equal(verifiedMerge(state, input.github, { verifyAncestor: () => { checked = true; return true; } }), null);
    assert.equal(checked, false);
  });
}

test('verifiedMerge rejects a non-ancestor', () => {
  assert.equal(verifiedMerge(state, fixture().github, { verifyAncestor: (sha) => {
    assert.equal(sha, mergeSha);
    return false;
  } }), null);
});

test('verifiedMerge accepts an exact number with a verified ancestor', () => {
  assert.deepEqual(verifiedMerge(state, fixture().github, { verifyAncestor: (sha) => sha === mergeSha }),
    { pr: 42, mergeSha, mergedAt });
});

test('verifiedMerge accepts only a complete singleton branch lookup and supports 64-hex SHAs', () => {
  const { github, pr } = fixture();
  const branchState = { ...state, links: { branch: 'topic' } };
  const options = { verifyAncestor: () => true };
  pr.merge_commit_sha = 'b'.repeat(64);
  for (const [complete, numbers] of [[false, [42]], [true, []], [true, [43]], [true, [42, 43]]]) {
    github.lookups = { branches: { topic: { complete, numbers } } };
    assert.equal(verifiedMerge(branchState, github, options), null);
  }
  github.lookups = { branches: { topic: { complete: true, numbers: [42] } } };
  assert.deepEqual(verifiedMerge(branchState, github, options), { pr: 42, mergeSha: pr.merge_commit_sha, mergedAt });
});

test('the ancestry check reads the remote-tracking develop ref', () => {
  const run = (command, args, cwd) => {
    assert.equal(command, 'git');
    assert.deepEqual(args, ['merge-base', '--is-ancestor', mergeSha, 'refs/remotes/origin/develop']);
    assert.equal(cwd, process.cwd());
    return { status: 0 };
  };
  assert.equal(verifyDevelopAncestor(mergeSha, { run }), true);
});

function tempFile(t) {
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), 'factory-closed-'));
  t.after(() => fs.rmSync(dir, { recursive: true, force: true }));
  return path.join(dir, 'closed.json');
}

test('overlay round trips and supports both recorded and derived completion', (t) => {
  const file = tempFile(t);
  const closed = { schema: 1, items: { demo: record } };
  writeClosed(file, closed);
  assert.deepEqual(readClosed(file), closed);
  assert.equal(isDone(state, readClosed(file)), true);
  assert.equal(isDone({ ...state, item: 'constructor' }, closed), false);
  assert.equal(isDone({ ...state, stage: 'done', item: 'other' }, closed), true);
  assert.deepEqual(fs.readdirSync(path.dirname(file)), ['closed.json']);
});

test('missing and corrupt overlays read as empty', (t) => {
  const file = tempFile(t);
  const empty = { schema: 1, items: {} };
  assert.deepEqual(readClosed(file), empty);
  for (const contents of ['{broken', '{"schema":2,"items":{}}', '{"schema":1,"items":{"demo":{}}}']) {
    fs.writeFileSync(file, contents);
    assert.deepEqual(readClosed(file), empty);
  }
});

test('overlay writes add entries and preserve older entries even from stale inputs', (t) => {
  const file = tempFile(t);
  writeClosed(file, { schema: 1, items: { demo: record } });
  const other = { ...record, pr: 43 };
  writeClosed(file, { schema: 1, items: { other, demo: { ...record, pr: 44 } } });
  writeClosed(file, { schema: 1, items: {} });
  assert.deepEqual(readClosed(file), { schema: 1, items: { demo: record, other } });
});
