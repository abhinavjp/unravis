// Browser tests for the Factory home page (tools/factory/dashboard/home.html + home.js), served by the real server with a stubbed
// /api/snapshot. Fixture: fixtures/home-2026-12-20.json, the approved prototype's real reading of 20 Dec 2026 00:52 (rounds of other
// projects anonymised), plus labelled states derived from it. The page clock is set to the reading's time, so freshness is judged as
// it was then. Skips when Playwright or Chromium is not installed (PRECHECK_NODE_MODULES / PRECHECK_PLAYWRIGHT, as the board test).
//   node tools/factory/dashboard/test-home.mjs            SHOTS=<dir> also writes a screenshot per state and size
// Checks: no scroll and nothing clipped at 1366x768, 1366x657 and 1920x1080; every visible text is a claim with a reading or a fixed
// label; contrast in light and dark; every control opens a drawer that closes on Esc and returns focus; the two corrected review
// findings (live freshness, "no automatic start"); release gates against advisory failures; decision projects; workers against the
// runner; hostile text stays text.
import assert from 'node:assert/strict';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import { createRequire } from 'node:module';
import { test } from 'node:test';
import { fileURLToPath, pathToFileURL } from 'node:url';
import { createDashboard } from './server.mjs';

const here = path.dirname(fileURLToPath(import.meta.url));
const require = createRequire(import.meta.url);
async function browserEngine() {
  const bases = [require, createRequire(path.join(here, '../../e2e/noop.js'))];
  if (process.env.PRECHECK_NODE_MODULES) {
    const dir = path.resolve(process.env.PRECHECK_NODE_MODULES);
    bases.push(createRequire(path.join(path.basename(dir) === 'node_modules' ? path.dirname(dir) : dir, 'noop.js')));
  }
  for (const name of [process.env.PRECHECK_PLAYWRIGHT, 'playwright', 'playwright-core'].filter(Boolean)) {
    for (const resolver of bases) {
      try { const m = await import(pathToFileURL(resolver.resolve(name)).href); const e = m.chromium ?? m.default?.chromium; if (e) return e; } catch { /* next */ }
    }
  }
  return null;
}
const engine = await browserEngine();
const browser = engine ? await engine.launch({ headless: true, executablePath: process.env.PW_CHROMIUM || undefined }).catch(() => null) : null;
const skip = !browser && 'Playwright or Chromium is unavailable';

const BASE = JSON.parse(fs.readFileSync(path.join(here, 'fixtures', 'home-2026-12-20.json'), 'utf8'));
const H = 3600e3, MIN = 60e3;
const clone = (o) => JSON.parse(JSON.stringify(o));
const P = (s) => (id) => s.panels.find((p) => p.id === id);
const gate = (s, id, state, detail) => { const g = P(s)('rc').data.gates.find((x) => x.id === id); g.state = state; if (detail) g.detail = detail; };

// ---------- states (labelled patches on a copy of the real reading) ----------
function calm(s) {
  const now = s.generatedAt, p = P(s), sha = 'c41e9a20';
  const rc = p('rc'); rc.health = 'healthy';
  Object.assign(rc.data, { latest: { tag: 'v0.1.0-rc.97', publishedAt: now - 1.2 * H, sinceHours: 1.2 }, ahead: 9, developCi: { conclusion: 'success', sha, at: now - 20 * MIN },
    auto: { enabled: true, oldSlot: false, why: 'rc-auto.json enables it (mode packet)' }, slotTask: { state: 'Ready', nextRun: now + 1.3 * H }, nextAt: now + 1.3 * H });
  for (const g of rc.data.gates) { g.state = 'pass'; } gate(s, 'github-ci', 'pass', `success on ${sha}`);
  p('backlog').data.developSha = sha + 'f00';
  const ci = p('ci'); ci.health = 'healthy';
  ci.data.running = [{ what: 'pr 1212 into develop', workflow: 'fast-gate.yml', sha: '9ab31c07', minutes: 6 }]; ci.data.queued = [];
  ci.data.develop = [{ workflow: 'ci.yml', conclusion: 'success', sha, at: now - 25 * MIN, reason: null }];
  p('prs').data.rows = [{ number: 1212, harness: 'claude', title: 'BL-1209: reuse evidence across gates', base: 'develop', tally: { pass: 22, fail: 0, wait: 3 }, failing: [], running: ['local/go'], required: null, review: 'no review required or requested' }];
  p('decisions').data.open = [];
  p('watchdog').data.open = []; p('watchdog').health = 'healthy';
  p('tasks').data.rows.forEach((r) => { r.health = 'healthy'; if (r.name === 'Unravis rc slot') { r.state = 'Ready'; r.meaning = null; r.lastResult = 0; } });
  Object.assign(p('usage'), { status: 'OK', health: 'healthy', asOf: now - 6 * MIN, reason: null, data: { weekPct: 38 }, summary: 'hub lanes: 38% of the weekly budget used' });
  p('pipeline').data.blocked = []; p('pipeline').data.stale = [];
  p('stages').data.items.forEach((x) => { x.blockers = []; x.updatedAt = now - 2 * H; });
  p('work').data.jobs = [{ id: 'bl1209-queue-reuse', state: 'running', startedAt: now - 22 * MIN, minutes: 22, health: 'healthy' }];
  const wt = p('claims').data.worktrees; wt.forEach((w, i) => { if (i < 3) { w.ageHours = 0.5; w.kind = ['product', 'product', 'enablement'][i]; } });
  Object.assign(p('homestretch'), { health: 'healthy', summary: 'Home Stretch answers on port 63009', data: { apps: [{ pid: 1, name: 'homestretch.exe', port: 63009 }], url: 'http://127.0.0.1:63009/' } });
  const b = p('backlog').data.tally; Object.assign(b.Must, { done: 41, built: 52, blocked: 0 }); Object.assign(b.Should, { done: 18, built: 40, blocked: 0 });
  p('backlog').data.mustBlocked = [];
  return s;
}
// The slot waits or skipped and product work is late: every gate passes, a next run is set, and nothing is "not scheduled".
const overdue = (s) => { calm(s);
  Object.assign(P(s)('rc').data, { slotCheck: { state: 'fail', detail: 'rcstall:age: product work has waited 51.4 h', outcome: 'skipped' }, slotRun: { outcome: 'skipped', at: s.generatedAt - 5 * MIN }, stalls: [{ id: 'rcstall:age' }] });
  P(s)('watchdog').data.open = [{ id: 'rcstall:age', class: 'release-stalled', since: s.generatedAt - H, escalations: 0, attempts: 0, action: 'No action', evidence: 'late', executor: 'rc-slot' },
    { id: 'task:watchdog-budget', class: 'resource-budget', since: s.generatedAt - H, escalations: 0, attempts: 0, action: 'Investigate the budget.', evidence: 'slow', executor: null }];
  return s; };
// The hourly report's lines, which the saved snapshot is too old to have.
const plan = (s, headline, text) => s.panels.push({ id: 'delivery', title: 'Next release, priorities and corrections', source: 'factory/board/reports', status: 'OK', level: 'ok', asOf: s.generatedAt - 10 * MIN, checkedAt: s.generatedAt,
  limitMs: 90 * MIN, summary: headline, data: { headline, release: [{ label: 'verified', text }], priorities: [{ label: 'unknown', text }], workers: [{ label: 'verified', text }] } });
const STATES = {
  overdue,
  today: (s) => s,
  normal: (s) => calm(s),
  blocked: (s) => { calm(s); const now = s.generatedAt;
    P(s)('decisions').data.open = [{ round: '2026-12-20-rc98-scope', title: 'rc.98 scope: ship without BL-105?', questions: 1, waitingDays: 0.2, holdsRelease: true, project: 'unravis', rank: 0, page: false, detail: [] },
      { round: '2026-12-20-round-b', title: 'Another project: two choices before I build', questions: 2, waitingDays: 1.5, holdsRelease: false, project: null, rank: 3, page: true, detail: [] }];
    Object.assign(P(s)('rc').data, { latest: { tag: 'v0.1.0-rc.97', publishedAt: now - 3.4 * H, sinceHours: 3.4 }, nextAt: null, heldBy: 'decision' }); return s; },
  degraded: (s) => { calm(s); const now = s.generatedAt;
    Object.assign(P(s)('ci'), { status: 'UNAVAILABLE', asOf: null, health: 'unavailable', reason: 'Home Stretch is not answering', summary: 'no reading: Home Stretch is not answering', data: null });
    Object.assign(P(s)('prs'), { asOf: now - 26 * MIN });
    Object.assign(P(s)('usage'), { status: 'UNAVAILABLE', asOf: null, health: 'unavailable', data: null, reason: 'no current AI usage reading', summary: 'no current AI usage reading' });
    P(s)('watchdog').data.open = [{ id: 'dep:homestretch-app', class: 'dependency-down', since: now - 12 * MIN, escalations: 0, attempts: 1, action: 'Restarting Home Stretch', evidence: 'homestretch-app: homestretch.exe is not running' }];
    return s; },
  recovery: (s) => { const now = s.generatedAt;
    P(s)('rc').data.developCi = { conclusion: 'failure', sha: 'f7f7a678', at: now - 30 * MIN }; gate(s, 'github-ci', 'fail', 'failure on f7f7a678');
    P(s)('ci').data.running = [{ what: 're-check develop (full CI)', workflow: 'ci.yml', sha: 'f7f7a678', minutes: 4, recheck: true }];
    P(s)('watchdog').data.open = P(s)('watchdog').data.open.map((e) => ({ ...e, attempts: 1 }));
    return s; },
  // BL-1235: the 20 Dec reality. rc.97 runs (state.json still says rc.96 done); the switch and slot gates fail; Home Stretch is stopped.
  releasing: (s) => { calm(s); const now = s.generatedAt;
    gate(s, 'auto', 'fail', 'rc-auto.json does not exist'); gate(s, 'slot', 'fail', 'Disabled');
    // The 20 Dec live shape: the sweep's count is old, the item records are current. That is not a missing reading.
    Object.assign(P(s)('pipeline'), { status: 'STALE', reading: 'stale', asOf: now - 2 * H });
    for (const g of P(s)('rc').data.gates) g.scope = ['auto', 'slot'].includes(g.id) ? 'next' : 'cut';
    const live = { reading: 'live', source: 'release data folder', asOf: now - MIN };
    s.releaseTruth = { latestPublished: { ...live, tag: 'v0.1.0-rc.96', publishedAt: now - 23 * H }, currentExecution: { ...live, version: '0.1.0-rc.97', stage: 'Pinned', state: 'running', holder: { pid: 54608, alive: true }, candidate: '95b8b31640d3' },
      frozenCandidate: { ...live, commit: '95b8b31640d3', why: 'master head has green CI' }, nextScheduled: { ...live, at: null, text: 'not scheduled: automatic release is OFF' }, mandatory: [], advisory: [] };
    Object.assign(P(s)('homestretch'), { health: 'blocked', summary: 'Home Stretch app is not running on this PC', data: { state: 'stopped', why: 'homestretch.exe is not running', ready: false, url: null, apps: [],
      install: { exe: 'D:\\Projects\\unravis-ci-live\\homestretch.exe', build: { revision: '8c67a8c33', time: '2026-12-02T09:57:02Z', modified: false } },
      actions: [{ id: 'homestretch.open', label: 'Open Home Stretch', consent: false, enabled: false, why: 'it is not ready' }, { id: 'homestretch.start', label: 'Start Home Stretch', consent: true, enabled: true, why: 'starts it and checks it answers' }, { id: 'homestretch.diagnose', label: 'Diagnose', consent: false, enabled: true, why: 'read-only' }] } });
    return s; },
  // Long text and many rows: the layout must still fit, and projects sort and collapse.
  stress: (s) => { const now = s.generatedAt;
    plan(s, 'Next rc.98: preparing the release notes, not before 18:36 UAE · open: 53 urgent, 339 Blackbox, 672 other', 'Next release: 0.1.0-rc.98. '.repeat(12));
    const long = 'A very long decision title that keeps going to see that the inbox wraps it rather than pushing the page past the fold';
    P(s)('decisions').data.open = [
      ...['unravis', 'factory', null, null, 'project-x', 'project-y', 'home stretch', 'unravis'].map((project, i) => ({ round: `r-${i}`, title: `${i}. ${long}`, questions: 3, waitingDays: 8 - i, holdsRelease: i === 7, project, rank: i === 7 ? 0 : project === 'unravis' ? 1 : project === 'factory' || project === 'home stretch' ? 2 : project ? 3 : 4, page: i % 2 === 0, detail: [] }))];
    P(s)('watchdog').data.open = Array.from({ length: 9 }, (_, i) => ({ id: `dep:thing-${i}`, class: 'dependency-down', since: now - i * MIN, escalations: 0, attempts: 0, action: 'no scheduled task starts it', evidence: `thing ${i} is down with a long explanation of why it is down and what was probed` }));
    P(s)('claims').data.worktrees.forEach((w, i) => { w.ageHours = 0.3; w.kind = ['product', 'enablement', 'unclassified'][i % 3]; w.branch = `claude/a-very-long-branch-name-number-${i}-for-layout`; });
    return s; },
  hostile: (s) => { const x = '<img src=x onerror="window.__xss=1">"\'&<b>bold</b>';
    calm(s); plan(s, x, x);
    P(s)('decisions').data.open = [{ round: 'r-x', title: `Round ${x}`, questions: 1, waitingDays: 1, holdsRelease: false, project: x, rank: 4, page: true, detail: [{ title: x, question: x, options: [x], rec: [x] }] },
      { round: 'r-y', title: `Unravis round ${x}`, questions: 1, waitingDays: 1, holdsRelease: false, project: 'unravis', rank: 1, page: false, detail: [{ title: x, question: x, options: [x], rec: [x] }] }];
    P(s)('prs').data.rows = [{ number: 1, harness: x, title: x, base: 'develop', tally: { pass: 0, fail: 1, wait: 0 }, failing: [x], running: [], required: null, review: x }];
    P(s)('watchdog').data.open = [{ id: x, class: x, since: s.generatedAt, escalations: 0, attempts: 0, action: x, evidence: x }];
    P(s)('claims').data.worktrees.forEach((w) => { w.branch = x; w.ageHours = 0.2; w.kind = x; });
    gate(s, 'hold', 'fail', x);
    return s; },
};
const FIT = ['today', 'normal', 'blocked', 'degraded', 'recovery', 'stress', 'releasing'];
// Design text that is not a claim (the claims check fails anything else that has no reading).
const LABELS = [/^Factory$/, /^Home Stretch ↗$/, /^All details$/, /^\?$/, /^·$/, /^Scope$/, /^Build$/, /^Check$/, /^Release$/, /^›$/, /^Needs you$/, /^See why ›$/, /^Answer$/,
  /^Must-haves verified$/, /^work items$/, /^For the factory ·$/, /^Factory parts ·$/, /^Workers$/, /^Runner$/, /^Advisory: holds no release$/, /^holds the release$/, /^advisory$/];

let server, base, tmp;
async function open(state, { width = 1366, height = 768, scheme = 'light', snap } = {}) {
  const value = snap ?? STATES[state](clone(BASE));
  const page = await browser.newPage({ viewport: { width, height }, colorScheme: scheme });
  const errors = []; page.on('pageerror', (e) => errors.push(e.message)); page.on('console', (m) => { if (m.type() === 'error') errors.push(m.text()); });
  await page.clock.install({ time: value.generatedAt + 5000 });
  let answer = { value };
  await page.route('**/api/snapshot', (route) => (answer.value ? route.fulfill({ json: answer.value }) : route.fulfill({ status: 503, body: '{"error":"collector failed"}' })));
  await page.goto(`${base}/`);
  await page.waitForSelector('main.home .line');
  await page.clock.pauseAt(value.generatedAt + 15_000);   // no poll re-renders the page under the checks; fastForward moves it on
  await page.waitForTimeout(50);
  return { page, errors, answer, value };
}
const visibleText = (page) => page.evaluate((labels) => {
  const re = labels.map((s) => new RegExp(s.slice(1, s.lastIndexOf('/'))));
  const bad = []; const w = document.createTreeWalker(document.getElementById('app'), NodeFilter.SHOW_TEXT);
  for (let n; (n = w.nextNode());) { const t = n.textContent.trim(); if (!t) continue; const el = n.parentElement; if (!el.getClientRects().length || el.closest('[data-claim]')) continue; if (!re.some((x) => x.test(t))) bad.push(t); }
  const shown = new Set([...document.querySelectorAll('#app [data-claim]')].map((e) => e.dataset.claim));
  return { bad, claims: window.CLAIMS.filter((c) => shown.has(c.id)) };
}, LABELS.map(String));

// ONLY=<words> runs the subtests whose name has them (while working on one).
const sub = (t, name, fn) => t.test(name, { skip: process.env.ONLY && !name.includes(process.env.ONLY) && 'not selected by ONLY' }, fn);
test('the home page', { skip }, async (t) => {
  tmp = fs.mkdtempSync(path.join(os.tmpdir(), 'home-test-'));
  server = createDashboard({ ctx: { roundsDir: tmp }, collector: async () => BASE, stamp: () => 'x', sameAccount: async () => true });
  const { port } = await server.listen(0); base = `http://127.0.0.1:${port}`;
  t.after(async () => { await server.close(); await browser.close(); fs.rmSync(tmp, { recursive: true, force: true }); });

  await sub(t, 'served with its own script, fonts and a policy without inline scripts', async () => {
    const home = await fetch(`${base}/`, { headers: { Host: `127.0.0.1:${port}` } });
    assert.equal(home.status, 200); const csp = home.headers.get('content-security-policy');
    assert.match(csp, /script-src 'self'(;|$)/); assert.doesNotMatch(csp, /script-src[^;]*unsafe-inline/); assert.match(csp, /font-src 'self'/);
    assert.match(await home.text(), /<script src="\/home\.js" defer><\/script>/);
    assert.equal((await fetch(`${base}/home.js`)).status, 200);
    assert.equal((await fetch(`${base}/fonts/font-plex-sans-600.woff2`)).headers.get('content-type'), 'font/woff2');
    assert.equal((await fetch(`${base}/fonts/font-inter.woff2`)).status, 404, 'only the listed fonts');
    const status = await fetch(`${base}/status`); assert.match(await status.text(), /Unravis Factory status/);
  });

  await sub(t, 'fits without scrolling or clipping, every state and size, with no page error', async () => {
    for (const [width, height] of [[1366, 768], [1366, 657], [1920, 1080]]) for (const state of FIT) {
      const { page, errors } = await open(state, { width, height });
      const r = await page.evaluate(() => { const f = document.querySelector('footer.parts').getBoundingClientRect().top;
        return { sh: document.documentElement.scrollHeight, ih: innerHeight, sw: document.documentElement.scrollWidth, iw: innerWidth,
          clip: [...document.querySelectorAll('main *')].filter((e) => { const b = e.getBoundingClientRect(); return b.height > 0 && b.bottom > f + 1; }).map((e) => e.className || e.tagName).slice(0, 3),
          fonts: [...document.fonts].filter((x) => x.status === 'loaded' && /Plex/.test(x.family)).length }; });
      assert.ok(r.sh <= r.ih && r.sw <= r.iw, `${state} ${width}x${height} scrolls: ${JSON.stringify(r)}`);
      assert.deepEqual(r.clip, [], `${state} ${width}x${height}: content runs under the footer`);
      assert.ok(r.fonts >= 2, `${state}: the Plex fonts load under the policy`);
      assert.deepEqual(errors, [], `${state} ${width}x${height}`);
      if (process.env.SHOTS) { fs.mkdirSync(process.env.SHOTS, { recursive: true }); await page.screenshot({ path: path.join(process.env.SHOTS, `${state}-${width}x${height}.png`) }); }
      await page.close();
    }
  });

  await sub(t, 'BL-1235: a run in progress is the release state; Home Stretch actions ask first and report the verified result', async () => {
    const { page, errors } = await open('releasing');
    assert.equal((await page.textContent('.verdict h1')).trim(), '0.1.0-rc.97 is being released');
    assert.match(await page.textContent('.verdict p'), /Stage Pinned, frozen candidate 95b8b31\. The next cut waits: automatic release is off, the rc slot task will not run\./);
    assert.match(await page.textContent('.line'), /Releasing rc\.97/);
    await page.click('.verdict h1 button');
    const rc = await page.textContent('#dBody');
    assert.match(rc, /Latest published\s*v0\.1\.0-rc\.96/); assert.match(rc, /Running now\s*0\.1\.0-rc\.97: running at Pinned, pid 54608 alive/); assert.match(rc, /Frozen candidate\s*95b8b31/);
    await page.keyboard.press('Escape');
    await page.click('header [data-open="link:hs"]');
    assert.match(await page.textContent('#dBody'), /Not running.*Installed\s*build 8c67a8c33 of 2026-12-02/s);
    assert.deepEqual(await page.$$eval('#dBody [data-act]', (b) => b.map((x) => x.textContent.trim())), ['Start Home Stretch', 'Diagnose'], 'only what fits the state');
    const posts = [];
    await page.route('**/api/action/**', (route) => { posts.push(route.request().postDataJSON()); route.fulfill({ json: { outcome: 'ready', detail: 'started: verified ready, answers on port 60801' } }); });
    page.once('dialog', (d) => d.dismiss());
    await page.click('#dBody [data-act="homestretch.start"]');
    await page.waitForTimeout(100);
    assert.equal(posts.length, 0, 'declining the question sends nothing');
    page.once('dialog', (d) => d.accept());
    await page.click('#dBody [data-act="homestretch.start"]');
    await page.waitForFunction(() => /ready/.test(document.getElementById('actOut')?.textContent || ''));
    assert.equal(posts.length, 1); assert.equal(posts[0].confirm, true);
    assert.match(await page.textContent('#actOut'), /Start Home Stretch: ready\. started: verified ready, answers on port 60801/);
    assert.deepEqual(errors, []);
    await page.close();
  });

  await sub(t, 'BL-1269: the release plan opens from the footer, and says so when there is no reading', async () => {
    const { page, errors } = await open('stress');
    await page.click('[data-open="list:delivery"]');
    const text = await page.textContent('#dBody');
    for (const part of ['Next release', 'Progress by priority', 'Inactive workers and corrections']) assert.ok(text.includes(part), part);
    assert.match(text, /unknown\s*Next release: 0\.1\.0-rc\.98/, 'a line that is not checked says so');
    await page.close();
    const none = await open('today');
    assert.match(await none.page.textContent('[data-open="list:delivery"]'), /no reading/);
    await none.page.click('[data-open="list:delivery"]');
    assert.match(await none.page.textContent('#dBody'), /No reading\./);
    assert.deepEqual([...errors, ...none.errors], []);
    await none.page.close();
  });

  await sub(t, 'every visible text is a claim with a reading, or a fixed label', async () => {
    for (const state of FIT) {
      const { page } = await open(state);
      const r = await visibleText(page);
      assert.deepEqual(r.bad, [], `${state}: text without evidence`);
      assert.ok(r.claims.length > 10 && r.claims.every((c) => c.source && c.field), state);
      await page.close();
    }
  });

  await sub(t, 'contrast, names, and every drawer opens, closes on Esc and returns focus', async () => {
    for (const scheme of ['light', 'dark']) for (const state of FIT) {
      const { page } = await open(state, { width: 1440, height: 900, scheme });
      const r = await page.evaluate(() => {
        const lum = (c) => { const m = c.match(/[\d.]+/g).map(Number); const [a, b, d] = m.slice(0, 3).map((v) => { v /= 255; return v <= 0.03928 ? v / 12.92 : ((v + 0.055) / 1.055) ** 2.4; }); return 0.2126 * a + 0.7152 * b + 0.0722 * d; };
        const bgOf = (el) => { for (let e = el; e; e = e.parentElement) { const c = getComputedStyle(e).backgroundColor; const a = c.match(/[\d.]+/g); if (a && (a.length < 4 || +a[3] > 0.5)) return c; } return getComputedStyle(document.body).backgroundColor; };
        const bad = []; const w = document.createTreeWalker(document.getElementById('app'), NodeFilter.SHOW_TEXT);
        for (let n; (n = w.nextNode());) { const t = n.textContent.trim(); if (!t) continue; const el = n.parentElement; const cs = getComputedStyle(el); if (!el.getBoundingClientRect().width) continue;
          const L1 = lum(cs.color), L2 = lum(bgOf(el)); const ratio = (Math.max(L1, L2) + 0.05) / (Math.min(L1, L2) + 0.05); const big = parseFloat(cs.fontSize) >= 24 || (parseFloat(cs.fontSize) >= 18.66 && +cs.fontWeight >= 600);
          if (ratio < (big ? 3 : 4.5)) bad.push(`${t.slice(0, 30)} ${ratio.toFixed(2)}`); }
        return { bad: [...new Set(bad)], unnamed: [...document.querySelectorAll('button,a')].filter((e) => e.offsetParent && !(e.innerText.trim() || e.getAttribute('aria-label'))).length, opens: document.querySelectorAll('#app button[data-open]').length };
      });
      assert.deepEqual(r.bad, [], `${scheme} ${state}: contrast`); assert.equal(r.unnamed, 0, `${scheme} ${state}: unnamed controls`);
      if (scheme === 'light') for (let i = 0; i < r.opens; i++) {
        const h = (await page.$$('#app button[data-open]'))[i]; if (!h) continue;
        const key = await h.getAttribute('data-open');
        await h.focus(); await page.keyboard.press('Enter'); await page.waitForTimeout(20);
        const st = await page.evaluate(() => ({ open: document.getElementById('drawer').open, title: document.getElementById('dTitle').textContent, body: document.getElementById('dBody').innerText.length }));
        await page.keyboard.press('Escape'); await page.waitForTimeout(30);   // the close event re-renders the page
        const back = await page.evaluate(() => ({ open: document.getElementById('drawer').open, focus: !!(document.activeElement && document.activeElement.closest('#app')), key: document.activeElement?.dataset?.open }));
        assert.ok(st.open && st.title && st.body > 10, `${state} drawer ${key}: ${JSON.stringify(st)}`);
        assert.ok(!back.open && back.focus, `${state} drawer ${key} returns focus: ${JSON.stringify(back)}`);
      }
      await page.close();
    }
  });

  // Review round 2, finding 1 (blocker): freshness must follow the real clock, not the snapshot's own time.
  await sub(t, 're-verification R2-1: a silent server or an aged reading is never shown as healthy', async () => {
    const { page, answer } = await open('normal');
    assert.equal(await page.getAttribute('section.verdict', 'class'), 'verdict v-verified', 'the calm state starts healthy');
    answer.value = null;                                  // the server stops answering
    await page.clock.fastForward(25_000);
    await page.waitForFunction(() => /No answer for 2\d s/.test(document.querySelector('header.top').textContent));
    assert.equal(await page.getAttribute('section.verdict', 'class'), 'verdict v-unknown');
    assert.match(await page.textContent('section.verdict h1'), /The status server does not answer/);
    answer.value = STATES.normal(clone(BASE));            // answers again, but with the same old reading
    await page.clock.fastForward(40 * MIN);
    await page.waitForFunction(() => !/No answer/.test(document.querySelector('header.top').textContent));
    assert.doesNotMatch(await page.textContent('header.top'), /No answer/);
    assert.match(await page.textContent('header.top'), /of 18 readings (old|missing or old)/);
    assert.notEqual(await page.getAttribute('section.verdict', 'class'), 'verdict v-verified', 'an hour-old reading is not healthy');
    await page.close();
  });

  // Review round 2, finding 2 (blocker): "For the factory" must not imply that the factory starts fixes nobody starts.
  await sub(t, 're-verification R2-2: fixes nothing starts say "no automatic start", and the note counts them', async () => {
    const manual = BASE.panels.find((p) => p.id === 'watchdog').data.open.filter((e) => /no scheduled task starts it|^Review|^Investigate/i.test(e.action)).length;
    assert.equal(manual, 4, 'the 20 Dec reading has four such episodes');
    const { page } = await open('today');
    assert.match(await page.textContent('section.fac .hrow .note'), new RegExp(`${manual} have no automatic start`));
    await page.click('section.fac [data-open="list:fixes"]');
    const rows = await page.$$eval('#dBody .drows .row', (r) => r.map((x) => x.innerText));
    assert.ok(rows.length >= manual);
    assert.equal(rows.filter((x) => /Not started/.test(x)).length >= manual, true, 'none of them is shown as started');
    await page.keyboard.press('Escape');
    // Every row of a manual episode says so, and none of them claims to be started.
    const all = await page.evaluate(() => [...document.querySelectorAll('section.fac .row')].map((r) => r.innerText));
    assert.ok(all.filter((x) => /no automatic start/.test(x)).every((x) => !/in progress|Retrying/i.test(x)));
    await page.close();
  });

  await sub(t, 'release gates: mandatory blockers apart from advisory failures and checker disagreement', async () => {
    const { page } = await open('today');
    assert.match(await page.textContent('section.verdict'), /The next release is stuck/);
    assert.match(await page.textContent('section.verdict p'), /Automatic release is off, and the rc slot task will not run\. 2 advisory failures do not hold it\./);
    const check = await page.textContent('.stop[data-open="ci"]');
    assert.match(check, /Passed/, 'GitHub, the release gate, passed the newest commit');
    assert.match(check, /Advisory: holds no release/); assert.match(check, /This PC disagrees: failed/); assert.match(check, /7 of 8 pull requests failing/);
    const rows = await page.$$eval('section.fac .row', (r) => r.map((x) => x.innerText.replace(/\s+/g, ' ')));
    assert.match(rows[0], /Automatic release is off: release slot script is old.*holds the release/i);
    assert.match(rows[1], /The rc slot task will not run.*holds the release/i);
    assert.match(rows[2], /Checkers disagree: this PC failed Shutdown RPC tests.*advisory/i);
    await page.click('.stop[data-open="rc"] .hb');
    const drawer = await page.textContent('#dBody');
    assert.match(drawer, /Release gates \(mandatory\)/); assert.match(drawer, /Invoke-RcSlot\.ps1 step 4/); assert.match(drawer, /Advisory \(holds no release\)/);
    await page.close();
    // GitHub failing is a mandatory blocker and turns Check to Failed; a re-check is shown as running only with its record.
    const rec = await open('recovery');
    assert.match(await rec.page.textContent('.stop[data-open="ci"]'), /Re-checking/);
    assert.match(await rec.page.textContent('section.verdict p'), /develop failed ci\.yml on GitHub/i);
    await rec.page.close();
  });

  await sub(t, 'decisions name their project; only Unravis-family rounds are counted, other projects and unrecorded ones apart', async () => {
    const { page } = await open('stress', { width: 1920, height: 1080 });
    const asks = await page.$$eval('.inbox .ask', (a) => a.map((x) => x.innerText.replace(/\s+/g, ' ')));
    assert.match(asks[0], /^7\. .*Unravis · 3 choices .* holds the release/);
    assert.match(asks[1], /^0\. .*Unravis ·/);
    assert.match(asks[2], /Factory ·|Home Stretch ·/);
    assert.ok(asks.every((x) => !/project-x|project-y/i.test(x)), 'other projects are not in the first rows');
    assert.ok(asks.every((x) => !/Project not recorded/.test(x)), 'rounds without a project are not in the inbox');
    assert.match(await page.textContent('.inbox'), /4 from other projects or not classified/);
    assert.equal((await page.textContent('.inbox .count')).trim(), '4', 'only Unravis, Factory and Home Stretch rounds are counted');
    assert.match(await page.textContent('.inbox .sub'), /^decisions wait for your answer\.$/, 'one is marked as holding the release, so no "none is marked"');
    await page.click('.inbox .ask >> nth=0');
    assert.match(await page.textContent('#dBody'), /Project\s*Unravis/);
    await page.keyboard.press('Escape'); await page.waitForTimeout(30);
    await page.click('.inbox .more[data-open="list:youOther"]');
    assert.match(await page.textContent('#dTitle'), /^Other projects · 4$/);
    assert.match(await page.textContent('#dBody'), /not Unravis decisions/);
    await page.close();
    // The 20 Dec reading: three open rounds recorded no project (the live ones were PMS/DSR rounds) and were shown as Unravis's.
    const today = await open('today');
    assert.equal(await today.page.locator('.inbox .ask').count(), 0, 'no round without a project in the Unravis inbox');
    assert.match(await today.page.textContent('.inbox'), /Nothing needs you\.\s*3 from other projects or not classified/);
    await today.page.close();
  });

  await sub(t, 'workers and the unattended runner are said apart, product apart from enablement', async () => {
    const { page } = await open('normal');
    const build = (await page.textContent('.stop[data-open="stage:implement"]')).replace(/\s+/g, ' ');
    assert.match(build, /Workers 2 AI sessions, 3 branches moved in 2 h \(2 Unravis, 1 enablement\)\./);
    assert.match(build, /Runner 1 factory job, 1 check running\./);
    await page.click('.stop[data-open="stage:implement"] .hb');
    const d = await page.textContent('#dBody');
    assert.match(d, /Workers/); assert.match(d, /Runner \(unattended\)/); assert.match(d, /bl1209-queue-reuse/);
    await page.close();
    const today = await open('today');
    assert.match((await today.page.textContent('.stop[data-open="stage:implement"]')).replace(/\s+/g, ' '), /Workers 2 AI sessions, 1 branch moved in 2 h \(1 enablement\)\.\s*Runner no factory job, no check\./);
    await today.page.close();
  });

  await sub(t, 'hostile text from any reading stays text', async () => {
    const { page, errors } = await open('hostile');
    assert.match(await page.textContent('.inbox'), /1 from other projects or not classified/);
    await page.click('.inbox .more[data-open="list:youOther"]'); await page.click('#dBody .row >> nth=0'); await page.waitForTimeout(20);
    assert.match(await page.textContent('#dTitle'), /^Round <img src=x onerror="window\.__xss=1">/, 'shown as text');
    await page.keyboard.press('Escape'); await page.waitForTimeout(30);
    for (const sel of ['.inbox .ask >> nth=0', 'section.fac .row >> nth=0', '.stop[data-open="ci"] .hb', '.stop[data-open="stage:implement"] .hb', '.stop[data-open="rc"] .hb']) {
      await page.click(sel); await page.waitForTimeout(20); await page.keyboard.press('Escape'); await page.waitForTimeout(30);
    }
    const r = await page.evaluate(() => ({ xss: window.__xss, imgs: document.querySelectorAll('#app img, #drawer img').length }));
    assert.equal(r.xss, undefined); assert.equal(r.imgs, 0);
    assert.deepEqual(errors, []);
    await page.close();
  });

  await sub(t, 'the schedule word follows only the slot reading; an unknown slot outcome is never "on track"', async () => {
    const view = async (patch) => {
      STATES.tmp = (s) => { overdue(s); patch(s, P(s)('rc').data); return s; };
      const { page } = await open('tmp');
      const out = { all: (await page.textContent('#app')).replace(/\s+/g, ' '), verdict: await page.textContent('section.verdict') };
      await page.close();
      delete STATES.tmp;
      return out;
    };
    const gated = await view((s) => gate(s, 'github-ci', 'fail', 'failure on abc'));
    assert.match(gated.all, /Next try ~\d\d:\d\d/);
    assert.ok(!/Not scheduled/.test(gated.all));
    const none = await view((s, rc) => { rc.nextAt = null; });
    assert.match(none.all, /Not scheduled/);
    assert.ok(!/rc slot tries/.test(none.all));
    const unread = await view((s, rc) => { rc.nextAt = null; gate(s, 'slot', 'unknown', 'Get-ScheduledTask timed out'); });
    assert.match(unread.all, /Schedule not confirmed/);
    assert.ok(!/Not scheduled/.test(unread.all));
    const unknown = await view((s, rc) => { rc.slotCheck = { state: 'unknown', detail: 'no status' }; rc.stalls = []; P(s)('watchdog').data.open = []; });
    assert.ok(!/On track/.test(unknown.verdict), unknown.verdict);
    assert.match(unknown.verdict, /Release gates not confirmed/);
  });

  await sub(t, 'a tried episode says retrying only while someone still acts on it', async () => {
    for (const [executor, attempts, retrying] of [['watchdog', 1, true], [null, 3, false]]) {
      STATES.tmp = (s) => { calm(s); P(s)('watchdog').data.open = [{ id: 'dep:agent', class: 'dependency-down', since: s.generatedAt - H, escalations: 0, attempts, action: 'start X failed', evidence: 'down', executor }]; return s; };
      const { page } = await open('tmp');
      const all = await page.textContent('#app');
      await page.close(); delete STATES.tmp;
      assert.equal(/Retrying/.test(all), retrying, all);
      assert.equal(/no automatic start/i.test(all), !retrying);
    }
  });

  await sub(t, 'a late release with a next slot says overdue and when it tries, never "not scheduled"; each action says who runs it', async () => {
    const { page, errors } = await open('overdue');
    const all = (await page.textContent('#app')).replace(/\s+/g, ' ');
    assert.ok(!/Not scheduled|The next release is stuck/.test(all), all.slice(0, 400));
    assert.match(await page.textContent('section.verdict'), /The release is overdue[\s\S]*last said skipped\. It tries again ~\d\d:\d\d/);
    assert.match(all, /Next try ~\d\d:\d\d/);
    assert.match(all, /rc slot tries ~\d\d:\d\d/);
    assert.match(all, /no automatic start/i);
    assert.deepEqual(errors, []);
    await page.close();
  });
});
