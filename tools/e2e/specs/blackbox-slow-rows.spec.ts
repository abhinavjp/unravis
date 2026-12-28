// BL-1120: the slow Redis command, latency spike and MongoDB operation lists on Open charts. Starts at home: the Blackbox drawer, a
// row, its charts. web-d is the demo's other server whose recording holds made-up Redis and MongoDB rows; web-a is this PC, with none.
import type { Page, Route } from '@playwright/test';
import { test, expect } from '../support/fixtures';
import { openChartsFromRow } from '../support/bbStatus';

test.use({ demoOptions: { cases: false } });

async function lists(page: Page, name: string) {
  await openChartsFromRow(page, name);
  const charts = page.locator('dialog.bbc[open]');
  const box = charts.getByTestId('bb-rows');
  await expect(box).toBeVisible();
  return { charts, box };
}

test('BL-1120 another server: lists the slow commands, spikes and operations, marks them on the charts, both themes and width 390', async ({ page }, info) => {
  const { charts, box } = await lists(page, 'web-d');
  await box.getByTestId('bb-rows-load').click();
  const slow = box.getByTestId('bb-rows-slow');
  await expect(slow.locator('tbody tr')).toHaveCount(2);
  await expect(slow.locator('tbody tr').first()).toContainText('keys');
  await expect(slow.locator('tbody tr').first()).toContainText('1.8 s');
  await expect(box.getByTestId('bb-rows-latency').locator('tbody tr')).toContainText('command');
  const mongo = box.getByTestId('bb-rows-mongo').locator('tbody tr');
  await expect(mongo).toContainText('COLLSCAN');
  await expect(mongo).toContainText('14 s');
  for (const id of ['slow', 'latency', 'mongo']) {
    const b = box.getByTestId('bb-rows-mark-' + id);
    await b.click();
    await expect(b).toHaveAttribute('aria-pressed', 'true');
    await expect(box.getByTestId('bb-rows-' + id).getByRole('status')).toContainText('on the charts');
    await b.click();
    await expect(b).toHaveAttribute('aria-pressed', 'false');
  }
  await box.getByTestId('bb-rows-mark-slow').click();
  for (const theme of ['light', 'dark']) {
    for (const width of [1440, 390]) {
      await page.setViewportSize({ width, height: 900 });
      await page.evaluate((t) => { document.documentElement.dataset.theme = t; }, theme);
      await box.scrollIntoViewIfNeeded();
      await expect(slow).toBeVisible();
      // The section itself never widens the page; the figures table above it is not part of this change.
      expect(await box.evaluate((d) => d.scrollWidth - d.clientWidth)).toBeLessThanOrEqual(1);
      await page.screenshot({ path: info.outputPath(`rows-${theme}-${width}.png`) });
    }
  }
});

test('BL-1120 this PC: says Redis and MongoDB were not recorded, and a failed read says so and can be tried again', async ({ page, allow }) => {
  const { box } = await lists(page, 'web-a');
  let fail = true;
  await page.route(/\/api\/blackbox\/[^/]+\/series(\?.*)?$/, async (route: Route) => {
    if (fail && route.request().postData()?.includes('"rows":true')) return route.fulfill({ status: 500, json: { error: 'no' } });
    return route.continue();
  });
  allow(/500|Internal Server Error|series/i, 'the failed read is provoked on purpose');
  await box.getByTestId('bb-rows-load').click();
  await expect(box.getByRole('alert')).toBeVisible();
  fail = false;
  await box.getByTestId('bb-rows-retry').click();
  await expect(box.getByTestId('bb-rows-slow')).toContainText('Redis was not recorded in this time range.');
  await expect(box.getByTestId('bb-rows-latency')).toContainText('Redis was not recorded in this time range.');
  await expect(box.getByTestId('bb-rows-mongo')).toContainText('MongoDB operations were not recorded in this time range.');
});

test('BL-1120 a range over 24 hours offers no list', async ({ page }) => {
  const { charts, box } = await lists(page, 'web-d');
  await charts.locator('[data-bbc-custom]').click();
  const from = charts.locator('[data-bbc-range-from] input').first();
  await from.fill('2026-10-18');
  await from.blur();
  await charts.locator('[data-bbc-range-show]').click();
  await expect(box.getByTestId('bb-rows-toolong')).toBeVisible();
  await expect(box.getByTestId('bb-rows-load')).toHaveCount(0);
});
