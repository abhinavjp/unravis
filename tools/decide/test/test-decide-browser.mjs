// Uses the page like a person, in a real Chromium, with axe-core for accessibility. By hand, not in CI. Needs playwright-core and axe-core:
//   BROWSER_DIR=<folder with node_modules> [PW_CHROMIUM=<chromium>] [SHOTS=<folder>] node test/test-decide-browser.mjs
import assert from 'node:assert/strict';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import { createRequire } from 'node:module';
import { after, before, test } from 'node:test';
import { fileURLToPath } from 'node:url';

const KIT = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '..'), DEMO = path.join(KIT, 'fixtures', 'recordings');
const tmp = fs.realpathSync(fs.mkdtempSync(path.join(os.tmpdir(), 'decide-browser-')));
process.env.DECIDE_HOME = path.join(tmp, 'home');
const need = createRequire(path.join(process.env.BROWSER_DIR ?? '.', 'x.js'));
let chromium, axe;
try { ({ chromium } = need('playwright-core')); axe = need('axe-core').source; } catch {
  console.log('test-decide-browser skipped: set BROWSER_DIR to a folder with playwright-core and axe-core installed');
  process.exit(0);
}
const store = await import('../lib/store.mjs');
const { createHost } = await import('../lib/server.mjs');
const { buildPage } = await import('../lib/page.mjs');
const { makeAnswers } = await import('../lib/answers.mjs');
const { renderRound } = await import('../lib/render.mjs');
const me = { harness: 'test', agent: 'Claude Code', session: null };
const demo = () => JSON.parse(fs.readFileSync(path.join(DEMO, 'round.json'), 'utf8'));
let browser, host, port, n = 0;
const errors = [];

before(async () => {
  browser = await chromium.launch({ executablePath: process.env.PW_CHROMIUM || undefined, args: process.env.PW_CHROMIUM ? ['--no-sandbox'] : [] });
  host = createHost(); port = await host.start();
});
after(async () => { await browser?.close(); host.server.closeAllConnections(); host.server.close(); fs.rmSync(tmp, { recursive: true, force: true }); });

function decision(round = demo()) {
  const dir = path.join(tmp, `p${++n}`); fs.mkdirSync(dir);
  const meta = store.create(round, { from: DEMO, project: { ...store.findProject(dir), theme: { accent: '#2fb8a6' } }, origin: me });
  return { ...meta, url: `http://127.0.0.1:${port}/${meta.id}/${meta.key}/` };
}
async function visit(url, options = {}, context) {
  const ctx = context ?? await browser.newContext({ viewport: { width: 1100, height: 850 }, ...options });
  const page = await ctx.newPage(); page.setDefaultTimeout(6000);
  page.on('pageerror', (e) => errors.push(e.message));
  if (url) await page.goto(url);
  const id = (name) => page.getByTestId(name);
  return { ctx, page, id, title: () => page.locator('h1').first().textContent() };
}
async function answerAll({ id }) {
  await id('start').click(); await id('choice-d30').click(); await id('next').click(); await id('choice-list').click(); await id('next').click();
  await id('choice-yes').click(); await id('next').click(); await id('choice-order-a').click(); await id('choice-rows-b').click(); await id('next').click();
}
const state = async (page, want) => { await page.locator(`#sentbox[data-state="${want}"]`).waitFor(); };
const shot = async (page, name) => { if (process.env.SHOTS) { fs.mkdirSync(process.env.SHOTS, { recursive: true }); await page.waitForTimeout(150); await page.screenshot({ path: path.join(process.env.SHOTS, `${name}.png`) }); } };

test('from the first question to the receipt, with nothing picked for the person', async () => {
  const d = decision(), v = await visit(d.url), { page, id } = v, calls = [];
  await id('start').click();
  assert.equal(await page.locator('[aria-checked=true]').count(), 0);
  page.on('request', (r) => { if (!/api\/(state|draft)/u.test(r.url())) calls.push(r.url()); });
  await id('choice-d30').click(); await shot(page, 'question');
  await id('next').click(); await id('back').click();
  assert.equal(await id('choice-d30').getAttribute('aria-checked'), 'true');
  await id('next').click(); await id('choice-list').click(); await id('next').click(); await id('choice-yes').click(); await id('next').click();
  await id('choice-order-a').click(); await id('next').click();
  assert.match(await id('problems').textContent(), /1 not answered/u);
  assert.match(await id('sendbox').textContent(), /1 question has no answer yet.*not approved/u);
  await id('review-row-list-parts').click(); await id('choice-rows-b').click(); await id('next').click();
  assert.match(await id('review-row-keep-days').textContent(), /You approve: deleting recordings older than 30 days, nightly, on the test server only/u);
  assert.deepEqual(calls.filter((u) => !/\/(img|proto)\//u.test(u)), [], 'moving between questions asks nobody anything');
  await shot(page, 'review');
  await id('send').click(); await state(page, 'stored'); await shot(page, 'sent');
  const { last } = store.outcome(d.id);
  assert.equal(last.answers.block, makeAnswers(store.readRound(d.id), { 'keep-days': { status: 'answered', selected: ['d30'] }, 'where-shown': { status: 'answered', selected: ['list'] }, reminder: { status: 'answered', selected: ['yes'] }, 'list-parts': { status: 'answered', perItem: { order: 'a', rows: 'b' } } }).block);
  store.receive(d.id, last.submission, me);
  await state(page, 'received'); assert.equal(await v.title(), 'Claude Code has your answers'); await shot(page, 'received');
  await v.ctx.close();
});

test('Send pressed twice, a lost reply, a dead server and a reload in the middle: stored exactly once, answers never lost', async () => {
  const d = decision(), v = await visit(d.url), { page, id } = v, dir = store.decisionDir(d.id);
  await answerAll(v);
  let lose = 1;
  await page.route('**/api/submit', async (route) => { if (lose-- > 0) { await route.fetch(); await route.abort(); } else await route.continue(); }); // it arrives, the answer to it doesn't
  await id('send').dblclick();
  await state(page, 'stored');
  assert.equal(store.submissionsOf(dir).length, 1);
  // Changed afterwards, while the server can't be reached at all.
  await id('edit-answers').click(); await id('review-row-reminder').click(); await id('choice-no').click(); await id('next').click();
  await page.unroute('**/api/submit'); await page.route('**/api/**', (route) => route.abort());
  await id('send').click(); await state(page, 'uncertain'); await id('send-again').waitFor({ timeout: 20000 }); await shot(page, 'uncertain');
  assert.match(await page.locator('#sentbox').textContent(), /safe on this page.*nothing is sent twice/u);
  await page.unroute('**/api/**'); await page.reload();
  await page.locator('#sentbox[data-state="refused"]').waitFor(); // it asked: they never arrived
  await id('send-again').click(); await state(page, 'stored');
  const all = store.submissionsOf(dir);
  assert.equal(all.length, 2); assert.equal(all[1].replaces, all[0].submission); assert.match(all[1].answers.block, /reminder: No reminder/u);
  await v.ctx.close();
});

test('stop and come back: same place, other browser too, and two open pages agree', async () => {
  const d = decision(), v = await visit(d.url), { page, id } = v;
  await id('start').click(); await id('choice-d90').click(); await id('note-toggle').click(); await id('note-keep-days').fill('ask Priya first'); await id('next').click();
  await id('pause').click(); assert.equal(await v.title(), 'Paused'); await shot(page, 'paused');
  await id('resume').click(); assert.match(await v.title(), /Where should people see/u);
  const twin = await visit(d.url, {}, v.ctx); assert.match(await twin.title(), /Where should people see/u);
  await twin.id('choice-detail').click(); await page.waitForTimeout(200);
  assert.equal(await id('choice-detail').getAttribute('aria-checked'), 'true');
  await page.waitForTimeout(700); await v.ctx.close(); // the browser is closed
  const later = await visit(d.url); // another browser, same decision
  assert.match(await later.title(), /Where should people see/u); assert.equal(await later.id('choice-detail').getAttribute('aria-checked'), 'true');
  await later.id('back').click(); assert.equal(await later.id('note-toggle').textContent(), 'Hide note'); assert.equal(await later.id('note-keep-days').inputValue(), 'ask Priya first');
  await later.ctx.close();
});

test('an earlier answer changes: what rests on it is hidden or must be looked at again', async () => {
  const d = decision(), v = await visit(d.url), { id } = v;
  await answerAll(v); await id('review-row-keep-days').click(); await id('choice-keep').click(); await id('next').click();
  assert.equal(await id('review-row-where-shown').isDisabled(), true); assert.match(await id('problems').textContent(), /1 to check again/u);
  await id('exact').locator('summary').click();
  assert.match(await id('block').textContent(), /where-shown: NOT ASKED[^\n]*\nreminder: CHECK AGAIN/u);
  await id('review-row-reminder').click(); await id('keep-answer').click(); await id('next').click();
  assert.match(await id('problems').textContent(), /Every question has an answer/u);
  await v.ctx.close();
});

test('the questions change while the page is open: told, answers kept, only the changed one asked again; then withdrawn', async () => {
  const d = decision(), v = await visit(d.url), { page, id } = v;
  await answerAll(v);
  const next = demo(); next.questions[0].choices[0].out = 'APPROVE deleting recordings older than 30 days, nightly, on both servers'; next.questions[3].explain = '<p>Clearer.</p>';
  store.revise(d.id, next, { from: DEMO });
  await page.route('**/api/state', (r) => r.abort()); // the page hasn't heard yet when Send is pressed
  await id('send').click(); await state(page, 'stale'); await shot(page, 'stale'); await page.unroute('**/api/state');
  assert.equal(store.submissionsOf(store.decisionDir(d.id)).length, 0);
  await id('reload').first().click(); await page.waitForLoadState();
  assert.match(await id('recheck').textContent(), /This question was changed after you answered it/u);
  await id('keep-answer').click(); await id('next').click();
  assert.match(await id('problems').textContent(), /Every question has an answer/u); // and what rested on it is fine again
  await id('send').click(); await state(page, 'stored');
  assert.match(store.outcome(d.id).last.answers.block, /on both servers/u);
  store.close(d.id, 'Priya settled it.'); await id('news').waitFor({ timeout: 9000 });
  assert.match(await id('news').textContent(), /withdrawn. Priya settled it/u);
  await v.ctx.close();
});

test('a new version after sending: straight to what changed, in any browser; closing right after Send loses nothing', async () => {
  const d = decision(), v = await visit(d.url), { page, id } = v;
  await answerAll(v); await id('send').click(); await state(page, 'stored'); await v.ctx.close();
  fs.rmSync(path.join(store.decisionDir(d.id), 'draft.json'), { force: true }); // as if the browser went away before the last save
  const sent = store.outcome(d.id).last; store.receive(d.id, sent.submission, me);
  const back = await visit(d.url); assert.equal(await back.title(), 'Claude Code has your answers'); assert.equal(await back.id('send-change').count(), 0);
  await back.id('edit-answers').click(); assert.match(await back.id('review-row-keep-days').textContent(), /30 days/u); assert.match(await back.id('sendbox').textContent(), /already sent/u);
  await back.id('pause').click(); assert.match(await back.page.locator('main').textContent(), /sent earlier and still count/u); await back.id('resume').click(); await back.ctx.close();
  const next = demo(); next.questions[2].title = 'Should people hear about it before a recording goes?'; store.revise(d.id, next, { from: DEMO });
  const third = await visit(d.url); assert.match(await third.title(), /Should people hear about it/u); await third.id('recheck').waitFor();
  await third.id('choice-no').click(); for (let i = 0; i < 3 && !await third.id('send').count(); i++) await third.id('next').click();
  await third.id('send').click(); await state(third.page, 'stored'); assert.equal(store.outcome(d.id).last.replaces, sent.submission);
  await third.ctx.close();
});

test('a question back gets its answer; an approval that waits for another one says so', async () => {
  const c = (id, label, out, more) => ({ id, label, ...(out && { out }), ...more }), q = (id, title, ...choices) => ({ id, kind: 'single', title, why: 'w', recommendation: 'r', choices });
  const round = { title: 'Move the logins', questions: [q('move-logins', 'Move the logins?', c('yes', 'Yes', 'APPROVE moving the logins', { needs: ['which-night'] }), c('no', 'No')), q('which-night', 'Which night?', c('sat', 'Saturday', 'APPROVE Saturday night'), c('sun', 'Sunday', 'APPROVE Sunday night'))] };
  const d = decision(round), v = await visit(d.url), { page, id } = v;
  await id('start').click(); await id('choice-yes').click(); assert.match(await id('choice-yes').textContent(), /You approve: moving the logins/u);
  await id('next').click(); await id('custom-which-night').click(); await id('custom-text-which-night').fill('Would baskets be lost?'); await id('next').click();
  assert.match(await id('problems').textContent(), /1 in your own words. It goes back as a comment or question, not as approval.*1 approval waits for another answer/u);
  assert.match(await id('review-row-move-logins').textContent(), /counts only once you also approve: Which night\?/u); await shot(page, 'waits');
  await id('send').click(); await state(page, 'stored'); const { last } = store.outcome(d.id); store.receive(d.id, last.submission, me);
  assert.throws(() => store.approval(d.id, 'move-logins'), /it also needs which-night/u);
  round.questions[1].reply = 'No. Baskets are saved with the account.'; store.revise(d.id, round, { from: DEMO });
  await id('news').waitFor({ timeout: 9000 }); await id('reload').click(); await id('reply').waitFor();
  assert.match(await id('reply').textContent(), /You wrote: \u201cWould baskets be lost\?\u201d.*No\. Baskets are saved/u); assert.equal(await id('keep-answer').count(), 0); await shot(page, 'reply');
  await id('choice-sat').click(); await id('next').click(); assert.match(await id('problems').textContent(), /Every question has an answer/u); await id('send').click(); await state(page, 'stored');
  store.receive(d.id, store.outcome(d.id).last.submission, me); assert.ok(store.approval(d.id, 'move-logins'));
  await v.ctx.close();
});

test('a drawing that names no size is still shown', async () => {
  const d = decision(), v = await visit(d.url), { page, id } = v;
  fs.writeFileSync(path.join(store.filesDir(d.id), 'img', 'list-date.svg'), '<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 640 240"><rect width="640" height="240" fill="red"/></svg>');
  await id('start').click(); await id('choice-d30').click(); await id('next').click(); await page.waitForTimeout(200);
  assert.ok((await page.locator('.pic img').first().boundingBox()).width > 200);
  await v.ctx.close();
});

test('keyboard alone, with the focus where it should be', async () => {
  const d = decision(), v = await visit(d.url), { page } = v, focus = () => page.evaluate(() => document.activeElement.dataset.testid ?? document.activeElement.id ?? document.activeElement.tagName);
  await v.id('start').focus(); await page.keyboard.press('Enter'); assert.equal(await focus(), 'qtitle');
  await page.keyboard.press('Tab'); assert.equal(await focus(), 'choice-d30');
  await page.keyboard.press('ArrowDown'); assert.equal(await focus(), 'choice-d90'); assert.equal(await page.locator('[aria-checked=true]').count(), 0, 'arrows move, they do not pick');
  await page.keyboard.press('Space'); assert.equal(await v.id('choice-d90').getAttribute('aria-checked'), 'true'); assert.equal(await focus(), 'choice-d90');
  for (let i = 0; i < 8 && await focus() !== 'next'; i++) await page.keyboard.press('Tab');
  assert.equal(await focus(), 'next'); await page.keyboard.press('Enter'); assert.equal(await focus(), 'qtitle');
  await page.locator('.imgbtn').first().focus(); await page.keyboard.press('Enter'); assert.equal(await v.id('lightbox-close').isVisible(), true); await page.keyboard.press('Escape');
  assert.equal(await page.evaluate(() => document.activeElement.className), 'imgbtn');
  await v.ctx.close();
});

test('on a phone, the bars at the top and bottom never cover what has the focus', async () => {
  const d = decision(), v = await visit(d.url, { viewport: { width: 390, height: 700 } }), { page, id } = v;
  await id('start').click(); await id('choice-d30').click(); await id('next').click();
  for (const key of ['Tab', 'Shift+Tab']) for (let i = 0; i < 14; i++) {
    await page.keyboard.press(key); await page.waitForTimeout(40);
    const hidden = await page.evaluate(() => { const e = document.activeElement, r = e.getBoundingClientRect(); if (e === document.body || e.closest('.top,.foot,.skip')) return null;
      const top = document.querySelector('.top').getBoundingClientRect().bottom, foot = document.querySelector('.foot').getBoundingClientRect().top; return r.bottom <= top + 8 || r.top >= foot - 8 ? e.outerHTML.slice(0, 80) : null; });
    assert.equal(hidden, null);
  }
  await v.ctx.close();
});

test('a prototype can be tried, and can reach neither the page nor the network', async () => {
  const d = decision(), v = await visit(d.url), { page, id } = v;
  fs.writeFileSync(path.join(store.filesDir(d.id), 'proto', 'reminder.html'), `<p id="m">x</p><button id="k">Keep it</button><script>k.onclick=async()=>{let a='';try{a+=parent.document.title}catch{a+='no page,'}try{localStorage.x=1;a+='storage'}catch{a+='no storage,'}try{await fetch('../api/state');a+='net'}catch{a+='no network'}m.textContent=a}</script>`);
  await id('start').click(); await id('choice-keep').click(); await id('next').click();
  const frame = page.frameLocator('iframe.proto'); await frame.locator('#k').click();
  await frame.getByText('no page,no storage,no network').waitFor();
  await v.ctx.close();
});

for (const [name, options] of Object.entries({ 'light, desk': { colorScheme: 'light' }, 'dark, phone': { colorScheme: 'dark', viewport: { width: 390, height: 844 }, hasTouch: true, isMobile: true },
  'light, 320 px (400% zoom)': { colorScheme: 'light', viewport: { width: 320, height: 640 } } })) {
  test(`accessibility on every screen: ${name}`, async () => {
    const d = decision(), v = await visit(d.url, { ...options, reducedMotion: 'reduce' }), { page, id } = v;
    const check = async (screen) => {
      await page.evaluate(() => scrollTo(0, 0)); await page.waitForTimeout(60);
      await page.evaluate(axe);
      const found = await page.evaluate(() => axe.run(document, { runOnly: ['wcag2a', 'wcag2aa', 'wcag21a', 'wcag21aa', 'wcag22aa', 'best-practice'], iframes: false }).then((r) => r.violations.map((x) => `${x.id}: ${x.nodes.map((y) => y.target.join(' ')).join(', ')}`)));
      assert.deepEqual(found, [], screen);
      assert.equal(await page.evaluate(() => document.documentElement.scrollWidth > innerWidth), false, `${screen} scrolls sideways`);
      const small = await page.evaluate(() => [...document.querySelectorAll('button,summary,textarea')].filter((b) => b.offsetParent && (b.getBoundingClientRect().height < 24 || b.getBoundingClientRect().width < 24)).map((b) => b.textContent));
      assert.deepEqual(small, [], `${screen}: too small to press`);
      await shot(page, `${name.replace(/\W+/gu, '-')}-${screen}`);
    };
    await check('welcome'); await id('start').click(); await check('question'); await id('notsure-keep-days').click(); await check('explain'); await id('custom-keep-days').click(); await check('custom');
    await id('choice-d30').click(); await id('more-detail').locator('summary').click(); await check('explain-more'); await id('next').click(); await id('choice-list').click(); await check('pictures');
    await id('next').click(); await id('later-reminder').click(); await check('later'); await id('next').click(); await id('choice-order-a').click(); await check('items'); await id('next').click(); await check('review');
    await id('exact').locator('summary').click(); await check('exact'); await id('send').click(); await state(page, 'stored'); await check('sent');
    await v.ctx.close();
  });
}

// ---------- claude.ai, with a stand-in for its page service: not the real frame ----------
function standIn({ beside = 'available', db = true } = {}) {
  return `(() => { if (window !== top) return; const docs = JSON.parse(sessionStorage.docs || '{}'), subs = []; window.__docs = docs; window.__told = [];
    const snap = (id) => ({ id, exists: docs[id] !== undefined, data: () => Object.freeze(structuredClone(docs[id])) });
    window.__set = (p, v) => { docs[p] = v; sessionStorage.docs = JSON.stringify(docs); subs.forEach((f) => f()); };
    const database = { doc: (p) => ({ get: async () => { if (window.__down) throw { code: 'unavailable' }; return snap(p); }, set: async (v) => { if (window.__down) throw { code: 'unavailable' }; window.__set(p, structuredClone(v)); } }),
      collection: (c) => ({ onSnapshot: (fn) => { const f = () => fn({ docs: Object.keys(docs).filter((k) => k.startsWith(c + '/')).map((k) => ({ ...snap(k), id: k.slice(c.length + 1), data: () => docs[k] })) }); subs.push(f); setTimeout(f, 0); return () => {}; } }) };
    const room = { canSendToClaudeSession: async () => '${beside}', sendToClaudeSession: (data, o) => { if (!navigator.userActivation.isActive) return Promise.reject({ code: 'claude_unavailable' }); if (new TextEncoder().encode(JSON.stringify(data)).length > 4096) return Promise.reject({ code: 'invalid_argument' }); window.__told.push({ data, o }); return Promise.resolve({ to: 'pane' }); } };
    window.claude = { use: async (n) => (n === 'db' ? ${db ? 'database' : 'null'} : n === 'room' ? room : null) }; })();`;
}
async function claudePage(options, round = demo()) {
  const d = decision(round), dir = path.join(tmp, `page-${d.id}`); store.setSurface(d.id, 'claude'); buildPage(d.id, dir);
  const v = await visit(null); await v.page.addInitScript(standIn(options));
  await v.page.route('https://page.test/**', (r) => { const f = path.join(dir, new URL(r.request().url()).pathname.slice(1) || 'index.html'); return fs.existsSync(f) ? r.fulfill({ path: f }) : r.fulfill({ status: 404 }); });
  await v.page.goto('https://page.test/');
  return { ...v, d };
}

test('claude.ai page (stand-in): stored, handed to the chat in the same click with the approvals in it, receipt shown', async () => {
  const v = await claudePage(), { page, id, d } = v;
  await answerAll(v); await id('send').click(); await state(page, 'stored');
  const { told, docs } = await page.evaluate(() => ({ told: window.__told, docs: window.__docs }));
  assert.equal(told.length, 1); assert.equal(told[0].o.deliver, 'send'); assert.equal(told[0].data.complete, true); assert.match(told[0].data.answers, /keep-days: APPROVE deleting recordings older than 30 days/u);
  const kept = JSON.parse(docs[told[0].data.stored_at].json);
  store.submit(d.id, kept); // what the session does with it: the same checks as everywhere
  await page.evaluate((s) => window.__set(`receipts/${s}`, { by: 'Claude', at: 'now' }), kept.submission);
  await state(page, 'received'); assert.equal(await v.title(), 'Claude has your answers');
  await v.ctx.close();
});

test('claude.ai page (stand-in): no chat beside it, a failing database, too much text, and nothing but copy', async () => {
  const alone = await claudePage({ beside: 'no_session' });
  await answerAll(alone); await alone.page.evaluate(() => { window.__down = true; }); await alone.id('send').click(); await alone.id('send-again').waitFor({ timeout: 20000 });
  await alone.page.evaluate(() => { window.__down = false; }); await alone.id('send-again').click(); await state(alone.page, 'stored');
  assert.match(await alone.page.locator('#sentbox').textContent(), /Go back to your chat and say: my answers are in/u); assert.equal(await alone.page.evaluate(() => window.__told.length), 0);
  await alone.ctx.close();
  const long = await claudePage();
  await answerAll(long); await long.id('review-row-reminder').click(); await long.id('custom-reminder').click(); await long.id('custom-text-reminder').fill('\u200bwhy? '.repeat(1200)); await long.id('next').click(); await long.id('send').click(); await state(long.page, 'stored');
  const told = (await long.page.evaluate(() => window.__told))[0].data;
  assert.equal(told.complete, false); assert.match(told.answers, /^keep-days: APPROVE[^\n]*$/u);
  await long.ctx.close();
  const none = await claudePage({ beside: 'off', db: false });
  await answerAll(none); assert.equal(await none.id('send').count(), 0); await none.id('copy-main').waitFor();
  await none.ctx.close();
});

test('a page on its own still works the old way: copy the block', async () => {
  const file = path.join(tmp, 'alone.html'); fs.writeFileSync(file, renderRound(store.prepare(demo())));
  const v = await visit(`file://${file}`); await answerAll(v); await v.id('to-final').click();
  assert.match(await v.id('block').textContent(), /keep-days: APPROVE/u); assert.equal(await v.id('save').isVisible(), true);
  await v.ctx.close();
});

test('no script error on any page above', () => assert.deepEqual(errors, []));
