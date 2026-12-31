// BL-1008 P-11: the "Windows services" lane of the Blackbox charts (approved prototype web/prototype/blackbox-charts-services-PROTOTYPE.html,
// contract docs/prototypes/contracts/blackbox-charts-services.md). Click path from the home screen:
// Home > More > Blackbox > (a Blackbox) Open charts > What happened > the Windows services card.
// MOCK: the demo recordings hold no services block (no recorder with the group has run on a live server yet; BL-1008 P-12), so each test
// answers the one series route with the demo's own answer plus a services part shaped like internal/server/blackbox_series_services.go
// sends it: the services.<name>.state lines (the last state read in each point, first and last at [4] and [5]), serviceChanges, serviceNotes
// and the group cover. Everything else on the page is the demo's own.
import { test, expect, type Page } from '../support/fixtures';
import { SIZES, openChartsFromRow } from '../support/bbStatus';

test.use({ demoOptions: { cases: false } });

const M = 60_000;
type Ev = [number, number | null, { exit?: number; restart?: boolean }?];
interface Svc { name: string; ev?: Ev[]; unread?: 'part' | 'all' }
interface Scenario { svc: Svc[]; gap?: [number, number]; notFound?: string[]; leftOut?: string[]; empty?: boolean; none?: boolean; cut?: boolean }
const BASE = ['W3SVC', 'WAS', 'MSSQLSERVER', 'SQLSERVERAGENT', 'MSSQL$REPORTING', 'SQLAgent$REPORTING', 'Memurai', 'UnravisBlackbox', 'UnravisKeeper'];
/** Minutes before the end of the window: the prototype's 14:30 is the end. */
const T = (h: number, m: number, s = 0) => -((14 * 60 + 30) - (h * 60 + m + s / 60));
const only = (name: string, ev: Ev[]): Svc[] => BASE.map((n) => (n === name ? { name: n, ev } : { name: n }));
const SCENARIOS: Record<string, Scenario> = {
  normal: { svc: BASE.map((name) => ({ name })) },
  'stopped-back': { svc: only('W3SVC', [[T(13, 2, 15), 1, { exit: 1067 }], [T(13, 40, 45), 2], [T(13, 41, 0), 4, { restart: true }]]) },
  'stopped-now': { svc: only('SQLSERVERAGENT', [[T(13, 58, 30), 3], [T(13, 58, 45), 1, { exit: 0 }]]) },
  flapping: { svc: only('Memurai', [[T(13, 41, 0), 1, { exit: 1 }], [T(13, 41, 15), 2], [T(13, 41, 30), 4, { restart: true }], [T(13, 44, 0), 4, { restart: true }], [T(13, 47, 0), 1, { exit: 1 }], [T(13, 47, 15), 4, { restart: true }], [T(13, 52, 0), 4, { restart: true }], [T(13, 55, 0), 1, { exit: 1 }], [T(13, 55, 15), 2], [T(13, 55, 30), 4, { restart: true }]]) },
  gaps: { gap: [T(10, 20), T(10, 42)], svc: BASE.map((name) => (name === 'MSSQL$REPORTING' ? { name, ev: [[T(11, 0), null], [T(11, 31), 4]], unread: 'part' } : name === 'SQLAgent$REPORTING' ? { name, unread: 'all' } : { name })) },
  'not-installed': { svc: [...BASE.map((name) => ({ name })), { name: 'MongoDB', ev: [[T(12, 0, 15), 0]] }], notFound: ['OrdersWorker'] },
  'long-names': { svc: ['W3SVC', 'MSSQL$LONGINSTANCENAMEFORREPORTING2019', 'Contoso.Orders.Background-Worker#2'].map((name) => (name.startsWith('Contoso') ? { name, ev: [[T(12, 30), 1, { exit: 3 }], [T(12, 34), 2], [T(12, 34, 15), 4, { restart: true }]] } : { name })) },
  many: { svc: ['W3SVC', 'WAS', 'MSSQLSERVER', 'SQLSERVERAGENT', ...[1, 2, 3, 4, 5].flatMap((i) => ['MSSQL$TENANT0' + i, 'SQLAgent$TENANT0' + i]), 'Memurai', 'UnravisBlackbox'].map((name) => ({ name })), leftOut: ['MSSQL$TENANT06', 'SQLAgent$TENANT06', 'UnravisKeeper'] },
  // The route kept only the newest changes (serviceChangesTruncated): the lane says so and its counts say "at least".
  cut: { svc: only('W3SVC', [[T(13, 2, 15), 1, { exit: 1067 }], [T(13, 40, 45), 2], [T(13, 41, 0), 4, { restart: true }]]), cut: true },
  empty: { svc: [], empty: true },
  none: { svc: [], none: true }
};

/** The prototype's 14:30 is the demo's own reference time, so a zoomed answer keeps every change where it was. */
const ANCHOR = Date.parse('2026-10-20T09:00:00Z');
/** The services part of one answer: the window and bucket width are the demo's own; readings every 15 seconds. */
function servicesPart(sc: Scenario, startMs: number, endMs: number, bucketMs: number) {
  const at = (min: number) => ANCHOR + min * M;
  const n = Math.ceil((endMs - startMs) / bucketMs), every = 15_000;
  const lines = [], changes: Array<Record<string, unknown>> = [], unread: string[] = [];
  const inGap = (t: number) => !!sc.gap && t >= at(sc.gap[0]) && t < at(sc.gap[1]);
  for (const s of sc.svc) {
    if (s.unread) unread.push(s.name);
    if (s.unread === 'all') continue;
    const ev = (s.ev ?? []).map(([m, st, x]) => ({ t: at(m), st, x: x ?? {} })).sort((a, b) => a.t - b.t);
    const stateAt = (t: number): number | null => { let cur: number | null = 4; for (const e of ev) if (e.t <= t) cur = e.st; return cur; };
    const points: number[][] = [];
    for (let i = 0; i < n; i++) {
      const b0 = startMs + i * bucketMs, b1 = Math.min(endMs, b0 + bucketMs), reads: number[] = [];
      for (let t = Math.ceil(b0 / every) * every; t < b1; t += every) { const v = stateAt(t); if (v !== null && !inGap(t)) reads.push(v); }
      if (reads.length) points.push([b0, reads[reads.length - 1], Math.min(...reads), Math.max(...reads), reads[0], reads[reads.length - 1]]);
    }
    lines.push({ key: `services.${s.name}.state`, group: 'services', label: s.name, unit: 'state', points });
    let prev = 4;
    for (const e of ev) {
      if (e.st === null) continue;
      // An entry is listed only where the recorder moved the change time: a new state, or a restart between two readings.
      if (e.t >= startMs && e.t <= endMs && (e.st !== prev || e.x.restart)) {
        changes.push({ t: new Date(e.t).toISOString(), service: s.name, state: e.st, ...(e.st !== prev ? { from: prev } : {}), restart: e.x.restart === true, ...(e.x.exit !== undefined ? { exitCode: e.x.exit } : {}) });
      }
      prev = e.st;
    }
  }
  return { lines, changes: changes.sort((a, b) => Date.parse(a.t as string) - Date.parse(b.t as string)), unread };
}

/** Answers the series route with the demo's answer and the scenario's services part. */
async function services(page: Page, key: keyof typeof SCENARIOS) {
  const sc = SCENARIOS[key];
  await page.route('**/api/blackbox/*/series', async (route) => {
    const res = await route.fetch({ headers: { ...route.request().headers(), accept: 'application/json' } }); // not the packed form
    const body = await res.json();
    const startMs = Date.parse(body.start), endMs = Date.parse(body.end), bucketMs = Math.max(1, body.bucketSeconds) * 1000;
    body.lines = (body.lines ?? []).filter((l: { group: string }) => l.group !== 'services');
    body.groups = (body.groups ?? []).filter((g: { group: string }) => g.group !== 'services');
    delete body.serviceChanges; delete body.serviceNotes; delete body.serviceChangesTruncated;
    if (!sc.none) {
      const part = servicesPart(sc, startMs, endMs, bucketMs);
      body.lines.push(...part.lines);
      // None installed is what the route sends for a recorder that found none of the watched services: no block, and the
      // services type in notHere (BL-1173, BL-1008f).
      body.groups.push(sc.empty
        ? { group: 'services', read: 0, missing: 0, slow: 0, busy: 0, partial: 0 }
        : { group: 'services', read: body.samples || 1, missing: 0, slow: 0, busy: 0, partial: 0, ...(part.unread.length ? { unread: part.unread } : {}) });
      if (sc.empty) body.notHere = [...new Set([...(body.notHere ?? []), 'services'])];
      if (part.changes.length) body.serviceChanges = part.changes;
      if (sc.cut) body.serviceChangesTruncated = true;
      if (sc.notFound || sc.leftOut) body.serviceNotes = { ...(sc.notFound ? { notFound: sc.notFound } : {}), ...(sc.leftOut ? { leftOut: sc.leftOut } : {}) };
      body.gaps = [];
      if (sc.gap) body.gaps = [{ from: new Date(ANCHOR + sc.gap[0] * M).toISOString(), to: new Date(ANCHOR + sc.gap[1] * M).toISOString(), seconds: (sc.gap[1] - sc.gap[0]) * 60, cause: 'stopped' }];
    }
    return route.fulfill({ response: res, json: body });
  });
}

const charts = (page: Page) => page.locator('dialog.bbc[open]');
const lane = (page: Page) => charts(page).getByTestId('bb-services');
/** Home > More > Blackbox > Open charts > a range > What happened. */
async function openLane(page: Page, range = 'Last 6 hours') {
  await openChartsFromRow(page, 'web-a');
  await charts(page).locator('[data-bbc-preset]').filter({ hasText: range }).click();
  await charts(page).getByRole('button', { name: 'What happened', exact: true }).click();
  const tour = page.locator('section.tour-pop[role="dialog"]');
  if (await tour.waitFor({ state: 'visible', timeout: 1500 }).then(() => true, () => false)) await tour.getByRole('button', { name: 'Skip tour' }).click();
  await expect(lane(page)).toBeVisible();
}
const rowNames = (page: Page) => lane(page).getByTestId('bb-services-row').locator('.nm').allInnerTexts();

for (const size of SIZES) {
  test(`BL-1008-01: BL-1008 stopped and back, read in words, with its marks and details at ${size.name}px`, async ({ page }) => {
    await page.setViewportSize(size);
    await services(page, 'stopped-back');
    await openLane(page);
    await expect(lane(page).getByRole('heading', { name: 'Windows services', level: 3 })).toBeVisible();
    await expect(lane(page).locator('.counts')).toHaveAttribute('aria-label', '9 services watched, 1 changed state in this range, 0 stopped now');
    await expect(lane(page).getByTestId('bb-services-status-line')).toContainText('IIS web sites was stopped for 39 minutes.');
    await expect(lane(page).getByTestId('bb-services-status-line')).toContainText('Stop code 1067: a crash.');
    // The changed service comes first; every state is a word, Windows' number only in a tooltip beside it.
    expect((await rowNames(page))[0]).toBe('IIS web sites');
    const stop = lane(page).locator('li.sv[data-svc="W3SVC"] .seg[data-s="1"]');
    await expect(stop).toHaveAttribute('title', "stopped (Windows' state number 1)");
    await expect(lane(page).locator('.seg span').filter({ hasText: /^\d+$/ })).toHaveCount(0);
    // The stop code's "?" says what it means.
    await lane(page).getByTestId('bb-services-code').click();
    await expect(lane(page).locator('.tip')).toContainText('An error: the program ended unexpectedly, as in a crash.');
    await lane(page).getByTestId('bb-services-tip-close').click();
    await expect(lane(page).locator('.tip')).toHaveCount(0);
    // A mark opens its details with the time in the chosen zone and in UTC.
    const mark = lane(page).getByTestId('bb-services-mark').first();
    await mark.click();
    await expect(mark).toHaveAttribute('aria-expanded', 'true');
    await expect(lane(page).locator('.tip')).toContainText('Seen at');
    // The service name opens its row details.
    await lane(page).getByTestId('bb-services-row').first().click();
    await expect(lane(page).locator('.tip')).toContainText('Now: running.');
    // The legend explains each word.
    await lane(page).getByTestId('bb-services-legend').filter({ hasText: 'stopped' }).click();
    await expect(lane(page).locator('.tip')).toContainText('Windows reports it is stopped.');
    // Windows events near the stop: the Windows events part of What happened opens.
    await lane(page).getByTestId('bb-services-events').first().click();
    await expect(charts(page).locator('details.bbc-extra')).toHaveAttribute('open', '');
    // The lane never widens the pop-up.
    expect(await lane(page).evaluate((d) => d.scrollWidth - d.clientWidth)).toBeLessThanOrEqual(1);
  });

  test(`BL-1008-02: BL-1008 Only changed services, the changes list and the command line at ${size.name}px`, async ({ page }) => {
    await page.setViewportSize(size);
    await services(page, 'stopped-back');
    await openLane(page);
    const toggle = charts(page).getByTestId('bb-services-only');
    // On a phone the button is in the lane's body, as the prototype draws it; wider, it is in the pop-up's tool row.
    await expect(lane(page).getByTestId('bb-services-only')).toHaveCount(size.width <= 600 ? 1 : 0);
    await expect(toggle).toHaveCount(1);
    await toggle.click();
    await expect(toggle).toHaveAttribute('aria-pressed', 'true');
    await expect(lane(page).getByTestId('bb-services-answer')).toContainText('Showing 1 of 9 services: the ones that changed.');
    await expect(lane(page).getByTestId('bb-services-row')).toHaveCount(1);
    await lane(page).getByTestId('bb-services-show-all').click();
    await expect(lane(page).getByTestId('bb-services-row')).toHaveCount(9);
    await expect(toggle).toHaveAttribute('aria-pressed', 'false');
    await lane(page).getByTestId('bb-services-changes').click();
    const table = lane(page).locator('details.chg table');
    await expect(table).toBeVisible();
    await expect(table.locator('tbody tr')).toHaveCount(3);
    await expect(table.locator('tbody tr').first()).toContainText('running → stopped');
    await lane(page).getByTestId('bb-services-cmd').click();
    await expect(lane(page).locator('.cmd code').first()).toHaveText('unravis blackbox series --group services');
    await page.context().grantPermissions(['clipboard-read', 'clipboard-write']);
    await lane(page).getByTestId('bb-services-copy').first().click();
    await expect(lane(page).getByTestId('bb-services-copy').first()).toHaveText('Copied');
    await lane(page).getByTestId('bb-services-help').click();
    await expect(lane(page).locator('.hp')).toContainText('One bar per Windows service. The word in the bar is its state.');
    await lane(page).getByTestId('bb-services-help-more').click();
    await expect(lane(page).locator('.hp')).toContainText('unravis-blackbox config set services.watch add <name>');
    await lane(page).getByTestId('bb-services-help-close').click();
    await expect(lane(page).locator('.hp')).toHaveCount(0);
  });

  test(`BL-1008-03: BL-1008 many restarts group into one mark that zooms in, and Back returns at ${size.name}px`, async ({ page }) => {
    await page.setViewportSize(size);
    await services(page, 'flapping');
    await openLane(page);
    await expect(lane(page).getByTestId('bb-services-status-line')).toContainText('Memurai (Redis for Windows) restarted 5 times.');
    const group = lane(page).locator('.mk.grp').first();
    await group.click();
    await expect(lane(page).locator('.tip')).toContainText('changes');
    await lane(page).getByTestId('bb-services-zoom').click();
    await expect(charts(page).locator('.bbc-zoomed')).toContainText('Zoomed to');
    await expect(charts(page).locator('[data-bbc-zoom-back]')).toBeFocused();
    // Zoomed in, the one grouped mark is drawn apart into several.
    await expect.poll(() => lane(page).getByTestId('bb-services-mark').count()).toBeGreaterThan(1);
    await charts(page).locator('[data-bbc-zoom-back]').click();
    await expect(charts(page).locator('.bbc-zoomed')).toHaveCount(0);
  });

  test(`BL-1008-04: BL-1008 a gap and an unreadable service never look stopped at ${size.name}px`, async ({ page }) => {
    await page.setViewportSize(size);
    await services(page, 'gaps');
    await openLane(page);
    await expect(lane(page).getByTestId('bb-services-status-line')).toContainText(', every service.');
    await expect(lane(page).getByTestId('bb-services-status-line')).toContainText('State unknown in that gap, not stopped');
    await expect(lane(page).locator('.bar .seg[data-s="gap"]').first()).toBeVisible();
    await expect(lane(page).locator('.bar .seg[data-s="1"]')).toHaveCount(0);
    await expect(lane(page).locator('.seg.unread-b')).toHaveText('could not be read in this range');
    await expect(lane(page).locator('li.sv').filter({ hasText: 'Could not be read at times' })).toHaveCount(1);
    await lane(page).locator('.seg.unread-b').click();
    await expect(lane(page).locator('.tip')).toContainText('This is not stopped.');
  });

  test(`BL-1008-05: BL-1008 not installed, left out and long names at ${size.name}px`, async ({ page }) => {
    await page.setViewportSize(size);
    await services(page, 'not-installed');
    await openLane(page);
    await expect(lane(page).getByTestId('bb-services-status-line')).toContainText('MongoDB is not installed now.');
    await expect(lane(page).locator('.bar .seg[data-s="0"]')).toHaveCount(1);
    await expect(lane(page).locator('.note')).toContainText('Added to the watch list, but not on this server: OrdersWorker.');
    await page.unrouteAll({ behavior: 'ignoreErrors' });
    await services(page, 'many');
    await charts(page).locator('[data-bbc-preset]').filter({ hasText: 'Last hour' }).click();
    await expect(lane(page).getByTestId('bb-services-row')).toHaveCount(16);
    await expect(lane(page).locator('.note')).toContainText('Left out because more than 16 matched:');
    await page.unrouteAll({ behavior: 'ignoreErrors' });
    await services(page, 'long-names');
    await charts(page).locator('[data-bbc-preset]').filter({ hasText: 'Last 6 hours' }).click();
    // A long name is cut in the middle; its whole name is in the title (and in the details).
    const long = lane(page).locator('li.sv[data-svc="MSSQL$LONGINSTANCENAMEFORREPORTING2019"] .sv-lab');
    await expect(long.locator('.nm')).toHaveText('SQL Server instance LONGINSTA…RTING2019');
    await expect(long).toHaveAttribute('title', 'SQL Server instance LONGINSTANCENAMEFORREPORTING2019 (MSSQL$LONGINSTANCENAMEFORREPORTING2019)');
    expect(await lane(page).evaluate((d) => d.scrollWidth - d.clientWidth)).toBeLessThanOrEqual(1);
  });

  test(`BL-1008-06: BL-1008 BL-1008f none installed and not recorded say so plainly at ${size.name}px`, async ({ page }) => {
    await page.setViewportSize(size);
    await services(page, 'empty');
    await openLane(page);
    await expect(lane(page).getByTestId('bb-services-empty')).toContainText('None of the watched services is installed on this server.');
    await lane(page).getByTestId('bb-services-howto').click();
    await expect(lane(page).locator('.howto code')).toHaveText('unravis-blackbox config set services.watch add <name>');
    await page.unrouteAll({ behavior: 'ignoreErrors' });
    await services(page, 'none');
    await charts(page).locator('[data-bbc-preset]').filter({ hasText: 'Last hour' }).click();
    await expect(lane(page).getByTestId('bb-services-notrecorded')).toContainText('Not recorded on this server.');
    // "Open Blackbox status" closes the charts and opens this Blackbox's status pop-up.
    await lane(page).getByTestId('bb-services-status').click();
    await expect(page.locator('dialog.bb-status-pop[open]')).toBeVisible();
    await expect(charts(page)).toHaveCount(0);
  });

  test(`BL-1008-07: BL-1008 keyboard: Tab reaches names and marks, arrows move, Enter opens, Esc returns at ${size.name}px`, async ({ page }) => {
    await page.setViewportSize(size);
    await services(page, 'stopped-back');
    await openLane(page);
    const first = lane(page).getByTestId('bb-services-row').first();
    await first.focus();
    await page.keyboard.press('ArrowDown');
    await expect(lane(page).getByTestId('bb-services-row').nth(1)).toBeFocused();
    const marksList = lane(page).locator('.bar .mk');
    await marksList.first().focus();
    await page.keyboard.press('ArrowRight');
    await expect(marksList.nth(1)).toBeFocused();
    await page.keyboard.press('Enter');
    await expect(lane(page).locator('.tip')).toBeFocused();
    await page.keyboard.press('Escape');
    await expect(lane(page).locator('.tip')).toHaveCount(0);
    await expect(marksList.nth(1)).toBeFocused();
    await expect(charts(page)).toBeVisible();
  });

  test(`BL-1008-08: BL-1008 a failed read shows one error and one Try again, with a sentence only for a specific reason, at ${size.name}px`, async ({ page, allow }) => {
    allow(/status of 50[03]/, 'the series read fails twice on purpose to show the lane\'s error card');
    await page.setViewportSize(size);
    // The failing route is added last, so it answers first; once it lets go, the services part answers.
    await services(page, 'stopped-back');
    // First a refusal with no reason of its own (reason "other"), then one with the server's own words for what happened, then none.
    let fail: 'generic' | 'specific' | '' = 'generic';
    await page.route('**/api/blackbox/*/series', (route) => (fail === 'generic'
      ? route.fulfill({ status: 500, contentType: 'application/json', body: JSON.stringify({ error: 'The recording could not be read (test).' }) })
      : fail === 'specific'
        ? route.fulfill({ status: 503, contentType: 'application/json', body: JSON.stringify({ error: 'x', reason: 'other', what: 'The recording folder is locked (test).' }) })
        : route.fallback()));
    await openChartsFromRow(page, 'web-a');
    await charts(page).getByRole('button', { name: 'What happened', exact: true }).click();
    const tour = page.locator('section.tour-pop[role="dialog"]');
    if (await tour.waitFor({ state: 'visible', timeout: 1500 }).then(() => true, () => false)) await tour.getByRole('button', { name: 'Skip tour' }).click();
    await expect(lane(page).getByTestId('bb-services-error')).toBeVisible();
    await expect(charts(page).getByRole('alert')).toHaveCount(1);
    // No reason of its own: the card is the approved drawing's, with no sentence under its heading.
    await expect(lane(page).getByTestId('bb-services-error-reason')).toHaveCount(0);
    await expect(charts(page).getByRole('button', { name: 'Try again', exact: true })).toHaveCount(1);
    fail = 'specific';
    await lane(page).getByTestId('bb-services-retry').click();
    // A specific reason is written in the card, still one error and one Try again.
    await expect(lane(page).getByTestId('bb-services-error-reason')).toHaveText('The recording folder is locked (test).');
    await expect(charts(page).getByRole('alert')).toHaveCount(1);
    await expect(charts(page).getByRole('button', { name: 'Try again', exact: true })).toHaveCount(1);
    fail = '';
    await lane(page).getByTestId('bb-services-retry').click();
    await expect(lane(page).getByTestId('bb-services-status-line')).toContainText('IIS web sites was stopped for 39 minutes.');
    await expect(charts(page).getByRole('alert')).toHaveCount(0);
  });

  test(`BL-1008-09: BL-1008 a cut change list says so, and its counts say "at least" at ${size.name}px`, async ({ page }) => {
    await page.setViewportSize(size);
    await services(page, 'cut');
    await openLane(page);
    await expect(lane(page).locator('.note')).toContainText(['Showing the newest 3 changes. Older changes in this range are not listed: zoom in to a shorter range to see them.']);
    await expect(lane(page).getByTestId('bb-services-changes')).toHaveText('All changes (newest 3)');
    await expect(lane(page).locator('.counts')).toHaveAttribute('aria-label', '9 services watched, at least 1 changed state in this range, 0 stopped now');
    await lane(page).getByTestId('bb-services-row').first().click();
    await expect(lane(page).locator('.tip')).toContainText('At least 3 changes in the last 6 hours.');
    await expect(lane(page).locator('.tip')).toContainText('Restarted at least once');
  });
}
