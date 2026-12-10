import assert from 'node:assert/strict';
import crypto from 'node:crypto';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import { spawnSync } from 'node:child_process';
import { test } from 'node:test';
import { fileURLToPath } from 'node:url';
import { createBaseline, main, rulesHash, validateBaseline } from './baseline.mjs';

const cli = fileURLToPath(new URL('./baseline.mjs', import.meta.url));
const rules = fileURLToPath(new URL('./baseline-rules.json', import.meta.url));
const committedPlaceholder = fileURLToPath(new URL('../../../docs/factory/vision/evidence/touch-baseline.json', import.meta.url));
const end = '2026-12-01T12:00:00.000Z';
const now = () => Date.parse('2026-12-02T00:00:00.000Z');
const cliEnd = () => new Date(Date.now() - 60_000).toISOString();
const counts = () => ({ direction: 2, feedback: 3, decision: 4, 'routine nudge': 5, 'routine approval': 6 });

function fixture(t) {
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), 'touch-baseline-'));
  t.after(() => fs.rmSync(dir, { recursive: true, force: true }));
  return dir;
}

function run(args, input = '') {
  return spawnSync(process.execPath, [cli, ...args], { input, encoding: 'utf8', windowsHide: true });
}

test('counts-only-no-text', (t) => {
  const dir = fixture(t);
  const file = path.join(dir, 'evidence.json');
  const message = 'private-example-message-do-not-store';
  const freshEnd = cliEnd();
  const bad = run(['--write', file, '--end', freshEnd], JSON.stringify({ ...counts(), text: message }));
  assert.notEqual(bad.status, 0);
  assert.equal(fs.existsSync(file), false);
  assert.ok(!bad.stderr.includes(message));
  assert.ok(!bad.stdout.includes(message));
  const result = run(['--write', file, '--end', freshEnd], JSON.stringify(counts()));
  assert.equal(result.status, 0, result.stderr);
  const raw = fs.readFileSync(file, 'utf8');
  const evidence = JSON.parse(raw);
  assert.deepEqual(evidence.counts, counts());
  assert.deepEqual(Object.keys(evidence).sort(), ['counts', 'generatedAt', 'rulesHash', 'source', 'window']);
  assert.equal(evidence.source, 'project-chat-and-threads');
  assert.ok(!raw.includes(message));
  assert.equal(run(['--check', file]).status, 0);
  assert.notEqual(run(['--write', file, '--end', freshEnd], JSON.stringify(counts())).status, 0);
  assert.notEqual(run(['--write', file, '--end', freshEnd, '--replace-unknown'], JSON.stringify(counts())).status, 0);
  assert.equal(fs.readFileSync(file, 'utf8'), raw);
  for (const value of [-1, 1.5, null, '2', Number.MAX_SAFE_INTEGER + 1]) {
    assert.throws(() => createBaseline({ ...counts(), feedback: value }, end, { now }));
  }
  assert.throws(() => validateBaseline({ ...evidence, message }, { now: Date.now }));
  assert.throws(() => validateBaseline({ ...evidence, source: 'git-history' }, { now: Date.now }));
  assert.throws(() => validateBaseline({ ...evidence, counts: { ...counts(), message } }, { now: Date.now }));
  assert.throws(() => validateBaseline({ ...evidence, generatedAt: null }, { now: Date.now }));
});

test('window-14-days', (t) => {
  const baseline = createBaseline(counts(), end, { now });
  assert.deepEqual(baseline.window, { start: '2026-11-17T12:00:00.000Z', end, days: 14 });
  assert.equal(baseline.generatedAt, '2026-12-02T00:00:00.000Z');
  assert.equal(validateBaseline(baseline, { now }), true);
  const invalidWindows = [
    { ...baseline.window, days: 13 },
    { ...baseline.window, start: '2026-11-18T12:00:00.000Z' },
    { ...baseline.window, end: 'not a date' },
    { ...baseline.window, extra: 'text' },
  ];
  for (const window of invalidWindows) assert.throws(() => validateBaseline({ ...baseline, window }, { now }));
  for (const generatedAt of ['invalid', '2026-11-30T00:00:00.000Z', '2026-12-03T00:00:00.000Z']) {
    assert.throws(() => validateBaseline({ ...baseline, generatedAt }, { now }));
  }
  assert.throws(() => createBaseline(counts(), '2026-12-03T00:00:00.000Z', { now }));
  const leap = createBaseline(counts(), '2024-03-04T00:00:00.000Z', { now: () => Date.parse('2024-03-05T00:00:00.000Z') });
  assert.equal(leap.window.start, '2024-02-19T00:00:00.000Z');
  const file = path.join(fixture(t), 'evidence.json');
  assert.deepEqual(main(['--write', file, '--end', end], { now, input: () => JSON.stringify(counts()) }), { written: true });
  assert.deepEqual(main(['--check', file], { now }), { valid: true });
});

test('rules-hash-recorded', (t) => {
  const ruleList = JSON.parse(fs.readFileSync(rules, 'utf8'));
  assert.deepEqual(new Set(ruleList.rules.map((rule) => rule.id)), new Set(Object.keys(counts())));
  for (const rule of ruleList.rules) {
    assert.ok(rule.match.length > 10);
    assert.ok(rule.example.length > 10);
  }
  const hash = crypto.createHash('sha256').update(fs.readFileSync(rules, 'utf8').replace(/\r\n/g, '\n')).digest('hex');
  assert.equal(hash, '653e096281c78ac05b497010363fd412819b2819d633569070d6f8c399264f12');
  const baseline = createBaseline(counts(), end, { now });
  assert.equal(baseline.rulesHash, hash);
  assert.equal(rulesHash(), hash);
  const altered = path.join(fixture(t), 'rules.json');
  fs.writeFileSync(altered, `${fs.readFileSync(rules, 'utf8')}\n`);
  assert.throws(() => validateBaseline(baseline, { now, rulesFile: altered }), /hash/);
  assert.throws(() => validateBaseline({ ...baseline, rulesHash: '0'.repeat(64) }, { now }), /hash/);
});

test('unknown-class-not-counted-as-routine', (t) => {
  const dir = fixture(t);
  const file = path.join(dir, 'unknown.json');
  const freshEnd = cliEnd();
  const unknownCounts = { ...counts(), unknown: 1 };
  assert.throws(() => createBaseline(unknownCounts, end, { now }));
  assert.throws(() => createBaseline({ ...counts(), 'routine nudge': undefined }, end, { now }));
  assert.throws(() => createBaseline({ ...counts(), 'routine approval': null }, end, { now }));
  const invalid = run(['--write', file, '--end', freshEnd], JSON.stringify(unknownCounts));
  assert.notEqual(invalid.status, 0);
  assert.equal(fs.existsSync(file), false);
  const pending = {
    status: 'unknown', source: 'project-chat-and-threads',
    window: { start: null, end: null, days: 14 },
    counts: Object.fromEntries(Object.keys(counts()).map((key) => [key, null])),
    rulesHash: null, generatedAt: null,
  };
  fs.writeFileSync(file, JSON.stringify(pending));
  assert.equal(run(['--check', file]).status, 3);
  assert.notEqual(run(['--write', file, '--end', freshEnd, '--replace-unknown'], JSON.stringify(unknownCounts)).status, 0);
  assert.deepEqual(JSON.parse(fs.readFileSync(file, 'utf8')), pending);
  const written = run(['--write', file, '--end', freshEnd, '--replace-unknown'], JSON.stringify(counts()));
  assert.equal(written.status, 0, written.stderr);
  assert.deepEqual(JSON.parse(fs.readFileSync(file, 'utf8')).counts, counts());
  assert.equal(run(['--check', file]).status, 0);
});

test('end must be recent at generation, including the seven-day boundary', (t) => {
  const week = 7 * 24 * 60 * 60 * 1000;
  const boundary = new Date(now() - week).toISOString();
  const stale = new Date(now() - week - 1).toISOString();
  const baseline = createBaseline(counts(), boundary, { now });
  assert.equal(validateBaseline(baseline, { now }), true);
  assert.throws(() => createBaseline(counts(), stale, { now }), /stale/);
  assert.throws(() => createBaseline(counts(), new Date(now() + 1).toISOString(), { now }), /future/);
  assert.equal(validateBaseline(baseline, { now: () => now() + 90 * week }), true);
  assert.throws(() => validateBaseline({ ...baseline, generatedAt: new Date(now() + 1).toISOString() }, { now: () => now() + 1 }));

  const file = path.join(fixture(t), 'stale.json');
  const cliStale = new Date(Date.now() - week - 60_000).toISOString();
  const result = run(['--write', file, '--end', cliStale], JSON.stringify(counts()));
  assert.equal(result.status, 2);
  assert.equal(fs.existsSync(file), false);
});

test('zero counts are not a measurement', (t) => {
  const zero = Object.fromEntries(Object.keys(counts()).map((key) => [key, 0]));
  assert.throws(() => createBaseline(zero, end, { now }), /all counts are zero: not a measurement/);
  const baseline = createBaseline(counts(), end, { now });
  assert.throws(() => validateBaseline({ ...baseline, counts: zero }, { now }), /all counts are zero: not a measurement/);
  for (const name of Object.keys(zero)) {
    assert.equal(validateBaseline(createBaseline({ ...zero, [name]: 1 }, end, { now }), { now }), true);
  }
  const file = path.join(fixture(t), 'zero.json');
  const write = run(['--write', file, '--end', cliEnd()], JSON.stringify(zero));
  assert.equal(write.status, 2);
  assert.match(write.stderr, /all counts are zero: not a measurement/);
  assert.equal(fs.existsSync(file), false);
  fs.writeFileSync(file, JSON.stringify({ ...createBaseline(counts(), cliEnd()), counts: zero }));
  const check = run(['--check', file]);
  assert.equal(check.status, 2);
  assert.match(check.stderr, /all counts are zero: not a measurement/);
  const placeholder = fs.readFileSync(committedPlaceholder, 'utf8');
  fs.writeFileSync(file, placeholder);
  const replace = run(['--write', file, '--end', cliEnd(), '--replace-unknown'], JSON.stringify(zero));
  assert.equal(replace.status, 2);
  assert.match(replace.stderr, /all counts are zero: not a measurement/);
  assert.equal(fs.readFileSync(file, 'utf8'), placeholder);
});

test('rules hashes are independent of checkout line endings', (t) => {
  const dir = fixture(t);
  const lf = path.join(dir, 'lf.json');
  const crlf = path.join(dir, 'crlf.json');
  const text = fs.readFileSync(rules, 'utf8').replace(/\r\n/g, '\n');
  fs.writeFileSync(lf, text);
  fs.writeFileSync(crlf, text.replace(/\n/g, '\r\n'));
  const expected = crypto.createHash('sha256').update(text).digest('hex');
  assert.equal(rulesHash(lf), expected);
  assert.equal(rulesHash(crlf), expected);
  assert.equal(rulesHash(), expected);
  const baseline = createBaseline(counts(), end, { now, rulesFile: crlf });
  assert.equal(baseline.rulesHash, expected);
  assert.equal(validateBaseline(baseline, { now, rulesFile: lf }), true);
  assert.equal(validateBaseline(createBaseline(counts(), end, { now, rulesFile: lf }), { now, rulesFile: crlf }), true);
  fs.writeFileSync(crlf, text.replace(/\n/, '\r'));
  assert.notEqual(rulesHash(crlf), expected);
});

test('committed placeholder is unknown, malformed evidence remains invalid', (t) => {
  const placeholder = JSON.parse(fs.readFileSync(committedPlaceholder, 'utf8'));
  assert.deepEqual(main(['--check', committedPlaceholder]), { unknown: true });
  const check = run(['--check', committedPlaceholder]);
  assert.equal(check.status, 3);
  assert.match(check.stderr, /unknown placeholder/);
  const file = path.join(fixture(t), 'malformed.json');
  for (const invalid of [
    { ...placeholder, extra: 'text' },
    { ...placeholder, counts: { ...placeholder.counts, direction: 0 } },
    { ...placeholder, window: { ...placeholder.window, days: 13 } },
    { ...placeholder, status: 'other' },
  ]) {
    const raw = JSON.stringify(invalid);
    fs.writeFileSync(file, raw);
    assert.equal(run(['--check', file]).status, 2);
    assert.equal(run(['--write', file, '--end', cliEnd(), '--replace-unknown'], JSON.stringify(counts())).status, 2);
    assert.equal(fs.readFileSync(file, 'utf8'), raw);
  }
});
