const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');
const test = require('node:test');
const { loadTypeScript } = require('./helpers/loadTs.cjs');

// "Check connection": the one Check box. The pure helpers (state, sentence, summary, addresses, the order of a run) and the words.
const C = loadTypeScript('src/lib/blackboxCheck.ts');
const W = loadTypeScript('src/lib/copy/blackboxCheckCopy.ts');
const { lintCopy } = loadTypeScript('src/lib/copy/copylint.ts');
const root = path.join(__dirname, '..');
const read = (p) => fs.readFileSync(path.join(root, p), 'utf8');

const ans = (over) => ({ ok: true, kind: 'sql', reasonCode: 'ok', plain: 'Works. SQL Server answered and accepted the sign-in.', nextStep: { label: '', action: 'none' }, tookMs: 120, ...over });

test('the one pair of button words replaces the three old words', () => {
  assert.equal(W.CHK_TEXT.check, 'Check connection');
  assert.equal(W.CHK_TEXT.again, 'Check again');
  const blackbox = loadTypeScript('src/lib/copy/blackboxCopy.ts');
  assert.equal(blackbox.BB_TEXT ? blackbox.BB_TEXT.check : W.CHK_TEXT.again, W.CHK_TEXT.again);
  const wiz = read('src/lib/copy/sourceWizardCopy.ts');
  assert.ok(!/check:\s*'Check it works'/.test(wiz), 'the wizard no longer says Check it works');
  assert.ok(!/works:\s*'Works'/.test(wiz) && !/failed:\s*'Failed'/.test(wiz), 'the wizard takes Works and Failed from one place');
});

test('the four stickers use the same words everywhere', () => {
  assert.equal(W.CHK_STATE_WORD.ok, 'Works');
  // BL-1217: the badge of a failed check names the reason where the approved check prototype has a word for it.
  assert.equal(W.chkStateWord('fail', 'login_refused'), 'Login refused');
  assert.equal(W.chkStateWord('fail', 'cannot_reach'), 'Cannot reach');
  assert.equal(W.chkStateWord('fail', 'permission_missing'), 'Failed');
  assert.equal(W.chkStateWord('ok', 'login_refused'), 'Works');
  assert.equal(W.CHK_STATE_WORD.fail, 'Failed');
  assert.equal(W.CHK_STATE_WORD.notset, 'Not set up');
  assert.equal(W.CHK_STATE_WORD.idle, 'Not checked yet');
});

test('the words pass the copy lint', () => {
  const found = lintCopy(W.CHK_LINT, []);
  assert.deepEqual(found, []);
});

test('every Fix line is one short sentence a first-time investigator can follow', () => {
  for (const reason of Object.keys(W.CHK_LABEL).concat(['not_set_up', 'failed'])) {
    for (const kind of ['sql', 'redis', 'mongo']) for (const setup of [false, true]) {
      const t = W.chkFix(reason, kind, setup);
      assert.ok(t.length < 140, reason + ' is short');
      assert.ok(!/\n/.test(t));
    }
  }
  assert.equal(W.chkFix('ok', 'sql', false), '');
});

test('a passed sentence loses its leading Works; a failed one is kept whole', () => {
  assert.equal(C.plainSentence(ans()), 'SQL Server answered and accepted the sign-in.');
  const bad = ans({ ok: false, reasonCode: 'login_refused', plain: 'Works. is not a word here' });
  assert.equal(C.plainSentence(bad), 'Works. is not a word here');
});

test('stateOf: not set up beats everything; running, passed, failed and not checked yet', () => {
  assert.equal(C.stateOf(undefined, false), 'notset');
  assert.equal(C.stateOf(undefined, true), 'idle');
  assert.equal(C.stateOf({ phase: 'run', startedAt: 1, at: 0, lockUntil: 0 }, true), 'run');
  assert.equal(C.stateOf(C.finishedEntry(1, ans(), 10), true), 'ok');
  assert.equal(C.stateOf(C.finishedEntry(1, ans({ ok: false, reasonCode: 'timeout' }), 10), true), 'fail');
  assert.equal(C.stateOf(C.failedEntry(1, 10), true), 'fail');
  assert.equal(C.stateOf(C.finishedEntry(1, ans({ ok: false, reasonCode: 'not_set_up' }), 10), true), 'notset', 'the app saying not set up is a Not set up sticker');
});

test('a refused sign-in closes Check again for a few seconds; other failures do not', () => {
  const refused = C.finishedEntry(1000, ans({ ok: false, reasonCode: 'login_refused' }), 2000);
  assert.equal(refused.lockUntil, 2000 + C.LOCK_AFTER_REFUSAL_MS);
  assert.equal(C.isLocked(refused, 2001), true);
  assert.equal(C.isLocked(refused, 2000 + C.LOCK_AFTER_REFUSAL_MS), false);
  assert.equal(C.isLocked(C.finishedEntry(1000, ans({ ok: false, reasonCode: 'timeout' }), 2000), 2001), false);
  assert.equal(C.isLocked(undefined, 5), false);
});

test('the running counter never passes the 8 second budget', () => {
  assert.equal(C.secondsUsed(1000, 1000), 0);
  assert.equal(C.secondsUsed(1000, 4500), 3);
  assert.equal(C.secondsUsed(1000, 90000), 8);
});

test('summaryText says what is left to do', () => {
  assert.equal(C.summaryText(['notset', 'notset', 'notset']), W.CHK_TEXT.summaryNone);
  assert.equal(C.summaryText(['idle', 'notset', 'idle']), '');
  assert.equal(C.summaryText(['run', 'idle', 'notset']), W.CHK_TEXT.summaryRunning(1));
  assert.equal(C.summaryText(['ok', 'ok', 'notset']), W.CHK_TEXT.summaryAll(2));
  assert.equal(C.summaryText(['fail', 'fail', 'notset']), W.CHK_TEXT.summaryNonePassed);
  assert.equal(C.summaryText(['ok', 'fail', 'idle']), W.CHK_TEXT.summaryMixed(1, 3, 1));
});

test('addresses: port, host and same machine', () => {
  assert.equal(C.parsePort('6379'), 6379);
  assert.equal(C.parsePort(' 65535 '), 65535);
  for (const bad of ['', '0', '65536', '12ab', '-1', '1.5']) assert.equal(C.parsePort(bad), 0, bad);
  assert.equal(C.hostOf('mongodb://user:pw@Db1.Example.com:27017/admin?x=1'), 'db1.example.com');
  assert.equal(C.hostOf('sql01:1433'), 'sql01');
  assert.equal(C.hostOf('[::1]:6379'), '::1');
  assert.equal(C.hostOf('a:27017,b:27017'), 'a');
  assert.equal(C.hostOf(''), '');
  assert.equal(C.sameHost('localhost', '127.0.0.1'), true);
  assert.equal(C.sameHost('mongodb://localhost:27017', '127.0.0.1'), true);
  assert.equal(C.sameHost('sql01', 'sql02'), false);
  assert.equal(C.sameHost('', ''), false);
});

const sql = [{ id: 's1', label: 'Main', server: 'sql01' }, { id: 's2', label: 'Other', server: 'sql02' }];
const mongo = [{ id: 'm1', label: 'Local mongo', server: 'mongodb://localhost:27017' }];
const input = (over) => ({ thisPc: false, serverHost: '', sql, mongo, picks: {}, typed: { host: '', port: '6379' }, ...over });

test('another server: a saved server entry picks the matching SQL entry, else a picker is offered', () => {
  const r = C.resolveSources(input({ serverHost: 'SQL01' }));
  assert.equal(r.sql.set, true);
  assert.equal(r.sql.savedId, 's1');
  assert.equal(r.sql.autoPicked, true);
  const none = C.resolveSources(input({ serverHost: 'elsewhere' }));
  assert.equal(none.sql.set, false);
  assert.equal(none.sql.candidates.length, 2);
  const picked = C.resolveSources(input({ serverHost: 'elsewhere', picks: { sql: 's2' } }));
  assert.equal(picked.sql.savedId, 's2');
  assert.equal(picked.sql.autoPicked, false);
});

test('this PC: SQL is the recorder\'s own login, Redis comes from the recorder, Mongo matches localhost', () => {
  const r = C.resolveSources(input({ thisPc: true, pc: { sqlInstalled: true, redisState: 'ok', redisPort: 6380 } }));
  assert.equal(r.sql.set, true);
  assert.equal(r.sql.thisPc, true);
  assert.deepEqual(C.requestFor(r.sql, ''), { kind: 'sql', thisPc: true });
  assert.equal(r.redis.host, '127.0.0.1');
  assert.equal(r.redis.port, 6380);
  assert.equal(r.redis.askAddress, false);
  assert.equal(r.mongo.savedId, 'm1');
  const none = C.resolveSources(input({ thisPc: true, pc: { sqlInstalled: false, redisState: 'not-installed' } }));
  assert.equal(none.sql.set, false);
  assert.equal(none.redis.set, false);
  assert.equal(none.redis.askAddress, true);
});

test('Redis on another server without a saved entry asks for the address; the password goes only into the request', () => {
  const ask = C.resolveSources(input({ typed: { host: ' redis01 ', port: '6380' } }));
  assert.equal(ask.redis.askAddress, true);
  assert.equal(ask.redis.host, 'redis01');
  assert.equal(ask.redis.port, 6380);
  assert.deepEqual(C.requestFor(ask.redis, 'pw-typed'), { kind: 'redis', host: 'redis01', port: 6380, password: 'pw-typed' });
  assert.equal(C.requestFor(C.resolveSources(input()).redis, ''), W.CHK_TEXT.redisNeedHost);
  assert.equal(C.requestFor(C.resolveSources(input({ typed: { host: 'h', port: 'x' } })).redis, ''), W.CHK_TEXT.redisNeedPort);
  const saved = C.resolveSources(input({ serverHost: 'redis02' }));
  assert.equal(saved.redis.askAddress, false);
  assert.equal(saved.redis.host, 'redis02');
});

test('a result entry never holds a typed password', () => {
  const e = C.finishedEntry(1, ans({ kind: 'redis' }), 5);
  assert.ok(!JSON.stringify(e).includes('pw-typed'));
  const src = read('src/lib/blackboxCheck.svelte.ts');
  assert.ok(!/localStorage|sessionStorage/.test(src), 'nothing is stored');
});

test('runInOrder asks one at a time and stops between two when cancelled', async () => {
  let inFlight = 0, peak = 0;
  const seen = [];
  const jobs = ['a', 'b', 'c'].map((key) => ({ key, body: () => ({ kind: 'sql' }) }));
  const asked = await C.runInOrder(jobs, async (job) => {
    inFlight++; peak = Math.max(peak, inFlight);
    await new Promise((r) => setTimeout(r, 5));
    seen.push(job.key); inFlight--;
  }, () => false);
  assert.equal(asked, 3);
  assert.equal(peak, 1);
  assert.deepEqual(seen, ['a', 'b', 'c']);
  let stop = false;
  const some = await C.runInOrder(jobs, async (job) => { seen.push(job.key); if (job.key === 'a') stop = true; }, () => stop);
  assert.equal(some, 1);
});

test('the shared component is the only place that asks, and the pop-ups and steps use it', () => {
  for (const f of ['src/components/blackboxWizard/StepSql.svelte', 'src/components/blackboxWizard/StepRedis.svelte', 'src/components/BlackboxRedisConnect.svelte', 'src/components/BlackboxMongoConnect.svelte']) {
    assert.match(read(f), /SetupCheck/, f + ' embeds the shared check');
  }
  assert.match(read('src/components/BlackboxPanel.svelte'), /ConnectionsSection/);
  assert.match(read('src/components/BlackboxPanel.svelte'), /ConnectionChips/);
  for (const f of ['src/components/blackboxCheck/CheckConnection.svelte', 'src/components/blackboxCheck/ConnectionsSection.svelte', 'src/components/blackboxCheck/SetupCheck.svelte']) {
    assert.ok(!/api\.checkConnection/.test(read(f)), f + ' goes through the store, not api directly');
  }
});

test('this PC: MongoDB is the recorder\'s own saved login when the recorder reports it, else a saved connection is picked', () => {
  for (const state of ['ok', 'credential-needed', 'auth-refused', 'wide', 'denied', 'down', 'not-trusted', 'no-credential-needed']) {
    const r = C.resolveSources(input({ thisPc: true, pc: { sqlInstalled: true, mongoState: state } })).mongo;
    assert.equal(r.set, true, state);
    assert.equal(r.thisPc, true, state);
    assert.equal(r.candidates.length, 0, state);
    assert.deepEqual(C.requestFor(r, ''), { kind: 'mongo', thisPc: true }, state);
  }
  for (const state of ['not-installed', 'unknown', '', undefined]) {
    const r = C.resolveSources(input({ thisPc: true, pc: { sqlInstalled: true, mongoState: state } })).mongo;
    assert.equal(r.thisPc, false, String(state));
    assert.equal(r.savedId, 'm1', String(state)); // a saved connection to localhost is still used
  }
  // Another server never asks this PC's recorder.
  assert.equal(C.resolveSources(input({ thisPc: false, pc: { mongoState: 'ok' } })).mongo.thisPc, false);
});

test('the status pop-up carries the Words used here fold, the chips show mark and name only, and Check all three is never disabled for nothing', () => {
  const section = read('src/components/blackboxCheck/ConnectionsSection.svelte');
  assert.match(section, /<CheckWords \/>/);
  assert.doesNotMatch(section, /disabled=\{!anySet/);
  assert.match(section, /white-space: nowrap/);
  const chips = read('src/components/blackboxCheck/ConnectionChips.svelte');
  assert.doesNotMatch(chips, /class="word"/);
  assert.match(chips, /title=\{CHK_KIND\[k\]/);
});
