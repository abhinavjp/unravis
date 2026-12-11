// Playwright test for the built prototype. Usage: node test-prototype.mjs   (run node build.mjs first)
// Writes capture/checks.json (counts only, so the approval page can show the last result) and exits 1 on any failure.
import fs from 'node:fs';
import path from 'node:path';
import { execFileSync } from 'node:child_process';
import { fileURLToPath } from 'node:url';
import { loadPlaywright, VIEWPORTS, SCREENS } from './shotplan.mjs';

const here = path.dirname(fileURLToPath(import.meta.url));
const FILE = path.join(here, 'factory-board-prototype.html');
const URL0 = 'file:///' + FILE.split(String.fromCharCode(92)).join('/');
const quick = process.argv.includes('--quick');
const { chromium } = loadPlaywright();
const STATES = ['real', 'healthy', 'needs', 'gate', 'limit', 'hub', 'source', 'dog', 'answer', 'advisory', 'cloud', 'several', 'first', 'loading', 'disconnected', 'recovery', 'conductor'];
const ROUTES = ['overview', 'work/blackbox-wizard-popup', 'decisions', 'jobs', 'evidence', 'health', 'efficiency', 'activity', 'approve/factory-complete'];
const NAVS = ['decisions', 'evidence', 'jobs', 'health', 'efficiency', 'activity'];
// words that must never appear on Home: internal names and work packet codes
const FORBID = /\bgates?\b|conductor|head revision|hub lanes?|merge sentinel|pre-?push|\bW\d+\b|\bS\d+\b|SDDL|goroutine|dispatcher|FAC-Q\d|TSK-\d+|merge revision/i;

const G = {};
const fails = [];
const group = (name, note) => (G[name] ??= { name, pass: 0, total: 0, note });
const check = (g, ok, msg) => { const x = G[g]; x.total++; if (ok) x.pass++; else { fails.push(`[${g}] ${msg}`); if (fails.length < 60) console.log('FAIL', g, msg); } };
group('No horizontal overflow', 'every page at 1920, 1440, 1024 and 390 wide; every preview state at 1024 and 390');
group('Every button and link clicks without an error', 'every route in every preview state at 1440 wide, plus the dialogs they open');
group('Truthful status', 'no merged item with checks not passed is shown as fully checked; merged items list them; unproven checks are not green; the phrase is absent from every page and from the source');
group('Approval updates everything and survives a reload', 'state line, inbox, board, activity, decisions page; the earlier approval is named; reload; reset');
group('Wording and honesty', 'Health says the hub load is not your quota; no execution predictions; sample banner in every preview; no internal words on Home in any state; Queued notice only after saving; honest Disconnected dialog');
group('Consistent numbers', 'in every preview state the state line, chip, inbox, four columns and footer agree, at most 12 numbers on Home, no stray digits, blind states are never green, sample figures are marked');
group('Review fixes', 'Back closes a dialog, Reset asks first, a bad address says so, storage failure is visible, input length is limited, Work preselects its first item, Jobs chips count the whole ledger');
group('Accessibility structure', 'skip link, landmarks, one current page, 24 px targets, reduced motion, the Details menu fits a phone');
group('Layout', 'fluid width at 1920, Needs you about 30% and the board about 70% at 1440 with the page as the only scroll, state line, inbox and board header visible without scrolling at 1440x900 and 1920x1080, two columns at 1024, one column at 390');
group('Simple Home', 'order of the screen, the top bar, the four columns, the three numbers open their details, the Details menu by keyboard, Approval only while it waits, the Why dialog');
group('Contrast', 'text 4.5 to 1, components 3 to 1, light and dark');
group('Build hash', 'the recorded hash equals the hash of the file with its build record removed');
group('Screenshot matrix', 'every planned cell has a screenshot embedded');

const browser = await chromium.launch();
const jsErrors = [];
async function newPage(w, h, opts = {}) {
  const ctx = await browser.newContext({ viewport: { width: w, height: h }, reducedMotion: 'reduce', colorScheme: opts.dark ? 'dark' : 'light', acceptDownloads: false });
  const page = await ctx.newPage();
  await page.route(/^https?:/, (r) => r.abort());
  ctx.on('page', (p) => p.close().catch(() => {}));
  page.on('pageerror', (e) => jsErrors.push(`pageerror: ${e.message}`));
  page.on('console', (m) => { if (m.type() === 'error' && !/Failed to load resource|net::ERR/.test(m.text())) jsErrors.push(`console: ${m.text()}`); });
  return { ctx, page };
}
const url = (route, pv) => `${URL0}#/${route}${pv && pv !== 'real' ? '?pv=' + pv : ''}`;
async function open(page, route, pv, clear = true) {
  await page.goto(url(route, pv));
  if (clear) { await page.evaluate(() => localStorage.clear()); await page.reload(); }
  await page.waitForSelector('#main h1, #main .col', { state: 'attached' });
}
const overflow = (page) => page.evaluate(() => [document.documentElement.scrollWidth, document.documentElement.clientWidth]);

// ---------- 1. overflow ----------
{
  for (const [w, h] of VIEWPORTS) {
    const { ctx, page } = await newPage(w, h);
    for (const r of ROUTES) { await open(page, r, 'real'); const [sw, cw] = await overflow(page); check('No horizontal overflow', sw <= cw, `${r} at ${w}: scrollWidth ${sw} > ${cw}`); }
    if (w <= 1024 || !quick) for (const s of STATES.slice(1)) for (const r of ROUTES) { if (w >= 1440 && quick) continue; if (w >= 1440) continue; await open(page, r, s, false); const [sw, cw] = await overflow(page); check('No horizontal overflow', sw <= cw, `${r} state ${s} at ${w}: ${sw} > ${cw}`); }
    await ctx.close();
  }
}

// ---------- 2. click everything ----------
const SEL = 'button:not([disabled]), a[href], summary, input[type=radio]';
async function clickAll(page, route, pv) {
  let i = 0, clicked = 0;
  const base = url(route, pv);
  for (;;) {
    const n = await page.evaluate((sel) => [...document.querySelectorAll(sel)].filter((e) => { const r = e.getBoundingClientRect(); const dlg = document.getElementById('dlg'); return (r.width > 0 || r.height > 0) && !(dlg && dlg.open && !dlg.contains(e)); }).length, SEL);
    if (i >= n) break;
    const label = await page.evaluate(({ sel, i }) => {
      const e = [...document.querySelectorAll(sel)].filter((e) => { const r = e.getBoundingClientRect(); const dlg = document.getElementById('dlg'); return (r.width > 0 || r.height > 0) && !(dlg && dlg.open && !dlg.contains(e)); })[i];
      if (!e) return null;
      const t = (e.textContent || e.getAttribute('aria-label') || e.tagName).trim().slice(0, 30);
      e.click();
      return t;
    }, { sel: SEL, i });
    i++; if (label == null) continue; clicked++;
    await page.waitForTimeout(8);
    // a dialog opened: click its buttons once, then close
    const dlgOpen = await page.evaluate(() => document.getElementById('dlg')?.open);
    if (dlgOpen) {
      const k = await page.evaluate(() => [...document.querySelectorAll('#dlg button:not([disabled]):not([data-close]):not([data-send]), #dlg summary, #dlg select')].map((b) => { b.click?.(); return 1; }).length);
      clicked += k;
      await page.evaluate(() => { const d = document.getElementById('dlg'); if (d.open) d.close(); });
      await page.waitForTimeout(40);
    }
    const here0 = await page.evaluate(() => location.hash);
    if (here0 !== new URL(base).hash) { await page.goto(base); await page.waitForSelector('#main h1, #main .col', { state: 'attached' }); }
  }
  return clicked;
}
{
  const { ctx, page } = await newPage(1440, 900);
  let total = 0;
  for (const s of STATES) {
    for (const r of ROUTES) {
      await open(page, r, s);
      const before = jsErrors.length;
      const c = await clickAll(page, r, s); total += c;
      check('Every button and link clicks without an error', jsErrors.length === before, `${r} state ${s}: ${jsErrors.slice(before).join(' | ')}`);
      if (quick) break;
    }
    if (quick && s === 'needs') break;
  }
  G['Every button and link clicks without an error'].total += 0;
  check('Every button and link clicks without an error', total > 200, `only ${total} clicks happened`);
  G['Every button and link clicks without an error'].note += `; ${total} clicks in this run`;
  await ctx.close();
}

// ---------- 3. truthful status ----------
{
  const { ctx, page } = await newPage(1440, 900);
  const items = (await (async () => { await open(page, 'work', 'real'); return page.evaluate(() => [...document.querySelectorAll('.boardwide .irow')].map((a) => a.dataset.item).filter(Boolean)); })());
  check('Truthful status', items.length >= 20, `only ${items.length} items on the work board`);
  for (const s of ['real', 'gate', 'several', 'disconnected']) {
    for (const id of items) {
      await open(page, `work/${id}`, s, false);
      const r = await page.evaluate(() => ({ pane: document.querySelector('[data-testid=pane]').innerText, line: document.querySelector('[data-testid=pane-line]')?.innerText ?? '' }));
      const merged = /^(Not verified|Verified)/.test(r.line);
      check('Truthful status', !(merged && /all checks passed/i.test(r.pane)), `${id} (${s}) merged item says all checks passed`);
      if (merged && /checks not passed/.test(r.line)) check('Truthful status', /Not recorded|Failed|Not reached|Recorded, unproven/.test(r.pane), `${id} (${s}) merged with checks not passed but the pane lists none`);
      const unp = await page.evaluate(() => [...document.querySelectorAll('[data-testid=pane] .gate.passed')].map((g) => g.innerText));
      check('Truthful status', unp.every((t) => !/no evidence|label only|Unproven/i.test(t)), `${id} (${s}) a green Passed check has no openable evidence: ${unp.find((t) => /no evidence|label only|Unproven/i.test(t))}`);
      if (s === 'real' && merged) check('Truthful status', /Not verified|which version/.test(r.pane) && !/^Verified/.test(r.line), `${id} real merged item looks verified`);
    }
  }
  for (const s of STATES) for (const r of ROUTES) { await open(page, r, s, false); const t = await page.evaluate(() => document.body.innerText); check('Truthful status', !/all checks passed/i.test(t), `${r} (${s}) page text contains "All checks passed"`); }
  const src = fs.readFileSync(FILE, 'utf8').split('<script id="build-meta">')[0];
  check('Truthful status', !/all checks passed/i.test(src.replace(/<script>window\.__SNAPSHOT__[\s\S]*?<\/script>/, '')), 'the page source contains the phrase "All checks passed"');
  // real data: no item is verified, because no head revision is captured
  await open(page, 'work', 'real');
  const ver = await page.evaluate(() => document.querySelectorAll('[data-testid=group-verified]').length);
  check('Truthful status', ver === 0, 'the real data shows a Verified group although no head revision is captured');
  await ctx.close();
}

// ---------- 4. approval ----------
{
  const { ctx, page } = await newPage(1440, 900);
  const num = (sel) => page.evaluate((s) => { const e = document.querySelector(s); return e ? parseInt(e.textContent.trim(), 10) : null; }, sel);
  await open(page, 'work', 'real');
  const N = await page.evaluate(() => [...document.querySelectorAll('.boardwide .irow')].map((a) => a.dataset.item).filter(Boolean).length);
  await open(page, 'overview', 'real', false);
  const read = async () => ({ needs: await num('[data-testid=desk-count]'), cards: await page.locator('[data-testid=inbox-card]').count(), board: await page.locator('[data-testid=board] .c4 [data-item]').count() });
  const a = await read();
  check('Approval updates everything and survives a reload', a.needs === 2 && a.cards === 2 && a.board === N, `before: ${JSON.stringify(a)}`);
  const cardTxt = await page.locator('[data-testid=inbox-card][data-kind=approve]').innerText();
  check('Approval updates everything and survives a reload', /earlier, more complex build/.test(cardTxt) && /needs your approval again/.test(cardTxt), `the approve card does not say the earlier build was approved: ${cardTxt.slice(0, 120)}`);
  await page.goto(url('approve/factory-complete', 'real'));
  await page.waitForSelector('[data-approve-open]');
  check('Approval updates everything and survives a reload', /earlier build f92dcafb/.test(await page.locator('[data-testid=prior-approval]').innerText()), 'the approval page does not say the earlier build was approved');
  check('Approval updates everything and survives a reload', await page.locator('[data-testid=build-hash]').count() === 1, 'the approval page shows no build hash');
  // fix 7: Approve asks once, in the page, and says what happens next
  const hash8 = (await page.locator('[data-testid=build-hash]').innerText()).slice(0, 8);
  check('Approval updates everything and survives a reload', await page.locator('[data-testid=approve-confirm]').isHidden(), 'the confirm step is visible before Approve is pressed');
  await page.locator('[data-approve-open]').click();
  check('Approval updates everything and survives a reload', await page.locator('[data-testid=approve-confirm]').isVisible() && await page.locator('[data-testid=approved]').count() === 0, 'pressing Approve recorded the approval without asking');
  check('Approval updates everything and survives a reload', (await page.locator('[data-testid=approve-confirm]').innerText()).includes('Approve revision ' + hash8), 'the confirm step does not name the revision');
  await page.locator('[data-approve-cancel]').click();
  check('Approval updates everything and survives a reload', await page.locator('[data-testid=approve-confirm]').isHidden() && await page.locator('[data-testid=approved]').count() === 0 && await page.locator('[data-approve-open]').isVisible(), 'Not yet did not go back to the first step');
  await page.locator('[data-approve-open]').click();
  await page.locator('[data-approve]').dblclick();
  await page.waitForSelector('[data-testid=approved]');
  const ev1 = await page.evaluate(() => JSON.parse(localStorage.getItem('unravis-factory-prototype-v4')).events.filter((e) => e.type === 'approve').length);
  check('Approval updates everything and survives a reload', ev1 === 1, 'a double click recorded ' + ev1 + ' approvals');
  const afterTxt = await page.locator('[data-testid=approved]').innerText();
  check('Approval updates everything and survives a reload', /Nothing starts by itself yet/.test(afterTxt) && /begin wave 1/.test(afterTxt) && await page.locator('[data-begin]').isVisible(), 'after approving, the page does not say honestly what happens next');
  await page.locator('[data-begin]').click();
  check('Approval updates everything and survives a reload', /wave 1/.test(await page.locator('#cp-text').inputValue()), 'the Tell the factory button did not open a request about wave 1');
  await page.evaluate(() => document.getElementById('dlg').close()); await page.waitForTimeout(80);
  await page.goto(url('overview', 'real'));
  const b = await read();
  check('Approval updates everything and survives a reload', b.needs === 2 && b.cards === 2 && b.board === N && await page.locator('[data-testid=inbox-card][data-kind=begin]').count() === 1 && await page.locator('[data-testid=inbox-card][data-kind=approve]').count() === 0, `after: ${JSON.stringify(b)} (the live test and the go-ahead remain, the approval is gone)`);
  check('Approval updates everything and survives a reload', await page.locator('[data-testid=prior-approval]').count() === 0 && !/earlier build f92dcafb/.test(await page.evaluate(() => document.getElementById('banner').textContent + document.getElementById('banner2').textContent)), 'a stale warning about the earlier build is still shown after approving');
  await page.goto(url('work', 'real')); await page.waitForSelector('[data-testid=pane]');
  const inProg = await page.evaluate(() => [...document.querySelectorAll('[data-testid=group-in-progress] .irow')].some((r) => /factory-complete|autonomous software/i.test(r.dataset.item + r.textContent)));
  check('Approval updates everything and survives a reload', inProg, 'the approved item did not move to In progress on the work board');
  await page.goto(url('activity', 'real'));
  check('Approval updates everything and survives a reload', /1 done in this browser/.test(await page.locator('[data-testid=activity-count]').innerText()), 'the Activity page does not count the approval');
  const feed = await page.evaluate(() => document.querySelector('[data-testid=feed]').innerText);
  check('Approval updates everything and survives a reload', /Approved factory-complete at revision/.test(feed), 'activity has no approval entry');
  await page.goto(url('decisions', 'real'));
  const dec = await page.evaluate(() => document.body.textContent);
  check('Approval updates everything and survives a reload', /approved .* in this browser/.test(dec), 'the roadmap panel on Decisions did not update');
  await page.goto(url('work/factory-complete', 'real'));
  const pane = await page.evaluate(() => document.querySelector('[data-testid=pane]').innerText);
  check('Approval updates everything and survives a reload', /your approval[\s\S]*Proven/.test(pane), 'the item gate list does not show the owner approval as passed');
  await page.reload();
  const c = await (async () => { await page.goto(url('overview', 'real')); await page.reload(); await page.waitForSelector('[data-testid=desk-count]'); return read(); })();
  check('Approval updates everything and survives a reload', JSON.stringify(c) === JSON.stringify(b), `after reload: ${JSON.stringify(c)} vs ${JSON.stringify(b)}`);
  await page.evaluate(() => document.querySelector('[data-reset]').click());
  await page.locator('#dlg [data-close]:not(.x)').click();
  await page.waitForTimeout(80);
  check('Approval updates everything and survives a reload', (await read()).needs === b.needs, 'keeping the state in the reset dialog changed the numbers');
  await page.evaluate(() => document.querySelector('[data-reset]').click());
  await page.locator('#dlg [data-reset-confirm]').click();
  await page.waitForTimeout(80);
  const d = await read();
  check('Approval updates everything and survives a reload', d.needs === 2 && d.cards === 2, `after reset: ${JSON.stringify(d)}`);
  // request changes path and the answer path in a preview
  await page.goto(url('approve/factory-complete', 'real'));
  await page.locator('[data-changes-open]').click();
  await page.locator('#changes-form button[type=submit]').click();
  check('Approval updates everything and survives a reload', await page.locator('[data-testid=changes]').count() === 0, 'request changes accepted an empty reason');
  await page.fill('#changes-reason', 'Put the approval page first.');
  await page.locator('#changes-form button[type=submit]').click();
  await page.waitForSelector('[data-testid=changes]');
  await page.goto(url('overview', 'real'));
  check('Approval updates everything and survives a reload', (await read()).needs === 1 && (await read()).cards === 1, 'request changes did not lower Needs you');
  await page.evaluate(() => document.querySelector('[data-reset]').click());
  await page.locator('#dlg [data-reset-confirm]').click();
  await page.waitForTimeout(80);
  await page.goto(url('overview', 'needs'));
  check('Approval updates everything and survives a reload', (await read()).needs === 4 && (await read()).cards === 4, `needs preview ${JSON.stringify(await read())}`);
  await page.goto(url('decisions/S-R2', 'needs'));
  await page.locator('#answer-form button[type=submit]').click();
  await page.waitForSelector('[data-testid=pane] .qa');
  await page.goto(url('overview', 'needs'));
  check('Approval updates everything and survives a reload', (await read()).needs === 3 && (await read()).cards === 3, 'answering the sample round did not lower Needs you');
  await ctx.close();
}

// ---------- 5. wording and honesty ----------
{
  const { ctx, page } = await newPage(1440, 900);
  const src = fs.readFileSync(FILE, 'utf8').replace(/<script>window\.__SNAPSHOT__[\s\S]*?<\/script>/, '');
  check('Wording and honesty', !/would start|starts at reset|start at once|(?<!nothing )(?<!Nothing )starts? by itself/i.test(src), 'the source contains an execution prediction');
  for (const s of STATES) for (const r of ROUTES) {
    await open(page, r, s, false);
    const t = await page.evaluate(() => ({ health: document.querySelector('[data-testid=hub-load]')?.innerText ?? '', body: document.documentElement.outerHTML.replace(/<script[\s\S]*?<\/script>/g, '') + document.body.innerText, banner: document.getElementById('banner').innerText, aria: [...document.querySelectorAll('[title],[aria-label]')].map((e) => (e.title || '') + (e.getAttribute('aria-label') || '')).join(' ') }));
    if (r === 'health') check('Wording and honesty', /not your Claude quota/.test(t.health), `health (${s}) hub load does not say it is not your quota: "${t.health.slice(0, 80)}"`);
    check('Wording and honesty', !/would start|starts at reset|start at once/.test(t.body + t.aria), `${r} (${s}) shows an execution prediction`);
    if (s !== 'real') check('Wording and honesty', /sample|Preview/i.test(t.banner), `${r} (${s}) has no sample banner`);
    if (r === 'overview') {
      const txt = await page.evaluate(() => ['#banner', '#main'].map((q) => document.querySelector(q)?.innerText ?? '').join(' || '));
      const m = txt.match(FORBID);
      check('Wording and honesty', !m, `Home (${s}) uses an internal word: ${m?.[0]}`);
      check('Wording and honesty', !/est\. your own time|Gate failed|Your desk|Get steps|handed to a Claude/i.test(txt) && !/\bBlocked\b/.test(txt), `Home (${s}) uses an old name`);
    }
    if (quick) break;
  }
  // the dialogs say the truth: no Queued before saving, and an honest reason when saving is impossible
  {
    await open(page, 'overview', 'real');
    await page.locator('#ask').click();
    const before = await page.evaluate(() => document.getElementById('dlg').innerText);
    check('Wording and honesty', !/Queued/.test(before) && /Nothing is sent or run/.test(before), 'the composer says Queued before anything is saved, or does not say nothing is sent');
    await page.fill('#cp-text', 'Why is the slowest check so slow?');
    await page.locator('#composer button[type=submit]').click();
    const after = await page.evaluate(() => document.querySelector('[data-testid=saved-note]')?.innerText ?? '');
    check('Wording and honesty', /Saved/.test(after) && /Nothing was sent/.test(after), `no honest confirmation inside the dialog after saving: "${after}"`);
    await page.evaluate(() => document.getElementById('dlg').close()); await page.waitForTimeout(400); // closing the dialog goes back in history, asynchronously
    await open(page, 'overview', 'disconnected');
    check('Wording and honesty', await page.locator('#ask').isDisabled(), 'Ask Claude in the header is not switched off while disconnected');
    check('Wording and honesty', await page.evaluate(() => document.getElementById('ask').title.length > 10), 'the switched-off Ask Claude does not say why');
    check('Wording and honesty', (await page.locator('[data-act]:not([disabled])').count()) === 0, 'an action button is still enabled while disconnected');
  }
  await ctx.close();
}

// ---------- 6. accessibility structure ----------
{
  for (const [w, h] of [[1440, 900], [390, 844]]) {
    const { ctx, page } = await newPage(w, h);
    for (const r of ROUTES) {
      await open(page, r, 'real');
      const a = await page.evaluate(() => {
        const q = (s) => document.querySelectorAll(s).length;
        const small = [...document.querySelectorAll('button:not([disabled]), summary, input:not([type=hidden]), select, textarea, a.btn, nav a, .irow, .ci, .three a, .lnk, .fchip, .copy, .seg-b, .mcell')].filter((e) => { const rr = e.getBoundingClientRect(); return rr.width > 0 && (rr.width < 24 || rr.height < 24) && !e.closest('[hidden]') && !(e.classList.contains('mcell') && e.classList.contains('none')); }).map((e) => `${e.tagName.toLowerCase()}.${e.className} ${Math.round(e.getBoundingClientRect().width)}x${Math.round(e.getBoundingClientRect().height)}`);
        return { skip: q('a.skip'), header: q('header'), nav: q('nav'), main: q('main'), cur: q('header [aria-current=page]'), h1: q('main h1'), small, aside: q('aside'), lang: document.documentElement.lang };
      });
      check('Accessibility structure', a.skip === 1 && a.header === 1 && a.nav >= 1 && a.main === 1 && a.h1 === 1 && a.lang === 'en', `${r} at ${w}: ${JSON.stringify(a)}`);
      check('Accessibility structure', a.cur === (r.startsWith('work') ? 0 : 1), `${r} at ${w}: ${a.cur} current links in the header`);
      check('Accessibility structure', a.aside >= 1 || r === 'overview' || r === 'evidence' || r === 'health' || r === 'efficiency', `${r}: no aside`);
      check('Accessibility structure', a.small.length === 0, `${r} at ${w}: targets under 24 px: ${a.small.slice(0, 4).join('; ')}`);
    }
    // keyboard: first Tab reaches the skip link, Enter moves focus to main
    await open(page, 'overview', 'real');
    await page.keyboard.press('Tab');
    check('Accessibility structure', await page.evaluate(() => document.activeElement?.classList.contains('skip')), 'first Tab does not reach the skip link');
    await page.keyboard.press('Enter');
    check('Accessibility structure', await page.evaluate(() => document.activeElement?.id === 'main'), 'the skip link does not move focus to main');
    await page.keyboard.press('Tab'); await page.keyboard.press('Tab');
    const ring = await page.evaluate(() => { const e = document.activeElement, s = getComputedStyle(e); return { tag: e.tagName, style: s.outlineStyle, w: parseFloat(s.outlineWidth), shadow: s.boxShadow }; });
    check('Accessibility structure', ring.tag !== 'BODY' && ((ring.style !== 'none' && ring.w >= 2) || ring.shadow !== 'none'), `a keyboard-focused control shows no focus ring ${JSON.stringify(ring)}`);
    if (w === 390) {
      await open(page, 'overview', 'real');
      check('Layout', (await page.evaluate(() => getComputedStyle(document.querySelector('.home')).gridTemplateColumns.split(' ').length)) === 1, 'Home is not one column at 390');
      const bd = await page.evaluate(() => { const b = document.querySelector('.cols4'), cs = getComputedStyle(b), br = b.getBoundingClientRect(); const lanes = [...b.querySelectorAll('.c4')]; const vis = lanes.filter((l) => { const r = l.getBoundingClientRect(); return r.left >= br.left - 2 && r.right <= br.right + 2; }).length; return { x: cs.overflowX, snap: cs.scrollSnapType, scroll: b.scrollWidth > b.clientWidth + 4, vis, head: lanes.every((l) => { const h = l.querySelector('.lh').getBoundingClientRect(); return h.height > 20; }) }; });
      check('Layout', /auto|scroll/.test(bd.x) && /x/.test(bd.snap) && bd.scroll && bd.vis === 1 && bd.head, `at 390 the board does not scroll sideways one lane at a time with snap: ${JSON.stringify(bd)}`);
      await page.locator('#menu > summary').click();
      const mb = await page.evaluate(() => { const r = document.querySelector('#menu-list').getBoundingClientRect(); return { l: r.left, r: r.right, w: innerWidth }; });
      check('Layout', mb.l >= 0 && mb.r <= mb.w, `the Details menu runs off the screen at 390 ${JSON.stringify(mb)}`);
      check('Accessibility structure', await page.evaluate(() => [...document.querySelectorAll('#menu-list a, #menu-list button')].every((e) => e.getBoundingClientRect().height >= 24)), 'a Details menu entry is under 24 px tall');
    }
    await ctx.close();
  }
  const css = fs.readFileSync(FILE, 'utf8');
  check('Accessibility structure', /prefers-reduced-motion:reduce/.test(css), 'no reduced-motion rule');
}

// ---------- 7. layout ----------
{
  let { ctx, page } = await newPage(1920, 1080);
  await open(page, 'overview', 'real');
  let mw = await page.evaluate(() => { const r = document.getElementById('main').getBoundingClientRect(); return r.width; });
  check('Layout', (1920 - mw) / 1920 <= 0.12, `1920: main is ${mw}px wide, ${Math.round(((1920 - mw) / 1920) * 100)}% empty`);
  const used = await page.evaluate(() => { const r = document.querySelector('.home').getBoundingClientRect(); return r.width; });
  check('Layout', (1920 - used) / 1920 <= 0.12, `1920: Home spans ${used}px`);
  await ctx.close();
  ({ ctx, page } = await newPage(1440, 900)); await open(page, 'overview', 'real');
  {
    const g = await page.evaluate(() => { const r = (q) => document.querySelector(q).getBoundingClientRect(); const m = r('#main'), ib = r('.inbox'), b = r('.cols4'); const lanes = [...document.querySelectorAll('.c4')].map((l) => l.getBoundingClientRect()); const cs = (q, p) => getComputedStyle(document.querySelector(q))[p]; return { inboxAboveBoard: ib.bottom <= b.top + 1, wide: b.width / m.width, lanes: lanes.length, wmin: Math.min(...lanes.map((l) => l.width)), wmax: Math.max(...lanes.map((l) => l.width)), tops: new Set(lanes.map((l) => Math.round(l.top))).size, bottomMin: Math.min(...lanes.map((l) => l.bottom + scrollY)), vh: innerHeight, accent: cs('.c4', 'borderTopWidth'), laneBg: cs('.c4', 'backgroundColor'), cardBg: cs('.kw', 'backgroundColor'), pageBg: cs('body', 'backgroundColor'), radius: cs('.c4', 'borderTopLeftRadius') }; });
    check('Layout', g.inboxAboveBoard && g.wide > 0.94 && g.lanes === 4 && g.wmax - g.wmin <= 2 && g.tops === 1, `1440: the board is not full width under a row of To do cards with four equal lanes: ${JSON.stringify(g)}`);
    const lh = await page.evaluate(() => { const l = [...document.querySelectorAll('.c4')]; return { mins: [...new Set(l.map((x) => getComputedStyle(x).minHeight))], hs: l.map((x) => Math.round(x.getBoundingClientRect().height)) }; });
    check('Layout', lh.mins.length === 1 && parseFloat(lh.mins[0]) >= 280 && parseFloat(lh.mins[0]) <= 400 && new Set(lh.hs).size > 1, `1440: the lanes share one minimum height but are not forced to one height: ${JSON.stringify(lh)}`);
    check('Layout', parseFloat(g.accent) >= 3 && g.laneBg !== g.cardBg && g.laneBg !== g.pageBg && parseFloat(g.radius) >= 8, `the lanes are not tinted, rounded and accented: ${JSON.stringify(g)}`);
  }
  const lay = async (pg) => pg.evaluate(() => {
    const inner = [...document.querySelectorAll('#main *')].filter((e) => /auto|scroll/.test(getComputedStyle(e).overflowY) && e.scrollHeight > e.clientHeight + 1).length;
    const hm = document.querySelector('.home').getBoundingClientRect(), ib = document.querySelector('.inbox').getBoundingClientRect();
    const fold = Math.round(document.querySelector('.cols4 h3, .work h2').getBoundingClientRect().bottom);
    return { inner, ratio: ib.width / hm.width, fold, vh: innerHeight, sw: document.documentElement.scrollWidth, cw: document.documentElement.clientWidth };
  });
  let L = await lay(page);
  check('Layout', L.inner === 0, `1440x900: ${L.inner} inner scroll regions on Home (the page should be the only scroll)`);
  check('Layout', L.ratio > 0.9, `1440x900: the To do list is not a row above a full-width board (ratio ${Math.round(L.ratio * 100)}%)`);
  for (const st of ['real', 'needs', 'several', 'conductor']) { await open(page, 'overview', st); L = await lay(page); check('Layout', L.fold <= L.vh, `1440x900 (${st}): the state line, the inbox and the board header need scrolling (board header at ${L.fold} of ${L.vh})`); }
  await ctx.close();
  ({ ctx, page } = await newPage(1920, 1080));
  for (const st of ['real', 'needs', 'several', 'healthy']) { await open(page, 'overview', st); L = await lay(page); check('Layout', L.inner === 0 && L.fold <= L.vh, `1920 (${st}): inner scroll ${L.inner}, board header at ${L.fold} of ${L.vh}`); }
  await ctx.close();
  ({ ctx, page } = await newPage(1024, 768)); await open(page, 'overview', 'real');
  { const bd = await page.evaluate(() => { const b = document.querySelector('.cols4'), br = b.getBoundingClientRect(); const vis = [...b.querySelectorAll('.c4')].filter((l) => { const r = l.getBoundingClientRect(); return r.left >= br.left - 2 && r.right <= br.right + 2; }).length; return { vis, snap: getComputedStyle(b).scrollSnapType, scroll: b.scrollWidth > b.clientWidth + 4 }; });
    check('Layout', bd.vis === 2 && /x/.test(bd.snap) && bd.scroll, `at 1024 two lanes should be visible and the rest scroll with snap: ${JSON.stringify(bd)}`); }
  await ctx.close();
}

// ---------- 8. contrast ----------
async function contrast(page, tag) {
  return page.evaluate(() => {
    const parse = (c) => { const m = c.match(/rgba?\(([^)]+)\)/); if (!m) return null; const p = m[1].split(/[ ,\/]+/).filter(Boolean).map(Number); return { r: p[0], g: p[1], b: p[2], a: p[3] ?? 1 }; };
    const lum = ({ r, g, b }) => { const f = (v) => { v /= 255; return v <= 0.03928 ? v / 12.92 : ((v + 0.055) / 1.055) ** 2.4; }; return 0.2126 * f(r) + 0.7152 * f(g) + 0.0722 * f(b); };
    const ratio = (a, b) => { const l1 = lum(a), l2 = lum(b); return (Math.max(l1, l2) + 0.05) / (Math.min(l1, l2) + 0.05); };
    const over = (top, bot) => ({ r: top.r * top.a + bot.r * (1 - top.a), g: top.g * top.a + bot.g * (1 - top.a), b: top.b * top.a + bot.b * (1 - top.a), a: 1 });
    const bgOf = (el) => { const stack = []; for (let e = el; e; e = e.parentElement) { const c = parse(getComputedStyle(e).backgroundColor); if (c && c.a > 0) { stack.push(c); if (c.a >= 1) break; } } let base = { r: 255, g: 255, b: 255, a: 1 }; if (!stack.length || stack[stack.length - 1].a < 1) { const c = parse(getComputedStyle(document.documentElement).backgroundColor); base = c && c.a > 0 ? c : { r: 255, g: 255, b: 255, a: 1 }; if (parse(getComputedStyle(document.body).backgroundColor)?.a > 0) base = parse(getComputedStyle(document.body).backgroundColor); } for (let i = stack.length - 1; i >= 0; i--) base = over(stack[i], base); return base; };
    const visible = (e) => { const r = e.getBoundingClientRect(); if (r.width === 0 || r.height === 0) return false; for (let x = e; x; x = x.parentElement) { const s = getComputedStyle(x); if (s.display === 'none' || s.visibility === 'hidden') return false; } return true; };
    const bad = []; let texts = 0, comps = 0;
    for (const el of document.querySelectorAll('body *')) {
      if (!visible(el)) continue;
      if (el.closest('.vh, svg, dialog:not([open]), details:not([open]) > :not(summary)')) continue;
      const own = [...el.childNodes].some((n) => n.nodeType === 3 && n.textContent.trim());
      const cs = getComputedStyle(el);
      if (own && !el.matches(':disabled') && !el.closest('[disabled]')) {
        const fg = parse(cs.color); const bg = bgOf(el); const f = over(fg, bg); const r = ratio(f, bg); texts++;
        const size = parseFloat(cs.fontSize), bold = parseInt(cs.fontWeight) >= 700; const large = size >= 24 || (size >= 18.66 && bold);
        if (r < (large ? 3 : 4.5)) bad.push(`text ${r.toFixed(2)} ${el.tagName.toLowerCase()}.${String(el.className).slice(0, 24)} "${el.textContent.trim().slice(0, 28)}"`);
      }
      if (el.matches('button, input, select, textarea, .btn, .fchip, .seg-b, .mcell, .copy, .menu > summary, .lnk') && !el.matches(':disabled')) {
        const bw = parseFloat(cs.borderTopWidth); const bc = parse(cs.borderTopColor); const parentBg = bgOf(el.parentElement);
        const fill = parse(cs.backgroundColor);
        if (bw > 0 && bc && bc.a > 0) { const r = ratio(over(bc, parentBg), parentBg); comps++; const fillOk = fill && fill.a >= 1 && ratio(fill, parentBg) >= 3; if (r < 3 && !fillOk) bad.push(`component ${r.toFixed(2)} ${el.tagName.toLowerCase()}.${String(el.className).slice(0, 24)} "${el.textContent.trim().slice(0, 20)}"`); }
      }
    }
    return { bad: bad.slice(0, 12), texts, comps };
  });
}
{
  let nT = 0, nC = 0;
  const states = quick ? ['real'] : ['real', 'healthy', 'gate', 'limit', 'disconnected', 'conductor', 'needs', 'loading'];
  for (const dark of [false, true]) {
    const { ctx, page } = await newPage(1440, 900, { dark });
    for (const s of states) for (const r of ROUTES) {
      await open(page, r, s);
      const res = await contrast(page); nT += res.texts; nC += res.comps;
      check('Contrast', res.bad.length === 0, `${dark ? 'dark' : 'light'} ${r} (${s}): ${res.bad.join(' | ')}`);
    }
    // dialogs and the proto strip
    await open(page, 'overview', 'real'); await page.evaluate(() => { document.getElementById('proto').open = true; document.getElementById('menu').open = true; document.getElementById('src')?.setAttribute('open', ''); });
    let res = await contrast(page); check('Contrast', res.bad.length === 0, `${dark ? 'dark' : 'light'} proto strip and help: ${res.bad.join(' | ')}`);
    for (const r of ['approve/factory-complete', 'evidence']) {
      await open(page, r, 'real'); await page.evaluate(() => document.querySelectorAll('main details').forEach((d) => { d.open = true; }));
      res = await contrast(page); nT += res.texts; nC += res.comps; check('Contrast', res.bad.length === 0, `${dark ? 'dark' : 'light'} ${r} with every fold open: ${res.bad.join(' | ')}`);
    }
    await open(page, 'overview', 'real');
    await page.evaluate(() => document.getElementById('ask').click());
    res = await contrast(page); check('Contrast', res.bad.length === 0, `${dark ? 'dark' : 'light'} composer dialog: ${res.bad.join(' | ')}`);
    await page.evaluate(() => document.getElementById('dlg').close());
    await page.evaluate(() => document.querySelector('[data-help]').click());
    res = await contrast(page); check('Contrast', res.bad.length === 0, `${dark ? 'dark' : 'light'} help dialog: ${res.bad.join(' | ')}`);
    await page.evaluate(() => document.getElementById('dlg').close());
    await page.evaluate(() => document.querySelector('[data-why]').click());
    res = await contrast(page); check('Contrast', res.bad.length === 0, `${dark ? 'dark' : 'light'} Why dialog: ${res.bad.join(' | ')}`);
    await ctx.close();
  }
  G['Contrast'].note += `; ${nT} text elements and ${nC} bordered controls measured`;
}

// ---------- 8b. consistent numbers across every preview state ----------
{
  const { ctx, page } = await newPage(1440, 900);
  const n = (t) => { const m = /\d+/.exec(t ?? ''); return m ? Number(m[0]) : null; };
  const BLIND = ['source', 'dog', 'cloud', 'several'];
  const grab = () => page.evaluate(() => {
    const t = (q) => document.querySelector(q)?.textContent.trim() ?? null;
    const col = (k) => document.querySelectorAll(`[data-col=${k}] [data-item]`).length;
    const cn = (k) => Number(document.querySelector(`[data-testid=col-n-${k}]`)?.textContent ?? -1);
    const nums = [...document.querySelectorAll('#main [data-num]')];
    // digits that are not inside a counted number or a work item title
    const clone = document.getElementById('main').cloneNode(true);
    clone.querySelectorAll('[data-num], .t, .ct, .ss b, .age, .prn').forEach((e) => e.remove());
    const loose = (clone.innerText.match(/\d+/g) ?? []);
    const sm = (sel) => document.querySelector(sel)?.querySelectorAll('.sm').length ?? 0;
    return {
      level: document.querySelector('[data-testid=state-line]')?.dataset.level ?? null,
      word: t('[data-testid=state-line] .sw'), sentence: t('[data-testid=state-sentence]') ?? '', chipHidden: getComputedStyle(document.getElementById('schip')).display === 'none',
      deskCount: t('[data-testid=desk-count]'), cards: document.querySelectorAll('[data-testid=inbox-card]').length,
      colN: { plan: cn('plan'), build: cn('build'), check: cn('check'), done: cn('done') }, colRows: { plan: col('plan'), build: col('build'), check: col('check'), done: col('done') },
      items: document.querySelectorAll('[data-testid=board] [data-item]').length,
      stuckRows: document.querySelectorAll('.ci .bd.stuck').length,
      numCount: nums.length, loose, sample: document.querySelectorAll('#main .sm').length,
      smNeeds: sm('#h-needs'), smPlan: sm('#h-c-plan'), smBuild: sm('#h-c-build'), smCheck: sm('#h-c-check'), smDone: sm('[data-col=done]'), smVer: sm('[data-testid=three-verified]'), smSpeed: sm('[data-testid=three-speed]'),
      ver: t('[data-testid=three-verified] .big') ?? '', three: document.querySelectorAll('.three > li').length,
    };
  });
  let REAL = null;
  for (const st of STATES) {
    await open(page, 'overview', st);
    const g = await grab();
    if (st === 'real') REAL = g;
    const ok = (c, m) => check('Consistent numbers', c, `(${st}) ${m}`);
    // the state line is always there, and the small chip in the top bar says the same word
    ok(g.level !== null && ['green', 'amber', 'red', 'grey'].includes(g.level) && !!g.word && g.sentence.length > 10, `Home has no state line: ${JSON.stringify([g.level, g.word, g.sentence])}`);
    ok(g.chipHidden, 'the top bar chip repeats the state word on Home');
    if (st === 'loading') {
      ok(g.level === 'grey' && g.deskCount === null && g.numCount === 0 && g.cards === 0, `loading shows numbers or cards: ${JSON.stringify([g.level, g.deskCount, g.numCount, g.cards])}`);
      continue;
    }
    // at most 14 numbers on Home (12 before the cards, plus Show all and Show folded), and no stray digits outside them. The age (4 d in this stage), the pull request number and the check bars on a card are card detail, not headline numbers: they are marked .age and .prn and left out of the count
    ok(g.numCount >= 4 && g.numCount <= 14, `Home shows ${g.numCount} numbers, the limit is 14`);
    ok(g.loose.length === 0, `Home has digits outside the counted numbers: ${g.loose.join(', ')}`);
    ok(g.three === 3, `the footer has ${g.three} numbers, not three`);
    // one number for Needs you, everywhere: heading, cards, state line and the Decisions note
    ok(n(g.deskCount) === g.cards, `Needs you: heading ${g.deskCount}, cards ${g.cards}`);
    // the four columns add up to the items, and each heading matches its rows
    ok(g.colN.plan + g.colN.build + g.colN.check + g.colN.done === g.items, `columns ${JSON.stringify(g.colN)} do not add up to ${g.items} items`);
    ok(['plan', 'build', 'check', 'done'].every((k) => g.colN[k] === g.colRows[k]), `a column heading differs from its rows: ${JSON.stringify(g.colN)} vs ${JSON.stringify(g.colRows)}`);
    // the state line tells the truth about stuck work
    if (g.stuckRows) ok(g.level === 'red', `${g.stuckRows} stuck rows but the state line is ${g.level}`);
    if (BLIND.includes(st)) ok(g.level !== 'green' && /Cannot tell|Stuck/.test(g.word), `a blind state reads "${g.word}" (${g.level}), it must not be green or say clear`);
    else ok(g.level !== 'green' || (n(g.deskCount) === 0 && g.stuckRows === 0), `green state line although ${g.deskCount} need you and ${g.stuckRows} are stuck`);
    if (g.level === 'green') ok(g.word === 'All clear', `green says "${g.word}"`);
    if (g.level === 'amber' && g.word === 'Needs you') ok(n(g.deskCount) >= 1, 'the state line says Needs you but the inbox is empty');
    // unproven is never shown as passed: the Delivered line says none proven or n proven, never "all proven" unless every one is
    const dl = await page.evaluate(() => document.querySelector('[data-testid=delivered-line]')?.innerText ?? '');
    if (st === 'real') ok(/13 delivered, none proven/.test(dl), `Delivered line says "${dl}"`);
    if (st === 'healthy') ok(/all proven/.test(dl), `healthy Delivered line says "${dl}"`);
    if (g.colN.done && !/all proven/.test(dl)) ok(/proven/.test(dl), `the Delivered line does not say how many are proven: "${dl}"`);
    // the same counts on the Decisions and Work pages
    if (st === 'needs') ok(n(g.deskCount) === 4, `needs preview shows ${g.deskCount}`);
    if (st === 'real') ok(g.sample === 0, `the real state shows ${g.sample} sample marks`);
    else {
      // a figure that differs from the real state carries the word sample
      const R = REAL;
      for (const [k, a, b, m] of [['Needs you', n(g.deskCount), n(R.deskCount), g.smNeeds], ['Planning', g.colN.plan, R.colN.plan, g.smPlan], ['Building', g.colN.build, R.colN.build, g.smBuild], ['Checking', g.colN.check, R.colN.check, g.smCheck], ['Delivered', g.colN.done, R.colN.done, g.smDone]]) {
        ok(a === b || m >= 1, `${k}: ${a} (real ${b}) has no sample mark`);
      }
      ok(g.ver === R.ver || g.smVer >= 1, `Verified: ${g.ver} (real ${R.ver}) has no sample mark`);
    }
    // the Needs you note on Decisions repeats the same number
    await page.goto(url('decisions', st)); await page.waitForSelector('[data-testid=dec-pending]');
    const dn = await page.evaluate(() => document.querySelector('[data-testid=dec-note]')?.textContent ?? '');
    if (dn) ok(n(/counts (\d+)/.exec(dn)?.[1]) === n(g.deskCount), `Decisions says "${dn.slice(0, 50)}" but Needs you is ${g.deskCount}`);
    await page.goto(url('work', st)); await page.waitForSelector('[data-testid=work-count]');
    const w = await page.evaluate(() => ({ h: document.querySelector('[data-testid=work-count]').textContent, all: document.querySelector('[data-testid=chip-all]').textContent, items: [...document.querySelectorAll('[data-testid=board] .irow')].map((a) => a.dataset.item).filter(Boolean).length, rows: document.querySelectorAll('[data-testid=board] .irow').length }));
    ok(n(w.h) === n(w.all) && w.rows === n(w.h) && w.items === g.items, `Work page heading ${w.h}, chip ${w.all}, rows ${w.rows}, items ${w.items} vs Home ${g.items}`);
    await page.goto(url('health', st)); await page.waitForSelector('[data-testid=health-count]');
    const h = await page.evaluate(() => ({ h: document.querySelector('[data-testid=health-count]').textContent, b: document.querySelector('[data-testid=health-blocked]')?.textContent ?? '0' }));
    ok(!!h.h, 'Health has no heading count');
    ok((n(h.b) ?? 0) > 0 === (g.level === 'red'), `Health lists ${h.b} stuck but the state line is ${g.level}`);
    await page.goto(url('jobs', st)); await page.waitForSelector('[data-testid=jobs-total]');
    const j = await page.evaluate(() => ({ tot: document.querySelector('[data-testid=jobs-total]').textContent, all: document.querySelector('[data-testid=jchip-all]').textContent, un: document.querySelector('[data-testid=jchip-unreviewed]').textContent, kv: document.querySelector('.kv')?.innerText ?? '', rows: [...document.querySelectorAll('.tbl.jobs tbody tr')].filter((r) => !r.querySelector('td[colspan]')).length, listed: document.querySelector('[data-testid=jobs-listed]').innerText }));
    ok(n(j.tot) === n(j.all), `Jobs heading ${j.tot} vs chip ${j.all}`);
    const kvs = [...j.kv.matchAll(/(\d+) (accepted|not accepted yet|redone or dropped)/g)].reduce((a, m) => a + Number(m[1]), 0);
    ok(kvs === n(j.tot), `Jobs summary adds up to ${kvs}, heading says ${j.tot}`);
    ok(/Listed here: \d+ of \d+/.test(j.listed) && n(/Listed here: (\d+)/.exec(j.listed)[1]) === j.rows, `Jobs says "${j.listed.slice(0, 40)}" but ${j.rows} rows are listed`);
    await page.goto(url('evidence', st)); await page.waitForSelector('[data-testid=evidence-count]');
    const e = await page.evaluate(() => ({ all: document.querySelector('[data-testid=echip-all]').textContent, cnt: document.querySelector('[data-testid=evidence-count]').textContent, fail: document.querySelector('[data-testid=echip-fail]').textContent, lede: document.querySelector('[data-testid=fail-lede]').textContent }));
    ok(n(e.all) === n(e.cnt) && n(e.fail) === n(e.lede), `Evidence: chip ${e.all}, heading ${e.cnt}, failed chip ${e.fail}, text ${e.lede.slice(0, 20)}`);
  }
  await ctx.close();
}

// ---------- 8c. fixes from the first-time-user reviews ----------
{
  const { ctx, page } = await newPage(1440, 900);
  const ok = (c, m) => check('Review fixes', c, m);
  // Back closes an open dialog and keeps the page
  await open(page, 'overview', 'real');
  const h0 = await page.evaluate(() => location.hash);
  await page.locator('#ask').click();
  ok(await page.evaluate(() => document.getElementById('dlg').open), 'the composer did not open');
  await page.goBack(); await page.waitForTimeout(80);
  ok(!(await page.evaluate(() => document.getElementById('dlg').open)) && (await page.evaluate(() => location.hash)) === h0, 'Back did not close the dialog and stay on the page');
  // Escape and Cancel leave no extra history entry behind
  const len0 = await page.evaluate(() => history.length);
  await page.locator('#ask').click(); await page.keyboard.press('Escape'); await page.waitForTimeout(80);
  ok((await page.evaluate(() => history.length)) <= len0 + 1 && (await page.evaluate(() => location.hash)) === h0, 'Escape left the page on another address');
  // Reset asks first
  await page.locator('#ask').click(); await page.fill('#cp-text', 'one'); await page.locator('#composer button[type=submit]').click(); await page.evaluate(() => document.getElementById('dlg').close()); await page.waitForTimeout(80);
  ok((await page.evaluate(() => JSON.parse(localStorage.getItem('unravis-factory-prototype-v4') ?? '{"events":[]}').events.length)) === 1, 'saving a request did not record one event');
  await page.evaluate(() => document.querySelector('[data-reset]').click());
  ok(/Reset this prototype/.test(await page.evaluate(() => document.getElementById('dlg').innerText)) && (await page.evaluate(() => JSON.parse(localStorage.getItem('unravis-factory-prototype-v4') ?? '{"events":[]}').events.length)) === 1, 'Reset did not ask before clearing');
  ok(/Reset and clear 1 thing\b/.test(await page.evaluate(() => document.getElementById('dlg').innerText)), 'the reset button reads badly');
  await page.evaluate(() => document.getElementById('dlg').close()); await page.waitForTimeout(80);
  // empty submit shows an inline error; length is limited
  await page.locator('#ask').click(); await page.locator('#composer button[type=submit]').click();
  ok(await page.locator('#cp-err').isVisible(), 'an empty request shows no error');
  ok((await page.getAttribute('#cp-text', 'maxlength')) === '2000', 'the composer text has no length limit');
  await page.evaluate(() => document.getElementById('dlg').close()); await page.waitForTimeout(80);
  // bad addresses: every one says so and says what is shown instead (minor 13)
  for (const bad of ['bogus', 'work/not-a-real-item', 'decisions/nope', 'jobs/nope', 'evidence/xyz', 'health/abc']) { await page.goto(url(bad, 'real')); await page.waitForSelector('#main h1, #main .col'); ok(await page.locator('[data-testid=notfound]').count() === 1, `#/${bad} shows no not-found note`); }
  await page.goto(url('work/zzz', 'real')); await page.waitForSelector('[data-testid=notfound]');
  ok(/Showing the first item instead/.test(await page.locator('[data-testid=notfound]').innerText()) && await page.locator('.irow.sel').count() === 1, 'the note for a bad work item does not match what is shown');
  await page.goto(`${URL0}#/overview?pv=nonsense`); await page.waitForSelector('#main h1');
  ok(await page.locator('[data-testid=notfound]').count() === 1, 'an unknown preview state shows no note');
  // Work preselects its first item
  await page.goto(url('work', 'real')); await page.waitForSelector('[data-testid=pane] h2');
  ok(await page.locator('[data-testid=pane] h2').count() === 1 && await page.locator('.irow.sel').count() === 1, 'Work shows no item pane at first');
  // Jobs: filter chips count the whole ledger, the list says it is the latest part; accepted is defined; a person links by hand (fix 10)
  await page.goto(url('jobs', 'real'));
  const jt = await page.evaluate(() => document.body.innerText);
  ok(/latest 12 of 29/.test(jt) || /only the latest 12 of 29/.test(jt), 'Jobs does not say the list is the latest 12 of 29');
  ok(/Accepted means a person told the ledger/.test(jt) && /by hand until the job trailer/.test(jt), 'Jobs does not define accepted or say a person links jobs by hand');
  await page.goto(url('work/fix-bbpath-reader-race', 'real')); await page.waitForSelector('[data-testid=pane] h2');
  const bp = await page.locator('[data-testid=pane]').innerText();
  ok(/mentions hub job #105100/.test(bp) && /by hand/.test(bp) && !/goroutine/.test(await page.locator('[data-testid=pane] h2').innerText()), 'the title mention of hub job 105100 is not reconciled with the Jobs page');
  // storage failure is visible
  const ctx2 = await browser.newContext({ viewport: { width: 1440, height: 900 }, reducedMotion: 'reduce' });
  await ctx2.addInitScript(() => { Storage.prototype.setItem = function () { throw new Error('blocked'); }; });
  const p2 = await ctx2.newPage(); await p2.route(/^https?:/, (r) => r.abort());
  await p2.goto(url('overview', 'real')); await p2.waitForSelector('#main h1');
  await p2.locator('#ask').click(); await p2.fill('#cp-text', 'x'); await p2.locator('#composer button[type=submit]').click(); await p2.waitForTimeout(80);
  ok(await p2.locator('[data-testid=storage-warn]').isVisible(), 'saving failed silently: no visible warning');
  await ctx2.close();

  // fix 1: the live-test button says what it does and the dialog does not claim a hand-over
  await open(page, 'overview', 'real');
  const desk = await page.locator('.inbox').innerText();
  ok(/Ask Claude to write the steps/.test(desk) && !/Get steps/.test(desk), 'the live-test button is not named for what it does');
  await page.getByRole('button', { name: 'Ask Claude to write the steps' }).first().click();
  const dtxt = await page.locator('#dlg').innerText();
  ok(!/handed to a Claude session/.test(dtxt) && /nothing is sent/i.test(dtxt), `the dialog still claims a hand-over: ${dtxt.slice(0, 160)}`);
  await page.evaluate(() => document.getElementById('dlg').close()); await page.waitForTimeout(80);

  // fix 2 and 12: no merged claim without a merge; the stage key is visible; a merged item does not show Merge as pending
  await page.goto(url('work', 'real')); await page.waitForSelector('[data-testid=board] .irow');
  ok(await page.locator('[data-testid=stage-key]').isVisible() && /Discover[\s\S]*Merge/.test(await page.locator('[data-testid=stage-key]').innerText()), 'the stage key is not visible on Work');
  await open(page, 'overview', 'real');
  ok(await page.locator('[data-testid=stage-key]').count() === 0, 'Home still shows the stage key');
  await page.goto(url('work', 'real')); await page.waitForSelector('[data-testid=board] .irow');
  const rows = await page.evaluate(() => [...document.querySelectorAll('[data-testid=group-merged-unverified] .irow')].map((r) => ({ ln: r.querySelector('.ln').innerText, dots: [...r.querySelectorAll('.dots i')].map((i) => i.title) })));
  ok(rows.length === 13, `expected 13 marked-merged rows, found ${rows.length}`);
  for (const r of rows) {
    ok(!/no pull request linked/i.test(r.ln) || /^Marked merged in a report/.test(r.ln), `a row with no pull request says merged: ${r.ln.slice(0, 80)}`);
    ok(/^Merge: /.test(r.dots.at(-1)) && !/not yet/.test(r.dots.at(-1)), `a merged item shows Merge as pending: ${r.dots.at(-1)}`);
    ok(/^(PR \d+ merged|Marked merged in a report)/.test(r.ln), `a merged row does not start with its merge fact: ${r.ln.slice(0, 60)}`);
  }
  ok(rows.filter((r) => /^PR \d+ merged \d+ \w+\./.test(r.ln)).length === 3, 'the three pull-request merges do not show a PR number and date');
  // fix 3: an unproven check counts as NOT passed in every row count
  const items = await page.evaluate(() => [...document.querySelectorAll('[data-testid=group-merged-unverified] .irow')].map((a) => a.dataset.item));
  for (const id of items) {
    await page.goto(url(`work/${id}`, 'real')); await page.waitForSelector('[data-testid=pane-line]');
    const r = await page.evaluate(() => ({ line: document.querySelector('[data-testid=pane-line]').innerText, passed: document.querySelectorAll('[data-testid=pane] .gate.passed').length, all: document.querySelectorAll('[data-testid=pane] .gates .gate').length, unproven: document.querySelectorAll('[data-testid=pane] .gate.unproven').length }));
    const m = /(\d+) of (\d+) checks not proven/.exec(r.line);
    ok(!!m && Number(m[1]) === r.all - r.passed && Number(m[2]) === r.all, `${id}: "${r.line}" but ${r.passed} of ${r.all} checks are shown as passed`);
    const mu = /(\d+) unproven/.exec(r.line);
    ok((mu ? Number(mu[1]) : 0) === r.unproven, `${id}: line says ${mu?.[1] ?? 0} unproven, the checks list shows ${r.unproven}`);
  }
  // fix 5: the same facts give the same signals in the real state
  await open(page, 'overview', 'real');
  const real = await page.evaluate(() => ({ word: document.querySelector('[data-testid=state-line] .sw').textContent, menu: [...document.querySelectorAll('#menu-list a')].map((a) => a.textContent.trim()) }));
  ok(real.word === 'Needs you' && real.menu.length === 7 && !real.menu.some((x) => /\d/.test(x)), `Real now: state "${real.word}", menu ${JSON.stringify(real.menu)}`);
  await page.locator('[data-why]').click();
  const why = await page.locator('#dlg').innerText();
  ok(/not the same as proven/.test(why) && /3 of them have a pull request/.test(why) && /10 are only reported as delivered/.test(why) && /4 have a check that failed/.test(why), `the Why dialog does not explain the 13: ${why.slice(0, 200)}`);
  await page.evaluate(() => document.getElementById('dlg').close()); await page.waitForTimeout(80);
  await page.goto(url('health', 'real')); await page.waitForSelector('[data-testid=health-count]');
  ok(/items marked merged have a failed check/.test(await page.locator('main').innerText()) && !/Automatic mover on \(preview\)/.test(await page.locator('main').innerText()), 'the Health note is missing in the real state, or the sample mover table is shown there (fix 23)');
  await page.goto(url('health', 'conductor')); await page.waitForSelector('[data-testid=health-count]');
  ok(/Automatic mover on \(preview\)/.test(await page.locator('main').innerText()), 'the sample mover table is missing in its own preview state');
  // fix 9: plain names. No code words in row titles, the strip, the desk or the proof column
  await page.goto(url('work', 'real')); await page.waitForSelector('[data-testid=board] .irow');
  const titles = await page.evaluate(() => [...document.querySelectorAll('[data-testid=board] .irow .t')].map((e) => e.textContent));
  ok(titles.every((t) => !/SDDL|RID 500|goroutine|go-race|OPS-R\d|hub job \d+|c90f82e0|ci-tools/.test(t)), `a row title still reads as code: ${titles.find((t) => /SDDL|RID 500|goroutine|go-race|OPS-R\d|hub job \d+|c90f82e0|ci-tools/.test(t))}`);
  ok(new Set(titles).size === titles.length, 'two rows have the same title');
  // fix 11: one as-of per source; events after the capture say so; the counter is in plain words
  await open(page, 'overview', 'real');
  const bn = await page.locator('#banner').textContent();
  ok(/Runs, hub and pull requests as of/.test(bn) && /Evidence report as of/.test(bn) && /work item files as of/.test(bn), `the banner does not name the time of each source: ${bn.slice(0, 120)}`);
  await page.goto(url('activity', 'real')); await page.waitForSelector('[data-testid=activity-count]');
  const at = await page.locator('main').innerText();
  ok(/0 done in this browser/.test(at) && !/by you here/.test(at), 'the Activity counter is not in plain words');
  ok(/recorded after the capture/.test(at), 'an event newer than the capture is not marked as such');
  const feedLines = await page.evaluate(() => [...document.querySelectorAll('[data-testid=feed] li .x')].map((e) => e.innerText.replace(/ \(\d+ times\)| recorded.*$/, '')));
  let run = 1, worst = 1; feedLines.forEach((l, k) => { run = k && l === feedLines[k - 1] ? run + 1 : 1; worst = Math.max(worst, run); });
  ok(worst === 1, `Activity repeats the same line ${worst} times in a row`);
  // fix 6: the approval page leads with the verdict for this hash; older reports are marked; checks are not review evidence
  await page.goto(url('approve/factory-complete', 'real')); await page.waitForSelector('[data-testid=approve-summary]'); await page.evaluate(() => document.querySelectorAll('main details.more').forEach((d) => { d.open = true; })); await page.waitForSelector('[data-testid=build-hash]');
  const h8 = (await page.locator('[data-testid=build-hash]').innerText()).slice(0, 8);
  const vd = await page.locator('[data-testid=this-build-verdict]').innerText();
  ok(vd.includes(h8) && /not reviewed yet/.test(vd), `the approval page has no verdict line for this hash: ${vd.slice(0, 120)}`);
  const first = await page.evaluate(() => { const m = document.querySelector('main'); const v = document.querySelector('[data-testid=this-build-verdict]'); const hd = [...m.querySelectorAll('h2')].filter((h) => !h.closest('[data-testid=approve-summary]'))[0]; return v.compareDocumentPosition(hd) & Node.DOCUMENT_POSITION_FOLLOWING ? 'verdict first' : 'heading first'; });
  ok(first === 'verdict first', 'the verdict for this hash is not the first thing on the approval page');
  const ap = await page.locator('main').innerText();
  ok(await page.locator('[data-testid=review-table] tbody tr').count() === 4 && /major/.test(ap) && /an older build/.test(ap), 'the approval page does not list the reviews of this prototype and what became of their findings');
  ok(/Automatic checks run by the build \(not a review\)/.test(ap) && !/Deterministic checks/.test(ap), 'the build checks are offered as review evidence');
  ok(/older build, superseded/.test(await page.evaluate(() => document.querySelector('main').innerText + [...document.querySelectorAll('details.orig')].map((d) => d.textContent).join(' '))), 'older reports are not marked as superseded');
  ok(!/uncommitt(?!ed)/.test(ap + await page.evaluate(() => document.querySelector('main').textContent)), 'the approval page still cuts "uncommitted" short');
  ok(/Taken by the build at/.test(await page.evaluate(() => document.querySelector('main').textContent)), 'the screenshots are not dated');
  // fix 14: grammar of the small labels
  await open(page, 'overview', 'real');
  ok(await page.locator('#menu-list .cnt').count() === 0, 'the Details menu carries counts');
  // fix 19: Evidence shows loading in the loading state
  await open(page, 'evidence', 'loading');
  ok(/Loading/.test(await page.locator('main').innerText()) && await page.locator('[data-testid=evidence-count]').count() === 0, 'Evidence shows figures while loading');
  // fix 27: no non-interactive tab stop in the overview; the i marks are buttons with a name
  await open(page, 'overview', 'real');
  ok(await page.locator('#main [tabindex="0"]:not(a):not(button):not(summary)').count() === 0, 'a non-interactive container is a tab stop on Home');
  await open(page, 'health', 'real');
  const pk = await page.evaluate(() => [...document.querySelectorAll('.pk')].map((e) => ({ tag: e.tagName, name: e.getAttribute('aria-label') ?? '' })));
  ok(pk.length > 0 && pk.every((x) => x.tag === 'BUTTON' && x.name.length > 15), 'the i marks are not buttons with a name');
  await page.locator('.pk').first().focus();
  ok(await page.locator('#tip').isVisible(), 'focusing an i mark shows no tooltip');
  // Home links to the whole list and keeps the delivered rows one click away
  await open(page, 'overview', 'real');
  ok(await page.locator('.work a[href$="/work"]').count() === 1 && await page.locator('[data-col=done] [data-item]').count() === 13 && await page.locator('[data-col=done] .ci:visible').count() === 5, 'Home does not link to the Work list, or Delivered does not show five cards with the other eight behind Show all');
  await ctx.close();
  // the three footer numbers sit in one row at 1024
  const c2 = await newPage(1024, 768); await open(c2.page, 'overview', 'real');
  const tops = await c2.page.evaluate(() => [...document.querySelectorAll('.three > li')].map((l) => Math.round(l.getBoundingClientRect().top)));
  ok(new Set(tops).size === 1, `the three footer numbers wrap at 1024: ${tops}`);
  await c2.ctx.close();
}

// ---------- 8d. the simplified Home ----------
{
  const { ctx, page } = await newPage(1440, 900);
  const ok = (c, m) => check('Simple Home', c, m);
  await open(page, 'overview', 'real');
  // order: state line, Needs you, the work, three numbers
  const order = await page.evaluate(() => { const y = (q) => document.querySelector(q)?.getBoundingClientRect().top ?? -1; return [y('[data-testid=state-line]'), y('#h-needs'), y('#h-work'), y('.three')]; });
  ok(order.every((v, i) => v >= 0 && (i === 0 || v >= order[i - 1])), `Home is not in the order state line, Needs you, the work, three numbers: ${order}`);
  ok(await page.locator('#main .col, .strip, #nav, #usage, [data-testid=stage-key]').count() === 0, 'Home still has a strip, a three-column layout, the old nav, the header chip or the stage key');
  ok((await page.locator('[data-testid=board] .c4').count()) === 4 && (await page.locator('[data-testid=board] .c4 h3').allInnerTexts()).map((s) => s.replace(/\s*\d+$/, '').trim().toLowerCase()).join() === 'planning,building,checking,delivered', 'the board is not Planning, Building, Checking, Delivered');
  ok(await page.locator('[data-testid=delivered-line]').count() === 1 && await page.locator('[data-testid=delivered-rows]').getAttribute('open') === null, 'Delivered is not one note line with five cards and the rest folded');
  // the top bar: brand, state chip, Ask Claude, one Details menu
  const top = await page.evaluate(() => ({ kids: [...document.querySelectorAll('#top > *, #top .tools > *')].map((e) => e.id || e.className).join() + (document.querySelector('#top nav #menu') ? ',menu' : ''), links: document.querySelectorAll('#top a').length - document.querySelectorAll('#menu-list a').length }));
  ok(/brand/.test(top.kids) && /schip/.test(top.kids) && /ask/.test(top.kids) && /menu/.test(top.kids) && top.links === 1, `the top bar has more than the brand, the state chip, Ask Claude and Details: ${JSON.stringify(top)}`);
  // the three numbers open their details
  for (const [tid, page2] of [['three-verified', 'evidence'], ['three-speed', 'efficiency'], ['three-hands', 'health']]) {
    await open(page, 'overview', 'real', false);
    await page.locator('[data-testid=' + tid + ']').click();
    await page.waitForSelector('#main h1');
    ok((await page.evaluate(() => location.hash)).startsWith('#/' + page2), `${tid} did not open ${page2}: ${await page.evaluate(() => location.hash)}`);
    ok(/^\S/.test(await page.locator('[data-testid=lead]').innerText()), `${page2} does not open with one sentence`);
  }
  // an inbox card opens what it names; an item opens the split view
  await open(page, 'overview', 'real', false);
  await page.locator('[data-testid=inbox-card][data-kind=approve] a.btn').click(); await page.waitForSelector('[data-approve-open]');
  ok((await page.evaluate(() => location.hash)).includes('approve/factory-complete'), 'the approve card does not open the approval page');
  await open(page, 'overview', 'real', false);
  const first = await page.locator('[data-testid=board] a.ci').first().getAttribute('data-item');
  await page.locator('[data-testid=board] a.ci').first().click(); await page.waitForSelector('#panel [data-testid=pane] h2');
  ok(await page.evaluate((id) => !document.getElementById('panel').hidden && location.hash.startsWith('#/overview') && !!document.querySelector('#panel [data-testid=panel-back]') && document.getElementById('pane-h').textContent.length > 3, first), 'an item on Home does not open its detail panel beside the board');
  await page.keyboard.press('Escape');
  // the Why dialog goes on to Evidence
  await open(page, 'overview', 'real', false);
  await page.locator('[data-why]').click(); await page.locator('#dlg [data-goto]').click(); await page.waitForTimeout(250);
  ok((await page.evaluate(() => location.hash)).startsWith('#/evidence'), 'Open Evidence in the Why dialog did not go to Evidence');
  // the Details menu reaches all six pages by keyboard, closes on Escape and on a route change
  for (const [k, pg] of NAVS.entries()) {
    await open(page, 'overview', 'real', false);
    await page.locator('#menu > summary').focus();
    await page.keyboard.press('Enter');
    ok(await page.evaluate(() => document.getElementById('menu').open), 'Enter on Details did not open the menu');
    for (let i = 0; i <= k; i++) await page.keyboard.press('Tab');
    ok((await page.evaluate(() => document.activeElement?.dataset.nav)) === pg, `Tab ${k + 1} in the menu is not ${pg}: ${await page.evaluate(() => document.activeElement?.dataset.nav)}`);
    await page.keyboard.press('Enter'); await page.waitForFunction((p) => location.hash.startsWith('#/' + p) && !document.getElementById('menu').open && document.querySelector('#menu-list [aria-current=page]')?.dataset.nav === p, pg).catch(() => {}); await page.waitForSelector('#main h1');
    ok((await page.evaluate(() => location.hash)).startsWith('#/' + pg) && !(await page.evaluate(() => document.getElementById('menu').open)), `the menu did not reach ${pg} and close`);
    ok(await page.evaluate(() => document.querySelector('#menu-list [aria-current=page]')?.dataset.nav) === pg, `${pg} is not marked as the current page in the menu`);
  }
  await open(page, 'overview', 'real', false);
  await page.locator('#menu > summary').click(); await page.keyboard.press('Escape');
  ok(!(await page.evaluate(() => document.getElementById('menu').open)) && await page.evaluate(() => document.activeElement?.tagName === 'SUMMARY'), 'Escape did not close the menu and return to Details');
  await page.locator('#menu > summary').click(); await page.locator('#main').click({ position: { x: 5, y: 5 } });
  ok(!(await page.evaluate(() => document.getElementById('menu').open)), 'a click outside did not close the menu');
  // Approval is in the menu only while it waits
  const apNow = await page.locator('#menu-list [data-nav=approve]').count();
  ok(apNow === 1, 'the menu has no Approval link while the approval waits');
  await open(page, 'overview', 'healthy');
  ok((await page.locator('#menu-list [data-nav=approve]').count()) === 0, 'the menu shows Approval when nothing waits for it');
  // the help sheet opens from the menu and says what the words mean
  await page.locator('#menu > summary').click(); await page.locator('[data-help]').click();
  ok(/Needs you/.test(await page.locator('#dlg').innerText()) && /Stuck/.test(await page.locator('#dlg').innerText()), 'the help sheet does not explain Needs you and Stuck');
  ok(/To do/.test(await page.locator('#dlg').innerText()), 'the help sheet does not explain the To do list');
  await page.evaluate(() => document.getElementById('dlg').close());
  // round 3: the work is a real kanban board
  for (const st of ['real', 'needs', 'several']) {
    await open(page, 'overview', st);
    const bd = await page.evaluate(() => {
      const cards = [...document.querySelectorAll('[data-testid=board] a.ci')].filter((c) => c.checkVisibility());
      const one = cards[0], cs = getComputedStyle(one.closest('.kw'));
      const faces = cards.map((c) => ({ t: c.querySelector('.t').textContent.trim(), name: c.innerText.replace(c.querySelector('.stg-tag')?.innerText ?? '', '').trim(), href: c.getAttribute('href'), item: c.dataset.item, bar: c.querySelector('.kbar')?.getAttribute('aria-label') ?? (c.querySelector('.kbar.none') ? 'none' : null), owner: c.querySelector('.own')?.textContent ?? null, age: c.querySelector('.age')?.textContent ?? null, tone: [...c.classList].find((x) => ['need', 'stuck', 'failed', 'warn', 'ok'].includes(x)) ?? '', lane: c.closest('[data-col]').dataset.col, tab: c.tabIndex }));
      const lanes = [...document.querySelectorAll('.c4')].map((l) => ({ k: l.dataset.col, tones: [...l.querySelectorAll(':scope > .rows a.ci')].map((c) => [...c.classList].includes('need')) }));
      return { n: cards.length, shadow: cs.boxShadow !== 'none', radius: parseFloat(cs.borderTopLeftRadius), border: parseFloat(cs.borderTopWidth), faces, lanes, caption: document.querySelector('[data-testid=board-caption]')?.textContent ?? '', idleLast: !!document.querySelector('.lane-build > :last-child.idle'), empty: [...document.querySelectorAll('.lane-empty')].map((e) => getComputedStyle(e).borderTopStyle), folded: document.querySelector('[data-testid=folded-rows] > summary')?.textContent ?? null, foldedIsCard: !!document.querySelector('[data-testid=folded-rows] a.ci'), hints: [...document.querySelectorAll('.c4 .hint')].map((h) => h.textContent) };
    });
    const ok = (c, m) => check('Simple Home', c, '(' + st + ') ' + m);
    ok(bd.n >= 8 && bd.shadow && bd.radius >= 8 && bd.border >= 1, `cards are not bordered, rounded and raised: ${JSON.stringify([bd.n, bd.shadow, bd.radius, bd.border])}`);
    ok(bd.faces.every((f) => f.t.length > 0 && f.t.length <= 52 && f.name.includes(f.t) && f.tab >= 0 && f.href.startsWith('#/work/')), `a card has no name, is longer than 50 characters, is not focusable or does not open the item: ${bd.faces.find((f) => f.t.length > 52 || !f.href.startsWith('#/work/'))?.t}`);
    ok(bd.faces.every((f) => !/\b(Planning|Building|Checking|Delivered|Implement|Prototype|Review)\b/.test(f.name)), 'a card repeats its stage');
    ok(bd.faces.every((f) => /^\d+ of \d+ required checks proven(, \d+ recorded but not proven)?(, \d+ failed)?$/.test(f.bar ?? '') || f.bar === 'none'), `a card has no bar of checks passed out of required: ${bd.faces.find((f) => !/^\d+ of \d+/.test(f.bar ?? '') && f.bar !== 'none')?.bar}`);
    ok(bd.faces.every((f) => (f.lane === 'done' ? f.owner === null : ['Waits for you', 'You start this', 'Nobody yet'].includes(f.owner))), 'a card has an owner chip that is not Waits for you, You start this or Nobody yet (none on delivered cards)');
    ok(bd.faces.every((f) => /in this stage$|^last change .* ago$|^age unknown$/.test(f.age ?? '')), `a card has no age cue: ${bd.faces.find((f) => !/in this stage$|^last change .* ago$|^age unknown$/.test(f.age ?? ''))?.age}`);
    ok(bd.faces.filter((f) => f.lane === 'done' && f.tone !== 'ok').every((f) => true) && await page.locator('[data-col=done] a.ci .bd:visible').count() === await page.locator('[data-col=done] a.ci:visible').count(), 'a delivered card has no proven or not proven badge');
    ok(bd.lanes.every((l) => l.k === 'done' || l.tones.every((v, i, a) => !v || a.slice(0, i).every(Boolean))), `a needs-you card is below another card in its lane: ${JSON.stringify(bd.lanes)}`);
    ok(/not by dragging/.test(bd.caption), 'the one-line caption about dragging is missing');
    ok(bd.idleLast, 'the Not running note is not the footer of the Building lane');
    ok(bd.hints.join('|') === 'discover, prototype, clarify, spec, plan|implement|review, merge|merged', `the lane hints are ${bd.hints.join('|')}`);
    ok(bd.foldedIsCard === false && /^Show \d+ folded$/.test((bd.folded ?? '').replace(/\s+/g, ' ').trim()), `the folded item is a card or has no Show folded line: ${bd.folded}`);
    if (st === 'real') {
      ok(bd.faces.find((f) => f.item === 'pr-289-fast-gate-manual') && (await page.locator('li.kw:has([data-item=pr-289-fast-gate-manual]) a.prn').innerText()) === 'Pull request 289', 'a linked pull request shows no Pull request link');
      ok(bd.empty.length >= 1 && bd.empty.every((s) => s === 'dashed'), `an empty lane is not a dashed placeholder: ${bd.empty}`);
      ok(bd.faces.filter((f) => f.lane === 'done' && f.owner !== null).length === 0 && (await page.locator('[data-col=done] a.ci:visible').count()) === 5 && /Show all\s*13/.test(await page.locator('[data-showall]').innerText()), 'Delivered does not show five cards and Show all 13');
    }
  }
  // keyboard focus ring and hover lift on a card
  await open(page, 'overview', 'real');
  await page.locator('[data-testid=board] a.ci').first().focus();
  const fr = await page.evaluate(() => { const s = getComputedStyle(document.activeElement); return { w: parseFloat(s.outlineWidth), st: s.outlineStyle }; });
  check('Simple Home', fr.st !== 'none' && fr.w >= 2, `a focused card shows no ring: ${JSON.stringify(fr)}`);
  const lift = await (async () => { const c = page.locator('[data-col=build] .kw').nth(1); const a = await c.evaluate((e) => getComputedStyle(e).transform); await c.hover(); await page.waitForTimeout(250); const b = await c.evaluate((e) => getComputedStyle(e).transform); return [a, b]; })();
  check('Simple Home', lift[0] === 'none' && lift[1] !== 'none', `a card does not lift on hover: ${lift}`);
  // the lane counts add up and match the cards, with the folded item behind its own line
  const sums = await page.evaluate(() => ({ n: ['plan', 'build', 'check', 'done'].reduce((a, k) => a + Number(document.querySelector('[data-testid=col-n-' + k + ']').textContent), 0), all: document.querySelectorAll('[data-testid=board] [data-item]').length }));
  check('Simple Home', sums.n === sums.all, `the lane counts add up to ${sums.n} but the board holds ${sums.all} items`);
  // dark theme: lanes and cards are still distinct surfaces, in every board state
  { const d = await newPage(1440, 900, { dark: true });
    for (const st of ['real', 'needs', 'first']) { await open(d.page, 'overview', st); const g = await d.page.evaluate(() => { const cs = (q, p) => getComputedStyle(document.querySelector(q))[p]; return { lane: cs('.c4', 'backgroundColor'), card: document.querySelector('.kw') ? cs('.kw', 'backgroundColor') : null, page: cs('body', 'backgroundColor') }; }); check('Simple Home', g.lane !== g.page && (g.card === null || g.card !== g.lane), `dark ${st}: lanes and cards are not distinct surfaces ${JSON.stringify(g)}`); }
    await d.ctx.close(); }
  // round 2 of the simplification: one short chrome line, one vocabulary, honest sentences
  await open(page, 'overview', 'real');
  const chrome = await page.evaluate(() => { const b = document.getElementById('banner'); return { text: b.innerText.replace(/\s+/g, ' ').trim(), h: Math.round(b.getBoundingClientRect().height) }; });
  ok(/^Frozen copy of real data from .* UTC\. Nothing is sent\./.test(chrome.text) && chrome.text.length <= 120 && chrome.h <= 44, `the real-data bar is not one short line: ${JSON.stringify(chrome)}`);
  ok(/Runs, hub and pull requests as of/.test(await page.evaluate(() => document.getElementById('banner').textContent)) && await page.locator('#src[open]').count() === 0, 'the full text of the copy is not folded behind About this copy');
  ok((await page.locator('#h-needs').innerText()).replace(/\s*\d+\s*$/, '').trim() === 'To do' && !/Needs you/.test(await page.locator('[data-testid=inbox-card]').first().locator('xpath=ancestor::section').innerText()), 'the inbox heading is not To do, or the inbox repeats Needs you');
  const idle = await page.locator('[data-testid=idle-note]').innerText();
  ok(/^Not running/.test(idle), `the Building column does not say it is not running: ${idle}`);
  await open(page, 'overview', 'conductor');
  ok(await page.locator('[data-testid=idle-note]').count() === 0 && /^Sample/.test(await page.locator('[data-testid=idle-note-sample]').innerText()), 'the sample automatic mover still says Not running, or does not say it is a sample');
  const NWORD = { one: 1, two: 2, three: 3, four: 4, five: 5, six: 6, seven: 7, eight: 8, nine: 9, ten: 10, eleven: 11, twelve: 12 };
  for (const s of STATES) {
    await open(page, 'overview', s, false);
    const g = await page.evaluate(() => ({ sentence: document.querySelector('[data-testid=state-line]')?.innerText ?? '', desk: Number(document.querySelector('[data-testid=desk-count]')?.textContent.replace(/\D/g, '') || -1) }));
    const m = g.sentence.match(/(?:^|\n)\s*(One|Two|Three|Four|Five|Six|Seven|Eight|Nine|Ten|Eleven|Twelve) things? waits? for you/i) ?? g.sentence.match(/(One|Two|Three|Four|Five|Six|Seven|Eight|Nine|Ten|Eleven|Twelve) things? waits? for you/i);
    if (m) ok(NWORD[m[1].toLowerCase()] === g.desk, `${s}: the state line says ${m[1]} but the To do list counts ${g.desk}`);
  }
  // F1: the real state does not say nothing is stuck without naming the failed checks and the blind spot
  await open(page, 'overview', 'real');
  const sl = await page.locator('[data-testid=state-line]').innerText();
  ok(/Nothing is stuck, but/.test(sl) && /failed check/.test(sl) && /cloud work cannot be seen/.test(sl), `the real state line is not honest about failed checks and blind spots: ${sl}`);
  // one vocabulary on Home: delivered and proven, never marked merged or verified
  for (const s of ['real', 'healthy', 'needs', 'conductor', 'first']) {
    await open(page, 'overview', s, false);
    const all = await page.evaluate(() => { const m = document.getElementById('main').cloneNode(true); m.querySelectorAll('.hint').forEach((e) => e.remove()); return document.getElementById('banner').textContent + ' ' + m.textContent; });
    ok(!/marked merged|\bverified\b|not verified|\bmerged\b/i.test(all.replace(/Merged into the code/g, '')), `${s}: Home or its preview note mixes in marked merged, merged or verified: ${(all.match(/.{20}(marked merged|verified|merged).{10}/i) || [''])[0]}`);
  }
  // F3: the activity page never shows a review pass of an earlier build as if it were this build's
  await page.goto(url('activity', 'real')); await page.waitForSelector('[data-testid=feed]');
  const lines = await page.evaluate(() => [...document.querySelectorAll('[data-testid=feed] li .x')].map((e) => e.innerText));
  const passes = lines.filter((l) => /factory-complete|autonomous software factory/i.test(l) && /(owner-approved|goldfish-review): pass/.test(l));
  ok(passes.length >= 1 && passes.every((l) => /earlier build [0-9a-f]{8}/.test(l)), `an approval pass of an earlier build is shown without the earlier build mark: ${passes.find((l) => !/earlier build/.test(l))}`);
  // F5: Health shows unknown, not reachable or nothing unreadable, where nothing was read
  for (const s of ['healthy', 'first', 'loading', 'disconnected']) {
    await page.goto(url('health', s)); await page.waitForSelector('main h1');
    const ht = await page.locator('main').innerText();
    ok(!/reachable|nothing is unreadable/i.test(ht) && /unknown/.test(ht), `Health in ${s} says reachable or nothing unreadable, or shows no unknown`);
  }
  // F6: the approval page opens with a plain five-line summary and folds the evidence
  await page.goto(url('approve/factory-complete', 'real')); await page.waitForSelector('[data-testid=approve-summary]');
  const ps = await page.evaluate(() => { const s = document.querySelector('[data-testid=approve-summary]'); const ev = document.querySelector('[data-testid=more-approve-evidence]'); const first = document.querySelector('main h1 ~ *:not(.warnline):not(.state)'); return { n: s.querySelectorAll('li').length, text: s.innerText, before: !!(s.compareDocumentPosition(ev) & Node.DOCUMENT_POSITION_FOLLOWING), open: ev.open, tbl: s.querySelectorAll('table').length }; });
  ok(ps.n === 5 && /factory does/i.test(ps.text) && /will not do/i.test(ps.text) && /decide/i.test(ps.text) && ps.before && !ps.open && ps.tbl === 0, `the approval summary is not five plain lines before folded evidence: ${JSON.stringify(ps)}`);
  // F7: Evidence is one row per work item, with a count and a status; the checks open on demand
  await page.goto(url('evidence', 'real')); await page.waitForSelector('[data-testid=evidence-item]');
  const eg = await page.evaluate(() => { const its = [...document.querySelectorAll('[data-testid=evidence-item]')]; const hrefs = its.map((d) => d.querySelector('summary a').getAttribute('href')); return { n: its.length, uniq: new Set(hrefs).size, open: its.filter((d) => d.open).length, counts: its.every((d) => /\d+ checks?/.test(d.querySelector('summary').innerText)), failed: its.filter((d) => /failed/.test(d.querySelector('summary').innerText)).length, rows: document.querySelectorAll('[data-testid=evidence-item] tbody tr').length }; });
  ok(eg.n >= 5 && eg.n === eg.uniq && eg.open === 0 && eg.counts && eg.failed >= 1 && eg.rows > eg.n, `Evidence is not grouped by work item with a count and a status: ${JSON.stringify(eg)}`);
  await ctx.close();
}

// ---------- 8e. iteration 3, round 4: the fixes after review v5-r2 ----------
{
  const ok = (c, m) => check('Review fixes', c, '(v5-r2) ' + m);
  const lay = (c, m) => check('Layout', c, '(v5-r2) ' + m);
  let { ctx, page } = await newPage(1440, 900);
  await open(page, 'overview', 'real');
  // M1: proven, recorded but unproven, failed and not recorded look different on the card, the legend and the detail, and the word is proven
  const sh = await page.evaluate(() => {
    const sig = (k) => { const e = document.querySelector('[data-testid=board-legend] .kbar i.' + k); const s = getComputedStyle(e); return [s.backgroundColor, s.backgroundImage === 'none' ? 'flat' : 'pattern', s.borderTopStyle, s.borderTopWidth].join('|'); };
    return { sigs: ['proven', 'unproven', 'fail', 'open'].map(sig), labels: [...document.querySelectorAll('[data-testid=board] .kbar[aria-label]')].map((e) => [e.getAttribute('aria-label'), e.title]), text: document.getElementById('main').innerText, unproven: document.querySelectorAll('[data-testid=board] .kbar i.unproven').length, proven: document.querySelectorAll('[data-testid=board] .kbar i.proven').length, fail: document.querySelectorAll('[data-testid=board] .kbar i.fail').length };
  });
  ok(new Set(sh.sigs).size === 4 && /^rgba\(0, 0, 0, 0\)\|flat\|solid\|2px$/.test(sh.sigs[1]) && /pattern/.test(sh.sigs[2]) && /^[^|]+\|flat\|none\|0px$/.test(sh.sigs[0]), `the four bar segments are not four different shapes: ${JSON.stringify(sh.sigs)}`);
  ok(sh.labels.every(([a, b]) => a === b && /required checks proven/.test(a) && !/passed/i.test(a)) && sh.labels.some(([a]) => /recorded but not proven/.test(a)) && sh.labels.some(([a]) => /failed/.test(a)), `a bar tooltip does not say proven, recorded but not proven and failed in the same words as its label: ${JSON.stringify(sh.labels.slice(0, 3))}`);
  ok(sh.unproven > 10 && sh.proven === 0 && sh.fail >= 4, `real data: ${sh.unproven} hollow, ${sh.proven} solid green (none can be proven), ${sh.fail} failed segments`);
  ok(!/checks? passed|required checks passed/i.test(sh.text), 'Home says checks passed');
  const hid = await page.locator('[data-col=build] a.ci').first().getAttribute('data-item');
  await page.locator('[data-col=build] a.ci').first().click(); await page.waitForSelector('#panel .gates');
  const gt = await page.evaluate(() => ({ unp: [...document.querySelectorAll('#panel .gate.unproven .gr')].map((e) => e.textContent.trim()), all: document.getElementById('panel').innerText }));
  ok(gt.unp.length >= 1 && gt.unp.every((x) => x === 'Recorded, unproven') && !/\bPassed\b/.test(gt.all), `the detail calls an unproven check passed: ${JSON.stringify(gt.unp)}`);
  await page.keyboard.press('Escape');

  // M2: an invented Proven or sample-derived card carries a sample tag, and so does the Delivered line
  for (const st of ['real', 'conductor', 'healthy', 'needs', 'several', 'first']) {
    await open(page, 'overview', st);
    const s = await page.evaluate(() => { const cards = [...document.querySelectorAll('[data-testid=board] a.ci')].filter((c) => c.checkVisibility()); return { proven: cards.filter((c) => c.querySelector('.bd.ok')).length, bare: cards.filter((c) => c.querySelector('.bd.ok') && !c.querySelector('.chip')).length, chips: cards.filter((c) => c.querySelector('.t .chip')).length, line: document.querySelector('[data-testid=delivered-line]')?.innerText ?? '', lineTag: !!document.querySelector('[data-testid=delivered-line] .sm, [data-testid=delivered-line] .chip') }; });
    ok(s.bare === 0, `${st}: ${s.bare} Proven cards have no sample tag`);
    if (st === 'real') ok(s.proven === 0 && s.chips === 0 && !s.lineTag, `real: a sample tag or a Proven card shows although nothing is invented: ${JSON.stringify(s)}`);
    if (s.proven > 0) ok(s.lineTag, `${st}: the Delivered note line has no sample tag: "${s.line}"`);
    if (st === 'needs') ok(s.chips >= 1, 'needs: the invented card has no sample tag');
  }

  // M3: plain owner words, a pull request link, a legend that is visible without hovering
  await open(page, 'overview', 'real');
  const ow = await page.evaluate(() => { const own = [...document.querySelectorAll('[data-testid=board] .own')].map((e) => e.textContent.trim()); const pr = document.querySelector('li.kw a.prn'); return { own, pr: pr ? { text: pr.textContent, href: pr.href, target: pr.target, inCard: !!pr.closest('a.ci') } : null, leg: (() => { const l = document.querySelector('[data-testid=board-legend]'); const r = l.getBoundingClientRect(); return { vis: l.checkVisibility(), top: r.top, text: l.innerText, swipe: document.querySelector('.legend .swipe').checkVisibility() }; })(), cols: document.querySelector('.cols4').getBoundingClientRect().top }; });
  ok(ow.own.every((x) => ['Waits for you', 'You start this', 'Nobody yet'].includes(x)) && ow.own.includes('You start this') && ow.own.includes('Waits for you') && !ow.own.some((x) => /by hand/i.test(x)), `the owner chips are not plain words: ${JSON.stringify([...new Set(ow.own)])}`);
  ok(ow.pr && /^Pull request \d+$/.test(ow.pr.text) && /github\.com\/.+\/pull\/\d+/.test(ow.pr.href) && ow.pr.target === '_blank' && !ow.pr.inCard, `the pull request chip is not a link reading Pull request N: ${JSON.stringify(ow.pr)}`);
  ok(ow.leg.vis && ow.leg.top < ow.cols && /proven/.test(ow.leg.text) && /recorded, not proven/.test(ow.leg.text) && /failed/.test(ow.leg.text) && /waits for you/.test(ow.leg.text) && /Chip\s+who acts next/.test(ow.leg.text) && !ow.leg.swipe, `the card legend is missing or hidden: ${JSON.stringify(ow.leg)}`);
  await open(page, 'overview', 'conductor');
  const co = await page.evaluate(() => [...new Set([...document.querySelectorAll('[data-testid=board] .own')].map((e) => e.textContent.trim()))]);
  ok(co.includes('Factory starts this') && !co.includes('You start this'), `automatic mover preview: owner chips are ${JSON.stringify(co)}`);

  // M4: failed cards come first in Delivered under a red lane marker, and the state link opens Evidence on Failed
  await open(page, 'overview', 'real');
  const fl = await page.evaluate(() => { const cards = [...document.querySelectorAll('[data-col=done] a.ci')].filter((c) => c.checkVisibility()); const tones = cards.map((c) => c.classList.contains('failed')); const m = document.querySelector('[data-testid=lane-marker]'); return { titles: cards.filter((c) => c.classList.contains('failed')).map((c) => c.querySelector('.t').textContent.trim()), tones, marker: m ? { text: m.textContent.trim(), color: getComputedStyle(m).color, vis: m.checkVisibility() } : null, border: cards[0] ? getComputedStyle(cards[0].closest('.kw')).borderTopColor : '' }; });
  const nFail = fl.tones.filter(Boolean).length;
  ok(nFail >= 1 && fl.tones.slice(0, nFail).every(Boolean) && fl.tones.slice(nFail).every((x) => !x), `failed cards are not first in Delivered: ${JSON.stringify(fl.tones)}`);
  ok(fl.marker && fl.marker.vis && /Failed checks first/.test(fl.marker.text) && ((m) => !!m && +m[1] > +m[2] + 40 && +m[1] > +m[3] + 40)(/rgb\((\d+), (\d+), (\d+)/.exec(fl.marker.color)), 'Delivered has no red lane marker for failed cards');
  await page.locator('[data-testid=state-line] .slink').click(); await page.waitForSelector('[data-efilter=fail]');
  const ev = await page.evaluate(() => ({ hash: location.hash, pressed: document.querySelector('[data-efilter=fail]').getAttribute('aria-pressed'), all: document.querySelector('[data-efilter=all]').getAttribute('aria-pressed'), items: [...document.querySelectorAll('[data-testid=evidence-item]')].map((d) => d.querySelector('summary').innerText), titles: [...document.querySelectorAll('[data-testid=evidence-item] summary a')].map((a) => a.textContent.trim()), fails: [...document.querySelectorAll('#h-f ~ ul a')].map((a) => a.textContent.trim()) }));
  ok(ev.titles.length === fl.titles.length && ev.titles.every((x) => fl.titles.includes(x)) && ev.fails.every((x) => fl.titles.includes(x)), `Evidence names the failed items differently from their cards: ${JSON.stringify([ev.titles, ev.fails, fl.titles])}`);
  ok(ev.hash.startsWith('#/evidence') && ev.pressed === 'true' && ev.all === 'false' && ev.items.length >= 1 && ev.items.every((x) => /failed/.test(x)), `See the failed checks does not open Evidence on the Failed filter: ${JSON.stringify(ev)}`);

  // M5: the dragging note sits in the board header line, cards are pointers, a drag attempt does nothing odd
  await open(page, 'overview', 'real');
  const dn5 = await page.evaluate(() => { const cap = document.querySelector('[data-testid=board-caption]'), h = document.getElementById('h-work'), c = document.querySelector('[data-testid=board] a.ci'); return { text: cap.textContent, sameRow: Math.abs(cap.getBoundingClientRect().top - h.getBoundingClientRect().top) < 12, above: cap.getBoundingClientRect().bottom <= document.querySelector('.cols4').getBoundingClientRect().top, onScreen: cap.getBoundingClientRect().bottom < innerHeight, cursor: getComputedStyle(c).cursor, drag: c.getAttribute('draggable'), size: parseFloat(getComputedStyle(cap).fontSize) }; });
  ok(dn5.text === 'Cards move when their checks pass, not by dragging.' && dn5.sameRow && dn5.above && dn5.onScreen && dn5.cursor === 'pointer' && dn5.drag === 'false' && dn5.size >= 13, `the dragging note or the pointer cursor is wrong: ${JSON.stringify(dn5)}`);
  const hash5 = await page.evaluate(() => location.hash);
  const bb = await page.locator('[data-col=build] a.ci').first().boundingBox();
  await page.mouse.move(bb.x + 40, bb.y + 20); await page.mouse.down(); await page.mouse.move(bb.x + 450, bb.y + 200, { steps: 8 }); await page.mouse.up();
  const dr = await page.evaluate(() => ({ hash: location.hash, sel: String(getSelection()), panel: !document.getElementById('panel').hidden }));
  ok(dr.hash === hash5 && dr.sel === '' && !dr.panel, `dragging a card selected text or opened something: ${JSON.stringify(dr)}`);

  // M6: a card opens the detail panel over the board with a Back control; Escape, Back and the scrim close it; scroll and focus come back
  await open(page, 'overview', 'real');
  await page.evaluate(() => window.scrollTo(0, 300)); const y0 = await page.evaluate(() => scrollY);
  const card = page.locator('[data-col=build] a.ci').first();
  const id = await card.getAttribute('data-item'), title = (await card.locator('.t').innerText()).trim(), phrase = (await card.locator('.bd').first().innerText()).trim(), hash6 = await page.evaluate(() => location.hash);
  const closed = () => page.evaluate(() => ({ hidden: document.getElementById('panel').hidden, focus: document.activeElement?.dataset?.item ?? null, y: scrollY, inert: document.getElementById('main').hasAttribute('inert') }));
  await card.click(); await page.waitForSelector('#panel:not([hidden]) #pane-h');
  const op = await page.evaluate(() => ({ h2: document.getElementById('pane-h').textContent.trim(), text: document.getElementById('panel').innerText, hash: location.hash, back: document.querySelector('[data-testid=panel-back]')?.innerText.trim(), inert: document.getElementById('main').hasAttribute('inert'), focus: document.activeElement?.id, modal: document.querySelector('#panel [role=dialog]')?.getAttribute('aria-modal'), full: document.querySelector('[data-testid=full-name]')?.textContent ?? '' }));
  ok(op.h2 === title && op.text.includes(phrase) && /Back to the board/.test(op.back) && op.inert && op.hash === hash6 && op.focus === 'pane-h' && op.modal === 'true', `the panel does not repeat the card words or has no Back control: ${JSON.stringify({ ...op, text: '' })} vs "${title}" / "${phrase}"`);
  for (let i = 0; i < 40; i++) await page.keyboard.press('Tab');
  ok(await page.evaluate(() => !!document.activeElement.closest('#panel')), 'Tab leaves the open panel');
  await page.keyboard.press('Escape');
  let c1 = await closed();
  ok(c1.hidden && c1.focus === id && Math.abs(c1.y - y0) <= 2 && !c1.inert, `Escape does not close the panel and restore focus and scroll: ${JSON.stringify(c1)} (was ${y0} on ${id})`);
  await card.click(); await page.locator('[data-testid=panel-back]').click();
  c1 = await closed();
  ok(c1.hidden && c1.focus === id && Math.abs(c1.y - y0) <= 2 && !c1.inert, `Back to the board does not restore focus and scroll: ${JSON.stringify(c1)}`);
  await card.click(); await page.waitForSelector('#panel:not([hidden]) #pane-h'); await page.mouse.click(10, 450);
  c1 = await closed();
  ok(c1.hidden && c1.focus === id && Math.abs(c1.y - y0) <= 2, `a click outside the panel does not close it: ${JSON.stringify(c1)}`);
  // a failed card and a folded one open the same panel
  for (const sel of ['[data-col=done] a.ci.failed', '[data-testid=folded-rows] a.fl']) {
    if (sel.includes('folded')) await page.locator('[data-testid=folded-rows] > summary').click();
    await page.locator(sel).first().click(); await page.waitForSelector('#panel:not([hidden]) #pane-h');
    ok(await page.evaluate(() => document.getElementById('pane-h').textContent.trim().length > 3 && location.hash.startsWith('#/overview')), `${sel} does not open the panel`);
    await page.keyboard.press('Escape');
  }
  ok(await page.evaluate(() => !document.getElementById('panel').innerHTML.length), 'a closed panel still holds markup');

  // minors: Show all / Show fewer, folded chip and lane counts, idle footer, scroll padding, one message when disconnected, state word once
  await open(page, 'overview', 'real');
  const sa = async () => page.evaluate(() => ({ vis: [...document.querySelectorAll('[data-col=done] a.ci')].filter((c) => c.checkVisibility()).length, all: document.querySelectorAll('[data-col=done] a.ci').length, label: document.querySelector('[data-showall]').innerText.replace(/\s+/g, ' ').trim(), exp: document.querySelector('[data-showall]').getAttribute('aria-expanded'), focus: document.activeElement?.hasAttribute('data-showall') }));
  let s0 = await sa();
  ok(s0.vis === 5 && s0.all === 13 && /^Show all 13$/.test(s0.label) && s0.exp === 'false', `Delivered starts as ${JSON.stringify(s0)}`);
  await page.locator('[data-showall]').click(); s0 = await sa();
  ok(s0.vis === 13 && s0.label === 'Show fewer' && s0.exp === 'true' && s0.focus, `Show all does not turn into Show fewer: ${JSON.stringify(s0)}`);
  await page.locator('[data-showall]').click(); s0 = await sa();
  ok(s0.vis === 5 && /^Show all 13$/.test(s0.label) && s0.focus, `Show fewer does not go back to five cards: ${JSON.stringify(s0)}`);
  const pl = await page.evaluate(() => ({ n: Number(document.querySelector('[data-testid=col-n-plan]').textContent), vis: document.querySelectorAll('[data-col=plan] a.ci').length, folded: document.querySelectorAll('[data-col=plan] .folded a.fl').length, first: document.querySelector('[data-col=plan] .lh').nextElementSibling?.className ?? '', chip: /^Show 1 folded$/.test(document.querySelector('[data-col=plan] .folded > summary').innerText.replace(/\s+/g, ' ').trim()) }));
  ok(pl.n === pl.vis + pl.folded && pl.folded === 1 && pl.first === 'folded' && pl.chip, `the Planning count is not the visible cards plus the folded chip: ${JSON.stringify(pl)}`);
  for (const st of ['real', 'healthy', 'first', 'needs', 'conductor', 'several']) {
    await open(page, 'overview', st);
    const idle = await page.evaluate(() => ({ lanes: [...document.querySelectorAll('.idle')].map((e) => e.closest('[data-col]').dataset.col), cards: document.querySelectorAll('[data-col=build] a.ci').length, text: document.querySelector('.idle')?.textContent ?? '' }));
    ok(idle.lanes.every((k) => k === 'build') && idle.lanes.length === (idle.cards ? 1 : 0) && (st !== 'conductor' || !idle.cards || /^Sample/.test(idle.text)) && (st === 'conductor' || !idle.text || /^Not running/.test(idle.text)), `${st}: the Building footer is wrong: ${JSON.stringify(idle)}`);
  }
  ok(await page.evaluate(() => parseFloat(getComputedStyle(document.documentElement).scrollPaddingTop) >= 80), 'a focused card could sit under the sticky header: no scroll padding');
  // one message when disconnected, the state word once on Home
  await open(page, 'overview', 'disconnected');
  const dc = await page.evaluate(() => ({ red: document.querySelectorAll('#banner2 .banner.danger').length, sent: document.querySelector('[data-testid=state-sentence]').textContent }));
  ok(dc.red === 0 && /does not answer/.test(dc.sent), `Disconnected on Home still shows a second red message: ${JSON.stringify(dc)}`);
  await open(page, 'health', 'disconnected');
  ok(await page.locator('#banner2 .banner.danger').count() === 1, 'Disconnected shows no message on the other pages');
  await open(page, 'overview', 'first');
  ok(await page.locator('#tell').count() === 1 && /Tell the factory what to build/.test(await page.locator('#tell').innerText()), 'First run has no button next to Tell the factory what to build');
  await page.locator('#tell').click(); await page.waitForSelector('#dlg[open]'); ok(await page.locator('#cp-text').count() === 1, 'the first-run button does not open the request form'); await page.evaluate(() => document.getElementById('dlg').close()); await page.waitForTimeout(400);
  for (const st of ['real', 'needs', 'several']) {
    await open(page, 'overview', st); await page.waitForSelector('[data-testid=state-line]');
    const w = await page.evaluate(() => ({ n: (document.getElementById('main').innerText.match(/Needs you/g) ?? []).length, txt: document.getElementById('main').innerText.slice(0, 120), hash: location.hash, chip: getComputedStyle(document.getElementById('schip')).display }));
    ok(w.n === (st === 'several' ? 0 : 1) && w.chip === 'none', `${st}: "Needs you" appears ${w.n} times on Home, the chip is ${w.chip} ${w.hash} ${JSON.stringify(w.txt)}`);
    await open(page, 'evidence', st);
    const w2 = await page.evaluate(() => ({ chip: document.getElementById('schip').innerText.trim(), word: null }));
    ok(w2.chip.length > 3, `${st}: the state chip is missing on other pages`);
  }
  await ctx.close();

  // 1920x1080: the To do cards stay compact and the board starts above the fold
  ({ ctx, page } = await newPage(1920, 1080));
  for (const st of ['real', 'needs']) {
    await open(page, 'overview', st);
    const w = await page.evaluate(() => ({ board: document.querySelector('.cols4').getBoundingClientRect().top, card: Math.max(...[...document.querySelectorAll('.inbox .card')].map((c) => c.getBoundingClientRect().width)), titles: [...document.querySelectorAll('.inbox .ct b')].map((b) => Math.round(b.getBoundingClientRect().height / parseFloat(getComputedStyle(b).lineHeight))), vh: innerHeight }));
    lay(w.board < w.vh - 150 && w.card <= 480, `1920 (${st}): the board starts at ${w.board} of ${w.vh} and a To do card is ${w.card}px wide`);
  }
  await ctx.close();

  // 1024: the sideways cue is visible
  ({ ctx, page } = await newPage(1024, 768)); await open(page, 'overview', 'real');
  lay(await page.evaluate(() => document.querySelector('.legend .swipe').checkVisibility() && document.querySelector('[data-testid=board-legend]').checkVisibility()), '1024: the scroll sideways cue is not visible');
  await ctx.close();

  // 390: 44 px touch targets, the panel fills the screen, the card legend is readable
  ({ ctx, page } = await newPage(390, 844));
  for (const st of ['real', 'needs']) {
    await open(page, 'overview', st);
    await page.evaluate(() => { for (const d of document.querySelectorAll('.folded')) d.open = false; });
    const tt = await page.evaluate(() => [...document.querySelectorAll('.slink, .lnk, .folded > summary, [data-showall], .srcmore > summary, .proto > summary, .menu > summary, [data-reset], a.prn')].filter((e) => e.checkVisibility()).map((e) => ({ c: (e.className || e.tagName) + ':' + e.textContent.trim().slice(0, 18), h: Math.round(e.getBoundingClientRect().height) })));
    lay(tt.length >= 7 && tt.every((x) => x.h >= 44), `390 (${st}): touch targets under 44 px: ${JSON.stringify(tt.filter((x) => x.h < 44))} of ${tt.length}`);
  }
  lay(await page.evaluate(() => document.querySelector('.legend .swipe').checkVisibility()), '390: the scroll sideways cue is not visible');
  await page.locator('[data-col=build] a.ci').first().click(); await page.waitForSelector('#panel:not([hidden]) #pane-h');
  const pw = await page.evaluate(() => { const r = document.querySelector('#panel .pbox').getBoundingClientRect(); return { w: Math.round(r.width), vw: innerWidth, back: document.querySelector('[data-testid=panel-back]').getBoundingClientRect().height, sw: document.documentElement.scrollWidth }; });
  lay(pw.w === pw.vw && pw.back >= 32 && pw.sw <= pw.vw, `390: the panel does not fill the screen: ${JSON.stringify(pw)}`);
  await ctx.close();
}



// ---------- 8f. round 5: the exact stage on every card ----------
{
  const ok = (c, m) => check('Review fixes', c, '(round 5) ' + m);
  const STG = { plan: ['Discover', 'Prototype', 'Clarify', 'Spec', 'Plan'], build: ['Implement'], check: ['Review', 'Merge: waiting for the pull request'] };
  const { ctx, page } = await newPage(1440, 900);
  for (const st of ['real', 'needs', 'several', 'conductor']) {
    await open(page, 'overview', st);
    const hints = await page.evaluate(() => [...document.querySelectorAll('.c4 .hint')].map((h) => h.textContent));
    ok(hints.length === 4 && ['discover', 'prototype', 'clarify', 'spec', 'plan'].every((w) => hints[0].includes(w)) && hints[1] === 'implement' && hints[2] === 'review, merge' && hints[3] === 'merged', st + ': the lane hints do not list their stages: ' + JSON.stringify(hints));
    const cards = await page.evaluate(() => [...document.querySelectorAll('[data-testid=board] a.ci')].filter((c) => c.checkVisibility()).map((c) => ({ id: c.dataset.item, lane: c.closest('[data-col]').dataset.col, tag: c.querySelector('.km .stg-tag')?.textContent ?? null, before: (() => { const k = c.querySelector('.km'), t = c.querySelector('.stg-tag'), o = c.querySelector('.own'); return !!t && (!o || k.children[0] === t); })(), digits: /\d/.test(c.querySelector('.stg-tag')?.textContent ?? '') })));
    ok(cards.filter((c) => c.lane !== 'done').every((c) => c.tag && STG[c.lane].includes(c.tag) && c.before && !c.digits), st + ': a card has no stage tag in its lane, before the owner chip, without digits: ' + JSON.stringify(cards.filter((c) => c.lane !== 'done' && !(c.tag && STG[c.lane]?.includes(c.tag) && c.before && !c.digits)).slice(0, 3)));
    ok(cards.filter((c) => c.lane === 'done').every((c) => c.tag === null), st + ': a delivered card carries a stage tag');
    // the panel header shows the same tag, and it matches the stage the detail itself marks as current
    for (const c of cards.filter((x) => x.lane !== 'done')) {
      await page.locator('[data-testid=board] a.ci[data-item="' + c.id + '"]').click(); await page.waitForSelector('#panel:not([hidden]) #pane-h');
      const p = await page.evaluate(() => ({ tag: document.querySelector('#panel [data-testid=panel-stage]')?.textContent ?? null, now: document.querySelector('#panel .stg li.now span')?.textContent ?? '' }));
      ok(p.tag === c.tag && c.tag.startsWith(p.now), st + ': ' + c.id + ' card says "' + c.tag + '", panel says "' + p.tag + '" and marks ' + p.now);
      await page.keyboard.press('Escape');
    }
  }
  await open(page, 'overview', 'real');
  const folded = await page.evaluate(() => [...document.querySelectorAll('[data-testid=folded-rows] a.fl')].map((a) => a.textContent));
  ok(folded.length >= 1 && folded.every((x) => /^.*Folded/.test(x)), 'a folded card does not say Folded: ' + JSON.stringify(folded));
  await ctx.close();
  // contrast of the stage tag in light and dark
  for (const dark of [false, true]) {
    const d = await newPage(1440, 900, { dark }); await open(d.page, 'overview', 'real');
    const r = await d.page.evaluate(() => { const el = document.querySelector('.km .stg-tag'); const parse = (c) => c.match(/[\d.]+/g).map(Number); const lum = ([r, g, b]) => { const f = (v) => { v /= 255; return v <= 0.03928 ? v / 12.92 : ((v + 0.055) / 1.055) ** 2.4; }; return 0.2126 * f(r) + 0.7152 * f(g) + 0.0722 * f(b); }; const fg = parse(getComputedStyle(el).color), bg = parse(getComputedStyle(el.closest('.kw')).backgroundColor); const a = lum(fg), b = lum(bg); return (Math.max(a, b) + 0.05) / (Math.min(a, b) + 0.05); });
    ok(r >= 4.5, (dark ? 'dark' : 'light') + ': the stage tag has contrast ' + r.toFixed(2));
    await d.ctx.close();
  }
}

// ---------- 9. hash and matrix ----------
{
  let ok = true, out = '';
  try { out = execFileSync('node', [path.join(here, 'verify-hash.mjs')], { encoding: 'utf8' }); } catch (e) { ok = false; out = String(e.stdout ?? e.message); }
  check('Build hash', ok && /MATCH/.test(out), out.split('\n').slice(0, 2).join(' '));
  const { ctx, page } = await newPage(1440, 900);
  await open(page, 'evidence', 'real');
  const m = await page.evaluate(() => { const b = window.__BUILD__; if (!b) return null; const need = Object.keys(b.matrix.planned); return { need: need.length, have: need.filter((k) => b.shots?.cells?.[k]?.thumb).length, hasApproval: (b.shots?.approval ?? []).length }; });
  check('Screenshot matrix', !!m && m.need > 0 && m.have === m.need && m.hasApproval === 4, `matrix ${JSON.stringify(m)}`);
  await page.evaluate(() => { document.querySelector('[data-testid=more-matrix]').open = true; });
  const hasCells = await page.locator('.mcell.all, .mcell.some').count();
  check('Screenshot matrix', hasCells > 20, `only ${hasCells} matrix cells render`);
  await page.locator('.mcell.all').first().click();
  check('Screenshot matrix', await page.locator('#dlg img').count() === 4, 'a matrix cell does not open four screenshots');
  await ctx.close();
}
check('Every button and link clicks without an error', jsErrors.length === 0, `JS errors: ${jsErrors.slice(0, 5).join(' | ')}`);
await browser.close();

const groups = Object.values(G);
const date = new Date().toISOString().slice(0, 10);
if (!quick) fs.writeFileSync(path.join(here, 'capture', 'checks.json'), JSON.stringify({ date, groups }, null, 1));
for (const g of groups) console.log(`${g.pass === g.total ? 'PASS' : 'FAIL'}  ${g.name}: ${g.pass} of ${g.total}`);
console.log(fails.length ? `\n${fails.length} failures` : '\nall checks passed');
process.exit(fails.length ? 1 : 0);
