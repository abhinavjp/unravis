// BBMX-2: the Saved connections block on a case home, for the buttons no other spec presses: Refresh, Try again after a failed read,
// the way out of an unreadable saved MongoDB file (ask, keep, set aside), and Move them again after the key keeper refused to remove.
// Each test starts from the start screen, opens the demo case and clicks the control by its data-* hook, then checks what it did.
import { test, expect, type Page } from '../support/fixtures';

const CASE = 'Checkout slowdown, 17 October';

async function savedConnections(page: Page) {
  await page.getByRole('button', { name: 'All cases', exact: true }).click();
  await page.getByRole('button', { name: 'Open case ' + CASE }).click();
  await expect(page.locator('#home-sources')).toBeVisible();
  const block = page.getByRole('region', { name: 'Saved connections' });
  await expect(block).toBeVisible();
  return block;
}
const rowsOf = (block: ReturnType<Page['locator']>) => block.getByRole('list', { name: 'Saved connections' }).getByRole('listitem');

test('BBMX-2a: Refresh reads the saved connections again and keeps the rows', async ({ page }) => {
  const block = await savedConnections(page);
  await expect(rowsOf(block)).toHaveCount(2);
  let reads = 0;
  page.on('request', (r) => { if (r.method() === 'GET' && new URL(r.url()).pathname === '/api/sql-connections') reads++; });
  const refresh = block.locator('[data-conn-refresh]');
  await expect(refresh).toHaveText('Refresh');
  await refresh.click();
  await expect.poll(() => reads).toBe(1);
  await expect(rowsOf(block)).toHaveCount(2);
  await expect(rowsOf(block).filter({ hasText: 'Demo SQL Server' })).toHaveCount(1);
});

test('BBMX-2b: when both lists fail to load, Try again reads them again and the rows come back', async ({ page, allow }) => {
  allow(/status of 500/, 'both saved-connection lists fail once on purpose to show Try again');
  let fail = true;
  for (const path of ['**/api/sql-connections', '**/api/connections/recent']) {
    await page.route(path, (route) => {
      if (!fail || route.request().method() !== 'GET') return route.continue();
      return route.fulfill({ status: 500, contentType: 'application/json', body: JSON.stringify({ error: 'The list could not be read (test).' }) });
    });
  }
  const block = await savedConnections(page);
  const retry = block.locator('[data-conn-retry]');
  await expect(retry).toHaveText('Try again');
  await expect(rowsOf(block)).toHaveCount(0);
  fail = false;
  await retry.click();
  await expect(retry).toHaveCount(0);
  await expect(rowsOf(block)).toHaveCount(2);
});

test('BBMX-2c: an unreadable saved MongoDB file offers Set aside; No keeps it, Yes sets it aside once and says where it is kept', async ({ page, allow }) => {
  allow(/status of 503/, 'the saved MongoDB connections file is reported unreadable on purpose');
  let damaged = true;
  const posts: string[] = [];
  await page.route('**/api/connections/recent', (route) => {
    if (!damaged || route.request().method() !== 'GET') return route.continue();
    return route.fulfill({ status: 503, contentType: 'application/json', body: JSON.stringify({ error: 'The saved connections file cannot be read (test).', code: 'saved-file-damaged' }) });
  });
  await page.route('**/api/connections/recent/set-aside', (route) => {
    posts.push(route.request().method());
    damaged = false;
    return route.fulfill({ status: 200, contentType: 'application/json', body: JSON.stringify({ name: 'recent-connections.unreadable-1.json', folder: '' }) });
  });
  const block = await savedConnections(page);
  const box = block.locator('[data-saved-file-damaged]');
  await expect(box).toContainText('The saved connections file cannot be read (test).');

  const ask = box.locator('[data-set-aside-ask]');
  await expect(ask).toHaveText('Set aside and start a new list');
  await ask.click();
  await expect(box.locator('[data-set-aside-confirm]')).toBeVisible();
  await expect(box.locator('[data-set-aside-keep]')).toBeFocused();

  await box.locator('[data-set-aside-keep]').click();
  await expect(box.locator('[data-set-aside-confirm]')).toHaveCount(0);
  await expect(box.locator('[data-set-aside-ask]')).toBeFocused();
  expect(posts).toEqual([]);

  await box.locator('[data-set-aside-ask]').click();
  await expect(box.locator('[data-set-aside]')).toHaveText('Yes, set it aside');
  await box.locator('[data-set-aside]').click();
  await expect.poll(() => posts).toEqual(['POST']);
  await expect(block.locator('[data-notice]')).toContainText('It is saved as recent-connections.unreadable-1.json');
  await expect(block.locator('[data-saved-file-damaged]')).toHaveCount(0);
});

test('BBMX-2d: when the key keeper refuses to remove the old copies, Move them again moves once and the offer goes', async ({ page, allow }) => {
  allow(/status of 409/, 'the key keeper refuses the removal once on purpose');
  await page.route('**/api/keeper/remove-old', (route) => route.fulfill({
    status: 409, contentType: 'application/json',
    body: JSON.stringify({ error: 'Not every old saved connection is in the key keeper yet, so the old copies were kept. Move them first.', code: 'not-verified' }),
  }));
  const moves: string[] = [];
  page.on('request', (r) => { if (new URL(r.url()).pathname === '/api/keeper/migrate') moves.push(r.method()); });
  await page.evaluate(() => { location.hash = '#keeper=moved'; });
  await savedConnections(page);
  const card = page.locator('[data-keeper=moved]');
  await card.locator('[data-remove-old]').click();
  await page.locator('[data-keeper-remove-yes]').click();
  await expect(card.getByRole('alert')).toContainText('so the old copies were kept');
  const again = card.locator('[data-keeper-move-again]');
  await expect(again).toHaveText('Move them again');
  await again.click();
  await expect.poll(() => moves).toEqual(['POST']);
  await expect(card.locator('[data-keeper-move-again]')).toHaveCount(0);
  await expect(card.locator('[data-keeper-head]')).toHaveText('Your saved connections are in the key keeper');
});

test('BBMX-2e: the SQL Server form checks Blackbox access, the grant script copies, and Cancel closes the form with nothing saved', async ({ page, context }) => {
  await context.grantPermissions(['clipboard-read', 'clipboard-write']);
  const SCRIPT = 'GRANT VIEW SERVER STATE TO [qa_reader];';
  const asked: unknown[] = [];
  await page.route('**/api/sql-connections/access', (route) => {
    asked.push(route.request().postDataJSON());
    return route.fulfill({ status: 200, contentType: 'application/json', body: JSON.stringify({
      reached: true, version: '16.0', ready: false, verdict: 'needs-grant', script: SCRIPT, writableDatabases: 0,
      checks: [{ id: 'view-server-state', state: 'failed', label: 'View server state', detail: 'Not granted (test).' }],
    }) });
  });
  const saves: string[] = [];
  page.on('request', (r) => { if (r.method() === 'POST' && new URL(r.url()).pathname === '/api/sql-connections') saves.push(r.url()); });
  const block = await savedConnections(page);
  await block.locator('[data-conn-add-sql]').click();
  await page.locator('input[id$="-server"]').fill('qa-sql.example.invalid');
  await page.locator('input[id$="-user"]').fill('qa_reader');
  await page.locator('input[id$="-pass"]').fill('not-a-real-password');

  const access = page.locator('[data-sqlform-access]');
  await expect(access).toHaveText('Check Blackbox access');
  await access.click();
  await expect.poll(() => asked.length).toBe(1);
  await expect(page.locator('textarea.script')).toHaveValue(SCRIPT);

  const copy = page.locator('[data-access-copy]');
  await expect(copy).toHaveText('Copy script');
  await copy.click();
  await expect(page.getByText('Copied.', { exact: true })).toBeVisible();
  expect(await page.evaluate(() => navigator.clipboard.readText())).toBe(SCRIPT);

  const cancel = page.locator('[data-sqlform-cancel]');
  await expect(cancel).toHaveText('Cancel');
  await cancel.click();
  await expect(page.locator('input[id$="-server"]')).toHaveCount(0);
  await expect(block.locator('[data-conn-add-sql]')).toBeVisible();
  await expect(rowsOf(block).filter({ hasText: 'qa-sql.example.invalid' })).toHaveCount(0);
  expect(saves).toEqual([]);
});
