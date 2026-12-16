import { openChartsFromRow } from '../support/bbStatus';
// BL-1045: the Blackbox charts show the server's own IIS site labels (site name plus W3SVC id). Since BL-AUD-076 (BL-1002) the IIS
// request log lines are picked per website in their own "IIS request logs" group and drawn as one card per site; the app pool queue
// line stays in the counter list and the legend. The demo recording may carry no IIS lines, so the series answer is read for real
// and three IIS lines are added, with the labels the server writes.
import { test, expect } from '../support/fixtures';

test.use({ demoOptions: { cases: false } });

const SHOP = 'Requests logged in the sample window (IIS site Shop, W3SVC91)';
const BARE = 'Requests logged in the sample window (IIS W3SVC92)';
const QUEUE = 'Requests waiting in queue (pool SiteNamesPool, used by site Shop (W3SVC93))';

test('BL-1045 Blackbox charts name IIS sites by the server label in the picker, Everything and the legend', async ({ page }) => {
  await page.route(/\/api\/blackbox\/[^/]+\/series(\?.*)?$/, async (route) => {
    // Ask for JSON (the older-server answer) so the lines can be edited; the page reads it the same way.
    const response = await route.fetch({ headers: { ...route.request().headers(), accept: 'application/json' } });
    const answer = await response.json();
    // The cards draw the three busiest sites first, so the two added sites get counts far above the demo's own sites: Shop is the
    // busiest and W3SVC92 the second, both drawn without Show more.
    const points = answer.lines[0].points;
    const count = (n: number) => points.map((p: number[]) => [p[0], n, n, n]);
    answer.lines.push(
      { key: 'iisLog.W3SVC91.requests', group: 'iisLog', label: SHOP, unit: 'count', points: count(2_000_000) },
      { key: 'iisLog.W3SVC92.requests', group: 'iisLog', label: BARE, unit: 'count', points: count(1_000_000) },
      { key: 'http.SiteNamesPool.currentQueueSize', group: 'http', label: QUEUE, unit: 'count', points }
    );
    // The picker lists a group only when the recorder read it, so mark the IIS groups as read (the demo may say it read none of them).
    for (const group of ['iisLog', 'http']) {
      const cover = answer.groups.find((g: { group: string }) => g.group === group);
      if (cover) Object.assign(cover, { read: 1, missing: 0, slow: 0, busy: 0 });
      else answer.groups.push({ group, read: 1, missing: 0, slow: 0, busy: 0 });
    }
    await route.fulfill({ response, json: answer });
  });

  await openChartsFromRow(page, 'web-a');
  const charts = page.locator('dialog.bbc[open]');
  await expect(charts.locator('canvas').first()).toBeVisible();

  // Counter picker: searching "Shop" finds the queue line that names the site, and the Shop website in the IIS request logs group.
  await charts.getByRole('searchbox', { name: 'Find a counter' }).fill('Shop');
  const queue = charts.locator('label.bbc-pick', { hasText: QUEUE });
  await expect(queue).toHaveAttribute('title', QUEUE);
  const iisPicker = charts.getByTestId('bb-iislog-picker');
  await expect(iisPicker).toBeVisible();
  await expect(iisPicker.locator('summary span[title="Shop (W3SVC91)"]')).toBeVisible();
  await expect(iisPicker.locator('[data-testid="bb-iislog-pick"][data-site="W3SVC92"]')).toHaveCount(0);

  // Ticking the queue line puts its label in the legend; the Shop website has its own card, named by the server's label.
  await queue.getByRole('checkbox').check();
  await expect(charts.locator('.bbc-lgt', { hasText: QUEUE })).toHaveAttribute('title', QUEUE);
  // BL-1045: the card shows the server's name with the W3SVC id beside it.
  const shopCard = charts.locator('[data-testid="bb-iislog-card"][data-site="W3SVC91"]');
  await expect(shopCard).toContainText('Shop (W3SVC91)');
  await expect(charts.getByTestId('bb-iislog-card').first()).toHaveAttribute('data-site', 'W3SVC91');

  // The site with no name is found by its bare id, and its card keeps a plain title with the id beside it.
  await charts.getByRole('searchbox', { name: 'Find a counter' }).fill('W3SVC92');
  const barePick = iisPicker.locator('[data-testid="bb-iislog-pick"][data-site="W3SVC92"][data-key="requests"]');
  await expect(iisPicker.locator('summary span[title="Site 92 (W3SVC92)"]')).toBeVisible();
  await barePick.check();
  await expect(barePick).toBeChecked();
  const bareCard = charts.locator('[data-testid="bb-iislog-card"][data-site="W3SVC92"]');
  await expect(bareCard).toBeVisible();
  await expect(bareCard).toContainText('Site 92 (W3SVC92)');

  // Everything: the same three labels, with the full label as the row tooltip.
  await charts.getByRole('button', { name: 'Everything', exact: true }).click();
  await charts.getByRole('searchbox', { name: 'Find a counter' }).fill('Shop');
  await expect(charts.getByRole('rowheader', { name: SHOP })).toHaveAttribute('title', SHOP);
  await expect(charts.getByRole('rowheader', { name: QUEUE })).toHaveAttribute('title', QUEUE);
  await charts.getByRole('searchbox', { name: 'Find a counter' }).fill('W3SVC92');
  await expect(charts.getByRole('rowheader', { name: BARE })).toHaveAttribute('title', BARE);
});
