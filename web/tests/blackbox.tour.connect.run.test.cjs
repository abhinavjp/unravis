const assert = require('node:assert/strict');
const test = require('node:test');
const fs = require('node:fs');
const path = require('node:path');
const { loadTypeScript } = require('./helpers/loadTs.cjs');

// The Connect step in the real tour: which step, where it sits, what is remembered, and how the status pop-up uses it.
const t = loadTypeScript('src/lib/blackboxTour.ts');
const { techCards } = loadTypeScript('src/lib/blackboxStatus.ts');
const { connectTourCopy, blackboxTourCopyEntries } = loadTypeScript('src/lib/copy/blackboxTourCopy.ts');
const { areaCards } = loadTypeScript('src/lib/blackboxAreas.ts');
const { dbMode, detailButtons } = loadTypeScript('src/lib/blackboxDetail.ts');
const { guideId, guideKind, guideButtons } = loadTypeScript('src/lib/blackboxStatusGuide.ts');
const { lintScreenStrings } = loadTypeScript('src/lib/copy/copylint.ts');
const read = (p) => fs.readFileSync(path.join(__dirname, '..', p), 'utf8');
const words = (s) => s.trim().split(/\s+/).length;
const memory = (init = {}) => {
  const m = new Map(Object.entries(init));
  return { getItem: (k) => (m.has(k) ? m.get(k) : null), setItem: (k, v) => { m.set(k, String(v)); }, removeItem: (k) => { m.delete(k); }, m };
};
const START = '2026-11-01T08:00:00Z';
const OTHER = '2026-11-20T08:00:00Z';

const item = { id: 'host-1', thisPc: true, facts: { firstSample: START } };
const cardsFor = (pc) => techCards(item, { installed: true, settings: { redis: { port: 6379 }, mongo: { port: 27017 } }, ...pc }, (s) => s);
const REDIS = { ok: 'ok', none: 'password-needed', refused: 'password-refused', down: 'down', old: 'too-old-for-user', denied: 'denied', 'not-trusted': 'not-trusted' };
const MONGO = { ok: 'ok', none: 'credential-needed', refused: 'auth-refused', down: 'down', wide: 'wide', denied: 'denied', 'not-trusted': 'not-trusted' };

test('the step is worded for every state of Redis and MongoDB, inside the limits, with the real button label and a fixed name', () => {
  for (const [part, name, states] of [['redis', 'Redis', REDIS], ['mongo', 'MongoDB', MONGO]]) {
    const label = { none: 'Save and check', refused: 'Save and check', denied: 'I did it, check again', down: 'Change the address', old: 'Set up Redis recording', wide: 'Set up MongoDB recording', 'not-trusted': 'Set up ' + name + ' recording' };
    for (const [kind, state] of Object.entries(states)) {
      if (kind === 'ok') continue;
      const step = t.connectStepFromCards(cardsFor(part === 'redis' ? { redisState: state } : { mongoState: state }));
      assert.ok(step, part + ' ' + kind);
      assert.equal(step.id, 'connect-access');
      assert.equal(step.layer, 'status');
      assert.equal(step.optional, true);
      assert.equal(step.target, '[data-tour="connect-access"]');
      assert.match(step.target, t.TOUR_TARGET);
      assert.ok(words(step.title) <= 5, step.title);
      assert.ok(words(step.body) <= 25, step.body);
      assert.ok(step.title.includes(name) && step.body.includes(name), part + ' ' + kind + ' names ' + name);
      assert.ok(step.body.endsWith('Press ' + label[kind] + '.'), step.body);
      assert.equal(step.title, kind === 'none' ? 'Connect ' + name : name + ' needs a look');
    }
  }
});

test('the sentences keep their other words and name the rebuilt modal buttons', () => {
  assert.equal(connectTourCopy('redis', 'none').body, 'Redis was found on this server and the recorder cannot read it yet. Press Save and check.');
  assert.equal(connectTourCopy('redis', 'refused').body, 'Redis refused the recorder’s password. Press Save and check.');
  assert.equal(connectTourCopy('mongo', 'down').body, 'The recorder cannot reach MongoDB on this server. Press Change the address.');
  assert.equal(connectTourCopy('redis', 'old').body, 'Redis is older than version 6, so it has no read-only user. Press Set up Redis recording.');
});

test('every Connect sentence names the button highlighted by the status modal', () => {
  const localItem = { ...item, state: { state: 'running', tone: 'good' } };
  for (const [part, states] of [['redis', REDIS], ['mongo', MONGO]]) {
    for (const [kind, state] of Object.entries(states)) {
      if (kind === 'ok') continue;
      const pc = { installed: true, settings: { redis: { port: 6379 }, mongo: { port: 27017 } }, [part + 'State']: state };
      const card = areaCards(localItem, pc, (s) => s, 'UTC').find((c) => c.id === part);
      const mode = dbMode(card, {});
      const guided = guideId(card, mode, 'on', pc);
      const buttons = guided
        ? guideButtons(guided, guideKind(guided, card), { step: 1, version: '' })
        : detailButtons(card, localItem, pc, mode, 'on', false);
      const targets = buttons.filter((b) => b.key === 'g-check' || b.key === 'sub:db-change');
      assert.equal(targets.length, 1, part + ' ' + kind + ' has one ring target');
      assert.ok(connectTourCopy(part, kind).body.endsWith('Press ' + targets[0].label + '.'), part + ' ' + kind + ': ' + targets[0].label);
    }
  }
});

test('no step when nothing needs action, or when the kind has no words', () => {
  assert.equal(t.connectStepFromCards(cardsFor({ redisState: 'ok', mongoState: 'ok' })), null);
  assert.equal(t.connectStepFromCards(cardsFor({})), null);
  assert.equal(t.connectStepFromCards([]), null);
  assert.equal(connectTourCopy('redis', 'wide'), null, 'wide is a MongoDB state only');
  assert.equal(connectTourCopy('mongo', 'old'), null, 'old is a Redis state only');
  assert.equal(connectTourCopy('redis', 'x'.repeat(5)), null);
  assert.equal(connectTourCopy('redis', '__proto__'), null);
});

test('the first card that needs action carries the step, Redis before MongoDB, and a card that is fine is skipped', () => {
  const both = cardsFor({ redisState: REDIS.down, mongoState: MONGO.none });
  assert.equal(t.firstAccessCard(both).id, 'redis');
  assert.match(t.connectStepFromCards(both).title, /^Redis/);
  const mongoOnly = cardsFor({ redisState: REDIS.ok, mongoState: MONGO.wide });
  assert.equal(t.firstAccessCard(mongoOnly).id, 'mongo');
  assert.match(t.connectStepFromCards(mongoOnly).body, /MongoDB with an account that can write/);
  assert.equal(t.firstAccessCard(cardsFor({ redisState: REDIS.ok, mongoState: MONGO.ok })), null, 'recording cards have a Manage button but need no action');
});

test('the connect step sits right after the recording status in the full tour, with or without charts', () => {
  const step = t.connectStepFromCards(cardsFor({ redisState: REDIS.refused }));
  for (const charts of [true, false]) {
    const base = t.fullStepsFor(charts);
    const ids = t.withConnectStep(base, true, step).map((s) => s.id);
    const at = ids.indexOf('recording-status');
    assert.equal(ids[at + 1], 'connect-access');
    assert.equal(ids.length, base.length + 1);
  }
  assert.equal(t.withConnectStep(t.fullStepsFor(true), true, step).find((s) => s.id === 'connect-access').title, 'Redis needs a look');
  const base = t.fullStepsFor(true);
  assert.equal(t.withConnectStep(base, false, step), base);
});

test('the step is dropped when its target is missing, never an empty spotlight', () => {
  const step = t.connectStepFromCards(cardsFor({ redisState: REDIS.none }));
  assert.deepEqual(t.filterSteps([step], () => false), []);
  assert.deepEqual(t.filterSteps([step], (sel) => sel === '[data-tour="connect-access"]'), [step]);
});

test('the connect memory is one record per server and recording start, in its own key', () => {
  const store = memory({ [t.TOUR_STORE + 'host-1']: JSON.stringify({ keys: ['a'], log: true, tourSeen: { recordingStart: START } }) });
  assert.notEqual(t.CONNECT_STORE, t.TOUR_STORE);
  assert.equal(t.shouldOpenConnect('host-1', START, store), true, 'the charts tour memory does not count');
  assert.equal(t.markConnectSeen('host-1', START, store), true);
  assert.deepEqual(JSON.parse(store.m.get(t.CONNECT_STORE + 'host-1')), { tourSeen: { recordingStart: START } });
  assert.equal(t.shouldOpenConnect('host-1', START, store), false);
  assert.equal(t.shouldOpenConnect('host-1', OTHER, store), true, 'a new recording start shows it again');
  assert.equal(t.shouldOpenConnect('host-2', START, store), true, 'another server has its own record');
  assert.equal(t.shouldOpenConnect('host-1', undefined, store), false, 'no known first reading: never by itself');
  assert.equal(JSON.parse(store.m.get(t.TOUR_STORE + 'host-1')).tourSeen.recordingStart, START, 'the charts memory is untouched');
  assert.equal(t.markConnectSeen('intro', START, store), false);
});

test('a reset clears the connect memory with the charts tour memory, and a storage that throws is quiet', () => {
  const store = memory();
  t.markTourSeen('host-1', START, store);
  t.markConnectSeen('host-1', START, store);
  assert.equal(t.clearTourSeen('host-1', store), true);
  assert.equal(store.m.has(t.CONNECT_STORE + 'host-1'), false);
  assert.equal(t.shouldOpenTour('host-1', START, store), true);
  assert.equal(t.shouldOpenConnect('host-1', START, store), true);
  const throwing = { getItem() { throw new Error('x'); }, setItem() { throw new Error('x'); }, removeItem() { throw new Error('x'); } };
  assert.equal(t.markConnectSeen('host-1', START, throwing), false);
  assert.equal(t.shouldOpenConnect('host-1', START, throwing), true);
});

test('the connect strings are fixed words that pass the copy lint', () => {
  const entries = blackboxTourCopyEntries().filter((e) => e.id.startsWith('tour.connect.'));
  assert.equal(entries.length, 24, 'six states for each of two parts, title and body');
  assert.deepEqual(lintScreenStrings(entries, []), []);
  const src = read('src/lib/blackboxTour.ts');
  assert.ok(!/password|user ?name|localStorage\.setItem\(.*(address|host)/i.test(src.split('// ---- The steps ----')[1]), 'the step table holds no secret');
});

test('the drawer launches the Connect tutorial and it opens the corresponding detail', () => {
  const dialog = read('src/components/BlackboxStatusDialog.svelte');
  assert.match(dialog, /data-tour=\{initial\?\.id === screen\?\.id.*connect-access/);
  const run = read('src/lib/blackboxTourRun.svelte.ts');
  assert.match(run, /startFullTour\(launcher: HTMLElement \| null, connectOnly = false\)/);
  const panel = read('src/components/BlackboxPanel.svelte');
  assert.match(panel, /data-recorder-tool="tutorial"[^\n]+startFullTour\(e\.currentTarget, connectStepOf\(item\) !== null\)/);
  assert.match(panel, /tourRequest\.connectOnly \? connectStepOf\(requested\) : null/);
  assert.match(panel, /charts: false, connect: true/, 'the connect-only run is not a charts tour');
  assert.match(panel, /withConnectStep\(fullStepsFor\(tourPick\.charts\), connect !== null, connect \?\? undefined\)/);
  assert.match(panel, /statusArea = step.id === 'connect-access'.*card\.id : null/);
  assert.match(panel, /if \(seen && run\?\.connect && run\.item && first\) markConnectSeen\(run\.item\.id, first\);/);
  assert.match(panel, /onDone=\{\(\) => endFull\(true\)\} onSkip=\{\(\) => endFull\(true\)\} onLater=\{\(\) => endFull\(false\)\}/, 'Esc marks nothing');
});
