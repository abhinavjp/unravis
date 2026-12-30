// The coverage screen (BL-1005): opened from the status pop-up and from the charts, it shows the seven kinds of data with what each
// does right now and whether the chosen window recorded it. Reads the demo Blackbox "web-a" through the same tool code as the CLI.
import { test, expect } from '../support/fixtures';
import { blackboxDrawer, openChartsFromRow, openStatus } from '../support/bbStatus';

test.use({ demoOptions: { cases: false } });

test('BBCOV-1 Coverage opens from the status pop-up and lists nine kinds of data', async ({ page }) => {
  const pop = await openStatus(page, 'web-a');
  await pop.locator('[data-act="open-coverage"]').click();
  const screen = page.locator('dialog.cov[open]');
  await expect(screen.getByRole('heading', { name: 'Coverage' })).toBeVisible();
  await expect(screen.locator('tbody tr')).toHaveCount(9);
  await expect(screen.getByRole('columnheader', { name: 'Investigation window' })).toBeVisible();
  await expect(screen).toContainText('No case is open, so this shows the last 24 hours.');
  await expect(screen.locator('tr[data-type="services"]')).toContainText('Not recorded');
  await screen.getByRole('button', { name: 'Add a comparison period' }).click();
  await expect(screen.getByRole('columnheader', { name: 'Comparison period' })).toBeVisible();
  await page.keyboard.press('Escape');
  await expect(page.locator('dialog.cov')).toHaveCount(0);
  await expect(pop).toBeVisible();
});

test('BBCOV-7 BL-1061 Redis and MongoDB have their own rows and a kind that was not recorded says why', async ({ page }) => {
  const pop = await openStatus(page, 'web-a');
  await pop.locator('[data-act="open-coverage"]').click();
  const screen = page.locator('dialog.cov[open]');
  for (const [type, name] of [['redis', 'Redis'], ['mongo', 'MongoDB']]) {
    const row = screen.locator(`tr[data-type="${type}"]`);
    await expect(row.locator('th')).toContainText(name);
    await expect(row.locator('[data-reason]')).not.toBeEmpty();
    await expect(row).not.toContainText('blackbox_get_status');
  }
});

test('BBCOV-2 Coverage opens over the charts and Esc closes only Coverage', async ({ page }) => {
  await blackboxDrawer(page);
  await openChartsFromRow(page, 'web-a');
  await page.locator('dialog.bbc[open] [data-act="open-coverage"]').click();
  await expect(page.locator('dialog.cov[open] tbody tr')).toHaveCount(9);
  await page.keyboard.press('Escape');
  await expect(page.locator('dialog.cov')).toHaveCount(0);
  await expect(page.locator('dialog.bbc[open]')).toBeVisible();
});

test('BBCOV-6 a saved copy says when it was pulled and does not read as a stopped recorder (BL-1185)', async ({ page }) => {
  const pulledThrough = new Date(Date.now() - 6 * 3600_000).toISOString();
  const asked: number[] = [];
  await page.route('**/api/blackbox/*/coverage', async (route) => {
    asked.push(Date.parse(route.request().postDataJSON().to));
    const response = await route.fetch();
    const answer = await response.json();
    answer.items[0].copy = { pulledThrough, say: 'Saved copy. Last pulled 1 Dec 09:10 UTC.' };
    answer.items[0].windows.investigation.clampedToPull = true;
    await route.fulfill({ response, json: answer });
  });
  const pop = await openStatus(page, 'web-a');
  await pop.locator('[data-act="open-coverage"]').click();
  const screen = page.locator('dialog.cov[open]');
  await expect(screen.locator('.cov-headline')).toContainText('Saved copy. Last pulled 1 Dec 09:10 UTC.');
  await expect(screen.getByRole('columnheader', { name: 'When pulled' })).toBeVisible();
  await expect(screen).toContainText('Later minutes are not counted.');
  await expect(screen).toContainText('this shows the last 24 hours before the pull.');
  expect(asked.at(-1)! <= Date.parse(pulledThrough)).toBe(true);
  await expect(screen).not.toContainText('The recorder is not running');
});

test('BBCOV-5 while a new window is read, the old table is gone and the controls wait (BL-1005)', async ({ page }) => {
  const pop = await openStatus(page, 'web-a');
  await pop.locator('[data-act="open-coverage"]').click();
  const screen = page.locator('dialog.cov[open]');
  await expect(screen.locator('tbody tr')).toHaveCount(9);
  let release = () => {};
  const held = new Promise<void>((done) => { release = done; });
  await page.route('**/api/blackbox/*/coverage', async (route) => { await held; await route.continue(); });
  await screen.getByRole('button', { name: 'Add a comparison period' }).click();
  await expect(screen.locator('tbody tr')).toHaveCount(0);
  await expect(screen).toContainText('Reading the recording');
  await expect(screen.getByRole('button', { name: 'Last 24 hours' })).toBeDisabled();
  await expect(screen.getByRole('button', { name: 'Remove comparison period' })).toBeDisabled();
  release();
  await expect(screen.locator('tbody tr')).toHaveCount(9);
  await expect(screen.getByRole('button', { name: 'Last 24 hours' })).toBeEnabled();
});
