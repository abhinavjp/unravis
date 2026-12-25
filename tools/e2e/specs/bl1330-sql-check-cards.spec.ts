// BL-1330: the five SQL Server cards of Open charts (approved prototype web/prototype/blackbox-charts-sqlchecks-PROTOTYPE.html, contract
// docs/prototypes/contracts/blackbox-charts-sqlchecks.md). Journey: Blackbox > Open charts > read the cards > open What to record or the fix.
// "web-a" is a demo recording whose SQL service writes these checks, read by the real reader. The states a demo recording does not have are
// put into the real answer of the server.
import { test, expect, type Page } from '../support/fixtures';
import { SIZES, openChartsFromRow } from '../support/bbStatus';

test.use({ demoOptions: { cases: false } });

const TITLES = ['SQL Server processor share', 'Backups', 'Consistency checks and damaged pages', 'Agent jobs', 'Slowest query plans (Query Store)'];
const cards = (page: Page) => page.locator('dialog.bbc[open]').getByTestId('bb-sqlcheck');
const card = (page: Page, id: string) => page.locator(`dialog.bbc[open] [data-testid="bb-sqlcheck"][data-card="${id}"]`);

/** Gives every card one state in the server's own answer. */
async function allCards(page: Page, state: string, tone: string, fix?: string) {
  await page.route('**/api/blackbox/*/series', async (route) => {
    const res = await route.fetch({ headers: { ...route.request().headers(), accept: 'application/json' } }); // not the packed form
    const body = await res.json();
    if (body.sql?.checks) body.sql.checks = body.sql.checks.map((c: { id: string }) => ({ id: c.id, state, tone, ...(fix ? { fix } : {}) }));
    return route.fulfill({ response: res, json: body });
  });
}

for (const size of SIZES) {
  test(`BL-1330: the cards show the last readings of the recording at ${size.name}px`, async ({ page }) => {
    await page.setViewportSize(size);
    await openChartsFromRow(page, 'web-a');
    await expect(cards(page)).toHaveCount(5);
    for (const [i, title] of TITLES.entries()) await expect(cards(page).nth(i).getByRole('heading', { level: 3 })).toHaveText(title);
    await expect(card(page, 'cpu').getByTestId('bb-sqlcheck-plot')).toBeVisible();
    await expect(card(page, 'backups')).toHaveAttribute('data-tone', 'warn');
    await expect(card(page, 'backups').getByRole('row')).toHaveCount(3);
    await expect(card(page, 'checks')).toContainText('never');
    await expect(card(page, 'jobs')).toContainText('0a1b2c3d');
    await expect(card(page, 'queryStore')).toContainText('Query Store reading is off');
    const help = card(page, 'backups').getByTestId('bb-sqlcheck-help');
    await help.click();
    await expect(help).toHaveAttribute('aria-expanded', 'true');
    await expect(card(page, 'backups')).toContainText('never by name');
    // the cards never widen the window; a wide table scrolls inside its own card
    expect(await page.getByTestId('bb-sqlchecks').evaluate((d) => d.scrollWidth - d.clientWidth)).toBeLessThanOrEqual(1);
  });

  test(`BL-1330: not ticked leads to What to record at ${size.name}px`, async ({ page }) => {
    await page.setViewportSize(size);
    await allCards(page, 'notTicked', 'idle');
    await openChartsFromRow(page, 'web-a');
    await expect(cards(page)).toHaveCount(5);
    await expect(card(page, 'backups')).toContainText('Not recorded');
    await expect(card(page, 'queryStore').getByTestId('bb-sqlcheck-record')).toHaveCount(0);
    await card(page, 'backups').getByTestId('bb-sqlcheck-record').click();
    await expect(page.locator('dialog.bbc')).toHaveCount(0);
  });

  test(`BL-1330: no permission shows the script to run, and only shows it, at ${size.name}px`, async ({ page }) => {
    await page.setViewportSize(size);
    const fix = '-- Run in SSMS as an admin.\nGRANT SELECT ON dbo.sysjobactivity TO [x];';
    await allCards(page, 'noPermission', 'warn', fix);
    await openChartsFromRow(page, 'web-a');
    const button = card(page, 'jobs').getByTestId('bb-sqlcheck-fix');
    await button.click();
    await expect(button).toHaveAttribute('aria-expanded', 'true');
    await expect(card(page, 'jobs').locator('pre')).toHaveText(fix);
    await page.context().grantPermissions(['clipboard-read', 'clipboard-write']);
    await card(page, 'jobs').getByTestId('bb-sqlcheck-copy').click();
    await expect(card(page, 'jobs').getByTestId('bb-sqlcheck-copy')).toHaveText('Copied');
    await button.click();
    await expect(card(page, 'jobs').locator('pre')).toHaveCount(0);
  });
}
