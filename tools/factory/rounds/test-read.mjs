import test from 'node:test';
import assert from 'node:assert/strict';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import { fileURLToPath } from 'node:url';
import { readRounds } from './read.mjs';
import { makeAnswers } from '../../decisions/lib/answers.mjs';

const source = JSON.parse(fs.readFileSync(fileURLToPath(new URL('../../../.forge/factory-complete/decisions/R1.round.json', import.meta.url)), 'utf8').replace(/^\uFEFF/u, ''));
function fixture(t) {
  const root = fs.mkdtempSync(path.join(os.tmpdir(), 'round-reader-'));
  t.after(() => fs.rmSync(root, { recursive: true, force: true }));
  const dir = path.join(root, '.forge', source.item, 'decisions');
  fs.mkdirSync(dir, { recursive: true });
  const write = (name, value) => fs.writeFileSync(path.join(dir, name), JSON.stringify(value));
  return { root, dir, write };
}

test('pending-listed', (t) => {
  const f = fixture(t); f.write('R1.round.json', source);
  const [entry] = readRounds({ root: f.root });
  assert.equal(entry.status, 'pending'); assert.equal(entry.revision, source.revision); assert.equal(entry.answers, null);
});

test('answered-latest-revision', (t) => {
  const f = fixture(t); const round = { ...source, revision: 2 };
  f.write('R1.round.json', round);
  const selections = Object.fromEntries(round.questions.map((q) => [q.id, { status: 'custom', custom: 'yes' }]));
  const answers = makeAnswers(round, selections, '2026-01-01T00:00:00.000Z');
  f.write('R1.answers.json', answers);
  const [entry] = readRounds({ root: f.root });
  assert.equal(entry.status, 'answered'); assert.equal(entry.revision, 2); assert.deepEqual(entry.answers, answers);
});

test('superseded-listed', (t) => {
  const f = fixture(t); f.write('R1.r1.round.json', source); f.write('R1.round.json', { ...source, revision: 2 });
  f.write('R1.answers.json', makeAnswers(source, {}, '2026-01-01T00:00:00.000Z'));
  const entries = readRounds({ root: f.root });
  assert.equal(entries.length, 2); assert.equal(entries[0].status, 'superseded');
  assert.equal(entries[1].status, 'pending'); assert.equal(entries[1].staleRevision, 1);
});

test('malformed-unknown', (t) => {
  const f = fixture(t); f.write('R1.round.json', source); fs.writeFileSync(path.join(f.dir, 'R1.answers.json'), '{');
  f.write('R2.round.json', { ...source, roundId: 'R2' });
  const entries = readRounds({ root: f.root });
  assert.equal(entries[0].unknown, true); assert.equal(entries[0].reason, 'malformed-round'); assert.equal(entries[1].status, 'pending');
});

test('real-R1-of-factory-complete', (t) => {
  const f = fixture(t); f.write('R1.round.json', source);
  const entry = readRounds({ root: f.root }).find((round) => round.item === source.item && round.roundId === 'R1');
  assert.ok(entry); assert.ok(Number.isSafeInteger(entry.revision)); assert.ok(Array.isArray(entry.round.questions));
  assert.equal(entry.status, 'pending'); assert.equal(entry.unknown, undefined);
});

test('unreadable-forge-returns-array', (t) => {
  const root = fs.mkdtempSync(path.join(os.tmpdir(), 'round-reader-'));
  t.after(() => fs.rmSync(root, { recursive: true, force: true }));
  fs.writeFileSync(path.join(root, '.forge'), 'not a directory');
  const entries = readRounds({ root });
  assert.ok(Array.isArray(entries)); assert.equal(entries.length, 1);
  assert.equal(entries.find((entry) => entry.unknown)?.reason, 'rounds-unreadable');
});

test('missing-archive-keeps-round-pending', (t) => {
  const f = fixture(t); const old = { ...source, revision: 1 };
  f.write('R1.round.json', { ...source, revision: 2 });
  f.write('R1.answers.json', makeAnswers(old, {}, '2026-01-01T00:00:00.000Z'));
  const [entry] = readRounds({ root: f.root });
  assert.equal(entry.status, 'pending'); assert.equal(entry.revision, 2); assert.equal(entry.answers, null);
  assert.equal(entry.staleRevision, 1); assert.equal(entry.answersStale.unknown, true);
  assert.equal(entry.answersStale.reason, 'stale-answers-unverifiable');
});

test('newer-answers-keep-round-pending', (t) => {
  const f = fixture(t); const round = { ...source, revision: 1 };
  f.write('R1.round.json', round);
  f.write('R1.answers.json', makeAnswers({ ...round, revision: 2 }, {}, '2026-01-01T00:00:00.000Z'));
  const [entry] = readRounds({ root: f.root });
  assert.equal(entry.status, 'pending'); assert.equal(entry.answers, null); assert.equal(entry.staleRevision, 2);
  assert.equal(entry.answersStale.unknown, true); assert.equal(entry.answersStale.reason, 'answers-newer-than-round');
});

test('bom-and-crlf', (t) => {
  const f = fixture(t);
  const answers = makeAnswers(source, {}, '2026-01-01T00:00:00.000Z');
  for (const [name, value] of [['R1.round.json', source], ['R1.answers.json', answers]]) {
    fs.writeFileSync(path.join(f.dir, name), '\uFEFF' + JSON.stringify(value, null, 2).replace(/\n/gu, '\r\n'));
  }
  const [entry] = readRounds({ root: f.root });
  assert.equal(entry.status, 'pending'); assert.deepEqual(entry.answers, answers);
});

test('not-sure-stays-pending', (t) => {
  const f = fixture(t); f.write('R1.round.json', source);
  const question = source.questions.find((q) => q.allowNotSure !== false);
  assert.ok(question);
  const answers = makeAnswers(source, { [question.id]: { status: 'not-sure' } }, '2026-01-01T00:00:00.000Z');
  f.write('R1.answers.json', answers);
  const [entry] = readRounds({ root: f.root });
  assert.equal(entry.status, 'pending'); assert.deepEqual(entry.answers, answers);
  assert.ok(entry.answers.answers.some((answer) => answer.status === 'not-sure'));
});
