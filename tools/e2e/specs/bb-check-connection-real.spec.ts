// BBCHK-3 against the real endpoint: the status pop-up of the demo server asks POST /api/blackbox/check-connection and shows the plain
// word that the endpoint returns. The demo server never connects to a database, so each answer is the demo's own "works" answer.
import { test, expect, type Page } from '../support/fixtures';

/** The demo's this-PC recorder has no SQL collection set up. Say it has, so that SQL Server on this PC is something to check. Only the list is changed; the check itself is asked for real. */
async function sqlIsSetUp(page: Page) {
  await page.route(/\/api\/blackbox(\/this-pc)?(\?.*)?$/, async (route) => {
    if (route.request().method() !== 'GET') return route.fallback();
    const res = await route.fetch();
    const j = await res.json();
    if (j.thisPc) j.thisPc.sqlInstalled = true;
    else if ('installed' in j) j.sqlInstalled = true;
    await route.fulfill({ response: res, json: j });
  });
}

test.beforeEach(async ({ page }) => {
  await sqlIsSetUp(page);
});

async function openStatus(page: Page, name: string) {
  await page.getByRole('button', { name: 'Blackbox', exact: true }).click();
  const drawer = page.getByRole('dialog', { name: 'Blackbox' });
  await drawer.getByRole('button', { name: 'Open status: ' + name }).click();
  const pop = page.locator('dialog.pop[open]').getByRole('region', { name: new RegExp('^' + name + '\\b') });
  await expect(pop.getByRole('heading', { name: 'Connections' })).toBeVisible();
  return pop;
}

test('BBCHK-3: the real endpoint answers for this PC: SQL Server by the recorder login, and Redis at the recorder address', async ({ page, api }) => {
  const direct = await api('POST', '/api/blackbox/check-connection', { kind: 'sql', thisPc: true });
  expect(direct.status).toBe(200);
  expect(direct.json).toMatchObject({ ok: true, kind: 'sql', reasonCode: 'ok' });
  expect(direct.json.plain).toBe('Works. SQL Server answered and accepted the sign-in.');
  const none = await api('POST', '/api/blackbox/check-connection', { kind: 'sql' });
  expect(none.json).toMatchObject({ ok: false, reasonCode: 'not_set_up' });

  const pop = await openStatus(page, 'web-a');
  const sql = pop.locator('[data-check="sql"]');
  const asked = page.waitForResponse((r) => r.url().endsWith('/api/blackbox/check-connection') && r.request().method() === 'POST');
  await sql.getByRole('button', { name: 'Check connection: SQL Server' }).click();
  const res = await (await asked).json();
  expect(res).toMatchObject({ ok: true, reasonCode: 'ok', kind: 'sql' });
  await expect(sql.locator('[data-check-state]').first()).toHaveText('✓Passed');
  await expect(sql.locator('[data-check-sentence]')).toHaveText('SQL Server answered and accepted the sign-in.');
  await expect(sql.getByRole('button', { name: 'Check again: SQL Server' })).toBeEnabled();

  const redis = pop.locator('[data-check="redis"]');
  await redis.getByRole('button', { name: 'Check connection: Redis' }).click();
  await expect(redis.locator('[data-check-state]').first()).toHaveText('✓Passed');
  await expect(redis.locator('[data-check-sentence]')).toContainText('Redis answered and accepted the sign-in.');
});

test('BBCHK-3: the real endpoint for another server asks for a Redis address, then answers; Check all three shows the summary', async ({ page }) => {
  const pop = await openStatus(page, 'web-b');
  const redis = pop.locator('[data-check="redis"]');
  await redis.getByLabel('Server', { exact: true }).fill('redis-b.example.com');
  await redis.getByLabel('Port', { exact: true }).fill('6380');
  await redis.getByRole('button', { name: 'Check connection: Redis' }).click();
  await expect(redis.locator('[data-check-state]').first()).toHaveText('✓Passed');
  await expect(pop.locator('[data-check-summary]')).toContainText('1 of 3 passed');
  await pop.getByRole('button', { name: 'Check all three' }).click();
  await expect(pop.locator('[data-check-summary]')).toContainText(/passed/);
});
