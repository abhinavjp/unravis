const assert = require('node:assert/strict');
const test = require('node:test');
const { loadTypeScript } = require('./helpers/loadTs.cjs');

// The coverage screen's words and states (BL-1005): the states come from the answer; here they only get words.
const c = loadTypeScript('src/lib/coverageScreen.ts');
const { lintCopy } = loadTypeScript('src/lib/copy/copylint.ts');
const NOW = '2026-12-06T14:02:00Z';
const item = (extra = {}) => ({ name: 'web', newest: NOW, lagSeconds: 12, retainedFrom: '2026-11-06T14:02:00Z', stale: false, dataTypes: [], sql: { verdict: 'ready' }, ...extra });

test('BL1005 headline says stopped, clock, SQL and behind before recording', () => {
  assert.equal(c.headline(item(), NOW).text, 'Recording. Newest reading 12 seconds ago.');
  assert.equal(c.headline(item({ stale: true, lagSeconds: 840, newest: '2026-12-06T13:48:00Z' }), NOW).text, 'Stopped. Last reading 14 minutes ago, 6 Dec 13:48 UTC.');
  assert.match(c.headline(item({ clockAhead: true }), NOW).text, /clock .* looks wrong/);
  assert.equal(c.headline(item({ sql: { verdict: 'needs-grant' } }), NOW).tone, 'bad');
  assert.equal(c.headline(item({ dataTypes: [{ type: 'queue', status: 'behind', behindHostSeconds: 1320 }] }), NOW).text, 'Waiting requests per pool: 22 minutes behind the rest.');
  assert.equal(c.headline(item({ newest: null, retainedFrom: null }), NOW).text, 'This Blackbox has not recorded anything yet.');
});

test('BL1185 a saved copy says so first, keeps a problem it was pulled with, and never reads as stopped now', () => {
  const copy = { pulledThrough: '2026-12-01T09:10:00Z', say: 'Saved copy. Last pulled 1 Dec 09:10 UTC.' };
  const plain = c.headline(item({ copy, lagSeconds: 450000 }), NOW);
  assert.equal(plain.text, copy.say);
  assert.equal(plain.tone, 'idle');
  assert.match(plain.hint, /not the live recording/);
  const off = c.headline(item({ copy, sql: { verdict: 'needs-grant' } }), NOW);
  assert.equal(off.text, copy.say);
  assert.equal(off.hint, 'When it was pulled: SQL login needs permission.');
  assert.doesNotMatch(c.headline(item({ copy, stale: true }), NOW).hint, /not running/);
  // a read cut short, a wrong clock and an empty recording keep their own words
  assert.equal(c.headline(item({ copy, truncated: true }), NOW).retry, true);
  assert.match(c.headline(item({ copy, clockAhead: true }), NOW).text, /clock/);
});

test('BL1005 a missing row or window is cannot tell, never healthy', () => {
  assert.equal(c.nowChip(item(), undefined).word, 'Cannot tell');
  assert.equal(c.windowChip(item(), undefined, undefined).word, 'Cannot tell');
  assert.equal(c.windowChip(item(), undefined, { type: 'sql', state: 'something-new', say: '' }).word, 'Cannot tell');
  // the window cell agrees with "Right now": a row that cannot be told is never "not recorded"; only recorded rows of a wrong clock are unreliable
  const none = { type: 'sql', state: 'not-recorded', say: '' };
  assert.equal(c.windowChip(item(), { type: 'sql', status: 'cannot-tell' }, none).word, 'Cannot tell');
  assert.equal(c.windowChip(item({ clockAhead: true }), { type: 'sql', status: 'recording' }, none).word, 'Times unreliable');
  assert.equal(c.windowChip(item({ clockAhead: true }), { type: 'sql', status: 'not-recorded' }, none).word, 'Not recorded');
  const partly = c.windowChip(item(), undefined, { type: 'queue', state: 'partly', recordedMinutes: 50, totalMinutes: 60, missing: [{ from: NOW, to: NOW }], say: '' });
  assert.equal(partly.word, 'Partly recorded (1 gap) ›');
  assert.equal(partly.gaps.length, 1);
});

test('BL1005 windows: case prefill, refusal sentence, quick ranges over the limit are off', () => {
  assert.deepEqual(c.caseWindows({ incidentStart: '2026-12-06T02:00', incidentEnd: '2026-12-06T02:30', referenceStart: '', referenceEnd: '' }),
    { incident: { start: '2026-12-06T02:00', end: '2026-12-06T02:30' }, reference: null });
  assert.equal(c.caseWindows({}), null);
  assert.equal(c.windowProblem({ start: '2026-12-06T02:00', end: '2026-12-06T02:00' }, null, 7), 'Each window needs an end after its start, and no window may be longer than 7 days.');
  assert.equal(c.windowProblem({ start: '2026-12-05T02:00', end: '2026-12-06T02:00' }, null, 7), '');
  assert.equal(c.quickRanges(Date.parse(NOW), 7).find((q) => q.id === '30d').range, null);
  assert.deepEqual(c.dayBefore({ start: '2026-12-06T02:00', end: '2026-12-06T02:30' }), { start: '2026-12-05T02:00', end: '2026-12-05T02:30' });
});

test('BL1005 retention and copy', () => {
  assert.equal(c.retentionLine(item({ retention: { keepDays: 30, earliest: '2026-11-06T14:02:00Z', limitedBy: 'age' } }), NOW), 'Kept 30 days. Records go back to 6 Nov 14:02 UTC.');
  assert.equal(c.retentionLine(item({ retention: null }), NOW), 'Records go back to 6 Nov 14:02 UTC.');
  const { COVERAGE_TEXT } = loadTypeScript('src/lib/copy/coverageScreenCopy.ts');
  const words = Object.values(COVERAGE_TEXT).flat().filter((v) => typeof v === 'string');
  for (const word of words) assert.doesNotMatch(word, /\b(stale|lag|heartbeat|bucket|verdict)\b/i, word);
  assert.ok(lintCopy);
});
