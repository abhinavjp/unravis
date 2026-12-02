const assert = require('node:assert/strict');
const test = require('node:test');
const { loadTypeScript } = require('./helpers/loadTs.cjs');

const W = loadTypeScript('src/lib/blackboxWizard.ts');
const { defaultSettings } = loadTypeScript('src/lib/blackbox.ts');

const base = (extra = {}) => ({ ...defaultSettings('web-a'), ...extra });

test('Change starts from what the recorder runs now', () => {
  const w = W.wizardFromSettings(base({ sql: { profile: 'deep', queryText: true, queryTextMaxChars: 2000 }, redis: { profile: 'everything', port: 6380, clients: false, slowArgs: true } }));
  assert.equal(w.where, 'pc');
  assert.deepEqual(W.steps(w).filter((id) => id === 'sql' || id === 'redis'), ['sql', 'redis'], 'both steps apply');
  assert.deepEqual(w.sqlChoice, { profile: 'deep', text: true });
  assert.equal(w.redisChoice.profile, 'everything');
  assert.equal(W.redisRowOn(w.redisChoice, 'clients'), false, 'a row the owner switched off stays off');
  assert.equal(W.redisRowOn(w.redisChoice, 'slowArgs'), true);
  assert.equal(W.redisPresetNow(w.redisChoice), 'custom');
});

test('a plain recorder reads as the Standard choices', () => {
  const w = W.wizardFromSettings(base());
  assert.deepEqual(w.sqlChoice, { profile: 'standard', text: false });
  assert.deepEqual(w.redisChoice, { profile: 'standard', rows: {} });
  assert.equal(W.redisPresetNow(w.redisChoice), 'standard');
});

test('what the step shows is what is saved: reading then writing the same step changes nothing', () => {
  for (const found of [
    base(),
    base({ sql: { profile: 'everything' } }),
    base({ sql: { profile: 'deep', queryText: true, queryTextMaxChars: 2000, extras: ['x'] } }),
    base({ redis: { profile: 'everything', port: 6380 } }),
    base({ redis: { slowlog: false, latency: true, port: 6379 } }),
    base({ redis: { port: 6390, slowArgs: true } })
  ]) {
    const w = W.wizardFromSettings(found);
    assert.deepEqual(W.settingsWithStep(found, w, 'sql').sql, found.sql, 'sql block is the same');
    assert.deepEqual(W.settingsWithStep(found, w, 'redis').redis, found.redis, 'redis block is the same');
    assert.equal(W.settingsWithStep(found, w, 'redis').port, found.port, 'the locked port is untouched');
    assert.equal(W.settingsWithStep(found, w, 'sql').bind, found.bind, 'the locked address is untouched');
  }
});

test('a changed SQL choice writes only the SQL block, and Standard writes none', () => {
  const found = base({ sql: { profile: 'deep', queryText: true, queryTextMaxChars: 2000 }, redis: { port: 6380 } });
  let w = W.wizardFromSettings(found);
  w = W.setSqlProfile(w, 'everything');
  const out = W.settingsWithStep(found, w, 'sql');
  assert.deepEqual(out.sql, { profile: 'everything' }, 'query text goes with the deep profile');
  assert.deepEqual(out.redis, found.redis, 'the other database is untouched');
  w = W.setSqlProfile(w, 'standard');
  assert.equal(W.settingsWithStep(found, w, 'sql').sql, undefined);
  assert.notEqual(found.sql, undefined, 'the input is never changed');
});

test('a changed Redis choice keeps its port, and the standard choice drops the block', () => {
  const found = base({ redis: { profile: 'everything', port: 6380 } });
  let w = W.wizardFromSettings(found);
  w = W.setRedisRow(w, 'clients', false);
  assert.deepEqual(W.settingsWithStep(found, w, 'redis').redis, { port: 6380, profile: 'everything', clients: false });
  const plain = base({ redis: { profile: 'everything' } });
  assert.equal(W.settingsWithStep(plain, W.setRedisProfile(W.wizardFromSettings(plain), 'standard'), 'redis').redis, undefined);
});

test('an untouched Change step is "no difference" whatever order the saved keys are written in', () => {
  const found = base({ redis: { profile: 'everything', port: 6380 }, sql: { profile: 'deep' } });
  const w = W.wizardFromSettings(found);
  assert.equal(W.sameSettings(W.settingsWithStep(found, w, 'redis'), found), true, 'redis: port then profile is the same as profile then port');
  assert.equal(W.sameSettings(W.settingsWithStep(found, w, 'sql'), found), true);
  const other = W.settingsWithStep(found, W.setRedisProfile(w, 'standard'), 'redis');
  assert.equal(W.sameSettings(other, found), false, 'a real change still counts');
});
