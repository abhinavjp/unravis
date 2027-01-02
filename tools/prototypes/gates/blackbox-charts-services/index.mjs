// Fidelity gate of the Windows services lane in the Blackbox charts (BL-1008 P-11). The prototype draws the lane alone in its charts panel;
// the build draws it in the real charts pop-up, in What happened. The lane (the card and the command line fold) is the container on both
// sides: the prototype's panel body, the build's [data-testid="bb-services"]. The pop-up's own header, range buttons and footer are the
// existing pop-up's (contract: reuse allowed) and are not compared here. Run it against a --demo build: "web-a" is the Blackbox opened.
import { waitQuiet } from '../../gate/driver.mjs';
import { configureBuilt } from './built-fixtures.mjs';
import { deviations } from './deviations.mjs';

export { deviations };
export const slug = 'blackbox-charts-services';
export const protoPath = 'web/prototype/blackbox-charts-services-PROTOTYPE.html';
// Every data and page state of the prototype's toolbar, and its view states. "Timeline lanes" is DEV-1 (not built) and "390 px" is the
// 390 viewport of every state, so neither is a fixture of its own.
export const states = ['stopped-back', 'normal', 'stopped-now', 'paused', 'flapping', 'gaps', 'not-installed', 'many', 'long-names', 'empty', 'not-recorded', 'loading', 'error', 'changes', 'command-line', 'keyboard'];
const PROTO_RANGE = { '1h': 'Last hour', '6h': '6 hours', '24h': '24 hours' };
const BUILT_RANGE = { '1h': 'Last hour', '6h': 'Last 6 hours', '24h': 'Last 24 hours' };
// The contract's other range: many restarts are drawn apart at Last hour, and the stop is a thin piece over 24 hours.
export const fixtures = () => [...states.map((state) => ({ state, range: '6h' })), { state: 'flapping', range: '1h' }, { state: 'stopped-back', range: '24h' }];

// At 390 px the prototype's body starts with its tool row (the range chips, the zoom and "Only changed services"); the build keeps the
// range and the zoom in the pop-up's own row (DEV-2) and draws "Only changed services" in the lane's own row. Both rows are left out of
// the picture, so what is compared is the card under them.
// The picture is the card and the command line fold (and the keyboard note), on both sides: a region is looked for inside the container,
// so the container itself cannot be one.
const regions = { note: 'p.kbd', card: 'section.card', cmd: 'details.cmd' };
const container = (selector, covers) => [{ key: 'services', title: 'Windows services', selector, covers, regions }];
const scope = { proto: '#cpb', built: '[data-testid="bb-services"]' };

// The app's first-visit tour can open late on a slow machine (the hosted Windows runner): before every built step and after it settles it is
// closed if it is open, so it never covers the lane or takes a click. It is not part of the compared lane on either side.
// Mark the tour as seen for every Blackbox the app lists, in the app's own memory (unravis.bbCharts.<id>: tourSeen with the first reading's
// time), so it does not open by itself at all. The closing below stays for a tour that opens anyway.
async function tourSeenForAll(page) {
  await page.evaluate(async () => {
    try {
      const res = await fetch('/api/blackbox', { credentials: 'same-origin', headers: { 'X-Audit-Token': sessionStorage.getItem('unravis.session') ?? '' } });
      const seen = [];
      const walk = (v) => {
        if (Array.isArray(v)) { v.forEach(walk); return; }
        if (!v || typeof v !== 'object') return;
        if (typeof v.id === 'string' && typeof v.facts?.firstSample === 'string') seen.push([v.id, v.facts.firstSample]);
        Object.values(v).forEach(walk);
      };
      walk(await res.json());
      for (const [id, first] of seen) {
        const key = 'unravis.bbCharts.' + id;
        let record = {};
        try { record = JSON.parse(localStorage.getItem(key) ?? '{}') ?? {}; } catch { record = {}; }
        localStorage.setItem(key, JSON.stringify({ ...record, tourSeen: { recordingStart: first } }));
      }
    } catch { /* the closing below still covers it */ }
  });
}

async function skipTour(page) {
  const tour = page.locator('section.tour-pop[role="dialog"]');
  if (await tour.isVisible().catch(() => false)) await tour.getByRole('button', { name: 'Skip tour' }).click().catch(() => {});
}
const covers = { proto: '#cpb > .tools', built: '[data-testid="bb-services"] > .tools' };

const OPENS_ELSEWHERE = 'It opens another part of the app (the Windows events of What happened, or the Blackbox status pop-up); the prototype only writes a note. tools/e2e/specs/bb-services-lane.spec.ts presses it (BL-1008-01, BL-1008-06).';
const skipNames = {
  'Open Blackbox status': OPENS_ELSEWHERE,
  Copy: 'The clipboard answer depends on the browser\'s permission, not on the screen. tools/e2e/specs/bb-services-lane.spec.ts BL-1008-02 presses it.'
};
// "Windows events near 13:02" carries its time, so it is matched by its words.
const skipControls = new Proxy(skipNames, {
  get: (target, name) => (typeof name === 'string' && /^Windows events near (\d\d:\d\d|<time>)$/.test(name) ? OPENS_ELSEWHERE : target[name]),
  ownKeys: (target) => [...Reflect.ownKeys(target), 'Windows events near <time>'],
  getOwnPropertyDescriptor: (target, name) => (name === 'Windows events near <time>' ? { value: OPENS_ELSEWHERE, enumerable: true, configurable: true } : Reflect.getOwnPropertyDescriptor(target, name))
});

/** The lane at the top of its scrolling body, the same way on both sides, with no focus ring left by a scripted click. */
async function front(page, side, keyboard) {
  await page.evaluate(({ selector, keyboard }) => {
    const lane = document.querySelector(selector);
    if (!keyboard) document.activeElement?.blur();
    lane?.scrollIntoView({ block: 'start', behavior: 'instant' });
    // The pop-up's rows above the lane can leave it a fraction of a pixel off the pixel grid (496.98 px), so every edge in it is
    // smoothed differently from the prototype's. The lane is moved by that fraction, never more, so both are drawn on whole pixels.
    if (lane) {
      const top = lane.getBoundingClientRect().top, off = top - Math.round(top);
      if (Math.abs(off) > 0.001) lane.style.transform = 'translateY(' + -off + 'px)';
    }
  }, { selector: scope[side], keyboard });
}

// The prototype's panel scrolls its body inside the window, between its own header, tool row and footer; the pop-up scrolls its own,
// taller body. In a 900 px window the same card is then cut at different places on the two sides, and the picture compares the cut,
// not the lane. Both sides are drawn in a window of the same width and TALL px high, so the whole card shows on both and is compared
// whole. The width, and so every layout rule, is the viewport's own. 1800, not 1600: on Windows, with the timeline lanes open above it,
// the gaps card's last 8 px reached the pop-up's bottom edge in a 1600 px window (one state, light at 1440).
const TALL = 1800;
async function tall(page) {
  const size = page.viewportSize();
  if (size && size.height !== TALL) await page.setViewportSize({ width: size.width, height: TALL });
}

export const hooks = {
  containers: { proto: container(scope.proto, covers.proto), built: container(scope.built, covers.built) },
  reusePrototypePage: true,
  formScripts: [],
  skipControls,
  // A details box, the help or a fold is compared, then closed again by the next path; only a grouped mark's details (Zoom to) and the
  // help (More) are walked one step further.
  leaf: (snapshot, pending) => {
    const path = pending.path ?? [];
    if (path.length >= 2) return true;
    if (!path.length) return false;
    const name = path[path.length - 1].name ?? '';
    return !/^\d+ changes, /.test(name) && name !== 'About Windows services';
  },
  async preparePrototype(page) {
    await page.route(/^https?:/, (route) => route.abort('blockedbyclient'));
  },
  async setupPrototype(page, fixture) {
    await tall(page);
    await page.reload({ waitUntil: 'load' });
    // The prototype's charts panel stands in for the app's charts pop-up, a dialog: it is named one, so both sides read as a dialog. The
    // panel is drawn again on every change, so the role is set again each time.
    await page.evaluate(() => {
      const name = () => document.querySelectorAll('section.cp:not([role])').forEach((node) => node.setAttribute('role', 'dialog'));
      name();
      new MutationObserver(name).observe(document.body, { childList: true, subtree: true });
    });
    await page.locator('#stbtn').click();
    await page.locator(`[data-state="${fixture.state}"]`).click();
    if (fixture.range && fixture.range !== '6h') await page.locator('[data-act="range"]').filter({ hasText: PROTO_RANGE[fixture.range] }).click();
    await page.evaluate((theme) => {
      document.documentElement.dataset.theme = theme;
      document.querySelector('#proto').hidden = true; // the toolbar chooses the fixture, it is not the screen
    }, fixture.theme ?? 'dark');
    await page.waitForTimeout(50);
    await front(page, 'proto', fixture.state === 'keyboard');
  },
  async setupBuilt(page, fixture) {
    await tall(page);
    await page.addInitScript((theme) => {
      localStorage.setItem('unravis.theme', theme);
      localStorage.setItem('unravis.timeZone', 'london');
      localStorage.setItem('unravis.bbCharts.intro', 'hidden');
    }, fixture.theme ?? 'dark');
    await configureBuilt(page, fixture);
  },
  async openBuilt(page, fixture) {
    const direct = page.getByRole('button', { name: 'Blackbox', exact: true });
    const more = page.getByRole('button', { name: 'More', exact: true });
    await direct.or(more).filter({ visible: true }).first().waitFor({ timeout: 10000 });
    if (await direct.isVisible()) { if (await direct.getAttribute('aria-expanded') !== 'true') await direct.click(); }
    else {
      await more.click();
      await page.getByRole('menuitem', { name: 'Blackbox', exact: true }).click();
    }
    await tourSeenForAll(page);
    await page.getByRole('button', { name: 'Open charts: web-a', exact: true }).click();
    const charts = page.locator('dialog.bbc[open]');
    await charts.locator('[data-bbc-preset]').filter({ hasText: BUILT_RANGE[fixture.range ?? '6h'] }).first().click();
    await charts.getByRole('button', { name: 'What happened', exact: true }).click();
    const tour = page.locator('section.tour-pop[role="dialog"]');
    if (await tour.waitFor({ state: 'visible', timeout: 1500 }).then(() => true, () => false)) await tour.getByRole('button', { name: 'Skip tour' }).click();
    await charts.locator(scope.built).waitFor({ timeout: 10000 });
    if (fixture.state !== 'loading') await waitQuiet(page);
    // On a slow machine (the hosted Windows runner) the app's first-visit tour can open after the wait above: close it once the
    // page is quiet too, so it never covers the lane or takes a click.
    await skipTour(page);
    if (fixture.state === 'changes') await charts.locator('[data-testid="bb-services-changes"]').click();
    if (fixture.state === 'command-line') await charts.locator('[data-testid="bb-services-cmd"]').click();
    if (fixture.state === 'keyboard') {
      // The prototype's Keyboard state: the first service name reached by the keyboard.
      await charts.locator('[data-testid="bb-services-row"]').first().focus();
      await page.keyboard.press('Shift+Tab');
      await page.keyboard.press('Tab');
    }
    await front(page, 'built', fixture.state === 'keyboard');
  },
  // A mark is named by its first change, and marks closer than 24 px join, which depends on the bar's width; the zoom of a grouped mark is
  // narrower on a phone, and a long name is cut to fit. Where the path's control is not there at this width, the one that holds the same
  // change is pressed (the latest mark of that service starting at or before it), "Zoom to ..." is the one in the open details, and a cut
  // name is the row whose whole name has the same start and end. The same rule runs on both sides.
  async resolveStep(page, side, fixture, step, scopeLocator) {
    if (side === 'built') await skipTour(page);
    if (step.role !== 'button' || await scopeLocator.getByRole('button', { name: step.name, exact: true }).count()) return undefined;
    const mark = 'data-gate-resolved';
    const found = await page.evaluate(({ sel, name, mark }) => {
      document.querySelectorAll('[' + mark + ']').forEach((n) => n.removeAttribute(mark));
      const root = document.querySelector(sel);
      if (!root) return false;
      const shown = (node) => node.checkVisibility({ checkOpacity: true, checkVisibilityCSS: true });
      let hit = null;
      if (/^Zoom to /.test(name)) hit = [...root.querySelectorAll('.tip button')].find((b) => shown(b) && /^Zoom to /.test(b.textContent.trim()));
      else if (name.includes('…') && !/ at \d\d:\d\d:\d\d$|, from \d\d:\d\d:\d\d$/.test(name)) {
        const [head, tail] = name.split('…');
        hit = [...root.querySelectorAll('.sv-lab')].find((b) => shown(b) && (b.getAttribute('title') ?? '').startsWith(head) && (b.getAttribute('title') ?? '').endsWith(tail));
      } else {
        const read = (label) => { const g = /^\d+ changes, (.+), from (\d\d:\d\d:\d\d)$/.exec(label); if (g) return [g[1], g[2]]; const o = /^(.+?): .+ at (\d\d:\d\d:\d\d)$/.exec(label); return o ? [o[1], o[2]] : null; };
        const want = read(name);
        if (want) hit = [...root.querySelectorAll('.bar .mk')].filter(shown).map((b) => ({ b, at: read(b.getAttribute('aria-label') ?? '') }))
          .filter((x) => x.at && x.at[0] === want[0] && x.at[1] <= want[1]).sort((a, b) => (a.at[1] < b.at[1] ? 1 : -1))[0]?.b ?? null;
      }
      if (hit) hit.setAttribute(mark, '');
      return !!hit;
    }, { sel: scope[side], name: step.name, mark });
    return found ? scopeLocator.locator('[' + mark + ']').first() : undefined;
  },
  // In the Keyboard fixture the focus ring is part of the picture, and a person there works the lane with the keyboard: each control is
  // focused and pressed with Enter, on both sides. (Elsewhere the prototype side is pressed by script and the built side by the mouse.)
  async click(page, side, fixture, step, item) {
    if (fixture.state !== 'keyboard') return false;
    const ok = await item.evaluateAll(([node]) => !!node?.checkVisibility({ checkOpacity: true, checkVisibilityCSS: true }) && !node.matches(':disabled'));
    if (!ok) return false;
    await item.focus();
    await page.keyboard.press('Enter');
    return true;
  },
  async settle(page, side) {
    if (side === 'built') { await page.waitForTimeout(250); await waitQuiet(page); await skipTour(page); }
    // After "Try again" both sides read again (the prototype for 700 ms) before they say what happened.
    const loading = side === 'built' ? '[data-testid="bb-services-loading"]' : '#cpb section[aria-label="Loading"]';
    await page.locator(loading).waitFor({ state: 'detached', timeout: 8000 }).catch(() => {});
    await page.waitForTimeout(50);
  },
  screenId: (screen) => screen.title
};
