// BBCHK-3 fidelity: the pieces of the "Check connection" box that the approved prototype shows and that a first-time investigator needs.
// 1. "Words used here" fold in the status pop-up under Connections. 2. "Check all three" with nothing set up is never a dead end.
// 3. SQL Server on this PC is checked by the recorder's own Windows login, so there are no login fields to fill.
import { test, expect, type Page, type Locator } from '../support/fixtures';

async function openStatus(page: Page, name: string): Promise<Locator> {
  await page.getByRole('button', { name: 'Blackbox', exact: true }).click();
  const drawer = page.getByRole('dialog', { name: 'Blackbox' });
  await drawer.getByRole('button', { name: 'Open status: ' + name }).click();
  const pop = page.locator('dialog.pop[open]').getByRole('region', { name: new RegExp('^' + name + '\\b') });
  await expect(pop.getByRole('heading', { name: 'Connections' })).toBeVisible();
  return pop;
}

const row = (pop: Locator, kind: 'sql' | 'redis' | 'mongo') => pop.locator('[data-check="' + kind + '"]');

/** Nothing saved anywhere: no saved SQL Server entry, no saved MongoDB connection. Only the lists are changed. */
async function nothingSaved(page: Page) {
  await page.route('**/api/sql-connections', (route) => (route.request().method() === 'GET' ? route.fulfill({ status: 200, contentType: 'application/json', body: '[]' }) : route.fallback()));
  await page.route('**/api/connections/recent', (route) => route.fulfill({ status: 200, contentType: 'application/json', body: '[]' }));
}

/** Counts every ask of the check endpoint. */
async function countAsks(page: Page) {
  const asked: any[] = [];
  await page.route('**/api/blackbox/check-connection', async (route) => {
    asked.push(route.request().postDataJSON());
    await route.fallback();
  });
  return asked;
}

test('BBCHK-3: "Words used here" folds open in the status pop-up and explains the words', async ({ page }) => {
  const pop = await openStatus(page, 'web-b');
  const fold = pop.locator('details.words');
  await expect(fold).toBeVisible();
  await expect(fold).not.toHaveAttribute('open', '');
  await expect(fold.getByText('The numbered door a database listens on.')).toBeHidden();
  await fold.locator('summary').click();
  await expect(fold).toHaveAttribute('open', '');
  for (const word of ['Port', 'Firewall', 'VPN', 'Sign-in']) await expect(fold.locator('dt', { hasText: word }).first()).toBeVisible();
  await fold.locator('summary').click();
  await expect(fold).not.toHaveAttribute('open', '');
});

test('BBCHK-3: Check all three with nothing set up is not a dead end: each source says Not set up, shows a Fix line and Set it up, and no request is sent', async ({ page }) => {
  await nothingSaved(page);
  const asked = await countAsks(page);
  const pop = await openStatus(page, 'web-b');
  const all = pop.getByRole('button', { name: 'Check all three' });
  await expect(all).toBeEnabled();
  await all.click();
  await expect(pop.locator('[data-check-summary]')).toContainText('Nothing to check yet');
  await expect(all).toBeEnabled();
  // SQL Server and MongoDB have no saved entry: each says Not set up, with what to do and a way to set it up.
  for (const kind of ['sql', 'mongo'] as const) {
    const r = row(pop, kind);
    await expect(r.locator('[data-check-state]').first()).toHaveText('–Not set up');
    await expect(r.locator('[data-check-fix]')).toContainText('Fix:');
    await expect(r.getByRole('button', { name: 'Set it up' })).toBeVisible();
  }
  // Redis of another server has no saved address: it asks for one instead of saying nothing.
  await expect(row(pop, 'redis').getByLabel('Server', { exact: true })).toBeVisible();
  // The cursor lands on the first Set it up, so the next step is one key press away.
  await expect(row(pop, 'sql').getByRole('button', { name: 'Set it up' })).toBeFocused();
  expect(asked).toHaveLength(0);
});

test('BBCHK-3 BBFLOW-14: SQL Server on this PC is checked by the recorder\'s own Windows login, so there are no login fields', async ({ page }) => {
  await page.route(/\/api\/blackbox(\/this-pc)?(\?.*)?$/, async (route) => {
    if (route.request().method() !== 'GET') return route.fallback();
    const res = await route.fetch();
    const j = await res.json();
    if (j.thisPc) j.thisPc.sqlInstalled = true;
    else if ('installed' in j) j.sqlInstalled = true;
    await route.fulfill({ response: res, json: j });
  });
  const asked = await countAsks(page);
  const pop = await openStatus(page, 'web-a');
  const sql = row(pop, 'sql');
  await expect(sql).toContainText('Windows login');
  await expect(sql.locator('input')).toHaveCount(0);
  await expect(sql.getByLabel(/user( name)?/i)).toHaveCount(0);
  await expect(sql.getByLabel(/password/i)).toHaveCount(0);
  await sql.getByRole('button', { name: 'Check connection: SQL Server' }).click();
  await expect(sql.locator('[data-check-state]').first()).toHaveText('✓Passed');
  expect(asked).toEqual([{ kind: 'sql', thisPc: true }]);
});
