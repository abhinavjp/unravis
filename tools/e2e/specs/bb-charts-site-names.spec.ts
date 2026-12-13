import { openChartsFromRow } from '../support/bbStatus';
// BL-1045: the Blackbox charts show the server's own IIS site labels (site name plus W3SVC id) in the counter picker, the Everything
// list and the legend. The demo recording may carry no IIS lines, so the series answer is read for real and three IIS lines are added.
import { test, expect } from '../support/fixtures';

test.use({ demoOptions: { cases: false } });

const SHOP = 'Requests for site Shop (W3SVC91)';
const BARE = 'Requests for site W3SVC92';
const QUEUE = 'Requests waiting in queue (pool SiteNamesPool, used by site Shop (W3SVC93))';

test('BL-1045 Blackbox charts name IIS sites by the server label in the picker, Everything and the legend', async ({ page }) => {
  await page.route(/\/api\/blackbox\/[^/]+\/series(\?.*)?$/, async (route) => {
    // Ask for JSON (the older-server answer) so the lines can be edited; the page reads it the same way.
    const response = await route.fetch({ headers: { ...route.request().headers(), accept: 'application/json' } });
    const answer = await response.json();
    const points = answer.lines[0].points;
    answer.lines.push(
      { key: 'iisLog.W3SVC91.requests', group: 'iisLog', label: SHOP, unit: 'count', points },
      { key: 'iisLog.W3SVC92.requests', group: 'iisLog', label: BARE, unit: 'count', points },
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

  // Counter picker: searching "Shop" finds the site lines and the queue line that names the site.
  await charts.getByRole('searchbox', { name: 'Find a counter' }).fill('Shop');
  const shop = charts.locator('label.bbc-pick', { hasText: SHOP });
  const queue = charts.locator('label.bbc-pick', { hasText: QUEUE });
  await expect(shop).toHaveAttribute('title', SHOP);
  await expect(queue).toHaveAttribute('title', QUEUE);
  await expect(charts.locator('label.bbc-pick')).toHaveCount(2);

  // The site with no name keeps its bare id and is found by that id.
  await charts.getByRole('searchbox', { name: 'Find a counter' }).fill('W3SVC92');
  const bare = charts.locator('label.bbc-pick', { hasText: BARE });
  await expect(bare).toHaveAttribute('title', BARE);

  // Ticking a site line puts its label in the legend.
  await bare.getByRole('checkbox').check();
  await expect(charts.locator('.bbc-lgt', { hasText: BARE })).toHaveAttribute('title', BARE);
  await charts.getByRole('searchbox', { name: 'Find a counter' }).fill('Shop');
  await shop.getByRole('checkbox').check();
  await expect(charts.locator('.bbc-lgt', { hasText: SHOP })).toHaveAttribute('title', SHOP);

  // Everything: the same three labels, with the full label as the row tooltip.
  await charts.getByRole('button', { name: 'Everything', exact: true }).click();
  await charts.getByRole('searchbox', { name: 'Find a counter' }).fill('Shop');
  await expect(charts.getByRole('rowheader', { name: SHOP })).toHaveAttribute('title', SHOP);
  await expect(charts.getByRole('rowheader', { name: QUEUE })).toHaveAttribute('title', QUEUE);
  await charts.getByRole('searchbox', { name: 'Find a counter' }).fill('W3SVC92');
  await expect(charts.getByRole('rowheader', { name: BARE })).toHaveAttribute('title', BARE);
});
