// BL-1104: the recorder's two SQL notes (waiting, recovered) read as fixed words under Open charts > What happened.
// The demo recording holds no such note, so the two are added to the real series answer of web-a.
import { test, expect } from '../support/fixtures';
import { openChartsFromRow } from '../support/bbStatus';

test.use({ demoOptions: { cases: false } });

test('BL-1104: SQL waiting and SQL recovered are named under What happened', async ({ page }) => {
  await page.route(/\/api\/blackbox\/[^/]+\/series(\?.*)?$/, async (route) => {
    const response = await route.fetch({ headers: { ...route.request().headers(), accept: 'application/json' } });
    const answer = await response.json();
    const at = (before: number) => new Date(Date.parse(answer.end) - before).toISOString();
    answer.markers = [...(answer.markers ?? []), { t: at(120_000), kind: 'sql-waiting', detail: 'connect' }, { t: at(60_000), kind: 'sql-recovered', detail: 'sql-ok' }];
    await route.fulfill({ response, json: answer });
  });
  await openChartsFromRow(page, 'web-a');
  const charts = page.locator('dialog.bbc[open]');
  const tour = page.locator('section.tour-pop[role="dialog"]');
  if (await tour.waitFor({ state: 'visible', timeout: 1500 }).then(() => true, () => false)) await tour.getByRole('button', { name: 'Skip tour' }).click();
  await charts.getByRole('button', { name: 'What happened', exact: true }).click();
  if (await tour.waitFor({ state: 'visible', timeout: 1500 }).then(() => true, () => false)) await tour.getByRole('button', { name: 'Skip tour' }).click();
  await expect(charts.getByText('SQL recording is waiting for SQL Server').first()).toBeVisible();
  await expect(charts.getByText('SQL Server has not answered for many reads in a row.', { exact: false }).first()).toBeVisible();
  await expect(charts.getByText('SQL recording works again').first()).toBeVisible();
  await expect(charts.getByText('SQL Server answers again and is being recorded.').first()).toBeVisible();
});
