// Fidelity gate of "Find the cause" (BL-1178): prototype docs/prototypes/blackbox-investigate/index.html, layout A ("beside the charts",
// the layout the owner approved), against the third tab of the built Charts pop-up. Layouts B and C are not built and not compared: the
// prototype toolbar that picks them is hidden. See README.md for how to run it and for what it does not compare.
import { waitQuiet } from '../../gate/driver.mjs';
import { HOST, configureBuilt, finishReading, plexFaces, protoPath as file } from './built-fixtures.mjs';
import { deviations } from './deviations.mjs';

export { deviations };
export const slug = 'blackbox-investigate';
// Owner approval of the review scope for BL-1178 only (2 Jan 2027, submission 219d57c7-eea4-4527-937c-a20e5b90ed84, "Look at a sample").
export const reviewScopeApproved = true;

// The owner's accepted deviations (deviations.mjs) are masked regions: every selector a deviation lists is hidden on BOTH sides,
// identically, for the structural snapshot and the picture alike. Everything outside the masks is still compared and still fails.
// A style rule, not one-time hidden attributes, because the page draws the masked elements again. The rule is a style sheet made by
// script: the app's own rules for a page (style-src 'self') refuse a style element that is added to it.
async function maskAcceptedRegions(page) {
  const mask = deviations.flatMap((deviation) => deviation.mask ?? []).join(', ');
  if (!mask) return;
  await page.evaluate((rule) => {
    const sheet = new CSSStyleSheet();
    sheet.replaceSync(rule);
    document.adoptedStyleSheets = [...document.adoptedStyleSheets, sheet];
  }, mask + '{display:none!important}');
}
export const protoPath = file;

/** The states of the prototype toolbar, per screen (SITS in the prototype). */
// The toolbar's fourth screen, "Blackbox status", is not a fixture: the prototype draws that window as a stub ("this window is not
// redrawn. In the app it stays as it is today.", SPEC.md "Simulated"); the window is a screen of the blackbox-status prototype.
export const sits = {
  charts: ['first', 'found', 'quiet', 'sqloff', 'locked', 'partial', 'stale', 'toolong', 'order', 'loading', 'failed'],
  happened: ['events', 'old', 'none'],
  details: ['paths', 'nopaths']
};
// "Events with sources" is also opened with every row listed ("Show N more" pressed on both sides): that button is beside the table,
// not in it, so the walk of the table alone never presses it.
export const fixtures = () => [
  ...Object.entries(sits).flatMap(([screen, list]) => list.map((sit) => ({ screen, sit }))),
  { screen: 'happened', sit: 'events', rows: 'all' }
];

// The side column with the three tabs is the screen: the same element on both sides. The rest of Charts (header, range and view buttons,
// the charts themselves) belongs to the blackbox-status prototype and is drawn in this prototype only "to place" the new part.
// What happened and Server details are approved screens of their own, and the prototype draws "just enough of each screen to place"
// its additions (SPEC.md), so the screen compared there is the addition itself: the Windows events table (or the sentence that says there
// are none), and the files fold of Server details (or its "Not read" line). The same element on both sides.
// The parts of the column, for the picture check: the tabs and every part under them. One name per part on both sides, so the two
// pictures cover the same things. (A region is the first element its selector finds inside the container.)
const PARTS = 12;
const parts = (selector) => Object.fromEntries(Array.from({ length: PARTS }, (_, i) => ['part' + (i + 1), selector(i + 1)]));
// The parts of the two additions, for the picture check (a region is found inside its container, so the container itself is no region;
// the two one-line containers, "No events" and "Not read", have no part inside them: they are compared by their text and by their
// own style and size, `own`, because the gate otherwise reads the style of the elements inside a container only).
const EVENTS = { head: 'thead', rows: 'tbody' };
const FILES = { summary: ':scope > summary', top: ':scope > p', found: ':scope > ul', unread: ':scope > details:nth-of-type(1)', missing: ':scope > details:nth-of-type(2)' };
const containers = {
  proto: [
    { key: 'files', title: 'Logs and settings files', selector: '.sd:not(.stub) details[data-fold="paths"]', regions: FILES },
    { key: 'notread', title: 'Logs and settings files: not read', selector: '.sd:not(.stub) h4 + p', own: true, regions: {} },
    { key: 'details', title: 'Server details', selector: '.sd:not(.stub)', screenTitle: 'h2', regions: { head: '.sd-head', body: '.sd-body' } },
    { key: 'events', title: 'Windows events', selector: '.bbc-main.wide table.bbc-list-table', regions: EVENTS },
    { key: 'noevents', title: 'Windows events: none', selector: '.bbc-main.wide .bbc-chart-area > h3.bbc-h + p.bbc-note', own: true, regions: {} },
    { key: 'cause', title: 'Find the cause', selector: '.bbc .bbc-side', regions: { tabs: '.bbc-tabs', ...parts((n) => '.bbc-tabs ~ :nth-child(' + (n + 1) + ')') } },
    { key: 'charts', title: 'Charts', selector: '.bbc', screenTitle: 'h2', regions: { window: ':scope' } },
    { key: 'status', title: 'Blackbox status', selector: '.sd.stub', screenTitle: 'h2', regions: { window: ':scope' } }
  ],
  built: [
    { key: 'files', title: 'Logs and settings files', selector: 'dialog.sd[open] details.sd-files', regions: FILES },
    { key: 'notread', title: 'Logs and settings files: not read', selector: 'dialog.sd[open] h4 + p', own: true, regions: {} },
    { key: 'details', title: 'Server details', selector: 'dialog.sd[open]', screenTitle: 'h2', regions: { head: '.sd-head', body: '.sd-body' } },
    { key: 'events', title: 'Windows events', selector: 'dialog.bbc[open] table.bbc-events', regions: EVENTS },
    { key: 'noevents', title: 'Windows events: none', selector: 'dialog.bbc[open] details.bbc-extra:has(#bbc-win-title) > summary + p.bbc-note + p.bbc-note', own: true, regions: {} },
    { key: 'cause', title: 'Find the cause', selector: 'dialog.bbc[open] .bbc-side', regions: { tabs: '.bbc-tabs', ...parts((n) => '[data-bbc-cause] > :nth-child(' + n + ')') } },
    { key: 'charts', title: 'Charts', selector: 'dialog.bbc[open]', screenTitle: 'h2', regions: { window: ':scope' } },
    { key: 'status', title: 'Blackbox status', selector: 'dialog[open]', last: true, screenTitle: 'h2', regions: { window: ':scope' } }
  ]
};

/** The Custom range form's date and time box (StampField): a date box, then hour and minute lists. */
async function setStamp(group, day, time) {
  const date = group.locator('input').first();
  await date.fill(day);
  await date.blur();
  const [hour, minute] = time.split(':');
  const lists = group.locator('select');
  await lists.nth(0).selectOption(String(Number(hour)));
  await lists.nth(1).selectOption(String(Number(minute)));
}

/** Types the two times of "Find the cause", as a person does. */
async function typeTimes(cause, [from, to]) {
  await cause.locator('[data-cause-from]').fill(from);
  await cause.locator('[data-cause-to]').fill(to);
}

/**
 * Where each state starts in the app: the range (a range button, or Custom with its two times, as the prototype state has it), the
 * times typed in the two boxes, and whether "Check this time" is pressed.
 */
const hour = { range: 'Last hour', times: ['14:05', '14:30'], check: true };
const entry = {
  first: { range: 'Last hour' },
  found: hour, sqloff: hour, locked: hour, partial: hour, loading: hour, failed: hour,
  // The prototype shows 09:00 to 10:00 here and checks 09:05 to 09:30.
  quiet: { custom: [['2026-12-25', '09:00'], ['2026-12-25', '10:00']], times: ['09:05', '09:30'], check: true },
  // The prototype still shows 14:00 to 15:00 after the recorder stopped at 11:39, and checks all of it.
  stale: { custom: [['2026-12-25', '14:00'], ['2026-12-25', '15:00']], check: true },
  // The prototype shows the last 7 days and checks all of it.
  toolong: { custom: [['2026-12-18', '15:00'], ['2026-12-25', '15:00']], check: true },
  // The prototype had an answer for 14:05 to 14:30 before the two times were typed the wrong way round.
  order: { ...hour, then: ['14:30', '14:05'] }
};

// The steps that change the range the charts show (the prototype's `moved`).
const RANGE_STEPS = new Set(['Last 15 min', 'Last hour', 'Last 6 hours', 'Last 24 hours', 'Last 7 days', 'Show this range']);
// The steps that read again, which leave a staged "Read failed".
const READ_STEPS = new Set(['Try again', 'Check this time', 'Check again', 'Swap them']);
const FAILED_THEN_RANGE = 'The prototype leaves its staged "Read failed" when the range changes and shows an answer nobody asked for; the app keeps saying the read failed until "Try again"';
/** True when a staged "Read failed" is still on screen at a change of range. */
const failedAtRangeChange = (fixture, steps) => {
  if (fixture.sit !== 'failed') return false;
  const names = steps.map((step) => step.name);
  const range = names.findIndex((name) => RANGE_STEPS.has(name)), read = names.findIndex((name) => READ_STEPS.has(name));
  return range >= 0 && (read < 0 || range < read);
};

// Both sides are pictured in a window tall enough to hold the whole column, so nothing is scrolled out of the picture. The Charts
// header above the column is taller in the app than in the prototype (it is today's header, which this prototype does not redraw),
// so in a short window the two columns would be cut at different places and the picture check would compare the cuts.
const TALL = 2600;
const tall = async (page) => { const size = page.viewportSize(); if (size && size.height !== TALL) await page.setViewportSize({ width: size.width, height: TALL }); };
// A click can leave a column scrolled (a browser keeps the pressed control in view); both sides are pictured from the top.
const toTop = (page) => page.evaluate(() => {
  for (let node = document.querySelector('dialog[open] .bbc-side, .bbc .bbc-side, dialog.sd[open] .sd-body, .sd .sd-body'); node; node = node.parentElement) if (node.scrollTop) node.scrollTop = 0;
});

/** A guided tour opens by itself the first time a view is opened: a person presses "Skip tour" first. */
async function skipTour(page, wait = 1500) {
  const tour = page.locator('section.tour-pop[role="dialog"]');
  if (await tour.waitFor({ state: 'visible', timeout: wait }).then(() => true, () => false)) await tour.getByRole('button', { name: 'Skip tour' }).click();
}

// The column starts on a whole pixel on both sides. What stands above it (the header and the bar of Charts) is not compared and is
// taller in the app, and its text lines are a fraction of a pixel high, so the column would start at 154.17 px on one side and at
// 436.91 px on the other: the same one-pixel lines would then be drawn over different pixel rows, which the picture check counts.
const wholePixel = (page) => page.evaluate(() => {
  const main = document.querySelector('dialog[open] .bbc-side, .bbc .bbc-side')?.closest('.bbc-main');
  if (!main) return;
  main.style.marginTop = '';
  const top = main.getBoundingClientRect().top, gap = Math.ceil(top) - top;
  if (gap > 0.001) main.style.marginTop = gap + 'px';
});

const rest = (page) => page.evaluate(() => { document.activeElement?.blur(); });

export const hooks = {
  containers,
  reusePrototypePage: true,
  // London time on both sides, as the prototype names it under the boxes ("London time (GMT+0)").
  captureContext: () => ({ timezoneId: 'Europe/London' }),
  // Every mistake is typed once, on the first-time screen. Elsewhere the boxes get the time most states already hold, so a fixture does
  // not walk a second answer that another fixture already walks ("From after To" over an answer is the fixture `order`).
  formScripts: [
    { name: 'Slow time', cases: { valid: { From: '14:05', To: '14:30' } } },
    {
      name: 'Slow time, mistakes', when: (screen) => screen.title === 'When was it slow?',
      cases: {
        order: { From: '14:30', To: '14:05' },
        bad: { From: 'half past two', To: '14:05' },
        outside: { From: '11:00', To: '11:30' },
        empty: { From: '', To: '' }
      }
    }
  ],
  repeatFormActions: () => true,
  // "Use the last 24 hours" and then a checked time is a longer honest path than the default eight steps.
  depthFor: (fixture) => fixture.sit === 'toolong' ? 14 : undefined,
  // A hand-off to a screen that has its own fixtures is compared, not walked again from every state that reaches it.
  leaf(snapshot, pending) {
    const names = new Set(pending.path.map((step) => step.name));
    const came = (...list) => list.some((name) => names.has(name));
    return ['events', 'noevents'].includes(snapshot.screen) && came('See Windows events') ||
      ['files', 'notread'].includes(snapshot.screen) && came('Where are the logs?', 'Open Server details');
  },
  skipControls: {
    Counters: 'The Counters tab is a screen of the blackbox-status prototype; this prototype draws a stub of it.',
    'Busiest programs': 'The Busiest programs tab is a screen of the blackbox-status prototype; this prototype draws a stub of it.',
    'What to record': 'The prototype button only shows a "Prototype only" note. In the app it closes the charts and opens What to record, a screen of the blackbox-status gate; tools/e2e/specs/bl1178-find-the-cause.spec.ts presses it.',
    'Open Busiest programs': 'The button opens the Busiest programs tab, a screen of the blackbox-status prototype; this prototype draws a stub of it. tools/e2e/specs/bl1178-find-the-cause.spec.ts presses it and its way back.',
    'Open Blackbox status': 'The button closes the charts and shows the Blackbox status window, a screen of the blackbox-status prototype; this prototype draws a stub of it (SPEC.md, "Simulated"). tools/e2e/specs/bl1178-find-the-cause.spec.ts presses it.'
  },
  async preparePrototype(page) {
    await page.route(/^https?:/, (route) => route.abort('blockedbyclient'));
    // The font the prototype names, from the app's own files (built-fixtures.mjs, plexFaces).
    await page.addInitScript((css) => {
      const add = () => { const style = document.createElement('style'); style.textContent = css; document.head.append(style); };
      if (document.head) add(); else document.addEventListener('DOMContentLoaded', add);
    }, plexFaces());
  },
  async setupPrototype(page, fixture) {
    await tall(page);
    const hash = `#screen=${fixture.screen}&layout=A&state=${fixture.sit}&theme=${fixture.theme ?? 'dark'}`;
    await page.goto(new URL(hash, page.url()).href, { waitUntil: 'load' });
    await page.reload({ waitUntil: 'load' });
    await maskAcceptedRegions(page);
    // The toolbar chooses the fixture and the layout; it is not the screen.
    await page.evaluate(() => { document.querySelector('#p-screen').parentElement.hidden = true; dispatchEvent(new Event('resize')); });
    await page.evaluate(() => document.fonts.ready);
    await page.waitForTimeout(90);
    if (fixture.rows === 'all') {
      await page.locator('[data-act="evmore"]').click();
      await page.waitForTimeout(90);
    }
    await rest(page);
    await toTop(page);
    await wholePixel(page);
  },
  unreproducible: (fixture, steps = []) => failedAtRangeChange(fixture, steps) ? FAILED_THEN_RANGE : undefined,
  async setupBuilt(page, fixture) {
    await tall(page);
    await page.addInitScript((theme) => { localStorage.setItem('unravis.theme', theme); localStorage.setItem('unravis.timeZone', 'london'); }, fixture.theme ?? 'dark');
    await configureBuilt(page, fixture);
  },
  async openBuilt(page, fixture) {
    await maskAcceptedRegions(page);
    const direct = page.getByRole('button', { name: 'Blackbox', exact: true });
    const more = page.getByRole('button', { name: 'More', exact: true });
    await direct.or(more).filter({ visible: true }).first().waitFor({ timeout: 10000 });
    if (await direct.isVisible()) await direct.click();
    else {
      await more.click();
      await page.getByRole('menuitem', { name: 'Blackbox', exact: true }).click();
    }
    if (fixture.screen === 'details') {
      // Server details is reached from the status window of the Blackbox, as today.
      await page.getByRole('button', { name: 'Open status: ' + HOST, exact: true }).click();
      await page.locator('dialog[open]').last().getByRole('button', { name: 'Server details', exact: true }).click();
      await page.locator('dialog.sd[open] .sd-body[aria-busy="false"]').waitFor({ timeout: 10000 });
      await waitQuiet(page);
      await rest(page);
      return;
    }
    await page.getByRole('button', { name: 'Open charts: ' + HOST, exact: true }).click();
    const charts = page.locator('dialog.bbc[open]');
    await charts.locator('canvas').first().waitFor({ timeout: 10000 });
    // A guided tour opens by itself the first time, and the help strip is open: a person closes both first.
    await skipTour(page);
    const gotIt = charts.getByRole('button', { name: 'Got it' });
    if (await gotIt.isVisible()) await gotIt.click();
    if (fixture.screen === 'happened') {
      // The prototype opens What happened on the last hour. In the app the Windows events are a fold of that view, closed at first.
      await charts.getByRole('button', { name: 'Last hour', exact: true }).click();
      await charts.getByRole('button', { name: 'What happened', exact: true }).click();
      await skipTour(page);
      await waitQuiet(page);
      const fold = charts.locator('details.bbc-extra:has(#bbc-win-title)');
      await fold.locator('> summary').click();
      if (fixture.rows === 'all') await fold.locator('[data-testid="bb-events-more"]').click();
      await waitQuiet(page);
      await rest(page);
      await toTop(page);
    await wholePixel(page);
      return;
    }
    const start = entry[fixture.sit];
    if (start.custom) {
      await charts.locator('[data-bbc-custom]').click();
      await setStamp(charts.locator('[data-bbc-range-from]'), ...start.custom[0]);
      await setStamp(charts.locator('[data-bbc-range-to]'), ...start.custom[1]);
      await charts.locator('[data-bbc-range-show]').click();
    } else await charts.getByRole('button', { name: start.range, exact: true }).click();
    await waitQuiet(page);
    const tab = charts.locator('[data-bbc-tab="cause"]');
    // On a phone the app folds the list of counters away: its button in the bar opens the list, where the three tabs are.
    if (!await tab.isVisible()) await charts.locator('[data-bbc-side-toggle]').click();
    await tab.click();
    const cause = charts.locator('[data-bbc-cause]');
    await cause.waitFor({ timeout: 10000 });
    if (start.times) await typeTimes(cause, start.times);
    if (start.check) await cause.locator('[data-cause-check]').click();
    if (start.then) {
      await waitQuiet(page);
      await typeTimes(cause, start.then);
      await cause.locator('[data-cause-check]').click();
    }
    await waitQuiet(page, 120, fixture.sit === 'loading' ? 600 : 5000);
    await rest(page);
    await toTop(page);
    await wholePixel(page);
  },
  async click(page, side, fixture, step) {
    // "Try again" and "Stop" leave the staged state in the prototype (its `retry` and `cancel`): the next read is answered in full.
    if (side === 'built' && (step.name === 'Try again' || step.name === 'Stop')) page.__left = true;
    if (side === 'built' && step.name === 'Try again') page.__retried = true;
    // A reading that still hangs ends when the range changes, as the prototype's staged "Reading" does.
    if (side === 'built' && RANGE_STEPS.has(step.name)) await finishReading(page);
    return false;
  },
  async settle(page, side, step) {
    if (side === 'built') await waitQuiet(page, 120, 1500);
    // "See Windows events" opens What happened, where the tour opens by itself the first time.
    if (side === 'built' && step?.name === 'See Windows events') await skipTour(page);
    else await page.waitForTimeout(90); // the prototype redraws its charts 60 ms after a change of size
    await rest(page);
    await toTop(page);
    await wholePixel(page);
  },
  screenId: (screen) => screen.screen
};
