// BBMX-2: the top buttons of the Blackbox panel that no other spec presses by name: Scan this PC, Try again after the list failed to
// load, and Add it to the list for a Blackbox found on this PC but not listed. Path: Home > Blackbox (header). Each test starts at home.
// The list is the demo server's real answer; only the parts under test are changed with page.route.
import { test, expect, type Page } from '../support/fixtures';
import { goHome } from '../support/ui';
import { blackboxDrawer } from '../support/bbStatus';

/** Changes only the this-PC part of the real list answer (the same way bl-aud-078-blackbox-check.spec.ts does). */
async function thisPcIs(page: Page, patch: Record<string, unknown>) {
  await page.route(/\/api\/blackbox(\/this-pc)?(\?.*)?$/, async (route) => {
    if (route.request().method() !== 'GET') return route.fallback();
    const res = await route.fetch();
    const j = await res.json();
    if (j.thisPc) Object.assign(j.thisPc, patch);
    else if ('installed' in j) Object.assign(j, patch);
    await route.fulfill({ response: res, json: j });
  });
}

test('BBMX-2p: Scan this PC asks this PC again and says what it found', async ({ page }) => {
  await thisPcIs(page, { scanned: true, installed: false, running: false });
  const scans: string[] = [];
  page.on('request', (r) => { if (new URL(r.url()).pathname === '/api/blackbox/this-pc') scans.push(r.method()); });
  await goHome(page);
  const drawer = await blackboxDrawer(page);
  const before = scans.length;
  const scan = drawer.locator('[data-panel-scan]');
  await expect(scan).toHaveText('Scan this PC');
  await scan.click();
  await expect(drawer.getByText('This PC has no Blackbox. Place one here, or scan again after you install one.')).toBeVisible();
  await expect.poll(() => scans.length).toBeGreaterThan(before);
  await expect(scan).toBeEnabled();
});

test('BBMX-2q: when the list cannot be loaded, Try again loads it and the rows show', async ({ page, allow }) => {
  allow(/status of 500/, 'the Blackbox list fails once on purpose to show Try again');
  let fail = true;
  await page.route(/\/api\/blackbox(\?.*)?$/, (route) => {
    if (!fail || route.request().method() !== 'GET') return route.fallback();
    return route.fulfill({ status: 500, contentType: 'application/json', body: JSON.stringify({ error: 'The list could not be read (test).' }) });
  });
  await goHome(page);
  const drawer = await blackboxDrawer(page);
  await expect(drawer.getByRole('alert').filter({ hasText: 'The Blackbox list could not be loaded.' })).toBeVisible();
  const retry = drawer.locator('[data-panel-retry]');
  await expect(retry).toHaveText('Try again');
  fail = false;
  await retry.click();
  await expect(retry).toHaveCount(0);
  await expect(drawer.getByRole('button', { name: /^Open status: / }).first()).toBeVisible();
});

test('BBMX-2r: a Blackbox found on this PC but not listed offers Add it to the list, which opens the add form with its folder', async ({ page }) => {
  const FOLDER = String.raw`C:\ProgramData\Unravis\Blackbox`;
  await thisPcIs(page, { scanned: true, installed: true, listed: false, configUnreadable: false, folder: FOLDER, name: 'this-pc-box' });
  await goHome(page);
  const drawer = await blackboxDrawer(page);
  await expect(drawer.getByText('A Blackbox is installed on this PC but is not in the list yet.')).toBeVisible();
  const add = drawer.locator('[data-panel-this-pc-add]');
  await expect(add).toHaveText('Add it to the list');
  await add.click();
  await expect(drawer.getByRole('heading', { name: 'Add a Blackbox' })).toBeVisible();
  await expect(drawer.getByLabel('Folder, network share, or address and port')).toHaveValue(FOLDER);
  await expect(drawer.getByLabel('Name', { exact: true })).toHaveValue('this-pc-box');
});
