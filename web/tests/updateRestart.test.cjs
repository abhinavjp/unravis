const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');
const test = require('node:test');
const { loadTypeScript } = require('./helpers/loadTs.cjs');

// After "Update now" the page that pressed it must not stay stuck on "Installing" next to "Unravis has stopped" (owner screenshot, rc.78).
// It waits for the app to come back at its own address and reloads onto the new version; when the app came back somewhere else it says
// "opened in a new window". docs/ui/update-restart-flow.md has the whole flow.

const root = path.join(__dirname, '..');
const NEW_COPY = { open: 'http://127.0.0.1:49999/launch?c=abc' };
const flush = () => new Promise((resolve) => setImmediate(resolve));
const netError = () => new TypeError('Failed to fetch');
const launched = { status: 'available', latest: '1.3.0', current: '1.2.0', url: '', install: { state: 'launched', version: '1.3.0' } };

function setup(t, api) {
  const doc = { visibilityState: 'visible', hasFocus: () => true, addEventListener() {}, removeEventListener() {} };
  const reloads = { count: 0, opened: [] }; // the page loads once more: a plain reload, or the new copy's one-time link
  globalThis.document = doc;
  globalThis.window = { addEventListener() {}, removeEventListener() {}, location: { reload() { reloads.count += 1; }, replace(to) { reloads.count += 1; reloads.opened.push(to); } } };
  globalThis.localStorage = { getItem: () => null, setItem() {}, removeItem() {} };
  t.mock.timers.enable({ apis: ['setTimeout', 'Date'], now: 5_000_000 });
  const core = loadTypeScript('src/lib/livenessCore.ts');
  core.resetLiveness();
  const mod = loadTypeScript('src/lib/updateState.svelte.ts', { './api': { api }, './updateCheck': { updatePreviewNow: () => '' } });
  const tick = async (ms) => { let left = ms; do { const step = Math.min(left, 250); t.mock.timers.tick(step); await flush(); left -= step; } while (left > 0); };
  return { mod, core, reloads, tick, done() { core.resetLiveness(); t.mock.timers.reset(); delete globalThis.document; delete globalThis.window; delete globalThis.localStorage; } };
}

/** An app that has quit: the status read fails. `probe` is what the "is it back" call answers. */
function quitApp(probe) {
  const state = { alive: true, probes: 0, probe, version: '1.2.0' };
  return {
    state,
    api: {
      updateInstall: async () => launched,
      updateStatus: async () => { if (!state.alive) throw netError(); return state.version === '1.2.0' ? launched : { status: 'latest', latest: '1.3.0', current: state.version, url: '' }; },
      probeReturn: async () => { state.probes += 1; return state.probe(); },
    },
  };
}

async function launchAndLose(h, app) {
  await h.mod.startUpdateInstall();
  app.state.alive = false;
  await h.tick(6000); // two probes with no answer: the page knows the app is gone
}

test('stuck Installing: the app quit and came back at the same address, so the page opens it once', async (t) => {
  const app = quitApp(async () => 'down');
  const h = setup(t, app.api);
  try {
    await launchAndLose(h, app);
    assert.equal(h.mod.appLink.gone, true);
    assert.equal(h.mod.restart.phase, 'restarting', 'while it waits, the page says restarting, not stopped');
    app.state.probe = async () => NEW_COPY;
    app.state.alive = true;
    app.state.version = '1.3.0';
    await h.tick(2000);
    assert.deepEqual(h.reloads.opened, [NEW_COPY.open], 'the new session comes only through the one-time link');
    assert.equal(h.core.sessionHeld(), true, 'the old token is never sent to the new copy');
    await h.tick(10_000);
    assert.equal(h.reloads.count, 1, 'reloads once, not in a loop');
  } finally { h.done(); }
});

test('Installing and "Unravis has stopped" at once: no stopped or earlier-run banner while the update restart is expected', async (t) => {
  const app = quitApp(async () => 'down');
  const h = setup(t, app.api);
  try {
    await launchAndLose(h, app);
    h.core.noteCheckUnreachable(); // the 20-second light check failing
    h.core.noteUnreachable(); h.core.noteUnreachable(); h.core.noteUnreachable();
    h.core.noteRefused(); // the new run answers with another session
    const live = h.core.livenessSnapshot();
    assert.equal(live.stopped, false);
    assert.equal(live.earlier, false);
  } finally { h.done(); }
});

/** An app behind the real rule of the request layer: a call that carries the token goes out only while the page does not hold it. */
function watchedApp(h) {
  const app = { probe: 'back', reply: launched, log: [], alive: true };
  const tokenCall = (name, answer) => async () => {
    if (h.core.sessionHeld()) throw netError(); // api.ts request(): nothing is sent
    app.log.push(name);
    if (!app.alive) throw netError();
    return answer();
  };
  app.api = {
    updateInstall: tokenCall('install', () => app.reply),
    updateStatus: tokenCall('status', () => app.reply),
    updateDownload: tokenCall('download', () => app.reply),
    uiPresence: tokenCall('presence', () => ({ ok: true })),
    probeReturn: async () => { app.log.push('probe'); return app.probe; },
  };
  return app;
}

function held(t) {
  let inner;
  const h = setup(t, new Proxy({}, { get: (_, name) => inner.api[name] }));
  inner = watchedApp(h);
  return { h, app: inner };
}

/** Every token-carrying call after the launch must come straight after a probe. */
function assertEveryTokenCallProved(log) {
  log.slice(1).forEach((name, i) => { if (name !== 'probe') assert.equal(log[i], 'probe', `${name} was sent without a proof: ${log.join(' ')}`); });
}

test('token safety: nothing carries the token once the launch is known, until a probe proved the app', async (t) => {
  const { h, app } = held(t);
  try {
    await h.mod.startUpdateInstall();
    assert.equal(h.core.sessionHeld(), true, 'held at once, before any read has failed');
    app.alive = false; // the app quits and another program takes the port before the page has looked
    app.probe = 'down';
    await h.mod.refreshUpdateStatus();
    await h.mod.startUpdateInstall();
    await h.mod.startUpdateDownload();
    await h.mod.checkAppAgain();
    await h.tick(10_000);
    assert.deepEqual(app.log.filter((name) => name !== 'probe'), ['install']);
    assert.equal(h.mod.restart.phase, 'restarting');
  } finally { h.done(); }
});

test('token safety: a squatter at the old address before the first look gets no token', async (t) => {
  const { h, app } = held(t);
  try {
    await h.mod.startUpdateInstall();
    app.probe = 'refused';
    await h.tick(20_000);
    assert.deepEqual(app.log, ['install', 'probe']);
    assert.equal(h.mod.restart.phase, 'newWindow');
    assert.equal(h.core.sessionHeld(), true);
    assert.equal(h.reloads.count, 0);
  } finally { h.done(); }
});

test('a long setup: each status read follows a proof, and no stopped banner appears past RESTART_EXPECT_MS', async (t) => {
  const { h, app } = held(t);
  try {
    await h.mod.startUpdateInstall();
    for (let minute = 0; minute < 20; minute++) {
      await h.tick(60_000);
      h.core.noteCheckUnreachable(); // the light check, which the hold makes fail
      assert.equal(h.core.livenessSnapshot().stopped, false, `minute ${minute}`);
    }
    assert.equal(h.mod.restart.phase, 'none');
    assert.equal(h.mod.appLink.gone, false);
    assert.equal(h.core.sessionHeld(), true);
    assert.equal(h.reloads.count, 0);
    assertEveryTokenCallProved(app.log);
  } finally { h.done(); }
});

test('a cancelled setup: the old app proves itself, says it is no longer launched, and the page is back to normal', async (t) => {
  const { h, app } = held(t);
  try {
    await h.mod.startUpdateInstall();
    await h.tick(6000); // still launched
    app.reply = { ...launched, install: { state: 'failed', version: '1.3.0', error: 'cancelled' } };
    await h.tick(2000);
    assertEveryTokenCallProved(app.log);
    assert.equal(h.core.sessionHeld(), false);
    assert.equal(h.mod.restart.phase, 'none');
    assert.equal(h.mod.updates.reply.install.state, 'failed');
    assert.equal(h.reloads.count, 0);
    const probes = app.log.filter((name) => name === 'probe').length;
    await h.tick(10_000);
    assert.equal(app.log.filter((name) => name === 'probe').length, probes, 'the watch has ended');
    h.core.noteCheckUnreachable();
    assert.equal(h.core.livenessSnapshot().stopped, true);
  } finally { h.done(); }
});

test('token safety: an answer at the old address that cannot prove itself is never reloaded onto, and the page stays on hold', async (t) => {
  const app = quitApp(async () => 'down');
  const h = setup(t, app.api);
  try {
    await launchAndLose(h, app);
    app.state.probe = async () => 'refused';
    await h.tick(2000);
    assert.equal(h.reloads.count, 0);
    assert.equal(h.mod.restart.phase, 'newWindow');
    assert.equal(h.core.sessionHeld(), true, 'still nothing is sent to whatever is there');
  } finally { h.done(); }
});

test('token safety: a changed version seen at the address does not reload the page unless the app proves itself', async (t) => {
  for (const answer of ['down', 'refused']) {
    const h = setup(t, { probeReturn: async () => answer });
    try {
      h.mod.noteAppVersion('1.2.0', 'aaa');
      h.mod.noteAppVersion('1.3.0', 'bbb');
      await flush(); await flush();
      assert.equal(h.reloads.count, 0, answer + ' is not a proof');
    } finally { h.done(); }
  }
});

test('the app came back on another address: the page says a new window opened and does not reload', async (t) => {
  const app = quitApp(async () => 'down');
  const h = setup(t, app.api);
  try {
    await launchAndLose(h, app);
    app.state.probe = async () => 'refused'; // another run answers here
    await h.tick(2000);
    assert.equal(h.mod.restart.phase, 'newWindow');
    assert.equal(h.reloads.count, 0);
    const before = app.state.probes;
    await h.tick(20_000);
    assert.equal(app.state.probes, before, 'it stops asking once it knows');
  } finally { h.done(); }
});

test('nothing answers for 90 seconds: the page stops waiting and says a new window opened', async (t) => {
  const app = quitApp(async () => 'down');
  const h = setup(t, app.api);
  try {
    await launchAndLose(h, app);
    await h.tick(60_000);
    assert.equal(h.mod.restart.phase, 'restarting', 'still within the wait');
    await h.tick(40_000);
    assert.equal(h.mod.restart.phase, 'newWindow', 'the modal never stays stuck');
    assert.equal(h.reloads.count, 0);
  } finally { h.done(); }
});

test('Check again after "opened in a new window" looks for the app at this address once more', async (t) => {
  const app = quitApp(async () => 'down');
  const h = setup(t, app.api);
  try {
    await launchAndLose(h, app);
    await h.tick(100_000);
    assert.equal(h.mod.restart.phase, 'newWindow');
    app.state.probe = async () => NEW_COPY;
    app.state.alive = true;
    app.state.version = '1.3.0';
    await h.mod.checkAppAgain();
    assert.equal(h.mod.restart.phase, 'restarting');
    await h.tick(2000);
    assert.equal(h.reloads.count, 1);
  } finally { h.done(); }
});

test('a background tab still follows the restart: it uses plain timers, not the visible-only poll', async (t) => {
  const app = quitApp(async () => 'down');
  const h = setup(t, app.api);
  try {
    globalThis.document.visibilityState = 'hidden';
    await launchAndLose(h, app);
    assert.equal(h.mod.restart.phase, 'restarting');
    app.state.probe = async () => NEW_COPY;
    app.state.alive = true;
    app.state.version = '1.3.0';
    await h.tick(2000);
    assert.equal(h.reloads.count, 1);
  } finally { h.done(); }
});

test('the app was back before the page looked: a newer version on the same address reloads the page', async (t) => {
  let reply = launched;
  const calls = [];
  const h = setup(t, {
    updateInstall: async () => launched,
    updateStatus: async () => reply,
    probeReturn: async () => { calls.push('probe'); return NEW_COPY; },
  });
  try {
    await h.mod.startUpdateInstall();
    reply = { status: 'latest', latest: '1.3.0', current: '1.3.0', url: '', install: { state: 'idle', version: '' } };
    await h.tick(3000);
    await flush();
    assert.equal(h.reloads.count, 1);
    assert.deepEqual(calls, ['probe'], 'one proven answer is enough');
  } finally { h.done(); }
});

test('the update did not happen (same version, not launched): the page goes back to normal and never reloads', async (t) => {
  let reply = launched;
  const h = setup(t, { updateInstall: async () => launched, updateStatus: async () => reply, probeReturn: async () => 'back' });
  try {
    await h.mod.startUpdateInstall();
    reply = { ...launched, install: { state: 'failed', version: '1.3.0', error: 'x' } };
    await h.tick(3000);
    assert.equal(h.reloads.count, 0);
    assert.equal(h.mod.restart.phase, 'none');
    h.core.noteCheckUnreachable();
    assert.equal(h.core.livenessSnapshot().stopped, true, 'a real stop is reported again once the restart is no longer expected');
  } finally { h.done(); }
});

test('an update applied while nobody watched: a changed version on the light check reloads this old page', async (t) => {
  const h = setup(t, { probeReturn: async () => 'back' });
  try {
    h.mod.noteAppVersion('1.2.0', 'aaa');
    h.mod.noteAppVersion('1.2.0', 'aaa');
    await flush();
    assert.equal(h.reloads.count, 0, 'the same version is no reason to reload');
    h.mod.noteAppVersion('1.3.0', 'bbb');
    await flush(); await flush();
    assert.equal(h.reloads.count, 1);
    h.mod.noteAppVersion('1.4.0', 'ccc');
    await flush(); await flush();
    assert.equal(h.reloads.count, 1, 'once per page');
  } finally { h.done(); }
});

test('readReturnStatus: a 2xx is the app, a 401 is another run, anything else is not yet', () => {
  const { readReturnStatus } = loadTypeScript('src/lib/updateLink.ts');
  assert.equal(readReturnStatus(200), 'back');
  assert.equal(readReturnStatus(204), 'back');
  assert.equal(readReturnStatus(401), 'refused');
  assert.equal(readReturnStatus(404), 'down');
  assert.equal(readReturnStatus(502), 'down');
});

test('the restarting words are one sentence shared by the bar and the window', () => {
  const link = loadTypeScript('src/lib/updateLink.ts');
  const { UPD_TEXT } = loadTypeScript('src/lib/copy/updatesCopy.ts');
  assert.equal(link.RESTARTING_NOTE, UPD_TEXT.restartingSub);
});

test('updatePhase: a page left behind by the restart says restarted, whatever the last reply said', () => {
  const { updatePhase, chipState } = loadTypeScript('src/lib/updatesPage.ts');
  assert.equal(updatePhase(launched, false), 'installing');
  assert.equal(updatePhase(launched, false, true), 'restarted');
  assert.notEqual(chipState(launched, true).pip, 'busy', 'the top bar chip stops saying Updating');
});

test('no script is fetched from the old address while an update restart is expected, and again once it did not happen', async (t) => {
  const { h, app } = held(t);
  let fetched = 0;
  const load = () => h.core.loadCode(async () => { fetched += 1; return 'code'; });
  try {
    assert.equal(await load(), 'code');
    h.core.keepReturnSecret('s'.repeat(43)); // api.ts, from the launched reply
    await assert.rejects(load());
    await h.mod.startUpdateInstall();
    await h.tick(6000);
    await assert.rejects(load());
    assert.equal(fetched, 1);
    app.reply = { ...launched, install: { state: 'failed', version: '1.3.0', error: 'cancelled' } };
    await h.tick(2000);
    assert.equal(h.core.returnSecret(), '', 'a page that is not waiting holds no secret a script could read');
    assert.equal(await load(), 'code');
    h.core.holdSession(true); // launched, but without a secret
    await assert.rejects(load());
  } finally { h.done(); }
});

test('every dynamic import goes through loadCode', () => {
  const files = fs.readdirSync(path.join(root, 'src'), { recursive: true }).filter((f) => /\.(ts|svelte)$/.test(f));
  let seen = 0;
  for (const file of files) {
    const text = fs.readFileSync(path.join(root, 'src', file), 'utf8').replace(/\/\*[\s\S]*?\*\//g, '').replace(/^\s*\/\/.*$/gm, '');
    assert.doesNotMatch(text, /new (Shared)?Worker\(|importScripts|createElement\('script'/, file);
    for (const match of text.matchAll(/\bimport\(/g)) {
      if (/^import\('[^']+'\)\.[A-Za-z]/.test(text.slice(match.index)) && !/^import\('[^']+'\)\.(then|catch|finally)/.test(text.slice(match.index))) continue; // a type
      seen += 1;
      const before = text.slice(0, match.index);
      const list = file === 'App.svelte' && before.lastIndexOf('const analysisViews = [') > before.lastIndexOf('] as const');
      assert.ok(list || /(lazyComponent|loadCode)\(\(\) => $/.test(before), `${file}: ${text.slice(match.index, match.index + 60)}`);
    }
  }
  assert.ok(seen > 20, 'the search still finds the imports');
  const app = fs.readFileSync(path.join(root, 'src/App.svelte'), 'utf8');
  assert.equal(app.match(/analysisViews/g).length, 3, 'the list is taken apart for lazyComponent and preloaded, nothing else');
  assert.match(app, /of analysisViews\) void loadCode<unknown>\(importView\)/);
  assert.match(app, /UpdatesPanel\.preload\(\)/, 'the Updates page is there before anything is launched');
  assert.match(fs.readFileSync(path.join(root, 'src/lib/lazy.ts'), 'utf8'), /loadCode\(importer\)/);
});

test('wiring: the update window, the bar and the header read the restart state, and the page reports itself to the app', () => {
  const panel = fs.readFileSync(path.join(root, 'src/components/UpdatesPanel.svelte'), 'utf8');
  assert.match(panel, /restart\.phase === 'newWindow'/);
  assert.match(panel, /data-view=\{view\}/);
  assert.match(panel, /view === 'moved'/);
  const bar = fs.readFileSync(path.join(root, 'src/components/UpdateBanner.svelte'), 'utf8');
  assert.match(bar, /restart\.phase === 'restarting'/);
  const header = fs.readFileSync(path.join(root, 'src/components/AppHeader.svelte'), 'utf8');
  assert.match(header, /chipState\(updates\.reply, restart\.phase === 'newWindow'\)/);
  const api = fs.readFileSync(path.join(root, 'src/lib/api.ts'), 'utf8');
  assert.match(api, /'\/ui\/returned'/);
});
