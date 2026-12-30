// BL-148: what a scan of this PC leads to in the Add data step. The demo computer has no MongoDB, SQL Server or Redis, so the scan's
// answers are given by the test; the forms, the Redis save and the case read are the app's own.
import { test, expect, type Page } from '../support/fixtures';
import { goHome, openCase } from '../support/ui';

const OPEN = 'Checkout slowdown, 17 October';
const SCAN = '0123456789abcdef0123456789abcdef';
const finding = (id: string, detector: string, display: string) => ({
  id, detector, display, kind: 'remote-only', importer: '', host: 'PC', confidence: 80, shows: '', how: '', sizeBytes: 0, files: 0,
  oldest: '', newest: '', needsAdmin: false, cost: 'small', verified: false, unreadable: '', suggest: null
});

async function addData(page: Page) {
  await page.route('**/api/discover/**', (route) => {
    const path = new URL(route.request().url()).pathname;
    if (path.endsWith('/capabilities')) return route.fulfill({ json: { supported: true, elevated: false, os: 'windows' } });
    if (path.endsWith('/scans') && route.request().method() === 'POST') return route.fulfill({ status: 202, json: { scanId: SCAN } });
    return route.fulfill({
      json: {
        state: 'done', startedAt: new Date().toISOString(), gaps: [], host: null,
        findings: [finding('f-mongo-0001', 'mongo', 'MongoDB on this PC'), finding('f-sql-000001', 'sql', 'SQL Server on this PC'), finding('f-redis-0001', 'redis', 'Redis on port 6379')]
      }
    });
  });
  await goHome(page);
  await openCase(page, OPEN);
  await page.getByRole('button', { name: 'Sources and connections' }).first().click();
  await page.locator('[data-hub-tab]').and(page.getByRole('tab', { name: 'Add data', exact: true })).click();
}

async function open(page: Page, id: string) {
  await page.getByRole('button', { name: /^Find on this PC/ }).click();
  const look = page.getByRole('button', { name: 'Look on this PC' });
  const row = page.locator(`[data-finding="${id}"]`);
  await expect(look.or(row).first()).toBeVisible();
  if (await look.count()) await look.click();
  await row.getByRole('button').first().click();
}

const values = (page: Page) => page.locator('.cardwrap input').evaluateAll((list) => list.map((i) => (i as HTMLInputElement).value));
const back = (page: Page) => page.getByRole('button', { name: 'Back to the list' }).click();

test('BL-148 (1): a found MongoDB and SQL Server open their forms with the usual local address filled in', async ({ page }) => {
  await addData(page);
  await open(page, 'f-mongo-0001');
  await expect.poll(() => values(page)).toContain('mongodb://localhost:27017');
  // Nothing was typed, so leaving does not ask.
  await back(page);
  await open(page, 'f-sql-000001');
  await expect.poll(() => values(page)).toContain('localhost');
});

test('BL-148 (2): a found Redis is added by address, and one that does not answer stays on the list, marked', async ({ page }) => {
  await addData(page);
  await open(page, 'f-redis-0001');
  await page.locator('#cw-host').fill('127.0.0.1');
  await page.locator('#cw-port').fill('1');
  await page.locator('[data-key="cw-save"]').click();
  await expect(page.locator('.cardwrap')).toContainText('It stays on your list, marked.', { timeout: 30_000 });
  await expect(page.locator('.rail')).toContainText('127.0.0.1:1');
});

test('BL-148 (3): a case closed somewhere else says so when the window gets focus back, and nothing more can be added', async ({ page }) => {
  await addData(page);
  await expect(page.locator('.tile').first()).toBeEnabled();
  await page.route(/\/api\/cases\/[^/]+$/, async (route) => {
    if (route.request().method() !== 'GET') return route.continue();
    const real = await route.fetch();
    return route.fulfill({ response: real, json: { ...(await real.json()), state: 'closed' } });
  });
  // The page reads again at most every 1.5 seconds, so the focus event is sent until the read has happened.
  await expect(async () => {
    await page.evaluate(() => window.dispatchEvent(new Event('focus')));
    await expect(page.getByText('This case cannot take new data right now').first()).toBeVisible({ timeout: 500 });
  }).toPass();
  await expect(page.locator('.tile:enabled')).toHaveCount(0);
  await expect(page.getByRole('button', { name: 'Review', exact: true })).toBeDisabled();
});
