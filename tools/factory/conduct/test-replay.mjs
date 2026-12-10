import assert from 'node:assert/strict';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import test from 'node:test';
import { closeOnMerge, init } from '../lib/state.mjs';
import { replay } from './replay.mjs';

const base = 'a'.repeat(40);
const head = 'b'.repeat(40);
const merge = 'c'.repeat(40);
const merge2 = 'd'.repeat(40);
const merge3 = 'e'.repeat(40);

test('replay distinguishes matched, false advance, and unverifiable', (t) => {
  const root = fs.mkdtempSync(path.join(os.tmpdir(), 'factory-replay-test-'));
  t.after(() => fs.rmSync(root, { recursive: true, force: true }));
  const state = init(root, 'example', 'Example', { links: { pr: 42 } });
  const closed = closeOnMerge(root, 'example', { pr: 42, mergeSha: merge }, { verifyMerge: () => ({ merged: true }) });
  const name = '.forge/example/state.json';
  const history = [`${merge}\0${base} ${head}\0Merge pull request #42 from branch`,
    `${merge2}\0${base} ${merge3}\0Merge pull request #42 from branch`,
    `${merge3}\0${base} ${head}\0merge branch`].join('\n');
  const calls = [];
  const run = (command, args) => {
    assert.equal(command, 'git');
    calls.push(args);
    let text;
    if (args[0] === 'rev-parse') text = args[1] === '--is-shallow-repository' ? 'false' : merge;
    else if (args[0] === 'log') text = args.includes('--first-parent') ? history : '';
    else if (args[0] === 'ls-tree') text = args[4] === base ? '' : `${name}\0`;
    else if (args[0] === 'show') text = JSON.stringify(args[1].startsWith(merge3) ? closed : state);
    return { status: text === undefined ? 1 : 0, stdout: text ?? '' };
  };
  const report = replay({ count: 4, out: 'evidence' }, { root, run });
  assert.deepEqual([report.matched, report.mismatched, report.unverifiable], [1, 1, 1]);
  assert.equal(report.results[0].item, 'example');
  assert.match(report.results[1].reason, /before merge/u);
  assert.equal(report.reviewed, 3);
  assert.deepEqual(JSON.parse(fs.readFileSync(path.join(root, 'evidence/replay-report.json'))), report);
  assert.match(fs.readFileSync(path.join(root, 'evidence/replay-report.md'), 'utf8'), /Unverifiable: 1/u);
  assert.ok(calls.some((args) => args[0] === 'log' && args.includes('--first-parent') && args.includes('--merges')));
});

test('unreadable states and shallow history never count as matches', (t) => {
  const root = fs.mkdtempSync(path.join(os.tmpdir(), 'factory-replay-test-'));
  t.after(() => fs.rmSync(root, { recursive: true, force: true }));
  let shallow = false;
  const run = (_command, args) => {
    let text;
    if (args[0] === 'rev-parse') text = args[1] === '--is-shallow-repository' ? String(shallow) : merge;
    else if (args[0] === 'log') text = `${merge}\0${base} ${head}\0Merge pull request #42 from branch\n`;
    else if (args[0] === 'ls-tree') text = '.forge/example/state.json\0';
    else if (args[0] === 'show') text = '{invalid';
    return { status: text === undefined ? 1 : 0, stdout: text ?? '' };
  };
  let report = replay({ count: 1, out: 'evidence' }, { root, run });
  assert.deepEqual([report.matched, report.mismatched, report.unverifiable], [0, 0, 1]);
  shallow = true;
  report = replay({ count: 1, out: 'evidence' }, { root, run });
  assert.match(report.results[0].reason, /shallow/u);
});

test('an earlier false advance is found even when the head was reopened', (t) => {
  const root = fs.mkdtempSync(path.join(os.tmpdir(), 'factory-replay-test-'));
  t.after(() => fs.rmSync(root, { recursive: true, force: true }));
  const state = init(root, 'example', 'Example', { links: { pr: 42 } });
  const closed = closeOnMerge(root, 'example', { pr: 42, mergeSha: merge }, { verifyMerge: () => ({ merged: true }) });
  const name = '.forge/example/state.json';
  const run = (_command, args) => {
    let text;
    if (args[0] === 'rev-parse') text = args[1] === '--is-shallow-repository' ? 'false' : merge;
    else if (args[0] === 'log') text = args.includes('--first-parent')
      ? `${merge}\0${base} ${head}\0Merge pull request #42 from branch\n` : `${merge2}\n`;
    else if (args[0] === 'ls-tree') text = args[4] === base ? '' : `${name}\0`;
    else if (args[0] === 'show') text = JSON.stringify(args[1].startsWith(merge2) ? closed : state);
    return { status: text === undefined ? 1 : 0, stdout: text ?? '' };
  };
  const report = replay({ count: 1 }, { root, run });
  assert.equal(report.mismatched, 1);
  assert.equal(report.matched, 0);
});

test('a PR with no linked factory work item is replayed on a synthetic item and marked as such', (t) => {
  const root = fs.mkdtempSync(path.join(os.tmpdir(), 'factory-replay-test-'));
  t.after(() => fs.rmSync(root, { recursive: true, force: true }));
  const run = (_command, args) => {
    let text;
    if (args[0] === 'rev-parse') text = args[1] === '--is-shallow-repository' ? 'false' : merge;
    else if (args[0] === 'log') text = `${merge}\0${base} ${head}\0Merge pull request #7 from branch\n`;
    else if (args[0] === 'ls-tree') text = '';
    return { status: text === undefined ? 1 : 0, stdout: text ?? '' };
  };
  const report = replay({ count: 1, out: 'evidence' }, { root, run });
  assert.deepEqual([report.matched, report.mismatched, report.unverifiable, report.synthetic], [1, 0, 0, 1]);
  assert.equal(report.results[0].synthetic, true);
  assert.match(fs.readFileSync(path.join(root, 'evidence/replay-report.md'), 'utf8'), /synthetic item[^\n]*: 1/u);
});
