import test from 'node:test';
import assert from 'node:assert/strict';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import { spawnSync } from 'node:child_process';
import { fileURLToPath } from 'node:url';
import { readRounds } from './read.mjs';
import { deskItems, decisionsRecorded } from './desk.mjs';
import { makeAnswers } from '../../decisions/lib/answers.mjs';

const source = JSON.parse(fs.readFileSync(fileURLToPath(new URL('../../../.forge/factory-complete/decisions/R1.round.json', import.meta.url)), 'utf8').replace(/^\uFEFF/u, ''));
function fixture(t) {
  const root = fs.mkdtempSync(path.join(os.tmpdir(), 'round-desk-'));
  t.after(() => fs.rmSync(root, { recursive: true, force: true }));
  const dir = path.join(root, '.forge', source.item, 'decisions');
  fs.mkdirSync(dir, { recursive: true });
  const write = (name, value) => fs.writeFileSync(path.join(dir, name), JSON.stringify(value));
  return { root, write, read: () => readRounds({ root }) };
}
const complete = (round) => Object.fromEntries(round.questions.map((q) => [q.id, { status: 'custom', custom: 'decision' }]));

test('pending-becomes-desk-item', (t) => {
  const f = fixture(t); f.write('R1.round.json', source);
  const entries = f.read();
  assert.deepEqual(deskItems(entries), [{ kind: 'decision', item: source.item, round: 'R1', questions: source.questions,
    path: `.forge/${source.item}/decisions/R1.round.json`, revision: source.revision,
    command: `node tools/decisions/decisions.mjs serve ${source.item} R1` }]);
  assert.equal(decisionsRecorded(entries, source.item), false);
});

test('not-sure-not-approval', (t) => {
  const f = fixture(t); f.write('R1.round.json', source);
  const question = source.questions.find((q) => q.allowNotSure !== false);
  const selections = complete(source); selections[question.id] = { status: 'not-sure' };
  f.write('R1.answers.json', makeAnswers(source, selections, '2026-01-01T00:00:00.000Z'));
  const entries = f.read(); assert.equal(entries[0].answers.answers.find((a) => a.questionId === question.id).status, 'not-sure');
  assert.equal(deskItems(entries).length, 1); assert.equal(decisionsRecorded(entries, source.item), false);
});

test('unanswered-not-approval', (t) => {
  const f = fixture(t); f.write('R1.round.json', source);
  f.write('R1.answers.json', makeAnswers(source, {}, '2026-01-01T00:00:00.000Z'));
  const entries = f.read(); assert.ok(entries[0].answers.answers.every((a) => a.status === 'unanswered'));
  assert.equal(deskItems(entries).length, 1); assert.equal(decisionsRecorded(entries, source.item), false);
  assert.equal(decisionsRecorded([], source.item), false);
});

test('older-revision-answers-stale', (t) => {
  const f = fixture(t); f.write('R1.r1.round.json', source); f.write('R1.round.json', { ...source, revision: 2 });
  f.write('R1.answers.json', makeAnswers(source, complete(source), '2026-01-01T00:00:00.000Z'));
  const entries = f.read(); const allRows = deskItems(entries); const rows = allRows.filter((row) => row.kind === 'decision');
  assert.equal(rows.length, 1); assert.equal(rows[0].staleRevision, 1); assert.equal(decisionsRecorded(entries, source.item), false);
  assert.deepEqual(entries.map((entry) => entry.status), ['superseded', 'pending']);
  assert.deepEqual(allRows, [rows[0], { kind: 'unknown', item: source.item, round: 'R1', reason: 'answers are for an older revision' }]);
});

test('answered-clears-desk-item', (t) => {
  const f = fixture(t); f.write('R1.round.json', source);
  f.write('R1.answers.json', makeAnswers(source, complete(source), '2026-01-01T00:00:00.000Z'));
  const entries = f.read(); assert.equal(entries[0].status, 'answered');
  assert.deepEqual(deskItems(entries), []); assert.equal(decisionsRecorded(entries, source.item), true);
  assert.equal(decisionsRecorded([...entries, { item: source.item, unknown: true }], source.item), false);
});

test('decision-command-serves-current-round', (t) => {
  const f = fixture(t); f.write('R1.round.json', source);
  const [row] = deskItems(f.read());
  const file = path.join(f.root, row.path);
  assert.ok(fs.existsSync(file));
  assert.equal(JSON.parse(fs.readFileSync(file, 'utf8')).revision, row.revision);
  const [node, ...args] = row.command.split(' ');
  assert.equal(node, 'node');
  const served = spawnSync(process.execPath, [...args, '--timeout-min', '0.001'], {
    cwd: fileURLToPath(new URL('../../../', import.meta.url)),
    env: { ...process.env, FACTORY_ROOT: f.root }, encoding: 'utf8',
  });
  assert.equal(served.status, 1); // The server intentionally times out without a submission.
  assert.match(served.stdout, /^http:\/\/127\.0\.0\.1:\d+\/\r?\n$/u);
  assert.match(served.stderr, /Server stopped \(timeout\)\./u);
});

test('malformed-rounds-are-visible-and-safe', () => {
  const malformed = [null, { item: source.item }, { item: source.item, round: {} }];
  assert.deepEqual(deskItems(malformed), [
    { kind: 'unknown', reason: 'round unreadable: malformed-round' },
    { kind: 'unknown', item: source.item, reason: 'round unreadable: malformed-round' },
    { kind: 'unknown', item: source.item, reason: 'round unreadable: malformed-round' },
  ]);
  assert.equal(decisionsRecorded(undefined, source.item), false);
  assert.equal(decisionsRecorded(malformed, source.item), false);
});

test('malformed-reader-entry-is-visible', (t) => {
  const f = fixture(t);
  f.write('R1.round.json', { ...source, questions: null });
  const entries = f.read();
  assert.deepEqual(deskItems(entries), [
    { kind: 'unknown', item: source.item, round: 'R1', reason: 'round unreadable: malformed-round' },
  ]);
  assert.equal(decisionsRecorded(entries, source.item), false);
});

test('malformed-entry-metadata-is-not-actionable', () => {
  const valid = { item: source.item, roundId: 'R1', revision: source.revision, round: source, status: 'answered' };
  for (const entry of [
    { ...valid, roundId: undefined },
    { ...valid, revision: undefined },
    { ...valid, revision: source.revision + 1 },
    { ...valid, status: 'unrecognized' },
    { ...valid, item: 'invalid item' },
    { ...valid, round: { ...source, questions: [] } },
    { ...valid, round: { ...source, questions: [null] } },
    { ...valid, round: { ...source, item: 'other-item' } },
    { ...valid, round: { ...source, roundId: 'R2' } },
  ]) {
    assert.equal(deskItems([entry])[0]?.reason, 'round unreadable: malformed-round');
    assert.equal(decisionsRecorded([entry], entry.item), false);
  }
});

test('partially-answered-round-is-not-recorded', (t) => {
  const f = fixture(t); f.write('R1.round.json', source);
  f.write('R1.answers.json', makeAnswers(source, { [source.questions[0].id]: { status: 'custom', custom: 'decision' } }, '2026-01-01T00:00:00.000Z'));
  const entries = f.read();
  assert.ok(entries[0].answers.answers.some((answer) => answer.status === 'custom'));
  assert.ok(entries[0].answers.answers.some((answer) => answer.status === 'unanswered'));
  assert.equal(entries[0].status, 'pending');
  assert.equal(deskItems(entries).filter((row) => row.kind === 'decision').length, 1);
  assert.equal(decisionsRecorded(entries, source.item), false);
});

test('newer-answers-are-visible', (t) => {
  const f = fixture(t); f.write('R1.round.json', source);
  f.write('R1.answers.json', makeAnswers({ ...source, revision: source.revision + 1 }, complete(source), '2026-01-01T00:00:00.000Z'));
  const entries = f.read(); const rows = deskItems(entries);
  assert.equal(entries[0].status, 'pending');
  assert.equal(rows.filter((row) => row.kind === 'decision').length, 1);
  assert.deepEqual(rows.filter((row) => row.kind === 'unknown'), [
    { kind: 'unknown', item: source.item, round: 'R1', reason: 'round unreadable: answers-newer-than-round' },
  ]);
  assert.equal(decisionsRecorded(entries, source.item), false);
});

test('unverifiable-older-answers-show-both-reasons', (t) => {
  const f = fixture(t); f.write('R1.round.json', { ...source, revision: source.revision + 1 });
  f.write('R1.answers.json', makeAnswers(source, complete(source), '2026-01-01T00:00:00.000Z'));
  const entries = f.read(); const rows = deskItems(entries);
  assert.equal(rows.filter((row) => row.kind === 'decision').length, 1);
  assert.deepEqual(rows.filter((row) => row.kind === 'unknown'), [
    { kind: 'unknown', item: source.item, round: 'R1', reason: 'answers are for an older revision' },
    { kind: 'unknown', item: source.item, round: 'R1', reason: 'round unreadable: stale-answers-unverifiable' },
  ]);
  assert.equal(decisionsRecorded(entries, source.item), false);
});

test('unknown-other-item-does-not-block', (t) => {
  const f = fixture(t); f.write('R1.round.json', source);
  f.write('R1.answers.json', makeAnswers(source, complete(source), '2026-01-01T00:00:00.000Z'));
  const otherDir = path.join(f.root, '.forge', 'other-item', 'decisions');
  fs.mkdirSync(otherDir, { recursive: true });
  fs.writeFileSync(path.join(otherDir, 'R2.round.json'), '{');
  const entries = f.read(); const other = entries.find((entry) => entry.item === 'other-item');
  assert.equal(other.unknown, true);
  assert.deepEqual(deskItems(entries), [
    { kind: 'unknown', item: 'other-item', round: 'R2', reason: 'round unreadable: malformed-round' },
  ]);
  assert.equal(decisionsRecorded(entries, source.item), true);
  assert.equal(decisionsRecorded([...entries, { ...other, item: source.item }], source.item), false);
  assert.equal(decisionsRecorded([...entries, { unknown: true, reason: 'rounds-unreadable' }], source.item), false);
});

test('superseded-only-item-is-not-recorded', (t) => {
  const f = fixture(t); f.write('R1.r1.round.json', source);
  const entries = f.read();
  assert.equal(entries[0].status, 'superseded');
  assert.deepEqual(deskItems(entries), []);
  assert.equal(decisionsRecorded(entries, source.item), false);
});

test('superseded-revision-does-not-block-current-answer', (t) => {
  const f = fixture(t); const current = { ...source, revision: source.revision + 1 };
  f.write('R1.r1.round.json', source); f.write('R1.round.json', current);
  f.write('R1.answers.json', makeAnswers(current, complete(current), '2026-01-01T00:00:00.000Z'));
  const entries = f.read();
  assert.deepEqual(entries.map((entry) => entry.status), ['superseded', 'answered']);
  assert.deepEqual(deskItems(entries), []);
  assert.equal(decisionsRecorded(entries, source.item), true);
});
