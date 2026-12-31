// BL-AUD-079: the parts of web/prototype/blackbox-coverage-PROTOTYPE.html the Coverage screen lacked.
// Path: Home > Blackbox (header) > web-a > status > Coverage. The answer is the demo recorder's real one; a test changes only the fields it names.
import { test, expect, type Page } from '../support/fixtures';
import { openStatus } from '../support/bbStatus';

test.use({ demoOptions: { cases: false } });

async function openCoverage(page: Page) {
  const pop = await openStatus(page, 'web-a');
  await pop.locator('[data-act="open-coverage"]').click();
  const screen = page.locator('dialog.cov[open]');
  await expect(screen.locator('tbody tr[data-type]')).toHaveCount(9); // BL-1061 added the Redis and MongoDB rows
  return screen;
}

test('BL-AUD-079: Refresh says what it found, and the comparison period explains itself', async ({ page }) => {
  const screen = await openCoverage(page);
  await screen.getByRole('button', { name: 'Refresh', exact: true }).click();
  await expect(screen.locator('[data-checked-note]')).toContainText('Checked again just now.');
  await screen.getByRole('button', { name: 'Add a comparison period' }).click();
  await screen.getByRole('button', { name: 'About the comparison period' }).click();
  await expect(screen.locator('#cov-ref-help')).toHaveText('It may not have been healthy.');
});

test('BL-AUD-079: the SQL row says why, with details, and a partly recorded window names its list of gaps', async ({ page }) => {
  await page.route('**/api/blackbox/*/coverage', async (route) => {
    const response = await route.fetch();
    const answer = await response.json();
    const one = answer.items[0];
    one.stale = false;
    one.sql = { verdict: 'needs-grant' };
    const queue = one.windows.investigation.kinds.find((k: { type: string }) => k.type === 'queue');
    Object.assign(queue, { state: 'partly', recordedMinutes: 50, totalMinutes: 60, missing: [{ from: one.windows.investigation.from, to: one.windows.investigation.to }] });
    await route.fulfill({ response, json: answer });
  });
  const screen = await openCoverage(page);
  await expect(screen.locator('tr[data-type="sql"] th')).toContainText('The SQL login is missing a right the recorder needs.');
  await screen.getByRole('button', { name: 'Show details' }).click();
  await expect(screen.locator('#cov-sql-detail')).toContainText('SQL Server blocked it');
  await screen.getByRole('button', { name: 'Hide details' }).click();
  await expect(screen.locator('#cov-sql-detail')).toBeHidden();
  await screen.locator('tr[data-type="queue"] .cov-gapbtn').click();
  await expect(screen.getByRole('list', { name: 'List of gaps' })).toBeVisible();
  await screen.getByRole('button', { name: 'Close list' }).click();
});
