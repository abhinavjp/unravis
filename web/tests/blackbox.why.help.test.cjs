const assert = require('node:assert/strict');
const test = require('node:test');
const { loadTypeScript } = require('./helpers/loadTs.cjs');

const { whyText, ruleRows, cardHelp, notKnownReason } = loadTypeScript('src/lib/blackboxWhy.ts');
const { BBY_TEXT, BBY_RULES, blackboxWhyCopyEntries } = loadTypeScript('src/lib/copy/blackboxWhyCopy.ts');
const { lintScreenStrings } = loadTypeScript('src/lib/copy/copylint.ts');
const { deck } = loadTypeScript('src/lib/copy/deck.ts');

test('the Why line says this PC or another server on every surface, from one copy file', () => {
  for (const surface of ['status', 'connect', 'change', 'apply']) {
    const pc = whyText(true, surface); const other = whyText(false, surface);
    assert.notEqual(pc, other, surface + ' differs');
    assert.match(pc, /this PC/i); assert.match(other, /another server/i);
  }
  assert.equal(whyText(true, 'status'), BBY_TEXT.whyPcStatus);
  assert.equal(whyText(false, 'connect'), BBY_TEXT.whyRemoteConnect);
});

test('the rule table has a thing, a this-PC cell and an another-server cell on every row', () => {
  assert.equal(ruleRows(), BBY_RULES);
  assert.ok(ruleRows().length >= 8);
  for (const r of ruleRows()) { assert.equal(r.length, 3); assert.ok(r.every((c) => c.length > 0)); }
  const redisRow = ruleRows().find((r) => r[0] === 'Redis card');
  assert.match(redisRow[2], /Not known from here/);
});

test('How to set it up carries the steps, the recorder text and a copy text that has no backticks', () => {
  const scripts = { sql: 'CREATE LOGIN x;', redis: 'ACL SETUSER a', mongo: 'db.createRole()' };
  for (const db of ['sql', 'redis', 'mongo']) {
    const h = cardHelp(db, scripts);
    assert.ok(h.steps.length >= 3);
    assert.equal(h.script, scripts[db]);
    assert.ok(h.copyText.startsWith('1. '));
    assert.ok(h.copyText.endsWith(scripts[db]), 'the text to run is last');
    assert.ok(!h.copyText.includes('`'), 'the clipboard has plain text');
    assert.ok(notKnownReason(db).length > 20);
  }
  const none = cardHelp('sql', undefined);
  assert.equal(none.script, ''); assert.ok(!none.copyText.includes('\n\n'));
});

test('no step or script asks for a password to be typed into Unravis or printed', () => {
  const all = [...BBY_TEXT.howSql, ...BBY_TEXT.howRedis, ...BBY_TEXT.howMongo].join('\n');
  assert.match(all, /standard input/);
  assert.match(all, /never printed/i);
});

test('the new copy passes the copy lint and has no em dash', () => {
  const entries = blackboxWhyCopyEntries();
  assert.ok(entries.length > 60);
  assert.deepEqual(lintScreenStrings(entries, deck.terms), []);
  for (const e of entries) assert.ok(!/\u2014/.test(e.text), e.id);
});

const fs = require('node:fs');
const path = require('node:path');
const read = (...p) => fs.readFileSync(path.join(__dirname, '..', ...p), 'utf8');

test('every Blackbox pop-up mounts the one Why line, and the cards mount help and Change', () => {
  for (const f of ['BlackboxRedisConnect', 'BlackboxMongoConnect']) {
    assert.match(read('src', 'components', f + '.svelte'), /<WhyLine thisPc=\{true\} surface="connect" \/>/, f);
  }
  const cards = read('src', 'components', 'BlackboxStatusCards.svelte');
  assert.match(cards, /\{#if c\.help\}<CardHelp db=\{c\.help\} scripts=\{helpScripts\} \/>\{\/if\}/);
  assert.match(cards, /data-card-change=\{c\.change\}/);
  const panel = read('src', 'components', 'BlackboxPanel.svelte');
  // The status line sits under the headline, before the Connections section it explains (fidelity pass against the approved prototype).
  assert.match(panel, /<WhyLine thisPc=\{item\.thisPc\} surface="status" \/>\s*<ConnectionsSection/);
  assert.match(panel, /<WhyLine thisPc=\{current\.thisPc\} surface="apply" \/>/);
  assert.match(panel, /helpScripts=\{list\?\.helpScripts\}/);
  assert.match(panel, /<ChangeStep db=\{changeDb\} found=\{thisPc\.settings\}/);
  const change = read('src', 'components', 'BlackboxChangeStep.svelte');
  assert.match(change, /<WhyLine thisPc=\{true\} surface="change" \/>/);
  assert.match(change, /<StepSql bind:wizard \/>/); assert.match(change, /<StepRedis bind:wizard \/>/);
  assert.match(change, /BT\.applyLocked/, 'the locked-field reason is the one the Apply screen already says');
});

test('the wizard says MongoDB is set up after the Blackbox exists, and adds no step', () => {
  const place = read('src', 'components', 'BlackboxPlaceWizard.svelte');
  assert.equal((place.match(/\{@render mongoLater\(\)\}/g) ?? []).length, 3, 'after the record, SQL and Redis steps');
  assert.match(place, /data-mongo-open/);
  const wiz = loadTypeScript('src/lib/blackboxWizard.ts');
  const w = wiz.initialState();
  assert.ok(!wiz.steps({ ...w, where: 'pack' }).some((s) => /mongo/i.test(s)), 'no Mongo step');
  assert.match(BBY_TEXT.mongoLater, /^MongoDB is set up after the Blackbox exists\.$/);
});
