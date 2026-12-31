// BL-1009 P-18: on a range over 2 hours the Blackbox charts ask the recorder's stored per-minute summary first, draw its lines at once and
// then read every reading as before. Path: Home > Blackbox (header) > the web-a row > Open charts. Each test starts at home.
// The demo recording (web-a, four hours) opens on Last 6 hours, a long range. Its recorder kept no summaries, so the first test checks
// the real answer (nothing is drawn from it) and the others give the summary ask an answer made from the demo's own readings, in the
// shape the server gives (lines and gaps only), and hold or fail the read of every reading to show the states in between.
import { test, expect, type Page } from '../support/fixtures';
import type { Locator, Request, Route } from '@playwright/test';
import { goHome } from '../support/ui';
import { openChartsFromRow } from '../support/bbStatus';

const SERIES = /\/api\/blackbox\/[^/]+\/series(\?.*)?$/;
const isSummaryAsk = (r: Request) => r.postDataJSON()?.storedOnly === true;
const NOTE = 'Showing the per-minute summary while every reading loads.';
const READING = 'Reading the recording…';
const shots = process.env.E2E_SHOTS;

async function openCharts(page: Page): Promise<Locator> {
  await goHome(page);
  await openChartsFromRow(page, 'web-a');
  return page.locator('dialog.bbc[open]');
}
const note = (charts: Locator) => charts.locator('[aria-live="polite"] p.bbc-note[role="status"]');
const legend = (charts: Locator) => charts.locator('.bbc-legend .bbc-lgt');

/** The summary answer of the server for this ask, made from the demo's own readings: lines and gaps, no programs, groups or SQL part. */
async function summaryOf(route: Route, change: (answer: Record<string, unknown>, ask: { start: string; end: string }) => void = () => {}) {
  const ask = route.request().postDataJSON() as { start: string; end: string };
  const response = await route.fetch({ postData: JSON.stringify({ start: ask.start, end: ask.end, points: 120 }), headers: { ...route.request().headers(), accept: 'application/json' } });
  const answer = await response.json();
  Object.assign(answer, {
    processes: [], groups: [], eventIds: [], eventProviders: [], dumps: [], hostBreaks: [], targetStates: [], sql: undefined, coveredFrom: ask.start,
    resolution: 'minute', resolutionMinutes: Math.round(answer.bucketSeconds / 60),
    summary: { source: 'mixed', summaryHours: 3, rawHours: [], notIncluded: ['groups', 'processes', 'sql'], busiestProcesses: [], say: 'Per-minute summary.', storedOnly: true }
  });
  change(answer, ask);
  await route.fulfill({ response, json: answer });
}

/** Answers the summary ask with a summary and holds every read of every reading until release() is called. */
async function summaryThenHeld(page: Page, change?: Parameters<typeof summaryOf>[1]) {
  let release = () => {};
  const held = new Promise<void>((r) => { release = r; });
  const order: string[] = [];
  await page.route(SERIES, async (route) => {
    if (isSummaryAsk(route.request())) { order.push('summary'); return summaryOf(route, change); }
    order.push('full');
    await held;
    return route.fallback();
  });
  return { release: () => release(), order };
}

// One group named for the backlog item, so a run picked by the item's id (--grep BL-1009) takes every test here.
test.describe('BL-1009 charts draw the stored summary first', () => {
  test('BL-1009-01: a long range asks the stored summary first and alone, a recorder with none draws nothing from it, and a short range does not ask', async ({ page }) => {
    const seen: Array<{ kind: string; at: 'asked' | 'answered'; body: Record<string, unknown> }> = [];
    const kind = (r: Request) => (isSummaryAsk(r) ? 'summary' : 'full');
    page.on('request', (r) => { if (r.method() === 'POST' && SERIES.test(new URL(r.url()).pathname)) seen.push({ kind: kind(r), at: 'asked', body: r.postDataJSON() }); });
    page.on('requestfinished', (r) => { if (r.method() === 'POST' && SERIES.test(new URL(r.url()).pathname)) seen.push({ kind: kind(r), at: 'answered', body: r.postDataJSON() }); });
    const summaryAnswer = page.waitForResponse((r) => SERIES.test(new URL(r.url()).pathname) && isSummaryAsk(r.request()));
    const charts = await openCharts(page);
    await expect(charts.locator('[data-bbc-preset="6h"]')).toHaveAttribute('aria-pressed', 'true');
    const answer = await (await summaryAnswer).json();
    // The demo's recorder kept no summary: the answer says so, covers only its newest hours, and the screen draws nothing from it.
    expect(answer.resolution).toBe('minute');
    expect(answer.summary.storedOnly).toBe(true);
    expect(answer.summary.summaryHours).toBe(0);
    expect(answer.summary.rawHours.length).toBeLessThanOrEqual(2);
    await expect(charts.locator('canvas').first()).toBeVisible();
    await expect(note(charts)).toHaveCount(0);
    await expect(charts.locator('[data-bbc-summary]')).toHaveCount(0);
    await expect(charts.getByRole('columnheader', { name: 'Highest at' })).toBeVisible();

    // The summary ask: the same route, the stored summaries only, none of what a summary cannot hold. It is answered before the full read is asked.
    expect(seen.slice(0, 3).map((s) => s.kind + ' ' + s.at)).toEqual(['summary asked', 'summary answered', 'full asked']);
    const ask = seen[0].body;
    expect(ask.resolution).toBe('auto');
    expect(ask.storedOnly).toBe(true);
    expect(ask).not.toHaveProperty('shape');
    expect(ask).not.toHaveProperty('sqlChecks');
    expect(Date.parse(String(ask.end)) - Date.parse(String(ask.start))).toBeGreaterThan(2 * 3_600_000);
    expect(seen.find((s) => s.kind === 'full')!.body.shape).toBe('m4');

    // Last hour is not a long range: one read, no summary ask.
    // It waits for that read's own answer and for the numbers under the chart to become the hour's: once the long range is whole, they change only
    // when another range is drawn. It does not count 'requestfinished' here: in a CI run that event did not reach the test although the hour was drawn.
    await expect(charts.locator('[data-bbc-range-said]')).toHaveText('The range is shown.');
    const numbers = charts.locator('table.bbc-figs tbody');
    const longNumbers = await numbers.innerText();
    const before = seen.length;
    const hourAnswer = page.waitForResponse((r) => {
      if (r.request().method() !== 'POST' || !SERIES.test(new URL(r.url()).pathname) || isSummaryAsk(r.request())) return false;
      const hour = r.request().postDataJSON() as { start: string; end: string };
      return Date.parse(hour.end) - Date.parse(hour.start) <= 2 * 3_600_000;
    });
    await charts.locator('[data-bbc-preset="1h"]').click();
    expect((await hourAnswer).ok()).toBe(true);
    await expect.poll(() => numbers.innerText()).not.toBe(longNumbers);
    await expect(note(charts)).toHaveCount(0);
    expect(seen.slice(before).filter((s) => s.kind === 'summary')).toEqual([]);
  });

  test('BL-1009-02: the summary lines are drawn at once with one quiet line, the other parts keep loading, and every reading takes its place', async ({ page }) => {
    const hold = await summaryThenHeld(page);
    const charts = await openCharts(page);

    // The lines are there while the read of every reading has not answered.
    await expect(note(charts)).toHaveText(NOTE);
    await expect(note(charts)).toHaveAttribute('data-bbc-summary', 'summary');
    await expect(charts.locator('canvas').first()).toBeVisible();
    await expect(legend(charts).first()).toBeVisible();
    const drawn = await legend(charts).allTextContents();
    expect(drawn.length).toBeGreaterThan(0);
    expect(hold.order).toEqual(['summary', 'full']);
    if (shots) await page.screenshot({ path: `${shots}/02-summary-1440-dark.png` });

    // What a summary does not hold is loading, never "nothing": no empty-state sentence, no table of figures, no cards yet.
    await expect(charts.getByText('No samples in this range', { exact: false })).toHaveCount(0);
    await expect(charts.getByText('Nothing is drawn yet.', { exact: true })).toHaveCount(0);
    await expect(charts.getByText('No counter matches.', { exact: true })).toHaveCount(0);
    await expect(charts.getByRole('columnheader', { name: 'Highest at' })).toHaveCount(0);
    // The words about the summary stand only where its lines are: the programs and the other views say that they are being read.
    await charts.locator('[data-bbc-tab="processes"]').click();
    await expect(note(charts)).toHaveText(READING);
    await expect(charts.locator('[data-bbc-summary]')).toHaveCount(0);
    await expect(charts.locator('.bbc-empty')).toHaveCount(0);
    await charts.locator('[data-bbc-tab="counters"]').click();
    for (const view of ['happened', 'latest', 'everything']) {
      await charts.locator(`[data-bbc-view="${view}"]`).click();
      await expect(note(charts)).toHaveText(READING);
    }
    await charts.locator('[data-bbc-view="charts"]').click();
    await expect(note(charts)).toHaveText(NOTE);
    await expect(legend(charts).first()).toBeVisible();

    // Every reading arrives: the note goes, the same lines stay picked, and the screen is the one it always was.
    hold.release();
    await expect(note(charts)).toHaveCount(0);
    await expect(charts.locator('[data-bbc-summary]')).toHaveCount(0);
    await expect(charts.getByRole('columnheader', { name: 'Highest at' })).toBeVisible();
    expect(await legend(charts).allTextContents()).toEqual(drawn);
    await expect(charts.getByText(/^Each point is the average over /)).toBeVisible();
    if (shots) await page.screenshot({ path: `${shots}/02-full-1440-dark.png` });
  });

  test('BL-1009-03: a summary that holds only part of the range says from when', async ({ page }) => {
    // The summary starts an hour and a half into the range (more than half of it is there, so it is drawn).
    let from = '';
    const hold = await summaryThenHeld(page, (answer, ask) => {
      const start = Date.parse(ask.start) + 90 * 60_000;
      from = new Date(start).toISOString();
      answer.coveredFrom = from;
      for (const line of answer.lines as Array<{ points: number[][] }>) line.points = line.points.filter((p) => p[0] >= start);
      (answer.summary as Record<string, unknown>).limited = true;
    });
    const charts = await openCharts(page);
    await expect(note(charts)).toHaveText(/^Showing the per-minute summary from .+ while every reading loads\.$/);
    // The time is the summary's start in the zone the screen shows (UTC here), to the minute.
    expect(await note(charts).textContent()).toContain(from.slice(11, 16));
    await expect(charts.locator('canvas').first()).toBeVisible();
    hold.release();
    await expect(note(charts)).toHaveCount(0);
  });

  test('BL-1009-04: when every reading fails after the summary was drawn, the lines stay and the screen says what they are; Try again reads it', async ({ page, allow }) => {
    allow(/status of 500/, 'the read of every reading fails once on purpose');
    let fail = true;
    await page.route(SERIES, async (route) => {
      if (isSummaryAsk(route.request())) return summaryOf(route);
      if (!fail) return route.fallback();
      return route.fulfill({ status: 500, contentType: 'application/json', body: JSON.stringify({ error: 'The recording could not be read (test).' }) });
    });
    const charts = await openCharts(page);
    const alert = charts.getByRole('alert');
    // What the lines are, then the reason in the words every failed read of this screen uses.
    await expect(alert).toContainText(/^These lines show per-minute figures, not every reading\. Every reading could not be loaded: \S.{20,}/);
    await expect(charts.locator('canvas').first()).toBeVisible();
    await expect(legend(charts).first()).toBeVisible();
    await expect(note(charts)).toHaveCount(0);
    if (shots) await page.screenshot({ path: `${shots}/04-failed-1440-dark.png` });
    // Where no summary line is drawn, only the reason is said.
    await charts.locator('[data-bbc-view="latest"]').click();
    await expect(alert).not.toContainText('per-minute');
    await expect(alert).toContainText(/\S.{20,}/);
    await charts.locator('[data-bbc-view="charts"]').click();
    await expect(alert).toContainText('per-minute figures');

    // The button is reached by keyboard and reads every reading.
    const retry = charts.locator('[data-bbc-retry]');
    await retry.focus();
    await expect(retry).toBeFocused();
    fail = false;
    await page.keyboard.press('Enter');
    await expect(alert).toHaveCount(0);
    await expect(note(charts)).toHaveCount(0);
    await expect(charts.getByRole('columnheader', { name: 'Highest at' })).toBeVisible();
  });

  test('BL-1009-05: a summary that is not quick is given up, and every reading is read without it', async ({ page }) => {
    const order: Array<{ kind: string; at: number }> = [];
    let summaryEnded = '';
    page.on('requestfailed', (r) => { if (SERIES.test(new URL(r.url()).pathname) && isSummaryAsk(r)) summaryEnded = r.failure()?.errorText ?? 'failed'; });
    await page.route(SERIES, async (route) => {
      const summary = isSummaryAsk(route.request());
      order.push({ kind: summary ? 'summary' : 'full', at: Date.now() });
      // The summary ask is never answered.
      if (!summary) return route.fallback();
    });
    const charts = await openCharts(page);
    await expect(charts.getByRole('columnheader', { name: 'Highest at' })).toBeVisible();
    await expect(note(charts)).toHaveCount(0);
    expect(order.map((o) => o.kind).slice(0, 2)).toEqual(['summary', 'full']);
    // The full read starts when the wait for the summary is over (3 seconds), and the summary ask is dropped then, not left running beside it.
    const waited = order[1].at - order[0].at;
    expect(waited).toBeGreaterThanOrEqual(2_500);
    expect(waited).toBeLessThan(6_000);
    await expect.poll(() => summaryEnded).toContain('ERR_ABORTED');
    await expect(charts.locator('[data-bbc-summary]')).toHaveCount(0);
  });

  test('BL-1009-06: picking another range while the summary is shown drops the read in flight and shows the new range alone', async ({ page }) => {
    const dropped: string[] = [];
    page.on('requestfailed', (r) => { if (SERIES.test(new URL(r.url()).pathname) && !isSummaryAsk(r)) dropped.push(r.failure()?.errorText ?? 'failed'); });
    let hold6h = true;
    let release = () => {};
    const held = new Promise<void>((r) => { release = r; });
    await page.route(SERIES, async (route) => {
      const body = route.request().postDataJSON() as { start: string; end: string };
      if (isSummaryAsk(route.request())) return summaryOf(route);
      if (hold6h && Date.parse(body.end) - Date.parse(body.start) > 2 * 3_600_000) await held;
      return route.fallback().catch(() => {});
    });
    const charts = await openCharts(page);
    await expect(note(charts)).toHaveText(NOTE);

    await charts.locator('[data-bbc-preset="1h"]').click();
    await expect(charts.locator('[data-bbc-preset="1h"]')).toHaveAttribute('aria-pressed', 'true');
    await expect.poll(() => dropped.length).toBeGreaterThan(0);
    await expect(charts.getByRole('columnheader', { name: 'Highest at' })).toBeVisible();
    await expect(note(charts)).toHaveCount(0);
    await expect(charts.locator('[data-bbc-summary]')).toHaveCount(0);
    // The late answer of the dropped read changes nothing.
    release();
    await expect(note(charts)).toHaveCount(0);
    await expect(charts.locator('[data-bbc-preset="1h"]')).toHaveAttribute('aria-pressed', 'true');

    // Back on the long range with every reading on screen, closing and opening the charts asks again and ends on the full screen.
    hold6h = false;
    await charts.locator('[data-bbc-preset="6h"]').click();
    await expect(charts.getByRole('columnheader', { name: 'Highest at' })).toBeVisible();
    await expect(note(charts)).toHaveCount(0);
    await charts.locator('[data-bbc-close]').click();
    await expect(page.locator('dialog.bbc')).toHaveCount(0);
  });

  test('BL-1009-08: on a range read in parts, the loaded part shows every reading and the summary stays before it until the rest is loaded', async ({ page }) => {
    // Five days of saved readings, so the range is read in parts of a day, newest first (as in bb-charts-range.spec.ts).
    await page.route(/\/api\/blackbox(\?.*)?$/, async (route) => {
      const response = await route.fetch();
      const body = await response.json();
      for (const item of body.items ?? []) if (item.facts) item.facts.firstSample = '2026-10-15T00:00:00.000Z';
      await route.fulfill({ response, json: body });
    });
    let reads = 0;
    let release = () => {};
    const held = new Promise<void>((r) => { release = r; });
    await page.route(SERIES, async (route) => {
      if (isSummaryAsk(route.request())) {
        // The summary holds the whole range: the demo's four hours, and the same lines two days earlier.
        return summaryOf(route, (answer) => {
          answer.oldestSaved = '2026-10-15T00:00:00.000Z';
          // The older points stand at 987654, so a figure worked out from them would show it.
          for (const line of answer.lines as Array<{ points: number[][] }>) line.points = [...line.points.map((p) => [p[0] - 48 * 3_600_000, 987_654, 987_654, 987_654]), ...line.points];
        });
      }
      // The newest part is read; every older part waits.
      if (++reads > 1) await held;
      const response = await route.fetch({ headers: { ...route.request().headers(), accept: 'application/json' } });
      const answer = await response.json();
      answer.oldestSaved = '2026-10-15T00:00:00.000Z';
      await route.fulfill({ response, json: answer });
    });
    const charts = await openCharts(page);
    await expect(charts.locator('[data-bbc-preset="7d"]')).toHaveAttribute('aria-pressed', 'true');
    const line = note(charts);
    await expect(line).toHaveAttribute('data-bbc-summary', 'mixed');
    // One fixed sentence, so a screen reader says it once and not again for every part that arrives.
    await expect(line).toHaveText('Before the loaded part, the lines show the per-minute summary until every reading is loaded.');
    // Every reading of the loaded part is on screen as always: its table, its list, and the control that stops the rest.
    await expect(charts.getByRole('columnheader', { name: 'Highest at' })).toBeVisible();
    // Its figures say "loaded part only", so nothing of the summary is in them.
    await expect(charts.locator('table.bbc-figs caption')).toContainText('loaded part only');
    const loadedFigures = await charts.locator('table.bbc-figs tbody').innerText();
    expect(loadedFigures).not.toMatch(/987|988/);
    await expect(charts.locator('[data-bbc-load-stop]')).toBeVisible();
    if (shots) await page.screenshot({ path: `${shots}/08-mixed-1440-dark.png` });

    // Stopped: the summary still stands in before the loaded part, and the screen says so.
    await charts.locator('[data-bbc-load-stop]').click();
    await expect(charts.locator('[data-bbc-load-rest]')).toBeFocused();
    await expect(line).toHaveAttribute('data-bbc-summary', 'mixed');
    release();
    await charts.locator('[data-bbc-load-rest]').click();
    await expect(charts.locator('[data-bbc-load-rest], [data-bbc-load-stop]')).toHaveCount(0);
    await expect(line).toHaveCount(0);
    await expect(charts.locator('[data-bbc-summary]')).toHaveCount(0);
  });

  for (const size of [{ width: 1440, height: 900 }, { width: 390, height: 844 }]) {
    for (const theme of ['dark', 'light'] as const) {
      test(`BL-1009-07: the summary line fits and is read out at ${size.width} px, ${theme}`, async ({ page }) => {
        // Home is reached at the wide size (its button folds away on a narrow header); the charts open at the size under test.
        await goHome(page);
        await page.setViewportSize(size);
        // The narrow header folds the Blackbox button into More a moment after the resize: wait for that before opening.
        if (size.width < 600) await expect(page.getByRole('button', { name: 'Blackbox', exact: true })).toBeHidden();
        const hold = await summaryThenHeld(page);
        await openChartsFromRow(page, 'web-a');
        const charts = page.locator('dialog.bbc[open]');
        await page.evaluate((t) => document.documentElement.setAttribute('data-theme', t), theme);
        const line = note(charts);
        await expect(line).toHaveText(NOTE);
        // A polite live region, so a screen reader says it once without taking focus.
        await expect(charts.locator('[aria-live="polite"]').filter({ has: page.locator('p.bbc-note[role="status"]') })).toHaveCount(1);
        await expect(line).toBeVisible();
        const box = (await line.boundingBox())!;
        expect(box.x).toBeGreaterThanOrEqual(0);
        expect(box.x + box.width).toBeLessThanOrEqual(size.width);
        expect(await page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth)).toBe(true);
        // The words can be read against the page: the note's own colour, not a faded one.
        const colours = await line.evaluate((el) => { const s = getComputedStyle(el); return { color: s.color, opacity: s.opacity, visibility: s.visibility }; });
        expect(colours.opacity).toBe('1');
        expect(colours.visibility).toBe('visible');
        await expect(charts.locator('canvas').first()).toBeVisible();
        if (shots) await page.screenshot({ path: `${shots}/07-summary-${size.width}-${theme}.png` });
        hold.release();
        await expect(line).toHaveCount(0);
        if (shots) await page.screenshot({ path: `${shots}/07-full-${size.width}-${theme}.png` });
      });
    }
  }
});
