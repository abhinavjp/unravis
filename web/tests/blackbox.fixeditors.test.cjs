const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');
const test = require('node:test');
const { loadTypeScript } = require('./helpers/loadTs.cjs');

// The fix buttons of the Blackbox Check box: every failed state of SQL Server, Redis and MongoDB opens the real form for that
// database's details on top of the pop-up. None of them opens the Servers screen or the saved list behind it.
const F = loadTypeScript('src/lib/blackboxFix.ts');
const W = loadTypeScript('src/lib/copy/blackboxCheckCopy.ts');
const { lintCopy } = loadTypeScript('src/lib/copy/copylint.ts');
const root = path.join(__dirname, '..');
const read = (p) => fs.readFileSync(path.join(root, p), 'utf8');

const KINDS = ['sql', 'redis', 'mongo'];
const REASONS = Object.keys(W.CHK_LABEL).concat(['not_set_up', 'failed', 'unknown_reason']);
const ACTIONS = ['open-wizard-server', 'open-wizard-login', 'open-wizard-security', 'open-wizard-database', 'change-saved', 'copy-fix-script', 'ask-server-admin', 'retry', 'none'];
const EDITORS = new Set(['change-step', 'redis-connect', 'mongo-connect', 'sql-form', 'mongo-drawer', 'redis-inline', 'note']);

test('every kind on every kind of Blackbox maps to a real editor', () => {
  for (const kind of KINDS) for (const thisPc of [true, false]) for (const recorderReady of [true, false]) {
    const s = F.fixSurface(kind, { thisPc, recorderReady });
    assert.ok(EDITORS.has(s), kind + ' ' + thisPc + ' ' + recorderReady + ' -> ' + s);
  }
});

test('this PC with its recorder edits in the recorder dialogs; without it, a plain note on top', () => {
  assert.equal(F.fixSurface('sql', { thisPc: true, recorderReady: true }), 'change-step');
  assert.equal(F.fixSurface('redis', { thisPc: true, recorderReady: true }), 'redis-connect');
  assert.equal(F.fixSurface('mongo', { thisPc: true, recorderReady: true }), 'mongo-connect');
  for (const kind of KINDS) assert.equal(F.fixSurface(kind, { thisPc: true, recorderReady: false }), 'note');
});

test('another server: SQL form stacked, MongoDB drawer stacked, Redis boxes inline', () => {
  assert.equal(F.fixSurface('sql', { thisPc: false, recorderReady: false }), 'sql-form');
  assert.equal(F.fixSurface('mongo', { thisPc: false, recorderReady: false }), 'mongo-drawer');
  assert.equal(F.fixSurface('redis', { thisPc: false, recorderReady: false }), 'redis-inline');
});

test('every failed reason code x kind x backend action gets the edit button, and none of them leads to the Servers screen or the saved list', () => {
  for (const reason of REASONS) for (const kind of KINDS) for (const action of ACTIONS) for (const thisPc of [true, false]) {
    const plan = F.fixPlan(kind, action, { thisPc, recorderReady: true });
    assert.equal(plan.edit, true, reason + ' ' + kind + ' ' + action);
    assert.ok(EDITORS.has(plan.surface));
    assert.equal(plan.label, F.FIX_LABEL[kind]);
    // The backend step button stays only for the three that are not edits.
    assert.equal(plan.keepStep, ['open-wizard-login', 'copy-fix-script', 'ask-server-admin'].includes(action), action);
  }
  for (const action of ['open-wizard-server', 'open-wizard-security', 'open-wizard-database', 'change-saved']) assert.ok(F.EDIT_ACTIONS.has(action), action);
  for (const action of ['open-wizard-login', 'copy-fix-script', 'ask-server-admin', 'retry', 'none']) assert.ok(!F.EDIT_ACTIONS.has(action), action);
});

test('the button words name the thing that is changed, in plain words', () => {
  assert.equal(F.FIX_LABEL.redis, 'Change the Redis address');
  assert.equal(F.FIX_LABEL.sql, 'Change how SQL Server is read');
  assert.equal(F.FIX_LABEL.mongo, 'Change the MongoDB connection');
  for (const kind of KINDS) {
    assert.ok(F.FIX_TEXT.noteThisPc(kind).length > 40);
    assert.ok(!/\bSSH\b|\bACL\b|\bURI\b/.test(F.FIX_TEXT.noteThisPc(kind)));
  }
});

test('the check and fix paths never open the Servers screen or the saved list', () => {
  for (const f of ['src/components/blackboxCheck/CheckConnection.svelte', 'src/components/blackboxCheck/ConnectionsSection.svelte', 'src/components/blackboxCheck/SetupCheck.svelte', 'src/lib/blackboxFix.ts', 'src/lib/copy/blackboxCheckCopy.ts']) {
    const src = read(f);
    assert.ok(!/openSidePanel\(\s*'servers'/.test(src), f + ' opens the Servers screen');
    assert.ok(!/openConnections\(\s*'saved'/.test(src), f + ' opens the saved list');
  }
  const panel = read('src/components/BlackboxPanel.svelte');
  assert.ok(!/openConnections\(/.test(panel), 'the pop-up opens no connections drawer behind itself');
  // The destination notes of the old servers/saved steps are gone.
  for (const action of ['open-wizard-server', 'open-wizard-security', 'open-wizard-database', 'change-saved']) assert.equal(W.CHK_DEST[action], undefined, action);
});

test('each editor carries its data-fix-editor marker', () => {
  assert.match(read('src/components/BlackboxChangeStep.svelte'), /fixEditor=\{db\}/);
  assert.match(read('src/components/BlackboxRedisConnect.svelte'), /fixEditor="redis"/);
  assert.match(read('src/components/BlackboxMongoConnect.svelte'), /fixEditor="mongo"/);
  assert.match(read('src/components/blackboxWizard/WizardDialog.svelte'), /data-fix-editor=\{fixEditor\}/);
  assert.match(read('src/components/Drawer.svelte'), /data-fix-editor=\{fixEditor\}/);
  const section = read('src/components/blackboxCheck/ConnectionsSection.svelte');
  assert.match(section, /data-fix-editor="redis"/);
  assert.match(section, /fixEditor="sql"/);
  assert.match(section, /fixEditor=\{noteKind\}/);
  assert.match(read('src/components/ConnectionsDrawer.svelte'), /fixEditor=\{panels\.connectionStacked \? 'mongo' : undefined\}/);
});

test('an editor opened from inside the pop-up stacks above it with its own scrim', () => {
  const css = read('src/app.css');
  assert.match(css, /--drawer-z-stacked-scrim:\s*60/);
  assert.match(css, /--drawer-z-stacked:\s*61/);
  assert.match(css, /\.drawer-scrim\.stacked/);
  assert.match(css, /\.connections-drawer\.stacked/);
  const section = read('src/components/blackboxCheck/ConnectionsSection.svelte');
  assert.match(section, /<Drawer[^>]*\bstacked\b[^>]*fixEditor="sql"/);
  assert.match(section, /openConnectionsStacked\(/);
  // A native modal dialog is in the top layer, which no z-index beats: a stacked drawer is moved INTO the open modal dialog.
  const drawer = read('src/components/Drawer.svelte');
  assert.equal((drawer.match(/use:liftIntoModal={stacked}/g) ?? []).length, 2, 'scrim and box are both lifted');
  const host = read('src/lib/stackHost.ts');
  assert.ok(host.includes(".matches(':modal')"));
  assert.ok(host.includes('host.appendChild(node)'));
  assert.ok(!section.includes('document.body.appendChild'));
});

test('the Redis boxes of another server are always shown, with the password, and the button focuses the host', () => {
  const section = read('src/components/blackboxCheck/ConnectionsSection.svelte');
  assert.match(section, /\{#if k === 'redis' && !item\.thisPc\}/);
  assert.doesNotMatch(section, /k === 'redis' && r\.askAddress\}/);
  assert.match(section, /name="redis-host"/);
  assert.match(section, /name="redis-port"/);
  assert.match(section, /name="db-secret-redis"/);
  assert.match(section, /hostInput\?\.focus\(\)/);
});

test('a typed Redis address wins over the saved one, and the saved one is the starting point', () => {
  const C = loadTypeScript('src/lib/blackboxCheck.ts');
  const base = { thisPc: false, serverHost: 'uk-01', sql: [], mongo: [], picks: {} };
  const saved = C.resolveSources({ ...base, typed: { host: '', port: '6379' } }).redis;
  assert.equal(saved.host, 'uk-01');
  assert.equal(saved.knownHost, 'uk-01');
  const typed = C.resolveSources({ ...base, typed: { host: 'cache-9', port: '6400' } }).redis;
  assert.equal(typed.host, 'cache-9');
  assert.equal(typed.port, 6400);
  assert.deepEqual(C.requestFor(typed, 'pw'), { kind: 'redis', host: 'cache-9', port: 6400, password: 'pw' });
  // This PC always reads its own Redis: a typed address is ignored there.
  const pc = C.resolveSources({ ...base, thisPc: true, pc: { redisState: 'ok', redisPort: 6379 }, typed: { host: 'cache-9', port: '6400' } }).redis;
  assert.equal(pc.host, '127.0.0.1');
});

test('the new words pass the copy lint', () => {
  const entries = [];
  for (const kind of KINDS) {
    entries.push({ id: 'fix-label-' + kind, text: F.FIX_LABEL[kind] }, { id: 'fix-title-' + kind, text: F.FIX_TITLE[kind] }, { id: 'fix-note-' + kind, text: F.FIX_TEXT.noteThisPc(kind) });
    for (const reason of REASONS) for (const setup of [false, true]) entries.push({ id: 'fix-' + reason + kind + setup, text: W.chkFix(reason, kind, setup) });
  }
  for (const id of ['sqlIntro', 'mongoIntro', 'redisIntro', 'portChangeRestarts', 'changeNote']) {
    const t = F.FIX_TEXT[id];
    entries.push({ id: 'fixtext-' + id, text: typeof t === 'function' ? t('this server') : t });
  }
  assert.ok(entries.every((e) => typeof e.text === 'string' && e.text.length > 0 || e.text === ''));
  const bad = entries.filter((e) => /\b(Servers screen|saved list|reasonCode|nextStep)\b/i.test(e.text));
  assert.deepEqual(bad, []);
  assert.deepEqual(lintCopy(W.CHK_LINT, []), []);
});

test('the setup steps carry the same fix button, which takes the person to the field to change in the step itself', () => {
  const setup = read('src/components/blackboxCheck/SetupCheck.svelte');
  assert.ok(setup.includes('onEdit={edit}'));
  assert.ok(setup.includes('name="check-host"'));
  assert.ok(!/openSidePanel|openConnections/.test(setup));
});

test('after a save, focus goes to the row\'s own Check button, because the fix button is replaced by the running check', () => {
  const section = read('src/components/blackboxCheck/ConnectionsSection.svelte');
  assert.ok(section.includes('function giveBack(saved = false)'));
  assert.ok(section.includes('giveBack(true)'));
  assert.ok(section.includes('[data-check-btn]') && section.includes('rowEl.tabIndex = -1'));
});
