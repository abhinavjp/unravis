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
group('Truthful status', 'no merged item with checks not passed is shown as fully checked; merged items list them; unproven checks are not green; the phrase is absent from every page and from the source');
group('Approval updates everything and survives a reload', 'strip, desk, work board, activity, decisions page; reload; reset');
group('Wording and honesty', 'usage chip says not your quota; no execution predictions; sample banner in every preview; no internal codes in the strip, desk or proof column; Queued notice only after saving; honest Disconnected dialog');
group('Consistent numbers', 'in every preview state the strip, desk, board chips, group headings, nav badges and page headings agree, and failed sources show unknown');
group('Review fixes', 'Back closes a dialog, Reset asks first, a bad address says so, storage failure is visible, input length is limited, Work preselects its first item, Jobs chips count the whole ledger');
group('Accessibility structure', 'skip link, landmarks, one current page, 24 px targets, reduced motion, nav is a scrollable bar on a phone');
group('Layout', 'fluid width at 1920, three columns at 1440 with the page as the only scroll and no stretched blank card, two columns at 1024, one column at 390');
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
  for (const s of ['real', 'merged', 'gate', 'several', 'disconnected']) {
    for (const id of items) {
      await open(page, `work/${id}`, s, false);
      const r = await page.evaluate(() => ({ pane: document.querySelector('[data-testid=pane]').innerText, line: document.querySelector('[data-testid=pane-line]')?.innerText ?? '' }));
      const merged = /^Merged/.test(r.line);
      check('Truthful status', !(merged && /all checks passed/i.test(r.pane)), `${id} (${s}) merged item says all checks passed`);
      if (merged && /checks not passed/.test(r.line)) check('Truthful status', /Not recorded|Failed|Not reached|Recorded, unproven/.test(r.pane), `${id} (${s}) merged with checks not passed but the pane lists none`);
      const unp = await page.evaluate(() => [...document.querySelectorAll('[data-testid=pane] .gate.passed')].map((g) => g.innerText));
      check('Truthful status', unp.every((t) => !/no evidence|label only|Unproven/i.test(t)), `${id} (${s}) a green Passed check has no openable evidence: ${unp.find((t) => /no evidence|label only|Unproven/i.test(t))}`);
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
  const num = (sel) => page.evaluate((s) => { const e = document.querySelector(s); return e ? parseInt(e.textContent.trim(), 10) : null; }, sel);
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
  await page.locator('#dlg [data-close]:not(.x)').click();
  await page.waitForTimeout(80);
  check('Approval updates everything and survives a reload', (await read()).strip === b.strip, 'keeping the state in the reset dialog changed the numbers');
  await page.evaluate(() => document.querySelector('[data-reset]').click());
  await page.locator('#dlg [data-reset-confirm]').click();
  await page.waitForTimeout(80);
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
  await page.locator('#dlg [data-reset-confirm]').click();
  await page.waitForTimeout(80);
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
    if (r === 'overview') {
      const txt = await page.evaluate(() => ['.strip', '.col.desk', '.col.proof'].map((q) => document.querySelector(q)?.innerText ?? '').join(' || '));
      const m = txt.match(/\b[WS]\d{1,2}\b|FAC-Q\d|SDDL|goroutine|TSK-\d+/);
      check('Wording and honesty', !m, `overview (${s}) shows an internal code in the strip, desk or proof column: ${m?.[0]}`);
      check('Wording and honesty', !/est\. your own time|Gate failed|Your desk/i.test(txt), `overview (${s}) uses an old name`);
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
    await page.evaluate(() => document.getElementById('dlg').close());
    await open(page, 'overview', 'disconnected');
    check('Wording and honesty', await page.locator('#ask').isDisabled(), 'Ask Claude in the header is not switched off while disconnected');
    check('Wording and honesty', await page.evaluate(() => document.getElementById('ask').title.length > 10), 'the switched-off Ask Claude does not say why');
    check('Wording and honesty', (await page.locator('[data-act]:not([disabled])').count()) === 0 && await page.locator('#tell').isDisabled(), 'an action button is still enabled while disconnected');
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
  const lay = async (pg) => pg.evaluate(() => {
    const inner = [...document.querySelectorAll('.ov *')].filter((e) => /auto|scroll/.test(getComputedStyle(e).overflowY) && e.scrollHeight > e.clientHeight + 1).length;
    const blank = ['.col.desk', '.col.proof'].map((sel) => { const c = document.querySelector(sel); const last = [...c.children].at(-1); return Math.round(c.getBoundingClientRect().bottom - last.getBoundingClientRect().bottom); });
    return { inner, blank, strip: Math.round(document.querySelector('.strip').getBoundingClientRect().height), sw: document.documentElement.scrollWidth, cw: document.documentElement.clientWidth };
  });
  let L = await lay(page);
  check('Layout', L.inner === 0, `1440x900: ${L.inner} inner scroll regions in the overview (the page should be the only scroll)`);
  check('Layout', L.blank.every((b) => b <= 40), `1440x900: blank space inside a side column: ${L.blank.join(', ')} px`);
  check('Layout', L.strip <= 140, `1440x900: the strip is ${L.strip} px tall`);
  await ctx.close();
  ({ ctx, page } = await newPage(1920, 1080));
  for (const st of ['real', 'several', 'healthy']) { await open(page, 'overview', st); L = await lay(page); check('Layout', L.blank.every((b) => b <= 40) && L.inner === 0, `1920 (${st}): blank ${L.blank.join(', ')} px, inner scroll ${L.inner}`); }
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

// ---------- 8b. consistent numbers across every preview state ----------
{
  const { ctx, page } = await newPage(1440, 900);
  const n = (t) => { const m = /\d+/.exec(t ?? ''); return m ? Number(m[0]) : null; };
  const grab = () => page.evaluate(() => {
    const t = (q) => document.querySelector(q)?.textContent.trim() ?? null;
    const grp = (k) => { const e = document.querySelector(`[data-testid=group-${k}] > summary .n`); return e ? Number(e.textContent) : 0; };
    const kinds = [...document.querySelectorAll('[data-testid=desk-row]')].map((e) => e.dataset.kind);
    return {
      stripNeeds: t('[data-testid=strip-needs]'), stripBlocked: t('[data-testid=strip-blocked]'), stripDoing: t('[data-testid=strip-doing]'), stripDelivered: t('[data-testid=strip-delivered]'),
      deskCount: t('[data-testid=desk-count]'), deskRows: kinds.length, deskDecisions: kinds.filter((k) => ['approve', 'round', 'answer'].includes(k)).length, blockedHead: t('[data-testid=blocked-count]'), blockedRows: document.querySelectorAll('[data-testid=blocked-row]').length,
      chip: Object.fromEntries(['needs', 'blocked', 'merged', 'progress', 'all'].map((k) => [k, t(`[data-testid=chip-${k}]`)])), boardCount: t('[data-testid=board-count]'),
      groups: { needs: grp('waiting-you'), blocked: grp('blocked'), merged: grp('merged-unverified'), progress: grp('in-progress') + grp('stale'), all: ['waiting-you', 'blocked', 'merged-unverified', 'stale', 'in-progress', 'absorbed', 'verified'].reduce((a, k) => a + grp(k), 0) }, rows: document.querySelectorAll('[data-testid=board] .irow').length,
      nav: Object.fromEntries(['work', 'decisions', 'jobs', 'evidence', 'health', 'activity'].map((k) => [k, document.querySelector(`[data-testid=nav-count-${k}]`)?.firstChild?.textContent.trim() ?? null])), chipTxt: document.getElementById('usage').textContent, stripText: document.querySelector('.strip')?.innerText ?? '', deskText: document.querySelector('.col.desk')?.innerText ?? '', proofOver: document.querySelectorAll('.col.proof .sp1.over').length,
    };
  });
  for (const st of STATES) {
    await open(page, 'overview', st);
    const g = await grab();
    if (st === 'loading') { check('Consistent numbers', g.stripNeeds === null && g.deskCount === '' && g.nav.work === null, `loading shows numbers: ${JSON.stringify([g.stripNeeds, g.deskCount, g.nav.work])}`); continue; }
    const ok = (c, m) => check('Consistent numbers', c, `(${st}) ${m}`);
    ok(n(g.stripNeeds) === n(g.deskCount) && n(g.deskCount) === g.deskRows, `Needs you: strip ${g.stripNeeds}, desk heading ${g.deskCount}, desk rows ${g.deskRows}`);
    ok(n(g.chip.needs) === g.groups.needs && g.groups.needs === n(g.stripNeeds), `Needs you: chip ${g.chip.needs}, board group ${g.groups.needs}, strip ${g.stripNeeds}`);
    ok(n(g.stripBlocked) === g.blockedRows && n(g.chip.blocked) === g.groups.blocked && g.groups.blocked === n(g.stripBlocked), `Blocked: strip ${g.stripBlocked}, desk cards ${g.blockedRows}, chip ${g.chip.blocked}, group ${g.groups.blocked}`);
    ok(g.blockedRows === 0 || n(g.blockedHead) === g.blockedRows, `Blocked heading ${g.blockedHead} vs ${g.blockedRows} cards`);
    ok(n(g.chip.all) === g.groups.all && g.groups.all === n(g.boardCount) && n(g.nav.work) === n(g.boardCount) && g.rows === n(g.boardCount), `Work board: chip ${g.chip.all}, groups ${g.groups.all}, heading ${g.boardCount}, nav ${g.nav.work}, rows ${g.rows}`);
    ok(n(g.chip.merged) === g.groups.merged && n(g.chip.progress) === g.groups.progress, `Merged chip ${g.chip.merged}/${g.groups.merged}, progress chip ${g.chip.progress}/${g.groups.progress}`);
    ok((n(g.nav.decisions) ?? 0) === g.deskDecisions, `Decisions badge ${g.nav.decisions} vs ${g.deskDecisions} decision cards on the desk`);
    ok(n(g.chip.needs) + n(g.chip.blocked) <= n(g.chip.all), 'an item is counted twice');
    // the Delivered cell says how many of its own merged count are verified
    ok(/Verified \d+ of \d+/.test(g.stripText) ? Number(/Verified \d+ of (\d+)/.exec(g.stripText)[1]) === n(g.stripDelivered) : st === 'first', `Delivered ${g.stripDelivered} but the text says: ${g.stripText.slice(0, 200)}`);
    if (st === 'healthy') ok(g.proofOver === 0 && n(g.chip.progress) === 0 && n(g.chip.needs) === 0 && n(g.chip.blocked) === 0, `Healthy has red speed rows (${g.proofOver}) or open work (${g.chip.progress}, ${g.chip.needs}, ${g.chip.blocked})`);
    if (st === 'gate') ok(n(g.stripBlocked) >= 1 && /Ask Claude to look into it/.test(g.deskText), `Check failed preview: blocked ${g.stripBlocked}, desk text lacks the action`);
    if (st === 'gate') { const nm = await page.evaluate(() => document.querySelector('[data-testid=blocked-row] b')?.textContent ?? ''); ok(g.stripText.includes(nm.slice(0, 18)), `Check failed preview: the strip does not name "${nm}"`); }
    const crowd = await page.evaluate(() => { const t = document.querySelector('.tools').getBoundingClientRect(); return [...document.querySelectorAll('#nav a')].filter((a) => { const r = a.getBoundingClientRect(); return r.right > t.left + 1 || r.width < 20; }).map((a) => a.textContent.trim().slice(0, 12)); });
    ok(crowd.length === 0, `the header chip crowds the navigation: ${crowd.join(', ')}`);
    if (st === 'hub' || st === 'several') ok(/unknown/i.test(g.chipTxt) && g.nav.jobs === '?', `${st}: header chip "${g.chipTxt}" / jobs badge "${g.nav.jobs}" should be unknown`);
    if (st === 'source') ok(g.stripDoing === '?' && /unknown/.test(g.stripText), 'GitHub unreadable but the strip still shows a count');
    if (st === 'disconnected') ok(n(g.stripBlocked) >= 1, 'Disconnected is not counted as blocked');
    if (st === 'advisory' || st === 'cloud' || st === 'dog' || st === 'merged') ok(n(g.stripBlocked) === 0 || st === 'real', `${st} is only a note or blind spot but Blocked is ${g.stripBlocked}`);
    if (st === 'limit') ok(n(g.stripBlocked) >= 1, 'Usage limited is not counted as blocked');
    if (st === 'needs') ok(n(g.stripNeeds) === 4, `needs preview shows ${g.stripNeeds}`);
    // the same numbers on the other pages
    await page.goto(url('work', st)); await page.waitForSelector('[data-testid=work-count]');
    const w = await page.evaluate(() => ({ h: document.querySelector('[data-testid=work-count]').textContent, all: document.querySelector('[data-testid=chip-all]').textContent, nav: document.querySelector('[data-testid=nav-count-work]').firstChild.textContent.trim() }));
    ok(n(w.h) === n(g.boardCount) && n(w.all) === n(g.boardCount) && parseInt(w.nav, 10) === n(g.boardCount), `Work page heading ${w.h}, chip ${w.all}, nav ${w.nav} vs overview ${g.boardCount}`);
    await page.goto(url('health', st)); await page.waitForSelector('[data-testid=health-count]');
    const h = await page.evaluate(() => ({ h: document.querySelector('[data-testid=health-count]').textContent, b: document.querySelector('[data-testid=health-blocked]')?.textContent ?? '0', nav: document.querySelector('[data-testid=nav-count-health]')?.firstChild?.textContent.trim() ?? '0' }));
    ok(n(h.h) === parseInt(h.nav, 10) || (n(h.h) === 0 && h.nav === '0'), `Health heading ${h.h} vs nav ${h.nav}`);
    ok(n(h.b) === n(g.stripBlocked), `Health Blocked ${h.b} vs strip ${g.stripBlocked}`);
    await page.goto(url('jobs', st)); await page.waitForSelector('[data-testid=jobs-total]');
    const j = await page.evaluate(() => ({ tot: document.querySelector('[data-testid=jobs-total]').textContent, all: document.querySelector('[data-testid=jchip-all]').textContent, un: document.querySelector('[data-testid=jchip-unreviewed]').textContent, nav: document.querySelector('[data-testid=nav-count-jobs]')?.firstChild?.textContent.trim() ?? '', kv: document.querySelector('.kv')?.innerText ?? '', rows: [...document.querySelectorAll('.tbl.jobs tbody tr')].filter((r) => !r.querySelector('td[colspan]')).length, listed: document.querySelector('[data-testid=jobs-listed]').innerText }));
    ok(n(j.tot) === n(j.all), `Jobs heading ${j.tot} vs chip ${j.all}`);
    ok(j.nav === '?' || j.nav === '' ? true : parseInt(j.nav, 10) === n(j.un), `Jobs badge ${j.nav} vs Not accepted chip ${j.un}`);
    const kvs = [...j.kv.matchAll(/(\d+) (accepted|not accepted yet|redone or dropped)/g)].reduce((a, m) => a + Number(m[1]), 0);
    ok(kvs === n(j.tot), `Jobs summary adds up to ${kvs}, heading says ${j.tot}`);
    ok(/Listed here: \d+ of \d+/.test(j.listed) && n(/Listed here: (\d+)/.exec(j.listed)[1]) === j.rows, `Jobs says "${j.listed.slice(0, 40)}" but ${j.rows} rows are listed`);
    await page.goto(url('evidence', st)); await page.waitForSelector('[data-testid=evidence-count]');
    const e = await page.evaluate(() => ({ all: document.querySelector('[data-testid=echip-all]').textContent, cnt: document.querySelector('[data-testid=evidence-count]').textContent, fail: document.querySelector('[data-testid=echip-fail]').textContent, lede: document.querySelector('[data-testid=fail-lede]').textContent, nav: document.querySelector('[data-testid=nav-count-evidence]')?.firstChild?.textContent.trim() ?? '0' }));
    ok(n(e.all) === n(e.cnt) && n(e.fail) === n(e.lede) && (parseInt(e.nav, 10) || 0) === n(e.fail), `Evidence: chip ${e.all}, heading ${e.cnt}, failed chip ${e.fail}, text ${e.lede.slice(0, 20)}, nav ${e.nav}`);
  }
  await ctx.close();
}

// ---------- 8c. fixes from the first-time-user review ----------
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
  await page.evaluate(() => document.getElementById('dlg').close()); await page.waitForTimeout(80);
  // empty submit shows an inline error; length is limited
  await page.locator('#ask').click(); await page.locator('#composer button[type=submit]').click();
  ok(await page.locator('#cp-err').isVisible(), 'an empty request shows no error');
  ok((await page.getAttribute('#cp-text', 'maxlength')) === '2000', 'the composer text has no length limit');
  await page.evaluate(() => document.getElementById('dlg').close()); await page.waitForTimeout(80);
  // bad addresses
  for (const bad of ['bogus', 'work/not-a-real-item', 'decisions/nope', 'jobs/nope']) { await page.goto(url(bad, 'real')); await page.waitForSelector('#main h1, #main .col'); ok(await page.locator('[data-testid=notfound]').count() === 1, `#/${bad} shows no not-found note`); }
  await page.goto(`${URL0}#/overview?pv=nonsense`); await page.waitForSelector('#main h1');
  ok(await page.locator('[data-testid=notfound]').count() === 1, 'an unknown preview state shows no note');
  // Work preselects its first item
  await page.goto(url('work', 'real')); await page.waitForSelector('[data-testid=pane] h2');
  ok(await page.locator('[data-testid=pane] h2').count() === 1 && await page.locator('.irow.sel').count() === 1, 'Work shows no item pane at first');
  // Jobs: filter chips count the whole ledger, the list says it is the latest part
  await page.goto(url('jobs', 'real'));
  const jt = await page.evaluate(() => document.body.innerText);
  ok(/latest 12 of 29/.test(jt) || /only the latest 12 of 29/.test(jt), 'Jobs does not say the list is the latest 12 of 29');
  // storage failure is visible
  const ctx2 = await browser.newContext({ viewport: { width: 1440, height: 900 }, reducedMotion: 'reduce' });
  await ctx2.addInitScript(() => { Storage.prototype.setItem = function () { throw new Error('blocked'); }; });
  const p2 = await ctx2.newPage(); await p2.route(/^https?:/, (r) => r.abort());
  await p2.goto(url('overview', 'real')); await p2.waitForSelector('#main h1');
  await p2.locator('#ask').click(); await p2.fill('#cp-text', 'x'); await p2.locator('#composer button[type=submit]').click(); await p2.waitForTimeout(80);
  ok(await p2.locator('[data-testid=storage-warn]').isVisible(), 'saving failed silently: no visible warning');
  await ctx2.close();
  await ctx.close();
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
