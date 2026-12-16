import assert from 'node:assert/strict';
import test from 'node:test';
import { readUsage } from '../observe/usage.mjs';
import * as guard from './guard.mjs';
import { parseUsage } from '../sweep/hub-jobs.mjs';

const minute = 60_000;
const day = 24 * 60 * minute;
const now = Date.parse('2026-12-09T12:00:00Z');
const midnight = Date.parse('2026-12-10T00:00:00Z');
const request = { actionKey: 'issue/review:assertion', kind: 'judge', context: { item: 'issue', gate: 'review' } };
const usage = (pct5h, pct7d, observed = now) => ({
  value: { pct5h, pct7d, label: 'proxy' }, observedAt: new Date(observed).toISOString(),
});
const decide = (overrides = {}) => guard.evaluateGuard({
  request, usage: usage(25, 40, overrides.now ?? now), running: [], starts: [], now, ...overrides,
});
const working = (item) => ({ status: 'Working', context: { item } });

test('above-guard-never-starts', async () => {
  for (const [pct5h, pct7d] of [[91, 20], [20, 91], [90, 20], [20, 90]]) {
    const observation = await readUsage({ reader: async () => ({ fiveHourPct: pct5h, sevenDayPct: pct7d }) });
    const result = decide({ usage: observation, now: Date.now() });
    assert.equal(result.decision, 'wait');
    assert.match(result.reason, /usage proxy.*reserve/iu);
  }
  assert.equal(decide({ usage: usage(89.99, 89.99) }).decision, 'start');
  assert.equal(decide({ usage: usage(89, 20), config: { reservePct: 15 } }).decision, 'wait');
  assert.equal(decide({ usage: usage(91, 20), config: { reservePct: 5 } }).decision, 'wait');
});

test('unknown-usage-waits', async () => {
  const unreadable = await readUsage({ reader: async () => ({}) });
  const partial = await readUsage({ reader: async () => ({ fiveHourPct: 25 }) });
  const observedNow = Date.now();
  for (const observation of [undefined, unreadable, partial, usage(null, 25, observedNow), usage(NaN, 25, observedNow),
    usage(25, '40', observedNow), { value: { pct5h: 25, pct7d: 40 } }]) {
    const result = decide({ usage: observation, now: observedNow });
    assert.equal(result.decision, 'wait');
    assert.match(result.reason, /usage proxy is unknown/iu);
  }
  assert.equal(decide({ usage: usage(0, 0) }).decision, 'start');
});

test('stale-usage-waits', () => {
  assert.equal(decide({ usage: usage(25, 40, now - 10 * minute) }).decision, 'start');
  assert.deepEqual(decide({ usage: usage(25, 40, now - 10 * minute - 1) }), {
    decision: 'wait', reason: 'usage stale', recheckAt: now + 10 * minute,
  });
  assert.equal(guard.MAX_USAGE_AGE_MS, 10 * minute);
});

test('missing-invalid-or-future-usage-timestamp-waits', () => {
  const { value } = usage(25, 40);
  for (const observation of [{ value }, { value, observedAt: null }, { value, observedAt: 'invalid' },
    usage(25, 40, now + 1)]) {
    assert.deepEqual(decide({ usage: observation }), {
      decision: 'wait', reason: 'usage stale', recheckAt: now + 10 * minute,
    });
  }
  const march = Date.parse('2026-03-02T12:00:00Z');
  assert.equal(decide({ usage: { value, observedAt: '2026-02-30T12:00:00.000Z' }, now: march }).reason, 'usage stale');
  assert.equal(decide({ usage: { value, observedAt: '2026-03-02T12:00:00Z' }, now: march }).decision, 'start');
});

test('parallel-cap-3', () => {
  const running = ['other-a', 'other-b', 'other-c'].map(working);
  assert.equal(decide({ running: running.slice(0, 2) }).decision, 'start');
  const result = decide({ running });
  assert.equal(result.decision, 'wait');
  assert.match(result.reason, /parallel job cap/iu);
});

test('one-per-item', () => {
  const running = [{ ...working('issue'), actionKey: 'issue/implement', state: 'submitting' }];
  const result = decide({ running });
  assert.equal(result.decision, 'wait');
  assert.match(result.reason, /already running for this item/iu);
  assert.equal(decide({ running: [working('other-issue')] }).decision, 'start');
});

test('item-normalisation-applies-to-running-and-history', () => {
  const query = { ...request, context: { ...request.context, item: '  Release\t Candidate  ' } };
  const result = decide({ request: query, running: [working('release   CANDIDATE')] });
  assert.equal(result.decision, 'wait');
  assert.match(result.reason, /already running for this item/iu);

  const starts = ['Release Candidate', '\trelease\nCANDIDATE '].map((item, index) => ({
    ...request, actionKey: `prior-${index}`, context: { ...request.context, item }, startedAt: now - minute,
  }));
  const capped = decide({ request: query, starts });
  assert.equal(capped.decision, 'wait');
  assert.match(capped.reason, /daily cap/iu);
});

test('cooldown-respected', () => {
  const starts = [
    { ...request, startedAt: now - 5 * minute },
    { ...request, startedAt: now - day - minute },
  ];
  const config = { cooldownMs: 15 * minute };
  const recheckAt = now + 10 * minute;
  const result = decide({ starts, config });
  assert.equal(result.decision, 'wait');
  assert.match(result.reason, /cooldown/iu);
  assert.equal(result.recheckAt, recheckAt);
  assert.equal(decide({ starts, config, now: recheckAt - 1 }).decision, 'wait');
  assert.equal(decide({ starts, config, now: recheckAt }).decision, 'start');
  assert.equal(decide({ starts, request: { ...request, actionKey: 'issue/review:timeout' } }).decision, 'start');
});

test('config-floors-and-null', () => {
  for (const reservePct of [5, 0, -1]) {
    const result = decide({ usage: usage(90, 20), config: { reservePct } });
    assert.equal(result.decision, 'wait');
    assert.match(result.reason, /usage proxy.*reserve/iu);
    assert.equal(decide({ usage: usage(89.99, 20), config: { reservePct } }).decision, 'start');
  }
  const starts = [{ ...request, startedAt: now - 5 * minute }];
  for (const config of [{ cooldownMs: minute }, { cooldownMs: 0 }, { cooldownMs: -1 }, null]) {
    assert.deepEqual(decide({ starts, config }), decide({ starts }));
  }
  assert.deepEqual(decide({ usage: usage(90, 20), config: null }), decide({ usage: usage(90, 20) }));
  assert.equal(decide({ config: null }).decision, 'start');
});

test('daily-cap', () => {
  const first = { ...request, actionKey: 'issue/review:timeout', startedAt: now - 60 * minute, status: 'Failed' };
  const second = { ...request, actionKey: 'issue/review:lint', startedAt: now - 30 * minute, status: 'Done' };
  const unrelated = [
    { ...second, actionKey: 'another-issue/review:lint', context: { item: 'another-issue', gate: 'review' } },
    { ...second, actionKey: 'issue/prepush:lint', context: { item: 'issue', gate: 'prepush' } },
    { ...second, startedAt: now - day - 1 },
  ];
  assert.equal(decide({ starts: [first, ...unrelated] }).decision, 'start');
  const starts = [first, second, ...unrelated];
  const result = decide({ starts });
  assert.equal(result.decision, 'wait');
  assert.match(result.reason, /daily cap/iu);
  const expiresAt = first.startedAt + day;
  assert.equal(result.recheckAt, expiresAt);
  assert.equal(decide({ starts, now: expiresAt - 1 }).decision, 'wait');
  assert.equal(decide({ starts, now: expiresAt }).decision, 'start');
  assert.equal(decide({
    starts: [{ ...first, startedAt: midnight - day }, { ...request, startedAt: midnight - 2 * minute }],
    now: midnight - minute,
  }).recheckAt, midnight + 8 * minute);
});

test('daily-cap-mixes-gate-class-and-kind-history', () => {
  const prior = (actionKey, kind, context) => ({ actionKey, kind, context: { item: 'issue', ...context }, startedAt: now - minute });
  const explicit = prior('explicit', 'judge', { gate: 'review' });
  const byClass = prior('by-class', 'judge', { class: 'review' });
  const byKind = prior('by-kind', 'review');
  const genericKind = prior('generic-kind', 'judge');
  const ambiguousClass = prior('ambiguous-class', 'judge', { gate: 'prepush', class: 'review' });
  const ambiguousKind = prior('ambiguous-kind', 'review', { class: 'prepush' });

  for (const [query, history] of [
    [request, [byClass, byKind]],
    [request, [explicit, genericKind]],
    [request, [ambiguousClass, ambiguousKind]],
    [{ ...request, context: byClass.context }, [explicit, byKind]],
    [{ ...request, kind: 'review', context: byKind.context }, [explicit, byClass]],
  ]) {
    const result = decide({ request: query, starts: history });
    assert.equal(result.decision, 'wait');
    assert.match(result.reason, /daily cap/iu);
  }
  const allReview = prior('all-review', 'review', { gate: 'review', class: 'review' });
  assert.equal(decide({ starts: [allReview] }).decision, 'start');
  const gateTakesPrecedence = { ...request, context: { ...request.context, class: 'prepush' } };
  assert.equal(decide({ request: gateTakesPrecedence, starts: [
    prior('prepush-1', 'judge', { gate: 'prepush' }), prior('prepush-2', 'judge', { gate: 'prepush' }),
  ] }).decision, 'start');
});

test('daily-cap-rolls-across-midnight', () => {
  const at2358 = midnight - 2 * minute;
  const at2359 = midnight - minute;
  const at0001 = midnight + minute;
  const prior = (startedAt) => ({ ...request, actionKey: `prior-${startedAt}`, startedAt });
  assert.equal(decide({ starts: [prior(at2358)], now: at2359 }).decision, 'start');

  const starts = [prior(at2359), prior(at2358)];
  const expiresAt = at2358 + day;
  for (const time of [at2359, at0001, expiresAt - 1]) {
    assert.deepEqual(decide({ starts, now: time }), {
      decision: 'wait', reason: 'Daily cap reached for this item and gate class', recheckAt: expiresAt,
    });
  }
  assert.equal(decide({ starts, now: expiresAt }).decision, 'start');
  const overCap = decide({ starts: [...starts, prior(at0001)], now: at0001 });
  assert.equal(overCap.decision, 'wait');
  assert.equal(overCap.recheckAt, at2359 + day);
});

test('1000-random-trials-no-violation', () => {
  let seed = 42;
  const random = (limit) => {
    seed = (Math.imul(seed, 1664525) + 1013904223) >>> 0;
    return Math.floor(seed / 0x100000000 * limit);
  };
  const percent = () => random(10) === 0 ? null : random(101);
  let allowed = 0;
  for (let trial = 0; trial < 1000; trial++) {
    const pct5h = percent();
    const pct7d = percent();
    const running = Array.from({ length: random(5) }, (_, index) => working(random(5) === 0 ? 'issue' : `other-${index}`));
    const starts = Array.from({ length: random(5) }, (_, index) => ({
      ...request,
      actionKey: random(3) === 0 ? request.actionKey : `issue/event-${index}`,
      context: { item: 'issue', gate: random(2) === 0 ? 'review' : 'prepush' },
      startedAt: now - (random(2) === 0 ? random(20) : random(36 * 60)) * minute,
    }));
    const expected = pct5h !== null && pct7d !== null && pct5h < 90 && pct7d < 90 &&
      running.length < 3 && !running.some((job) => job.context.item === 'issue') &&
      !starts.some((job) => job.actionKey === request.actionKey && now - job.startedAt < 10 * minute) &&
      starts.filter((job) => job.context.gate === 'review' && now - job.startedAt < day).length < 2;
    assert.equal(decide({ usage: usage(pct5h, pct7d), running, starts }).decision, expected ? 'start' : 'wait', `trial ${trial}`);
    allowed += Number(expected);
  }
  assert.ok(allowed > 0 && allowed < 1000);
});

test('bad-history-record-waits-and-reports-index', () => {
  const valid = { ...request, actionKey: 'unrelated', startedAt: now - minute };
  for (const bad of [null, { ...valid, startedAt: now + 1 }, { ...valid, startedAt: undefined }]) {
    const result = decide({ starts: [valid, bad, valid] });
    assert.equal(result.decision, 'wait');
    assert.match(result.reason, /history.*index 1/iu);
    assert.equal(result.recheckAt, now + 10 * minute);
  }
});

test('wait-has-reason-and-recheck', () => {
  const usageResetAt = { pct5h: now + 30 * minute, pct7d: now + 90 * minute };
  const limited = decide({ usage: usage(91, 20), usageResetAt });
  assert.match(limited.reason, /usage proxy.*reserve/iu);
  assert.equal(limited.recheckAt, usageResetAt.pct5h);
  assert.equal(decide({ usage: usage(91, 91), usageResetAt }).recheckAt, usageResetAt.pct7d);

  const waits = [
    decide({ usage: undefined }),
    decide({ usage: usage(91, 20), usageResetAt: { pct5h: now - minute } }),
    decide({ running: undefined }),
    decide({ running: [working('issue')] }),
    decide({ starts: [{ ...request }] }),
  ];
  for (const result of waits) {
    assert.equal(result.decision, 'wait');
    assert.ok(result.reason.trim());
    assert.equal(result.recheckAt, now + 10 * minute);
  }
  const refused = decide({ request: { actionKey: 'missing-item' } });
  assert.equal(refused.decision, 'refuse');
  assert.ok(refused.reason.trim());
  assert.equal(refused.recheckAt, null);
});

test('old-high-reading-holds-until-its-window-resets', async () => {
  const at = Date.now() / 1000;
  const read = (resets) => readUsage({ reader: async () => parseUsage({ runners: [{ id: 'claude@a', usage: { stale: true,
    fetched_at: at - 19 * 86400, five_hour: 1, seven_day: 96, seven_day_resets_at: resets } }] }) });
  assert.match(decide({ usage: await read(at + 3600), now: Date.now() }).reason, /reserve/u);
  for (const resets of [at - 3600, null]) assert.equal(decide({ usage: await read(resets), now: Date.now() }).decision, 'start');
});

test('old-hub-reading-without-a-hold-does-not-throttle', async () => {
  const observation = await readUsage({ reader: async () => ({ fiveHourPct: null, sevenDayPct: null, unverified: ['pct5h', 'pct7d'] }) });
  assert.equal(decide({ usage: observation, now: Date.now() }).decision, 'start');
  // A current window still holds when the other one has only an old reading.
  const half = await readUsage({ reader: async () => ({ fiveHourPct: 95, sevenDayPct: null, unverified: ['pct7d'] }) });
  assert.match(decide({ usage: half, now: Date.now() }).reason, /reserve/u);
});
