#!/usr/bin/env node
// UX evidence runner (PIPELINE.md Step 8/14). Produces <proto>/evidence/viewports.json and keyboard.json for spec-check.
// Usage: node tools/prototypes/viewport-run.mjs <prototype.html> [--steps steps.mjs] [--spec SPEC.md] [--out evidence-dir]
// States come from "## States" in SPEC.md (one bullet per state). steps.mjs exports `states = { '<state name>': async (page) => {...} }`
// that drive the page into that state; a spec state with no step is recorded as "unrun" and spec-check refuses it.
// Playwright lookup is the same as precheck.mjs (PRECHECK_PLAYWRIGHT / PRECHECK_NODE_MODULES / tools/uiaudit|e2e|screens).
import fs from 'node:fs';
import path from 'node:path';
import crypto from 'node:crypto';
import { createRequire } from 'node:module';
import { pathToFileURL, fileURLToPath } from 'node:url';

export const SIZES = [[1920, 1080], [1536, 864], [1366, 768], [1280, 720]]; // 125% and 150% Windows scaling = 1536x864 and 1280x720 CSS px
export const THEMES = ['dark', 'light'];
export const stateNames = (specMd) => {
  const m = specMd.match(/^##\s+States\b[^\n]*\n([\s\S]*?)(?=^##\s|(?![\s\S]))/im);
  return m ? m[1].split('\n').map((l) => l.trim().match(/^(?:[-*]|\d+\.)\s+(.+?)(?:\s+[-:\u2013\u2014]\s.*)?$/)).filter(Boolean).map((x) => x[1].replace(/[*`]/g, '').trim()) : [];
};
export const htmlHash = (file) => crypto.createHash('sha256').update(fs.readFileSync(file, 'utf8').replace(/\r\n/g, '\n')).digest('hex');

// Runs inside the page. Returns plain numbers/lists only.
function measure() {
  const vis = (e) => { const r = e.getBoundingClientRect(), s = getComputedStyle(e); return r.width > 0 && r.height > 0 && s.visibility !== 'hidden' && s.display !== 'none' && s.opacity !== '0'; };
  const de = document.documentElement;
  const desc = (e) => (e.tagName.toLowerCase() + (e.id ? '#' + e.id : '') + (e.className && typeof e.className === 'string' ? '.' + e.className.trim().split(/\s+/)[0] : '')).slice(0, 60);
  const all = [...document.body.querySelectorAll('*')].filter(vis);
  const nested = all.filter((e) => { const s = getComputedStyle(e); return /(auto|scroll)/.test(s.overflowY + s.overflowX) && (e.scrollHeight > e.clientHeight + 1 || e.scrollWidth > e.clientWidth + 1); }).map(desc);
  const clipped = all.filter((e) => { const s = getComputedStyle(e); const own = [...e.childNodes].some((n) => n.nodeType === 3 && n.textContent.trim()); return own && s.overflow === 'hidden' && s.textOverflow !== 'ellipsis' && (e.scrollWidth > e.clientWidth + 1 || e.scrollHeight > e.clientHeight + 1); }).map(desc);
  for (const e of all) { const r = e.getBoundingClientRect(); const sc = e.closest('[style*="overflow"],body'); void sc; if ((r.right > innerWidth + 1 || r.left < -1) && !e.closest('[hidden],[aria-hidden="true"]') && ![...(function* () { let p = e.parentElement; while (p) { yield p; p = p.parentElement; } })()].some((p) => /(auto|scroll|hidden)/.test(getComputedStyle(p).overflowX) && p !== de && p !== document.body)) clipped.push(desc(e) + ' (outside viewport)'); }
  const inView = (e) => { if (!e || !vis(e)) return false; const r = e.getBoundingClientRect(); return r.top >= 0 && r.left >= 0 && r.bottom <= innerHeight && r.right <= innerWidth; };
  const primary = document.querySelector('[data-primary],button.primary,.primary');
  const nav = document.querySelector('[data-nav],nav,[role="navigation"]');
  const parse = (c) => { let m = c.match(/rgba?\(([^)]+)\)/); if (m) { const p = m[1].split(/[ ,/]+/).filter(Boolean).map(Number); return { r: p[0], g: p[1], b: p[2], a: p[3] ?? 1 }; } m = c.match(/color\(srgb ([^)]+)\)/); if (m) { const p = m[1].split(/[ /]+/).filter(Boolean).map(Number); return { r: p[0] * 255, g: p[1] * 255, b: p[2] * 255, a: p[3] ?? 1 }; } return null; };
  const lum = ({ r, g, b }) => { const f = (v) => { v /= 255; return v <= 0.03928 ? v / 12.92 : ((v + 0.055) / 1.055) ** 2.4; }; return 0.2126 * f(r) + 0.7152 * f(g) + 0.0722 * f(b); };
  const bgOf = (e) => { for (let p = e; p; p = p.parentElement) { const s = getComputedStyle(p); if (s.backgroundImage !== 'none') return null; const c = parse(s.backgroundColor); if (c && c.a > 0.95) return c; } return { r: 255, g: 255, b: 255, a: 1 }; };
  const lowContrast = [];
  for (const e of all) {
    if (![...e.childNodes].some((n) => n.nodeType === 3 && n.textContent.trim())) continue;
    const s = getComputedStyle(e); const fg = parse(s.color), bg = bgOf(e); if (!fg || !bg) continue;
    const a = lum(fg), b = lum(bg); const ratio = (Math.max(a, b) + 0.05) / (Math.min(a, b) + 0.05);
    const big = parseFloat(s.fontSize) >= 24 || (parseFloat(s.fontSize) >= 18.66 && Number(s.fontWeight) >= 700);
    if (ratio < (big ? 3 : 4.5) && fg.a > 0.9) lowContrast.push(`${desc(e)} ${ratio.toFixed(2)}`);
  }
  const ae = document.activeElement; const fs = ae && ae !== document.body ? getComputedStyle(ae) : null;
  const focusVisible = fs ? (fs.outlineStyle !== 'none' && parseFloat(fs.outlineWidth) > 0) || fs.boxShadow !== 'none' : null;
  return {
    pageScrollX: de.scrollWidth > de.clientWidth + 1, pageScrollY: de.scrollHeight > de.clientHeight + 1,
    nestedScrollCount: nested.length, nestedScroll: nested.slice(0, 5), clipped: clipped.slice(0, 8),
    primaryFound: !!primary, primaryVisible: primary ? inView(primary) : false,
    navFound: !!nav, navVisible: nav ? inView(nav) : null,
    focusVisible, contrastFailures: lowContrast.length, contrastSamples: lowContrast.slice(0, 5),
    primaryTop: primary ? Math.round(primary.getBoundingClientRect().top) : null,
  };
}

export async function run(htmlArg, { stepsFile, specFile, outDir } = {}) {
  const here = path.dirname(fileURLToPath(import.meta.url)), root = path.resolve(here, '..', '..');
  const html = path.resolve(htmlArg);
  const spec = path.resolve(specFile || path.join(path.dirname(html), 'SPEC.md'));
  const out = path.resolve(outDir || path.join(path.dirname(html), 'evidence')); fs.mkdirSync(out, { recursive: true });
  const names = fs.existsSync(spec) ? stateNames(fs.readFileSync(spec, 'utf8')) : [];
  if (!names.length) throw new Error(`no "## States" bullets in ${spec}: list every state of the prototype there`);
  const steps = stepsFile ? (await import(pathToFileURL(path.resolve(stepsFile)).href)).states || {} : {};
  const nm = process.env.PRECHECK_NODE_MODULES;
  const bases = [here, ...['uiaudit', 'e2e', 'screens'].map((d) => path.join(root, 'tools', d)), process.cwd()];
  if (nm) bases.push(path.basename(nm) === 'node_modules' ? path.dirname(nm) : nm);
  let pw = null;
  if (process.env.PRECHECK_PLAYWRIGHT) { try { pw = createRequire(path.join(here, 'x.js'))(process.env.PRECHECK_PLAYWRIGHT); } catch { /* next */ } }
  for (const b of bases) for (const n of ['playwright', 'playwright-core', '@playwright/test']) { if (pw) break; try { const m = createRequire(path.join(b, 'x.js'))(n); if (m.chromium) pw = m; } catch { /* next */ } }
  if (!pw) throw new Error('Playwright not found (set PRECHECK_PLAYWRIGHT or PRECHECK_NODE_MODULES)');
  const browser = await pw.chromium.launch();
  const results = [];
  try {
    for (const state of names) for (const [w, h] of SIZES) for (const theme of THEMES) {
      const ctx = await browser.newContext({ viewport: { width: w, height: h }, colorScheme: theme });
      const page = await ctx.newPage(); const errors = [];
      page.on('console', (m) => { if (m.type() === 'error') errors.push(m.text().slice(0, 120)); }); page.on('pageerror', (e) => errors.push(String(e.message).slice(0, 120)));
      const rec = { state, width: w, height: h, theme };
      try {
        await page.goto(pathToFileURL(html).href); await page.waitForTimeout(150);
        const step = steps[state];
        if (step) await step(page); else if (names.length > 1 || stepsFile) { rec.unrun = true; }
        await page.waitForTimeout(100);
        await page.keyboard.press('Tab'); await page.waitForTimeout(30);
        Object.assign(rec, await page.evaluate(measure));
        // layout shift: expand then collapse the first closed disclosure and watch the primary action
        const tog = page.locator('[aria-expanded="false"]:visible').first();
        let shift = 0;
        if (await tog.count()) { await tog.click({ timeout: 1500 }).catch(() => {}); await page.waitForTimeout(150); const t1 = await page.evaluate(() => { const p = document.querySelector('[data-primary],button.primary,.primary'); return p ? Math.round(p.getBoundingClientRect().top) : null; }); if (t1 != null && rec.primaryTop != null) shift = Math.abs(t1 - rec.primaryTop); rec.expandedPrimaryVisible = await page.evaluate(() => { const p = document.querySelector('[data-primary],button.primary,.primary'); if (!p) return false; const r = p.getBoundingClientRect(); return r.top >= 0 && r.bottom <= innerHeight; }); }
        rec.layoutShiftPx = shift;
      } catch (e) { rec.error = String(e.message).slice(0, 200); }
      rec.consoleErrors = errors.length; if (errors.length) rec.consoleErrorSamples = errors.slice(0, 3);
      results.push(rec); await ctx.close();
    }
    // keyboard run: tab order and focus return on the first state at 1366x768 light
    const ctx = await browser.newContext({ viewport: { width: 1366, height: 768 }, colorScheme: 'light' }); const page = await ctx.newPage();
    await page.goto(pathToFileURL(html).href); await page.waitForTimeout(150);
    if (steps[names[0]]) await steps[names[0]](page);
    const label = () => page.evaluate(() => { const e = document.activeElement; if (!e || e === document.body) return null; return `${e.tagName.toLowerCase()}${e.id ? '#' + e.id : ''} "${(e.getAttribute('aria-label') || e.textContent || e.value || '').trim().replace(/\s+/g, ' ').slice(0, 40)}"`; });
    const tabOrder = [];
    for (let i = 0; i < 80; i++) { await page.keyboard.press('Tab'); const l = await label(); if (!l) continue; if (tabOrder[0] === l && i > 0) break; tabOrder.push(l); }
    const focusReturn = [];
    const openers = page.locator('[aria-haspopup="dialog"]:visible,[data-opens-dialog]:visible');
    for (let i = 0, n = Math.min(await openers.count(), 12); i < n; i++) {
      const o = openers.nth(i); const name = ((await o.getAttribute('aria-label')) || (await o.textContent()) || `opener ${i}`).trim().replace(/\s+/g, ' ').slice(0, 40);
      await o.focus(); await page.keyboard.press('Enter'); await page.waitForTimeout(150); await page.keyboard.press('Escape'); await page.waitForTimeout(150);
      focusReturn.push({ opener: name, returned: await o.evaluate((el) => el === document.activeElement) });
    }
    await ctx.close();
    const hash = htmlHash(html), at = new Date().toISOString();
    fs.writeFileSync(path.join(out, 'viewports.json'), JSON.stringify({ html: path.basename(html), htmlSha256: hash, generatedAt: at, tool: 'tools/prototypes/viewport-run.mjs', results }, null, 1));
    fs.writeFileSync(path.join(out, 'keyboard.json'), JSON.stringify({ html: path.basename(html), htmlSha256: hash, generatedAt: at, tabOrder, focusReturn }, null, 1));
    return { out, count: results.length };
  } finally { await browser.close(); }
}

if (process.argv[1] && path.resolve(process.argv[1]) === fileURLToPath(import.meta.url)) {
  const a = process.argv.slice(2); const opt = (n) => (a.includes(n) ? a[a.indexOf(n) + 1] : undefined);
  if (!a[0] || a[0].startsWith('--')) { console.error('usage: node tools/prototypes/viewport-run.mjs <prototype.html> [--steps steps.mjs] [--spec SPEC.md] [--out dir]'); process.exit(2); }
  try { const r = await run(a[0], { stepsFile: opt('--steps'), specFile: opt('--spec'), outDir: opt('--out') }); console.log(`wrote ${r.count} results to ${r.out}; now run spec-check`); }
  catch (e) { console.error(`ERROR viewport-run - ${e.message}`); process.exit(2); }
}
