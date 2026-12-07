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
const STATES = ['real', 'healthy', 'needs', 'gate', 'limit', 'hub', 'source', 'dog', 'answer', 'merged', 'advisory', 'cloud', 'several', 'first', 'loading', 'disconnected', 'recovery', 'conductor'];
const ROUTES = ['overview', 'work/blackbox-wizard-popup', 'decisions', 'jobs', 'evidence', 'health', 'efficiency', 'activity', 'approve/factory-complete'];
const NAVS = ['overview', 'work', 'decisions', 'jobs', 'evidence', 'health', 'efficiency', 'activity'];

const G = {};
const fails = [];
const group = (name, note) => (G[name] ??= { name, pass: 0, total: 0, note });
const check = (g, ok, msg) => { const x = G[g]; x.total++; if (ok) x.pass++; else { fails.push(`[${g}] ${msg}`); if (fails.length < 60) console.log('FAIL', g, msg); } };
group('No horizontal overflow', 'every page at 1920, 1440, 1024 and 390 wide; every preview state at 1024 and 390');
group('Every button and link clicks without an error', 'every route in every preview state at 1440 wide, plus the dialogs they open');
group('Truthful status', 'no merged item with an unmet gate is shown as fully checked; merged items list their unmet gates; the phrase is absent from every page and from the source');
group('Approval updates everything and survives a reload', 'strip, desk, work board, activity, decisions page; reload; reset');
group('Wording and honesty', 'usage chip says not your quota; no execution predictions in text or markup; sample banner in every preview');
group('Accessibility structure', 'skip link, landmarks, one current page, 24 px targets, reduced motion, nav is a scrollable bar on a phone');
group('Layout', 'fluid width at 1920, two columns at 1024, one column at 390');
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
  const items = (await (async () => { await open(page, 'work', 'real'); return page.evaluate(() => [...document.querySelectorAll('.boardwide .irow')].map((a) => a.dataset.item)); })());
  check('Truthful status', items.length >= 20, `only ${items.length} items on the work board`);
  for (const s of ['real', 'merged', 'gate', 'several', 'disconnected']) {
    for (const id of items) {
      await open(page, `work/${id}`, s, false);
      const r = await page.evaluate(() => ({ pane: document.querySelector('[data-testid=pane]').innerText, line: document.querySelector('[data-testid=pane-line]')?.innerText ?? '' }));
      const merged = /^Merged/.test(r.line);
      check('Truthful status', !(merged && /all checks passed/i.test(r.pane)), `${id} (${s}) merged item says all checks passed`);
      if (merged && /gates unmet/.test(r.line)) check('Truthful status', /Not recorded|Failed|Not reached/.test(r.pane), `${id} (${s}) merged with unmet gates but the pane lists none`);
      if (s === 'real' && merged) check('Truthful status', /not captured|not verified|Merged,/.test(r.pane) && !/^Verified/.test(r.line), `${id} real merged item looks verified`);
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
  const num = (sel) => page.evaluate((s) => { const e = document.querySelector(s); return e ? Number(e.textContent.trim()) : null; }, sel);
  await open(page, 'overview', 'real');
  const read = async () => ({ strip: await num('[data-testid=strip-needs]'), desk: await page.locator('[data-testid=desk-row]').count(), deskN: await num('[data-testid=desk-count]'), board: await page.locator('[data-testid=group-waiting-you] .irow').count(), act: await num('[data-testid=nav-count-activity]') });
  const a = await read();
  check('Approval updates everything and survives a reload', a.strip === 2 && a.desk === 2 && a.deskN === 2 && a.board === 2, `before: ${JSON.stringify(a)}`);
  await page.goto(url('approve/factory-complete', 'real'));
  await page.waitForSelector('[data-approve]');
  check('Approval updates everything and survives a reload', await page.locator('[data-testid=build-hash]').count() === 1, 'the approval page shows no build hash');
  await page.locator('[data-approve]').click();
  await page.waitForSelector('[data-testid=approved]');
  await page.goto(url('overview', 'real'));
  const b = await read();
  check('Approval updates everything and survives a reload', b.strip === 1 && b.desk === 1 && b.deskN === 1 && b.board === 1 && b.act === 1, `after: ${JSON.stringify(b)}`);
  const inProg = await page.evaluate(() => [...document.querySelectorAll('[data-testid=group-in-progress] .irow')].some((r) => /factory-complete|autonomous software/i.test(r.dataset.item + r.textContent)));
  check('Approval updates everything and survives a reload', inProg, 'the approved item did not move to In progress on the work board');
  await page.goto(url('activity', 'real'));
  const feed = await page.evaluate(() => document.querySelector('[data-testid=feed]').innerText);
  check('Approval updates everything and survives a reload', /Approved factory-complete at revision/.test(feed), 'activity has no approval entry');
  await page.goto(url('decisions', 'real'));
  const dec = await page.evaluate(() => document.body.innerText);
  check('Approval updates everything and survives a reload', /approved .* in this browser/.test(dec), 'the roadmap panel on Decisions did not update');
  await page.goto(url('work/factory-complete', 'real'));
  const pane = await page.evaluate(() => document.querySelector('[data-testid=pane]').innerText);
  check('Approval updates everything and survives a reload', /your approval[\s\S]*Passed/.test(pane), 'the item gate list does not show the owner approval as passed');
  await page.reload();
  const c = await (async () => { await page.goto(url('overview', 'real')); await page.reload(); await page.waitForSelector('[data-testid=strip-needs]'); return read(); })();
  check('Approval updates everything and survives a reload', JSON.stringify(c) === JSON.stringify(b), `after reload: ${JSON.stringify(c)} vs ${JSON.stringify(b)}`);
  await page.evaluate(() => document.querySelector('[data-reset]').click());
  const d = await read();
  check('Approval updates everything and survives a reload', d.strip === 2 && d.desk === 2, `after reset: ${JSON.stringify(d)}`);
  // request changes path and the answer path in a preview
  await page.goto(url('approve/factory-complete', 'real'));
  await page.locator('[data-changes-open]').click();
  await page.locator('#changes-form button[type=submit]').click();
  check('Approval updates everything and survives a reload', await page.locator('[data-testid=changes]').count() === 0, 'request changes accepted an empty reason');
  await page.fill('#changes-reason', 'Put the approval page first.');
  await page.locator('#changes-form button[type=submit]').click();
  await page.waitForSelector('[data-testid=changes]');
  await page.goto(url('overview', 'real'));
  check('Approval updates everything and survives a reload', (await read()).strip === 1, 'request changes did not lower Needs you');
  await page.evaluate(() => document.querySelector('[data-reset]').click());
  await page.goto(url('overview', 'needs'));
  check('Approval updates everything and survives a reload', (await read()).strip === 4, `needs preview strip ${(await read()).strip}`);
  await page.goto(url('decisions/S-R2', 'needs'));
  await page.locator('#answer-form button[type=submit]').click();
  await page.waitForSelector('[data-testid=pane] .qa');
  await page.goto(url('overview', 'needs'));
  check('Approval updates everything and survives a reload', (await read()).strip === 3, 'answering the sample round did not lower Needs you');
  await ctx.close();
}

// ---------- 5. wording and honesty ----------
{
  const { ctx, page } = await newPage(1440, 900);
  const src = fs.readFileSync(FILE, 'utf8').replace(/<script>window\.__SNAPSHOT__[\s\S]*?<\/script>/, '');
  check('Wording and honesty', !/would start|starts at reset|start at once|start by itself|starts by itself/i.test(src), 'the source contains an execution prediction');
  for (const s of STATES) for (const r of ROUTES) {
    await open(page, r, s, false);
    const t = await page.evaluate(() => ({ chip: document.getElementById('usage').textContent, body: document.documentElement.outerHTML.replace(/<script[\s\S]*?<\/script>/g, '') + document.body.innerText, banner: document.getElementById('banner').innerText, aria: [...document.querySelectorAll('[title],[aria-label]')].map((e) => (e.title || '') + (e.getAttribute('aria-label') || '')).join(' ') }));
    check('Wording and honesty', /not your quota/.test(t.chip), `${r} (${s}) usage chip: "${t.chip}"`);
    check('Wording and honesty', !/would start|starts at reset|start at once/.test(t.body + t.aria), `${r} (${s}) shows an execution prediction`);
    if (s !== 'real') check('Wording and honesty', /sample|Preview/i.test(t.banner), `${r} (${s}) has no sample banner`);
    if (quick) break;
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
        const small = [...document.querySelectorAll('button:not([disabled]), summary, input:not([type=hidden]), select, textarea, a.btn, nav a, .irow, .strip a, .fchip, .copy, .seg-b, .mcell')].filter((e) => { const rr = e.getBoundingClientRect(); return rr.width > 0 && (rr.width < 24 || rr.height < 24) && !e.closest('[hidden]') && !(e.classList.contains('mcell') && e.classList.contains('none')); }).map((e) => `${e.tagName.toLowerCase()}.${e.className} ${Math.round(e.getBoundingClientRect().width)}x${Math.round(e.getBoundingClientRect().height)}`);
        return { skip: q('a.skip'), header: q('header'), nav: q('nav'), main: q('main'), cur: q('nav [aria-current=page]'), h1: q('main h1'), small, aside: q('aside'), lang: document.documentElement.lang };
      });
      check('Accessibility structure', a.skip === 1 && a.header === 1 && a.nav >= 1 && a.main === 1 && a.h1 === 1 && a.lang === 'en', `${r} at ${w}: ${JSON.stringify(a)}`);
      check('Accessibility structure', a.cur === 1, `${r} at ${w}: ${a.cur} current nav links`);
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
      const nv = await page.evaluate(() => { const u = document.querySelector('#nav ul'); return { sw: u.scrollWidth, cw: u.clientWidth, ox: getComputedStyle(u).overflowX }; });
      check('Layout', nv.sw > nv.cw && /auto|scroll/.test(nv.ox), `nav is not a scrollable bar at 390 ${JSON.stringify(nv)}`);
      const cols = await page.evaluate(() => getComputedStyle(document.querySelector('.ov')).gridTemplateColumns.split(' ').length);
      await open(page, 'overview', 'real');
      check('Layout', (await page.evaluate(() => getComputedStyle(document.querySelector('.ov')).gridTemplateColumns.split(' ').length)) === 1, 'overview is not one column at 390');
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
  const used = await page.evaluate(() => { const c = [...document.querySelectorAll('.ov .col')].map((e) => e.getBoundingClientRect()); return Math.max(...c.map((r) => r.right)) - Math.min(...c.map((r) => r.left)); });
  check('Layout', (1920 - used) / 1920 <= 0.12, `1920: columns span ${used}px`);
  await ctx.close();
  ({ ctx, page } = await newPage(1440, 900)); await open(page, 'overview', 'real');
  check('Layout', (await page.evaluate(() => getComputedStyle(document.querySelector('.ov')).gridTemplateColumns.split(' ').length)) === 3, 'overview is not three columns at 1440');
  const fit = await page.evaluate(() => { const o = document.querySelector('.ov').getBoundingClientRect(); const s = document.querySelector('.strip').getBoundingClientRect(); return { bottom: o.bottom, top: s.top, h: s.height, vh: innerHeight }; });
  check('Layout', fit.bottom <= fit.vh + 1 && fit.h <= 120, `1440x900: columns end at ${Math.round(fit.bottom)} of ${fit.vh}, strip ${Math.round(fit.h)} px tall`);
  await ctx.close();
  ({ ctx, page } = await newPage(1024, 768)); await open(page, 'overview', 'real');
  check('Layout', (await page.evaluate(() => getComputedStyle(document.querySelector('.ov')).gridTemplateColumns.split(' ').length)) === 2, 'overview is not two columns at 1024');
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
      if (el.matches('button, input, select, textarea, .btn, .fchip, .seg-b, .mcell, .copy, .usage') && !el.matches(':disabled')) {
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
    await open(page, 'overview', 'real'); await page.evaluate(() => { document.getElementById('proto').open = true; document.getElementById('help').open = true; });
    let res = await contrast(page); check('Contrast', res.bad.length === 0, `${dark ? 'dark' : 'light'} proto strip and help: ${res.bad.join(' | ')}`);
    await page.evaluate(() => document.getElementById('ask').click());
    res = await contrast(page); check('Contrast', res.bad.length === 0, `${dark ? 'dark' : 'light'} composer dialog: ${res.bad.join(' | ')}`);
    await ctx.close();
  }
  G['Contrast'].note += `; ${nT} text elements and ${nC} bordered controls measured`;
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
