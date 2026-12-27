// Open charts, Custom From/To (BL-1240): the form, the warning before the oldest reading, stop and load the rest.
import { test, expect, type Page } from '../support/fixtures';
import type { Locator } from '@playwright/test';
import { goHome } from '../support/ui';
import { openChartsFromRow } from '../support/bbStatus';

const SERIES = /\/api\/blackbox\/[^/]+\/series(\?.*)?$/;
// The demo recording is from 20 Oct 2026.

async function pick(page: Page): Promise<Locator> {
  await goHome(page);
  await openChartsFromRow(page, 'web-a');
  const charts = page.locator('dialog.bbc[open]');
  await expect(charts.locator('canvas').first()).toBeVisible();
  await charts.locator('[data-bbc-custom]').click();
  await expect(charts.locator('[data-bbc-range-form]')).toBeVisible();
  for (const [part, date] of [['from', '2000-01-01'], ['to', '2026-10-20']]) {
    const group = charts.locator(`[data-bbc-range-${part}]`);
    await group.locator('input').first().fill(date);
    await group.locator('input').first().blur();
  }
  return charts;
}

test('BL-1240 Open charts range: a From before the oldest reading warns, and Start at the oldest clears it', async ({ page }) => {
  const charts = await pick(page);
  await charts.locator('[data-bbc-range-show]').click();
  await expect(charts.locator('[data-bbc-start-oldest]')).toBeVisible();
  await charts.locator('[data-bbc-start-oldest]').click();
  await expect(charts.locator('[data-bbc-start-oldest]')).toHaveCount(0);
});

test('BL-1240 Open charts range: Keep readings longer goes to Days to keep', async ({ page }) => {
  const charts = await pick(page);
  await charts.locator('[data-bbc-range-show]').click();
  await charts.locator('[data-bbc-keep-days]').click();
  await expect(page.locator('.bb-status-pop #c-days')).toBeFocused();
});

test('BL-1240 Open charts range: a long load can be stopped, then the rest loaded', async ({ page }) => {
  // Five days of saved readings, so the range is read in parts; every part after the first waits to be released.
  await page.route(/\/api\/blackbox(\?.*)?$/, async (route) => {
    const response = await route.fetch();
    const body = await response.json();
    for (const item of body.items ?? []) if (item.facts) item.facts.firstSample = '2026-10-15T00:00:00.000Z';
    await route.fulfill({ response, json: body });
  });
  const charts = await pick(page);
  let reads = 0;
  let release = () => {};
  const held = new Promise<void>((r) => { release = r; });
  await page.route(SERIES, async (route) => {
    // The quick ask for the stored per-minute summary (BL-1009) goes to the demo as it is: this test holds the reads of every reading.
    if (route.request().postDataJSON()?.storedOnly) return route.continue();
    if (++reads > 1) await held;
    const response = await route.fetch({ headers: { ...route.request().headers(), accept: 'application/json' } });
    const answer = await response.json();
    answer.oldestSaved = '2026-10-15T00:00:00.000Z';
    await route.fulfill({ response, json: answer });
  });
  await charts.locator('[data-bbc-range-show]').click();
  await charts.locator('[data-bbc-load-stop]').click();
  await expect(charts.locator('[data-bbc-load-rest]')).toBeFocused();
  release();
  await charts.locator('[data-bbc-load-rest]').click();
  await expect(charts.locator('[data-bbc-load-rest], [data-bbc-load-stop]')).toHaveCount(0);
  await expect(charts.locator('[data-bbc-range-said]')).toBeFocused();
});
