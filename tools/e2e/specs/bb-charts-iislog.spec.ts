// BL-AUD-076 (BL-1002): the IIS request log cards on the Blackbox charts, built from web/prototype/blackbox-charts-iislog-PROTOTYPE.html.
// Starts at home: the Blackbox drawer, the web-a row (this PC, the demo recording with three IIS websites), its charts.
// What it proves: one card per website, busiest first, each with its strips; the per-site picker and the quick "slow-or-failing"
// lines; More lines; the left-out sentence and its help when the recorder says why sites were not read; the empty state and
// Open What to record, which lands on the recorder's own What to record with the new IIS request logs row; the AI doors.
// The left-out lines and the empty state are made by editing the real series answer (the demo recorder writes no reason).
// covers: data-copy=cli, data-copy=mcp, data-copy=code
import type { Page, Route } from '@playwright/test';
import { test, expect } from '../support/fixtures';
import { openChartsFromRow } from '../support/bbStatus';

test.use({ demoOptions: { cases: false } });

type Line = { key: string; group: string; label: string; unit: string; points: number[][] };
type Answer = { lines: Line[]; groups: Array<{ group: string }> };

/** Reads the real series answer as JSON and lets the test change it before the page sees it. */
async function editSeries(page: Page, edit: (a: Answer) => void) {
  await page.route(/\/api\/blackbox\/[^/]+\/series(\?.*)?$/, async (route: Route) => {
    const response = await route.fetch({ headers: { ...route.request().headers(), accept: 'application/json' } });
    const answer = (await response.json()) as Answer;
    edit(answer);
    await route.fulfill({ response, json: answer });
  });
}

async function openIisCharts(page: Page) {
  await openChartsFromRow(page, 'web-a');
  const charts = page.locator('dialog.bbc[open]');
  const iis = charts.getByTestId('bb-iislog');
  await expect(iis).toBeVisible();
  return { charts, iis };
}

test('BL-AUD-076 IIS request logs: one card per website, busiest first, with its strips, picker and quick lines', async ({ page, context }) => {
  await context.grantPermissions(['clipboard-read', 'clipboard-write']);
  const { charts, iis } = await openIisCharts(page);

  await expect(iis.getByRole('heading', { name: 'IIS request logs' })).toBeVisible();
  await expect(iis.getByTestId('bb-iislog-badge')).toHaveText('3 sites read');
  const cards = iis.getByTestId('bb-iislog-card');
  await expect(cards).toHaveCount(3);
  await expect(cards.first()).toContainText('Default Web Site');
  await expect(cards.nth(1)).toContainText('Orders API');
  await expect(cards.nth(2)).toContainText('Site 12');

  // A card folds and opens again.
  const first = cards.first();
  await expect(first).toHaveAttribute('aria-expanded', 'true');
  await first.click();
  await expect(first).toHaveAttribute('aria-expanded', 'false');
  await first.click();
  await expect(first).toHaveAttribute('aria-expanded', 'true');

  // The strips are plots a keyboard can walk; pinning one shows the reading at that time.
  const plot = iis.locator('[data-testid="bb-iislog-plot"][data-site="W3SVC1"]').first();
  await expect(plot).toBeVisible();
  await plot.click();
  await expect(plot.locator('.tip')).toBeVisible();
  await plot.press('End');
  await expect(plot.locator('.tip')).toBeVisible();

  // More lines (a fold under the strips): the exact error codes join the card, then leave it.
  await iis.locator('article[data-site="W3SVC1"] details.more > summary').click();
  const codes = iis.locator('article[data-site="W3SVC1"] [data-testid="bb-iislog-more"][data-more="codes"]');
  await codes.click();
  await expect(codes).toHaveAttribute('aria-pressed', 'true');
  await codes.click();
  await expect(codes).toHaveAttribute('aria-pressed', 'false');

  // The third card starts folded and opens. In the demo range Site 12 has a stretch the recorder could not read,
  // so its card gives that reason and offers no lines to show.
  await cards.nth(2).click();
  await expect(cards.nth(2)).toHaveAttribute('aria-expanded', 'true');
  const site12 = iis.locator('article[data-site="W3SVC12"]');
  await expect(site12).toContainText('The recorder could not read this log (a missing permission, the file is gone, or its folder is a link).');
  // SWP-1206-4 (owner, round 5): What to check also says to look for a linked site log folder.
  await site12.locator('details.fold > summary').click();
  await expect(site12.locator('details.fold li')).toHaveText(["The recorder account can read the site's log folder.", 'The log file still exists.',
    "The site's own log folder (such as W3SVC12) is a real folder, not a link or junction.", 'Wait one reading, then look again.']);
  await expect(site12.getByTestId('bb-iislog-usual')).toHaveCount(0);

  // The side picker: unticking every line of a readable site leaves its card with "Show the usual lines".
  const picker = charts.getByTestId('bb-iislog-picker');
  await expect(picker).toBeVisible();
  await charts.getByRole('searchbox', { name: 'Find a counter' }).fill('W3SVC1');
  const picks = picker.locator('[data-testid="bb-iislog-pick"][data-site="W3SVC1"]');
  for (const box of await picks.all()) if (await box.isChecked()) await box.uncheck();
  const usual = iis.locator('article[data-site="W3SVC1"] [data-testid="bb-iislog-usual"]');
  await usual.click();
  await expect(picker.locator('[data-testid="bb-iislog-pick"][data-site="W3SVC1"][data-key="requests"]')).toBeChecked();
  await expect(iis.locator('[data-testid="bb-iislog-plot"][data-site="W3SVC1"]').first()).toBeVisible();
  await charts.getByRole('searchbox', { name: 'Find a counter' }).fill('');

  // Only slow-or-failing lines: four lines for the busiest site, and a chip that says so.
  const quick = charts.getByTestId('bb-iislog-quick');
  await quick.click();
  await expect(quick).toHaveAttribute('aria-pressed', 'true');
  await expect(charts.locator('.bbc-iis-chip')).toContainText('Default Web Site');
  await quick.click();
  await expect(quick).toHaveAttribute('aria-pressed', 'false');

  // Help: the group's own help opens under the header.
  const help = iis.locator('[data-iis-help="group"]');
  await help.click();
  await expect(help).toHaveAttribute('aria-expanded', 'true');

  // The AI doors: the same numbers by CLI, MCP and Code mode, each with Copy.
  const doors = iis.getByTestId('bb-iislog-doors');
  await doors.locator('summary').click();
  for (const which of ['cli', 'mcp', 'code']) {
    const btn = doors.locator(`[data-copy="${which}"]`);
    await btn.click();
    await expect(btn).toHaveText('Copied');
  }
  expect(await page.evaluate(() => navigator.clipboard.readText())).toContain('blackbox');
});

test('BL-AUD-076, BL-1218 IIS request logs: the recorder says why sites were left out, and the link goes to that sentence', async ({ page }) => {
  await editSeries(page, (a) => {
    // The left-out count is read at the newest reading, so take the times of the line read last.
    const last = (l: Line) => l.points[l.points.length - 1]?.[0] ?? -Infinity;
    const at = a.lines.filter((l) => l.key.startsWith('iisLog.') && !/\.flag[A-Z]/.test(l.key)).sort((x, y) => last(y) - last(x))[0]?.points ?? [];
    const pts = at.map((p) => [p[0], 2, 2, 2]);
    a.lines.push(
      { key: 'iisLog.leftOutNotDaily', group: 'iisLog', label: 'IIS sites left out: log not daily', unit: 'count', points: pts },
      { key: 'iisLog.leftOutOff', group: 'iisLog', label: 'IIS sites left out: logging off', unit: 'count', points: pts.map((p) => [p[0], 1, 1, 1]) }
    );
  });
  const { iis } = await openIisCharts(page);
  const missing = iis.getByTestId('bb-iislog-missing');
  await missing.click();
  const leftOut = iis.getByTestId('bb-iislog-leftout');
  await expect(leftOut).toBeFocused();
  await expect(leftOut).toContainText('Not read: ');
  await expect(leftOut).toContainText('logging turned off');
  await expect(leftOut).not.toContainText('logging is turned off');
  const how = iis.getByTestId('bb-iislog-howlog');
  await how.click();
  await expect(how).toHaveAttribute('aria-expanded', 'true');
  await expect(leftOut.locator('xpath=following-sibling::*[1]').getByRole('listitem')).toHaveCount(3);
});

test('BL-AUD-076 IIS request logs: every website left out shows why and how to log them, not "no websites"', async ({ page }) => {
  await editSeries(page, (a) => {
    const last = (l: Line) => l.points[l.points.length - 1]?.[0] ?? -Infinity;
    const at = a.lines.filter((l) => l.key.startsWith('iisLog.') && !/\.flag[A-Z]/.test(l.key)).sort((x, y) => last(y) - last(x))[0]?.points ?? [];
    a.lines = a.lines.filter((l) => !/^iisLog\.W3SVC/.test(l.key));
    a.lines.push({ key: 'iisLog.leftOutNotDaily', group: 'iisLog', label: 'IIS sites left out: log not daily', unit: 'count', points: at.map((p) => [p[0], 3, 3, 3]) });
  });
  const { iis } = await openIisCharts(page);
  await expect(iis.getByTestId('bb-iislog-empty')).toHaveCount(0);
  await expect(iis.getByTestId('bb-iislog-badge')).toHaveText('0 of 3 sites read');
  await expect(iis.getByTestId('bb-iislog-leftout')).toContainText('3 sites have no log file for today');
  await iis.getByTestId('bb-iislog-howlog').click();
  await expect(iis.getByTestId('bb-iislog-leftout').locator('xpath=following-sibling::*[1]').getByRole('listitem')).toHaveCount(3);
});

test('BL-AUD-076 IIS request logs: with the logs read but no website, the empty state opens What to record on the IIS row', async ({ page }) => {
  await editSeries(page, (a) => {
    a.lines = a.lines.filter((l) => !/^iisLog\.W3SVC/.test(l.key));
  });
  const { iis } = await openIisCharts(page);
  await expect(iis.getByTestId('bb-iislog-empty')).toContainText('No IIS websites were found on this server.');
  await iis.getByTestId('bb-iislog-open-record').click();
  await expect(page.locator('dialog.bbc[open]')).toHaveCount(0);
  const panel = page.locator('[data-record-pick="recorder"]');
  const picker = panel.locator('[data-record-picker="recorder"]');
  // It lands on the IIS row itself (prototype goto-check): What to record and its list open, the keyboard on the IIS tick.
  await expect(panel).toHaveJSProperty('open', true);
  await expect(picker.locator('details.cap-list')).toHaveJSProperty('open', true);
  await expect(picker.locator('[data-tick="iisLog"]')).toBeFocused();
  await expect(picker.locator('[data-row="iisLog"]')).toContainText('IIS request logs (numbers only)');
  await expect(picker.locator('[data-tick="iisLog"]')).toBeChecked();
  await expect(picker.locator('[data-iislog-state="on"]')).toHaveText('On. The recorder reads the logs about every 15 seconds.');
  await picker.locator('[data-tick="iisLog"]').uncheck();
  await expect(picker.locator('[data-iislog-state="off"]')).toHaveText('Off. Earlier recordings are kept; no new IIS log numbers are recorded.');
});

test('BL-AUD-076 IIS request logs: lines that stop while the recorder goes on read as switched off, with the way back', async ({ page }) => {
  await editSeries(page, (a) => {
    // Cut every line of the IIS log group (the sites and the group's own lines, such as coverSec) at the middle of the window;
    // the recorder's other groups carry on to the end. A group line left to the end would still count as a reading.
    for (const l of a.lines) {
      if (l.group !== 'iisLog' && !l.key.startsWith('iisLog.')) continue;
      l.points = l.points.slice(0, Math.floor(l.points.length / 2));
    }
  });
  const { iis } = await openIisCharts(page);
  const off = iis.getByTestId('bb-iislog-off');
  await expect(off).toContainText('The reading is switched off on this server. Turn it on under What to record.');
  await iis.getByTestId('bb-iislog-off-record').click();
  await expect(page.locator('[data-record-pick="recorder"]')).toHaveJSProperty('open', true);
  await expect(page.locator('[data-record-picker="recorder"] [data-tick="iisLog"]')).toBeFocused();
});

test('BL-AUD-076 IIS request logs: more than three websites fold behind Show more', async ({ page }) => {
  await editSeries(page, (a) => {
    const src = a.lines.filter((l) => l.key.startsWith('iisLog.W3SVC12.'));
    for (const id of ['W3SVC40', 'W3SVC41']) {
      for (const l of src) a.lines.push({ ...l, key: l.key.replace('W3SVC12', id), label: l.label.replace('W3SVC12', id) });
    }
  });
  const { iis } = await openIisCharts(page);
  await expect(iis.getByTestId('bb-iislog-card')).toHaveCount(3);
  const more = iis.getByTestId('bb-iislog-more-sites');
  await more.click();
  await expect(iis.getByTestId('bb-iislog-card')).toHaveCount(5);
});

// BL-800: the Routes fold. The demo recorder records no routes, so the first answer is the real "not recorded" one; the
// table is drawn from an answer put in the server's place.
test('BL-800 routes: off says how to switch recording on, and recorded routes are listed and re-ordered', async ({ page, allow }) => {
  allow(/status of 500.*iis-routes/, 'one read is made to fail, to click Try again');
  const { iis } = await openIisCharts(page);
  const routes = iis.getByTestId('bb-iisroutes');
  await routes.locator('summary').click();
  await expect(routes.getByTestId('bb-iisroutes-off')).toContainText('unravis-blackbox config set web.iisroutes on');

  const asked: string[] = [];
  await page.route(/\/api\/blackbox\/[^/]+\/iis-routes$/, async (route: Route) => {
    asked.push(JSON.parse(route.request().postData() ?? '{}').sort);
    await route.fulfill({ json: { recorded: true, partial: false, totalRoutes: 25, other: [{ site: 'W3SVC1', requests: 4 }],
      routes: [{ site: 'W3SVC1', siteName: 'Default Web Site', method: 'GET', route: '/api/orders/{id}', requests: 1200, status4xx: 2, status5xx: 7, timed: 1200, over1s: 31, p95Ms: 1500, maxMs: 12000 }] } });
  });
  await routes.getByTestId('bb-iisroutes-sort').filter({ hasText: 'Most failures' }).click();
  await expect(routes.getByRole('row').nth(1)).toContainText('GET /api/orders/{id}');
  await expect(routes.getByRole('row').nth(1)).toContainText('1.5 s');
  await expect(routes).toContainText('Showing 1 of 25 routes.');
  await expect(routes).toContainText('4 requests matched no listed route.');
  expect(asked).toEqual(['errors']);

  // A read that fails shows why, and Try again reads it again.
  await page.unroute(/\/api\/blackbox\/[^/]+\/iis-routes$/);
  let fail = true;
  await page.route(/\/api\/blackbox\/[^/]+\/iis-routes$/, async (route: Route) => {
    if (fail) { fail = false; await route.fulfill({ status: 500, json: { error: 'test failure' } }); return; }
    await route.continue();
  });
  await routes.getByTestId('bb-iisroutes-sort').filter({ hasText: 'Most requests' }).click();
  await routes.getByTestId('bb-iisroutes-retry').click();
  await expect(routes.getByTestId('bb-iisroutes-off')).toBeVisible();
});
