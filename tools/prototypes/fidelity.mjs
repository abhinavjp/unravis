#!/usr/bin/env node
// Deprecated for registered prototypes. Use fidelity-gate.mjs.
// Prototype-vs-build fidelity check: same states on both pages, side-by-side shots, component inventory diff, pixel diff.
// Usage: node tools/prototypes/fidelity.mjs --proto <file.html> --built <url-or-html-path> [--state "<name>=<css-selector>" ...] --out <dir>
// Each state reloads both pages, clicks the selector on both, waits 300ms. The state "initial" (no click) always runs first.
// For states that need more than one click (storage, mocks, a path of steps): --drive <module.mjs>. The module exports `states` (names)
// and a default `async (page, side, stateName)` that puts the page ('proto' or 'built') into the state; it replaces the reload-and-click.
// With --drive the states come from the module, "initial" is not added, and each side's open dialog text is saved as <state>-<side>.txt.
// Exit: 0 = no FAIL, 1 = at least one FAIL, 2 = tooling problem (no Playwright / no browser / bad args / page will not load).
// Module lookup like precheck.mjs (PRECHECK_PLAYWRIGHT, PRECHECK_NODE_MODULES, tools/e2e|screens|uiaudit); pixelmatch + pngjs optional.
import fs from 'node:fs';
import path from 'node:path';
import { createRequire } from 'node:module';
import { fileURLToPath, pathToFileURL } from 'node:url';

const DESKTOP = { width: 1440, height: 900 };
const PHONE = { width: 390, height: 844 };
const here = path.dirname(fileURLToPath(import.meta.url));
const root = path.resolve(here, '..', '..');
const tooling = (msg) => { console.error(`ERROR fidelity - ${msg}`); process.exit(2); };

// ---- args ----------------------------------------------------------------------------------------
const argv = process.argv.slice(2);
const opt = { states: [] };
for (let i = 0; i < argv.length; i += 2) {
  const k = argv[i]; const v = argv[i + 1];
  if (!['--proto', '--built', '--state', '--out', '--drive'].includes(k) || v === undefined) tooling(`bad argument "${k}"; usage: node fidelity.mjs --proto <file.html> --built <url-or-path> [--state "name=selector"]... --out <dir>`);
  if (k === '--state') { const j = v.indexOf('='); if (j < 1) tooling(`--state needs "name=selector", got "${v}"`); opt.states.push({ name: v.slice(0, j), sel: v.slice(j + 1) }); } else opt[k.slice(2)] = v;
}
if (!opt.proto || !opt.built || !opt.out) tooling('--proto, --built and --out are required');
const toUrl = (s) => {
  if (/^(https?|file):\/\//i.test(s)) return s;
  const f = path.resolve(s); if (!fs.existsSync(f)) tooling(`file not found: ${f}`);
  return pathToFileURL(f).href;
};
const urls = { proto: toUrl(opt.proto), built: toUrl(opt.built) };
const outDir = path.resolve(opt.out); fs.mkdirSync(outDir, { recursive: true });
let driveFn = null;
let states = [{ name: 'initial', sel: null }, ...opt.states];
if (opt.drive) {
  const mod = await import(pathToFileURL(path.resolve(opt.drive)).href);
  if (typeof mod.default !== 'function' || !Array.isArray(mod.states)) tooling('--drive module must export `states` (array of names) and a default async function (page, side, stateName)');
  driveFn = mod.default;
  states = mod.states.map((n) => ({ name: n, sel: null }));
}

// ---- module resolution ---------------------------------------------------------------------------
const nm = process.env.PRECHECK_NODE_MODULES;
const bases = [here, ...['uiaudit', 'e2e', 'screens'].map((d) => path.join(root, 'tools', d)), process.cwd()];
if (nm) bases.push(path.basename(nm) === 'node_modules' ? path.dirname(nm) : nm);
const reqFrom = (b) => createRequire(path.join(b, 'noop.js'));
function load(names, how) {
  for (const b of bases) for (const n of names) { try { const m = how(reqFrom(b), n); if (m) return m; } catch { /* next */ } }
  return null;
}
async function loadEsm(name) {
  try { return await import(name); } catch { /* try resolved paths */ }
  for (const b of bases) { try { return await import(pathToFileURL(reqFrom(b).resolve(name)).href); } catch { /* next */ } }
  return null;
}
let pw = null;
if (process.env.PRECHECK_PLAYWRIGHT) { try { pw = reqFrom(here)(process.env.PRECHECK_PLAYWRIGHT); } catch { /* fall through */ } }
pw ??= load(['playwright', 'playwright-core', '@playwright/test'], (r, n) => { const m = r(n); return m.chromium ? m : null; });
if (!pw) tooling('Playwright not found (set PRECHECK_PLAYWRIGHT or PRECHECK_NODE_MODULES to a node_modules containing playwright-core)');
const pmMod = await loadEsm('pixelmatch'); const pngMod = await loadEsm('pngjs');
const pixelmatch = pmMod?.default ?? pmMod; const PNG = pngMod?.PNG ?? pngMod?.default?.PNG;

// ---- reporting -----------------------------------------------------------------------------------
const counts = { PASS: 0, WARN: 0, FAIL: 0 };
const say = (lvl, check, detail) => { counts[lvl]++; console.log(`${lvl} ${check} - ${detail}`); };
const trunc = (s, n = 90) => { s = String(s).replace(/\s+/g, ' ').trim(); return s.length > n ? `${s.slice(0, n - 3)}...` : s; };

// ---- in-page inventory ---------------------------------------------------------------------------
function inventory() {
  const vw = innerWidth; const vh = innerHeight;
  const cls = (el) => `${el.id} ${el.getAttribute('class') || ''}`;
  const vis = (el, opacity = true) => {
    if (!el.checkVisibility({ checkVisibilityCSS: true, checkOpacity: opacity })) return false;
    const r = el.getBoundingClientRect();
    return r.width > 0 && r.height > 0 && r.right > 0 && r.left < vw;
  };
  const all = [...document.querySelectorAll('body *')];
  const drawer = (el) => {
    const r = el.getBoundingClientRect();
    if (getComputedStyle(el).position !== 'fixed' || r.width > vw * 0.6) return false;
    return (r.height >= vh * 0.9 && (r.left <= 2 || r.right >= vw - 2)) || /drawer|sidebar|sheet/i.test(cls(el));
  };
  const dialog = (el) => {
    if (!el.matches('dialog[open],[role=dialog],[aria-modal=true]') && !/modal|dialog|popup/i.test(cls(el))) return false;
    const r = el.getBoundingClientRect();
    return Math.abs(r.left + r.width / 2 - vw / 2) <= vw * 0.15 && Math.abs(r.top + r.height / 2 - vh / 2) <= vh * 0.25 && r.height < vh * 0.9;
  };
  const popover = (el) => el.matches('[role=tooltip],[popover]') || /popover|dropdown/i.test(cls(el));
  const shown = all.filter((el) => vis(el));
  const box = shown.find(drawer) || shown.find(dialog) || shown.find(popover);
  const kind = shown.some(drawer) ? 'drawer' : shown.some(dialog) ? 'dialog' : shown.some(popover) ? 'popover' : 'page';
  // When a drawer or dialog is open, count only what is inside it (the dimmed app behind it is not part of the screen).
  const scope = box && kind !== 'popover' ? box : document;
  const inScope = (list) => (scope === document ? list : list.filter((el) => scope.contains(el)));
  const SEG = /segment|seg-|segmented|pill-group|toggle-group/i; const CHIP = /(^|[\s_-])(chip|tag|pill)s?($|[\s_-])/i; const SW = /switch|toggle/i;
  const isSeg = (el) => el.getAttribute('role') === 'tablist' || SEG.test(el.getAttribute('class') || '');
  const outer = (list, test) => list.filter((el) => { for (let p = el.parentElement; p; p = p.parentElement) if (test(p)) return false; return true; });
  const n = (sel, f = () => true, opacity = true) => [...scope.querySelectorAll(sel)].filter((el) => vis(el, opacity) && f(el)).length;
  const isSwitch = (el) => el.getAttribute('role') === 'switch' || [el, el.parentElement, el.parentElement?.parentElement].some((x) => x && SW.test(x.getAttribute('class') || ''));
  const segs = outer(inScope(shown).filter(isSeg), isSeg);
  const chips = outer(inScope(shown).filter((el) => CHIP.test(el.getAttribute('class') || '') && !isSeg(el) && outer([el], isSeg).length === 1), (p) => CHIP.test(p.getAttribute('class') || '') || isSeg(p));
  const text = (el) => (el.innerText || el.value || el.getAttribute('aria-label') || '').replace(/\s+/g, ' ').trim();
  const buttons = [...scope.querySelectorAll('button,[role=button],input[type=button],input[type=submit],input[type=reset]')].filter((el) => vis(el));
  return {
    kind,
    counts: {
      radio: n('input[type=radio]', () => true, false),
      checkbox: n('input[type=checkbox]', (e) => !isSwitch(e), false),
      switch: n('input[type=checkbox],[role=switch]', isSwitch, false),
      select: n('select'),
      'segmented/tablist': segs.length,
      button: buttons.length,
      chip: chips.length,
      textarea: n('textarea'),
      'text input': n('input', (e) => ['text', 'search', 'password', 'number', 'email', 'url'].includes(e.type)),
    },
    headings: [...scope.querySelectorAll('h1,h2,h3')].filter((el) => vis(el)).map(text).filter(Boolean),
    buttons: buttons.map(text).filter(Boolean).slice(0, 8),
  };
}

// ---- diff ----------------------------------------------------------------------------------------
const norm = (a) => [...new Set(a.map((s) => s.toLowerCase()))].sort();
function compare(state, p, b) {
  const rows = [];
  rows.push([p.kind === b.kind ? 'PASS' : 'FAIL', 'container kind', p.kind, b.kind]);
  for (const k of Object.keys(p.counts)) {
    const x = p.counts[k]; const y = b.counts[k]; const d = Math.abs(x - y);
    const v = (x > 0) !== (y > 0) ? 'FAIL' : d >= 2 && d / Math.max(x, y) > 0.25 ? 'WARN' : 'PASS';
    rows.push([v, k, x, y]);
  }
  for (const [label, key] of [['headings', 'headings'], ['button labels', 'buttons']]) {
    const same = JSON.stringify(norm(p[key])) === JSON.stringify(norm(b[key]));
    rows.push([same ? 'PASS' : 'WARN', label, trunc(p[key].join(' | ') || '(none)', 40), trunc(b[key].join(' | ') || '(none)', 40)]);
  }
  console.log(`\n== state "${state}" (1440x900) ==`);
  console.log(`     ${'row'.padEnd(20)} ${'proto'.padEnd(42)} ${'built'.padEnd(42)} verdict`);
  for (const [v, row, x, y] of rows) say(v, row.padEnd(20), `${String(x).padEnd(42)} ${String(y).padEnd(42)} ${v}`);
}

let pixelSkipped = false;
function pixelDiff(state, fileA, fileB) {
  if (!pixelmatch || !PNG) { if (!pixelSkipped) say('WARN', 'pixel-diff', 'pixel diff skipped (pixelmatch/pngjs not installed)'); pixelSkipped = true; return; }
  const a = PNG.sync.read(fs.readFileSync(fileA)); const b = PNG.sync.read(fs.readFileSync(fileB));
  const w = Math.min(a.width, b.width); const h = Math.min(a.height, b.height);
  const crop = (img) => { const o = new PNG({ width: w, height: h }); PNG.bitblt(img, o, 0, 0, w, h, 0, 0); return o; };
  const diff = pixelmatch(crop(a).data, crop(b).data, null, w, h, { threshold: 0.1 });
  const pct = (100 * diff) / (w * h);
  say(pct > 15 ? 'WARN' : 'PASS', `pixel-diff ${state}`, `${pct.toFixed(1)}% of pixels differ at ${w}x${h} (WARN over 15%)`);
}

// ---- run -----------------------------------------------------------------------------------------
let browser;
try {
  browser = await pw.chromium.launch({ headless: true, executablePath: process.env.PW_CHROMIUM || undefined });
} catch (e) {
  tooling(`cannot launch Chromium (${trunc(String(e.message).split('\n')[0], 160)}); set PW_CHROMIUM to a chromium executable`);
}
let exitCode = 0;
try {
  const pages = {};
  for (const side of ['proto', 'built']) pages[side] = await (await browser.newContext({ viewport: DESKTOP })).newPage();
  const slug = (s) => s.replace(/[^\w.-]+/g, '_');
  const shot = async (name, vp) => {
    const f = {};
    for (const side of ['proto', 'built']) {
      await pages[side].setViewportSize(vp); await pages[side].waitForTimeout(200);
      f[side] = path.join(outDir, `${slug(name)}-${side}-${vp.width}.png`);
      await pages[side].screenshot({ path: f[side] });
    }
    return f;
  };
  const sbs = await (await browser.newContext({ viewport: { width: 1000, height: 600 } })).newPage();
  const sideBySide = async (name, vp, f) => {
    const img = (side) => `<figure style="margin:0"><figcaption style="color:#fff;padding:4px 0">${side}</figcaption><img style="display:block;border:1px solid #fff" src="data:image/png;base64,${fs.readFileSync(f[side]).toString('base64')}"></figure>`;
    await sbs.setViewportSize({ width: 2 * vp.width + 48, height: vp.height + 60 });
    await sbs.setContent(`<body style="margin:0;background:#555;font:14px sans-serif"><div style="display:flex;gap:16px;padding:8px">${img('proto')}${img('built')}</div></body>`, { waitUntil: 'load' });
    await sbs.screenshot({ path: path.join(outDir, `${slug(name)}-${vp.width}-side-by-side.png`), fullPage: true });
  };
  for (const st of states) {
    for (const side of ['proto', 'built']) {
      const pg = pages[side];
      await pg.setViewportSize(DESKTOP);
      if (driveFn) {
        await pg.unrouteAll({ behavior: 'ignoreErrors' });
        try { await driveFn(pg, side, st.name, urls[side]); } catch (e) { say('FAIL', `drive ${st.name}`, `${side}: ${trunc(String(e.message).split('\n')[0], 110)}`); }
        continue;
      }
      try { await pg.goto(urls[side], { waitUntil: 'load' }); } catch (e) { tooling(`cannot load ${side} page ${urls[side]}: ${trunc(String(e.message).split('\n')[0], 120)}`); }
      await pg.waitForTimeout(300);
      if (st.sel) {
        try { await pg.click(st.sel, { timeout: 3000 }); } catch (e) { say('FAIL', `state-click ${st.name}`, `${side}: cannot click "${st.sel}" (${trunc(String(e.message).split('\n')[0], 70)})`); }
        await pg.waitForTimeout(300);
      }
    }
    const inv = { proto: await pages.proto.evaluate(inventory), built: await pages.built.evaluate(inventory) };
    if (driveFn) {
      for (const side of ['proto', 'built']) {
        const txt = await pages[side].evaluate(() => { const d = [...document.querySelectorAll('dialog[open]')].pop(); return (d ?? document.querySelector('main') ?? document.body).innerText; });
        fs.writeFileSync(path.join(outDir, `${slug(st.name)}-${side}.txt`), txt);
      }
    }
    const f1440 = await shot(st.name, DESKTOP);
    await sideBySide(st.name, DESKTOP, f1440);
    compare(st.name, inv.proto, inv.built);
    pixelDiff(st.name, f1440.proto, f1440.built);
    await sideBySide(st.name, PHONE, await shot(st.name, PHONE));
  }
  console.log(`SUMMARY states: ${states.map((s) => s.name).join(', ')} | FAIL ${counts.FAIL} | WARN ${counts.WARN} | out: ${outDir}`);
  exitCode = counts.FAIL ? 1 : 0;
} catch (e) {
  console.error(`ERROR fidelity - ${e.stack || e}`);
  exitCode = 2;
} finally {
  await browser.close().catch(() => {});
}
process.exit(exitCode);
