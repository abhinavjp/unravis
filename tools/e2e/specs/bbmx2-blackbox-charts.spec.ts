// BBMX-2: every button of the Blackbox charts pop-up, pressed by its data hook, with what it changes checked afterwards.
// Path: Home > Blackbox (header) > the web-a row > Open charts. Each test starts at home. The recording is the demo's own (web-a: four
// hours, two crash dumps, a restart, some Windows events); only the "What happened" test adds a held-back reading and a crash gap to the
// real series answer (asked for as JSON, the older-server shape the page reads the same way), because the demo has neither.
import { test, expect, type Page } from '../support/fixtures';
import type { Locator, Request } from '@playwright/test';
import { goHome } from '../support/ui';
import { openChartsFromRow } from '../support/bbStatus';

const SERIES = /\/api\/blackbox\/[^/]+\/series$/;
// The read of every reading. The quick ask for the stored per-minute summary that goes before it on a range over 2 hours (BL-1009) is not one.
const isRead = (r: Request) => r.method() === 'POST' && SERIES.test(new URL(r.url()).pathname) && !r.postDataJSON()?.storedOnly;

async function openCharts(page: Page): Promise<Locator> {
  await goHome(page);
  await openChartsFromRow(page, 'web-a');
  const charts = page.locator('dialog.bbc[open]');
  await expect(charts.locator('canvas').first()).toBeVisible();
  return charts;
}

/** The first-time tour may open over What happened: Skip tour closes only the tour. */
async function skipTourIfUp(page: Page) {
  const tour = page.locator('section.tour-pop[role="dialog"]');
  if (await tour.waitFor({ state: 'visible', timeout: 1500 }).then(() => true, () => false)) await tour.getByRole('button', { name: 'Skip tour' }).click();
  await expect(tour).toHaveCount(0);
}

/** Waits until the "Reading the recording" note is gone. */
const settled = (charts: Locator) => expect(charts.locator('p.bbc-note[role="status"]')).toHaveCount(0);

test('BBMX-2ba: the help card hides and comes back, a time range and the scale are picked, the side tabs switch, and the close button closes', async ({ page }) => {
  const reads: Array<{ start: string; end: string }> = [];
  page.on('request', (r) => { if (isRead(r)) reads.push(r.postDataJSON()); });
  const charts = await openCharts(page);

  const intro = charts.getByRole('heading', { name: 'How to read these charts' });
  await expect(intro).toBeVisible();
  await charts.locator('[data-bbc-intro-dismiss]').click();
  await expect(intro).toHaveCount(0);
  await charts.locator('[data-bbc-help-show]').click();
  await expect(intro).toBeVisible();

  // The recording is four hours long, so the pop-up opens on Last 6 hours; Last hour reads one hour ending at the last sample.
  const hour = charts.locator('[data-bbc-preset="1h"]');
  await expect(hour).toHaveText('Last hour');
  await expect(hour).toHaveAttribute('aria-pressed', 'false');
  await settled(charts);
  const before = reads.length;
  await hour.click();
  await expect(hour).toHaveAttribute('aria-pressed', 'true');
  await expect.poll(() => reads.length).toBeGreaterThan(before);
  const read = reads[reads.length - 1];
  const span = Date.parse(read.end) - Date.parse(read.start);
  expect(span).toBeGreaterThanOrEqual(3_599_000);
  expect(span).toBeLessThan(3_900_000);

  const scaleNote = charts.getByText('Each line on the grid is ten times the one below it, on the log scale.', { exact: true });
  const logScale = charts.locator('[data-bbc-scale="log"]');
  await logScale.click();
  await expect(logScale).toHaveAttribute('aria-pressed', 'true');
  await expect(scaleNote).toBeVisible();
  const linear = charts.locator('[data-bbc-scale="linear"]');
  await linear.click();
  await expect(linear).toHaveAttribute('aria-pressed', 'true');
  await expect(scaleNote).toHaveCount(0);

  const procHelp = charts.getByText(/^The eight programs with the highest processor use in this range\./);
  await charts.locator('[data-bbc-tab="processes"]').click();
  await expect(procHelp).toBeVisible();
  await expect(charts.getByRole('searchbox', { name: 'Find a counter' })).toHaveCount(0);
  await charts.locator('[data-bbc-tab="counters"]').click();
  await expect(charts.getByRole('searchbox', { name: 'Find a counter' })).toBeVisible();
  await expect(procHelp).toHaveCount(0);

  await charts.locator('[data-bbc-close]').click();
  await expect(page.locator('dialog.bbc')).toHaveCount(0);
});

test('BBMX-2bb: the four views each show their own content, and the tutorial button of What happened starts the tour', async ({ page }) => {
  const charts = await openCharts(page);
  await charts.locator('[data-bbc-view="latest"]').click();
  await expect(charts.getByRole('img', { name: /^Processor busy \(% Processor Time\): / })).toBeVisible();
  await charts.locator('[data-bbc-view="everything"]').click();
  await expect(charts.getByText('Memory that programs could use right away')).toBeVisible();
  await charts.locator('[data-bbc-view="happened"]').click();
  await expect(charts.getByRole('heading', { name: 'Timeline of this time range' })).toBeVisible();
  await skipTourIfUp(page);

  const tour = page.locator('section.tour-pop[role="dialog"]');
  const tutorial = charts.locator('[data-bbc-tour]');
  await expect(tutorial).toHaveText('Start the tutorial: this screen');
  await tutorial.click();
  await expect(tour).toBeVisible();
  await tour.getByRole('button', { name: 'Skip tour' }).click();
  await expect(tour).toHaveCount(0);

  await charts.locator('[data-bbc-view="charts"]').click();
  await expect(charts.getByRole('heading', { name: 'Timeline of this time range' })).toHaveCount(0);
  await expect(charts.locator('canvas').first()).toBeVisible();
});

test('BBMX-2bc: a quick question picks its counters, a row marks its line, the x removes it, and Clear, Use the default set and Default set change the table', async ({ page }) => {
  const charts = await openCharts(page);
  const rows = charts.locator('.bbc-figs tbody tr');
  await charts.locator('[data-bbc-quick]', { hasText: 'Is the disk slow?' }).click();
  await expect(rows).toHaveCount(2);

  const row = charts.locator('[data-bbc-row]').first();
  await row.click();
  await expect(row).toHaveAttribute('aria-pressed', 'true');
  await expect(charts.locator('.bbc-meaning')).toContainText('disk');
  const title = (await row.innerText()).trim();
  await charts.locator('[data-bbc-remove]').first().click();
  await expect(rows).toHaveCount(1);
  await expect(charts.locator('[data-bbc-row]', { hasText: title })).toHaveCount(0);

  const empty = charts.getByText('Nothing is drawn yet.', { exact: true });
  await charts.locator('[data-bbc-clear]').click();
  await expect(empty).toBeVisible();
  await expect(rows).toHaveCount(0);
  await charts.locator('[data-bbc-use-default]').click();
  await expect(empty).toHaveCount(0);
  await expect(rows.first()).toBeVisible();
  const defaults = await rows.count();
  expect(defaults).toBeGreaterThan(1);

  await charts.locator('[data-bbc-clear]').click();
  await expect(rows).toHaveCount(0);
  await charts.locator('[data-bbc-reset]').click();
  await expect(rows).toHaveCount(defaults);
  await expect(empty).toHaveCount(0);
});

test('BBMX-2bd: the zoom buttons move the zoomed part, Read this range in detail reads only that part, and Back reads the wider range again', async ({ page }) => {
  const charts = await openCharts(page);
  await settled(charts);
  const readOn = async (press: () => Promise<void>) => {
    const request = page.waitForRequest(isRead);
    await press();
    const body = (await request).postDataJSON() as { start: string; end: string };
    return { start: Date.parse(body.start), end: Date.parse(body.end) };
  };
  const detail = charts.locator('[data-bbc-zoom-read]');
  const back = charts.locator('[data-bbc-zoom-back]');

  // Zoom out from a zoom shows the whole range again: there is no zoomed part to read then.
  await charts.locator('[data-bbc-zoom="in"]').click();
  await expect(detail).toBeVisible();
  await charts.locator('[data-bbc-zoom="out"]').click();
  await expect(detail).toHaveCount(0);

  await charts.locator('[data-bbc-zoom="in"]').click();
  const middle = await readOn(() => detail.click());
  await expect(back).toBeVisible();
  const wider = await readOn(() => back.click());
  await expect(back).toHaveCount(0);
  expect(wider.end - wider.start).toBeGreaterThan(middle.end - middle.start);
  await settled(charts);

  await charts.locator('[data-bbc-zoom="in"]').click();
  await charts.locator('[data-bbc-zoom="earlier"]').click();
  const earlier = await readOn(() => detail.click());
  expect(earlier.start).toBeLessThan(middle.start);
  await readOn(() => back.click());
  await settled(charts);

  await charts.locator('[data-bbc-zoom="in"]').click();
  await charts.locator('[data-bbc-zoom="later"]').click();
  const later = await readOn(() => detail.click());
  expect(later.start).toBeGreaterThan(middle.start);
  await expect(back).toBeVisible();
});

test('BBMX-2be: on a phone the counter list is folded behind its button, which opens it', async ({ page }) => {
  // Home first at the desktop width (on a phone Home sits in the More menu), then the phone width before the charts open.
  await goHome(page);
  await page.setViewportSize({ width: 390, height: 844 });
  // The header moves Blackbox into the More menu only when the narrow width takes effect; until then the old button is still there and
  // the drawer helper can pick it just before it goes (PR 1156 at 66cc93bdf, e2e run 50675171824). Wait for the narrow header first.
  await expect(page.getByRole('button', { name: 'Blackbox', exact: true })).toHaveCount(0);
  await openChartsFromRow(page, 'web-a');
  const charts = page.locator('dialog.bbc[open]');
  await expect(charts.locator('canvas').first()).toBeVisible();
  const side = charts.locator('aside.bbc-side');
  const toggle = charts.locator('[data-bbc-side-toggle]');
  await expect(toggle).toHaveText(/^Counters \(\d+\)$/);
  await expect(toggle).toHaveAttribute('aria-expanded', 'false');
  await expect(side).toHaveClass(/\bfolded\b/);
  await toggle.click();
  await expect(toggle).toHaveAttribute('aria-expanded', 'true');
  await expect(side).not.toHaveClass(/\bfolded\b/);
  await expect(charts.getByRole('searchbox', { name: 'Find a counter' })).toBeVisible();
});

test('BBMX-2bf: when the recording cannot be read, Try again reads it and the table shows', async ({ page, allow }) => {
  allow(/status of 500/, 'the series read fails once on purpose to show Try again');
  let fail = true;
  await page.route(/\/api\/blackbox\/[^/]+\/series(\?.*)?$/, (route) => {
    if (!fail) return route.fallback();
    return route.fulfill({ status: 500, contentType: 'application/json', body: JSON.stringify({ error: 'The recording could not be read (test).' }) });
  });
  await goHome(page);
  await openChartsFromRow(page, 'web-a');
  const charts = page.locator('dialog.bbc[open]');
  const retry = charts.locator('[data-bbc-retry]');
  await expect(charts.getByRole('alert')).toBeVisible();
  await expect(retry).toHaveText('Try again');
  fail = false;
  await retry.click();
  await expect(retry).toHaveCount(0);
  await expect(charts.getByRole('alert')).toHaveCount(0);
  await expect(charts.getByRole('columnheader', { name: 'Highest at' })).toBeVisible();
});

test('BBMX-2bg: What happened explains a held-back reading under its ? button, and a crash gap marks the Windows events near it', async ({ page }) => {
  await page.route(/\/api\/blackbox\/[^/]+\/series(\?.*)?$/, async (route) => {
    const response = await route.fetch({ headers: { ...route.request().headers(), accept: 'application/json' } });
    const answer = await response.json();
    const t0 = Date.parse(answer.start), t1 = Date.parse(answer.end);
    // A Windows event time from the recording itself, or one added in the middle when the range has none.
    const eventLines = answer.lines.filter((l: { key: string }) => /^events\.level\d$/.test(l.key));
    let dot: number | undefined = eventLines.flatMap((l: { points: number[][] }) => l.points).find((p: number[]) => p[1] > 0)?.[0];
    if (dot === undefined) {
      dot = Math.round((t0 + t1) / 2);
      const key = ['events.level1', 'events.level2', 'events.level3', 'events.level4'].find((k) => !answer.lines.some((l: { key: string }) => l.key === k));
      answer.lines.push({ key, group: 'events', label: 'Windows events', unit: 'count', points: [[dot, 1, 1, 1]] });
    }
    answer.gaps.push({ from: new Date(dot - 30_000).toISOString(), to: new Date(dot + 30_000).toISOString(), seconds: 60, cause: 'crash' });
    answer.markers.push({ t: new Date(Math.round((t0 + t1) / 2) + 7_000).toISOString(), kind: 'throttled', detail: 'own-cpu:proc10' });
    await route.fulfill({ response, json: answer });
  });
  const charts = await openCharts(page);
  await charts.locator('[data-bbc-view="happened"]').click();
  await expect(charts.getByRole('heading', { name: 'Timeline of this time range' })).toBeVisible();
  await skipTourIfUp(page);

  const held = charts.locator('tr', { hasText: 'Held back: Watched programs' });
  const why = held.locator('[data-bbc-held-help]');
  await expect(why).toHaveAttribute('aria-expanded', 'false');
  await why.click();
  await expect(why).toHaveAttribute('aria-expanded', 'true');
  await expect(held.locator('.bbc-help')).toBeVisible();
  await expect(held.locator('.bbc-help')).toContainText('It had reached its processor limit.');

  const events = charts.locator('details.bbc-extra');
  await expect(events).toHaveJSProperty('open', false);
  const near = charts.locator('tr', { hasText: 'The recorder ended without a clean stop' }).locator('[data-bbc-show-near]');
  await expect(near).toHaveText(/^Show Windows events near /);
  await near.click();
  await expect(events).toHaveJSProperty('open', true);
  await expect(events.locator('li.bbc-nearby-time').first()).toBeVisible();
});
