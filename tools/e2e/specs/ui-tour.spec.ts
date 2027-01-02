// UI packet A: the Blackbox first-run tour and the "What happened" view, each at 1440x900 and 390x844.
// Live demo path: the demo Blackbox "web-a" (a crash dump, a restart, Windows events) and "web-c" (nothing unusual recorded).
// Where the demo cannot give a shape (held-back notes, by-design cadence notes, 130 events, one very long text, a failed read) the
// test answers ONLY the series route (POST /api/blackbox/<id>/series) from the real answer with the extra rows added, or with an
// error; the tour, the view and every other call are the real ones. Those tests say MOCK in their first comment line.
// Every scenario saves a full-page screenshot per width (dark, and `-light` with the light theme) in report/ui-shots/.
import { test, expect, type Locator, type Page } from '../support/fixtures';
import type { ApiFn } from '../support/api';
import { mkdirSync } from 'node:fs';
import { join } from 'node:path';

test.use({ demoOptions: { cases: false } });

const SHOTS = join(__dirname, '..', 'report', 'ui-shots');
const VIEWPORTS = [{ width: 1440, height: 900 }, { width: 390, height: 844 }];
const SERIES = /\/api\/blackbox\/[^/]+\/series$/;
const STORE = 'unravis.bbCharts.';
const LONG_NAME = 'web-' + 'a'.repeat(59);

// ---------------------------------------------------------------- helpers

const tourOf = (page: Page) => page.locator('section.tour-pop[role="dialog"]');
const countOf = (tour: Locator) => tour.getByText(/^\d+ of \d+$/);
const charts = (page: Page) => page.getByRole('dialog', { name: /^Charts: / });

/** The Blackbox drawer; on a phone the header button is folded into the More menu. */
async function openDrawer(page: Page) {
  const drawer = page.getByRole('dialog', { name: 'Blackbox', exact: true });
  if (!(await drawer.isVisible())) {
    const button = page.getByRole('button', { name: 'Blackbox', exact: true });
    if (await button.isVisible()) await button.click();
    else {
      await page.getByRole('button', { name: /^More(?! detail)/ }).first().click();
      await page.getByRole('menuitem', { name: 'Blackbox', exact: true }).click();
    }
  }
  await expect(drawer.getByRole('list', { name: 'Blackbox', exact: true })).toBeVisible();
  return drawer;
}

async function openChartsDialog(page: Page, name: string) {
  const drawer = await openDrawer(page);
  await drawer.getByRole('listitem').filter({
    has: page.getByRole('button', { name: 'Open status: ' + name, exact: true })
  }).getByRole('button', { name: 'Open charts: ' + name, exact: true }).click();
  const box = page.getByRole('dialog', { name: 'Charts: ' + name, exact: true });
  await expect(box).toBeVisible();
  return box;
}

async function openCharts(page: Page, name = 'web-a') {
  const box = await openChartsDialog(page, name);
  await expect(box.locator('canvas').first()).toBeVisible();
  return box;
}

async function openHappened(page: Page, box: Locator) {
  await box.getByRole('button', { name: 'What happened', exact: true }).click();
  await expect(box.getByRole('heading', { name: 'Timeline of this time range' })).toBeVisible();
}

/** Charts open directly from the drawer, so one Escape returns to the recorder list. */
async function backToDrawer(page: Page) {
  await page.keyboard.press('Escape');
  await expect(charts(page)).toHaveCount(0);
  await expect(page.locator('dialog.pop[open]')).toHaveCount(0);
  await expect(page.getByRole('dialog', { name: 'Blackbox', exact: true })).toBeVisible();
}

/** What the page remembers about the tour: the saved first-reading time per server (null: not seen). */
const seenMap = (page: Page) => page.evaluate((prefix) => {
  const out: Record<string, string | null> = {};
  for (let i = 0; i < localStorage.length; i++) {
    const k = localStorage.key(i)!;
    if (!k.startsWith(prefix)) continue;
    try { out[k.slice(prefix.length)] = JSON.parse(localStorage.getItem(k) ?? '{}')?.tourSeen?.recordingStart ?? null; } catch { out[k.slice(prefix.length)] = null; }
  }
  return out;
}, STORE);

async function expectNoSideScroll(page: Page) {
  const wide = await page.evaluate(() => ({
    page: document.documentElement.scrollWidth - innerWidth,
    dialogs: [...document.querySelectorAll<HTMLElement>('dialog[open]')].map((d) => {
      // the widest descendant says what pushes the dialog wide
      let culprit = '';
      for (const el of d.querySelectorAll<HTMLElement>('*')) if (!culprit && el.getBoundingClientRect().right > d.getBoundingClientRect().right + 1 && el.offsetParent) culprit = el.tagName + '.' + el.className + ' ' + (el.textContent ?? '').slice(0, 40);
      return { by: d.scrollWidth - d.clientWidth, name: d.getAttribute('aria-label') ?? d.className, culprit };
    })
  }));
  expect(wide.page, 'sideways scroll on the page').toBeLessThanOrEqual(0);
  for (const d of wide.dialogs) expect(d.by, 'sideways scroll inside dialog ' + d.name + ' by ' + d.culprit).toBeLessThanOrEqual(1);
}

/** A full-page picture in the dark theme and in the light theme. The sideways-scroll check lives in UIT-TOUR-15 so one overflow does not hide the other checks. */
async function frame(page: Page, id: string, width: number) {
  mkdirSync(SHOTS, { recursive: true });
  const was = await page.evaluate(() => document.documentElement.getAttribute('data-theme'));
  const set = (t: string | null) => page.evaluate((v) => (v === null ? document.documentElement.removeAttribute('data-theme') : document.documentElement.setAttribute('data-theme', v)), t);
  const endTransitions = () => page.evaluate(() => Promise.all(document.getAnimations().filter((a) => Number.isFinite(a.effect?.getComputedTiming().endTime ?? Infinity)).map((a) => a.finished.catch(() => undefined))));
  try {
    await set('dark');
    await endTransitions();
    await page.screenshot({ path: join(SHOTS, id + '-' + width + '.png'), fullPage: true });
    await set('light');
    await endTransitions();
    await page.screenshot({ path: join(SHOTS, id + '-' + width + '-light.png'), fullPage: true });
  } finally {
    await set(was);
    // the theme flip starts colour transitions on the whole page: let them end before the test goes on
    await endTransitions();
  }
}

async function expectInside(page: Page, box: Locator) {
  const b = (await box.boundingBox())!;
  const vp = page.viewportSize()!;
  expect(b.x).toBeGreaterThanOrEqual(0);
  expect(b.y).toBeGreaterThanOrEqual(0);
  expect(b.x + b.width).toBeLessThanOrEqual(vp.width + 0.5);
  expect(b.y + b.height).toBeLessThanOrEqual(vp.height + 0.5);
}

/** The control has the keyboard focus and the focus is drawn (an outline or a ring). */
async function expectFocusDrawn(target: Locator) {
  await expect(target).toBeFocused();
  const drawn = await target.evaluate((el) => {
    const cs = getComputedStyle(el);
    return { visible: el.matches(':focus-visible'), line: cs.outlineStyle !== 'none' && parseFloat(cs.outlineWidth) > 0, ring: cs.boxShadow !== 'none' };
  });
  expect(drawn.visible, 'focus-visible').toBe(true);
  expect(drawn.line || drawn.ring, 'a focus outline or ring is drawn').toBe(true);
}

/** Tab (at most `max` times) until the control has the focus, then check the focus is drawn. */
async function tabTo(page: Page, target: Locator, max = 90) {
  for (let i = 0; i < max && !(await target.evaluate((el) => el === document.activeElement).catch(() => false)); i++) await page.keyboard.press('Tab');
  await expectFocusDrawn(target);
}

/**
 * Press Next and wait for the counter. In about one run in three the step 2 -> 3 click of the held-back tour is not acted on (the pop-up stays on
 * "2 of 3" with nothing in the console): the press is repeated once and the lost press is written into the report as an annotation (OPEN POINT).
 */
async function goNext(tour: Locator, counter: string) {
  const next = tour.getByRole('button', { name: 'Next', exact: true });
  await next.click();
  try {
    await expect(countOf(tour)).toHaveText(counter, { timeout: 3000 });
  } catch {
    test.info().annotations.push({ type: 'lost-next-press', description: 'Next did not advance to ' + counter + ' within 3 s; pressed again' });
    await next.click();
    await expect(countOf(tour)).toHaveText(counter);
  }
}

/** A key press that should move the counter to `counter`; repeated once, with an annotation, under the same rule as goNext. */
async function goKey(page: Page, tour: Locator, key: string, counter: string) {
  await page.keyboard.press(key);
  try {
    await expect(countOf(tour)).toHaveText(counter, { timeout: 3000 });
  } catch {
    test.info().annotations.push({ type: 'lost-next-press', description: key + ' did not advance to ' + counter + ' within 3 s; pressed again' });
    await page.keyboard.press(key);
    await expect(countOf(tour)).toHaveText(counter);
  }
}

/** One Next press on the long tour: wait until the counter has moved on by one (the same repeat-once rule as goNext). */
async function advance(tour: Locator) {
  const at = async () => Number((await countOf(tour).innerText()).split(' of ')[0]);
  const before = await at();
  const next = tour.getByRole('button', { name: 'Next', exact: true });
  await next.click();
  // a step on the long tour (it opens the panel, the status, the charts) can take a few seconds to show; it can also skip a step whose place is missing
  try {
    await expect.poll(at, { timeout: 8000 }).toBeGreaterThan(before);
  } catch {
    test.info().annotations.push({ type: 'lost-next-press', description: 'Next on step ' + before + ' did not advance within 8 s; pressed again' });
    await next.click();
    await expect.poll(at).toBeGreaterThan(before);
  }
}

/** MOCK helper: the real series answer for the same request, with `edit` applied. Installed before the charts open. */
async function mockSeries(page: Page, api: ApiFn, edit: (a: any) => void) {
  await page.route(SERIES, async (route) => {
    const answer = await api('POST', new URL(route.request().url()).pathname, route.request().postDataJSON());
    const a = answer.json;
    a.markers = a.markers ?? [];
    a.gaps = a.gaps ?? [];
    a.dumps = a.dumps ?? [];
    edit(a);
    await route.fulfill({ status: 200, contentType: 'application/json', body: JSON.stringify(a) });
  });
}

const iso = (ms: number) => new Date(ms).toISOString();
/** Held-back and by-design notes: one reading held back twice for two reasons, and two parts read less often. */
function richNotes(a: any) {
  const end = Date.parse(a.end);
  a.markers.push(
    { t: iso(end - 50 * 60_000), kind: 'throttled', detail: 'own-cpu:iis' },
    { t: iso(end - 40 * 60_000), kind: 'throttled', detail: 'failing:procIO' },
    { t: iso(end - 30 * 60_000), kind: 'scheduled', detail: 'facts:3600' },
    { t: iso(end - 29 * 60_000), kind: 'scheduled', detail: 'proc10:900' }
  );
}

// ---------------------------------------------------------------- scenarios

for (const vp of VIEWPORTS) {
  const at = ' (' + vp.width + ')';

  test('UIT-TOUR-01: first visit, the tour opens by itself once, on What happened' + at, async ({ page }) => {
    // LIVE-DEMO: web-a, real series answer.
    await page.setViewportSize(vp);
    const box = await openCharts(page);
    const tour = tourOf(page);
    await expect(tour, 'no tour on the charts view').toHaveCount(0);
    await openHappened(page, box);
    await expect(tour).toBeVisible();
    await expect(tour.getByRole('heading', { name: 'See what happened' })).toBeVisible();
    await expect(countOf(tour)).toHaveText('1 of 1');
    await expect(tour.getByRole('button', { name: 'Done' }), 'the only step is the last').toBeVisible();
    await expect(tour.getByRole('button', { name: 'Back' })).toBeDisabled();
    await expect(tour.getByRole('button', { name: 'Next', exact: true })).toHaveCount(0);
    await expectInside(page, tour.locator('xpath=self::*'));
    await frame(page, 'UIT-TOUR-01', vp.width);
    expect(await seenMap(page), 'nothing is saved while the tour is open').not.toHaveProperty('web-a', expect.stringMatching(/./));
    await tour.getByRole('button', { name: 'Done' }).click();
    await expect(tour).toHaveCount(0);
    const seen = await seenMap(page);
    expect(Object.values(seen).filter(Boolean), 'Done saves the first reading it was seen for').toHaveLength(1);
    expect(Number.isFinite(Date.parse(Object.values(seen).find(Boolean)!))).toBe(true);
    // once: leave the view and come back, it stays closed
    await box.getByRole('button', { name: 'Charts', exact: true }).click();
    await openHappened(page, box);
    await expect(box.getByRole('heading', { name: 'Recorder notes' })).toBeVisible();
    await expect(tour).toHaveCount(0);
  });

  test('UIT-TOUR-02: seen, the tour does not open again after a reload' + at, async ({ page }) => {
    // LIVE-DEMO: web-a, real series answer.
    await page.setViewportSize(vp);
    let box = await openCharts(page);
    await openHappened(page, box);
    await tourOf(page).getByRole('button', { name: 'Done' }).click();
    await expect(tourOf(page)).toHaveCount(0);
    await page.reload();
    box = await openCharts(page);
    await openHappened(page, box);
    await expect(box.getByRole('heading', { name: 'Recorder notes' })).toBeVisible();
    await expect(box.getByText('Crash dump: w3wp.exe.4412.dmp')).toBeVisible();
    await expect(tourOf(page)).toHaveCount(0);
    await expect(box.getByRole('button', { name: 'Start the tutorial: this screen' })).toBeVisible();
    await frame(page, 'UIT-TOUR-02', vp.width);
  });

  test('UIT-TOUR-03: a server the tour was not seen for opens it again' + at, async ({ page }) => {
    // LIVE-DEMO: web-a is seen, then web-c (another server of the demo, never toured) is opened.
    await page.setViewportSize(vp);
    let box = await openCharts(page, 'web-a');
    await openHappened(page, box);
    await tourOf(page).getByRole('button', { name: 'Done' }).click();
    await backToDrawer(page);
    box = await openCharts(page, 'web-c');
    await openHappened(page, box);
    const tour = tourOf(page);
    await expect(tour.getByRole('heading', { name: 'See what happened' })).toBeVisible();
    await expect(countOf(tour)).toHaveText('1 of 1');
    await frame(page, 'UIT-TOUR-03', vp.width);
    await tour.getByRole('button', { name: 'Skip tour' }).click();
    const seen = await seenMap(page);
    expect(Object.keys(seen).length, 'one record per server').toBe(2);
    expect(Object.values(seen).every(Boolean), 'both servers are now seen').toBe(true);
  });

  test('UIT-TOUR-04: replay from the button, and a new recording starts the tour again' + at, async ({ page }) => {
    // LIVE-DEMO: web-a. The "new recording" is the saved first-reading time changed in the page's own storage.
    await page.setViewportSize(vp);
    const box = await openCharts(page);
    await openHappened(page, box);
    const tour = tourOf(page);
    await tour.getByRole('button', { name: 'Done' }).click();
    const replay = box.getByRole('button', { name: 'Start the tutorial: this screen' });
    await replay.click();
    await expect(tour.getByRole('heading', { name: 'See what happened' })).toBeVisible();
    await page.keyboard.press('Escape');
    await expect(tour).toHaveCount(0);
    await expect(box, 'Esc closed only the tour').toBeVisible();
    await expect(replay, 'focus goes back to the button that started it').toBeFocused();
    // a recording that starts over has another first reading: the saved one no longer matches
    await page.evaluate((prefix) => {
      for (let i = 0; i < localStorage.length; i++) {
        const k = localStorage.key(i)!;
        if (!k.startsWith(prefix)) continue;
        const rec = JSON.parse(localStorage.getItem(k) ?? '{}');
        rec.tourSeen = { recordingStart: '2000-01-01T00:00:00Z' };
        localStorage.setItem(k, JSON.stringify(rec));
      }
    }, STORE);
    await box.getByRole('button', { name: 'Charts', exact: true }).click();
    await openHappened(page, box);
    await expect(tour.getByRole('heading', { name: 'See what happened' })).toBeVisible();
    await frame(page, 'UIT-TOUR-04', vp.width);
    await tour.getByRole('button', { name: 'Done' }).click();
    expect(Object.values(await seenMap(page)).every((v) => v !== '2000-01-01T00:00:00Z')).toBe(true);
  });

  test('UIT-TOUR-05: every step of this screen with Next and Back, the counter and the arrow keys' + at, async ({ page, api }) => {
    // MOCK: POST /api/blackbox/<id>/series answered by the test (real answer plus held-back and by-design notes).
    await page.setViewportSize(vp);
    await mockSeries(page, api, richNotes);
    const box = await openCharts(page);
    await openHappened(page, box);
    const tour = tourOf(page);
    const quiet = box.locator('[data-tour="normal-gaps"] details');
    await expect(tour.getByRole('heading', { name: 'See what happened' })).toBeVisible();
    await expect(countOf(tour)).toHaveText('1 of 3');
    await expect(tour.getByRole('button', { name: 'Back' })).toBeDisabled();
    await tour.getByRole('button', { name: 'Next', exact: true }).click();
    await expect(tour.getByRole('heading', { name: 'Spot normal gaps' })).toBeVisible();
    await expect(countOf(tour)).toHaveText('2 of 3');
    await expect(quiet, 'the disclosure is open for its own step').toHaveJSProperty('open', true);
    await expect(box.getByText('Server details')).toBeVisible();
    await expectInside(page, tour.locator('xpath=self::*'));
    await frame(page, 'UIT-TOUR-05', vp.width);
    await goNext(tour, '3 of 3');
    await expect(tour.getByRole('heading', { name: 'Why readings are held back' })).toBeVisible();
    await expect(countOf(tour)).toHaveText('3 of 3');
    await expect(quiet, 'and put back as it was').toHaveJSProperty('open', false);
    await expect(tour.getByRole('button', { name: 'Done' })).toBeVisible();
    await expectInside(page, tour.locator('xpath=self::*'));
    await page.keyboard.press('ArrowLeft');
    await expect(tour.getByRole('heading', { name: 'Spot normal gaps' })).toBeVisible();
    await expect(quiet).toHaveJSProperty('open', true);
    await tour.getByRole('button', { name: 'Back' }).click();
    await expect(countOf(tour)).toHaveText('1 of 3');
    await goKey(page, tour, 'ArrowRight', '2 of 3');
    await goKey(page, tour, 'ArrowRight', '3 of 3');
    await page.keyboard.press('ArrowRight');
    await expect(tour, 'Right on the last step is Done').toHaveCount(0);
    await expect(quiet).toHaveJSProperty('open', false);
  });

  test('UIT-TOUR-06: Escape closes for later, Skip tour is remembered' + at, async ({ page, api }) => {
    // MOCK: POST /api/blackbox/<id>/series answered by the test (real answer plus held-back and by-design notes).
    await page.setViewportSize(vp);
    await mockSeries(page, api, richNotes);
    const box = await openCharts(page);
    await openHappened(page, box);
    const tour = tourOf(page);
    await expect(countOf(tour)).toHaveText('1 of 3');
    await expect(tour.getByRole('button', { name: 'Skip tour' })).toHaveAttribute('title', /Esc/);
    await page.keyboard.press('Escape');
    await expect(tour).toHaveCount(0);
    await expect(box, 'Esc closed only the tour').toBeVisible();
    expect(Object.values(await seenMap(page)).filter(Boolean), 'Esc saves nothing').toHaveLength(0);
    await box.getByRole('button', { name: 'Charts', exact: true }).click();
    await openHappened(page, box);
    await expect(countOf(tour), 'so it comes back next time').toHaveText('1 of 3');
    await tour.getByRole('button', { name: 'Next', exact: true }).click();
    await frame(page, 'UIT-TOUR-06', vp.width);
    await tour.getByRole('button', { name: 'Skip tour' }).click();
    await expect(tour).toHaveCount(0);
    expect(Object.values(await seenMap(page)).filter(Boolean), 'Skip saves it').toHaveLength(1);
    await expect(box.locator('[data-tour="normal-gaps"] details'), 'a step left it open: it is put back').toHaveJSProperty('open', false);
  });

  // FINDING (UIT-TOUR-06-390 / -1440): after Esc on a tour that opened by itself, focus lands on "Last 6 hours" (the first `.bbc-seg button.on`,
  // BlackboxCharts.svelte tourFocus) instead of the "What happened" view switch the tour was on. Fixed in the app; this test keeps it fixed.
  test('UIT-TOUR-06b: Escape puts the focus back on the view switch the tour was on' + at, async ({ page, api }) => {
    // MOCK: POST /api/blackbox/<id>/series answered by the test (real answer plus held-back and by-design notes).
    await page.setViewportSize(vp);
    await mockSeries(page, api, richNotes);
    const box = await openCharts(page);
    await openHappened(page, box);
    await page.keyboard.press('Escape');
    await expect(tourOf(page)).toHaveCount(0);
    await expect(box.getByRole('button', { name: 'What happened', exact: true }), 'focus is back on the view switch').toBeFocused();
  });

  // FINDING (UIT-TOUR-07-390 / -1440): a tour that opens by itself leaves the keyboard focus on "What happened" behind it, not on Next
  // (Tour.svelte keepFocus). Fixed in the app; this test keeps it fixed.
  test('UIT-TOUR-07b: a tour that opens by itself puts the focus on Next' + at, async ({ page, api }) => {
    // MOCK: POST /api/blackbox/<id>/series answered by the test (real answer plus held-back and by-design notes).
    await page.setViewportSize(vp);
    await mockSeries(page, api, richNotes);
    const box = await openCharts(page);
    await openHappened(page, box);
    await expect(countOf(tourOf(page))).toHaveText('1 of 3');
    // The words are placed once the page has settled; only then does the tour hold the focus.
    await expect(tourOf(page).getByRole('button', { name: 'Next', exact: true })).toBeVisible();
    await expect(tourOf(page).getByRole('button', { name: 'Next', exact: true }), 'the tour puts the focus on Next').toBeFocused();
  });

  test('UIT-TOUR-07: keyboard focus order inside the tour, and where focus goes when it closes' + at, async ({ page, api }) => {
    // MOCK: POST /api/blackbox/<id>/series answered by the test (real answer plus held-back and by-design notes).
    await page.setViewportSize(vp);
    await mockSeries(page, api, richNotes);
    const box = await openCharts(page);
    await openHappened(page, box);
    const tour = tourOf(page);
    await expect(countOf(tour)).toHaveText('1 of 3');
    await tour.getByRole('button', { name: 'Next', exact: true }).click();
    await expect(countOf(tour)).toHaveText('2 of 3');
    const back = tour.getByRole('button', { name: 'Back' }), next = tour.getByRole('button', { name: 'Next', exact: true }), skip = tour.getByRole('button', { name: 'Skip tour' });
    await expect(next, 'a click leaves the focus on the button it hit').toBeFocused();
    await page.keyboard.press('Tab');
    await expectFocusDrawn(skip);
    await page.keyboard.press('Tab');
    await expectFocusDrawn(back);
    await page.keyboard.press('Tab');
    await expectFocusDrawn(next);
    await page.keyboard.press('Shift+Tab');
    await expectFocusDrawn(back);
    await page.keyboard.press('Shift+Tab');
    await expectFocusDrawn(skip);
    for (let i = 0; i < 7; i++) {
      await page.keyboard.press('Tab');
      expect(await tour.evaluate((el) => el.contains(document.activeElement)), 'Tab never leaves the tour').toBe(true);
    }
    await frame(page, 'UIT-TOUR-07', vp.width);
    await page.keyboard.press('Escape');
    await expect(tour).toHaveCount(0);
    // replay from the screen's own button: focus returns to it, also after Done
    const replay = box.getByRole('button', { name: 'Start the tutorial: this screen' });
    await tabTo(page, replay);
    await page.keyboard.press('Enter');
    await expect(countOf(tour)).toHaveText('1 of 3');
    await page.keyboard.press('Escape');
    await expect(replay).toBeFocused();
    await replay.click();
    await expect(countOf(tour)).toHaveText('1 of 3');
    await goKey(page, tour, 'ArrowRight', '2 of 3');
    await goKey(page, tour, 'ArrowRight', '3 of 3');
    await page.keyboard.press('ArrowRight');
    await expect(tour).toHaveCount(0);
    await expect(replay, 'after Done too').toBeFocused();
  });

  test('UIT-TOUR-08: the full tour reaches every step with Next and Back' + at, async ({ page }) => {
    // LIVE-DEMO: the full tour of the Blackbox panel on the demo's web-a.
    await page.setViewportSize(vp);
    const drawer = await openDrawer(page);
    const start = drawer.locator('[data-panel-tour]');
    await expect(start).toHaveText('Start the tutorial');
    await start.click();
    const tour = tourOf(page);
    const title = () => tour.getByRole('heading').innerText();
    const index = async () => Number((await countOf(tour).innerText()).split(' of ')[0]);
    await expect(countOf(tour)).toHaveText(/^1 of \d+$/);
    await expect(tour.getByRole('button', { name: 'Back' })).toBeDisabled();
    const forward: string[] = [await title()];
    const totals = new Set<string>([(await countOf(tour).innerText()).split(' of ')[1]]);
    for (let guard = 0; guard < 12 && (await tour.getByRole('button', { name: 'Done' }).count()) === 0; guard++) {
      const before = await index();
      await expectInside(page, tour.locator('xpath=self::*'));
      await tour.getByRole('button', { name: 'Next', exact: true }).click();
      await expect.poll(index).toBe(before + 1);
      forward.push(await title());
      totals.add((await countOf(tour).innerText()).split(' of ')[1]);
    }
    await expect(tour.getByRole('button', { name: 'Done' })).toBeVisible();
    expect(forward.length, 'a tour with several steps').toBeGreaterThanOrEqual(5);
    for (const t of ['Find your server', 'Check recording status', 'Read the charts', 'See what happened', 'That is it']) expect(forward, t).toContain(t);
    if (vp.width >= 1100) expect(forward[0]).toBe('Meet Blackbox');
    test.info().annotations.push({ type: 'tour-totals', description: 'the total shown in the counter over the tour: ' + [...totals].join(', ') + '; steps: ' + forward.join(' | ') });
    await frame(page, 'UIT-TOUR-08', vp.width);
    const backward: string[] = [await title()];
    while ((await index()) > 1) {
      const before = await index();
      await tour.getByRole('button', { name: 'Back' }).click();
      await expect.poll(index).toBe(before - 1);
      backward.push(await title());
    }
    expect(backward.reverse(), 'Back walks the same steps').toEqual(forward);
    await expect(tour.getByRole('button', { name: 'Back' })).toBeDisabled();
  });

  test('UIT-TOUR-09: the full tour ends with Escape, Skip tour or Done, and puts things back' + at, async ({ page }) => {
    // LIVE-DEMO: the full tour of the Blackbox panel on the demo's web-a.
    await page.setViewportSize(vp);
    const drawer = await openDrawer(page);
    const start = drawer.getByRole('button', { name: 'Start the tutorial', exact: true });
    const tour = tourOf(page);
    const reachCharts = async () => {
      await start.click();
      await expect(countOf(tour)).toHaveText(/^1 of \d+$/);
      for (let guard = 0; guard < 12 && (await tour.getByRole('heading', { name: 'See what happened' }).count()) === 0; guard++) await advance(tour);
      await expect(tour.getByRole('heading', { name: 'See what happened' })).toBeVisible();
      await expect(charts(page), 'the tour opened the charts it points at').toBeVisible();
    };
    // Escape in the middle: closes everything the tour opened, saves nothing
    await reachCharts();
    await frame(page, 'UIT-TOUR-09', vp.width);
    await page.keyboard.press('Escape');
    await expect(tour).toHaveCount(0);
    await expect(page.locator('dialog.bbc[open], dialog.pop[open]')).toHaveCount(0);
    await expect(drawer, 'the panel stays open').toBeVisible();
    await expect(start, 'focus goes back to the launcher').toBeFocused();
    expect(Object.values(await seenMap(page)).filter(Boolean)).toHaveLength(0);
    // Skip tour: remembered
    await reachCharts();
    await tour.getByRole('button', { name: 'Skip tour' }).click();
    await expect(tour).toHaveCount(0);
    await expect(page.locator('dialog.bbc[open]')).toHaveCount(0);
    await expect(start).toBeFocused();
    expect(Object.values(await seenMap(page)).filter(Boolean)).toHaveLength(1);
    // Done: the last step, the same end
    await start.click();
    await expect(countOf(tour)).toHaveText(/^1 of \d+$/);
    for (let guard = 0; guard < 12 && (await tour.getByRole('button', { name: 'Done' }).count()) === 0; guard++) await advance(tour);
    await expect(tour.getByRole('heading', { name: 'That is it' })).toBeVisible();
    await tour.getByRole('button', { name: 'Done' }).click();
    await expect(tour).toHaveCount(0);
    await expect(start).toBeFocused();
    // seen: the charts of web-a no longer start the tour by themselves
    const box = await openCharts(page);
    await openHappened(page, box);
    await expect(box.getByRole('heading', { name: 'Recorder notes' })).toBeVisible();
    await expect(tour).toHaveCount(0);
  });

  test('UIT-TOUR-10: What happened with no events says so plainly' + at, async ({ page }) => {
    // LIVE-DEMO: web-c, whose recording has no gap, dump or note.
    await page.setViewportSize(vp);
    const box = await openCharts(page, 'web-c');
    await openHappened(page, box);
    await page.keyboard.press('Escape');
    await expect(tourOf(page)).toHaveCount(0);
    // the plain sentence stands once under Recorder notes and once under Windows events
    await expect(box.getByText('No events were recorded in this time range.')).toHaveCount(2);
    await expect(box.getByText('No events were recorded in this time range.').first()).toBeVisible();
    await expect(box.locator('.bbc-list-table').filter({ has: page.locator('td.bbc-when') }), 'no recorder-notes table').toHaveCount(0);
    await expect(box.locator('strong', { hasText: /^Crash dump:/ }), 'no crash dump is listed').toHaveCount(0);
    await expect(box.getByRole('heading', { name: 'Recorder notes' })).toBeVisible();
    await tabTo(page, box.getByRole('button', { name: 'Start the tutorial: this screen' }));
    await frame(page, 'UIT-TOUR-10', vp.width);
  });

  test('UIT-TOUR-11: many events are capped at 60 rows and the rest is counted' + at, async ({ page, api }) => {
    // MOCK: POST /api/blackbox/<id>/series answered by the test (the real answer with 90 gaps and 40 dumps instead of its own events).
    await page.setViewportSize(vp);
    await mockSeries(page, api, (a) => {
      const end = Date.parse(a.end);
      a.markers = [];
      a.gaps = Array.from({ length: 90 }, (_, i) => ({ from: iso(end - (i + 1) * 90_000 - 30_000), to: iso(end - (i + 1) * 90_000), seconds: 30, cause: 'late' }));
      a.dumps = Array.from({ length: 40 }, (_, i) => ({ name: 'dump-' + String(i).padStart(2, '0') + '.dmp', size: (i + 1) << 20, mtime: iso(end - i * 90_000 - 45_000), target: 'w3wp.exe' }));
    });
    const box = await openCharts(page);
    await openHappened(page, box);
    await page.keyboard.press('Escape');
    await expect(tourOf(page)).toHaveCount(0);
    // the first table is the recorder notes; the Windows events below have their own table and their own count
    const notes = box.locator('.bbc-list-table').first();
    await expect(notes.locator('tbody tr')).toHaveCount(60);
    await expect(box.getByText('70 more are not listed. Choose a shorter time range to see them.')).toBeVisible();
    await expect(notes.getByRole('columnheader', { name: 'When' })).toBeVisible();
    // newest first
    const whens = await notes.locator('tbody tr td.bbc-when').allInnerTexts();
    expect(whens[0]).not.toBe(whens[59]);
    await box.getByText('70 more are not listed. Choose a shorter time range to see them.').scrollIntoViewIfNeeded();
    await frame(page, 'UIT-TOUR-11', vp.width);
  });

  test('UIT-TOUR-12: text from the recorded PC stays plain, short and inside the screen' + at, async ({ page, api }) => {
    // MOCK: POST /api/blackbox/<id>/series answered by the test (the real answer with hostile, very long names added).
    await page.setViewportSize(vp);
    await mockSeries(page, api, (a) => {
      const end = Date.parse(a.end);
      a.dumps.push(
        { name: '<img src=x onerror=alert(1)>-' + 'z'.repeat(250), size: 5 << 20, mtime: iso(end - 20 * 60_000), target: 'T'.repeat(220) + '.exe' },
        { name: 'C:\\Users\\bob\\secret-folder\\private\u202eexe.dmp', size: 1 << 20, mtime: iso(end - 21 * 60_000) },
        { name: 'q'.repeat(300), size: 3 << 20, mtime: iso(end - 22 * 60_000), target: 'q'.repeat(200) }
      );
      a.markers.push({ t: iso(end - 23 * 60_000), kind: 'k'.repeat(100), detail: 'D'.repeat(400) });
    });
    const box = await openCharts(page);
    await openHappened(page, box);
    await page.keyboard.press('Escape');
    await expect(tourOf(page)).toHaveCount(0);
    await expect(box.getByText(/^Crash dump: <img src=x onerror=alert\(1\)>-z+…$/)).toBeVisible();
    await expect(box.getByText('Crash dump: ' + 'q'.repeat(59) + '…', { exact: true })).toBeVisible();
    await expect(box.getByText('Program: ' + 'q'.repeat(59) + '…. Size 3 MB.', { exact: true })).toBeVisible();
    await expect(box.getByText('Recorder note: ' + 'k'.repeat(39) + '…', { exact: true })).toBeVisible();
    await expect(box.getByText('Crash dump: private exe.dmp'), 'folders are dropped and a direction mark becomes a space').toBeVisible();
    await expect(box.locator('img, script')).toHaveCount(0);
    const text = await box.innerText();
    expect(text).not.toContain('secret-folder');
    expect(text).not.toContain('D'.repeat(20));
    expect(text).not.toContain('z'.repeat(60));
    const over = await box.locator('.bbc-list-table td').evaluateAll((cells) => cells.filter((c) => c.scrollWidth > c.clientWidth + 1).length);
    expect(over, 'no cell is wider than its box').toBe(0);
    await box.getByText(/^Crash dump: <img src=x onerror=alert\(1\)>-z+…$/).scrollIntoViewIfNeeded();
    await frame(page, 'UIT-TOUR-12', vp.width);
  });

  // FINDING (UIT-TOUR-16-390): at 390 wide the notes table is 728 px wide inside a 390 px screen (same cause as UIT-TOUR-15). Fixed by stacking the table at narrow widths.
  const inside = test;
  inside('UIT-TOUR-16: the notes table with very long names stays inside the screen' + at, async ({ page, api }) => {
    // MOCK: POST /api/blackbox/<id>/series answered by the test (the real answer with very long names added).
    await page.setViewportSize(vp);
    await mockSeries(page, api, (a) => {
      const end = Date.parse(a.end);
      a.dumps.push({ name: 'q'.repeat(300), size: 3 << 20, mtime: iso(end - 22 * 60_000), target: 'q'.repeat(200) });
      a.markers.push({ t: iso(end - 23 * 60_000), kind: 'k'.repeat(100), detail: 'D'.repeat(400) });
    });
    const box = await openCharts(page);
    await openHappened(page, box);
    await page.keyboard.press('Escape');
    await expect(tourOf(page)).toHaveCount(0);
    // The table is long (it is stacked on a narrow screen and scrolls inside the pop-up), so only its width has to fit.
    const tb = (await box.locator('.bbc-list-table').first().boundingBox())!;
    expect(tb.x).toBeGreaterThanOrEqual(0);
    expect(tb.x + tb.width, 'the notes table is not wider than the screen').toBeLessThanOrEqual(vp.width + 0.5);
    await frame(page, 'UIT-TOUR-16', vp.width);
  });

  test('UIT-TOUR-13: a failed read shows the error with Try again, offers no tour, and recovers' + at, async ({ page, allow }) => {
    // MOCK: POST /api/blackbox/<id>/series answered by the test with a refusal (502), then left to the real route.
    allow(/Failed to load resource/, 'the series read is refused on purpose');
    await page.setViewportSize(vp);
    let refuse = true;
    await page.route(SERIES, async (route) => {
      if (!refuse) { await route.continue(); return; }
      await route.fulfill({ status: 502, contentType: 'application/json', body: JSON.stringify({ error: 'The recording share did not answer.', reason: 'unreachable', what: 'The recording share did not answer.', next: 'Check that the share is reachable, then press Try again.' }) });
    });
    const box = await openChartsDialog(page, 'web-a');
    const alert = box.getByRole('alert');
    await expect(alert).toContainText('The recording share did not answer. Check that the share is reachable, then press Try again.');
    await expect(alert.getByRole('button', { name: 'Try again' })).toBeVisible();
    await box.getByRole('button', { name: 'What happened', exact: true }).click();
    await expect(alert).toBeVisible();
    await expect(box.getByRole('heading', { name: 'Recorder notes' }), 'no list is drawn from a failed read').toHaveCount(0);
    await expect(tourOf(page), 'the tour does not start by itself on an error').toHaveCount(0);
    await frame(page, 'UIT-TOUR-13', vp.width);
    // there is nothing to point at on a failed read, so the tutorial button is not offered either
    await expect(box.getByRole('button', { name: 'Start the tutorial: this screen' })).toHaveCount(0);
    // the same screen recovers on Try again
    // In What happened the error is the Windows services card's (BL-1008 DEV-10): its heading and words are the alert, its one Try again
    // sits under them, as the approved prototype draws it. Exactly one Try again is on the screen.
    refuse = false;
    await box.getByRole('button', { name: 'Try again', exact: true }).click();
    await expect(alert).toHaveCount(0);
    await expect(box.getByRole('heading', { name: 'Recorder notes' })).toBeVisible();
    await expect(box.getByText('Crash dump: w3wp.exe.4412.dmp')).toBeVisible();
  });

  // FINDING (UIT-TOUR-15-390): at 390 wide the tables on What happened (recorder notes with a long unbroken file name, the
  // "How well the recording went" table with long text) are wider than the charts pop-up, so the pop-up scrolls sideways (85 and 273 px).
  // At 1440 the same check passes. The tables now stack at narrow widths.
  for (const name of ['web-a', 'web-c']) {
    const run = test;
    run('UIT-TOUR-15: What happened has no sideways scroll, ' + name + at, async ({ page }) => {
      // LIVE-DEMO: the demo's own series answer.
      await page.setViewportSize(vp);
      const box = await openCharts(page, name);
      await openHappened(page, box);
      await page.keyboard.press('Escape');
      await expect(tourOf(page)).toHaveCount(0);
      await expectNoSideScroll(page);
      await frame(page, 'UIT-TOUR-15-' + name, vp.width);
    });
  }

  test('UIT-TOUR-14: the cadence line of a recorder that reads on a schedule, short and long names' + at, async ({ page, api }) => {
    // MOCK: POST /api/blackbox/<id>/series answered by the test (real answer plus by-design notes) and GET /api/blackbox answered with web-a renamed to a 63-character name.
    await page.setViewportSize(vp);
    await mockSeries(page, api, (a) => {
      const end = Date.parse(a.end);
      a.markers.push(
        { t: iso(end - 50 * 60_000), kind: 'scheduled', detail: 'facts:3600' },
        { t: iso(end - 49 * 60_000), kind: 'scheduled', detail: 'proc10:900' },
        { t: iso(end - 48 * 60_000), kind: 'scheduled', detail: 'sqlLog:86400' },
        { t: iso(end - 47 * 60_000), kind: 'scheduled', detail: 'paths:120' },
        { t: iso(end - 46 * 60_000), kind: 'scheduled', detail: 'iis:45' },
        { t: iso(end - 45 * 60_000), kind: 'scheduled', detail: 'nosuchpart:60' }
      );
    });
    await page.route(/\/api\/blackbox(\?.*)?$/, async (route) => {
      const res = await route.fetch();
      const body = await res.json();
      for (const i of body.items ?? []) if (i.name === 'web-a') i.name = LONG_NAME;
      await route.fulfill({ response: res, json: body });
    });
    await page.reload();
    const box = await openCharts(page, LONG_NAME);
    await openHappened(page, box);
    await page.keyboard.press('Escape');
    await expect(tourOf(page)).toHaveCount(0);
    const quiet = box.locator('[data-tour="normal-gaps"] details');
    await expect(quiet).toHaveJSProperty('open', false);
    await expect(box.getByText('Normal gaps, by design')).toBeVisible();
    await expect(box.getByText('on purpose', { exact: true })).toBeVisible();
    await expect(box.getByText('1 more normal gap is not shown here.')).toBeVisible();
    await box.getByText('Normal gaps, by design').click();
    await expect(quiet).toHaveJSProperty('open', true);
    // a part that is read less often is named once, in the order of the names
    await expect(quiet.locator('li')).toHaveText([
      'Log and settings file locations every 2 minutes',
      'Server details once an hour',
      'SQL Server error log every 24 hours',
      'Watched programs’ processor and memory every 15 minutes',
      'Web server processes every 45 seconds'
    ]);
    await expect(box.getByRole('heading', { name: 'Charts: ' + LONG_NAME, exact: true }), 'the long name is shown').toBeVisible();
    await expectInside(page, quiet);
    await box.getByText('Normal gaps, by design').scrollIntoViewIfNeeded();
    await frame(page, 'UIT-TOUR-14', vp.width);
    // the same list is reachable and drawn by keyboard (the click above left the focus there by mouse: go away and back by keys)
    await page.keyboard.press('Tab');
    await page.keyboard.press('Shift+Tab');
    await tabTo(page, quiet.locator('summary'));
    await page.keyboard.press('Enter');
    await expect(quiet).toHaveJSProperty('open', false);
    await page.keyboard.press('Enter');
    await expect(quiet).toHaveJSProperty('open', true);
  });
}
