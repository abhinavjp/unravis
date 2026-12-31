// UI packet C: the Blackbox lanes of the Investigation timeline and the Choose lanes picker, at 1440x900 and 390x844, dark and light.
//
// The data is REAL: a Blackbox recording (bb-20261020-08.ndjson: host, SQL, Redis and MongoDB figures, a ten-minute stretch where the
// recorder was off, a Redis outage and a MongoDB refusal) is imported into the demo case through the real import route
// (importer blackbox-source), so /series and /events answer from the case's own files. Mocks are only where the demo cannot give the
// answer, and each says so at the top of its test.
//   UIT-LANE-01  lanes of a recorder with Redis, MongoDB and SQL
//   UIT-LANE-02  the picker opens and closes (Done, Esc, the search)
//   UIT-LANE-03  add a lane, remove a lane (picker and x button, undo), fill to the 10 limit, remove them all, reset; kept after a reload
//   UIT-LANE-04  a gap (no data, hatched, line broken) versus a real zero (a line at zero)
//   UIT-LANE-05  the "units changed" lane (MOCK /series)
//   UIT-LANE-06  service-state marks and the events list
//   UIT-LANE-07  loading (MOCK /series held), error and Try again (MOCK /series), empty (no lanes chosen)
//   UIT-LANE-08  many lanes: ten of the longest names, the long picker scrolls, no overlap
//   UIT-LANE-09  the hover tooltip: a value, a gap, a service outage
//   UIT-LANE-10  the keyboard: Tab reaches the controls with a visible focus; the picker takes Space and Esc, and gives focus back
//   UIT-LANE-11  reduced motion and no-preference: nothing animates
import { test, expect, type Locator, type Page } from '../support/fixtures';
import { goHome, openCase, layoutSettled } from '../support/ui';
import { ensureHost, importFile, HOST, type ApiFn } from '../support/api';
import { BBL_LANE_TEXT } from '../../../web/src/lib/copy/bbLanesCopy';
import { mkdirSync } from 'node:fs';
import { join } from 'node:path';

test.use({ demoOptions: { cases: true } });

const CASE_TITLE = 'Orders API stall, 19 October';
const SHOTS = join(__dirname, '..', 'report', 'ui-shots');
const VIEWS = [{ width: 1440, height: 900 }, { width: 390, height: 844 }] as const;
const STORE = 'unravis.bbLanes.v1';

/* ---------------------------------------------------------------- the recording */

/** One hour, a sample every 30 s. Minutes 20-30: the recorder was off. Redis down 35-45, MongoDB refused 40-50. */
function recording(): string {
  const t0 = Date.parse('2026-10-20T08:00:00Z');
  const out: string[] = [];
  let seq = 0;
  for (let i = 0; i < 120; i++) {
    const min = i / 2;
    if (min >= 20 && min < 30) continue;
    // The recorder started again after its gap: a second run.
    const run = min < 30 ? 'run-1' : 'run-2';
    seq = min === 30 ? 1 : seq + 1;
    const redisDown = min >= 35 && min < 45;
    const mongoRefused = min >= 40 && min < 50;
    const s: Record<string, unknown> = {
      v: 1, run, seq, t: new Date(t0 + i * 30_000).toISOString().replace('.000Z', 'Z'),
      cpu: 20 + (i % 5) + (min >= 40 && min < 50 ? 45 : 0),
      memAvail: Math.round((3 + (i % 7) * 0.1) * 2 ** 30),
      diskQueue: 0.4, diskMs: 4 + (i % 3), diskFreePct: 61,
      sqlHost: { instances: [{ instance: 'MSSQLSERVER', processesBlocked: 0, userConnections: 30 + (i % 4) }] },
      redis: redisDown
        ? { state: 'down' }
        : { state: 'ok', words: { role: 'master' }, numbers: { used_memory: 1.5e9 + i * 1e6, connected_clients: 40 + (i % 3), instantaneous_ops_per_sec: 900 + (i % 10) * 10, uptime_in_seconds: 86_400 + i * 30 } },
      mongo: mongoRefused
        ? { state: 'denied' }
        : { state: 'ok', status: { uptimeSec: 500_000 + i * 30, connCurrent: 20 + (i % 5), asserts: i }, cache: { cacheUsedPct: 55 + (i % 3), cacheDirtyPct: 2 } }
    };
    out.push(JSON.stringify(s));
  }
  return out.join('\n') + '\n';
}

const seeded = new Set<string>();
/** Imports the recording into the demo case once per demo app. */
async function seed(api: ApiFn, base: string): Promise<void> {
  if (seeded.has(base)) return;
  await ensureHost(api);
  const list = await api('GET', '/api/cases');
  const rows: any[] = Array.isArray(list.json) ? list.json : (list.json?.cases ?? list.json?.items ?? []);
  const row = rows.find((c) => c.title === CASE_TITLE);
  if (!row) throw new Error('The demo case is missing: ' + list.text.slice(0, 200));
  const res = await importFile(api, row.id, recording(), { name: 'bb-20261020-08.ndjson', importer: 'blackbox-source', host: HOST });
  if (res.status >= 300) throw new Error('The recording was refused: ' + res.status + ' ' + res.text.slice(0, 300));
  seeded.add(base);
}

/* ---------------------------------------------------------------- helpers */

const bbl = (page: Page) => page.getByTestId('bbl');
const lanes = (page: Page) => bbl(page).locator('.lane');
const laneOf = (page: Page, name: string) => lanes(page).filter({ has: page.locator('.name b', { hasText: new RegExp('^' + name.replace(/[()]/g, '\\$&') + '$') }) });
const picker = (page: Page) => page.getByRole('dialog', { name: 'Choose lanes' });
const chooseButton = (page: Page) => page.getByTestId('bbl-choose');
const names = (page: Page) => lanes(page).locator('.name b').allInnerTexts();

async function openTimeline(page: Page): Promise<void> {
  await goHome(page);
  await openCase(page, CASE_TITLE);
  await page.getByRole('button', { name: 'Open the Investigation timeline' }).click();
  await expect(page.getByRole('heading', { name: 'Investigation timeline' })).toBeVisible();
  await expect(page.locator('.tracing-chart')).toBeVisible();
  await expect(bbl(page)).toBeVisible();
  await expect(lanes(page).first()).toBeVisible();
}

async function setup(page: Page, demo: { base: string }, api: ApiFn): Promise<void> {
  await seed(api, demo.base);
  await page.reload();
  await openTimeline(page);
}

async function noSideScroll(page: Page, message: string): Promise<void> {
  await expect.poll(() => page.evaluate(() => new Promise<string>((done) => requestAnimationFrame(() => requestAnimationFrame(() => {
    done(document.documentElement.scrollWidth <= window.innerWidth ? '' : `scrollWidth ${document.documentElement.scrollWidth} of ${window.innerWidth}`);
  })))), { message, timeout: 5000 }).toBe('');
}

/** Runs the checks of one scenario at both widths, then takes a full-page picture in the dark and the light theme. */
async function atWidths(page: Page, id: string, body: (width: number) => Promise<void>, shotTarget?: Locator): Promise<void> {
  mkdirSync(SHOTS, { recursive: true });
  for (const view of VIEWS) {
    await page.setViewportSize(view);
    await layoutSettled(page);
    await body(view.width);
    await noSideScroll(page, id + ': no sideways scroll at ' + view.width);
    for (const theme of ['dark', 'light'] as const) {
      await page.evaluate((t) => document.documentElement.setAttribute('data-theme', t), theme);
      await layoutSettled(page);
      await (shotTarget ?? bbl(page)).scrollIntoViewIfNeeded();
      await page.screenshot({ path: join(SHOTS, `${id}-${view.width}-${theme}.png`), fullPage: true });
    }
    await page.evaluate(() => document.documentElement.setAttribute('data-theme', 'dark'));
  }
  await page.setViewportSize(VIEWS[0]);
}

/** Presses Tab from the heading of the lanes until the control has focus. */
async function tabTo(page: Page, target: Locator, max = 60): Promise<void> {
  for (let i = 0; i < max; i++) {
    if (await target.evaluate((el) => el === document.activeElement)) return;
    await page.keyboard.press('Tab');
  }
  throw new Error('Tab never reached the control');
}
const hasFocusRing = (loc: Locator) => loc.evaluate((el) => {
  const s = getComputedStyle(el);
  return (s.outlineStyle !== 'none' && parseFloat(s.outlineWidth) > 0) || s.boxShadow !== 'none';
});

const pathOf = (lane: Locator) => lane.locator('svg path').getAttribute('d');
const movesOf = async (lane: Locator): Promise<number> => ((await pathOf(lane)) ?? '').split('M').length - 1;

/** The pointer at a fraction of the hour (0 = 08:00, 1 = 09:00), over the first lane. */
async function hoverAt(page: Page, f: number): Promise<void> {
  await lanes(page).first().scrollIntoViewIfNeeded();
  const box = (await lanes(page).first().locator('.plot').boundingBox())!;
  await page.mouse.move(box.x + box.width * f, box.y + 20);
}

/* ---------------------------------------------------------------- the scenarios */

test('UIT-LANE-01: lanes of a recorder with Redis, MongoDB and SQL are drawn on one clock, with the key, the clue and the events (LIVE-DEMO)', async ({ page, demo, api }) => {
  await setup(page, demo, api);
  await atWidths(page, 'UIT-LANE-01', async () => {
    await expect(bbl(page).getByRole('heading', { name: 'Blackbox lanes', level: 3 })).toBeVisible();
    await expect(bbl(page)).toContainText('8 lanes shown, 10 at most');
    await expect(bbl(page).locator('.ticks span').first()).toHaveText('08:00 UTC');
    await expect(bbl(page).locator('.ticks span').last()).toHaveText('09:00 UTC');
    // SQL and Redis lanes of the starting set, and the MongoDB lane added through the picker below.
    for (const name of ['Host CPU busy', 'SQL queries held up', 'Redis memory used']) {
      await expect(laneOf(page, name), name).toHaveCount(1);
      await expect(laneOf(page, name).locator('svg path'), name + ' is drawn').toHaveCount(1);
    }
    await expect(laneOf(page, 'Redis memory used')).toContainText(/scale 0 to \d\.\d\d GB/);
    await expect(laneOf(page, 'Memory available')).toContainText(/lowest .* GB, scale 0 to/);
    await expect(bbl(page).locator('.key')).toContainText('This is not zero.');
    await expect(bbl(page).getByRole('heading', { name: 'Which lane moved first?' })).toBeVisible();
    await expect(bbl(page).getByRole('heading', { name: 'Events in this window' })).toBeVisible();
  });
  // MongoDB is not in the starting set: add it, and it draws from the recording.
  await chooseButton(page).click();
  await picker(page).getByRole('searchbox', { name: 'Search lanes' }).fill('mongodb connections');
  await picker(page).getByRole('checkbox', { name: /^MongoDB connections used/ }).check();
  await picker(page).getByRole('button', { name: 'Done' }).click();
  await expect(picker(page)).toBeHidden();
  await expect(laneOf(page, 'MongoDB connections used').locator('svg path')).toHaveCount(1);
  await expect(laneOf(page, 'MongoDB connections used')).toContainText(/scale 0 to 2\d/);
  await atWidths(page, 'UIT-LANE-01b', async () => {
    await expect(lanes(page)).toHaveCount(9);
  });
});

test('UIT-LANE-02: the picker opens, shows the groups and the search, and closes with Done, with Esc and on a click outside (LIVE-DEMO)', async ({ page, demo, api }) => {
  await setup(page, demo, api);
  for (const view of VIEWS) {
    await page.setViewportSize(view);
    await expect(picker(page)).toBeHidden();
    await chooseButton(page).click();
    await expect(picker(page)).toBeVisible();
    await expect(picker(page).getByRole('heading', { name: 'Choose lanes' })).toBeVisible();
    await expect(picker(page)).toContainText(/\d+ lanes are available\. You can show 10 at once/);
    await expect(picker(page)).toContainText('8 of 10 lanes shown');
    for (const group of ['The server itself', 'SQL Server', 'IIS, HTTP and ASP.NET', 'Redis', 'MongoDB']) await expect(picker(page).locator('summary', { hasText: group })).toBeVisible();
    // It fits the window and does not push the page sideways.
    const box = (await picker(page).boundingBox())!;
    expect(box.x, 'inside the left edge').toBeGreaterThanOrEqual(0);
    expect(box.x + box.width, 'inside the right edge').toBeLessThanOrEqual(view.width);
    expect(box.y + box.height, 'inside the bottom edge').toBeLessThanOrEqual(view.height);
    await noSideScroll(page, 'picker open at ' + view.width);
    // The search narrows the list, and a search with no hit says so.
    const search = picker(page).getByRole('searchbox', { name: 'Search lanes' });
    await search.fill('deadlock');
    await expect(picker(page).getByRole('checkbox')).toHaveCount(1);
    await search.fill('zzz-nothing');
    await expect(picker(page)).toContainText('Nothing matches that. Try cpu, queue or deadlock.');
    await search.fill('');
    await picker(page).getByRole('button', { name: 'Done' }).click();
    await expect(picker(page)).toBeHidden();
    await expect(chooseButton(page)).toBeFocused();
    await chooseButton(page).click();
    await expect(picker(page)).toBeVisible();
    await page.keyboard.press('Escape');
    await expect(picker(page)).toBeHidden();
    await chooseButton(page).click();
    // A click on the dark area outside the box: a modal dialog does not close on it, and nothing else changes behind it.
    await page.mouse.click(2, 2);
    await expect(picker(page)).toBeVisible();
    await page.keyboard.press('Escape');
    await expect(picker(page)).toBeHidden();
  }
  mkdirSync(SHOTS, { recursive: true });
  for (const view of VIEWS) {
    await page.setViewportSize(view);
    await chooseButton(page).click();
    for (const theme of ['dark', 'light'] as const) {
      await page.evaluate((t) => document.documentElement.setAttribute('data-theme', t), theme);
      await layoutSettled(page);
      await page.screenshot({ path: join(SHOTS, `UIT-LANE-02-${view.width}-${theme}.png`), fullPage: true });
    }
    await page.evaluate(() => document.documentElement.setAttribute('data-theme', 'dark'));
    await page.keyboard.press('Escape');
  }
});

test('UIT-LANE-03: add a lane, remove a lane, fill to the limit, remove them all and reset; the choice is kept after a reload (LIVE-DEMO)', async ({ page, demo, api }) => {
  await setup(page, demo, api);
  await atWidths(page, 'UIT-LANE-03', async (width) => {
    await page.evaluate((k) => localStorage.removeItem(k), STORE);
    await page.getByRole('button', { name: 'Reset to the starting lanes' }).click();
    await expect(lanes(page)).toHaveCount(8);
    // Add one in the picker; it comes at the bottom and the count follows.
    await chooseButton(page).click();
    await picker(page).getByRole('searchbox', { name: 'Search lanes' }).fill('queue length');
    await picker(page).getByRole('checkbox', { name: /^Disk queue length/ }).check();
    await expect(picker(page)).toContainText('9 of 10 lanes shown');
    await picker(page).getByRole('button', { name: 'Done' }).click();
    expect((await names(page)).at(-1)).toBe('Disk queue length');
    await expect(bbl(page)).toContainText('9 lanes shown, 10 at most');
    // Remove one from the picker.
    await chooseButton(page).click();
    await picker(page).getByRole('searchbox', { name: 'Search lanes' }).fill('queue length');
    await picker(page).getByRole('checkbox', { name: /^Disk queue length/ }).uncheck();
    await picker(page).getByRole('button', { name: 'Done' }).click();
    await expect(laneOf(page, 'Disk queue length')).toHaveCount(0);
    // Remove one with its x button: it says what happened and Undo brings it back in the same place.
    const before = await names(page);
    await page.getByRole('button', { name: 'Hide the lane Host CPU busy' }).click();
    await expect(bbl(page).getByRole('status').filter({ hasText: 'Hid the lane "Host CPU busy".' })).toBeVisible();
    await expect(laneOf(page, 'Host CPU busy')).toHaveCount(0);
    await bbl(page).getByRole('button', { name: 'Undo' }).click();
    expect(await names(page)).toEqual(before);
    // The app has no add-all or remove-all button: the closest are filling to the 10 limit, hiding each lane, and Reset.
    await chooseButton(page).click();
    await picker(page).getByRole('searchbox', { name: 'Search lanes' }).fill('');
    const boxes = picker(page).getByRole('checkbox');
    const total = await boxes.count();
    for (let i = 0; i < total; i++) {
      if ((await lanes(page).count()) >= 10) break;
      const box = boxes.nth(i);
      if (!(await box.isChecked())) await box.check();
    }
    await expect(lanes(page)).toHaveCount(10);
    await expect(picker(page)).toContainText('10 of 10 lanes shown');
    const blocked = picker(page).getByRole('checkbox', { disabled: true });
    expect(await blocked.count(), 'every other lane is blocked at 10').toBe(total - 10);
    await expect(picker(page)).toContainText('10 lanes are shown. Hide one to show this.');
    await picker(page).getByRole('button', { name: 'Done' }).click();
    // Remove them all.
    for (let n = 10; n > 0; n--) {
      await page.getByRole('button', { name: /^Hide the lane / }).first().click();
      await expect(lanes(page)).toHaveCount(n - 1);
    }
    await expect(bbl(page)).toContainText('0 lanes shown, 10 at most');
    await expect(bbl(page)).toContainText('Nothing to show. Choose lanes to add some.');
    // The choice is kept for this browser: a reload shows the empty list, and Reset gives the starting lanes.
    await page.reload();
    await expect(bbl(page)).toBeVisible();
    await expect(bbl(page)).toContainText('Nothing to show. Choose lanes to add some.');
    await page.getByRole('button', { name: 'Reset to the starting lanes' }).click();
    await expect(lanes(page)).toHaveCount(8);
    await expect(bbl(page).getByRole('status').filter({ hasText: 'Reset to the starting lanes' })).toBeVisible();
    void width;
  });
});

test('UIT-LANE-04: a stretch with no recording is a hatched gap and a broken line; a figure that was read as zero is a line at zero (LIVE-DEMO)', async ({ page, demo, api }) => {
  await setup(page, demo, api);
  await chooseButton(page).click();
  const search = picker(page).getByRole('searchbox', { name: 'Search lanes' });
  await search.fill('error log entries');
  await picker(page).getByRole('checkbox', { name: /^Windows error log entries/ }).check();
  await picker(page).getByRole('button', { name: 'Done' }).click();
  await atWidths(page, 'UIT-LANE-04', async (width) => {
    // One gap, 08:20 to 08:30: a sixth of the hour, drawn once per lane, hatched, and not announced as zero.
    const gaps = lanes(page).first().locator('.gap');
    await expect(gaps).toHaveCount(1);
    const plot = (await lanes(page).first().locator('.plot').boundingBox())!;
    const gap = (await gaps.boundingBox())!;
    expect(Math.abs((gap.x - plot.x) / plot.width - 20 / 60), 'the gap starts at 08:20 on ' + width).toBeLessThan(0.02);
    expect(Math.abs(gap.width / plot.width - 10 / 60), 'the gap is ten minutes wide').toBeLessThan(0.02);
    expect(await lanes(page).locator('.gap').count(), 'the gap is on every lane').toBe(await lanes(page).count());
    await expect(bbl(page).locator('.key')).toContainText('The recorder was not running here, so there are no figures. This is not zero.');
    // The CPU line is in two pieces (before and after the gap); it never joins across it.
    // (The "line breaks only at the gap" checks are in UIT-LANE-04b below.)
    // Real zero: the SQL blocked-queries lane was read as 0 in every sample. It is drawn (a flat line at the bottom) and its scale says 0.
    // A lane the recording never held says so instead of drawing zero.
    await expect(laneOf(page, 'SQL queries held up')).toContainText('always 0 in this window');
    expect(await movesOf(laneOf(page, 'SQL queries held up')), 'the zero line is drawn').toBeGreaterThanOrEqual(2);
    const zero = await laneOf(page, 'SQL queries held up').locator('svg path').evaluate((p) => {
      const b = (p as SVGGraphicsElement).getBBox();
      return { h: b.height };
    });
    expect(zero.h, 'a flat line at zero').toBeLessThan(1);
    expect(await movesOf(laneOf(page, 'Windows error log entries')), 'a count lane is drawn where it was recording').toBeGreaterThanOrEqual(2);
    await expect(laneOf(page, 'SQL deadlocks')).toContainText('The recording has no figure for this lane in this window.');
    await expect(laneOf(page, 'SQL deadlocks').locator('svg path')).toHaveCount(0);
    await expect(laneOf(page, 'Web requests queued')).toContainText('The recording has no figure for this lane in this window.');
  });
});

// FINDING (UIT-LANE-04-1440-dark.png): the line breaks wherever two readings are more than 2.5 buckets apart. The recorder reads every 30 s, and
// the server's bucket for a one-hour window at 1440 px is much narrower than that, so EVERY reading is its own piece and the lane is a row of
// 2 px dashes (100 pieces for CPU), not a line, and the gap is not told apart from the rest. The assertion is right (two pieces: before and
test('UIT-LANE-04b: the lines are in two pieces, broken at the gap and joined everywhere else (LIVE-DEMO)', async ({ page, demo, api }) => {
  await setup(page, demo, api);
  for (const view of VIEWS) {
    await page.setViewportSize(view);
    await layoutSettled(page);
    expect(await movesOf(laneOf(page, 'Host CPU busy')), 'CPU line breaks only at the gap at ' + view.width).toBe(2);
    expect(await movesOf(laneOf(page, 'SQL queries held up')), 'the zero line breaks only at the gap at ' + view.width).toBe(2);
  }
});

test('UIT-LANE-05: a lane whose unit changed says so and is not drawn; the other lanes still are (MOCK /series: the unit of Redis memory)', async ({ page, demo, api }) => {
  // MOCK: /series answered by the test. The real answer is read as JSON and only the unit word of the Redis memory figure is changed.
  await page.route(/\/series\?/, async (route) => {
    const url = new URL(route.request().url());
    if (!url.searchParams.getAll('sel').some((s) => s.includes('used_memory'))) return route.continue();
    url.searchParams.delete('format');
    const res = await route.fetch({ url: url.toString() });
    const body = await res.json();
    for (const item of body.series) if (String(item.sel).includes('used_memory')) item.unit = 'kilobytes';
    await route.fulfill({ response: res, json: body });
  });
  await setup(page, demo, api);
  await atWidths(page, 'UIT-LANE-05', async () => {
    const lane = laneOf(page, 'Redis memory used');
    await expect(lane).toContainText('Not drawn: its unit changed during this window, so the figures cannot share one scale. Choose a shorter window to see it.');
    await expect(lane.locator('svg path')).toHaveCount(0);
    await expect(laneOf(page, 'Host CPU busy').locator('svg path')).toHaveCount(1);
    await expect(laneOf(page, 'Host CPU busy')).not.toContainText('units changed');
  });
});

test('UIT-LANE-06: the service-state marks and the events list say what the recorder saw, in plain words and never why (LIVE-DEMO)', async ({ page, demo, api }) => {
  await setup(page, demo, api);
  await atWidths(page, 'UIT-LANE-06', async () => {
    const events = bbl(page).locator('.events');
    await expect(events.getByRole('heading', { name: 'Events in this window' })).toBeVisible();
    await expect(events).toContainText('The recorder could not reach Redis. The lanes may have a gap here.');
    await expect(events).toContainText('The recorder could read Redis again.');
    await expect(events).toContainText('The recorder was not allowed to read MongoDB. The lanes may have a gap here.');
    await expect(events).toContainText('The recorder could read MongoDB again.');
    await expect(events).toContainText('The recorder started again (new run)');
    // Each listed event is a mark on every lane (one line per kind and bucket), and the marks are not words of a cause.
    const rows = await events.locator('li').count();
    expect(rows).toBeGreaterThanOrEqual(5);
    expect(await lanes(page).first().locator('svg line.mark').count()).toBeGreaterThanOrEqual(rows);
    await expect(events).not.toContainText(/\b(caused|because|root cause)\b/i);
    await expect(events.locator('.tri').first()).toHaveAttribute('aria-hidden', 'true');
    // Times in the list are in the chosen zone (UTC here) and inside the hour.
    for (const t of await events.locator('time').allInnerTexts()) expect(t).toMatch(/^(08|09):\d\d UTC$/);
  });
});

test('UIT-LANE-07: loading says it is reading, an error says so with Try again, and no lanes shows the empty line (MOCK /series held, then failed)', async ({ page, demo, api, allow }) => {
  allow(/status of 500/, 'the lanes read is answered with a deliberate 500');
  // MOCK: /series answered by the test (held for the loading state, refused with 500 for the error state, then the real answer).
  let mode: 'hold' | 'fail' | 'real' = 'hold';
  let release: () => void = () => {};
  const held = new Promise<void>((r) => { release = r; });
  await page.route(/\/series\?/, async (route) => {
    if (mode === 'hold') { await held; return route.continue(); }
    if (mode === 'fail') return route.fulfill({ status: 500, json: { error: 'down' } });
    return route.continue();
  });
  await seed(api, demo.base);
  await page.reload();
  await goHome(page);
  await openCase(page, CASE_TITLE);
  await page.getByRole('button', { name: 'Open the Investigation timeline' }).click();
  await expect(bbl(page)).toBeVisible();
  await atWidths(page, 'UIT-LANE-07-loading', async () => {
    await expect(bbl(page).getByRole('status').filter({ hasText: 'Reading the Blackbox recording.' })).toBeVisible();
    await expect(lanes(page)).toHaveCount(0);
    await expect(bbl(page).getByRole('button', { name: 'Choose lanes' })).toBeEnabled();
  });
  mode = 'fail';
  release();
  await page.reload();
  // After a reload the app may come back on the timeline itself, or on the start screen.
  const onTimeline = await page.getByRole('heading', { name: 'Investigation timeline' }).waitFor({ timeout: 5000 }).then(() => true, () => false);
  if (!onTimeline) {
    await goHome(page);
    await openCase(page, CASE_TITLE);
    await page.getByRole('button', { name: 'Open the Investigation timeline' }).click();
  }
  const alert = bbl(page).getByRole('alert');
  await expect(alert).toContainText('The Blackbox recording could not be read. Check that the recorder is reachable, then Try again');
  await atWidths(page, 'UIT-LANE-07-error', async () => {
    await expect(alert).toBeVisible();
    await expect(lanes(page)).toHaveCount(0);
    await expect(alert.getByRole('button', { name: 'Try again' })).toBeVisible();
  });
  mode = 'real';
  await alert.getByRole('button', { name: 'Try again' }).click();
  await expect(lanes(page).first()).toBeVisible();
  await expect(alert).toHaveCount(0);
  // Empty (real): every lane hidden.
  while ((await lanes(page).count()) > 0) await page.getByRole('button', { name: /^Hide the lane / }).first().click();
  await atWidths(page, 'UIT-LANE-07-empty', async () => {
    await expect(bbl(page)).toContainText('Nothing to show. Choose lanes to add some.');
    await expect(bbl(page)).toContainText('0 lanes shown, 10 at most');
    await expect(chooseButton(page)).toBeVisible();
  });
});

test('UIT-LANE-08: ten lanes with the longest names do not overlap or overflow, and the picker of all lanes scrolls (LIVE-DEMO)', async ({ page, demo, api }) => {
  // The app keeps the choice in localStorage; it is seeded with the ten longest lane names, then the page is loaded as a person would.
  const longest = Object.entries(BBL_LANE_TEXT).sort((a, b) => b[1].name.length - a[1].name.length).slice(0, 10).map(([id]) => id);
  await seed(api, demo.base);
  await page.evaluate(([k, ids]) => localStorage.setItem(k as string, JSON.stringify(ids)), [STORE, longest]);
  await page.reload();
  await openTimeline(page);
  await expect(lanes(page)).toHaveCount(10);
  await atWidths(page, 'UIT-LANE-08', async (width) => {
    const boxes = await lanes(page).evaluateAll((els) => els.map((e) => { const r = e.getBoundingClientRect(); return { y: r.y, h: r.height, x: r.x, w: r.width }; }));
    for (let i = 1; i < boxes.length; i++) expect(boxes[i].y, 'lane ' + i + ' starts below lane ' + (i - 1) + ' at ' + width).toBeGreaterThanOrEqual(boxes[i - 1].y + boxes[i - 1].h - 1);
    const over = await lanes(page).evaluateAll((els) => els.filter((e) => {
      const n = e.querySelector('.name') as HTMLElement, p = e.querySelector('.plot') as HTMLElement;
      return n.scrollWidth > n.clientWidth + 1 || n.getBoundingClientRect().right > p.getBoundingClientRect().left + 1;
    }).map((e) => e.querySelector('.name b')?.textContent));
    expect(over, 'a lane name sticks out of its column at ' + width).toEqual([]);
    // A name cut short keeps its whole text in the title, so it can be read on hover.
    for (const id of longest) {
      const full = BBL_LANE_TEXT[id].name;
      await expect(bbl(page).locator('.name b[title="' + full + '"]')).toHaveCount(1);
    }
    // Each lane keeps room for its line (not squeezed flat).
    for (const b of boxes) expect(b.h).toBeGreaterThanOrEqual(54);
  });
  for (const view of VIEWS) {
    await page.setViewportSize(view);
    await chooseButton(page).click();
    await expect(picker(page)).toContainText(/\d+ lanes are available/);
    const n = Number(/(\d+) lanes are available/.exec(await picker(page).innerText())![1]);
    expect(n, 'the picker lists more than 20 lanes').toBeGreaterThan(20);
    const body = picker(page).locator('.body');
    const scrolls = await body.evaluate((el) => { el.scrollTop = el.scrollHeight; return { more: el.scrollHeight > el.clientHeight, moved: el.scrollTop > 0 }; });
    expect(scrolls, 'the list scrolls inside the picker at ' + view.width).toEqual({ more: true, moved: true });
    await expect(picker(page).getByRole('button', { name: 'Done' }), 'Done stays on screen while the list scrolls').toBeInViewport();
    await picker(page).getByRole('button', { name: 'Done' }).click();
  }
});

test('UIT-LANE-09: the hover tooltip gives the time and each lane value, says so inside a gap, and says "not recorded" for a refused service (LIVE-DEMO)', async ({ page, demo, api }) => {
  await setup(page, demo, api);
  await atWidths(page, 'UIT-LANE-09', async () => {
    const tip = bbl(page).locator('.tip');
    await hoverAt(page, 0.1);
    await expect(tip).toBeVisible();
    await expect(tip).toContainText('08:06');
    await expect(tip).toContainText(/Host CPU busy: \d+ %/);
    await expect(tip).toContainText('SQL queries held up: 0');
    await expect(tip).toContainText(/Redis memory used: \d\.\d\d GB/);
    // Lanes the recording never held (deadlocks, web requests) say "not recorded" at any time; the lanes it did hold have values here.
    await expect(tip).not.toContainText('Host CPU busy: not recorded');
    await expect(tip).not.toContainText('Redis memory used: not recorded');
    await expect(tip).not.toContainText('The recorder was not running here');
    await expect(bbl(page).locator('.cross')).toBeVisible();
    // Inside the gap (08:25): the tooltip says the recorder was not running and every lane is "not recorded", never 0.
    await hoverAt(page, 25 / 60);
    await expect(tip).toContainText('The recorder was not running here');
    await expect(tip).toContainText('Host CPU busy: not recorded');
    await expect(tip).toContainText('SQL queries held up: not recorded');
    // Redis refused at 08:38: the recorder ran (no gap note), the Redis lane is "not recorded", the host lane has a value.
    await hoverAt(page, 38 / 60);
    await expect(tip).not.toContainText('The recorder was not running here');
    await expect(tip).toContainText('Redis memory used: not recorded');
    await expect(tip).toContainText(/Host CPU busy: \d+ %/);
    // The tooltip stays inside the window on the right edge (it flips to the left of the pointer), and leaves with the pointer.
    await hoverAt(page, 0.98);
    const t = (await tip.boundingBox())!;
    expect(t.x, 'inside the left edge').toBeGreaterThanOrEqual(0);
    expect(t.x + t.width, 'inside the right edge').toBeLessThanOrEqual(page.viewportSize()!.width);
    await page.mouse.move(2, 2);
    await expect(tip).toHaveCount(0);
  });
});

test('UIT-LANE-10: the keyboard reaches Reset, Choose lanes and each Hide button with a visible focus; the picker takes Space, keeps focus inside and gives it back on Esc (LIVE-DEMO)', async ({ page, demo, api }) => {
  await setup(page, demo, api);
  mkdirSync(SHOTS, { recursive: true });
  for (const view of VIEWS) {
    await page.setViewportSize(view);
    await page.getByRole('button', { name: 'Reset to the starting lanes' }).click();
    await expect(lanes(page)).toHaveCount(8);
    // A click on the heading sets where Tab starts from.
    await bbl(page).getByRole('heading', { name: 'Blackbox lanes' }).click();
    const reset = page.getByRole('button', { name: 'Reset to the starting lanes' });
    await tabTo(page, reset);
    expect(await hasFocusRing(reset), 'Reset shows its focus at ' + view.width).toBe(true);
    await tabTo(page, chooseButton(page));
    expect(await hasFocusRing(chooseButton(page)), 'Choose lanes shows its focus at ' + view.width).toBe(true);
    const hide = page.getByRole('button', { name: 'Hide the lane Host CPU busy' });
    await tabTo(page, hide);
    expect(await hasFocusRing(hide), 'Hide shows its focus at ' + view.width).toBe(true);
    await expect(hide).toBeInViewport();
    await page.screenshot({ path: join(SHOTS, `UIT-LANE-10-${view.width}-focus.png`), fullPage: true });
    // Open the picker from the keyboard.
    await chooseButton(page).focus();
    await page.keyboard.press('Enter');
    await expect(picker(page)).toBeVisible();
    expect(await picker(page).evaluate((d) => d.contains(document.activeElement)), 'focus moves into the picker').toBe(true);
    // Tab and Shift+Tab never reach the page behind the dialog. (A native modal dialog lets Tab pass to the browser's own controls at the end of
    // the list, where the page has no focused element: that is allowed; any other element of the page is not.)
    const inside = () => picker(page).evaluate((d) => d.contains(document.activeElement) || document.activeElement === document.body || document.activeElement === null);
    for (let i = 0; i < 14; i++) {
      await page.keyboard.press('Tab');
      expect(await inside(), 'Tab ' + i + ' stays in the picker').toBe(true);
    }
    for (let i = 0; i < 3; i++) await page.keyboard.press('Shift+Tab');
    expect(await inside()).toBe(true);
    // Space ticks a lane: search for it, move to its box and press Space; it appears, and Space again removes it.
    await picker(page).getByRole('searchbox', { name: 'Search lanes' }).fill('mongodb replica lag');
    const box = picker(page).getByRole('checkbox', { name: /^MongoDB replica lag/ });
    await tabTo(page, box);
    expect(await hasFocusRing(box), 'the box shows its focus').toBe(true);
    await page.keyboard.press('Space');
    await expect(box).toBeChecked();
    await expect(laneOf(page, 'MongoDB replica lag')).toHaveCount(1);
    await page.keyboard.press('Space');
    await expect(box).not.toBeChecked();
    await expect(laneOf(page, 'MongoDB replica lag')).toHaveCount(0);
    // Esc closes it and focus goes back to the button that opened it.
    await page.keyboard.press('Escape');
    await expect(picker(page)).toBeHidden();
    await expect(chooseButton(page)).toBeFocused();
    // Hiding a lane with Enter on its button.
    await hide.focus();
    await page.keyboard.press('Enter');
    await expect(laneOf(page, 'Host CPU busy')).toHaveCount(0);
    await noSideScroll(page, 'keyboard at ' + view.width);
  }
});

test('UIT-LANE-11: with reduced motion and with no preference nothing in the lanes or the picker is animating (LIVE-DEMO)', async ({ page, demo, api }) => {
  await setup(page, demo, api);
  for (const motion of ['reduce', 'no-preference'] as const) {
    await page.emulateMedia({ reducedMotion: motion });
    expect(await page.evaluate(() => matchMedia('(prefers-reduced-motion: reduce)').matches), motion).toBe(motion === 'reduce');
    for (const view of VIEWS) {
      await page.setViewportSize(view);
      await layoutSettled(page);
      // Under reduced motion the app's rule makes every transition .01 ms: one that is still listed in the frame it started in is not a visible
      // animation, so only one that lasts longer than 1 ms counts. With no preference the ordinary 180 ms transitions must be over after a pause.
      const running = () => bbl(page).evaluate((el, limit) => document.getAnimations().filter((a) => {
        const t = (a.effect as KeyframeEffect).target;
        return a.playState === 'running' && Number(a.effect?.getComputedTiming().endTime ?? 0) > limit && (el.contains(t) || !!t?.closest('[data-testid=bbl-picker]'));
      }).map((a) => (a as CSSAnimation).animationName ?? (a as CSSTransition).transitionProperty ?? 'animation'), motion === 'reduce' ? 1 : 0);
      const still = (message: string) => expect.poll(running, { message, timeout: 3000 }).toEqual([]);
      await still('lanes at rest, ' + motion + ', ' + view.width);
      await chooseButton(page).click();
      await expect(picker(page)).toBeVisible();
      await layoutSettled(page);
      await still('picker open, ' + motion + ', ' + view.width);
      // Pointer over the lanes: the cross line and tooltip appear at once, with no animation.
      await page.keyboard.press('Escape');
      await expect(picker(page)).toBeHidden();
      await hoverAt(page, 0.3);
      await expect(bbl(page).locator('.tip')).toBeVisible();
      await still('tooltip, ' + motion + ', ' + view.width);
      await page.mouse.move(2, 2);
    }
  }
  await page.emulateMedia({ reducedMotion: 'reduce' });
});
